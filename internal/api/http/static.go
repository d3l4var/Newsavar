package httpapi

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"mime"
	"net/http"
	"path"
	"strconv"
	"strings"
	"sync"
)

// staticEntry is one embedded asset, hashed once and served from memory.
type staticEntry struct {
	body  []byte
	etag  string
	ctype string
}

type staticCache struct {
	fsys fs.FS
	mu   sync.RWMutex
	m    map[string]*staticEntry
}

func newStaticCache(fsys fs.FS) *staticCache {
	return &staticCache{fsys: fsys, m: map[string]*staticEntry{}}
}

// load reads and hashes an asset. The embedded filesystem has no modification
// times, so http.ServeFileFS sends no validator at all and every visit
// re-downloads the whole bundle — 83 KB over a tunnel that moves ~5 KB/s.
func (c *staticCache) load(name string) (*staticEntry, bool) {
	c.mu.RLock()
	e, ok := c.m[name]
	c.mu.RUnlock()
	if ok {
		return e, true
	}
	body, err := fs.ReadFile(c.fsys, name)
	if err != nil {
		return nil, false
	}
	sum := sha256.Sum256(body)
	ctype := mime.TypeByExtension(path.Ext(name))
	if ctype == "" {
		ctype = http.DetectContentType(body)
	}
	e = &staticEntry{body: body, etag: `"` + hex.EncodeToString(sum[:8]) + `"`, ctype: ctype}
	c.mu.Lock()
	c.m[name] = e
	c.mu.Unlock()
	return e, true
}

// Handler serves /static/ with a validator and a short cache lifetime: the
// bundle is embedded, so it only changes on deploy.
func (c *staticCache) Handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		name := strings.TrimPrefix(r.URL.Path, "/static/")
		name = strings.TrimPrefix(name, "/")
		if name == "" || strings.Contains(name, "..") {
			http.NotFound(w, r)
			return
		}
		e, ok := c.load(name)
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("ETag", e.etag)
		w.Header().Set("Cache-Control", "public, max-age=300, must-revalidate")
		if match := r.Header.Get("If-None-Match"); match != "" && strings.Contains(match, e.etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", e.ctype)
		w.Header().Set("Content-Length", strconv.Itoa(len(e.body)))
		if r.Method == http.MethodHead {
			w.WriteHeader(http.StatusOK)
			return
		}
		_, _ = w.Write(e.body)
	})
}
