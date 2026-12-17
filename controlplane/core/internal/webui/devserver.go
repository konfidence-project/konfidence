package webui

import (
	"fmt"
	"net/http"
	"net/http/httputil"
	"net/url"
)

// newDevProxy forwards every request to the Vite dev server. ReverseProxy
// passes WebSocket upgrades through, which the hot reload needs.
func newDevProxy(devServer string) (http.Handler, error) {
	target, err := url.Parse(devServer)
	if err != nil {
		return nil, fmt.Errorf("parse dev server url %q: %w", devServer, err)
	}
	if target.Scheme == "" || target.Host == "" {
		return nil, fmt.Errorf("dev server url %q needs a scheme and a host", devServer)
	}
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(target)
			// Vite refuses a foreign Host, which stops DNS rebinding.
			pr.Out.Host = pr.In.Host
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, _ error) {
			w.Header().Set("Content-Type", "text/plain; charset=utf-8")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = fmt.Fprintf(w, "the UI dev server at %s is not reachable\n", devServer)
		},
	}, nil
}
