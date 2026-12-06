package automation

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// insertSourceImage records the validated source image dimensions for an
// article, which is what retireUnpublishable inspects.
func insertSourceImage(t *testing.T, pool *pgxpool.Pool, articleID int64, w, h int) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `
		INSERT INTO source_images(article_id,source_url,local_path,mime_type,width,height,sha256,caption,credit_source,validated_at)
		VALUES($1,'https://example.test/i.jpg','/tmp/i.jpg','image/jpeg',$2,$3,'deadbeef','','',now())
		ON CONFLICT (article_id) DO UPDATE SET width=EXCLUDED.width, height=EXCLUDED.height`,
		articleID, w, h); err != nil {
		t.Fatalf("insert source image: %v", err)
	}
}

func outputStatus(t *testing.T, pool *pgxpool.Pool, outputID int64) string {
	t.Helper()
	var status string
	if err := pool.QueryRow(context.Background(), `SELECT validation_status FROM content_outputs WHERE id=$1`, outputID).Scan(&status); err != nil {
		t.Fatalf("read output %d: %v", outputID, err)
	}
	return status
}

// TestRetireUnpublishableBlocksOversizedImage: an approved output whose stored
// image violates Telegram's photo limits must leave the publishable set, or the
// enqueue loop mints a doomed job for it every cadence (629 attempts across two
// outputs in production).
func TestRetireUnpublishableBlocksOversizedImage(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool)
	insertSourceImage(t, pool, f.articleID, 9000, 2000) // sum 11000 > 10000

	d := Driver{DB: pool}
	d.retireUnpublishable(context.Background())

	if got := outputStatus(t, pool, f.outputID); got != "blocked" {
		t.Fatalf("output status = %q, want blocked", got)
	}
}

// TestRetireUnpublishableBlocksAspectRatio covers the second dimension rule.
func TestRetireUnpublishableBlocksAspectRatio(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool)
	insertSourceImage(t, pool, f.articleID, 4000, 100) // ratio 40 > 20

	d := Driver{DB: pool}
	d.retireUnpublishable(context.Background())

	if got := outputStatus(t, pool, f.outputID); got != "blocked" {
		t.Fatalf("output status = %q, want blocked", got)
	}
}

// TestRetireUnpublishableUsesPriorPhotoFailure covers images whose stored
// dimensions are missing: the recorded failure alone is enough evidence.
func TestRetireUnpublishableUsesPriorPhotoFailure(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool)
	insertJob(t, pool, f, "failed", "telegram API 400: Bad Request: PHOTO_INVALID_DIMENSIONS", 40*time.Minute)

	d := Driver{DB: pool}
	d.retireUnpublishable(context.Background())

	if got := outputStatus(t, pool, f.outputID); got != "blocked" {
		t.Fatalf("output status = %q, want blocked", got)
	}
}

// TestRetireUnpublishableKeepsHealthyOutputs is the control: a normal image and
// a transport-only failure must not retire anything.
func TestRetireUnpublishableKeepsHealthyOutputs(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool)
	insertSourceImage(t, pool, f.articleID, 1200, 800)
	insertJob(t, pool, f, "failed", transientErr, 40*time.Minute)

	d := Driver{DB: pool}
	d.retireUnpublishable(context.Background())

	if got := outputStatus(t, pool, f.outputID); got != "approved" {
		t.Fatalf("output status = %q, want approved", got)
	}
}
