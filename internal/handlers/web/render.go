package web

import (
	"embed"
	"io/fs"
	"net/http"
	"os"
)

//go:embed static
var staticFS embed.FS

// assetFS picks where the /admin assets are read from. With staticDir set, files
// are read LIVE from that on-disk dir (edit + browser reload, no Go rebuild — for
// local dev); when it's empty, from the copy embedded in the binary (the
// self-contained default the container image ships). staticDir is resolved
// relative to the process working directory.
func assetFS(staticDir string) fs.FS {
	if staticDir != "" {
		return os.DirFS(staticDir)
	}

	sub, _ := fs.Sub(staticFS, "static")

	return sub
}

// StaticHandler serves the /admin/static/ assets (Vue, CSS, the SPA — no CDN,
// so the admin UI works reliably on restricted networks) from staticDir on disk, or the embedded copy when
// staticDir is empty.
func StaticHandler(staticDir string) http.Handler {
	fileServer := http.StripPrefix("/admin/static/", http.FileServer(http.FS(assetFS(staticDir))))
	if staticDir == "" {
		return fileServer // embedded prod assets — let the browser cache normally
	}

	// Live dev (SUBGEN_STATIC_DIR): force revalidation so an edited CSS/JS shows on a
	// plain reload. Without this the browser applies heuristic freshness (only
	// Last-Modified is sent) and serves a stale asset for minutes — defeating the whole
	// "edit + browser reload, no Go rebuild" point of staticDir.
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Cache-Control", "no-cache")
		fileServer.ServeHTTP(w, r)
	})
}

// ReadPage reads a static HTML page (the SPA shell or the login page) from the on-disk
// dir or the embedded copy. name is relative to the assets root, e.g. "index.html". The
// page-serving handlers return these bytes as their ogen response body.
func ReadPage(staticDir, name string) ([]byte, error) {
	return fs.ReadFile(assetFS(staticDir), name)
}
