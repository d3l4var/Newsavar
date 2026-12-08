package httpapi

import (
	"net/http"
	"os"
	"path/filepath"
	"strings"
)

// servedImage returns the URL the site should use for an article's image.
//
// The normalized local copy wins: it is the file the pipeline validated and
// resized, it keeps working when the source removes or hotlink-blocks the
// original, and it does not leak every reader's IP to the source site. The
// remote URL is only a fallback for rows collected before normalization.
func servedImage(mediaRoot, localPath, remote string) string {
	p := strings.TrimSpace(localPath)
	if p == "" {
		return remote
	}
	clean := filepath.Clean(p)
	root := filepath.Clean(mediaRoot)
	if rel, err := filepath.Rel(root, clean); err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "/media/" + filepath.ToSlash(rel)
	}
	// A path stored relative to the working directory ("./var/media/ab/cd/x.jpg")
	// does not resolve against the root above; take everything after the media
	// directory name instead.
	if i := strings.Index(filepath.ToSlash(clean), "/media/"); i >= 0 {
		return "/media/" + filepath.ToSlash(clean)[i+len("/media/"):]
	}
	return remote
}

// thumbURL is the listing-size version of a stored image, or "" when the row has
// no local copy (the card then falls back to the remote URL).
func thumbURL(mediaRoot, localPath string) string {
	u := servedImage(mediaRoot, localPath, "")
	if strings.HasPrefix(u, "/media/") {
		return "/media/thumb/" + strings.TrimPrefix(u, "/media/")
	}
	return ""
}

// mediaHandler serves the normalized media tree. Paths are resolved against the
// configured root and anything that escapes it is refused, so a crafted path
// cannot read the environment file or the database dump next door.
func mediaHandler(mediaRoot string) http.HandlerFunc {
	root, err := filepath.Abs(mediaRoot)
	if err != nil {
		root = mediaRoot
	}
	return func(w http.ResponseWriter, r *http.Request) {
		rest := strings.TrimPrefix(r.URL.Path, "/media/")
		if rest == "" || strings.Contains(rest, "..") {
			http.NotFound(w, r)
			return
		}
		full := filepath.Join(root, filepath.FromSlash(rest))
		abs, err := filepath.Abs(full)
		if err != nil || !strings.HasPrefix(abs, root+string(filepath.Separator)) {
			http.NotFound(w, r)
			return
		}
		info, err := os.Stat(abs)
		if err != nil || info.IsDir() {
			http.NotFound(w, r)
			return
		}
		// Content is immutable: the file name is its digest.
		w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		http.ServeFile(w, r, abs)
	}
}
