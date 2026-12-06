package storage

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"image"
	"image/jpeg"
	"io"
	"net/http"

	_ "image/gif"
	_ "image/png"

	_ "golang.org/x/image/webp"

	"github.com/d3l4var/Newsavar/internal/media/domain"
	"github.com/d3l4var/Newsavar/internal/media/netpolicy"

	"os"
	"path/filepath"
	"strings"
	"time"

	xdraw "golang.org/x/image/draw"
)

// maxNormalizedSide caps the longest side of a normalized image. Telegram
// re-compresses photos anyway, so a 1280px long side keeps the post sharp while
// cutting upload time over the slow proxy.
const maxNormalizedSide = 1280

// jpegQuality is used only for images that had to be re-encoded.
const jpegQuality = 85

type Store struct {
	Root              string
	HTTPClient        *http.Client
	MaxBytes          int64
	AllowPrivateHosts bool
}

// Saved describes the bytes written to disk.
type Saved struct {
	Path     string
	Size     int64
	Digest   string
	Width    int
	Height   int
	MIMEType string
}

// SaveRemote downloads, normalizes and persists a source image. When the image
// violates Telegram's sendPhoto limits it is cropped/scaled and re-encoded, and
// the returned dimensions, digest and MIME type describe the bytes actually
// written — the caller stores those, so the database never disagrees with the
// file on disk.
func (s Store) SaveRemote(ctx context.Context, srcURL, mimeHint, sha256Hint string) (Saved, error) {
	if strings.TrimSpace(srcURL) == "" {
		return Saved{}, fmt.Errorf("source image URL is required")
	}
	if err := netpolicy.ValidateURL(ctx, srcURL, s.AllowPrivateHosts); err != nil {
		return Saved{}, fmt.Errorf("image URL blocked: %w", err)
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
		return Saved{}, err
	}
	req.Header.Set("User-Agent", "news-platform-media/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return Saved{}, fmt.Errorf("download image: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return Saved{}, fmt.Errorf("image returned HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, max+1))
	if err != nil {
		return Saved{}, err
	}
	if int64(len(data)) > max {
		return Saved{}, fmt.Errorf("image exceeds max size")
	}
	// Integrity check against what the validator saw, before any re-encoding.
	originalSum := sha256.Sum256(data)
	originalDigest := hex.EncodeToString(originalSum[:])
	if sha256Hint != "" && !strings.EqualFold(sha256Hint, originalDigest) {
		return Saved{}, fmt.Errorf("image checksum changed during download")
	}

	data, width, height, normalized, err := normalizeForTelegram(data)
	if err != nil {
		return Saved{}, err
	}
	sum := sha256.Sum256(data)
	digest := hex.EncodeToString(sum[:])

	ext := extensionFromMIME(mimeHint)
	mime := strings.ToLower(strings.TrimSpace(mimeHint))
	if normalized {
		ext, mime = ".jpg", "image/jpeg"
	}
	if ext == "" {
		ext, mime = ".img", "application/octet-stream"
	}
	root := s.Root
	if root == "" {
		root = "./var/media"
	}
	dir := filepath.Join(root, digest[:2], digest[2:4])
	if err := os.MkdirAll(dir, 0750); err != nil {
		return Saved{}, err
	}
	path := filepath.Join(dir, digest+ext)
	if err := writeExclusive(path, data); err != nil {
		return Saved{}, err
	}
	return Saved{Path: path, Size: int64(len(data)), Digest: digest, Width: width, Height: height, MIMEType: mime}, nil
}

// normalizeForTelegram crops and/or scales an image that Telegram's sendPhoto
// would reject (width+height > 10000 or aspect ratio > 20). Images that already
// fit are returned untouched, so normal photos are never re-encoded.
func normalizeForTelegram(data []byte) (out []byte, width, height int, normalized bool, err error) {
	img, _, decodeErr := image.Decode(bytes.NewReader(data))
	if decodeErr != nil {
		return nil, 0, 0, false, fmt.Errorf("invalid image: %w", decodeErr)
	}
	b := img.Bounds()
	w, h := b.Dx(), b.Dy()
	if w <= 0 || h <= 0 {
		return nil, 0, 0, false, fmt.Errorf("invalid image dimensions: %dx%d", w, h)
	}
	if domain.CheckTelegramPhotoDimensions(w, h) == nil && maxInt(w, h) <= maxNormalizedSide*4 {
		return data, w, h, false, nil
	}

	// A ratio violation cannot be fixed by scaling, only by cropping.
	if w > h && w/h > domain.TelegramMaxPhotoAspectRatio {
		w = h * domain.TelegramMaxPhotoAspectRatio
	} else if h > w && h/w > domain.TelegramMaxPhotoAspectRatio {
		h = w * domain.TelegramMaxPhotoAspectRatio
	}
	cropX := b.Min.X + (b.Dx()-w)/2
	cropY := b.Min.Y + (b.Dy()-h)/2
	src := img.(subImager).SubImage(image.Rect(cropX, cropY, cropX+w, cropY+h))

	targetW, targetH := w, h
	if long := maxInt(w, h); long > maxNormalizedSide {
		targetW = w * maxNormalizedSide / long
		targetH = h * maxNormalizedSide / long
	}
	if targetW < 1 {
		targetW = 1
	}
	if targetH < 1 {
		targetH = 1
	}
	dst := image.NewRGBA(image.Rect(0, 0, targetW, targetH))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, src.Bounds(), xdraw.Over, nil)

	var buf bytes.Buffer
	if encErr := jpeg.Encode(&buf, dst, &jpeg.Options{Quality: jpegQuality}); encErr != nil {
		return nil, 0, 0, false, fmt.Errorf("re-encode image: %w", encErr)
	}
	out = buf.Bytes()
	if err := domain.CheckTelegramPhotoDimensions(targetW, targetH); err != nil {
		return nil, 0, 0, false, fmt.Errorf("normalized image still invalid: %w", err)
	}
	return out, targetW, targetH, true, nil
}

// subImager is implemented by the concrete image types the decoders return.
type subImager interface {
	SubImage(r image.Rectangle) image.Image
}

func maxInt(a, b int) int {
	if a > b {
		return a
	}
	return b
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
