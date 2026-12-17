package runtime

import (
	"context"
	"crypto/tls"
	"crypto/x509"
	"fmt"
	"log/slog"
	"os"
	"sync"

	"github.com/go-logr/logr"
	"sigs.k8s.io/controller-runtime/pkg/certwatcher"
	ctrllog "sigs.k8s.io/controller-runtime/pkg/log"
)

var routeCertwatcherLogs sync.Once

// currentDefault follows slog.Default at each record, so certwatcher logs reach
// the logger the process uses even when a caller swaps it after start.
type currentDefault struct{ slog.Handler }

func (currentDefault) Enabled(ctx context.Context, l slog.Level) bool {
	return slog.Default().Handler().Enabled(ctx, l)
}

func (currentDefault) Handle(ctx context.Context, r slog.Record) error {
	return slog.Default().Handler().Handle(ctx, r)
}

// watchCertificate loads a certificate and its key and reloads both when the
// files change (§10, D-213).
func (p *process) watchCertificate(cert, key string) (*certwatcher.CertWatcher, error) {
	routeCertwatcherLogs.Do(func() {
		ctrllog.SetLogger(logr.FromSlogHandler(currentDefault{slog.Default().Handler()}))
	})
	w, err := certwatcher.New(cert, key)
	if err != nil {
		return nil, fmt.Errorf("load certificate %s: %w", cert, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		defer close(done)
		if err := w.Start(ctx); err != nil {
			p.log.Error("certificate watcher stopped", "certificate", cert, "error", err)
		}
	}()
	p.certStops = append(p.certStops, func() {
		cancel()
		<-done
	})
	return w, nil
}

func (p *process) stopCerts() {
	for _, stop := range p.certStops {
		stop()
	}
}

// serverTLS serves the certificate of w to every new connection.
func serverTLS(w *certwatcher.CertWatcher) *tls.Config {
	return &tls.Config{
		MinVersion:     tls.VersionTLS12,
		GetCertificate: w.GetCertificate,
	}
}

// identityTLS serves the identity of the pod and requires a client certificate
// from the identity CA (§10).
func identityTLS(w *certwatcher.CertWatcher, caFile string) (*tls.Config, error) {
	pem, err := os.ReadFile(caFile)
	if err != nil {
		return nil, fmt.Errorf("read identity.ca: %w", err)
	}
	pool := x509.NewCertPool()
	if !pool.AppendCertsFromPEM(pem) {
		return nil, fmt.Errorf("identity.ca %s holds no certificate", caFile)
	}
	cfg := serverTLS(w)
	cfg.ClientAuth = tls.RequireAndVerifyClientCert
	cfg.ClientCAs = pool
	return cfg, nil
}
