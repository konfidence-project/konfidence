package runtime

import (
	"log/slog"
	"net/http"
	"net/url"

	"connectrpc.com/connect/v2"
	"go.opentelemetry.io/otel/metric"
)

// Env is what the runtime hands to a worker.
type Env struct {
	Name      string          // the name of the component, such as "builder"
	Core      *connect.Client // interceptors of the runtime applied
	PublicURL *url.URL        // publicURL, nil while the key is empty
	Logger    *slog.Logger    // carries component=<name>
	Meter     metric.Meter    // scoped to the component
}

// RequestPathEnv is what the runtime hands to a request-path component.
type RequestPathEnv struct {
	Env
	Internal *connect.Server // the services of this component only
}

// CoreEnv is what the runtime hands to the core.
type CoreEnv struct {
	Servers   *Servers
	Public    *http.ServeMux // the mux of the public port, for routes that are no Connect service
	Dial      func(component string) (*connect.Client, error)
	PublicURL *url.URL // publicURL, nil while the key is empty
	Logger    *slog.Logger
	Meter     metric.Meter
}

// Servers are the three Connect servers of the core.
type Servers struct {
	Public   *connect.Server
	Bridge   *connect.Server
	Internal *connect.Server
}
