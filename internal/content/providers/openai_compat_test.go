package providers

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestOpenAICompatibleRequiresJSONObject(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"not-json"}}]}`))
	}))
	defer ts.Close()
	p := NewOpenAICompatible(ts.URL, "key", "model")
	_, err := p.Generate(context.Background(), "system", "user", 100)
	if err == nil {
		t.Fatal("expected structured-output error")
	}
	if !errors.Is(err, ErrInvalidJSONOutput) {
		t.Fatalf("expected ErrInvalidJSONOutput, got %v", err)
	}
}
func TestOpenAICompatibleParsesJSONObject(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"T\",\"body\":\"B\",\"political_view\":\"P\",\"military_view\":\"M\",\"economic_view\":\"E\"}"}}]}`))
	}))
	defer ts.Close()
	p := NewOpenAICompatible(ts.URL, "key", "model")
	gen, err := p.Generate(context.Background(), "system", "user", 100)
	if err != nil || gen.Title != "T" || gen.Body != "B" || gen.PoliticalView != "P" || gen.MilitaryView != "M" || gen.EconomicView != "E" {
		t.Fatalf("%+v %v", gen, err)
	}
}

// TestGenerateRetriesTruncatedJSON covers the real failure mode seen with
// token-hungry languages (e.g. Persian): the model exhausts max_tokens mid-object,
// the JSON parse fails, and Generate must retry once with a larger budget.
func TestGenerateRetriesTruncatedJSON(t *testing.T) {
	var calls int
	var budgets []int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		defer r.Body.Close()
		var req struct {
			MaxTokens int `json:"max_tokens"`
		}
		data, err := io.ReadAll(r.Body)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(data, &req); err != nil {
			t.Fatal(err)
		}
		budgets = append(budgets, req.MaxTokens)
		w.Header().Set("content-type", "application/json")
		if calls == 1 {
			// Truncated mid-object: `{"title":"T","body":"B` has no closing brace.
			_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"T\",\"body\":\"B"}}]}`))
			return
		}
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"T2\",\"body\":\"B2\",\"political_view\":\"P2\",\"military_view\":\"M2\",\"economic_view\":\"E2\"}"}}]}`))
	}))
	defer ts.Close()
	p := NewOpenAICompatible(ts.URL, "key", "model")
	gen, err := p.Generate(context.Background(), "system", "user", 600)
	if err != nil {
		t.Fatalf("expected retry to succeed: %v", err)
	}
	if gen.Title != "T2" || gen.Body != "B2" {
		t.Fatalf("unexpected output %+v", gen)
	}
	if calls != 2 {
		t.Fatalf("expected exactly 2 calls, got %d", calls)
	}
	if len(budgets) != 2 || budgets[1] <= budgets[0] {
		t.Fatalf("retry must raise max_tokens, budgets=%v", budgets)
	}
}

// TestGenerateStopsAfterOneRetry ensures a persistently malformed model output
// fails fast instead of looping through ever-growing budgets.
func TestGenerateStopsAfterOneRetry(t *testing.T) {
	var calls int
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"still-not-json"}}]}`))
	}))
	defer ts.Close()
	p := NewOpenAICompatible(ts.URL, "key", "model")
	if _, err := p.Generate(context.Background(), "system", "user", 100); err == nil {
		t.Fatal("expected error")
	}
	if calls != 2 {
		t.Fatalf("expected 2 calls (initial + one retry), got %d", calls)
	}
}

// TestOpenAICompatibleAcceptsTitleBodyOnly pins the post-025 contract: the
// editorial prompt asks for exactly {title, body} and the retired view keys may
// be absent without failing the parse.
func TestOpenAICompatibleAcceptsTitleBodyOnly(t *testing.T) {
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("content-type", "application/json")
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":"{\"title\":\"تیتر\",\"body\":\"متن خبر\"}"}}]}`))
	}))
	defer ts.Close()
	p := NewOpenAICompatible(ts.URL, "key", "model")
	gen, err := p.Generate(context.Background(), "system", "user", 100)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if gen.Title != "تیتر" || gen.Body != "متن خبر" {
		t.Fatalf("unexpected output %+v", gen)
	}
	if gen.PoliticalView != "" || gen.MilitaryView != "" || gen.EconomicView != "" {
		t.Fatalf("retired views must stay empty: %+v", gen)
	}
}
