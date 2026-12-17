// Package issuer handles login and issues tokens and issuer keys.
package issuer

import (
	"context"
	"errors"
	"time"

	"konfidence.cloud/api/konfidence/auth/v1alpha1/authv1alpha1connect"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/controlplane/issuer/internal/auth"
	"konfidence.cloud/controlplane/issuer/internal/passkey"
	"konfidence.cloud/internal/runtime"
)

// Config is the section issuer. It has no keys yet.
type Config struct{}

// Component returns the issuer as a request-path component.
func Component() runtime.Component {
	return runtime.DefineRequestPath("issuer", Config{}, New)
}

// New builds the issuer with the wall clock.
func New(ctx context.Context, env runtime.RequestPathEnv, _ Config) (runtime.Service, error) {
	return newService(ctx, env, time.Now)
}

func newService(_ context.Context, env runtime.RequestPathEnv, now func() time.Time) (runtime.Service, error) {
	if env.PublicURL == nil {
		return nil, errors.New("issuer: publicURL is empty")
	}
	svc, err := passkey.New(env.PublicURL, now)
	if err != nil {
		return nil, err
	}
	issuerv1connect.RegisterPasskeyServiceHandler(env.Internal, svc)
	login, err := auth.New(env.PublicURL, env.Core, env.Logger, now)
	if err != nil {
		return nil, err
	}
	authv1alpha1connect.RegisterAuthServiceHandler(env.Internal, login)
	return runtime.HandlersOnly(), nil
}
