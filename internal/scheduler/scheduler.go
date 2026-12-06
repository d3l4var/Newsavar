package scheduler

import (
	"context"
	"log"
	"time"

	"github.com/d3l4var/Newsavar/internal/publisher/queue"
)

type Scheduler struct {
	Queue           queue.Store
	Interval, Lease time.Duration
}

func (s Scheduler) Run(ctx context.Context) error {
	if s.Interval <= 0 {
		s.Interval = 15 * time.Second
	}
	if s.Lease <= 0 {
		s.Lease = 2 * time.Minute
	}
	ticker := time.NewTicker(s.Interval)
	defer ticker.Stop()
	for {
		s.tick(ctx)
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-ticker.C:
		}
	}
}
func (s Scheduler) tick(ctx context.Context) {
	n, err := s.Queue.RecoverStale(ctx, s.Lease)
	if err != nil {
		log.Printf("scheduler recover: %v", err)
		return
	}
	if n > 0 {
		log.Printf("scheduler recovered %d stale publication jobs", n)
	}
}
