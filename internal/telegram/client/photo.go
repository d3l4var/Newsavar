package client

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// SendPhotoWithPath sends the validated source image bytes when a local cache is available.
// Falling back to Telegram's URL fetch keeps the publisher usable before media persistence is enabled.
func (c *Client) SendPhotoWithPath(ctx context.Context, chatID, photoURL, localPath, caption string) (int64, error) {
	caption = NormalizeText(caption)
	if err := ValidateCaption(caption); err != nil {
		return 0, err
	}
	if strings.TrimSpace(localPath) == "" {
		return c.sendPhotoURL(ctx, chatID, photoURL, caption)
	}

	data, err := os.ReadFile(localPath)
	if err != nil {
		return 0, fmt.Errorf("read cached source image: %w", err)
	}

	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	if err := mw.WriteField("chat_id", chatID); err != nil {
		return 0, err
	}
	if err := mw.WriteField("caption", caption); err != nil {
		return 0, err
	}
	if c.ParseMode != "" {
		if err := mw.WriteField("parse_mode", c.ParseMode); err != nil {
			return 0, err
		}
	}
	part, err := mw.CreateFormFile("photo", filepath.Base(localPath))
	if err != nil {
		return 0, err
	}
	if _, err := part.Write(data); err != nil {
		return 0, err
	}
	if err := mw.Close(); err != nil {
		return 0, err
	}
	return c.callMultipart(ctx, "sendPhoto", &body, mw.FormDataContentType())
}

func (c *Client) callMultipart(ctx context.Context, method string, body *bytes.Buffer, contentType string) (int64, error) {
	if strings.TrimSpace(c.Token) == "" {
		return 0, fmt.Errorf("telegram bot token is required")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(c.BaseURL, "/")+"/bot"+c.Token+"/"+method, body)
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", contentType)
	resp, err := c.HTTP.Do(req)
	if err != nil {
		return 0, &TransportError{Err: err}
	}
	defer resp.Body.Close()
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return 0, err
	}
	var out apiResponse
	if err := json.Unmarshal(data, &out); err != nil {
		if resp.StatusCode >= 500 {
			return 0, &APIError{Code: resp.StatusCode, Description: strings.TrimSpace(string(data)), Retryable: true}
		}
		return 0, fmt.Errorf("telegram response: %w", err)
	}
	if !out.OK {
		retryable := out.ErrorCode == 429 || out.ErrorCode >= 500
		var wait time.Duration
		if out.Parameters.RetryAfter > 0 {
			wait = time.Duration(out.Parameters.RetryAfter) * time.Second
		}
		return 0, &APIError{Code: out.ErrorCode, Description: out.Description, RetryAfter: wait, Retryable: retryable}
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return 0, &APIError{Code: resp.StatusCode, Description: fmt.Sprintf("unexpected HTTP status %d", resp.StatusCode), Retryable: resp.StatusCode >= 500}
	}
	return out.Result.MessageID, nil
}

func (c *Client) sendPhotoURL(ctx context.Context, chatID, photoURL, caption string) (int64, error) {
	v := url.Values{"chat_id": {chatID}, "photo": {photoURL}, "caption": {caption}}
	if c.ParseMode != "" {
		v.Set("parse_mode", c.ParseMode)
	}
	r, err := c.call(ctx, "sendPhoto", v)
	return r.Result.MessageID, err
}
