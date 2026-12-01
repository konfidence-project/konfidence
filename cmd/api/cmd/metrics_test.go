package cmd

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

	"github.com/konfidence-project/konfidence/internal/api/config"
	"github.com/konfidence-project/konfidence/internal/api/metrics"
	"github.com/konfidence-project/konfidence/internal/api/server"
)

// reportingRunner injects an address callback, because runServerWithInformer
// only reports the API server's address to its caller.
type reportingRunner struct {
	runner interface {
		ListenAndServe(context.Context, ...func(string)) error
	}
	onAddr func(string)
}

func (r reportingRunner) ListenAndServe(ctx context.Context, _ ...func(string)) error {
	return r.runner.ListenAndServe(ctx, r.onAddr)
}

func testAPIServer() *server.Server {
	cfg := config.Parsed{
		Server: config.ParsedServerConfig{
			Addr:            "127.0.0.1:0",
			ReadTimeout:     time.Second,
			WriteTimeout:    time.Second,
			ShutdownTimeout: time.Second,
		},
	}
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return server.New(cfg, logger, http.NotFoundHandler(), func(next http.Handler) http.Handler {
		return next
	})
}

func testMetricsServer(addr string) *metrics.Server {
	logger := slog.New(slog.NewTextHandler(io.Discard, nil))
	return metrics.NewServer(addr, metrics.NewRegistry(), logger, time.Second)
}

func closedListener(addr string) func() error {
	return func() error {
		conn, err := net.DialTimeout("tcp", addr, 100*time.Millisecond)
		if err != nil {
			return nil
		}
		_ = conn.Close()
		return errors.New(addr + " still accepts connections")
	}
}

func expectOK(url string) {
	GinkgoHelper()

	resp, err := http.Get(url) //nolint:noctx
	Expect(err).NotTo(HaveOccurred())
	Expect(resp.StatusCode).To(Equal(http.StatusOK))
	Expect(resp.Body.Close()).To(Succeed())
}

var _ = Describe("metrics listener flag", func() {
	It("defaults to :9090", func() {
		flag := rootCmd.Flags().Lookup("metrics-addr")
		Expect(flag).NotTo(BeNil())
		Expect(flag.DefValue).To(Equal(":9090"))
	})

	It("documents the environment override and the disable value", func() {
		flag := rootCmd.Flags().Lookup("metrics-addr")
		Expect(flag).NotTo(BeNil())
		Expect(flag.Usage).To(ContainSubstring("API_METRICS_ADDR"))
		Expect(flag.Usage).To(ContainSubstring(`"0"`))
	})
})

var _ = Describe("metrics listener lifecycle", func() {
	run := func(ctx context.Context, informer *informerBackedClient) (apiAddr, metricsAddr string, errCh chan error) {
		GinkgoHelper()

		apiAddrCh := make(chan string, 1)
		metricsAddrCh := make(chan string, 1)
		errCh = make(chan error, 1)

		metricsServer := reportingRunner{
			runner: testMetricsServer("127.0.0.1:0"),
			onAddr: func(addr string) { metricsAddrCh <- addr },
		}

		go func() {
			errCh <- runServerWithInformer(ctx, testAPIServer(), metricsServer, informer,
				func(addr string) { apiAddrCh <- addr },
			)
		}()

		Eventually(apiAddrCh, 3*time.Second).Should(Receive(&apiAddr))
		Eventually(metricsAddrCh, 3*time.Second).Should(Receive(&metricsAddr))
		Expect(metricsAddr).NotTo(Equal(apiAddr))
		return apiAddr, metricsAddr, errCh
	}

	It("serves metrics beside the API and stops both on shutdown", func() {
		ctx, cancel := context.WithCancel(context.Background())
		DeferCleanup(cancel)

		apiAddr, metricsAddr, errCh := run(ctx, informerClientFixture())

		expectOK("http://" + apiAddr + "/healthz")
		expectOK("http://" + metricsAddr + "/metrics")

		cancel()
		Eventually(errCh, 3*time.Second).Should(Receive(BeNil()))
		Eventually(closedListener(apiAddr), 3*time.Second, 50*time.Millisecond).Should(Succeed())
		Eventually(closedListener(metricsAddr), 3*time.Second, 50*time.Millisecond).Should(Succeed())
	})

	It("stops the metrics listener when the informer fails", func() {
		ctx, cancel := context.WithCancel(context.Background())
		DeferCleanup(cancel)

		informer := informerClientFixture()
		apiAddr, metricsAddr, errCh := run(ctx, informer)

		stopInformer(informer, errors.New("cache failed"))

		var runErr error
		Eventually(errCh, 3*time.Second).Should(Receive(&runErr))
		Expect(runErr).To(MatchError(ContainSubstring("informer cache stopped unexpectedly: cache failed")))
		Eventually(closedListener(apiAddr), 3*time.Second, 50*time.Millisecond).Should(Succeed())
		Eventually(closedListener(metricsAddr), 3*time.Second, 50*time.Millisecond).Should(Succeed())
	})

	It("stops the API server when the metrics listener cannot bind", func() {
		occupied, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())
		DeferCleanup(occupied.Close)

		ctx, cancel := context.WithCancel(context.Background())
		DeferCleanup(cancel)

		apiAddrCh := make(chan string, 1)
		errCh := make(chan error, 1)
		go func() {
			errCh <- runServerWithInformer(ctx, testAPIServer(), testMetricsServer(occupied.Addr().String()),
				informerClientFixture(),
				func(addr string) { apiAddrCh <- addr },
			)
		}()

		Eventually(errCh, 3*time.Second).Should(Receive(HaveOccurred()))

		var apiAddr string
		if len(apiAddrCh) > 0 {
			apiAddr = <-apiAddrCh
			Eventually(closedListener(apiAddr), 3*time.Second, 50*time.Millisecond).Should(Succeed())
		}
	})

	It("keeps serving the API when the metrics listener is disabled", func() {
		ctx, cancel := context.WithCancel(context.Background())
		DeferCleanup(cancel)

		apiAddrCh := make(chan string, 1)
		errCh := make(chan error, 1)
		go func() {
			errCh <- runServerWithInformer(ctx, testAPIServer(), testMetricsServer("0"), informerClientFixture(),
				func(addr string) { apiAddrCh <- addr },
			)
		}()

		var apiAddr string
		Eventually(apiAddrCh, 3*time.Second).Should(Receive(&apiAddr))
		// a disabled listener returning nil early must not end the errgroup
		Consistently(errCh, 300*time.Millisecond).ShouldNot(Receive())
		expectOK("http://" + apiAddr + "/healthz")

		cancel()
		Eventually(errCh, 3*time.Second).Should(Receive(BeNil()))
	})
})
