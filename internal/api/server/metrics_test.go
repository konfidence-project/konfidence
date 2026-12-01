package server_test

import (
	"context"
	"io"
	"maps"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/go-chi/chi/v5"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"
	dto "github.com/prometheus/client_model/go"

	"github.com/konfidence-project/konfidence/internal/api/metrics"
	"github.com/konfidence-project/konfidence/internal/api/openapi"
	"github.com/konfidence-project/konfidence/internal/api/server"
	metricsutil "github.com/konfidence-project/konfidence/pkg/testutil/metrics"
)

const (
	requestsTotal    = "konfidence_api_http_requests_total"
	requestDuration  = "konfidence_api_http_request_duration_seconds"
	requestsInFlight = "konfidence_api_http_requests_in_flight"
)

// generatedAPIHandler mirrors handler.apiHandler.handler(): the generated
// OpenAPI chi router mounted under /api. The route label depends on how chi
// nests these routers, so a flat stub router would not catch a wrong label.
func generatedAPIHandler() http.Handler {
	apiRouter := chi.NewRouter()
	apiRouter.Mount("/api", openapi.Handler(openapi.Unimplemented{}))
	return apiRouter
}

type instrumentedServer struct {
	registry *prometheus.Registry
	addr     string
	client   *http.Client
}

func startInstrumentedServer() *instrumentedServer {
	GinkgoHelper()
	return startInstrumentedServerWithHandler(generatedAPIHandler(), "")
}

func startInstrumentedServerWithHandler(apiHandler http.Handler, uiAssetPath string) *instrumentedServer {
	GinkgoHelper()

	registry := metrics.NewRegistry()
	m, err := metrics.New(registry)
	Expect(err).NotTo(HaveOccurred())

	cfg := validParsed()
	cfg.Server.UIAssetPath = uiAssetPath

	srv := server.New(cfg, getLogger(), apiHandler, allowAll, server.WithMetrics(m))

	ctx, cancel := context.WithCancel(context.Background())
	client := &http.Client{}

	addrCh := make(chan string, 1)
	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe(ctx, func(addr string) {
			addrCh <- addr
		})
	}()
	DeferCleanup(func() {
		client.CloseIdleConnections()
		cancel()
		Eventually(errCh, 3*time.Second).Should(Receive(BeNil()))
	})

	var addr string
	Eventually(addrCh, 3*time.Second).Should(Receive(&addr))

	return &instrumentedServer{registry: registry, addr: addr, client: client}
}

func (s *instrumentedServer) do(method, path string) (int, string) {
	GinkgoHelper()

	request, err := http.NewRequest(method, "http://"+s.addr+path, nil)
	Expect(err).NotTo(HaveOccurred())

	resp, err := s.client.Do(request)
	Expect(err).NotTo(HaveOccurred())
	defer func() { Expect(resp.Body.Close()).To(Succeed()) }()

	body, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	return resp.StatusCode, string(body)
}

func (s *instrumentedServer) family(name string) *dto.MetricFamily {
	GinkgoHelper()

	families, err := s.registry.Gather()
	Expect(err).NotTo(HaveOccurred())
	for _, family := range families {
		if family.GetName() == name {
			return family
		}
	}
	return nil
}

func (s *instrumentedServer) value(name string, labels prometheus.Labels) float64 {
	GinkgoHelper()

	value, err := metricsutil.Value(s.registry, name, labels)
	Expect(err).NotTo(HaveOccurred())
	return value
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

func (s *instrumentedServer) allLabelValues(name, label string) []string {
	GinkgoHelper()

	family := s.family(name)
	if family == nil {
		return nil
	}

	values := []string{}
	for _, metric := range family.GetMetric() {
		values = append(values, labelsOf(metric)[label])
	}
	return values
}

func (s *instrumentedServer) histogramCount(labels map[string]string) uint64 {
	GinkgoHelper()

	family := s.family(requestDuration)
	Expect(family).NotTo(BeNil(), "histogram %s was not exported", requestDuration)
	Expect(family.GetType()).To(Equal(dto.MetricType_HISTOGRAM))

	for _, metric := range family.GetMetric() {
		if maps.Equal(labels, labelsOf(metric)) {
			return metric.GetHistogram().GetSampleCount()
		}
	}
	return 0
}

var _ = Describe("HTTP metrics", func() {
	It("counts requests by method, route and status code", func() {
		srv := startInstrumentedServer()

		code, _ := srv.do(http.MethodGet, "/healthz")
		Expect(code).To(Equal(http.StatusOK))
		code, _ = srv.do(http.MethodGet, "/healthz")
		Expect(code).To(Equal(http.StatusOK))

		family := srv.family(requestsTotal)
		Expect(family).NotTo(BeNil())
		Expect(family.GetType()).To(Equal(dto.MetricType_COUNTER))
		for _, metric := range family.GetMetric() {
			Expect(labelNames(metric)).To(ConsistOf("method", "route", "code"))
		}

		Expect(srv.value(requestsTotal, prometheus.Labels{
			"method": "GET", "route": "/healthz", "code": "200",
		})).To(Equal(2.0))
	})

	It("records request duration by method and route without the status code", func() {
		srv := startInstrumentedServer()

		srv.do(http.MethodGet, "/healthz")

		family := srv.family(requestDuration)
		Expect(family).NotTo(BeNil())
		for _, metric := range family.GetMetric() {
			Expect(labelNames(metric)).To(ConsistOf("method", "route"))
		}
		Expect(srv.histogramCount(map[string]string{"method": "GET", "route": "/healthz"})).To(Equal(uint64(1)))
	})

	It("labels a parameterised API route with its pattern, never the raw path", func() {
		srv := startInstrumentedServer()

		code, _ := srv.do(http.MethodGet, "/api/v1/projects/raw-project-id/landscapes")
		Expect(code).To(Equal(http.StatusNotImplemented))

		Expect(srv.value(requestsTotal, prometheus.Labels{
			"method": "GET", "route": "/api/v1/projects/{projectId}/landscapes", "code": "501",
		})).To(Equal(1.0))
		Expect(srv.histogramCount(map[string]string{
			"method": "GET", "route": "/api/v1/projects/{projectId}/landscapes",
		})).To(Equal(uint64(1)))

		for _, name := range []string{requestsTotal, requestDuration} {
			for _, route := range srv.allLabelValues(name, "route") {
				Expect(route).NotTo(ContainSubstring("raw-project-id"))
			}
		}
	})

	DescribeTable("maps unmatched requests to the fixed placeholder route",
		func(path string) {
			srv := startInstrumentedServer()

			code, _ := srv.do(http.MethodGet, path)
			Expect(code).To(Equal(http.StatusNotFound))

			Expect(srv.value(requestsTotal, prometheus.Labels{
				"method": "GET", "route": metrics.UnmatchedRoute, "code": "404",
			})).To(Equal(1.0))
			Expect(srv.allLabelValues(requestsTotal, "route")).To(ConsistOf(metrics.UnmatchedRoute))
			Expect(srv.allLabelValues(requestDuration, "route")).To(ConsistOf(metrics.UnmatchedRoute))
		},
		Entry("outside the API prefix", "/scanner/probe/1"),
		Entry("inside the API prefix", "/api/v1/does-not-exist/42"),
	)

	It("uses a non-empty placeholder that cannot collide with a route pattern", func() {
		Expect(metrics.UnmatchedRoute).NotTo(BeEmpty())
		Expect(metrics.UnmatchedRoute).NotTo(HavePrefix("/"))
	})

	It("does not turn arbitrary request methods into label values", func() {
		srv := startInstrumentedServer()

		srv.do("XYZZY", "/healthz")

		for _, name := range []string{requestsTotal, requestDuration} {
			Expect(srv.allLabelValues(name, "method")).NotTo(ContainElement("XYZZY"))
		}
	})

	It("tracks requests in flight", func() {
		entered := make(chan struct{})
		release := make(chan struct{})
		blocking := chi.NewRouter()
		blocking.Get("/api/v1/slow", func(w http.ResponseWriter, _ *http.Request) {
			close(entered)
			<-release
			w.WriteHeader(http.StatusOK)
		})

		srv := startInstrumentedServerWithHandler(blocking, "")
		Expect(srv.value(requestsInFlight, nil)).To(Equal(0.0))

		done := make(chan struct{})
		go func() {
			defer GinkgoRecover()
			defer close(done)
			srv.do(http.MethodGet, "/api/v1/slow")
		}()

		Eventually(entered, 3*time.Second).Should(BeClosed())
		Expect(srv.value(requestsInFlight, nil)).To(Equal(1.0))

		close(release)
		Eventually(done, 3*time.Second).Should(BeClosed())
		Expect(srv.value(requestsInFlight, nil)).To(Equal(0.0))
	})

	Describe("public listener", func() {
		It("does not serve /metrics", func() {
			srv := startInstrumentedServer()
			srv.do(http.MethodGet, "/healthz")

			code, body := srv.do(http.MethodGet, "/metrics")
			Expect(code).To(Equal(http.StatusNotFound))
			Expect(body).NotTo(ContainSubstring(requestsTotal))
			Expect(body).NotTo(ContainSubstring("go_goroutines"))
		})

		It("does not serve /metrics through the dashboard fallback", func() {
			uiDir := GinkgoT().TempDir()
			Expect(os.WriteFile(filepath.Join(uiDir, "index.html"), []byte("Konfidence SPA"), 0o600)).To(Succeed())

			srv := startInstrumentedServerWithHandler(generatedAPIHandler(), uiDir)
			srv.do(http.MethodGet, "/healthz")

			_, body := srv.do(http.MethodGet, "/metrics")
			Expect(body).NotTo(ContainSubstring("# HELP"))
			Expect(body).NotTo(ContainSubstring(requestsTotal))
		})
	})

	Describe("metrics listener", func() {
		It("exposes the API request metrics on a separate address", func() {
			srv := startInstrumentedServer()
			srv.do(http.MethodGet, "/healthz")

			metricsServer := metrics.NewServer("127.0.0.1:0", srv.registry, getLogger(), time.Second)
			ctx, cancel := context.WithCancel(context.Background())
			addrCh := make(chan string, 1)
			errCh := make(chan error, 1)
			go func() {
				errCh <- metricsServer.ListenAndServe(ctx, func(addr string) { addrCh <- addr })
			}()
			DeferCleanup(func() {
				cancel()
				Eventually(errCh, 3*time.Second).Should(Receive(BeNil()))
			})

			var metricsAddr string
			Eventually(addrCh, 3*time.Second).Should(Receive(&metricsAddr))
			Expect(metricsAddr).NotTo(Equal(srv.addr))

			resp, err := http.Get("http://" + metricsAddr + "/metrics") //nolint:noctx
			Expect(err).NotTo(HaveOccurred())
			body, err := io.ReadAll(resp.Body)
			Expect(err).NotTo(HaveOccurred())
			Expect(resp.Body.Close()).To(Succeed())

			Expect(resp.StatusCode).To(Equal(http.StatusOK))
			exposition := string(body)
			Expect(exposition).To(ContainSubstring(`konfidence_api_http_requests_total{code="200",method="GET",route="/healthz"} 1`))
			Expect(exposition).To(ContainSubstring(`konfidence_api_http_request_duration_seconds_count{method="GET",route="/healthz"} 1`))
			Expect(exposition).To(ContainSubstring("konfidence_api_http_requests_in_flight 0"))
			Expect(exposition).To(ContainSubstring("go_goroutines"))
		})
	})
})
