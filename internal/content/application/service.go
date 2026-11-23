package application

import (
	"context"
	"fmt"
	"strings"

	"example.com/news-platform/internal/content/domain"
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
	gen, err := s.Generator.Generate(ctx, p.SystemPrompt, userPrompt, p.MaxTokens)
	if err != nil {
		return 0, err
	}
	// Persian-only gate: unpublishable English (or mixed) rewrites are dropped
	// before they can reach the site or any Telegram channel; the driver retries
	// the article later. This is what keeps every page in Persian. The three
	// institutional views must be Persian too — they render on the site.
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
	return s.Outputs.CreateOutput(ctx, articleID, profileID, gen.Title, gen.Body, gen.PoliticalView, gen.MilitaryView, gen.EconomicView)
}
