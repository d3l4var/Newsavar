package application

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/d3l4var/Newsavar/internal/content/domain"
)

type Article struct {
	ID       int64
	Title    string
	Body     string
	ImageURL string
}

type ArticleStore interface {
	GetForGeneration(ctx context.Context, articleID int64) (Article, error)
}

type ProfileStore interface {
	GetProfile(ctx context.Context, profileID int64) (domain.Profile, error)
}

type WorkflowGenerator interface {
	Generate(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (domain.Generation, error)
}

type OutputStore interface {
	CreateOutput(ctx context.Context, articleID, profileID int64, title, body, politicalView, militaryView, economicView string) (int64, error)
}

// ModelInfoReporter is an optional extension of WorkflowGenerator: when the
// generator can name itself, the output row records which model served it.
type ModelInfoReporter interface {
	ModelInfo() (provider, model string)
}

// GenerationMetadataStore is an optional extension of OutputStore. Recording the
// model call's start/finish and the model name is what makes provider latency
// (and a timeout that is shorter than the real generation time) visible in the
// database instead of only in the journal.
type GenerationMetadataStore interface {
	SetGenerationMetadata(ctx context.Context, outputID int64, started, finished time.Time, provider, model string) error
}

type WorkflowService struct {
	Articles  ArticleStore
	Profiles  ProfileStore
	Generator WorkflowGenerator
	Outputs   OutputStore
}

func (s WorkflowService) Generate(ctx context.Context, articleID, profileID int64) (int64, error) {
	if articleID <= 0 || profileID <= 0 {
		return 0, fmt.Errorf("articleID and profileID are required")
	}
	a, err := s.Articles.GetForGeneration(ctx, articleID)
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(a.ImageURL) == "" {
		return 0, fmt.Errorf("content generation blocked: source image is missing")
	}
	p, err := s.Profiles.GetProfile(ctx, profileID)
	if err != nil {
		return 0, err
	}
	if strings.TrimSpace(p.Name) == "" || strings.TrimSpace(p.SystemPrompt) == "" || strings.TrimSpace(p.UserPrompt) == "" {
		return 0, fmt.Errorf("content profile is incomplete")
	}
	if s.Generator == nil || s.Outputs == nil {
		return 0, fmt.Errorf("content generator/output store is required")
	}
	userPrompt := strings.ReplaceAll(p.UserPrompt, "{{title}}", a.Title)
	userPrompt = strings.ReplaceAll(userPrompt, "{{body}}", a.Body)
	userPrompt = strings.ReplaceAll(userPrompt, "{{source_image_url}}", a.ImageURL)
	started := time.Now()
	gen, err := s.Generator.Generate(ctx, p.SystemPrompt, userPrompt, p.MaxTokens)
	finished := time.Now()
	if err != nil {
		return 0, err
	}
	// Persian-only gate: unpublishable English (or mixed) rewrites are dropped
	// before they can reach the site or any Telegram channel; the driver retries
	// the article later. This is what keeps every page in Persian. Legacy view
	// fields are still checked when a profile happens to fill them.
	if !gen.Valid() || !domain.IsPersianText(gen.Title) || !domain.IsPersianText(gen.Body) {
		return 0, fmt.Errorf("%w: title and body must be Persian", domain.ErrNotPersian)
	}
	for name, v := range map[string]string{
		"political_view": gen.PoliticalView,
		"military_view":  gen.MilitaryView,
		"economic_view":  gen.EconomicView,
	} {
		if strings.TrimSpace(v) != "" && !domain.IsPersianText(v) {
			return 0, fmt.Errorf("%w: %s must be Persian", domain.ErrNotPersian, name)
		}
	}
	id, err := s.Outputs.CreateOutput(ctx, articleID, profileID, gen.Title, gen.Body, gen.PoliticalView, gen.MilitaryView, gen.EconomicView)
	if err != nil {
		return 0, err
	}
	// Best effort: bookkeeping must never fail a published-quality output.
	if ms, ok := s.Outputs.(GenerationMetadataStore); ok {
		provider, model := "", ""
		if mi, ok := s.Generator.(ModelInfoReporter); ok {
			provider, model = mi.ModelInfo()
		}
		_ = ms.SetGenerationMetadata(ctx, id, started, finished, provider, model)
	}
	return id, nil
}
