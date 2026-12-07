package rss

import (
	"context"
	"testing"
	"time"
)

// TestNewWithContextHonoursDeadline: construction validates the feed URL, and a
// hung resolver must not block startup — the caller's deadline has to win.
func TestNewWithContextHonoursDeadline(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	start := time.Now()
	if _, err := NewWithContext(ctx, Config{Name: "x", FeedURL: "https://example.test/feed"}); err == nil {
		t.Fatal("expected an error from a cancelled context")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("NewWithContext ignored the deadline: %s", elapsed)
	}
}
