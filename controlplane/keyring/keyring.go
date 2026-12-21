// Package keyring holds the KEK of an installation and uses the wrapped keys
// that the core passes with each call (keyring spec §3).
package keyring

import (
	"context"
	"crypto/x509"

	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/keyring/internal/github"
	"konfidence.cloud/controlplane/keyring/internal/kek"
	"konfidence.cloud/controlplane/keyring/internal/keyfile"
	"konfidence.cloud/controlplane/keyring/internal/signing"
	"konfidence.cloud/internal/runtime"
)

// Config is the section keyring.
type Config struct {
	// KEK names the file of the key-encryption key.
	KEK KEKConfig `yaml:"kek"`
	// File is the key file of version 0.2.0, which Unlock reads once. Empty
	// means konfidence/keyring.json in the XDG config home. The default stays
	// empty so `config defaults` prints no path of the person who runs it.
	File string `yaml:"file"`
}

// KEKConfig is the section keyring.kek.
type KEKConfig struct {
	// File is the KEK file. Empty means konfidence/keyring.kek in the XDG
	// config home.
	File string `yaml:"file"`
}

// Component returns the keyring as a request-path component.
func Component() runtime.Component { return ComponentWith() }

// ComponentWith is Component with test options (keyring spec §6.6).
func ComponentWith(opts ...Option) runtime.Component {
	return runtime.DefineRequestPath("keyring", Config{}, func(ctx context.Context, env runtime.RequestPathEnv, cfg Config) (runtime.Service, error) {
		return New(ctx, env, cfg, opts...)
	})
}

// Option changes the keyring for a test. No configuration key sets one (D-1022).
type Option func(*options)

type options struct {
	githubBase string
	githubCA   *x509.CertPool
}

// WithGitHubAPI points the call of SealGitHubAppToken at baseURL, which the
// keyring extends with /app/installations/{id}/access_tokens, and verifies TLS
// against ca.
func WithGitHubAPI(baseURL string, ca *x509.CertPool) Option {
	return func(o *options) { o.githubBase, o.githubCA = baseURL, ca }
}

// New reads the KEK file. A missing file is no error: the keyring then starts
// without a KEK, and Unlock looks again (keyring spec §5.1).
func New(_ context.Context, env runtime.RequestPathEnv, cfg Config, opts ...Option) (runtime.Service, error) {
	var o options
	for _, opt := range opts {
		opt(&o)
	}
	kekPath, err := kek.Resolve(cfg.KEK.File)
	if err != nil {
		return nil, err
	}
	keyFilePath, err := keyfile.Resolve(cfg.File)
	if err != nil {
		return nil, err
	}
	svc, err := signing.New(kekPath, keyFilePath, env.Logger, github.New(o.githubBase, o.githubCA))
	if err != nil {
		return nil, err
	}
	keyringv1connect.RegisterKeyringServiceHandler(env.Internal, svc)
	return runtime.HandlersOnly(), nil
}
