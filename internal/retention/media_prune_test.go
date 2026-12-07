package retention

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/d3l4var/Newsavar/internal/database"

	"github.com/jackc/pgx/v5/pgxpool"
)

func retentionTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("NEWS_PLATFORM_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("set NEWS_PLATFORM_TEST_DATABASE_URL to run the retention database tests")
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

// TestPruneRemovesMediaFiles is the regression guard for the disk leak: the
// pruner read articles.source_image_path, a legacy column the collector never
// writes, so it deleted rows but never a single media file (2.3 GB of orphans).
func TestPruneRemovesMediaFiles(t *testing.T) {
	pool := retentionTestPool(t)
	ctx := context.Background()
	root := t.TempDir()
	tag := fmt.Sprintf("%d", time.Now().UnixNano())

	var sourceID int64
	if err := pool.QueryRow(ctx, `INSERT INTO sources(slug,name,kind) VALUES($1,'Retention Test','rss') RETURNING id`, "retention-"+tag).Scan(&sourceID); err != nil {
		t.Fatalf("insert source: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM content_outputs WHERE article_id IN (SELECT id FROM articles WHERE source_id=$1)`, sourceID)
		_, _ = pool.Exec(c, `DELETE FROM articles WHERE source_id=$1`, sourceID)
		_, _ = pool.Exec(c, `DELETE FROM sources WHERE id=$1`, sourceID)
	})

	// Two articles: the older one must be pruned together with its media file.
	makeArticle := func(name string, age time.Duration) (int64, string) {
		var id int64
		if err := pool.QueryRow(ctx, `INSERT INTO articles(source_id,external_id,url,title,body,source_image_url,content_hash,published_at)
			VALUES($1,$2,$3,'t','b','https://example.test/i.jpg',$2,now()-$4::interval) RETURNING id`,
			sourceID, name, "https://example.test/"+name, fmt.Sprintf("%d seconds", int(age.Seconds()))).Scan(&id); err != nil {
			t.Fatalf("insert article %s: %v", name, err)
		}
		rel := filepath.Join("var", "media", name[:2], name+".jpg")
		abs := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(abs, []byte("img-"+name), 0o640); err != nil {
			t.Fatalf("write media: %v", err)
		}
		if _, err := pool.Exec(ctx, `INSERT INTO source_images(article_id,source_url,local_path,mime_type,width,height,sha256,caption,credit_source,validated_at)
			VALUES($1,'https://example.test/i.jpg',$2,'image/jpeg',1200,800,$3,'','',now())
			ON CONFLICT (article_id) DO UPDATE SET local_path=EXCLUDED.local_path`, id, rel, name); err != nil {
			t.Fatalf("insert source image: %v", err)
		}
		return id, abs
	}
	_, oldFile := makeArticle("oldmedia", 48*time.Hour)
	_, newFile := makeArticle("newmedia", time.Minute)

	p := Pruner{DB: pool, Conf: Config{MaxArticlesPerSource: 1, MediaRoot: root}}
	rep, err := p.Prune(ctx)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if rep.ArticlesDeleted < 1 {
		t.Fatalf("ArticlesDeleted = %d, want at least 1", rep.ArticlesDeleted)
	}
	if rep.MediaFilesRemoved < 1 {
		t.Fatalf("MediaFilesRemoved = %d, want at least 1 (the disk leak)", rep.MediaFilesRemoved)
	}
	if _, err := os.Stat(oldFile); !os.IsNotExist(err) {
		t.Fatalf("pruned article's media file still on disk (stat err=%v)", err)
	}
	if _, err := os.Stat(newFile); err != nil {
		t.Fatalf("kept article's media file was removed: %v", err)
	}
}

// TestSweepOrphanMedia removes files no row references, keeps referenced ones,
// and leaves young files alone (a row may still be in flight).
func TestSweepOrphanMedia(t *testing.T) {
	pool := retentionTestPool(t)
	ctx := context.Background()
	root := t.TempDir()
	tag := fmt.Sprintf("%d", time.Now().UnixNano())

	var sourceID, articleID int64
	if err := pool.QueryRow(ctx, `INSERT INTO sources(slug,name,kind) VALUES($1,'Sweep Test','rss') RETURNING id`, "sweep-"+tag).Scan(&sourceID); err != nil {
		t.Fatalf("insert source: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO articles(source_id,external_id,url,title,body,source_image_url,content_hash)
		VALUES($1,$2,'https://example.test/s','t','b','https://example.test/i.jpg',$2) RETURNING id`, sourceID, tag).Scan(&articleID); err != nil {
		t.Fatalf("insert article: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM source_images WHERE article_id=$1`, articleID)
		_, _ = pool.Exec(c, `DELETE FROM articles WHERE id=$1`, articleID)
		_, _ = pool.Exec(c, `DELETE FROM sources WHERE id=$1`, sourceID)
	})

	write := func(rel string, age time.Duration) string {
		abs := filepath.Join(root, rel)
		if err := os.MkdirAll(filepath.Dir(abs), 0o750); err != nil {
			t.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(abs, []byte("x"), 0o640); err != nil {
			t.Fatalf("write: %v", err)
		}
		old := time.Now().Add(-age)
		if err := os.Chtimes(abs, old, old); err != nil {
			t.Fatalf("chtimes: %v", err)
		}
		return abs
	}
	kept := write(filepath.Join("var", "media", "aa", "kept.jpg"), 2*time.Hour)
	orphan := write(filepath.Join("var", "media", "bb", "orphan.jpg"), 2*time.Hour)
	young := write(filepath.Join("var", "media", "cc", "young.jpg"), time.Minute)

	// Stored paths are cwd-relative in production (MEDIA_DIR=./var/media) or
	// absolute when MEDIA_DIR is absolute; either way they resolve with Abs.
	if _, err := pool.Exec(ctx, `INSERT INTO source_images(article_id,source_url,local_path,mime_type,width,height,sha256,caption,credit_source,validated_at)
		VALUES($1,'https://example.test/i.jpg',$2,'image/jpeg',1200,800,'sweep','','',now())`, articleID, kept); err != nil {
		t.Fatalf("insert image: %v", err)
	}

	p := Pruner{DB: pool, Conf: Config{MediaRoot: root, SweepOrphans: true}}
	rep, err := p.Prune(ctx)
	if err != nil {
		t.Fatalf("Prune: %v", err)
	}
	if rep.MediaFilesRemoved < 1 {
		t.Fatalf("MediaFilesRemoved = %d, want at least 1", rep.MediaFilesRemoved)
	}
	if _, err := os.Stat(orphan); !os.IsNotExist(err) {
		t.Fatalf("orphan file still present (stat err=%v)", err)
	}
	if _, err := os.Stat(kept); err != nil {
		t.Fatalf("referenced file was removed: %v", err)
	}
	if _, err := os.Stat(young); err != nil {
		t.Fatalf("young file must survive the grace period: %v", err)
	}
}
