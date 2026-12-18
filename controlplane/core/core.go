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
	"time"

	"connectrpc.com/connect/v2"
	"github.com/jackc/pgx/v5"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/api/konfidence/auth/v1alpha1/authv1alpha1connect"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/api/konfidence/member/v1alpha1/memberv1alpha1connect"
	"konfidence.cloud/api/konfidence/organisation/v1alpha1/organisationv1alpha1connect"
	"konfidence.cloud/api/konfidence/setup/v1alpha1/setupv1alpha1connect"
	"konfidence.cloud/api/konfidence/superadmin/v1alpha1/superadminv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/keyring"
	"konfidence.cloud/controlplane/core/internal/login"
	"konfidence.cloud/controlplane/core/internal/member"
	"konfidence.cloud/controlplane/core/internal/organisation"
	"konfidence.cloud/controlplane/core/internal/setup"
	"konfidence.cloud/controlplane/core/internal/superadmin"
	"konfidence.cloud/controlplane/core/internal/validation"
	"konfidence.cloud/internal/runtime"
)

// options lets tests add public methods and choose the UI files.
type options struct {
	publicMethods []connect.Method // wrapped and registered like setup, before the start check of D-580
	ui            fs.FS            // nil means webui.Files()
	queryTracer   pgx.QueryTracer  // nil in production
	now           func() time.Time // nil in production; tests fix the clock of the login attempts
}

// Component returns the registry entry of the core.
func Component() runtime.Component { return newComponent(options{}) }

func newComponent(opts options) runtime.Component {
	return runtime.DefineCore(config{}, func(ctx context.Context, env runtime.CoreEnv, cfg config) (runtime.Service, error) {
		return newCore(ctx, env, cfg, opts)
	})
}

// publicMethods lists the methods of the public services, unwrapped.
func publicMethods(
	setupSvc setupv1alpha1connect.SetupServiceHandler,
	superadminSvc superadminv1alpha1connect.SuperadminServiceHandler,
	organisationSvc organisationv1alpha1connect.OrganisationServiceHandler,
	memberSvc memberv1alpha1connect.MemberServiceHandler,
	authSvc authv1alpha1connect.AuthServiceHandler,
) []connect.Method {
	var methods []connect.Method
	methods = append(methods, access.Methods(func(s *connect.Server) { setupv1alpha1connect.RegisterSetupServiceHandler(s, setupSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { superadminv1alpha1connect.RegisterSuperadminServiceHandler(s, superadminSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { organisationv1alpha1connect.RegisterOrganisationServiceHandler(s, organisationSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { memberv1alpha1connect.RegisterMemberServiceHandler(s, memberSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { authv1alpha1connect.RegisterAuthServiceHandler(s, authSvc) })...)
	return methods
}

// internalMethods lists the methods of the internal services, unwrapped.
func internalMethods(issuerSvc issuerv1connect.IssuerServiceHandler, keyringSvc keyringv1connect.KeyringServiceHandler) []connect.Method {
	var methods []connect.Method
	methods = append(methods, access.Methods(func(s *connect.Server) { issuerv1connect.RegisterIssuerServiceHandler(s, issuerSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { keyringv1connect.RegisterKeyringServiceHandler(s, keyringSvc) })...)
	return methods
}

func newCore(ctx context.Context, env runtime.CoreEnv, cfg config, opts options) (runtime.Service, error) {
	// The check runs before any other work, so a bad rule stops the start
	// without a database (D-580).
	if err := access.CheckRules(append(publicMethods(
		setupv1alpha1connect.UnimplementedSetupServiceHandler{},
		superadminv1alpha1connect.UnimplementedSuperadminServiceHandler{},
		organisationv1alpha1connect.UnimplementedOrganisationServiceHandler{},
		memberv1alpha1connect.UnimplementedMemberServiceHandler{},
		authv1alpha1connect.UnimplementedAuthServiceHandler{},
	), opts.publicMethods...)); err != nil {
		return nil, fmt.Errorf("public api: %w", err)
	}
	if err := access.CheckInternal(internalMethods(
		issuerv1connect.UnimplementedIssuerServiceHandler{},
		keyringv1connect.UnimplementedKeyringServiceHandler{},
	)); err != nil {
		return nil, fmt.Errorf("internal api: %w", err)
	}
	if env.PublicURL == nil {
		return nil, errors.New("publicURL must be set")
	}
	issuer, err := env.Dial("issuer")
	if err != nil {
		return nil, fmt.Errorf("dial issuer: %w", err)
	}
	keyringConn, err := env.Dial("keyring")
	if err != nil {
		return nil, fmt.Errorf("dial keyring: %w", err)
	}

	pool, err := db.Open(ctx, db.Config{URL: cfg.Database.URL, MaxConns: cfg.Database.MaxConns, Tracer: opts.queryTracer})
	if err != nil {
		return nil, fmt.Errorf("open database: %w", err)
	}
	passkeys := issuerv1connect.NewPasskeyServiceClient(issuer)
	credentials := issuerv1connect.NewCredentialServiceClient(issuer)
	keyringClient := keyring.NewClient(pool, keyringv1connect.NewKeyringServiceClient(keyringConn), env.Logger)
	methods := append(publicMethods(
		setup.New(pool, passkeys, env.PublicURL, env.Logger),
		superadmin.New(pool, passkeys, env.PublicURL, env.Logger),
		organisation.NewService(pool, env.PublicURL, env.Logger),
		member.New(pool, passkeys, credentials, env.PublicURL, env.Logger),
		login.NewForwarder(authv1alpha1connect.NewAuthServiceClient(issuer)),
	), opts.publicMethods...)
	versions, err := embeddedVersions()
	if err != nil {
		pool.Close()
		return nil, err
	}

	// connect-go applies server interceptors only in NewServer, and the runtime
	// owns the server, so each handler carries its chain (core spec §5).
	hideCauses := apierror.HideCauses(env.Logger)
	authenticate := access.Authenticate(login.CookieName(env.PublicURL), login.NewSessions(pool))
	for _, m := range methods {
		m.Handler = hideCauses(authenticate(validation.Interceptor(access.Interceptor(m.Handler))))
		env.Servers.Public.Register(m)
	}
	env.Servers.Public.SetUnknownHandler(func(context.Context, connect.Spec, connect.ServerStream) error {
		return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "unknown procedure")
	})

	// Calls reach these methods in the process and over the network (D-664), so
	// each method checks the component against the access table.
	for _, m := range internalMethods(
		login.NewIssuerService(pool, keyringClient, env.PublicURL, env.Logger, opts.now),
		keyring.NewForwarder(pool, keyringv1connect.NewKeyringServiceClient(keyringConn), env.Logger),
	) {
		m.Handler = hideCauses(access.Internal(m.Handler))
		env.Servers.Internal.Register(m)
	}
	if err := mountRoutes(env, cfg, opts); err != nil {
		pool.Close()
		return nil, err
	}

	svc := &service{pool: pool, keyring: keyringClient, ready: &readiness{pool: pool, log: env.Logger, wanted: versions}, log: env.Logger}
	if cfg.Setup.LogLink {
		svc.publicURL = env.PublicURL
	}
	return svc, nil
}

// service closes the pool once the process drains.
type service struct {
	pool    *db.Pool
	keyring *keyring.Client
	ready *readiness
	log   *slog.Logger
	// publicURL is set only while core.setup.logLink is on.
	publicURL *url.URL
}

func (s *service) Run(ctx context.Context) error {
	// The start steps need every migration, and the core turns ready only
	// after them (core spec §9, keyring spec §7.1). A failed step stops the
	// process, and its error names the reason of the keyring.
	if err := s.startKeyring(ctx); err != nil {
		s.pool.Close()
		return err
	}
	if s.publicURL != nil {
		s.logSetupLink(ctx)
	}
	<-ctx.Done()
	s.pool.Close()
	return nil
}

func (s *service) Ready() error { return s.ready.Ready() }

// startKeyring waits for the migrations, then runs the start steps once.
func (s *service) startKeyring(ctx context.Context) error {
	for s.ready.migrated() != nil {
		select {
		case <-ctx.Done():
			return nil
		case <-time.After(readyPoll):
		}
	}
	exist, err := account.AccountExists(ctx, s.pool)
	if err != nil {
		return err
	}
	if err := s.keyring.Start(ctx, exist); err != nil {
		s.log.Error("start keyring", "error", err)
		return err
	}
	s.ready.started.Store(true)
	return nil
}
