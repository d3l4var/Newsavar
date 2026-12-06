package application

import (
	"context"
	"fmt"
	"strings"

	"github.com/d3l4var/Newsavar/internal/content/domain"
	"github.com/d3l4var/Newsavar/internal/content/prompt"
)

type Generator interface {
	Generate(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (domain.Generation, error)
}

type Service struct {
	Generator Generator
	Renderer  prompt.Renderer
}

func (s Service) Generate(ctx context.Context, profile domain.Profile, variables map[string]string, maxChars int) (domain.Output, error) {
	if s.Generator == nil {
		return domain.Output{}, fmt.Errorf("content generator is required")
	}
	system, user, err := s.Renderer.RenderWithVars(profile.SystemPrompt, profile.UserPrompt, variables)
	if err != nil {
		return domain.Output{}, err
	}
	gen, err := s.Generator.Generate(ctx, system, user, profile.MaxTokens)
	if err != nil {
		return domain.Output{}, err
	}
	out := domain.Output{
		Title:         strings.TrimSpace(gen.Title),
		Body:          strings.TrimSpace(gen.Body),
		PoliticalView: strings.TrimSpace(gen.PoliticalView),
		MilitaryView:  strings.TrimSpace(gen.MilitaryView),
		EconomicView:  strings.TrimSpace(gen.EconomicView),
	}
	if maxChars > 0 && len([]rune(out.Body)) > maxChars {
		return domain.Output{}, fmt.Errorf("generated body exceeds limit")
	}
	return out, nil
}
