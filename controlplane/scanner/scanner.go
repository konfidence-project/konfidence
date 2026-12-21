// Package scanner reads Git and reports the tips and path states of the
// repositories that applications name. The core compares them and starts the
// builds (scanner spec §3).
package scanner

import (
	"context"
	"crypto/x509"
	"fmt"

	"golang.org/x/crypto/ssh"

	"konfidence.cloud/controlplane/scanner/internal/credential"
	"konfidence.cloud/controlplane/scanner/internal/git"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/jobs/catalog"
	"konfidence.cloud/internal/runtime"
)

// Component returns the scanner as a worker.
func Component() runtime.Component { return ComponentWith() }

// ComponentWith is Component with test options (scanner spec §9, D-1022).
func ComponentWith(opts ...Option) runtime.Component {
	return runtime.Define("scanner", defaultConfig(), func(ctx context.Context, env runtime.Env, cfg Config) (runtime.Service, error) {
		return New(ctx, env, cfg, opts...)
	})
}

// Option changes the scanner for a test. No configuration key sets one (D-1022).
type Option func(*options)

type options struct {
	httpsAddr string
	sshAddr   string
	ca        *x509.CertPool
	hostKeys  []ssh.PublicKey
}

func defaultOptions() options {
	return options{
		httpsAddr: "github.com",
		sshAddr:   "github.com:22",
		hostKeys:  credential.GitHubHostKeys(),
	}
}

// WithGitHub points the scanner at another server instead of github.com: the
// address of HTTPS, the address of SSH, the CA of the HTTPS certificate, and
// the host keys that SSH accepts.
func WithGitHub(httpsAddr, sshAddr string, ca *x509.CertPool, hostKeys []ssh.PublicKey) Option {
	return func(o *options) {
		o.httpsAddr, o.sshAddr, o.ca, o.hostKeys = httpsAddr, sshAddr, ca, hostKeys
	}
}

// New subscribes to the sweeps with a capacity of 1, and to the scans with the
// configured concurrency (scanner spec §4). The queue of sweeps is apart from
// the queue of scans, so a slow scan never delays a sweep.
func New(_ context.Context, env runtime.Env, cfg Config, opts ...Option) (runtime.Service, error) {
	if err := cfg.Validate(); err != nil {
		return nil, fmt.Errorf("scanner: %w", err)
	}
	o := defaultOptions()
	for _, opt := range opts {
		opt(&o)
	}
	client, err := git.New(git.Settings{
		WorkDir:        cfg.WorkDir,
		ListTimeout:    cfg.Limits.ListTimeout,
		FetchTimeout:   cfg.Limits.FetchTimeout,
		RepositorySize: cfg.Limits.RepositorySize,
		ListSize:       cfg.Limits.ListSize,
	})
	if err != nil {
		return nil, fmt.Errorf("scanner: %w", err)
	}
	h := newHandlers(env, client, o)
	svc, err := jobs.Subscribe(env).
		Queue(catalog.ScanSweeps, 1).
		Queue(catalog.Scans, cfg.Concurrency).
		Handle(catalog.SweepRepositories.With(h.sweep)).
		Handle(catalog.ScanRepository.With(h.scan)).
		Build()
	if err != nil {
		return nil, fmt.Errorf("scanner: %w", err)
	}
	return svc, nil
}
