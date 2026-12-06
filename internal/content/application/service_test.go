package application

import (
	"context"
	"errors"
	"testing"

	"github.com/d3l4var/Newsavar/internal/content/domain"
)

type fakeArticles struct{ image string }

func (f fakeArticles) GetForGeneration(context.Context, int64) (Article, error) {
	return Article{ID: 1, Title: "T", Body: "B", ImageURL: f.image}, nil
}

type fakeProfiles struct{}

func (fakeProfiles) GetProfile(context.Context, int64) (domain.Profile, error) {
	return domain.Profile{Name: "p", SystemPrompt: "sys", UserPrompt: "{{title}} {{body}}", MaxTokens: 100}, nil
}

type fakeGen struct {
	err      error
	override *domain.Generation
}

func (f fakeGen) Generate(context.Context, string, string, int) (domain.Generation, error) {
	if f.err != nil {
		return domain.Generation{}, f.err
	}
	if f.override != nil {
		return *f.override, nil
	}
	return domain.Generation{Title: "عنوان تازه", Body: "متن کامل فارسی خبر برای تست.", PoliticalView: "تحلیل سیاسی به فارسی.", MilitaryView: "تحلیل نظامی به فارسی.", EconomicView: "تحلیل اقتصادی به فارسی."}, nil
}

type fakeOutputs struct {
	got bool
}

func (f *fakeOutputs) CreateOutput(context.Context, int64, int64, string, string, string, string, string) (int64, error) {
	f.got = true
	return 42, nil
}
func TestGenerateRequiresSourceImage(t *testing.T) {
	out := &fakeOutputs{}
	s := WorkflowService{Articles: fakeArticles{}, Profiles: fakeProfiles{}, Generator: fakeGen{}, Outputs: out}
	if _, err := s.Generate(context.Background(), 1, 1); err == nil {
		t.Fatal("expected image gate")
	}
	if out.got {
		t.Fatal("output must not be written")
	}
}
func TestGenerateCreatesOutput(t *testing.T) {
	out := &fakeOutputs{}
	s := WorkflowService{Articles: fakeArticles{image: "https://example.test/x.jpg"}, Profiles: fakeProfiles{}, Generator: fakeGen{}, Outputs: out}
	id, err := s.Generate(context.Background(), 1, 1)
	if err != nil || id != 42 || !out.got {
		t.Fatalf("id=%d err=%v got=%v", id, err, out.got)
	}
}
func TestGeneratorErrorStopsOutput(t *testing.T) {
	out := &fakeOutputs{}
	s := WorkflowService{Articles: fakeArticles{image: "https://example.test/x.jpg"}, Profiles: fakeProfiles{}, Generator: fakeGen{err: errors.New("x")}, Outputs: out}
	if _, err := s.Generate(context.Background(), 1, 1); err == nil || out.got {
		t.Fatal("generation error should block output")
	}
}

// TestNonPersianOutputIsRejected guards the Persian-only site/Telegram rule:
// a model that answers in English must never reach the site or a channel.
func TestNonPersianOutputIsRejected(t *testing.T) {
	out := &fakeOutputs{}
	gen := fakeGen{override: &domain.Generation{Title: "English headline", Body: "English body text.", PoliticalView: "x", MilitaryView: "y", EconomicView: "z"}}
	s := WorkflowService{Articles: fakeArticles{image: "https://example.test/x.jpg"}, Profiles: fakeProfiles{}, Generator: gen, Outputs: out}
	_, err := s.Generate(context.Background(), 1, 1)
	if err == nil || out.got {
		t.Fatalf("expected Persian gate error, got err=%v out.got=%v", err, out.got)
	}
}
