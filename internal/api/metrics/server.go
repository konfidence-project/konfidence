package metrics

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// disabledAddr turns the metrics listener off, mirroring the controller's
// metricsBindAddress convention.
const disabledAddr = "0"

var (
	nowFunc   = time.Now
	sinceFunc = time.Since
)

// Server serves /metrics on its own listener.
type Server struct {
	addr            string
	gatherer        prometheus.Gatherer
	logger          *slog.Logger
	shutdownTimeout time.Duration
}

// NewServer creates a metrics server. An addr of "0" disables it.
func NewServer(addr string, g prometheus.Gatherer, logger *slog.Logger, shutdownTimeout time.Duration) *Server {
	return &Server{addr: addr, gatherer: g, logger: logger, shutdownTimeout: shutdownTimeout}
}

// ListenAndServe blocks until ctx is cancelled or serving fails. onAddr
// receives the bound address once listening. A disabled server returns nil
// immediately.
func (s *Server) ListenAndServe(ctx context.Context, onAddr ...func(string)) error {
	if s.addr == disabledAddr {
		s.logger.Info("metrics server disabled")
		return nil
	}

	ln, err := net.Listen("tcp", s.addr)
	if err != nil {
		return fmt.Errorf("failed to listen on %s: %w", s.addr, err)
	}
	defer func() { _ = ln.Close() }()

	mux := http.NewServeMux()
	mux.Handle("/metrics", promhttp.HandlerFor(s.gatherer, promhttp.HandlerOpts{}))
	srv := &http.Server{Handler: mux, ReadHeaderTimeout: 10 * time.Second}

	if len(onAddr) > 0 && onAddr[0] != nil {
		onAddr[0](ln.Addr().String())
	}

	serveErr := make(chan error, 1)
	go func() {
		s.logger.Info("metrics server starting", "addr", ln.Addr().String())
		serveErr <- srv.Serve(ln)
	}()

	select {
	case err := <-serveErr:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return fmt.Errorf("metrics server error: %w", err)
	case <-ctx.Done():
	}

	s.logger.Info("shutting down metrics server")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), s.shutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("metrics server shutdown failed: %w", errors.Join(err, srv.Close()))
	}
	return nil
}
