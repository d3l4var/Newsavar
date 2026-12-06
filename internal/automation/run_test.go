package automation

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/d3l4var/Newsavar/internal/publisher/queue"
)

// TestStepApprovesAndEnqueues is the end-to-end tick: one call to step must
// auto-approve the pending output and enqueue it on the channel that owns its
// category.
func TestStepApprovesAndEnqueues(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool) // approved output + channel + validated image
	// Re-open the output as pending so approveReady has work to do.
	if _, err := pool.Exec(context.Background(), `UPDATE content_outputs SET validation_status='pending' WHERE id=$1`, f.outputID); err != nil {
		t.Fatalf("reset output: %v", err)
	}

	d := &Driver{
		DB:              pool,
		Queue:           queue.Store{DB: pool},
		Workflow:        newPipelineDriver(t, pool, &fakeGenerator{}, 0, 1, 1).Workflow,
		MaxStock:        1,
		GeneratePerTick: 1,
		PublishInterval: time.Hour, // publishTick runs once, on the first step
		RedriveInterval: time.Hour,
		channels:        map[int64]string{f.channelID: f.category},
		profileByCat:    map[string]int64{},
		genRetry:        map[int64]time.Time{},
		genInFlight:     map[int64]bool{},
	}

	d.step(context.Background())

	if got := outputStatus(t, pool, f.outputID); got != "approved" {
		t.Fatalf("output status = %q, want approved", got)
	}
	var jobs int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM telegram_publish_jobs WHERE content_output_id=$1 AND channel_id=$2`,
		f.outputID, f.channelID).Scan(&jobs); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if jobs != 1 {
		t.Fatalf("jobs = %d, want exactly 1", jobs)
	}
}

// TestStepDoesNotEnqueueTwice: a second tick must not mint another job for an
// output that is already in flight.
func TestStepDoesNotEnqueueTwice(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool)

	d := &Driver{
		DB:              pool,
		Queue:           queue.Store{DB: pool},
		Workflow:        newPipelineDriver(t, pool, &fakeGenerator{}, 0, 1, 1).Workflow,
		MaxStock:        1,
		GeneratePerTick: 1,
		PublishInterval: time.Nanosecond, // attempt to publish on every step
		RedriveInterval: time.Hour,
		channels:        map[int64]string{f.channelID: f.category},
		profileByCat:    map[string]int64{},
		genRetry:        map[int64]time.Time{},
		genInFlight:     map[int64]bool{},
	}

	d.step(context.Background())
	d.step(context.Background())

	var jobs int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM telegram_publish_jobs WHERE content_output_id=$1 AND channel_id=$2`,
		f.outputID, f.channelID).Scan(&jobs); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if jobs != 1 {
		t.Fatalf("jobs = %d, want 1 after two ticks", jobs)
	}
}

// TestRunResolvesTargetsAndStopsOnCancel covers the loop itself: Run resolves the
// enabled channel, performs at least one tick (which enqueues the fixture) and
// returns the context error when cancelled.
func TestRunResolvesTargetsAndStopsOnCancel(t *testing.T) {
	pool := newRedriveTestPool(t)
	f := insertRedriveFixture(t, pool)
	// Bind the channel to the fixture's unique category so the publish scope
	// contains exactly this output and not leftovers from other suites.
	if _, err := pool.Exec(context.Background(), `UPDATE telegram_channels SET category=$2 WHERE id=$1`, f.channelID, f.category); err != nil {
		t.Fatalf("bind channel category: %v", err)
	}

	d := &Driver{
		DB:                  pool,
		Queue:               queue.Store{DB: pool},
		Workflow:            newPipelineDriver(t, pool, &fakeGenerator{}, 0, 1, 1).Workflow,
		Tick:                20 * time.Millisecond,
		MaxStock:            1,
		GeneratePerTick:     1,
		GenerateConcurrency: 1,
		PublishInterval:     time.Hour,
		RedriveInterval:     time.Hour,
	}

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- d.Run(ctx) }()

	// Wait for the first tick to enqueue the fixture, then cancel. The shared
	// test database may hold other enabled channels, so the assertion is on the
	// output, not on which channel won the race.
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		var jobs int
		if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM telegram_publish_jobs WHERE content_output_id=$1`,
			f.outputID).Scan(&jobs); err == nil && jobs > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	cancel()

	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("Run returned %v, want context.Canceled", err)
		}
	case <-time.After(20 * time.Second):
		t.Fatal("Run did not return after cancellation")
	}

	// Run resolves the enabled channels before the first tick.
	if got, ok := d.channels[f.channelID]; !ok || got != f.category {
		t.Fatalf("channel %d not resolved (channels=%v)", f.channelID, d.channels)
	}
	var jobs int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM telegram_publish_jobs WHERE content_output_id=$1`,
		f.outputID).Scan(&jobs); err != nil {
		t.Fatalf("count jobs: %v", err)
	}
	if jobs != 1 {
		t.Fatalf("jobs = %d, want 1 (Run must publish the fixture)", jobs)
	}
}
