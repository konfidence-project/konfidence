// Package issuer handles login and issues tokens and issuer keys.
package issuer

import (
	"context"
	"errors"
	"fmt"
	"time"

	"konfidence.cloud/api/konfidence/auth/v1alpha1/authv1alpha1connect"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/issuer/internal/auth"
	"konfidence.cloud/controlplane/issuer/internal/authenticator"
	"konfidence.cloud/controlplane/issuer/internal/credential"
	"konfidence.cloud/controlplane/issuer/internal/passkey"
	"konfidence.cloud/controlplane/issuer/internal/password"
	"konfidence.cloud/internal/runtime"
)

// Config is the section issuer.
type Config struct {
	PasswordHashing PasswordHashing `yaml:"passwordHashing"`
}

// PasswordHashing limits the Argon2id work (issuer spec §5.3).
type PasswordHashing struct {
	// MaxParallel is how many hashes run at once. Each takes 64 MiB.
	MaxParallel int `yaml:"maxParallel"`
}

func defaultConfig() Config {
	return Config{PasswordHashing: PasswordHashing{MaxParallel: 4}}
}

// Component returns the issuer as a request-path component.
func Component() runtime.Component {
	return runtime.DefineRequestPath("issuer", defaultConfig(), New)
}

// New builds the issuer with the wall clock.
func New(ctx context.Context, env runtime.RequestPathEnv, cfg Config) (runtime.Service, error) {
	return build(ctx, env, cfg, time.Now)
}

func newService(ctx context.Context, env runtime.RequestPathEnv, now func() time.Time, opts ...password.Option) (runtime.Service, error) {
	return build(ctx, env, defaultConfig(), now, opts...)
}

func build(_ context.Context, env runtime.RequestPathEnv, cfg Config, now func() time.Time, opts ...password.Option) (runtime.Service, error) {
	if env.PublicURL == nil {
		return nil, errors.New("issuer: publicURL is empty")
	}
	if cfg.PasswordHashing.MaxParallel < 1 {
		return nil, fmt.Errorf("issuer: passwordHashing.maxParallel is %d, want at least 1", cfg.PasswordHashing.MaxParallel)
	}
	svc, err := passkey.New(env.PublicURL, now)
	if err != nil {
		return nil, err
	}
	issuerv1connect.RegisterPasskeyServiceHandler(env.Internal, svc)
	keyring := keyringv1connect.NewKeyringServiceClient(env.Core)
	hasher := password.New(keyring, cfg.PasswordHashing.MaxParallel, opts...)
	auths := authenticator.New(keyring, now)
	issuerv1connect.RegisterCredentialServiceHandler(env.Internal, credential.New(hasher, auths))
	login, err := auth.New(env.PublicURL, env.Core, hasher, auths, env.Logger, now)
	if err != nil {
		return nil, err
	}
	authv1alpha1connect.RegisterAuthServiceHandler(env.Internal, login)
	return runtime.HandlersOnly(), nil
}
