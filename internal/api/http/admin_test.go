package httpapi

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// TestAdminLimiterBlocksBurst: the shared token must not be brute-forceable, so
// a client that exhausts its budget is refused instead of being checked.
func TestAdminLimiterBlocksBurst(t *testing.T) {
	l := newAdminLimiter(2)
	if !l.allow("1.2.3.4") || !l.allow("1.2.3.4") {
		t.Fatal("first two calls must be allowed")
	}
	if l.allow("1.2.3.4") {
		t.Fatal("third call must be throttled")
	}
	if !l.allow("5.6.7.8") {
		t.Fatal("another client must have its own budget")
	}
}

// TestAdminLimiterRefills checks the bucket refills over time.
func TestAdminLimiterRefills(t *testing.T) {
	l := newAdminLimiter(60) // 1 token per second
	now := time.Now()
	l.now = func() time.Time { return now }
	for i := 0; i < 60; i++ {
		if !l.allow("k") {
			t.Fatalf("call %d should be allowed", i)
		}
	}
	if l.allow("k") {
		t.Fatal("budget must be exhausted")
	}
	now = now.Add(2 * time.Second)
	if !l.allow("k") || !l.allow("k") {
		t.Fatal("bucket must refill over time")
	}
}

// TestClientKeyTrustsForwardedForOnlyFromLoopback: behind the tunnel every
// request is loopback, so the forwarded address is the real client; a direct
// caller must not be able to spoof it.
func TestClientKeyTrustsForwardedForOnlyFromLoopback(t *testing.T) {
	req := httptest.NewRequest(http.MethodPost, "/api/v1/admin/queue/retry", nil)
	req.RemoteAddr = "127.0.0.1:5555"
	req.Header.Set("X-Forwarded-For", "203.0.113.9, 10.0.0.1")
	if got := clientKey(req); got != "203.0.113.9" {
		t.Fatalf("loopback peer key = %q, want the forwarded client", got)
	}

	req2 := httptest.NewRequest(http.MethodPost, "/api/v1/admin/queue/retry", nil)
	req2.RemoteAddr = "198.51.100.7:5555"
	req2.Header.Set("X-Forwarded-For", "203.0.113.9")
	if got := clientKey(req2); got != "198.51.100.7" {
		t.Fatalf("direct peer key = %q, want the socket address", got)
	}
}

// TestAdminRateLimitReturns429 is the end-to-end guard: with a budget of one
// call per minute the second mutating request is refused with 429.
func TestAdminRateLimitReturns429(t *testing.T) {
	pool := apiTestPool(t)
	t.Setenv("ADMIN_TOKEN", "test-admin-token")
	t.Setenv("ADMIN_RATE_PER_MINUTE", "1")
	h := NewRouter(Dependencies{DB: pool})
	headers := map[string]string{"X-Admin-Token": "test-admin-token"}

	rec := do(t, h, http.MethodPost, "/api/v1/admin/queue/retry", nil, headers)
	if rec.Code == http.StatusTooManyRequests {
		t.Fatal("first call must not be throttled")
	}
	rec = do(t, h, http.MethodPost, "/api/v1/admin/queue/retry", nil, headers)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("second call = %d, want 429", rec.Code)
	}
	if rec.Header().Get("Retry-After") == "" {
		t.Fatal("429 must carry Retry-After")
	}
}

// TestAdminAuditRecordsMutations: every mutating call, allowed or rejected,
// leaves a row so "who changed this and when" is answerable.
func TestAdminAuditRecordsMutations(t *testing.T) {
	pool := apiTestPool(t)
	h := newTestRouter(t, pool)

	// rejected: no token
	rec := do(t, h, http.MethodPost, "/api/v1/admin/queue/retry", nil, nil)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no token = %d, want 401", rec.Code)
	}
	// allowed
	rec = do(t, h, http.MethodPost, "/api/v1/admin/queue/retry", nil, map[string]string{"X-Admin-Token": "test-admin-token"})
	if rec.Code >= 500 {
		t.Fatalf("authorized call = %d (%s)", rec.Code, rec.Body.String())
	}

	var rejected, allowed int
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM admin_audit_log WHERE path='/api/v1/admin/queue/retry' AND status=401`).Scan(&rejected); err != nil {
		t.Fatalf("count rejected: %v", err)
	}
	if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM admin_audit_log WHERE path='/api/v1/admin/queue/retry' AND status<>401`).Scan(&allowed); err != nil {
		t.Fatalf("count allowed: %v", err)
	}
	if rejected == 0 || allowed == 0 {
		t.Fatalf("audit rows: rejected=%d allowed=%d, want both > 0", rejected, allowed)
	}
	t.Cleanup(func() {
		_, _ = pool.Exec(t.Context(), `DELETE FROM admin_audit_log WHERE path='/api/v1/admin/queue/retry'`)
	})
}
