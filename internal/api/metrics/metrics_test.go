package metrics_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"net"
	"net/http"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"

	"github.com/konfidence-project/konfidence/internal/api/metrics"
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

func startMetricsServer(srv *metrics.Server) (addr string, cancel context.CancelFunc, errCh chan error) {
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

var _ = Describe("NewRegistry", func() {
	It("is a dedicated registry, not the global default", func() {
		Expect(metrics.NewRegistry()).NotTo(BeIdenticalTo(prometheus.DefaultRegisterer))
		Expect(metrics.NewRegistry()).NotTo(BeIdenticalTo(metrics.NewRegistry()))
	})

	It("exposes Go runtime and process metrics", func() {
		names := familyNames(metrics.NewRegistry())

		Expect(names).To(ContainElement("go_goroutines"))
		Expect(names).To(ContainElement("process_start_time_seconds"))
	})
})

var _ = Describe("New", func() {
	It("registers the in-flight gauge on the given registerer", func() {
		registry := prometheus.NewRegistry()

		_, err := metrics.New(registry)
		Expect(err).NotTo(HaveOccurred())

		// labelled vectors only appear after their first observation, the
		// unlabelled gauge is exported immediately.
		Expect(familyNames(registry)).To(ContainElement("konfidence_api_http_requests_in_flight"))
	})

	It("does not touch the global default registry", func() {
		before := familyNames(prometheus.DefaultGatherer)

		_, err := metrics.New(prometheus.NewRegistry())
		Expect(err).NotTo(HaveOccurred())

		Expect(familyNames(prometheus.DefaultGatherer)).To(Equal(before))
	})

	It("reports an error when registered twice on the same registerer", func() {
		registry := prometheus.NewRegistry()

		_, err := metrics.New(registry)
		Expect(err).NotTo(HaveOccurred())

		_, err = metrics.New(registry)
		Expect(err).To(HaveOccurred())
	})
})

var _ = Describe("Server", func() {
	It("serves the registry on /metrics of its own listener", func() {
		registry := metrics.NewRegistry()
		_, err := metrics.New(registry)
		Expect(err).NotTo(HaveOccurred())

		srv := metrics.NewServer("127.0.0.1:0", registry, discardLogger(), time.Second)
		addr, _, _ := startMetricsServer(srv)

		code, body := scrape("http://" + addr + "/metrics")
		Expect(code).To(Equal(http.StatusOK))
		Expect(body).To(ContainSubstring("# TYPE konfidence_api_http_requests_in_flight gauge"))
		Expect(body).To(ContainSubstring("go_goroutines"))
		Expect(body).To(ContainSubstring("process_start_time_seconds"))
	})

	It("does not open a listener when the address is \"0\"", func() {
		srv := metrics.NewServer("0", metrics.NewRegistry(), discardLogger(), time.Second)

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
		srv := metrics.NewServer("127.0.0.1:0", metrics.NewRegistry(), discardLogger(), time.Second)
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

		srv := metrics.NewServer(occupied.Addr().String(), metrics.NewRegistry(), discardLogger(), time.Second)

		ctx, cancel := context.WithCancel(context.Background())
		DeferCleanup(cancel)

		errCh := make(chan error, 1)
		go func() { errCh <- srv.ListenAndServe(ctx) }()

		Eventually(errCh, 3*time.Second).Should(Receive(HaveOccurred()))
	})
})
