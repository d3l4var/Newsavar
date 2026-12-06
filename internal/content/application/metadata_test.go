package application

import (
	"context"
	"testing"
	"time"

	"github.com/d3l4var/Newsavar/internal/content/domain"
)

// metaOutputs is a fakeOutputs that also reports generation metadata, the way
// repository.Repository does.
type metaOutputs struct {
	fakeOutputs
	called            bool
	started, finished time.Time
	provider, model   string
}

func (m *metaOutputs) SetGenerationMetadata(_ context.Context, _ int64, started, finished time.Time, provider, model string) error {
	m.called = true
	m.started, m.finished, m.provider, m.model = started, finished, provider, model
	return nil
}

// metaGen names itself, the way providers.OpenAICompatible does.
type metaGen struct{ fakeGen }

func (metaGen) ModelInfo() (string, string) { return "openai-compatible", "deepseek-v4" }

// TestGenerateRecordsModelMetadata: the output row must carry which model served
// it and how long the call took, so provider latency is queryable. A 60s client
// timeout against a ~140s reasoning model was invisible until this existed.
func TestGenerateRecordsModelMetadata(t *testing.T) {
	out := &metaOutputs{}
	s := WorkflowService{
		Articles:  fakeArticles{image: "https://example.test/i.jpg"},
		Profiles:  fakeProfiles{},
		Generator: metaGen{},
		Outputs:   out,
	}
	id, err := s.Generate(context.Background(), 1, 1)
	if err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if id != 42 {
		t.Fatalf("id = %d, want 42", id)
	}
	if !out.called {
		t.Fatal("SetGenerationMetadata was not called")
	}
	if out.provider != "openai-compatible" || out.model != "deepseek-v4" {
		t.Fatalf("provider/model = %q/%q", out.provider, out.model)
	}
	if out.started.IsZero() || out.finished.Before(out.started) {
		t.Fatalf("bad timestamps: %v -> %v", out.started, out.finished)
	}
}

// TestGenerateWithoutMetadataStoreStillWorks: the metadata hook is optional, so a
// store that does not implement it must keep working.
func TestGenerateWithoutMetadataStoreStillWorks(t *testing.T) {
	out := &fakeOutputs{}
	s := WorkflowService{
		Articles:  fakeArticles{image: "https://example.test/i.jpg"},
		Profiles:  fakeProfiles{},
		Generator: fakeGen{},
		Outputs:   out,
	}
	if _, err := s.Generate(context.Background(), 1, 1); err != nil {
		t.Fatalf("Generate: %v", err)
	}
	if !out.got {
		t.Fatal("CreateOutput was not called")
	}
}

// TestGenerateRejectsNonPersianOutput keeps the Persian-only gate covered on the
// path that also records metadata.
func TestGenerateRejectsNonPersianOutput(t *testing.T) {
	gen := metaGen{fakeGen{override: &domain.Generation{Title: "English title", Body: "English body"}}}
	out := &metaOutputs{}
	s := WorkflowService{
		Articles:  fakeArticles{image: "https://example.test/i.jpg"},
		Profiles:  fakeProfiles{},
		Generator: gen,
		Outputs:   out,
	}
	if _, err := s.Generate(context.Background(), 1, 1); err == nil {
		t.Fatal("expected the Persian gate to reject the output")
	}
	if out.called {
		t.Fatal("metadata must not be recorded for a rejected output")
	}
}
