package validator

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	_ "golang.org/x/image/webp"
	"image"
	_ "image/gif"
	_ "image/jpeg"
	_ "image/png"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/d3l4var/Newsavar/internal/media/netpolicy"

	"github.com/d3l4var/Newsavar/internal/media/domain"
)

type Result struct{ Image domain.SourceImage }

type Validator struct {
	Client            *http.Client
	MaxBytes          int64
	MinWidth          int
	MinHeight         int
	AllowPrivateHosts bool
}

func (v Validator) ValidateRemote(ctx context.Context, src domain.SourceImage) (Result, error) {
	if strings.TrimSpace(src.URL) == "" {
		return Result{}, domain.ErrMissingSourceImage
	}
	if err := netpolicy.ValidateURL(ctx, src.URL, v.AllowPrivateHosts); err != nil {
		return Result{}, fmt.Errorf("image URL blocked: %w", err)
	}
	client := v.Client
	if client == nil {
		// A hung remote image endpoint must not stall the collector pipeline
		// indefinitely (a zero-timeout client blocked the scheduler for tens
		// of minutes on a stalled TLS connection to a slow CDN), but the
		// timeout must tolerate slow egress (10-30s TTFB measured here).
		client = &http.Client{Timeout: 60 * time.Second}
	}
	max := v.MaxBytes
	if max <= 0 {
		max = 10 << 20
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, src.URL, nil)
	if err != nil {
		return Result{}, err
	}
	req.Header.Set("User-Agent", "news-platform-media/0.1")
	resp, err := client.Do(req)
	if err != nil {
		return Result{}, fmt.Errorf("download image: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Result{}, fmt.Errorf("image returned HTTP %d", resp.StatusCode)
	}
	r := io.LimitReader(resp.Body, max+1)
	data, err := io.ReadAll(r)
	if err != nil {
		return Result{}, err
	}
	if int64(len(data)) > max {
		return Result{}, fmt.Errorf("image exceeds max size")
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return Result{}, fmt.Errorf("invalid image: %w", err)
	}
	if v.MinWidth > 0 && cfg.Width < v.MinWidth || v.MinHeight > 0 && cfg.Height < v.MinHeight {
		return Result{}, fmt.Errorf("image dimensions too small: %dx%d", cfg.Width, cfg.Height)
	}
	// Telegram rejects images outside its sendPhoto dimension limits with a
	// non-retryable PHOTO_INVALID_DIMENSIONS error; catching it here keeps such
	// images out of the publish queue instead of turning them into dead letters.
	if err := domain.CheckTelegramPhotoDimensions(cfg.Width, cfg.Height); err != nil {
		return Result{}, err
	}
	mime := http.DetectContentType(data)
	if !strings.HasPrefix(mime, "image/") {
		return Result{}, fmt.Errorf("not an image content type: %s", mime)
	}
	sum := sha256.Sum256(data)
	src.MIMEType = mime
	src.Width = cfg.Width
	src.Height = cfg.Height
	src.SHA256 = hex.EncodeToString(sum[:])
	src.Valid = true
	_ = format
	return Result{Image: src}, nil
}
