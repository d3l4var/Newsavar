package httpapi

import (
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
)

// TestServedImagePrefersLocalCopy: the page must use the file the pipeline
// validated, not the source's URL — hotlinking breaks when the source removes
// the image and leaks every reader's IP to the source site.
func TestServedImagePrefersLocalCopy(t *testing.T) {
	root := "./var/media"
	cases := []struct {
		name   string
		local  string
		remote string
		want   string
	}{
		{"cwd-relative", "var/media/ab/cd/x.jpg", "https://src.test/x.jpg", "/media/ab/cd/x.jpg"},
		{"dot-prefixed", "./var/media/ab/cd/x.jpg", "https://src.test/x.jpg", "/media/ab/cd/x.jpg"},
		{"absolute", "/srv/news-platform/var/media/ab/cd/x.jpg", "https://src.test/x.jpg", "/media/ab/cd/x.jpg"},
		{"no local copy", "", "https://src.test/x.jpg", "https://src.test/x.jpg"},
	}
	for _, c := range cases {
		if got := servedImage(root, c.local, c.remote); got != c.want {
			t.Errorf("%s: servedImage = %q, want %q", c.name, got, c.want)
		}
	}
}

// TestMediaHandlerServesFileAndRejectsTraversal guards the media route: it must
// serve the normalized tree and nothing outside it.
func TestMediaHandlerServesFileAndRejectsTraversal(t *testing.T) {
	root := t.TempDir()
	if err := os.MkdirAll(filepath.Join(root, "ab", "cd"), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "ab", "cd", "x.jpg"), []byte("jpeg"), 0o640); err != nil {
		t.Fatal(err)
	}
	secret := filepath.Join(filepath.Dir(root), "secret.txt")
	if err := os.WriteFile(secret, []byte("secret"), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = os.Remove(secret) })

	h := mediaHandler(root)
	cases := []struct {
		path string
		want int
	}{
		{"/media/ab/cd/x.jpg", http.StatusOK},
		{"/media/missing.jpg", http.StatusNotFound},
		{"/media/../secret.txt", http.StatusNotFound},
		{"/media/ab/../../secret.txt", http.StatusNotFound},
		{"/media/", http.StatusNotFound},
	}
	for _, c := range cases {
		rec := httptest.NewRecorder()
		h(rec, httptest.NewRequest(http.MethodGet, c.path, nil))
		if rec.Code != c.want {
			t.Errorf("%s: status = %d, want %d", c.path, rec.Code, c.want)
		}
	}
}
