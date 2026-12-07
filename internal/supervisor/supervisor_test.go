package supervisor

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// TestRestartsComponentThatReturns: a component that dies must be restarted, and
// the restart count must be observable.
func TestRestartsComponentThatReturns(t *testing.T) {
	s := New()
	s.RestartDelay = 10 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	var runs atomic.Int32
	s.Go(ctx, "flaky", func(context.Context) error {
		if runs.Add(1) == 1 {
			return errors.New("boom")
		}
		<-ctx.Done()
		return ctx.Err()
	})

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if runs.Load() >= 2 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if got := runs.Load(); got < 2 {
		t.Fatalf("component ran %d times, want at least 2 (restart)", got)
	}
	if got := s.Restarts()["flaky"]; got != 1 {
		t.Fatalf("restarts = %d, want 1", got)
	}
}

// TestDownReportsComponentWhileItIsNotRunning: /health needs to see the gap
// between a crash and the restart.
func TestDownReportsComponentWhileItIsNotRunning(t *testing.T) {
	s := New()
	s.RestartDelay = 300 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	s.Go(ctx, "worker", func(context.Context) error { return errors.New("crash") })

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if len(s.Down()) > 0 {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	down := s.Down()
	if len(down) != 1 || down[0] != "worker" {
		t.Fatalf("Down() = %v, want [worker]", down)
	}
}

// TestStopsOnContextCancel: a cancelled context must stop the restart loop, not
// keep respawning the component.
func TestStopsOnContextCancel(t *testing.T) {
	s := New()
	s.RestartDelay = 5 * time.Millisecond
	ctx, cancel := context.WithCancel(context.Background())

	var runs atomic.Int32
	s.Go(ctx, "worker", func(context.Context) error {
		runs.Add(1)
		return errors.New("crash")
	})
	time.Sleep(50 * time.Millisecond)
	cancel()
	time.Sleep(50 * time.Millisecond)
	before := runs.Load()
	time.Sleep(100 * time.Millisecond)
	if after := runs.Load(); after != before {
		t.Fatalf("component kept restarting after cancel: %d -> %d", before, after)
	}
	if len(s.Down()) != 0 {
		t.Fatalf("Down() = %v after cancel, want empty", s.Down())
	}
}

// TestHealthyComponentIsNotDown: a component that is running normally must not be
// reported as down.
func TestHealthyComponentIsNotDown(t *testing.T) {
	s := New()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	s.Go(ctx, "worker", func(ctx context.Context) error {
		<-ctx.Done()
		return ctx.Err()
	})
	time.Sleep(20 * time.Millisecond)
	if down := s.Down(); len(down) != 0 {
		t.Fatalf("Down() = %v, want empty while running", down)
	}
}
