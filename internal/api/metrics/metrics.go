// Package metrics instruments the API HTTP handler and serves Prometheus
// metrics on a listener separate from the public API port.
package metrics

import (
	"context"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"
	chimiddleware "github.com/go-chi/chi/v5/middleware"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
)

// metricsNamespace prefixes every Konfidence metric, so all components share one konfidence_ namespace.
const metricsNamespace = "konfidence"

// UnmatchedRoute is the route label of requests that matched no route. A
// fixed value keeps label cardinality bounded on a publicly reachable API.
const UnmatchedRoute = "unmatched"

// otherMethod replaces non-standard methods, which clients can choose freely.
const otherMethod = "OTHER"

// NewRegistry returns a dedicated registry with the Go runtime and process
// collectors, so nothing depends on the global default registry.
func NewRegistry() *prometheus.Registry {
	registry := prometheus.NewRegistry()
	registry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
	return registry
}

// Metrics holds the HTTP RED metrics of the API handler.
type Metrics struct {
	requests *prometheus.CounterVec
	duration *prometheus.HistogramVec
	inFlight prometheus.Gauge
}

// New registers the HTTP metrics on registerer.
func New(registerer prometheus.Registerer) (*Metrics, error) {
	m := &Metrics{
		requests: prometheus.NewCounterVec(prometheus.CounterOpts{
			Namespace: metricsNamespace,
			Subsystem: "api",
			Name:      "http_requests_total",
			Help:      "Total HTTP requests handled by the API, by method, matched route and status code.",
		}, []string{"method", "route", "code"}),
		duration: prometheus.NewHistogramVec(prometheus.HistogramOpts{
			Namespace: metricsNamespace,
			Subsystem: "api",
			Name:      "http_request_duration_seconds",
			Help:      "HTTP request duration of the API in seconds, by method and matched route.",
			Buckets:   prometheus.DefBuckets,
		}, []string{"method", "route"}),
		inFlight: prometheus.NewGauge(prometheus.GaugeOpts{
			Namespace: metricsNamespace,
			Subsystem: "api",
			Name:      "http_requests_in_flight",
			Help:      "HTTP requests currently being served by the API.",
		}),
	}
	for _, c := range []prometheus.Collector{m.requests, m.duration, m.inFlight} {
		if err := registerer.Register(c); err != nil {
			return nil, err
		}
	}
	return m, nil
}

// Middleware records RED metrics for next. It must wrap the chi router (or run
// inside it) so the matched route pattern is available after next returns.
func (m *Metrics) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rctx := chi.RouteContext(r.Context())
		if rctx == nil {
			rctx = chi.NewRouteContext()
			r = r.WithContext(context.WithValue(r.Context(), chi.RouteCtxKey, rctx))
		}

		m.inFlight.Inc()
		defer m.inFlight.Dec()

		ww := chimiddleware.NewWrapResponseWriter(w, r.ProtoMajor)
		start := nowFunc()
		next.ServeHTTP(ww, r)

		status := ww.Status()
		if status == 0 {
			status = http.StatusOK
		}
		method := methodLabel(r.Method)
		route := routeLabel(rctx)
		m.requests.WithLabelValues(method, route, strconv.Itoa(status)).Inc()
		m.duration.WithLabelValues(method, route).Observe(sinceFunc(start).Seconds())
	})
}

func methodLabel(method string) string {
	switch method {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut,
		http.MethodPatch, http.MethodDelete, http.MethodConnect,
		http.MethodOptions, http.MethodTrace:
		return method
	}
	return otherMethod
}

// routeLabel builds the matched pattern from the route context. The API router
// is reached through a "/api/*" handler and mounts its generated routes under
// "/api" again, so the first pattern is repeated and must be collapsed.
func routeLabel(rctx *chi.Context) string {
	patterns := make([]string, 0, len(rctx.RoutePatterns))
	for _, p := range rctx.RoutePatterns {
		if len(patterns) > 0 && patterns[len(patterns)-1] == p {
			continue
		}
		patterns = append(patterns, p)
	}
	route := strings.ReplaceAll(strings.Join(patterns, ""), "/*/", "/")
	route = strings.Replace(route, "/api/api/", "/api/", 1)
	// a pattern ending in a wildcard is a catch-all that matched no concrete
	// handler, e.g. an unknown path below /api.
	if route == "" || strings.HasSuffix(route, "/*") {
		return UnmatchedRoute
	}
	return route
}
