package httpapi

import (
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

func writePNG(t *testing.T, path string, w, h int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		t.Fatal(err)
	}
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		for y := 0; y < h; y++ {
			img.Set(x, y, color.RGBA{R: uint8(x % 255), G: uint8(y % 255), B: 128, A: 255})
		}
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if err := png.Encode(f, img); err != nil {
		t.Fatal(err)
	}
}

// TestThumbHandlerGeneratesAndCaches: listing cards used to pull the full
// 1200px image (>100 KB) for a slot that renders at ~360 CSS pixels, which on a
// 2 KB/s link is tens of seconds per card.
func TestThumbHandlerGeneratesAndCaches(t *testing.T) {
	root := t.TempDir()
	mediaRoot := filepath.Join(root, "media")
	src := filepath.Join(mediaRoot, "ab", "cd", "x.png")
	writePNG(t, src, 1200, 800)

	h := newThumbCache(mediaRoot).Handler()
	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/media/thumb/ab/cd/x.png", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if ct := rec.Header().Get("Content-Type"); ct != "image/jpeg" {
		t.Fatalf("content type = %q, want image/jpeg", ct)
	}
	cfg, format, err := image.DecodeConfig(rec.Body)
	if err != nil {
		t.Fatalf("decode thumb: %v", err)
	}
	if format != "jpeg" {
		t.Fatalf("format = %q", format)
	}
	if cfg.Width != thumbWidth {
		t.Fatalf("thumb width = %d, want %d", cfg.Width, thumbWidth)
	}
	if cfg.Height != 800*thumbWidth/1200 {
		t.Fatalf("thumb height = %d, want %d", cfg.Height, 800*thumbWidth/1200)
	}

	thumbPath := filepath.Join(root, "thumbs", "ab", "cd", "x.png.jpg")
	if _, err := os.Stat(thumbPath); err != nil {
		t.Fatalf("thumbnail was not cached to disk: %v", err)
	}

	// Second request is served from the cache and must not re-encode.
	before, _ := os.Stat(thumbPath)
	rec2 := httptest.NewRecorder()
	h(rec2, httptest.NewRequest(http.MethodGet, "/media/thumb/ab/cd/x.png", nil))
	if rec2.Code != http.StatusOK {
		t.Fatalf("cached status = %d", rec2.Code)
	}
	after, _ := os.Stat(thumbPath)
	if !before.ModTime().Equal(after.ModTime()) {
		t.Fatal("thumbnail was regenerated on the second request")
	}
	if cc := rec2.Header().Get("Cache-Control"); cc == "" {
		t.Fatal("no Cache-Control on the thumbnail")
	}
}

// TestThumbHandlerRejectsTraversalAndFallsBack: a missing or undecodable source
// must not become a 500, and nothing outside the media root may be read.
func TestThumbHandlerRejectsTraversalAndFallsBack(t *testing.T) {
	root := t.TempDir()
	mediaRoot := filepath.Join(root, "media")
	if err := os.MkdirAll(mediaRoot, 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "secret.txt"), []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	h := newThumbCache(mediaRoot).Handler()

	rec := httptest.NewRecorder()
	h(rec, httptest.NewRequest(http.MethodGet, "/media/thumb/../secret.txt", nil))
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal status = %d, want 404", rec.Code)
	}

	rec2 := httptest.NewRecorder()
	h(rec2, httptest.NewRequest(http.MethodGet, "/media/thumb/missing.png", nil))
	if rec2.Code != http.StatusNotFound {
		t.Fatalf("missing status = %d, want 404", rec2.Code)
	}
}
