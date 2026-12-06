package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/d3l4var/Newsavar/internal/database"
	"github.com/d3l4var/Newsavar/internal/publisher/queue"

	"github.com/jackc/pgx/v5/pgxpool"
)

// apiTestPool connects to the disposable database named by
// NEWS_PLATFORM_TEST_DATABASE_URL and applies the embedded migrations.
func apiTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("NEWS_PLATFORM_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("set NEWS_PLATFORM_TEST_DATABASE_URL to run the HTTP API database tests")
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

// seedArticle inserts a source + article + approved Persian output and returns
// the article id and the unique category slug used to scope the listing.
func seedArticle(t *testing.T, pool *pgxpool.Pool) (articleID int64, category string) {
	t.Helper()
	ctx := context.Background()
	tag := fmt.Sprintf("%d", time.Now().UnixNano())
	category = "api-scope-" + tag
	var sourceID, profileID, outputID int64
	if err := pool.QueryRow(ctx, `INSERT INTO sources(slug,name,kind,category) VALUES($1,'API Test','rss',$2) RETURNING id`, "api-"+tag, category).Scan(&sourceID); err != nil {
		t.Fatalf("insert source: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO articles(source_id,external_id,url,title,body,source_image_url,content_hash,published_at)
		VALUES($1,$2,'https://example.test/api','Original Title','original body','https://example.test/i.jpg',$2,now()) RETURNING id`, sourceID, tag).Scan(&articleID); err != nil {
		t.Fatalf("insert article: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO content_profiles(name,system_prompt,user_prompt) VALUES($1,'s','u') RETURNING id`, "api-profile-"+tag).Scan(&profileID); err != nil {
		t.Fatalf("insert profile: %v", err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO content_outputs(article_id,profile_id,version,title,body,source_image_url,validation_status)
		VALUES($1,$2,1,'عنوان فارسی','متن فارسی خبر','https://example.test/i.jpg','approved') RETURNING id`, articleID, profileID).Scan(&outputID); err != nil {
		t.Fatalf("insert output: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM publish_attempts WHERE job_id IN (SELECT id FROM telegram_publish_jobs WHERE content_output_id=$1)`, outputID)
		_, _ = pool.Exec(c, `DELETE FROM telegram_publish_jobs WHERE content_output_id=$1`, outputID)
		_, _ = pool.Exec(c, `DELETE FROM content_outputs WHERE id=$1`, outputID)
		_, _ = pool.Exec(c, `DELETE FROM content_profiles WHERE id=$1`, profileID)
		_, _ = pool.Exec(c, `DELETE FROM articles WHERE id=$1`, articleID)
		_, _ = pool.Exec(c, `DELETE FROM sources WHERE id=$1`, sourceID)
	})
	return articleID, category
}

func newTestRouter(t *testing.T, pool *pgxpool.Pool) http.Handler {
	t.Helper()
	t.Setenv("ADMIN_TOKEN", "test-admin-token")
	return NewRouter(Dependencies{DB: pool, Queue: queue.Store{DB: pool}})
}

func do(t *testing.T, h http.Handler, method, path string, body []byte, headers map[string]string) *httptest.ResponseRecorder {
	t.Helper()
	var r *http.Request
	if body == nil {
		r = httptest.NewRequest(method, path, nil)
	} else {
		r = httptest.NewRequest(method, path, bytes.NewReader(body))
		r.Header.Set("Content-Type", "application/json")
	}
	for k, v := range headers {
		r.Header.Set(k, v)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, r)
	return rec
}

func TestHealthEndpoint(t *testing.T) {
	pool := apiTestPool(t)
	rec := do(t, newTestRouter(t, pool), http.MethodGet, "/health", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("health = %d, want 200", rec.Code)
	}
	if !strings.Contains(rec.Body.String(), `"ok"`) {
		t.Fatalf("health body = %q", rec.Body.String())
	}
}

func TestQueueMetricsEndpoint(t *testing.T) {
	pool := apiTestPool(t)
	rec := do(t, newTestRouter(t, pool), http.MethodGet, "/api/v1/queue/metrics", nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("metrics = %d, want 200", rec.Code)
	}
	var m map[string]int64
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("decode metrics: %v (%q)", err, rec.Body.String())
	}
	for _, k := range []string{"ready", "processing", "retry_wait", "failed", "published", "superseded"} {
		if _, ok := m[k]; !ok {
			t.Fatalf("metrics missing %q: %v", k, m)
		}
	}
}

func TestArticlesListingIsScopedByCategory(t *testing.T) {
	pool := apiTestPool(t)
	articleID, category := seedArticle(t, pool)
	h := newTestRouter(t, pool)

	rec := do(t, h, http.MethodGet, "/api/v1/articles?limit=50&category="+category, nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("list = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var items []map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &items); err != nil {
		t.Fatalf("decode list: %v (%q)", err, rec.Body.String())
	}
	if len(items) != 1 {
		t.Fatalf("items = %d, want 1: %v", len(items), items)
	}
	if got := items[0]["title"]; got != "عنوان فارسی" {
		t.Fatalf("title = %v, want the Persian rewrite", got)
	}
	if int64(items[0]["id"].(float64)) != articleID {
		t.Fatalf("id = %v, want %d", items[0]["id"], articleID)
	}
}

func TestArticleDetailPrefersApprovedRewrite(t *testing.T) {
	pool := apiTestPool(t)
	articleID, _ := seedArticle(t, pool)
	h := newTestRouter(t, pool)

	rec := do(t, h, http.MethodGet, fmt.Sprintf("/api/v1/articles/%d", articleID), nil, nil)
	if rec.Code != http.StatusOK {
		t.Fatalf("detail = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	var out struct {
		Ready bool   `json:"ready"`
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode detail: %v", err)
	}
	if !out.Ready || out.Title != "عنوان فارسی" || out.Body != "متن فارسی خبر" {
		t.Fatalf("detail = %+v, want the approved Persian rewrite", out)
	}
}

func TestArticleDetailNotFound(t *testing.T) {
	pool := apiTestPool(t)
	rec := do(t, newTestRouter(t, pool), http.MethodGet, "/api/v1/articles/999999999", nil, nil)
	if rec.Code != http.StatusNotFound {
		t.Fatalf("missing article = %d, want 404", rec.Code)
	}
}

func TestSupportTicketIsAnonymousWrite(t *testing.T) {
	pool := apiTestPool(t)
	h := newTestRouter(t, pool)
	body := []byte(`{"subject":"موضوع آزمایشی","body":"متن پیام آزمایشی"}`)
	rec := do(t, h, http.MethodPost, "/api/v1/support/tickets", body, nil)
	if rec.Code != http.StatusCreated {
		t.Fatalf("ticket = %d, want 201 (%s)", rec.Code, rec.Body.String())
	}
	var out struct {
		ID     int64  `json:"id"`
		Status string `json:"status"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode ticket: %v", err)
	}
	if out.ID <= 0 || out.Status != "open" {
		t.Fatalf("ticket = %+v", out)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM support_ticket_messages WHERE ticket_id=$1`, out.ID)
		_, _ = pool.Exec(c, `DELETE FROM support_tickets WHERE id=$1`, out.ID)
	})
	var msgs int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM support_ticket_messages WHERE ticket_id=$1`, out.ID).Scan(&msgs); err != nil {
		t.Fatalf("count messages: %v", err)
	}
	if msgs != 1 {
		t.Fatalf("messages = %d, want 1", msgs)
	}
}

func TestSupportTicketRejectsEmptyPayload(t *testing.T) {
	pool := apiTestPool(t)
	rec := do(t, newTestRouter(t, pool), http.MethodPost, "/api/v1/support/tickets", []byte(`{}`), nil)
	if rec.Code != http.StatusBadRequest {
		t.Fatalf("empty ticket = %d, want 400", rec.Code)
	}
}

func TestAdminWriteRequiresToken(t *testing.T) {
	pool := apiTestPool(t)
	h := newTestRouter(t, pool)

	rec := do(t, h, http.MethodPost, "/api/v1/admin/queue/retry", nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token = %d, want 401", rec.Code)
	}
	rec = do(t, h, http.MethodPost, "/api/v1/admin/queue/retry", nil, map[string]string{"X-Admin-Token": "wrong"})
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong token = %d, want 401", rec.Code)
	}
}

func TestSitemapAndFeedRender(t *testing.T) {
	pool := apiTestPool(t)
	seedArticle(t, pool)
	h := newTestRouter(t, pool)

	rec := do(t, h, http.MethodGet, "/sitemap.xml", nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<urlset") {
		t.Fatalf("sitemap = %d %q", rec.Code, rec.Body.String()[:min(120, rec.Body.Len())])
	}
	rec = do(t, h, http.MethodGet, "/feed.xml", nil, nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "<rss") {
		t.Fatalf("feed = %d %q", rec.Code, rec.Body.String()[:min(120, rec.Body.Len())])
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// TestAdminQueueHealthEndpoint: the 24h summary is admin surface, so it needs the
// token, and it must report the operational numbers the dashboard reads.
func TestAdminQueueHealthEndpoint(t *testing.T) {
	pool := apiTestPool(t)
	h := newTestRouter(t, pool)

	rec := do(t, h, http.MethodGet, "/api/v1/admin/health/queue", nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("anonymous call = %d, want 401", rec.Code)
	}

	rec = do(t, h, http.MethodGet, "/api/v1/admin/health/queue", nil, map[string]string{"X-Admin-Token": "test-admin-token"})
	if rec.Code != http.StatusOK {
		t.Fatalf("authorized call = %d (%s)", rec.Code, rec.Body.String())
	}
	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("decode: %v (%q)", err, rec.Body.String())
	}
	for _, k := range []string{"published_24h", "failed_24h", "attempt_failures_24h", "superseded_24h", "retry_wait_now", "failed_now",
		"generation_p50_seconds", "generation_p90_seconds", "approved_stock", "publish_success_rate_24h"} {
		if _, ok := out[k]; !ok {
			t.Fatalf("missing %q in %v", k, out)
		}
	}
}
