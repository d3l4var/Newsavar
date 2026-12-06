package automation

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/d3l4var/Newsavar/internal/database"

	"github.com/jackc/pgx/v5/pgxpool"
)

// redriveFixture inserts one article + approved output + one Telegram channel and
// returns their ids, so each test can attach jobs to a private pair.
type redriveFixture struct {
	sourceID, articleID, outputID, channelID int64
	category                                 string
}

// newRedriveTestPool connects to the disposable database named by
// NEWS_PLATFORM_TEST_DATABASE_URL and applies the embedded migrations. The test
// is skipped when the variable is unset, exactly like tests/e2e.
func newRedriveTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("NEWS_PLATFORM_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("set NEWS_PLATFORM_TEST_DATABASE_URL to run the redrive database test")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	if err := database.ApplyMigrations(ctx, pool); err != nil {
		pool.Close()
		t.Fatalf("migrate: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

func insertRedriveFixture(t *testing.T, pool *pgxpool.Pool) redriveFixture {
	t.Helper()
	ctx := context.Background()
	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	var sourceID, articleID, profileID, outputID, channelID int64
	category := "test-scope-" + tag
	if err := pool.QueryRow(ctx, `INSERT INTO sources(slug,name,kind,category) VALUES($1,'Redrive Test','rss',$2) RETURNING id`, "redrive-test-"+tag, category).Scan(&sourceID); err != nil {
		t.Fatalf("insert source: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO articles(source_id,external_id,url,title,body,source_image_url,content_hash)
		VALUES($1,$2,'https://example.test/a','t','b','https://example.test/i.jpg',$2) RETURNING id`, sourceID, tag).Scan(&articleID); err != nil {
		t.Fatalf("insert article: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO content_profiles(name,system_prompt,user_prompt) VALUES($1,'s','u') RETURNING id`, "redrive-profile-"+tag).Scan(&profileID); err != nil {
		t.Fatalf("insert profile: %v", err)
	}
	// enqueueNext only considers outputs whose article has a validated local
	// image, so the fixture always carries one.
	if _, err := pool.Exec(ctx, `INSERT INTO source_images(article_id,source_url,local_path,mime_type,width,height,sha256,caption,credit_source,validated_at)
		VALUES($1,'https://example.test/i.jpg','/tmp/i.jpg','image/jpeg',1200,800,'fixture','','',now())
		ON CONFLICT (article_id) DO NOTHING`, articleID); err != nil {
		t.Fatalf("insert fixture image: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO content_outputs(article_id,profile_id,version,title,body,source_image_url,validation_status)
		VALUES($1,$2,1,'t','b','https://example.test/i.jpg','approved') RETURNING id`, articleID, profileID).Scan(&outputID); err != nil {
		t.Fatalf("insert output: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO telegram_channels(external_chat_id,name) VALUES($1,'redrive') RETURNING id`, "@redrive-"+tag).Scan(&channelID); err != nil {
		t.Fatalf("insert channel: %v", err)
	}
	t.Cleanup(func() {
		ctx := context.Background()
		_, _ = pool.Exec(ctx, `DELETE FROM publish_attempts WHERE job_id IN (SELECT id FROM telegram_publish_jobs WHERE channel_id=$1)`, channelID)
		_, _ = pool.Exec(ctx, `DELETE FROM telegram_publish_jobs WHERE channel_id=$1`, channelID)
		_, _ = pool.Exec(ctx, `DELETE FROM content_outputs WHERE id=$1`, outputID)
		_, _ = pool.Exec(ctx, `DELETE FROM content_profiles WHERE id=$1`, profileID)
		_, _ = pool.Exec(ctx, `DELETE FROM articles WHERE id=$1`, articleID)
		_, _ = pool.Exec(ctx, `DELETE FROM sources WHERE id=$1`, sourceID)
	})
	return redriveFixture{sourceID: sourceID, articleID: articleID, outputID: outputID, channelID: channelID, category: category}
}

func insertJob(t *testing.T, pool *pgxpool.Pool, f redriveFixture, status, lastErr string, age time.Duration) int64 {
	t.Helper()
	var id int64
	if err := pool.QueryRow(context.Background(), `
		INSERT INTO telegram_publish_jobs(content_output_id,channel_id,status,scheduled_at,available_at,attempts,max_attempts,last_error,updated_at)
		VALUES($1,$2,$3,now(),now(),5,5,$4,now()-$5::interval) RETURNING id`,
		f.outputID, f.channelID, status, lastErr, fmt.Sprintf("%d seconds", int(age.Seconds()))).Scan(&id); err != nil {
		t.Fatalf("insert job: %v", err)
	}
	return id
}

func jobStatus(t *testing.T, pool *pgxpool.Pool, id int64) string {
	t.Helper()
	var status string
	if err := pool.QueryRow(context.Background(), `SELECT status FROM telegram_publish_jobs WHERE id=$1`, id).Scan(&status); err != nil {
		t.Fatalf("read job %d: %v", id, err)
	}
	return status
}

const transientErr = `telegram transport: Post "https://api.telegram.org/bot1:abc/sendPhoto": dial tcp: i/o timeout`

// TestRedriveFailedRevivesDuplicatePair is the regression guard for the bug where
// the redrive UPDATE revived every failed row of a pair at once, violated
// uq_active_telegram_publication, and aborted the whole statement — so no job was
// ever recovered. Exactly one row of the pair must come back; the older duplicate
// must land in the terminal 'superseded' state.
func TestRedriveFailedRevivesDuplicatePair(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool)
	older := insertJob(t, pool, f, "failed", transientErr, 40*time.Minute)
	newer := insertJob(t, pool, f, "failed", transientErr, 30*time.Minute)

	d := Driver{DB: pool}
	d.redriveFailed(context.Background())

	if got := jobStatus(t, pool, older); got != "superseded" {
		t.Fatalf("older duplicate status = %q, want superseded", got)
	}
	if got := jobStatus(t, pool, newer); got != "retry_wait" {
		t.Fatalf("newest duplicate status = %q, want retry_wait", got)
	}

	// A second pass must be a no-op: the revived row is already active.
	d.redriveFailed(context.Background())
	if got := jobStatus(t, pool, newer); got != "retry_wait" {
		t.Fatalf("second pass changed status = %q, want retry_wait", got)
	}
	if got := jobStatus(t, pool, older); got != "superseded" {
		t.Fatalf("second pass changed status = %q, want superseded", got)
	}
}

// TestRedriveFailedSkipsAlreadyActivePair keeps the idempotency contract: a
// transport failure that already has a published sibling must stay failed.
func TestRedriveFailedSkipsAlreadyActivePair(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool)
	failed := insertJob(t, pool, f, "failed", transientErr, 40*time.Minute)
	published := insertJob(t, pool, f, "published", "", 0)

	d := Driver{DB: pool}
	d.redriveFailed(context.Background())

	if got := jobStatus(t, pool, failed); got != "failed" {
		t.Fatalf("failed job with published sibling = %q, want failed", got)
	}
	if got := jobStatus(t, pool, published); got != "published" {
		t.Fatalf("published job = %q, want published", got)
	}
}

// TestRedriveFailedLeavesPermanentFailuresAlone: only transport errors are
// revived; a rejected photo or forbidden message must stay dead.
func TestRedriveFailedLeavesPermanentFailuresAlone(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool)
	permanent := insertJob(t, pool, f, "failed", "telegram API 400: Bad Request: PHOTO_INVALID_DIMENSIONS", 40*time.Minute)

	d := Driver{DB: pool}
	d.redriveFailed(context.Background())

	if got := jobStatus(t, pool, permanent); got != "failed" {
		t.Fatalf("permanent failure status = %q, want failed", got)
	}
}
