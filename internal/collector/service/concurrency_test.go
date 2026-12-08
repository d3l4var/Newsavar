package service

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/d3l4var/Newsavar/internal/collector"
	collectordomain "github.com/d3l4var/Newsavar/internal/collector/domain"
	mediadomain "github.com/d3l4var/Newsavar/internal/media/domain"
)

// slowFeed yields many items; every image "download" (ValidateRemote) sleeps, so
// the run's wall time shows whether items are processed serially or in parallel.
type slowFeed struct{ n int }

func (slowFeed) Name() string { return "source" }
func (f slowFeed) Collect(context.Context) ([]collectordomain.Item, error) {
	items := make([]collectordomain.Item, f.n)
	for i := range items {
		items[i] = collectordomain.Item{Image: mediadomain.SourceImage{URL: "https://example.com/a.jpg", Valid: true}}
	}
	return items, nil
}

type slowCheck struct{ delay time.Duration }

func (c slowCheck) ValidateRemote(_ context.Context, img mediadomain.SourceImage) (mediadomain.SourceImage, error) {
	time.Sleep(c.delay)
	return img, nil
}

type countingSources struct {
	mu sync.Mutex
	n  int
}

func (c *countingSources) GetID(context.Context, string) (int64, error) { return 1, nil }
func (c *countingSources) UpsertArticle(_ context.Context, _ int64, _ collectordomain.Item) (int64, bool, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.n++
	return int64(c.n), true, nil
}

type noopImages struct{}

func (noopImages) Upsert(context.Context, int64, mediadomain.SourceImage) error { return nil }

// TestRunProcessesItemsConcurrently guards the collector's throughput: a feed
// with many images used to take ~7 minutes per run (426s measured), longer than
// its own schedule, because every image was fetched one after another.
func TestRunProcessesItemsConcurrently(t *testing.T) {
	const (
		items = 12
		delay = 100 * time.Millisecond
	)
	r := collector.NewRegistry()
	if err := r.Register(slowFeed{n: items}); err != nil {
		t.Fatal(err)
	}
	svc := Service{Registry: r, Sources: &countingSources{}, Images: noopImages{}, ImageCheck: slowCheck{delay: delay}}

	start := time.Now()
	got, err := svc.Run(context.Background(), "source")
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if got.ItemsStored != items {
		t.Fatalf("ItemsStored = %d, want %d", got.ItemsStored, items)
	}
	// Serial would be 1.2s; with itemConcurrency=6 it is ~200ms. Allow a wide
	// margin for CI noise while still failing on a serial implementation.
	if limit := time.Duration(items) * delay / 2; elapsed > limit {
		t.Fatalf("items look serial: %s for %d items (limit %s)", elapsed, items, limit)
	}
}
