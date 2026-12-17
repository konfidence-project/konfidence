// Package core serves the API, owns the database, and brokers jobs to the
// other components.
package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"net/url"

	"connectrpc.com/connect/v2"
	"github.com/jackc/pgx/v5"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/api/konfidence/setup/v1alpha1/setupv1alpha1connect"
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
	queryTracer   pgx.QueryTracer  // nil in production
}

// Component returns the registry entry of the core.
func Component() runtime.Component { return newComponent(options{}) }

func newComponent(opts options) runtime.Component {
	return runtime.DefineCore(config{}, func(ctx context.Context, env runtime.CoreEnv, cfg config) (runtime.Service, error) {
		return newCore(ctx, env, cfg, opts)
	})
}

func newCore(ctx context.Context, env runtime.CoreEnv, cfg config, opts options) (runtime.Service, error) {
	// The check runs before any other work, so a bad rule stops the start
	// without a database (D-580).
	if err := access.CheckRules(append(setup.Methods(setupv1alpha1connect.UnimplementedSetupServiceHandler{}), opts.publicMethods...)); err != nil {
		return nil, fmt.Errorf("public api: %w", err)
	}
	if env.PublicURL == nil {
		return nil, errors.New("publicURL must be set")
	}
	issuer, err := env.Dial("issuer")
	if err != nil {
		return nil, fmt.Errorf("dial issuer: %w", err)
	}

	pool, err := db.Open(ctx, db.Config{URL: cfg.Database.URL, MaxConns: cfg.Database.MaxConns, Tracer: opts.queryTracer})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	methods := append(setup.Methods(setup.New(pool, issuerv1connect.NewPasskeyServiceClient(issuer), env.PublicURL)), opts.publicMethods...)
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

	svc := &service{pool: pool, ready: &readiness{pool: pool, log: env.Logger, wanted: versions}, log: env.Logger}
	if cfg.Setup.LogLink {
		svc.publicURL = env.PublicURL
	}
	return svc, nil
}

// service closes the pool once the process drains.
type service struct {
	pool  *db.Pool
	ready *readiness
	log   *slog.Logger
	// publicURL is set only while core.setup.logLink is on.
	publicURL *url.URL
}

func (s *service) Run(ctx context.Context) error {
	if s.publicURL != nil {
		s.logSetupLink(ctx)
	}
	<-ctx.Done()
	s.pool.Close()
	return nil
}

func (s *service) Ready() error { return s.ready.Ready() }
