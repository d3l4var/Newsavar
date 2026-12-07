package health

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/d3l4var/Newsavar/internal/database"

	"github.com/jackc/pgx/v5/pgxpool"
)

func healthTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("NEWS_PLATFORM_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("set NEWS_PLATFORM_TEST_DATABASE_URL to run the health database tests")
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

func decode(t *testing.T, rec *httptest.ResponseRecorder) report {
	t.Helper()
	var rep report
	if err := json.Unmarshal(rec.Body.Bytes(), &rep); err != nil {
		t.Fatalf("decode health body %q: %v", rec.Body.String(), err)
	}
	return rep
}

// TestHealthReportsEveryCheck: a healthy instance answers 200 and describes the
// disk, the queue and the worker, not just the database.
func TestHealthReportsEveryCheck(t *testing.T) {
	pool := healthTestPool(t)
	hb := &atomic.Int64{}
	hb.Store(time.Now().Unix())

	rec := httptest.NewRecorder()
	Handler(Options{DB: pool, MediaDir: t.TempDir(), WorkerHeartbeat: hb})(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 (%s)", rec.Code, rec.Body.String())
	}
	rep := decode(t, rec)
	if rep.Status != "ok" || rep.Database != "ok" {
		t.Fatalf("report = %+v", rep)
	}
	if rep.Disk == nil || rep.Queue == nil || rep.Worker == nil {
		t.Fatalf("missing checks in %+v", rep)
	}
}

// TestHealthDegradedOnStaleWorker: a worker that stopped ticking must show up as
// degraded while the service still answers 200 (the tunnel must not flap).
func TestHealthDegradedOnStaleWorker(t *testing.T) {
	pool := healthTestPool(t)
	hb := &atomic.Int64{}
	hb.Store(time.Now().Add(-time.Hour).Unix())

	rec := httptest.NewRecorder()
	Handler(Options{DB: pool, MediaDir: t.TempDir(), WorkerHeartbeat: hb})(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200 for a degraded (not failed) service", rec.Code)
	}
	rep := decode(t, rec)
	if rep.Status != "degraded" || rep.Worker == nil || rep.Worker.OK {
		t.Fatalf("report = %+v, want degraded with a stale worker", rep)
	}
}

// TestHealthDegradedOnLowDisk: the media volume running out is exactly the
// failure the old /health could not see.
func TestHealthDegradedOnLowDisk(t *testing.T) {
	pool := healthTestPool(t)
	rec := httptest.NewRecorder()
	Handler(Options{DB: pool, MediaDir: t.TempDir(), MinFreeBytes: 1 << 62})(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	rep := decode(t, rec)
	if rep.Status != "degraded" || rep.Disk == nil || rep.Disk.OK {
		t.Fatalf("report = %+v, want degraded with a full disk", rep)
	}
}

// TestHealthFailsWhenDatabaseIsDown keeps the fail-closed contract: only a dead
// database turns /health into a 503.
func TestHealthFailsWhenDatabaseIsDown(t *testing.T) {
	pool := healthTestPool(t)
	pool.Close()

	rec := httptest.NewRecorder()
	Handler(Options{DB: pool})(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503", rec.Code)
	}
	rep := decode(t, rec)
	if rep.Status != "fail" || rep.Database != "down" {
		t.Fatalf("report = %+v", rep)
	}
}

type fakeComponents struct{ down []string }

func (f fakeComponents) Down() []string { return f.down }

// TestHealthDegradedWhenComponentIsDown: a supervised component that died must
// turn /health into "degraded" instead of leaving the operator with a green
// light over a dead worker.
func TestHealthDegradedWhenComponentIsDown(t *testing.T) {
	pool := healthTestPool(t)
	rec := httptest.NewRecorder()
	Handler(Options{
		DB:         pool,
		MediaDir:   t.TempDir(),
		Components: fakeComponents{down: []string{"publisher-worker"}},
	})(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	rep := decode(t, rec)
	if rep.Status != "degraded" {
		t.Fatalf("status = %q, want degraded", rep.Status)
	}
	if rep.Components == nil || rep.Components.OK || len(rep.Components.Down) != 1 {
		t.Fatalf("components = %+v", rep.Components)
	}
}

// TestHealthOKWhenComponentsRun keeps the happy path honest.
func TestHealthOKWhenComponentsRun(t *testing.T) {
	pool := healthTestPool(t)
	rec := httptest.NewRecorder()
	Handler(Options{DB: pool, MediaDir: t.TempDir(), Components: fakeComponents{}})(rec, httptest.NewRequest(http.MethodGet, "/health", nil))

	rep := decode(t, rec)
	if rep.Status != "ok" || rep.Components == nil || !rep.Components.OK {
		t.Fatalf("report = %+v", rep)
	}
}

// TestPublishHealthy covers the check that catches a broken Telegram path: work
// waiting plus no publish for longer than the cadence.
func TestPublishHealthy(t *testing.T) {
	now := time.Now()
	fresh := now.Add(-2 * time.Minute)
	old := now.Add(-2 * time.Hour)
	cases := []struct {
		name    string
		pending int64
		last    *time.Time
		want    bool
	}{
		{"idle pipeline with old publish", 0, &old, true},
		{"idle pipeline, never published", 0, nil, true},
		{"work waiting, recent publish", 3, &fresh, true},
		{"work waiting, stale publish", 3, &old, false},
		{"work waiting, never published", 3, nil, false},
	}
	for _, c := range cases {
		if got := publishHealthy(c.pending, c.last, 30*time.Minute, now); got != c.want {
			t.Errorf("%s: publishHealthy = %v, want %v", c.name, got, c.want)
		}
	}
}
