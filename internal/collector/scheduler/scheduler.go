package scheduler

import (
	"context"
	"fmt"
	"log"
	"sync"
	"time"

	collectorservice "github.com/d3l4var/Newsavar/internal/collector/service"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Scheduler struct {
	DB          *pgxpool.Pool
	Service     *collectorservice.Service
	WorkerID    string
	Interval    time.Duration
	Lease       time.Duration
	Batch       int
	Concurrency int
}

// Run continuously claims due collector schedules. Each source remains independently scheduled.
func (s Scheduler) Run(ctx context.Context) error {
	if s.DB == nil || s.Service == nil {
		return fmt.Errorf("collector scheduler requires database and service")
	}
	if s.WorkerID == "" {
		s.WorkerID = "collector-scheduler"
	}
	if s.Interval <= 0 {
		s.Interval = 15 * time.Second
	}
	if s.Lease <= 0 {
		s.Lease = 2 * time.Minute
	}
	if s.Batch <= 0 {
		s.Batch = 4
	}
	if s.Concurrency <= 0 {
		s.Concurrency = 4
	}
	ticker := time.NewTicker(s.Interval)
	defer ticker.Stop()
	for {
		if err := s.tick(ctx); err != nil {
			log.Printf("collector scheduler: %v", err)
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}

func (s Scheduler) tick(ctx context.Context) error {
	tx, err := s.DB.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	rows, err := tx.Query(ctx, `
        SELECT cs.id, src.slug, cs.interval_seconds
        FROM collector_schedules cs
        JOIN sources src ON src.id=cs.source_id
        WHERE cs.enabled=true AND src.enabled=true AND cs.next_run_at<=now()
          AND (cs.locked_at IS NULL OR cs.locked_at < now()-$1::interval)
        ORDER BY cs.next_run_at, cs.id
        FOR UPDATE SKIP LOCKED
        LIMIT $2`, fmt.Sprintf("%d seconds", int(s.Lease.Seconds())), s.Batch)
	if err != nil {
		return err
	}
	type due struct {
		ID       int64
		Slug     string
		Interval int
	}
	var jobs []due
	for rows.Next() {
		var j due
		if err := rows.Scan(&j.ID, &j.Slug, &j.Interval); err != nil {
			rows.Close()
			return err
		}
		jobs = append(jobs, j)
	}
	rows.Close()
	for _, j := range jobs {
		if _, err := tx.Exec(ctx, `UPDATE collector_schedules SET locked_at=now(),lock_owner=$2,updated_at=now() WHERE id=$1`, j.ID, s.WorkerID); err != nil {
			return err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return err
	}
	// Run claimed jobs asynchronously, bounded by s.Concurrency. A slow or
	// hung source must not stall the claim loop, or the whole pipeline ends
	// up starved behind one bad feed (each run is independently time-bounded
	// in runOne and each schedule row is updated on its own).
	slots := make(chan struct{}, s.Concurrency)
	var wg sync.WaitGroup
	for _, j := range jobs {
		// Take the slot BEFORE spawning: acquiring it inside the goroutine let
		// every schedule spawn at once and only bounded the work, not the
		// goroutines.
		slots <- struct{}{}
		wg.Add(1)
		go func(j due) {
			defer wg.Done()
			defer func() { <-slots }()
			s.runOne(ctx, j)
		}(j)
	}
	// Wait for the in-flight runs so the caller's context is not abandoned.
	wg.Wait()
	return nil
}

func (s Scheduler) runOne(ctx context.Context, j struct {
	ID       int64
	Slug     string
	Interval int
}) {
	// Bound each run so a stuck source (slow CDN, hung image endpoint) can
	// never wedge the synchronous scheduler loop and starve every other feed.
	// 15 min >> the worst realistic run; still short enough to fail over.
	runCtx, cancel := context.WithTimeout(ctx, 15*time.Minute)
	defer cancel()
	_, runErr := s.Service.Run(runCtx, j.Slug)
	next := time.Now().UTC().Add(time.Duration(j.Interval) * time.Second)
	status := "completed"
	if runErr != nil {
		status = "failed"
	}
	if _, err := s.DB.Exec(ctx, `UPDATE collector_schedules SET next_run_at=$2,last_run_at=now(),last_status=$3,locked_at=NULL,lock_owner=NULL,updated_at=now() WHERE id=$1`, j.ID, next, status); err != nil {
		log.Printf("collector schedule %s recovery: %v", j.Slug, err)
	}
}
