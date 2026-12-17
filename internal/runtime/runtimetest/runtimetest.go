// Package runtimetest runs one component against an in-process fake core.
package runtimetest

import (
	"context"
	"log/slog"
	"net/url"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectinprocess"
	"go.opentelemetry.io/otel/metric/noop"

	"konfidence.cloud/internal/runtime"
)

const readyTimeout = 5 * time.Second

type options struct {
	publicURL *url.URL
}

// Option changes a default of the fake core.
type Option func(*options)

// WithPublicURL sets the publicURL that every environment carries.
// The default is http://localhost.
func WithPublicURL(u *url.URL) Option {
	return func(o *options) { o.publicURL = u }
}

// Core is the in-process stand-in for the core.
type Core struct {
	tb        testing.TB
	server    *connect.Server
	publicURL *url.URL

	mu       sync.Mutex
	internal map[string]*connect.Server
	stops    []func()
}

// NewCore creates a fake core. Its cleanup drains every started service.
func NewCore(tb testing.TB, opts ...Option) *Core {
	tb.Helper()
	o := options{publicURL: &url.URL{Scheme: "http", Host: "localhost"}}
	for _, opt := range opts {
		opt(&o)
	}
	c := &Core{
		tb:        tb,
		server:    connect.NewServer(),
		publicURL: o.publicURL,
		internal:  make(map[string]*connect.Server),
	}
	tb.Cleanup(func() {
		c.mu.Lock()
		stops := c.stops
		c.stops = nil
		c.mu.Unlock()
		for i := len(stops) - 1; i >= 0; i-- {
			stops[i]()
		}
	})
	return c
}

// Server takes the fake services of the core that the component calls.
func (c *Core) Server() *connect.Server { return c.server }

// Env returns the environment of a worker named name.
func (c *Core) Env(name string) runtime.Env {
	pu := *c.publicURL // a copy, so a component cannot change the URL of the next one
	return runtime.Env{
		Name:      name,
		Core:      connect.NewClient(connectinprocess.New(c.server), runtime.CallAs(name)),
		PublicURL: &pu,
		Logger:    slog.New(slog.NewTextHandler(c.tb.Output(), nil)).With("component", name),
		Meter:     noop.NewMeterProvider().Meter(name),
	}
}

// RequestPathEnv returns the environment of a request-path component named
// name, and creates its internal server for Dial.
func (c *Core) RequestPathEnv(name string) runtime.RequestPathEnv {
	c.mu.Lock()
	srv, ok := c.internal[name]
	if !ok {
		srv = connect.NewServer()
		c.internal[name] = srv
	}
	c.mu.Unlock()
	return runtime.RequestPathEnv{Env: c.Env(name), Internal: srv}
}

// Dial returns the client that the core would use for a request-path component.
func (c *Core) Dial(name string) *connect.Client {
	c.tb.Helper()
	c.mu.Lock()
	srv, ok := c.internal[name]
	c.mu.Unlock()
	if !ok {
		c.tb.Fatalf("runtimetest: no RequestPathEnv was created for %q", name)
	}
	return connect.NewClient(connectinprocess.New(srv), runtime.CallAs("core"))
}

// Start runs a service until the test ends. stop drains it earlier.
func (c *Core) Start(svc runtime.Service) (stop func()) {
	c.tb.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	var runErr error
	go func() {
		defer close(done)
		runErr = svc.Run(ctx)
	}()

	var once sync.Once
	stop = func() {
		once.Do(func() {
			cancel()
			<-done
		})
	}
	c.mu.Lock()
	c.stops = append(c.stops, stop)
	c.mu.Unlock()

	deadline := time.NewTimer(readyTimeout)
	defer deadline.Stop()
	tick := time.NewTicker(5 * time.Millisecond)
	defer tick.Stop()
	for svc.Ready() != nil {
		select {
		case <-done:
			// Run returned while its context still runs (runtime section 14).
			c.tb.Fatalf("runtimetest: service stopped before it was ready: %v", runErr)
		case <-deadline.C:
			c.tb.Fatalf("runtimetest: service not ready after %s: %v", readyTimeout, svc.Ready())
		case <-tick.C:
		}
	}

	go func() {
		select {
		case <-done:
			if ctx.Err() == nil {
				c.tb.Errorf("runtimetest: service stopped while its context still runs: %v", runErr)
			}
		case <-ctx.Done():
		}
	}()
	return stop
}
