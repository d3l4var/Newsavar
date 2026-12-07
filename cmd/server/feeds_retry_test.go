package main

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/d3l4var/Newsavar/internal/collector"
	"github.com/d3l4var/Newsavar/internal/collector/domain"
)

type stubCollector struct{ name string }

func (s stubCollector) Name() string { return s.name }
func (s stubCollector) Collect(context.Context) ([]domain.Item, error) {
	return nil, nil
}

// TestRetrySkippedFeedsRegistersReachableSource: a source dropped at boot because
// the resolver blipped must come back without a restart, while one that keeps
// failing validation stays out.
func TestRetrySkippedFeedsRegistersReachableSource(t *testing.T) {
	oldEvery, oldWindow, oldNew := retryEvery, retryWindow, newFeedCollector
	retryEvery, retryWindow = 10*time.Millisecond, 500*time.Millisecond
	newFeedCollector = func(_ context.Context, f feedSource) (domain.Collector, error) {
		if f.slug == "poisoned" {
			return nil, errors.New("blocked address")
		}
		return stubCollector{name: f.slug}, nil
	}
	t.Cleanup(func() { retryEvery, retryWindow, newFeedCollector = oldEvery, oldWindow, oldNew })

	registry := collector.NewRegistry()
	var mu sync.Mutex
	skipped := []feedSource{
		{slug: "reachable", feed: "https://example.test/feed"},
		{slug: "poisoned", feed: "http://127.0.0.1/feed"},
	}
	original := len(skipped)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan struct{})
	go func() { retrySkippedFeeds(ctx, registry, skipped, &mu); close(done) }()

	deadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(deadline) {
		if _, ok := registry.Get("reachable"); ok {
			break
		}
		time.Sleep(5 * time.Millisecond)
	}
	if _, ok := registry.Get("reachable"); !ok {
		t.Fatal("reachable source was not registered on retry")
	}
	if _, ok := registry.Get("poisoned"); ok {
		t.Fatal("a source that fails validation must never be registered")
	}
	// The loop must not mutate the caller's slice.
	if len(skipped) != original {
		t.Fatalf("caller's slice mutated: %v", skipped)
	}
	<-done
}
