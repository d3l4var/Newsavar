// Package webui embeds the public site so the binary is self-contained: the
// migrations were already embedded, and serving the UI from the working
// directory meant a relocated binary answered the API but silently 404'd every
// page.
package webui

import (
	"embed"
	"io/fs"
)

//go:embed web
var files embed.FS

// FS is the embedded tree with repository-root-relative names, so the router
// keeps readable paths like "web/static/index.html".
var FS = files

// Static is the asset subtree served under /static/.
func Static() fs.FS {
	sub, err := fs.Sub(files, "web/static")
	if err != nil {
		// The embed directive guarantees this path exists at build time.
		panic(err)
	}
	return sub
}
