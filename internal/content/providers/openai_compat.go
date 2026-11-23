package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	contentdomain "example.com/news-platform/internal/content/domain"
)

type OpenAICompatible struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
}

func NewOpenAICompatible(baseURL, apiKey, model string) *OpenAICompatible {
	return &OpenAICompatible{BaseURL: strings.TrimRight(baseURL, "/"), APIKey: strings.TrimSpace(apiKey), Model: strings.TrimSpace(model), HTTP: &http.Client{Timeout: 60 * time.Second}}
}

// ErrInvalidJSONOutput reports a model response that is not a parseable JSON object.
// Truncated responses (token budget exhausted mid-object) are the most common cause,
// so Generate retries once with a larger budget before surfacing this error.
var ErrInvalidJSONOutput = errors.New("model output is not valid JSON")

// maxTokenCeiling caps the retry budget so a misbehaving model cannot cause unbounded
// token consumption.
const maxTokenCeiling = 4096

func (p *OpenAICompatible) Generate(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (contentdomain.Generation, error) {
	if p.BaseURL == "" || p.APIKey == "" || p.Model == "" {
		return contentdomain.Generation{}, fmt.Errorf("AI provider configuration is incomplete")
	}
	budget := maxTokens
	if budget <= 0 {
		budget = 1024
	}
	var gen contentdomain.Generation
	var err error
	for attempt := 0; attempt < 2; attempt++ {
		gen, err = p.generateOnce(ctx, systemPrompt, userPrompt, budget)
		if err == nil {
			return gen, nil
		}
		if !errors.Is(err, ErrInvalidJSONOutput) || budget >= maxTokenCeiling {
			return contentdomain.Generation{}, err
		}
		// Invalid JSON is almost always truncation: retry with headroom before failing.
		budget = min(budget*2, maxTokenCeiling)
	}
	return contentdomain.Generation{}, err
}

func (p *OpenAICompatible) generateOnce(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (contentdomain.Generation, error) {
	var empty contentdomain.Generation
	body := map[string]any{
		"model":       p.Model,
		"messages":    []map[string]string{{"role": "system", "content": systemPrompt}, {"role": "user", "content": userPrompt}},
		"temperature": 0.2,
	}
	if maxTokens > 0 {
		body["max_tokens"] = maxTokens
	}
	raw, err := json.Marshal(body)
	if err != nil {
		return empty, err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, p.BaseURL+"/chat/completions", bytes.NewReader(raw))
	if err != nil {
		return empty, err
	}
	req.Header.Set("Authorization", "Bearer "+p.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := p.HTTP.Do(req)
	if err != nil {
		return empty, err
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return empty, err
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return empty, fmt.Errorf("AI provider HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(data)))
	}
	var out struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(data, &out); err != nil {
		return empty, fmt.Errorf("AI provider response: %w", err)
	}
	if len(out.Choices) == 0 {
		return empty, fmt.Errorf("AI provider returned no choices")
	}
	content := strings.TrimSpace(out.Choices[0].Message.Content)
	if content == "" {
		return empty, fmt.Errorf("AI provider returned empty content")
	}
	var obj struct {
		Title         string `json:"title"`
		Body          string `json:"body"`
		PoliticalView string `json:"political_view"`
		MilitaryView  string `json:"military_view"`
		EconomicView  string `json:"economic_view"`
	}
	if err := json.Unmarshal([]byte(content), &obj); err != nil {
		return empty, fmt.Errorf("%w: %v", ErrInvalidJSONOutput, err)
	}
	if strings.TrimSpace(obj.Title) == "" || strings.TrimSpace(obj.Body) == "" {
		return empty, fmt.Errorf("model output must contain non-empty title and body")
	}
	return contentdomain.Generation{
		Title:         strings.TrimSpace(obj.Title),
		Body:          strings.TrimSpace(obj.Body),
		PoliticalView: strings.TrimSpace(obj.PoliticalView),
		MilitaryView:  strings.TrimSpace(obj.MilitaryView),
		EconomicView:  strings.TrimSpace(obj.EconomicView),
	}, nil
}
