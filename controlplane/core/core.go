// Package core serves the API, owns the database, and brokers jobs to the
// other components.
package core

import (
	"context"
	"fmt"
	"io/fs"

	"connectrpc.com/connect/v2"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/setup"
	"konfidence.cloud/controlplane/core/internal/validation"
	"konfidence.cloud/internal/runtime"
)

// options lets tests add public methods and choose the UI files.
type options struct {
	publicMethods []connect.Method // wrapped and registered like setup, before the start check of D-580
	ui            fs.FS            // nil means webui.Files()
}

// Component returns the registry entry of the core.
func Component() runtime.Component { return newComponent(options{}) }

func newComponent(opts options) runtime.Component {
	return runtime.DefineCore(config{}, func(ctx context.Context, env runtime.CoreEnv, cfg config) (runtime.Service, error) {
		return newCore(ctx, env, cfg, opts)
	})
}

func newCore(ctx context.Context, env runtime.CoreEnv, cfg config, opts options) (runtime.Service, error) {
	methods := append(setup.New().Methods(), opts.publicMethods...)
	// The check runs before the pool opens, so a bad rule stops the start
	// without a database (D-580).
	if err := access.CheckRules(methods); err != nil {
		return nil, fmt.Errorf("public api: %w", err)
	}

	pool, err := db.Open(ctx, db.Config{URL: cfg.Database.URL, MaxConns: cfg.Database.MaxConns})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	versions, err := embeddedVersions()
	if err != nil {
		pool.Close()
		return nil, err
	}

	// connect-go applies server interceptors only in NewServer, and the runtime
	// owns the server, so each handler carries its chain (core spec §5).
	hideCauses := apierror.HideCauses(env.Logger)
	for _, m := range methods {
		m.Handler = hideCauses(access.Authenticate(validation.Interceptor(access.Interceptor(m.Handler))))
		env.Servers.Public.Register(m)
	}
	env.Servers.Public.SetUnknownHandler(func(context.Context, connect.Spec, connect.ServerStream) error {
		return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "unknown procedure")
	})
	if err := mountRoutes(env, cfg, opts); err != nil {
		pool.Close()
		return nil, err
	}

	return &service{pool: pool, ready: &readiness{pool: pool, log: env.Logger, wanted: versions}}, nil
}

// service closes the pool once the process drains.
type service struct {
	pool  *db.Pool
	ready *readiness
}

func (s *service) Run(ctx context.Context) error {
	<-ctx.Done()
	s.pool.Close()
	return nil
}

func (s *service) Ready() error { return s.ready.Ready() }
