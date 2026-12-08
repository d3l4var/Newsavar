package httpapi

import (
	"errors"
	"image"
	"image/jpeg"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"golang.org/x/image/draw"
	_ "golang.org/x/image/webp"
	_ "image/gif"
	_ "image/png"
)

const (
	// thumbWidth is the width of a listing thumbnail. The full image is 1200px
	// and often >100 KB; a card that renders at ~360 CSS pixels does not need it,
	// and on a slow link the difference is tens of seconds per image.
	thumbWidth   = 480
	thumbQuality = 78
)

// thumbCache generates listing thumbnails on first request and keeps them next
// to the media tree. Regeneration is cheap but pointless: the source file name
// is its digest, so a thumbnail can never go stale.
type thumbCache struct {
	mediaRoot string
	thumbRoot string
	mu        sync.Mutex
	locks     map[string]*sync.Mutex
}

func newThumbCache(mediaRoot string) *thumbCache {
	abs, err := filepath.Abs(mediaRoot)
	if err != nil {
		abs = mediaRoot
	}
	return &thumbCache{
		mediaRoot: abs,
		thumbRoot: filepath.Join(filepath.Dir(abs), "thumbs"),
		locks:     map[string]*sync.Mutex{},
	}
}

func (t *thumbCache) lockFor(key string) *sync.Mutex {
	t.mu.Lock()
	defer t.mu.Unlock()
	l, ok := t.locks[key]
	if !ok {
		l = &sync.Mutex{}
		t.locks[key] = l
	}
	return l
}

// Handler serves /media/thumb/<same path as media>.
func (t *thumbCache) Handler() http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rel := strings.TrimPrefix(r.URL.Path, "/media/thumb/")
		if rel == "" || strings.Contains(rel, "..") {
			http.NotFound(w, r)
			return
		}
		src := filepath.Join(t.mediaRoot, filepath.FromSlash(rel))
		if !within(t.mediaRoot, src) {
			http.NotFound(w, r)
			return
		}
		dst := filepath.Join(t.thumbRoot, filepath.FromSlash(rel)+".jpg")
		if !within(t.thumbRoot, dst) {
			http.NotFound(w, r)
			return
		}

		if info, err := os.Stat(dst); err == nil && !info.IsDir() {
			serveThumb(w, r, dst)
			return
		}
		l := t.lockFor(dst)
		l.Lock()
		defer l.Unlock()
		if info, err := os.Stat(dst); err == nil && !info.IsDir() {
			serveThumb(w, r, dst)
			return
		}
		if err := makeThumb(src, dst); err != nil {
			// Undecodable source (or a missing file): fall back to the original
			// rather than showing a broken card.
			if _, statErr := os.Stat(src); statErr == nil {
				w.Header().Set("Cache-Control", "public, max-age=3600")
				http.ServeFile(w, r, src)
				return
			}
			http.NotFound(w, r)
			return
		}
		serveThumb(w, r, dst)
	}
}

func serveThumb(w http.ResponseWriter, r *http.Request, path string) {
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, path)
}

func within(root, p string) bool {
	abs, err := filepath.Abs(p)
	if err != nil {
		return false
	}
	return abs == root || strings.HasPrefix(abs, root+string(filepath.Separator))
}

func makeThumb(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	img, _, err := image.Decode(in)
	if err != nil {
		return err
	}
	bounds := img.Bounds()
	w, h := bounds.Dx(), bounds.Dy()
	if w <= 0 || h <= 0 {
		return errEmptyImage
	}
	tw := thumbWidth
	if w < tw {
		tw = w
	}
	th := h * tw / w
	if th <= 0 {
		th = 1
	}
	out := image.NewRGBA(image.Rect(0, 0, tw, th))
	draw.CatmullRom.Scale(out, out.Bounds(), img, bounds, draw.Over, nil)

	if err := os.MkdirAll(filepath.Dir(dst), 0o750); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dst), ".thumb-*")
	if err != nil {
		return err
	}
	tmpName := tmp.Name()
	defer os.Remove(tmpName)
	if err := jpeg.Encode(tmp, out, &jpeg.Options{Quality: thumbQuality}); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	return os.Rename(tmpName, dst)
}

var errEmptyImage = errors.New("image has no pixels")
