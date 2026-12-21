package runtime

import (
	"context"
	"fmt"

	"go.yaml.in/yaml/v4"
)

// Service is the running part of a component.
type Service interface {
	// Run blocks until ctx ends or the service fails.
	Run(ctx context.Context) error
	// Ready returns nil only when the service can take work.
	Ready() error
}

// Component is one entry of the registry. Build it with DefineCore.
type Component struct {
	name string

	// decode returns a validated copy of the defaults with the section applied.
	// A nil node means the file has no section.
	decode func(n *yaml.Node, path string) (any, error)
	// defaults dumps the defaults of the component as a YAML mapping.
	defaults func() ([]byte, error)
	// buildCore calls the constructor with the value that decode returned.
	buildCore func(ctx context.Context, env CoreEnv, cfg any) (Service, error)
	// requestPath is set for a request-path component, which has buildRequestPath.
	requestPath      bool
	buildRequestPath func(ctx context.Context, env RequestPathEnv, cfg any) (Service, error)
	// buildWorker is set for a worker, which only calls the core.
	buildWorker func(ctx context.Context, env Env, cfg any) (Service, error)
}

// Name returns the registered name of the component.
func (c Component) Name() string { return c.name }

// DefineCore registers the core. Its configuration is the section "core".
func DefineCore[C any](defaults C, fn func(context.Context, CoreEnv, C) (Service, error)) Component {
	return Component{
		name: coreName,
		decode: func(n *yaml.Node, path string) (any, error) {
			return decodeSection(n, path, defaults)
		},
		defaults: func() ([]byte, error) { return yaml.Dump(defaults) },
		buildCore: func(ctx context.Context, env CoreEnv, cfg any) (Service, error) {
			typed, ok := cfg.(C)
			if !ok {
				return nil, fmt.Errorf("core: configuration has type %T", cfg)
			}
			return fn(ctx, env, typed)
		},
	}
}

// DefineRequestPath registers a request-path component: one that answers
// synchronous calls of the core. Its configuration is the section name.
func DefineRequestPath[C any](name string, defaults C, fn func(context.Context, RequestPathEnv, C) (Service, error)) Component {
	return Component{
		name:        name,
		requestPath: true,
		decode: func(n *yaml.Node, path string) (any, error) {
			return decodeSection(n, path, defaults)
		},
		defaults: func() ([]byte, error) { return yaml.Dump(defaults) },
		buildRequestPath: func(ctx context.Context, env RequestPathEnv, cfg any) (Service, error) {
			typed, ok := cfg.(C)
			if !ok {
				return nil, fmt.Errorf("%s: configuration has type %T", name, cfg)
			}
			return fn(ctx, env, typed)
		},
	}
}

// Define registers a worker: a component that only calls the core. Its
// configuration is the section name. A worker is no request-path component.
func Define[C any](name string, defaults C, fn func(context.Context, Env, C) (Service, error)) Component {
	return Component{
		name: name,
		decode: func(n *yaml.Node, path string) (any, error) {
			return decodeSection(n, path, defaults)
		},
		defaults: func() ([]byte, error) { return yaml.Dump(defaults) },
		buildWorker: func(ctx context.Context, env Env, cfg any) (Service, error) {
			typed, ok := cfg.(C)
			if !ok {
				return nil, fmt.Errorf("%s: configuration has type %T", name, cfg)
			}
			return fn(ctx, env, typed)
		},
	}
}

type handlersOnly struct{}

// HandlersOnly returns a Service for a component whose work is only its handlers.
func HandlersOnly() Service { return handlersOnly{} }

func (handlersOnly) Run(ctx context.Context) error {
	<-ctx.Done()
	return nil
}

func (handlersOnly) Ready() error { return nil }
