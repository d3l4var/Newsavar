package httpapi

import (
	"net/http"
	"strings"
	"testing"
)

// TestStaticAssetsAreEmbedded guards the embed: the binary must serve the UI
// without a working directory, otherwise a relocated binary answers the API but
// 404s every page.
func TestStaticAssetsAreEmbedded(t *testing.T) {
	h := NewRouter(Dependencies{})
	for _, path := range []string{"/", "/about", "/contact", "/admin", "/static/site.css", "/static/site.js"} {
		rec := do(t, h, http.MethodGet, path, nil, nil)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s = %d, want 200", path, rec.Code)
		}
		if rec.Body.Len() == 0 {
			t.Fatalf("GET %s returned an empty body", path)
		}
	}
	rec := do(t, h, http.MethodGet, "/", nil, nil)
	if !strings.Contains(strings.ToLower(rec.Body.String()), "<html") {
		t.Fatalf("index page does not look like HTML: %q", rec.Body.String()[:min(80, rec.Body.Len())])
	}
}
