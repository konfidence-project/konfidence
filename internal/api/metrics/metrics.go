// Package metrics instruments the API HTTP handler and serves Prometheus
// metrics on a listener separate from the public API port.
package metrics

import (
	"context"
	"net/http"

	"github.com/go-chi/chi/v5"
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/collectors"
	"github.com/prometheus/client_golang/prometheus/promauto"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

// metricsNamespace prefixes every Konfidence metric, so all components share one konfidence_ namespace.
const metricsNamespace = "konfidence"

// UnmatchedRoute is the route label of requests that matched no route. A
// fixed value keeps label cardinality bounded on a publicly reachable API.
const UnmatchedRoute = "unmatched"

// metricsRegistry is dedicated so nothing depends on the global default registry.
var metricsRegistry = prometheus.NewRegistry()

var (
	httpRequestsTotal = promauto.With(metricsRegistry).NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "api",
		Name:      "http_requests_total",
		Help:      "Total HTTP requests handled by the API, by method, matched route and status code.",
	}, []string{"method", "route", "code"})

	httpRequestDuration = promauto.With(metricsRegistry).NewHistogramVec(prometheus.HistogramOpts{
		Namespace: metricsNamespace,
		Subsystem: "api",
		Name:      "http_request_duration_seconds",
		Help:      "HTTP request duration of the API in seconds, by method and matched route.",
		Buckets:   prometheus.DefBuckets,
	}, []string{"method", "route"})

	httpRequestsInFlight = promauto.With(metricsRegistry).NewGauge(prometheus.GaugeOpts{
		Namespace: metricsNamespace,
		Subsystem: "api",
		Name:      "http_requests_in_flight",
		Help:      "HTTP requests currently being served by the API.",
	})
)

func init() {
	metricsRegistry.MustRegister(
		collectors.NewGoCollector(),
		collectors.NewProcessCollector(collectors.ProcessCollectorOpts{}),
	)
}

// unmatchedKey holds a *bool that Mounted sets when a mounted handler found no
// route. The flag must be a pointer: labels are resolved from the context the
// middleware passed down, after the handler has returned.
type unmatchedKey struct{}

// Middleware records RED metrics for next. It must run inside the chi router
// (Use) so the route context is filled during routing and still readable from
// the request context when promhttp resolves the route label afterwards.
func Middleware(next http.Handler) http.Handler {
	routeLabel := promhttp.WithLabelFromCtx("route", routeFromContext)
	instrumented := promhttp.InstrumentHandlerInFlight(httpRequestsInFlight,
		promhttp.InstrumentHandlerDuration(httpRequestDuration,
			promhttp.InstrumentHandlerCounter(httpRequestsTotal, next, routeLabel),
			routeLabel,
		),
	)

	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ctx := r.Context()
		if chi.RouteContext(ctx) == nil {
			ctx = context.WithValue(ctx, chi.RouteCtxKey, chi.NewRouteContext())
		}
		ctx = context.WithValue(ctx, unmatchedKey{}, new(bool))
		instrumented.ServeHTTP(w, r.WithContext(ctx))
	})
}

// Mounted wraps a handler passed to chi's Mount. chi records the mount
// wildcard (e.g. "/api/*") before next runs, so a request next cannot route
// would otherwise be labelled with that wildcard. If next adds no route
// pattern of its own, the request is labelled unmatched.
func Mounted(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		rctx := chi.RouteContext(r.Context())
		if rctx == nil {
			next.ServeHTTP(w, r)
			return
		}

		before := len(rctx.RoutePatterns)
		next.ServeHTTP(w, r)
		if len(rctx.RoutePatterns) == before {
			if unmatched, ok := r.Context().Value(unmatchedKey{}).(*bool); ok {
				*unmatched = true
			}
		}
	})
}

func routeFromContext(ctx context.Context) string {
	if unmatched, ok := ctx.Value(unmatchedKey{}).(*bool); ok && *unmatched {
		return UnmatchedRoute
	}
	if route := chi.RouteContext(ctx).RoutePattern(); route != "" {
		return route
	}
	return UnmatchedRoute
}
