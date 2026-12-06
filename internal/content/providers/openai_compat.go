package providers

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/rand"
	"net"
	"net/http"
	"strings"
	"time"

	contentdomain "github.com/d3l4var/Newsavar/internal/content/domain"
)

type OpenAICompatible struct {
	BaseURL string
	APIKey  string
	Model   string
	HTTP    *http.Client
}

func NewOpenAICompatible(baseURL, apiKey, model string) *OpenAICompatible {
	return &OpenAICompatible{BaseURL: strings.TrimRight(baseURL, "/"), APIKey: strings.TrimSpace(apiKey), Model: strings.TrimSpace(model), HTTP: &http.Client{Timeout: providerTimeout}}
}

// ErrInvalidJSONOutput reports a model response that is not a parseable JSON object.
// Truncated responses (token budget exhausted mid-object) are the most common cause,
// so Generate retries once with a larger budget before surfacing this error.
var ErrInvalidJSONOutput = errors.New("model output is not valid JSON")

// ErrEmptyOutput reports a response with no content at all. With a reasoning
// model this means the token budget was consumed by reasoning tokens
// (finish_reason=length), so it is retried exactly like a truncation.
var ErrEmptyOutput = errors.New("model returned no content")

// maxTokenCeiling caps the retry budget so a misbehaving model cannot cause unbounded
// token consumption.
const maxTokenCeiling = 8192

// maxGenerateAttempts bounds the total tries (truncation retry + transient
// retries) so a broken provider cannot spin forever.
const maxGenerateAttempts = 4

// transientBackoff is the base delay between transient-network retries; the
// jitter keeps a fleet of workers from retrying in lockstep.
var transientBackoff = time.Second

// The provider runs a reasoning model: a real Persian rewrite spends ~2500 of
// its ~3000 completion tokens on reasoning and takes ~140s end to end, so a 60s
// client timeout failed every single generation.
var providerTimeout = 200 * time.Second

// generateBudget bounds the whole Generate call (all attempts together) when the
// caller supplied no deadline, so one slow article cannot stall the driver for
// attempts x timeout.
var generateBudget = 300 * time.Second

func (p *OpenAICompatible) Generate(ctx context.Context, systemPrompt, userPrompt string, maxTokens int) (contentdomain.Generation, error) {
	if p.BaseURL == "" || p.APIKey == "" || p.Model == "" {
		return contentdomain.Generation{}, fmt.Errorf("AI provider configuration is incomplete")
	}
	if _, ok := ctx.Deadline(); !ok {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, generateBudget)
		defer cancel()
	}
	budget := maxTokens
	if budget <= 0 {
		budget = 1024
	}
	var gen contentdomain.Generation
	var err error
	truncationRetried := false
	for attempt := 0; attempt < maxGenerateAttempts; attempt++ {
		gen, err = p.generateOnce(ctx, systemPrompt, userPrompt, budget)
		if err == nil {
			return gen, nil
		}
		// Invalid JSON is almost always truncation: retry once with headroom
		// before failing (a second truncation means the model cannot fit it).
		if (errors.Is(err, ErrInvalidJSONOutput) || errors.Is(err, ErrEmptyOutput)) && !truncationRetried && budget < maxTokenCeiling {
			truncationRetried = true
			budget = min(budget*2, maxTokenCeiling)
			continue
		}
		// Transport blips and provider 5xx are retried with exponential backoff,
		// mirroring the Telegram publisher path. Without this a single DNS blip or
		// gateway timeout lost a whole article until the next driver tick.
		if isTransientProviderError(err) && attempt < maxGenerateAttempts-1 {
			wait := transientBackoff << attempt
			wait += time.Duration(rand.Int63n(int64(transientBackoff)))
			select {
			case <-time.After(wait):
			case <-ctx.Done():
				return contentdomain.Generation{}, ctx.Err()
			}
			continue
		}
		return contentdomain.Generation{}, err
	}
	return contentdomain.Generation{}, err
}

// isTransientProviderError reports whether an error is worth retrying: network
// timeouts/refusals, DNS failures, truncated bodies and provider 5xx responses.
func isTransientProviderError(err error) bool {
	if err == nil {
		return false
	}
	var ne net.Error
	if errors.As(err, &ne) && (ne.Timeout() || ne.Temporary()) {
		return true
	}
	msg := err.Error()
	for _, needle := range []string{"no such host", "connection refused", "connection reset", "i/o timeout", "EOF", "AI provider HTTP 5"} {
		if strings.Contains(msg, needle) {
			return true
		}
	}
	return false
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
			FinishReason string `json:"finish_reason"`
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
		return empty, fmt.Errorf("%w (finish_reason=%s)", ErrEmptyOutput, out.Choices[0].FinishReason)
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

// ModelInfo names the provider and model so the caller can record which model
// produced an output (application.ModelInfoReporter).
func (p *OpenAICompatible) ModelInfo() (provider, model string) {
	return "openai-compatible", p.Model
}
