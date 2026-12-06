package storage

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"

	"github.com/d3l4var/Newsavar/internal/media/netpolicy"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type Store struct {
	Root              string
	HTTPClient        *http.Client
	MaxBytes          int64
	AllowPrivateHosts bool
}

func (s Store) SaveRemote(ctx context.Context, srcURL, mimeHint, sha256Hint string) (string, int64, string, error) {
	if strings.TrimSpace(srcURL) == "" {
		return "", 0, "", fmt.Errorf("source image URL is required")
	}
	if err := netpolicy.ValidateURL(ctx, srcURL, s.AllowPrivateHosts); err != nil {
		return "", 0, "", fmt.Errorf("image URL blocked: %w", err)
	}
	client := s.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 60 * time.Second}
	}
	max := s.MaxBytes
	if max <= 0 {
		max = 10 << 20
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, srcURL, nil)
	if err != nil {
		return "", 0, "", err
	}
	req.Header.Set("User-Agent", "news-platform-media/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return "", 0, "", fmt.Errorf("download image: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", 0, "", fmt.Errorf("image returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return "", 0, "", err
	}
	if int64(len(data)) > max {
		return "", 0, "", fmt.Errorf("image exceeds max size")
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])
	if sha256Hint != "" && !strings.EqualFold(sha256Hint, digest) {
		return "", 0, "", fmt.Errorf("image checksum changed during download")
	}
	root := s.Root
	if root == "" {
		root = "./var/media"
	}
	ext := extensionFromMIME(mimeHint)
	if ext == "" {
		ext = ".img"
	}
	dir := filepath.Join(root, digest[:2], digest[2:4])
	if err := os.MkdirAll(dir, 0750); err != nil {
		return "", 0, "", err
	}
	path := filepath.Join(dir, digest+ext)
	if err := writeExclusive(path, data); err != nil {
		return "", 0, "", err
	}
	return path, int64(len(data)), digest, nil
}

func writeExclusive(path string, data []byte) error {
	if _, err := os.Stat(path); err == nil {
		return nil
	} else if !os.IsNotExist(err) {
		return err
	}

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".image-*.tmp")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer func() { _ = os.Remove(tmpName) }()
	if err := tmp.Chmod(0640); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		if os.IsExist(err) {
			return nil
		}
		return err
	}
	return nil
}

func extensionFromMIME(m string) string {
	switch strings.ToLower(strings.TrimSpace(m)) {
	case "image/jpeg":
		return ".jpg"
	case "image/png":
		return ".png"
	case "image/gif":
		return ".gif"
	case "image/webp":
		return ".webp"
	default:
		return ""
	}
}
