package scheduler

import (
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/d3l4var/Newsavar/internal/collector"
	collectordomain "github.com/d3l4var/Newsavar/internal/collector/domain"
	collectorservice "github.com/d3l4var/Newsavar/internal/collector/service"
	"github.com/d3l4var/Newsavar/internal/database"

	"github.com/jackc/pgx/v5/pgxpool"
)

type blockingCollector struct {
	name  string
	delay time.Duration
}

func (c blockingCollector) Name() string { return c.name }
func (c blockingCollector) Collect(ctx context.Context) ([]collectordomain.Item, error) {
	select {
	case <-time.After(c.delay):
	case <-ctx.Done():
	}
	return nil, nil
}

func newSchedulerTestPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	dsn := strings.TrimSpace(os.Getenv("NEWS_PLATFORM_TEST_DATABASE_URL"))
	if dsn == "" {
		t.Skip("set NEWS_PLATFORM_TEST_DATABASE_URL to run the scheduler database test")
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

// TestTickDoesNotWaitForSlowRun guards the claim loop: a tick used to block until
// every claimed run finished, so one hung feed (runOne allows 15 minutes) starved
// all other schedules. The tick must return while a run is still in flight.
func TestTickDoesNotWaitForSlowRun(t *testing.T) {
	pool := newSchedulerTestPool(t)
	ctx := context.Background()
	tag := fmt.Sprintf("%d", time.Now().UnixNano())

	var sourceID int64
	if err := pool.QueryRow(ctx, `INSERT INTO sources(slug,name,kind) VALUES($1,'Sched Test','rss') RETURNING id`, "sched-"+tag).Scan(&sourceID); err != nil {
		t.Fatalf("insert source: %v", err)
	}
	if _, err := pool.Exec(ctx, `INSERT INTO collector_schedules(source_id,interval_seconds,next_run_at) VALUES($1,600,now())`, sourceID); err != nil {
		t.Fatalf("insert schedule: %v", err)
	}
	t.Cleanup(func() {
		c := context.Background()
		_, _ = pool.Exec(c, `DELETE FROM collector_schedules WHERE source_id=$1`, sourceID)
		_, _ = pool.Exec(c, `DELETE FROM sources WHERE id=$1`, sourceID)
	})

	registry := collector.NewRegistry()
	if err := registry.Register(blockingCollector{name: "sched-" + tag, delay: 5 * time.Second}); err != nil {
		t.Fatalf("register: %v", err)
	}
	s := Scheduler{
		DB:          pool,
		Service:     &collectorservice.Service{Registry: registry},
		WorkerID:    "test-" + tag,
		Interval:    15 * time.Second,
		Lease:       2 * time.Minute,
		Batch:       1,
		Concurrency: 1,
	}
	s.slots = make(chan struct{}, s.Concurrency)

	start := time.Now()
	if err := s.tick(ctx); err != nil {
		t.Fatalf("tick: %v", err)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("tick waited for the in-flight run: %s", elapsed)
	}
}
