// Package webui serves the UI of the core: the embedded build, the
// placeholder, or a proxy to the dev server (core SPEC §6).
package webui

import (
	"bytes"
	"embed"
	"io"
	"io/fs"
	"net/http"
	"path"
	"strings"
	"time"
)

// all: keeps dist/.gitkeep embeddable, so the pattern matches on a clean checkout.
//
//go:embed all:dist all:placeholder
var files embed.FS

// Files returns the tree with the roots dist and placeholder.
func Files() fs.FS { return files }

const (
	cacheAssets = "public, max-age=31536000, immutable"
	cacheIndex  = "no-cache"
)

// Handler serves the UI from fsys, or forwards to devServer when it is set.
func Handler(fsys fs.FS, devServer string) (http.Handler, error) {
	if devServer != "" {
		return newDevProxy(devServer)
	}
	root := "placeholder"
	if st, err := fs.Stat(fsys, "dist/index.html"); err == nil && !st.IsDir() {
		root = "dist"
	}
	sub, err := fs.Sub(fsys, root)
	if err != nil {
		return nil, err
	}
	return &static{fsys: sub}, nil
}

type static struct{ fsys fs.FS }

func (s *static) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		w.Header().Set("Allow", "GET, HEAD")
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}
	name := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
	if name == "" {
		name = "index.html"
	}
	if st, err := fs.Stat(s.fsys, name); err == nil && !st.IsDir() {
		s.serve(w, r, name, st.ModTime())
		return
	}
	if strings.HasPrefix(name, "assets/") {
		http.NotFound(w, r)
		return
	}
	s.serve(w, r, "index.html", time.Time{})
}

func (s *static) serve(w http.ResponseWriter, r *http.Request, name string, mod time.Time) {
	data, err := fs.ReadFile(s.fsys, name)
	if err != nil {
		http.Error(w, "internal server error", http.StatusInternalServerError)
		return
	}
	switch {
	case name == "index.html":
		w.Header().Set("Cache-Control", cacheIndex)
	case strings.HasPrefix(name, "assets/"):
		w.Header().Set("Cache-Control", cacheAssets)
	}
	http.ServeContent(w, r, name, mod, io.NewSectionReader(bytes.NewReader(data), 0, int64(len(data))))
}
