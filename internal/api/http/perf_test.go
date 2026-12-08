package httpapi

import (
	"compress/gzip"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/fstest"
)

// TestGzipCompressesText: the site ships 83 KB of CSS+JS and the deployment
// tunnel moves a few KB/s, so text responses must leave compressed.
func TestGzipCompressesText(t *testing.T) {
	body := strings.Repeat("body{color:#1a1f2a}", 500)
	h := gzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/css; charset=utf-8")
		_, _ = w.Write([]byte(body))
	}))

	req := httptest.NewRequest(http.MethodGet, "/static/site.css", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if enc := rec.Header().Get("Content-Encoding"); enc != "gzip" {
		t.Fatalf("Content-Encoding = %q, want gzip", enc)
	}
	zr, err := gzip.NewReader(rec.Body)
	if err != nil {
		t.Fatalf("gzip reader: %v", err)
	}
	got, err := io.ReadAll(zr)
	if err != nil {
		t.Fatalf("read: %v", err)
	}
	if string(got) != body {
		t.Fatal("decompressed body differs from the original")
	}
	if rec.Body.Len() >= len(body) {
		t.Fatalf("compressed size %d not smaller than %d", rec.Body.Len(), len(body))
	}
}

// TestGzipSkipsBinaryAndIdentity: images must not be re-encoded, and a client
// that does not accept gzip must get the plain body.
func TestGzipSkipsBinaryAndIdentity(t *testing.T) {
	img := strings.Repeat("\xff\xd8\xff", 100)
	h := gzipHandler(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "image/jpeg")
		_, _ = w.Write([]byte(img))
	}))
	req := httptest.NewRequest(http.MethodGet, "/media/x.jpg", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if enc := rec.Header().Get("Content-Encoding"); enc != "" {
		t.Fatalf("image was compressed: %q", enc)
	}
	if rec.Body.String() != img {
		t.Fatal("image body changed")
	}

	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, httptest.NewRequest(http.MethodGet, "/media/x.jpg", nil))
	if rec2.Header().Get("Content-Encoding") != "" {
		t.Fatal("compressed for a client that did not ask")
	}
}

// TestStaticCacheServesETagAnd304: without a validator every visit re-downloads
// the whole embedded bundle.
func TestStaticCacheServesETagAnd304(t *testing.T) {
	fsys := fstest.MapFS{
		"site.js":  {Data: []byte("console.log(1)")},
		"site.css": {Data: []byte("body{margin:0}")},
	}
	h := newStaticCache(fsys).Handler()

	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/static/site.js", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d", rec.Code)
	}
	etag := rec.Header().Get("ETag")
	if etag == "" {
		t.Fatal("no ETag")
	}
	if cc := rec.Header().Get("Cache-Control"); !strings.Contains(cc, "max-age") {
		t.Fatalf("Cache-Control = %q", cc)
	}
	if ct := rec.Header().Get("Content-Type"); !strings.Contains(ct, "javascript") {
		t.Fatalf("Content-Type = %q", ct)
	}

	req := httptest.NewRequest(http.MethodGet, "/static/site.js", nil)
	req.Header.Set("If-None-Match", etag)
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req)
	if rec2.Code != http.StatusNotModified {
		t.Fatalf("revalidation status = %d, want 304", rec2.Code)
	}
	if rec2.Body.Len() != 0 {
		t.Fatalf("304 carried %d bytes", rec2.Body.Len())
	}

	rec3 := httptest.NewRecorder()
	h.ServeHTTP(rec3, httptest.NewRequest(http.MethodGet, "/static/../.env", nil))
	if rec3.Code != http.StatusNotFound {
		t.Fatalf("traversal status = %d, want 404", rec3.Code)
	}
}
