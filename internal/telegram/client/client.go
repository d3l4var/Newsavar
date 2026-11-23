package client

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"time"
)

type APIError struct {
	Code        int
	Description string
	RetryAfter  time.Duration
	Retryable   bool
}

func (e *APIError) Error() string {
	if e.RetryAfter > 0 {
		return fmt.Sprintf("telegram API %d: %s (retry after %s)", e.Code, e.Description, e.RetryAfter)
	}
	return fmt.Sprintf("telegram API %d: %s", e.Code, e.Description)
}

type Sender interface {
	SendPhoto(ctx context.Context, chatID, photoURL, localPath, caption string) (int64, error)
	SendMessage(ctx context.Context, chatID, text string) (int64, error)
}
type Client struct {
	BaseURL, Token string
	HTTP           *http.Client
	ParseMode      string
}

func New(token string) *Client {
	return &Client{BaseURL: "https://api.telegram.org", Token: strings.TrimSpace(token), HTTP: &http.Client{Timeout: 20 * time.Second}, ParseMode: "HTML"}
}

type apiResponse struct {
	OK     bool
	Result struct {
		MessageID int64 `json:"message_id"`
	} `json:"result"`
	ErrorCode   int    `json:"error_code"`
	Description string `json:"description"`
	Parameters  struct {
		RetryAfter int `json:"retry_after"`
	} `json:"parameters"`
}

func (c *Client) call(ctx context.Context, method string, form url.Values) (apiResponse, error) {
	if c.Token == "" {
		return apiResponse{}, fmt.Errorf("telegram bot token is required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/bot"+c.Token+"/"+method, bytes.NewBufferString(form.Encode()))
	if err != nil {
		return apiResponse{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return apiResponse{}, &TransportError{Err: err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return apiResponse{}, err
	}
	var out apiResponse
	if err := json.Unmarshal(data, &out); err != nil {
		if resp.StatusCode >= 500 {
			return apiResponse{}, &APIError{Code: resp.StatusCode, Description: strings.TrimSpace(string(data)), Retryable: true}
		}
		return apiResponse{}, fmt.Errorf("telegram response: %w", err)
	}
	if !out.OK {
		retryable := out.ErrorCode == 429 || out.ErrorCode >= 500
		var wait time.Duration
		if out.Parameters.RetryAfter > 0 {
			wait = time.Duration(out.Parameters.RetryAfter) * time.Second
		}
		return out, &APIError{Code: out.ErrorCode, Description: out.Description, RetryAfter: wait, Retryable: retryable}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return out, &APIError{Code: resp.StatusCode, Description: fmt.Sprintf("unexpected HTTP status %d", resp.StatusCode), Retryable: resp.StatusCode >= 500}
	}
	return out, nil
}
func (c *Client) SendPhoto(ctx context.Context, chatID, photoURL, localPath, caption string) (int64, error) {
	if strings.TrimSpace(localPath) != "" {
		return c.SendPhotoWithPath(ctx, chatID, photoURL, localPath, caption)
	}
	caption = NormalizeText(caption)
	if err := ValidateCaption(caption); err != nil {
		return 0, err
	}
	v := url.Values{"chat_id": {chatID}, "photo": {photoURL}, "caption": {caption}}
	if c.ParseMode != "" {
		v.Set("parse_mode", c.ParseMode)
	}
	r, e := c.call(ctx, "sendPhoto", v)
	return r.Result.MessageID, e
}
func (c *Client) SendMessage(ctx context.Context, chatID, text string) (int64, error) {
	text = NormalizeText(text)
	if err := ValidateMessage(text); err != nil {
		return 0, err
	}
	v := url.Values{"chat_id": {chatID}, "text": {text}}
	if c.ParseMode != "" {
		v.Set("parse_mode", c.ParseMode)
	}
	r, e := c.call(ctx, "sendMessage", v)
	return r.Result.MessageID, e
}
func RetryAfter(err error) (time.Duration, bool) {
	var e *APIError
	if errors.As(err, &e) && e.RetryAfter > 0 {
		return e.RetryAfter, true
	}
	return 0, false
}
func Retryable(err error) bool {
	var e *APIError
	if errors.As(err, &e) {
		return e.Retryable
	}
	var te *TransportError
	if errors.As(err, &te) {
		var ne net.Error
		if errors.As(te.Err, &ne) {
			return ne.Timeout() || ne.Temporary()
		}
		return true
	}
	return false
}
func ErrorCode(err error) int {
	var e *APIError
	if errors.As(err, &e) {
		return e.Code
	}
	return 0
}

type TransportError struct{ Err error }

func (e *TransportError) Error() string { return "telegram transport: " + e.Err.Error() }
func (e *TransportError) Unwrap() error { return e.Err }
