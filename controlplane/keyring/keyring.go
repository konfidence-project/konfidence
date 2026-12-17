// Package keyring holds the signing keys and the pepper key of an
// installation, and uses them for the core (keyring spec §3).
package keyring

import (
	"context"
	"fmt"

	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/keyring/internal/keyfile"
	"konfidence.cloud/controlplane/keyring/internal/signing"
	"konfidence.cloud/internal/runtime"
)

// Config is the section keyring.
type Config struct {
	// File is the key file. Empty means konfidence/keyring.json in the XDG
	// config home. The default stays empty so `config defaults` prints no
	// path of the person who runs it.
	File string `yaml:"file"`
}

// Component returns the keyring as a request-path component.
func Component() runtime.Component {
	return runtime.DefineRequestPath("keyring", Config{}, New)
}

// New opens and locks the key file. The lock lives until Run ends, or until
// New fails.
func New(_ context.Context, env runtime.RequestPathEnv, cfg Config) (runtime.Service, error) {
	path, err := keyfile.Resolve(cfg.File)
	if err != nil {
		return nil, err
	}
	file, err := keyfile.Open(path, env.Logger)
	if err != nil {
		return nil, err
	}
	keyringv1connect.RegisterKeyringServiceHandler(env.Internal, signing.New(file))
	return &service{file: file}, nil
}

type service struct{ file *keyfile.File }

// Run blocks until ctx ends, then releases the lock.
func (s *service) Run(ctx context.Context) error {
	<-ctx.Done()
	if err := s.file.Close(); err != nil {
		return fmt.Errorf("keyring: %w", err)
	}
	return nil
}

func (s *service) Ready() error { return nil }
