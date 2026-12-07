package main

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/d3l4var/Newsavar/internal/collector"
	"github.com/d3l4var/Newsavar/internal/collector/domain"
	"github.com/d3l4var/Newsavar/internal/collector/rss"
)

// Retry cadence; variables so tests can shrink them.
var (
	retryEvery  = time.Minute
	retryWindow = 10 * time.Minute
)

// newFeedCollector builds and validates a collector for one source. A variable
// so tests can exercise the retry loop without a reachable public feed.
var newFeedCollector = func(ctx context.Context, f feedSource) (domain.Collector, error) {
	c, err := rss.NewWithContext(ctx, rss.Config{Name: f.slug, FeedURL: f.feed, AllowPageImageFallback: true})
	if err != nil {
		return nil, err
	}
	return c, nil
}

// retrySkippedFeeds re-validates the sources whose DNS lookup failed at boot.
// The container resolver is flaky, and a source dropped at startup used to stay
// uncollected until the next restart even though it was reachable a minute
// later. Retries stop after retryWindow or when the context is cancelled.
func retrySkippedFeeds(ctx context.Context, registry *collector.Registry, initial []feedSource, mu *sync.Mutex) {
	deadline := time.Now().Add(retryWindow)
	ticker := time.NewTicker(retryEvery)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
		if time.Now().After(deadline) {
			mu.Lock()
			remaining := len(initial)
			mu.Unlock()
			log.Printf("collector wiring: %d source(s) still unreachable after %s; giving up until restart", remaining, retryWindow)
			return
		}
		mu.Lock()
		pending := append([]feedSource(nil), initial...)
		mu.Unlock()

		var still []feedSource
		for _, f := range pending {
			if _, exists := registry.Get(f.slug); exists {
				continue
			}
			vctx, cancel := context.WithTimeout(ctx, 5*time.Second)
			c, err := newFeedCollector(vctx, f)
			cancel()
			if err != nil {
				still = append(still, f)
				continue
			}
			if err := registry.Register(c); err != nil {
				log.Printf("rss collector %s not registered on retry: %v", f.slug, err)
				continue
			}
			log.Printf("rss collector %s registered on retry", f.slug)
		}
		mu.Lock()
		initial = still
		done := len(still) == 0
		mu.Unlock()
		if done {
			return
		}
	}
}
