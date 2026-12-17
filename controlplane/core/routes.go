package core

import (
	"fmt"
	"net/http"
	"slices"
	"strings"

	"connectrpc.com/vanguard"

	"konfidence.cloud/controlplane/core/internal/apidoc"
	"konfidence.cloud/controlplane/core/internal/webui"
	"konfidence.cloud/internal/runtime"
)

// reservedPrefixes are the public routes of core spec §4 whose owner does not
// run in this process, plus the Connect namespace. None of them may reach the UI.
var reservedPrefixes = []string{"/konfidence.", "/api/", "/auth/", "/.well-known/"}

func mountRoutes(env runtime.CoreEnv, cfg config, opts options) error {
	// Vanguard installs a catch-all "/" on the mux it gets, so it needs a mux
	// of its own below /api/.
	rest := http.NewServeMux()
	if err := vanguard.Mount(rest, env.Servers.Public); err != nil {
		return fmt.Errorf("mount rest routes: %w", err)
	}
	env.Public.Handle("/api/", rest)
	doc := apidoc.JSON()
	env.Public.HandleFunc("GET /api/openapi.json", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write(doc)
	})

	files := opts.ui
	if files == nil {
		files = webui.Files()
	}
	if cfg.UI.DevServer != "" {
		env.Logger.Warn("serving the ui from a dev server", "devServer", cfg.UI.DevServer)
	}
	ui, err := webui.Handler(files, cfg.UI.DevServer)
	if err != nil {
		return fmt.Errorf("ui: %w", err)
	}
	env.Public.Handle("/", fallback(ui))
	return nil
}

// fallback answers every path that no service owns. A reserved path gets 404
// with an empty body, so a missing procedure never shows a page of the UI.
func fallback(ui http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if isReserved(r.URL.Path) {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		ui.ServeHTTP(w, r)
	})
}

func isReserved(path string) bool {
	if path == "/mcp" || strings.HasPrefix(path, "/mcp/") {
		return true
	}
	return slices.ContainsFunc(reservedPrefixes, func(p string) bool { return strings.HasPrefix(path, p) })
}
