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
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/api/konfidence/access/v1alpha1/accessv1alpha1connect"
	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/api/konfidence/application/v1alpha1/applicationv1alpha1connect"
	"konfidence.cloud/api/konfidence/auth/v1alpha1/authv1alpha1connect"
	"konfidence.cloud/api/konfidence/bridge/v1alpha1/bridgev1alpha1connect"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/api/konfidence/internalapi/jobs/v1/jobsv1connect"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/api/konfidence/internalapi/scanner/v1/scannerv1connect"
	"konfidence.cloud/api/konfidence/jobs/v1alpha1/jobsv1alpha1connect"
	"konfidence.cloud/api/konfidence/landscape/v1alpha1/landscapev1alpha1connect"
	"konfidence.cloud/api/konfidence/member/v1alpha1/memberv1alpha1connect"
	"konfidence.cloud/api/konfidence/organisation/v1alpha1/organisationv1alpha1connect"
	"konfidence.cloud/api/konfidence/project/v1alpha1/projectv1alpha1connect"
	"konfidence.cloud/api/konfidence/repository/v1alpha1/repositoryv1alpha1connect"
	"konfidence.cloud/api/konfidence/setup/v1alpha1/setupv1alpha1connect"
	"konfidence.cloud/api/konfidence/superadmin/v1alpha1/superadminv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/application"
	"konfidence.cloud/controlplane/core/internal/binding"
	"konfidence.cloud/controlplane/core/internal/broker"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/keyring"
	"konfidence.cloud/controlplane/core/internal/landscape"
	"konfidence.cloud/controlplane/core/internal/login"
	"konfidence.cloud/controlplane/core/internal/member"
	"konfidence.cloud/controlplane/core/internal/organisation"
	"konfidence.cloud/controlplane/core/internal/project"
	"konfidence.cloud/controlplane/core/internal/repository"
	"konfidence.cloud/controlplane/core/internal/setup"
	"konfidence.cloud/controlplane/core/internal/superadmin"
	"konfidence.cloud/controlplane/core/internal/validation"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/runtime"
)

// options lets tests add public methods and choose the UI files.
type options struct {
	publicMethods []connect.Method // wrapped and registered like setup, before the start check of D-580
	ui            fs.FS            // nil means webui.Files()
	queryTracer   pgx.QueryTracer  // nil in production
	now           func() time.Time // nil in production; tests fix the clock of the login attempts
	bridgeVersion string

	jobSchedules  []jobs.Schedule                // nil means the catalog; tests bring a short sweep
	jobQueues     []jobs.Queue                   // nil means the catalog (D-862); tests bring queues because the catalog ships empty (D-855)
	brokerCreated func(*broker.Broker, *db.Pool) // nil in production; tests enqueue through the broker of the core
}

// Component returns the registry entry of the core.
func Component() runtime.Component { return ComponentWithVersion("2.0.0") }

// ComponentWithVersion supplies the binary version checked on the bridge port.
func ComponentWithVersion(version string) runtime.Component {
	if version == "dev" {
		version = "2.0.0"
	}
	return newComponent(options{bridgeVersion: version})
}

func newComponent(opts options) runtime.Component {
	return runtime.DefineCore(defaultConfig(), func(ctx context.Context, env runtime.CoreEnv, cfg config) (runtime.Service, error) {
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
	roleSvc accessv1alpha1connect.RoleServiceHandler,
	bindingSvc accessv1alpha1connect.BindingServiceHandler,
	projectSvc projectv1alpha1connect.ProjectServiceHandler,
	settingsSvc organisationv1alpha1connect.OrganisationSettingsServiceHandler,
	backgroundSvc jobsv1alpha1connect.BackgroundJobServiceHandler,
	landscapeSvc landscapev1alpha1connect.LandscapeServiceHandler,
	repositorySvc repositoryv1alpha1connect.RepositoryServiceHandler,
	applicationSvc applicationv1alpha1connect.ApplicationServiceHandler,
) []connect.Method {
	var methods []connect.Method
	methods = append(methods, access.Methods(func(s *connect.Server) { setupv1alpha1connect.RegisterSetupServiceHandler(s, setupSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { superadminv1alpha1connect.RegisterSuperadminServiceHandler(s, superadminSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) {
		organisationv1alpha1connect.RegisterOrganisationServiceHandler(s, organisationSvc)
	})...)
	methods = append(methods, access.Methods(func(s *connect.Server) { memberv1alpha1connect.RegisterMemberServiceHandler(s, memberSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { authv1alpha1connect.RegisterAuthServiceHandler(s, authSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { accessv1alpha1connect.RegisterRoleServiceHandler(s, roleSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { accessv1alpha1connect.RegisterBindingServiceHandler(s, bindingSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { projectv1alpha1connect.RegisterProjectServiceHandler(s, projectSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) {
		organisationv1alpha1connect.RegisterOrganisationSettingsServiceHandler(s, settingsSvc)
	})...)
	methods = append(methods, access.Methods(func(s *connect.Server) {
		jobsv1alpha1connect.RegisterBackgroundJobServiceHandler(s, backgroundSvc)
	})...)
	methods = append(methods, access.Methods(func(s *connect.Server) { landscapev1alpha1connect.RegisterLandscapeServiceHandler(s, landscapeSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { repositoryv1alpha1connect.RegisterRepositoryServiceHandler(s, repositorySvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) {
		applicationv1alpha1connect.RegisterApplicationServiceHandler(s, applicationSvc)
	})...)
	return methods
}

// internalMethods lists the methods of the internal services, unwrapped.
func internalMethods(
	issuerSvc issuerv1connect.IssuerServiceHandler,
	keyringSvc keyringv1connect.KeyringServiceHandler,
	jobsSvc jobsv1connect.JobServiceHandler,
	scannerSvc scannerv1connect.ScannerServiceHandler,
) []connect.Method {
	var methods []connect.Method
	methods = append(methods, access.Methods(func(s *connect.Server) { issuerv1connect.RegisterIssuerServiceHandler(s, issuerSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { keyringv1connect.RegisterKeyringServiceHandler(s, keyringSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { jobsv1connect.RegisterJobServiceHandler(s, jobsSvc) })...)
	methods = append(methods, access.Methods(func(s *connect.Server) { scannerv1connect.RegisterScannerServiceHandler(s, scannerSvc) })...)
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
		accessv1alpha1connect.UnimplementedRoleServiceHandler{},
		accessv1alpha1connect.UnimplementedBindingServiceHandler{},
		projectv1alpha1connect.UnimplementedProjectServiceHandler{},
		organisationv1alpha1connect.UnimplementedOrganisationSettingsServiceHandler{},
		jobsv1alpha1connect.UnimplementedBackgroundJobServiceHandler{},
		landscapev1alpha1connect.UnimplementedLandscapeServiceHandler{},
		repositoryv1alpha1connect.UnimplementedRepositoryServiceHandler{},
		applicationv1alpha1connect.UnimplementedApplicationServiceHandler{},
	), opts.publicMethods...)); err != nil {
		return nil, fmt.Errorf("public api: %w", err)
	}
	if err := access.CheckInternal(internalMethods(
		issuerv1connect.UnimplementedIssuerServiceHandler{},
		keyringv1connect.UnimplementedKeyringServiceHandler{},
		jobsv1connect.UnimplementedJobServiceHandler{},
		scannerv1connect.UnimplementedScannerServiceHandler{},
	)); err != nil {
		return nil, fmt.Errorf("internal api: %w", err)
	}
	if env.PublicURL == nil {
		return nil, errors.New("publicURL must be set")
	}
	trusted, err := cfg.trustedProxies()
	if err != nil {
		return nil, err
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
	var brokerOpts []broker.Option
	if opts.jobQueues != nil {
		brokerOpts = append(brokerOpts, broker.WithQueues(opts.jobQueues...))
	}
	// A test that brings its own queues gets no schedule of the catalog, whose
	// queues it may lack.
	if opts.jobSchedules != nil || opts.jobQueues != nil {
		brokerOpts = append(brokerOpts, broker.WithSchedules(opts.jobSchedules...))
	}
	jobBroker, err := broker.New(pool, env.Logger, cfg.Jobs, brokerOpts...)
	if err != nil {
		pool.Close()
		return nil, fmt.Errorf("create broker: %w", err)
	}
	if opts.brokerCreated != nil {
		opts.brokerCreated(jobBroker, pool)
	}
	passkeys := issuerv1connect.NewPasskeyServiceClient(issuer)
	credentials := issuerv1connect.NewCredentialServiceClient(issuer)
	keyringClient := keyring.NewClient(pool, keyringv1connect.NewKeyringServiceClient(keyringConn), env.Logger)
	// release is built inside repository.RecordScan through release.NewReleases
	// on the broker, so no service of its own is served yet.
	repositorySvc := repository.NewService(pool, keyringClient, jobBroker, env.Logger)
	methods := append(publicMethods(
		setup.New(pool, passkeys, env.PublicURL, cfg.Sudo.Length, trusted, env.Logger),
		superadmin.New(pool, passkeys, env.PublicURL, cfg.Sudo.Length, trusted, env.Logger),
		organisation.NewService(pool, env.PublicURL, env.Logger),
		member.New(pool, passkeys, credentials, env.PublicURL, cfg.Sudo.Length, trusted, env.Logger),
		login.NewForwarder(authv1alpha1connect.NewAuthServiceClient(issuer), trusted),
		access.NewRoleService(),
		binding.NewService(pool, env.Logger),
		project.NewService(pool, env.Logger),
		organisation.NewSettingsService(pool, env.Logger),
		jobBroker.BackgroundHandler(),
		landscape.NewService(pool, cfg.Enrolment.CodeLifetime, env.Logger),
		repositorySvc,
		application.NewService(pool, jobBroker, env.Logger),
	), opts.publicMethods...)
	versions, err := embeddedVersions()
	if err != nil {
		pool.Close()
		return nil, err
	}

	// connect-go applies server interceptors only in NewServer, and the runtime
	// owns the server, so each handler carries its chain (core spec §5).
	hideCauses := apierror.HideCauses(env.Logger)
	version := opts.bridgeVersion
	if version == "" {
		version = "2.0.0"
	}
	for _, m := range access.Methods(func(s *connect.Server) {
		bridgev1alpha1connect.RegisterBridgeServiceHandler(s, landscape.NewBridgeService(pool, version, env.Logger))
	}) {
		m.Handler = hideCauses(m.Handler)
		env.Servers.Bridge.Register(m)
	}
	authenticate := access.Authenticate(login.CookieName(env.PublicURL), login.NewSessions(pool))
	check := access.Check(newDirectory(pool))
	for _, m := range methods {
		m.Handler = hideCauses(authenticate(validation.Interceptor(check(m.Handler))))
		env.Servers.Public.Register(m)
	}
	env.Servers.Public.SetUnknownHandler(func(context.Context, connect.Spec, connect.ServerStream) error {
		return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "unknown procedure")
	})

	// Calls reach these methods in the process and over the network (D-664), so
	// each method checks the component against the access table.
	for _, m := range internalMethods(
		login.NewIssuerService(pool, keyringClient, env.PublicURL, cfg.Sudo.Length, env.Logger, opts.now),
		keyring.NewForwarder(pool, keyringClient),
		jobBroker.Handler(),
		repositorySvc,
	) {
		// The access check runs first, so a caller without the right learns
		// nothing about a lease.
		m.Handler = hideCauses(access.Internal(jobBroker.Lease(m.Handler)))
		env.Servers.Internal.Register(m)
	}
	if err := mountRoutes(env, cfg, opts); err != nil {
		pool.Close()
		return nil, err
	}

	svc := &service{pool: pool, broker: jobBroker, keyring: keyringClient, ready: &readiness{pool: pool, log: env.Logger, wanted: versions}, log: env.Logger}
	if cfg.Setup.LogLink {
		svc.publicURL = env.PublicURL
	}
	return svc, nil
}

// newDirectory builds what the access check reads on every request (D-439).
func newDirectory(pool *db.Pool) access.Directory {
	return access.Directory{
		IsMember: func(ctx context.Context, accountID, organisationID uuid.UUID) (bool, error) {
			_, err := account.FindMembership(ctx, pool, accountID, organisationID)
			if errors.Is(err, account.ErrMembershipNotFound) {
				return false, nil
			}
			return err == nil, err
		},
		Grants: func(ctx context.Context, accountID, organisationID uuid.UUID) ([]access.Grant, error) {
			bindings, err := binding.ForCaller(ctx, pool, accountID, organisationID)
			if err != nil {
				return nil, err
			}
			grants := make([]access.Grant, len(bindings))
			for i, b := range bindings {
				grants[i] = access.Grant{Role: b.Role, ProjectID: b.ProjectID.UUID}
			}
			return grants, nil
		},
		ProjectOrganisation: func(ctx context.Context, projectID uuid.UUID) (uuid.UUID, error) {
			org, err := project.OrganisationOf(ctx, pool, projectID)
			if errors.Is(err, project.ErrNotFound) {
				return uuid.Nil, access.ErrScopeNotFound
			}
			return org, err
		},
		ProjectOwnersInvite: func(ctx context.Context, organisationID uuid.UUID) (bool, error) {
			s, err := organisation.FindSettings(ctx, pool, organisationID)
			if err != nil {
				return false, err
			}
			return s.ProjectOwnersInvite, nil
		},
		ApplicationProject: func(ctx context.Context, applicationID uuid.UUID) (uuid.UUID, error) {
			id, err := application.ProjectOf(ctx, pool, applicationID)
			if errors.Is(err, application.ErrNotFound) {
				return uuid.Nil, access.ErrScopeNotFound
			}
			return id, err
		},
		LandscapeOrganisation: func(ctx context.Context, landscapeID uuid.UUID) (uuid.UUID, error) {
			id, err := landscape.OrganisationOf(ctx, pool, landscapeID)
			if errors.Is(err, landscape.ErrNotFound) {
				return uuid.Nil, access.ErrScopeNotFound
			}
			return id, err
		},
	}
}

// service closes the pool once the process drains.
type service struct {
	pool    *db.Pool
	keyring *keyring.Client
	broker  *broker.Broker
	ready   *readiness
	log     *slog.Logger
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
	// The broker needs the schema, so it starts after the migrations.
	brokerDone := make(chan error, 1)
	go func() { brokerDone <- s.broker.Run(ctx) }()
	if s.publicURL != nil {
		s.logSetupLink(ctx)
	}
	<-ctx.Done()
	err := <-brokerDone
	s.pool.Close()
	return err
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
