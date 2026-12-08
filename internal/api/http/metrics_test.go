package httpapi

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

// seedPublishJob adds a channel and a queued job for an existing output so the
// metrics test does not depend on whatever the database happens to contain.
func seedPublishJob(t *testing.T, pool *pgxpool.Pool, outputID int64) {
	t.Helper()
	ctx := context.Background()
	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	var channelID int64
	if err := pool.QueryRow(ctx, `INSERT INTO telegram_channels(name,external_chat_id) VALUES($1,$2) RETURNING id`,
		"metrics-"+tag, "-100"+tag[:6]).Scan(&channelID); err != nil {
		t.Fatalf("insert channel: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO telegram_publish_jobs(content_output_id,channel_id,status,scheduled_at,available_at)
		VALUES($1,$2,'ready',now(),now())`, outputID, channelID); err != nil {
		t.Fatalf("insert job: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM telegram_publish_jobs WHERE channel_id=$1`, channelID)
		_, _ = pool.Exec(c, `DELETE FROM telegram_channels WHERE id=$1`, channelID)
	})
}

// TestMetricsExposesPipelineCounts: an external scraper must be able to see the
// queue and collector state without reading the database by hand.
func TestMetricsExposesPipelineCounts(t *testing.T) {
	pool := apiTestPool(t)
	articleID, _ := seedArticle(t, pool)
	var outputID int64
	if err := pool.QueryRow(context.Background(),
		`SELECT id FROM content_outputs WHERE article_id=$1 LIMIT 1`, articleID).Scan(&outputID); err != nil {
		t.Fatalf("select output: %v", err)
	}
	seedPublishJob(t, pool, outputID)

	router := NewRouter(Dependencies{DB: pool})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "text/plain") {
		t.Fatalf("content type = %q, want text/plain", ct)
	}
	body := rec.Body.String()
	for _, want := range []string{
		"# TYPE newsavar_publish_jobs gauge",
		"# TYPE newsavar_content_outputs gauge",
		`newsavar_publish_jobs{status="ready"}`,
		`newsavar_content_outputs{status="approved"}`,
		"newsavar_articles_total ",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("metrics body missing %q\n%s", want, body)
		}
	}
	// Aggregates only: no article titles or URLs may leak through a public route.
	if strings.Contains(body, "http://") || strings.Contains(body, "https://") {
		t.Error("metrics body contains a URL")
	}
}

// TestMetricsCached: a scrape storm must not become a query storm.
func TestMetricsCached(t *testing.T) {
	pool := apiTestPool(t)
	cache := &metricsCache{}
	handler := metricsHandler(pool, cache)

	first := httptest.NewRecorder()
	handler(first, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if cache.fetched.IsZero() {
		t.Fatal("cache was not populated")
	}
	stamp := cache.fetched

	second := httptest.NewRecorder()
	handler(second, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if !cache.fetched.Equal(stamp) {
		t.Fatal("second scrape re-queried the database inside the TTL")
	}
	if first.Body.String() != second.Body.String() {
		t.Fatal("cached body differs from the first render")
	}
}
