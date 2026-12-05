// The RED-metric specs live in package metrics: the metrics are process-wide
// package variables, and only this package can reset them between specs.
package metrics

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"maps"
	"net"
	"net/http"
	"net/http/httptest"
	"time"

	"github.com/go-chi/chi/v5"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/konfidence-project/konfidence/internal/api/openapi"
	metricsutil "github.com/konfidence-project/konfidence/pkg/testutil/metrics"
)

const (
	requestsTotal    = "konfidence_api_http_requests_total"
	requestDuration  = "konfidence_api_http_request_duration_seconds"
	requestsInFlight = "konfidence_api_http_requests_in_flight"
)

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func familyNames(gatherer prometheus.Gatherer) []string {
	GinkgoHelper()

	families, err := gatherer.Gather()
	Expect(err).NotTo(HaveOccurred())

	names := make([]string, 0, len(families))
	for _, family := range families {
		names = append(names, family.GetName())
	}
	return names
}

func family(name string) *dto.MetricFamily {
	GinkgoHelper()

	families, err := metricsRegistry.Gather()
	Expect(err).NotTo(HaveOccurred())
	for _, f := range families {
		if f.GetName() == name {
			return f
		}
	}
	return nil
}

func value(name string, labels prometheus.Labels) float64 {
	GinkgoHelper()

	v, err := metricsutil.Value(metricsRegistry, name, labels)
	Expect(err).NotTo(HaveOccurred())
	return v
}

func labelsOf(metric *dto.Metric) map[string]string {
	labels := map[string]string{}
	for _, pair := range metric.GetLabel() {
		labels[pair.GetName()] = pair.GetValue()
	}
	return labels
}

func labelNames(metric *dto.Metric) []string {
	labels := labelsOf(metric)
	names := make([]string, 0, len(labels))
	for name := range labels {
		names = append(names, name)
	}
	return names
}

func allLabelValues(name, label string) []string {
	GinkgoHelper()

	f := family(name)
	if f == nil {
		return nil
	}
	values := []string{}
	for _, metric := range f.GetMetric() {
		values = append(values, labelsOf(metric)[label])
	}
	return values
}

func histogramCount(labels map[string]string) uint64 {
	GinkgoHelper()

	f := family(requestDuration)
	Expect(f).NotTo(BeNil(), "histogram %s was not exported", requestDuration)
	Expect(f.GetType()).To(Equal(dto.MetricType_HISTOGRAM))
	for _, metric := range f.GetMetric() {
		if maps.Equal(labels, labelsOf(metric)) {
			return metric.GetHistogram().GetSampleCount()
		}
	}
	return 0
}

func ok(w http.ResponseWriter, _ *http.Request) {
	w.WriteHeader(http.StatusOK)
}

// instrumentedRouter mirrors the server's routing: the generated OpenAPI
// router mounted at /api and an authenticated wildcard docs route. The route
// label depends on how chi nests these routers, so a flat stub router would
// not catch a wrong label.
func instrumentedRouter() http.Handler {
	r := chi.NewRouter()
	r.Use(Middleware)
	r.Get("/version", ok)
	r.Post("/version", ok)
	r.Mount("/api", Mounted(openapi.Handler(openapi.Unimplemented{})))
	r.With(func(next http.Handler) http.Handler { return next }).Handle("/docs/*", http.HandlerFunc(ok))
	return r
}

func serve(handler http.Handler, method, path string) int {
	GinkgoHelper()

	recorder := httptest.NewRecorder()
	handler.ServeHTTP(recorder, httptest.NewRequest(method, path, nil))
	return recorder.Code
}

func startMetricsServer(srv *Server) (addr string, cancel context.CancelFunc, errCh chan error) {
	GinkgoHelper()

	ctx, cancel := context.WithCancel(context.Background())
	DeferCleanup(cancel)

	addrCh := make(chan string, 1)
	errCh = make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe(ctx, func(addr string) {
			addrCh <- addr
		})
	}()

	Eventually(addrCh, 3*time.Second).Should(Receive(&addr))
	return addr, cancel, errCh
}

func scrape(url string) (int, string) {
	GinkgoHelper()

	resp, err := http.Get(url) //nolint:noctx
	Expect(err).NotTo(HaveOccurred())
	defer func() { Expect(resp.Body.Close()).To(Succeed()) }()

	body, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	return resp.StatusCode, string(body)
}

func refusesConnections(addr string) func() error {
	return func() error {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err != nil {
			return nil
		}
		_ = conn.Close()
		return errors.New("metrics listener still accepts connections")
	}
}

var _ = BeforeEach(func() {
	httpRequestsTotal.Reset()
	httpRequestDuration.Reset()
})

var _ = Describe("registry", func() {
	It("is not the global default registry", func() {
		Expect(familyNames(prometheus.DefaultGatherer)).NotTo(ContainElement(requestsInFlight))
		Expect(familyNames(metricsRegistry)).To(ContainElement(requestsInFlight))
	})

	It("exposes Go runtime and process metrics", func() {
		names := familyNames(metricsRegistry)

		Expect(names).To(ContainElement("go_goroutines"))
		Expect(names).To(ContainElement("process_start_time_seconds"))
	})
})

var _ = Describe("Middleware", func() {
	It("counts requests by method, route and status code", func() {
		router := instrumentedRouter()

		Expect(serve(router, http.MethodGet, "/version")).To(Equal(http.StatusOK))
		Expect(serve(router, http.MethodGet, "/version")).To(Equal(http.StatusOK))

		f := family(requestsTotal)
		Expect(f).NotTo(BeNil())
		Expect(f.GetType()).To(Equal(dto.MetricType_COUNTER))
		for _, metric := range f.GetMetric() {
			Expect(labelNames(metric)).To(ConsistOf("method", "route", "code"))
		}

		Expect(value(requestsTotal, prometheus.Labels{
			"method": "get", "route": "/version", "code": "200",
		})).To(Equal(2.0))
	})

	It("records request duration by method and route without the status code", func() {
		serve(instrumentedRouter(), http.MethodGet, "/version")

		f := family(requestDuration)
		Expect(f).NotTo(BeNil())
		for _, metric := range f.GetMetric() {
			Expect(labelNames(metric)).To(ConsistOf("method", "route"))
		}
		Expect(histogramCount(map[string]string{"method": "get", "route": "/version"})).To(Equal(uint64(1)))
	})

	It("labels a parameterised API route with its pattern, never the raw path", func() {
		code := serve(instrumentedRouter(), http.MethodGet, "/api/v1/projects/raw-project-id/landscapes")
		Expect(code).To(Equal(http.StatusNotImplemented))

		Expect(value(requestsTotal, prometheus.Labels{
			"method": "get", "route": "/api/v1/projects/{projectId}/landscapes", "code": "501",
		})).To(Equal(1.0))
		Expect(histogramCount(map[string]string{
			"method": "get", "route": "/api/v1/projects/{projectId}/landscapes",
		})).To(Equal(uint64(1)))

		for _, name := range []string{requestsTotal, requestDuration} {
			for _, route := range allLabelValues(name, "route") {
				Expect(route).NotTo(ContainSubstring("raw-project-id"))
			}
		}
	})

	It("labels a wildcard route with its pattern", func() {
		Expect(serve(instrumentedRouter(), http.MethodGet, "/docs/index.css")).To(Equal(http.StatusOK))

		Expect(value(requestsTotal, prometheus.Labels{
			"method": "get", "route": "/docs/*", "code": "200",
		})).To(Equal(1.0))
	})

	DescribeTable("maps unmatched requests to the fixed placeholder route",
		func(method, path string, code int) {
			Expect(serve(instrumentedRouter(), method, path)).To(Equal(code))

			Expect(allLabelValues(requestsTotal, "route")).To(ConsistOf(UnmatchedRoute))
			Expect(allLabelValues(requestDuration, "route")).To(ConsistOf(UnmatchedRoute))
		},
		Entry("outside the API prefix", http.MethodGet, "/scanner/probe/1", http.StatusNotFound),
		Entry("inside the API prefix", http.MethodGet, "/api/v1/does-not-exist/42", http.StatusNotFound),
		Entry("the bare API prefix", http.MethodGet, "/api", http.StatusNotFound),
		Entry("a known API path with the wrong method", http.MethodDelete, "/api/v1/projects", http.StatusMethodNotAllowed),
	)

	It("uses a non-empty placeholder that cannot collide with a route pattern", func() {
		Expect(UnmatchedRoute).NotTo(BeEmpty())
		Expect(UnmatchedRoute).NotTo(HavePrefix("/"))
	})

	It("labels standard methods in lowercase", func() {
		serve(instrumentedRouter(), http.MethodPost, "/version")

		Expect(value(requestsTotal, prometheus.Labels{
			"method": "post", "route": "/version", "code": "200",
		})).To(Equal(1.0))
	})

	It("does not turn arbitrary request methods into label values", func() {
		serve(instrumentedRouter(), "XYZZY", "/version")

		for _, name := range []string{requestsTotal, requestDuration} {
			Expect(allLabelValues(name, "method")).To(ConsistOf("unknown"))
		}
	})

	It("tracks requests in flight", func() {
		entered := make(chan struct{})
		release := make(chan struct{})
		handler := Middleware(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			close(entered)
			<-release
			w.WriteHeader(http.StatusOK)
		}))
		Expect(value(requestsInFlight, nil)).To(Equal(0.0))

		done := make(chan struct{})
		go func() {
			defer GinkgoRecover()
			defer close(done)
			serve(handler, http.MethodGet, "/slow")
		}()

		Eventually(entered, 3*time.Second).Should(BeClosed())
		Expect(value(requestsInFlight, nil)).To(Equal(1.0))

		close(release)
		Eventually(done, 3*time.Second).Should(BeClosed())
		Expect(value(requestsInFlight, nil)).To(Equal(0.0))
	})
})

var _ = Describe("Server", func() {
	It("serves the registry on /metrics of its own listener", func() {
		serve(instrumentedRouter(), http.MethodGet, "/version")

		srv := NewServer("127.0.0.1:0", discardLogger(), time.Second)
		addr, _, _ := startMetricsServer(srv)

		code, body := scrape("http://" + addr + "/metrics")
		Expect(code).To(Equal(http.StatusOK))
		Expect(body).To(ContainSubstring(`konfidence_api_http_requests_total{code="200",method="get",route="/version"} 1`))
		Expect(body).To(ContainSubstring(`konfidence_api_http_request_duration_seconds_count{method="get",route="/version"} 1`))
		Expect(body).To(ContainSubstring("# TYPE konfidence_api_http_requests_in_flight gauge"))
		Expect(body).To(ContainSubstring("go_goroutines"))
		Expect(body).To(ContainSubstring("process_start_time_seconds"))
	})

	It("does not open a listener when the address is \"0\"", func() {
		srv := NewServer("0", discardLogger(), time.Second)

		ctx, cancel := context.WithCancel(context.Background())
		DeferCleanup(cancel)

		addrCh := make(chan string, 1)
		errCh := make(chan error, 1)
		go func() {
			errCh <- srv.ListenAndServe(ctx, func(addr string) {
				addrCh <- addr
			})
		}()

		// a disabled listener may return at once or wait for cancellation;
		// either way it must never report a bound address.
		Consistently(addrCh, 300*time.Millisecond).ShouldNot(Receive())
		cancel()
		Eventually(errCh, 3*time.Second).Should(Receive(BeNil()))
		Expect(addrCh).NotTo(Receive())
	})

	It("shuts the listener down when the context is cancelled", func() {
		srv := NewServer("127.0.0.1:0", discardLogger(), time.Second)
		addr, cancel, errCh := startMetricsServer(srv)

		code, _ := scrape("http://" + addr + "/metrics")
		Expect(code).To(Equal(http.StatusOK))

		cancel()
		Eventually(errCh, 3*time.Second).Should(Receive(BeNil()))
		Eventually(refusesConnections(addr), 3*time.Second, 50*time.Millisecond).Should(Succeed())
	})

	It("reports a bind failure instead of silently running without metrics", func() {
		occupied, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(occupied.Close)

		srv := NewServer(occupied.Addr().String(), discardLogger(), time.Second)

		ctx, cancel := context.WithCancel(context.Background())
		DeferCleanup(cancel)

		errCh := make(chan error, 1)
		go func() { errCh <- srv.ListenAndServe(ctx) }()

		Eventually(errCh, 3*time.Second).Should(Receive(HaveOccurred()))
	})
})
