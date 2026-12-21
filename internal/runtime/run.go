package runtime

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"slices"
	"sync/atomic"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/connect/v2/connectinprocess"
	"go.opentelemetry.io/otel/sdk/metric"
)

const allName = "all"

type failure struct {
	component string
	err       error
}

type runningService struct {
	name   string
	svc    Service
	ctx    context.Context
	cancel context.CancelFunc
	done   chan struct{}
}

// process is one running `konfidence run`. Every field may be unset when a
// start fails halfway, and drain copes with that.
type process struct {
	cfg        *loadedConfig
	log        *slog.Logger
	drainState *drainState

	ready    atomic.Bool
	draining atomic.Bool

	ops         *http.Server
	meters      *metric.MeterProvider
	listeners   []*listener
	services    []*runningService
	certStops   []func()
	stopPolling context.CancelFunc
	fail        chan failure
}

// Run starts the named components, serves until ctx ends or a component
// fails, then drains (§13 to §15). It returns nil after ctx ended and the
// drain finished, and an error for every exit with 1.
func Run(ctx context.Context, configPath string, names []string, registry []Component) error {
	err := run(ctx, configPath, names, registry)
	if err != nil {
		slog.Default().Error("process stopped", "error", err)
	}
	return err
}

func run(ctx context.Context, configPath string, names []string, registry []Component) error {
	selected, err := selectComponents(names, registry)
	if err != nil {
		return err
	}
	selectedNames := make([]string, len(selected))
	for i, c := range selected {
		selectedNames[i] = c.name
	}
	if err := checkRequestPath(selected, registry); err != nil {
		return err
	}
	cfg, err := loadConfig(configPath, selectedNames, registry)
	if err != nil {
		return err
	}
	if cfg.process.Core == nil {
		return errors.New("no component of this version runs without the core")
	}

	p := &process{
		cfg:         cfg,
		log:         slog.Default(),
		drainState:  &drainState{},
		stopPolling: func() {},
		fail:        make(chan failure, 8),
	}
	if err := p.start(ctx, selected); err != nil {
		return p.drain(err)
	}

	select {
	case <-ctx.Done():
		return p.drain(nil)
	case f := <-p.fail:
		return p.drain(fmt.Errorf("component %s failed: %w", f.component, f.err))
	}
}

// selectComponents resolves the names to registry entries, core first and the
// rest in registry order (§4, §13 step 5).
func selectComponents(names []string, registry []Component) ([]Component, error) {
	byName := make(map[string]Component, len(registry))
	for _, c := range registry {
		if _, dup := byName[c.name]; dup {
			return nil, fmt.Errorf("component %q is in the registry twice", c.name)
		}
		byName[c.name] = c
	}
	if len(names) == 0 {
		return nil, errors.New("name at least one component, or \"all\"")
	}
	var want []string
	switch {
	case slices.Contains(names, allName):
		if len(names) > 1 {
			return nil, fmt.Errorf("%q cannot go with other names", allName)
		}
		for _, c := range registry {
			want = append(want, c.name)
		}
	default:
		for _, n := range names {
			if _, ok := byName[n]; !ok {
				return nil, fmt.Errorf("component %q is not in the registry", n)
			}
			if slices.Contains(want, n) {
				return nil, fmt.Errorf("component %q is named twice", n)
			}
			want = append(want, n)
		}
	}
	var out []Component
	if c, ok := byName[coreName]; ok && slices.Contains(want, coreName) {
		out = append(out, c)
	}
	for _, c := range registry {
		if c.name != coreName && slices.Contains(want, c.name) {
			out = append(out, c)
		}
	}
	return out, nil
}

// checkRequestPath enforces §8.1: until split mode, request-path components
// run in the process of the core and in no other. It runs before any constructor.
func checkRequestPath(selected, registry []Component) error {
	runsCore := slices.ContainsFunc(selected, func(c Component) bool { return c.name == coreName })
	if !runsCore {
		for _, c := range selected {
			if c.requestPath {
				return fmt.Errorf("component %q cannot run without the core: split mode does not exist yet", c.name)
			}
		}
		return nil
	}
	for _, c := range registry {
		if c.requestPath && !slices.ContainsFunc(selected, func(s Component) bool { return s.name == c.name }) {
			return fmt.Errorf("the core needs the request-path component %q in this process: name it, or run \"all\"", c.name)
		}
	}
	return nil
}

// refuseInTransaction fails a call whose context holds a database
// transaction of the core, before anything is sent (D-300).
func refuseInTransaction(next connect.ClientFunc) connect.ClientFunc {
	return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
		if InTransaction(ctx) {
			return nil, connect.NewError(connect.CodeFailedPrecondition, "a call to another component must not run inside a database transaction")
		}
		return next(ctx, spec)
	}
}

func (p *process) componentNames() string {
	names := make([]string, len(p.services))
	for i, s := range p.services {
		names[i] = s.name
	}
	return fmt.Sprint(names)
}

// report hands a failure to Run without blocking the reporter.
func (p *process) report(component string, err error) {
	select {
	case p.fail <- failure{component, err}:
	default:
	}
}

// start runs steps 2 to 8 of §13.
func (p *process) start(ctx context.Context, selected []Component) error {
	// A service must outlive the signal: the drain cancels it in its own order.
	base := context.WithValue(context.WithoutCancel(ctx), drainKey{}, p.drainState)

	meters, registry, err := newMeterProvider()
	if err != nil {
		return err
	}
	p.meters = meters
	if err := p.openOperations(p.cfg.process.Operations.Address, registry); err != nil {
		return err
	}

	// Steps 3 and 4.
	servers := newServers()
	publicMux := http.NewServeMux()
	internal := make(map[string]*connect.Server)
	for _, c := range selected {
		if c.requestPath {
			internal[c.name] = connect.NewServer()
		}
	}
	dial := func(component string) (*connect.Client, error) {
		srv, ok := internal[component]
		if !ok {
			return nil, fmt.Errorf("component %q is no request-path component in this process", component)
		}
		return connect.NewClient(connectinprocess.New(srv), CallAs(coreName), refuseInTransaction), nil
	}
	publicURL := p.cfg.process.PublicURL
	var coreEnv CoreEnv
	for _, c := range selected {
		var svc Service
		var err error
		logger, meter := p.log.With("component", c.name), meters.Meter(c.name)
		// Step 5.
		switch {
		case c.buildCore != nil:
			coreEnv = CoreEnv{
				Servers: servers, Public: publicMux, Dial: dial,
				PublicURL: publicURL, Logger: logger, Meter: meter,
			}
			svc, err = c.buildCore(base, coreEnv, p.cfg.sections[c.name])
		case c.buildRequestPath != nil:
			env := RequestPathEnv{
				Env: Env{
					Name:      c.name,
					Core:      connect.NewClient(connectinprocess.New(servers.Internal), CallAs(c.name), SendLease),
					PublicURL: publicURL, Logger: logger, Meter: meter,
				},
				Internal: internal[c.name],
			}
			svc, err = c.buildRequestPath(base, env, p.cfg.sections[c.name])
		case c.buildWorker != nil:
			env := Env{
				Name:      c.name,
				Core:      connect.NewClient(connectinprocess.New(servers.Internal), CallAs(c.name), SendLease),
				PublicURL: publicURL, Logger: logger, Meter: meter,
			}
			svc, err = c.buildWorker(base, env, p.cfg.sections[c.name])
		default:
			return fmt.Errorf("component %q cannot run in this version", c.name)
		}
		if err != nil {
			return fmt.Errorf("start component %s: %w", c.name, err)
		}
		ctx, cancel := context.WithCancel(base)
		p.services = append(p.services, &runningService{
			name: c.name, svc: svc, ctx: ctx, cancel: cancel, done: make(chan struct{}),
		})
	}

	// Step 6, after the constructor registered its methods (D-593).
	connecthttp.Mount(publicMux, servers.Public, connecthttp.WithReadMaxBytes(publicReadMaxBytes))
	if err := p.openCoreListeners(p.cfg.process.Core, coreEnv); err != nil {
		return err
	}

	// Step 7.
	for _, s := range p.services {
		go p.runService(s)
	}
	p.startPolling()
	return nil
}

func (p *process) runService(s *runningService) {
	defer close(s.done)
	err := s.svc.Run(s.ctx)
	if s.ctx.Err() != nil {
		if err != nil && !errors.Is(err, context.Canceled) {
			p.log.Warn("component returned an error while it stopped", "component", s.name, "error", err)
		}
		return
	}
	// A return while the context runs is a failure, also with a nil error (§14).
	if err == nil {
		err = errors.New("run returned before its context ended")
	}
	p.log.Error("component failed", "component", s.name, "error", err)
	p.report(s.name, err)
}

// publicReadMaxBytes bounds one request message on the public port (D-942).
const publicReadMaxBytes = 4 << 20
