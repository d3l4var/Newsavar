package httpapi

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// TestMetricsExposesPipelineCounts: an external scraper must be able to see the
// queue and collector state without reading the database by hand.
func TestMetricsExposesPipelineCounts(t *testing.T) {
	pool := apiTestPool(t)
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
		"newsavar_publish_jobs{status=",
		"newsavar_content_outputs{status=",
		"newsavar_collector_schedules{status=",
		"newsavar_articles_total ",
		"# TYPE newsavar_articles_total gauge",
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
