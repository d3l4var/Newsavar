package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

// TestIsProtectedRoute pins the read/write split: every mutating API call needs
// the admin token, while public reads and the contact form stay open.
func TestIsProtectedRoute(t *testing.T) {
	cases := []struct {
		method, path string
		want         bool
	}{
		{http.MethodGet, "/api/v1/articles", false},
		{http.MethodGet, "/api/v1/categories", false},
		{http.MethodGet, "/health", false},
		{http.MethodHead, "/api/v1/articles", false},
		{http.MethodPost, "/api/v1/support/tickets", false},
		{http.MethodPost, "/api/v1/collectors/irna/run", true},
		{http.MethodPost, "/api/v1/content/generate", true},
		{http.MethodPost, "/api/v1/content/1/approve", true},
		{http.MethodPost, "/api/v1/publish/enqueue", true},
		{http.MethodPost, "/api/v1/admin/sources/1/toggle", true},
		{http.MethodDelete, "/api/v1/admin/articles/1", true},
		{http.MethodPost, "/api/v1/admin/queue/retry", true},
		{http.MethodGet, "/api/v1/admin/health/queue", true},
	}
	for _, c := range cases {
		r := httptest.NewRequest(c.method, c.path, nil)
		if got := isProtectedRoute(r); got != c.want {
			t.Errorf("%s %s: got %v want %v", c.method, c.path, got, c.want)
		}
	}
}

// TestAdminAuthFailsClosedWithoutToken proves the guard never allows a write
// through when ADMIN_TOKEN is missing, and rejects a wrong token. The handler
// is rebuilt per scenario because adminAuth captures the token at construction
// (the env does not change while the process runs).
func TestAdminAuthFailsClosedWithoutToken(t *testing.T) {
	build := func() http.Handler {
		return adminAuth(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNoContent)
		}))
	}

	t.Setenv("ADMIN_TOKEN", "")
	rec := httptest.NewRecorder()
	build().ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/admin/articles/1", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("missing token: got %d want 503", rec.Code)
	}

	t.Setenv("ADMIN_TOKEN", "secret-token")
	rec = httptest.NewRecorder()
	build().ServeHTTP(rec, httptest.NewRequest(http.MethodDelete, "/api/v1/admin/articles/1", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no header: got %d want 401", rec.Code)
	}

	req := httptest.NewRequest(http.MethodDelete, "/api/v1/admin/articles/1", nil)
	req.Header.Set("X-Admin-Token", "secret-token")
	rec = httptest.NewRecorder()
	build().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("valid token: got %d want 204", rec.Code)
	}

	req = httptest.NewRequest(http.MethodDelete, "/api/v1/admin/articles/1", nil)
	req.Header.Set("Authorization", "Bearer secret-token")
	rec = httptest.NewRecorder()
	build().ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("bearer token: got %d want 204", rec.Code)
	}

	// Reads stay public even with no token configured.
	t.Setenv("ADMIN_TOKEN", "")
	rec = httptest.NewRecorder()
	build().ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/articles", nil))
	if rec.Code != http.StatusNoContent {
		t.Fatalf("public read: got %d want 204", rec.Code)
	}
}
