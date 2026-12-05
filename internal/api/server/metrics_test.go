package server_test

import (
	"context"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"github.com/konfidence-project/konfidence/internal/api/metrics"
	"github.com/konfidence-project/konfidence/internal/api/openapi"
	"github.com/konfidence-project/konfidence/internal/api/server"
)

// The request metrics are process-wide and can only be reset inside package
// metrics, so these specs read them through the metrics listener and assert on
// deltas or on series that must never exist.

const (
	requestsTotal    = "konfidence_api_http_requests_total"
	requestDuration  = "konfidence_api_http_request_duration_seconds"
	requestsInFlight = "konfidence_api_http_requests_in_flight"
	httpSeriesPrefix = "konfidence_api_http_"
)

// generatedAPIHandler mirrors handler.apiHandler.handler(): the generated
// OpenAPI chi router, whose routes are relative to the server's /api mount.
func generatedAPIHandler() http.Handler {
	return openapi.Handler(openapi.Unimplemented{})
}

type instrumentedServer struct {
	addr        string
	metricsAddr string
	client      *http.Client
}

func startInstrumentedServer(uiAssetPath string) *instrumentedServer {
	GinkgoHelper()

	cfg := validParsed()
	cfg.Server.UIAssetPath = uiAssetPath

	srv := server.New(cfg, getLogger(), generatedAPIHandler(), allowAll, server.WithMetrics())
	metricsServer := metrics.NewServer("127.0.0.1:0", getLogger(), time.Second)

	ctx, cancel := context.WithCancel(context.Background())
	client := &http.Client{}

	addrCh := make(chan string, 1)
	metricsAddrCh := make(chan string, 1)
	errCh := make(chan error, 2)
	go func() {
		errCh <- srv.ListenAndServe(ctx, func(addr string) { addrCh <- addr })
	}()
	go func() {
		errCh <- metricsServer.ListenAndServe(ctx, func(addr string) { metricsAddrCh <- addr })
	}()
	DeferCleanup(func() {
		client.CloseIdleConnections()
		cancel()
		Eventually(errCh, 3*time.Second).Should(Receive(BeNil()))
		Eventually(errCh, 3*time.Second).Should(Receive(BeNil()))
	})

	s := &instrumentedServer{client: client}
	Eventually(addrCh, 3*time.Second).Should(Receive(&s.addr))
	Eventually(metricsAddrCh, 3*time.Second).Should(Receive(&s.metricsAddr))
	return s
}

func (s *instrumentedServer) get(path string) (int, string) {
	GinkgoHelper()
	return get(s.client, http.MethodGet, "http://"+s.addr+path)
}

// series scrapes the metrics listener and returns every sample, keyed by its
// exposition name and labels, e.g. `name{code="200",method="get",route="/x"}`.
func (s *instrumentedServer) series() map[string]float64 {
	GinkgoHelper()

	code, body := get(s.client, http.MethodGet, "http://"+s.metricsAddr+"/metrics")
	Expect(code).To(Equal(http.StatusOK))

	samples := map[string]float64{}
	for line := range strings.Lines(body) {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		i := strings.LastIndex(line, " ")
		value, err := strconv.ParseFloat(line[i+1:], 64)
		Expect(err).NotTo(HaveOccurred())
		samples[line[:i]] = value
	}
	return samples
}

func get(client *http.Client, method, url string) (int, string) {
	GinkgoHelper()

	request, err := http.NewRequest(method, url, nil)
	Expect(err).NotTo(HaveOccurred())

	resp, err := client.Do(request)
	Expect(err).NotTo(HaveOccurred())
	defer func() { Expect(resp.Body.Close()).To(Succeed()) }()

	body, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	return resp.StatusCode, string(body)
}

func httpSeriesWith(samples map[string]float64, substring string) []string {
	matching := []string{}
	for key := range samples {
		if strings.HasPrefix(key, httpSeriesPrefix) && strings.Contains(key, substring) {
			matching = append(matching, key)
		}
	}
	return matching
}

var _ = Describe("HTTP metrics", func() {
	It("labels a parameterised API route with its full pattern through the /api mount", func() {
		srv := startInstrumentedServer("")
		counter := requestsTotal + `{code="501",method="get",route="/api/v1/projects/{projectId}/landscapes"}`
		histogram := requestDuration + `_count{method="get",route="/api/v1/projects/{projectId}/landscapes"}`
		before := srv.series()

		code, _ := srv.get("/api/v1/projects/raw-project-id/landscapes")
		Expect(code).To(Equal(http.StatusNotImplemented))

		after := srv.series()
		Expect(after[counter] - before[counter]).To(Equal(1.0))
		Expect(after[histogram] - before[histogram]).To(Equal(1.0))
		Expect(httpSeriesWith(after, "raw-project-id")).To(BeEmpty())
	})

	It("labels the authenticated Swagger UI with its wildcard pattern", func() {
		srv := startInstrumentedServer("")
		counter := requestsTotal + `{code="200",method="get",route="/docs/*"}`
		before := srv.series()

		code, _ := srv.get("/docs/")
		Expect(code).To(Equal(http.StatusOK))

		Expect(srv.series()[counter] - before[counter]).To(Equal(1.0))
	})

	DescribeTable("maps unmatched requests to the fixed placeholder route",
		func(path string) {
			srv := startInstrumentedServer("")
			counter := requestsTotal + `{code="404",method="get",route="unmatched"}`
			before := srv.series()

			code, _ := srv.get(path)
			Expect(code).To(Equal(http.StatusNotFound))

			after := srv.series()
			Expect(after[counter] - before[counter]).To(Equal(1.0))
			Expect(httpSeriesWith(after, path)).To(BeEmpty())
		},
		Entry("outside the API prefix", "/scanner/probe/1"),
		Entry("inside the API prefix", "/api/v1/does-not-exist/42"),
	)

	It("does not record kubelet probes", func() {
		srv := startInstrumentedServer("")

		for _, path := range []string{"/healthz", "/readyz"} {
			code, _ := srv.get(path)
			Expect(code).To(Equal(http.StatusOK))
		}

		samples := srv.series()
		Expect(httpSeriesWith(samples, `route="/healthz"`)).To(BeEmpty())
		Expect(httpSeriesWith(samples, `route="/readyz"`)).To(BeEmpty())
	})

	Describe("public listener", func() {
		It("does not serve /metrics", func() {
			srv := startInstrumentedServer("")
			srv.get("/docs/")

			code, body := srv.get("/metrics")
			Expect(code).To(Equal(http.StatusNotFound))
			Expect(body).NotTo(ContainSubstring(requestsTotal))
			Expect(body).NotTo(ContainSubstring("go_goroutines"))
		})

		It("does not serve /metrics through the dashboard fallback", func() {
			uiDir := GinkgoT().TempDir()
			Expect(os.WriteFile(filepath.Join(uiDir, "index.html"), []byte("Konfidence SPA"), 0o600)).To(Succeed())

			srv := startInstrumentedServer(uiDir)
			srv.get("/docs/")

			_, body := srv.get("/metrics")
			Expect(body).NotTo(ContainSubstring("# HELP"))
			Expect(body).NotTo(ContainSubstring(requestsTotal))
		})
	})

	Describe("metrics listener", func() {
		It("exposes the API request metrics on a separate address", func() {
			srv := startInstrumentedServer("")
			Expect(srv.metricsAddr).NotTo(Equal(srv.addr))

			srv.get("/docs/")

			samples := srv.series()
			Expect(samples).To(HaveKey(requestsTotal + `{code="200",method="get",route="/docs/*"}`))
			Expect(samples).To(HaveKey(requestDuration + `_count{method="get",route="/docs/*"}`))
			Expect(samples).To(HaveKeyWithValue(requestsInFlight, 0.0))
			Expect(samples).To(HaveKey("go_goroutines"))
		})
	})
})
