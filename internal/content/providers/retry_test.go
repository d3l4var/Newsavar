package providers

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

// fastBackoff shrinks the transient retry delay so tests stay quick, and
// restores the production value afterwards.
func fastBackoff(t *testing.T) {
	t.Helper()
	old := transientBackoff
	transientBackoff = time.Millisecond
	t.Cleanup(func() { transientBackoff = old })
}

// TestGenerateRetriesProvider5xx covers the failure mode that dominated the
// journal: a gateway/DNS blip on the AI provider used to lose the article
// outright, because only truncated JSON was ever retried.
func TestGenerateRetriesProvider5xx(t *testing.T) {
	fastBackoff(t)
	var calls int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		if calls < 3 {
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write([]byte(`{"error":"bad gateway"}`))
			return
		}
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"T\",\"body\":\"B\"}"}}]}`))
	}))
	defer ts.Close()

	p := NewOpenAICompatible(ts.URL, "key", "model")
	gen, err := p.Generate(context.Background(), "system", "user", 100)
	if err != nil {
		t.Fatalf("expected transient retries to recover: %v", err)
	}
	if gen.Title != "T" || gen.Body != "B" {
		t.Fatalf("unexpected output %+v", gen)
	}
	if calls != 3 {
		t.Fatalf("expected 3 calls (two retries), got %d", calls)
	}
}

// TestGenerateDoesNotRetryClientError: a 4xx is a configuration/prompt problem,
// so retrying would only burn quota.
func TestGenerateDoesNotRetryClientError(t *testing.T) {
	fastBackoff(t)
	var calls int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusBadRequest)
		_, _ = w.Write([]byte(`{"error":"invalid model"}`))
	}))
	defer ts.Close()

	p := NewOpenAICompatible(ts.URL, "key", "model")
	if _, err := p.Generate(context.Background(), "system", "user", 100); err == nil {
		t.Fatal("expected error")
	}
	if calls != 1 {
		t.Fatalf("expected a single call for a 4xx, got %d", calls)
	}
}

// TestGenerateStopsAfterTransientBudget: persistent 5xx must end after
// maxGenerateAttempts rather than retrying forever.
func TestGenerateStopsAfterTransientBudget(t *testing.T) {
	fastBackoff(t)
	var calls int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer ts.Close()

	p := NewOpenAICompatible(ts.URL, "key", "model")
	if _, err := p.Generate(context.Background(), "system", "user", 100); err == nil {
		t.Fatal("expected error")
	}
	if calls != maxGenerateAttempts {
		t.Fatalf("expected %d calls, got %d", maxGenerateAttempts, calls)
	}
}

// TestGenerateHonoursContextCancellation: the backoff wait must not outlive the
// caller's context.
func TestGenerateHonoursContextCancellation(t *testing.T) {
	old := transientBackoff
	transientBackoff = 5 * time.Second
	t.Cleanup(func() { transientBackoff = old })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusBadGateway)
	}))
	defer ts.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 100*time.Millisecond)
	defer cancel()
	p := NewOpenAICompatible(ts.URL, "key", "model")
	start := time.Now()
	if _, err := p.Generate(ctx, "system", "user", 100); err == nil {
		t.Fatal("expected error")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Generate ignored context cancellation, took %s", elapsed)
	}
}

// TestGenerateRespectsTotalBudget: retries must not multiply the caller's worst
// case. A provider that hangs until the client timeout would otherwise stall the
// single-threaded driver for attempts x timeout.
func TestGenerateRespectsTotalBudget(t *testing.T) {
	oldBudget, oldBackoff := generateBudget, transientBackoff
	generateBudget = 300 * time.Millisecond
	transientBackoff = 10 * time.Millisecond
	t.Cleanup(func() { generateBudget = oldBudget; transientBackoff = oldBackoff })

	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-r.Context().Done():
		case <-time.After(5 * time.Second):
		}
	}))
	defer ts.Close()

	p := NewOpenAICompatible(ts.URL, "key", "model")
	start := time.Now()
	if _, err := p.Generate(context.Background(), "system", "user", 100); err == nil {
		t.Fatal("expected error from a hanging provider")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("Generate exceeded its budget: %s", elapsed)
	}
}
