package gittest

import (
	"crypto/subtle"
	"crypto/tls"
	"net"
	"net/http"
	"net/http/cgi"
	"os/exec"
	"path/filepath"
	"strings"
)

func (s *Server) startHTTPS() {
	pool, cert := newCertificate(s.tb)
	s.ca = pool
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		s.tb.Fatalf("gittest: %v", err)
	}
	s.httpsLn = tls.NewListener(ln, &tls.Config{Certificates: []tls.Certificate{cert}, MinVersion: tls.VersionTLS12})
	srv := &http.Server{Handler: &httpHandler{s: s}}
	go func() { _ = srv.Serve(s.httpsLn) }()
	s.tb.Cleanup(func() { _ = srv.Close() })
}

type httpHandler struct{ s *Server }

func (h *httpHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	h.s.mu.Lock()
	token := h.s.token
	h.s.mu.Unlock()
	if token != "" {
		_, password, ok := r.BasicAuth()
		if !ok || subtle.ConstantTimeCompare([]byte(password), []byte(token)) != 1 {
			w.Header().Set("WWW-Authenticate", `Basic realm="gittest"`)
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
	}
	dir, rest, ok := h.s.resolve(r.URL.Path)
	if !ok {
		http.NotFound(w, r)
		return
	}
	backend, err := gitHTTPBackend()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return
	}
	env := append(gitEnv(),
		"GIT_PROJECT_ROOT="+filepath.Dir(dir),
		"GIT_HTTP_EXPORT_ALL=1",
		"GIT_PROTOCOL="+r.Header.Get("Git-Protocol"),
	)
	// The backend finds the repository by PATH_INFO below GIT_PROJECT_ROOT, so the owner folder is the root.
	r2 := r.Clone(r.Context())
	r2.URL.Path = "/" + filepath.Base(dir) + "/" + rest
	(&cgi.Handler{Path: backend, Env: env}).ServeHTTP(w, r2)
}

func gitHTTPBackend() (string, error) {
	out, err := exec.Command("git", "--exec-path").Output()
	if err != nil {
		return "", err
	}
	return filepath.Join(strings.TrimSpace(string(out)), "git-http-backend"), nil
}
