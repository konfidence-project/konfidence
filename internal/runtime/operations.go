package runtime

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promhttp"
	promexporter "go.opentelemetry.io/otel/exporters/prometheus"
	sdkmetric "go.opentelemetry.io/otel/sdk/metric"
)

// readyPoll is how often the runtime asks each service whether it is ready.
const readyPoll = 250 * time.Millisecond

// newMeterProvider owns the meter provider of the process (§12). P1 pushes no
// OTLP, so telemetry.otlp.endpoint is read but not used. The registry is
// private so two processes in one test binary never share a metric.
func newMeterProvider() (*sdkmetric.MeterProvider, *prometheus.Registry, error) {
	reg := prometheus.NewRegistry()
	exporter, err := promexporter.New(promexporter.WithRegisterer(reg))
	if err != nil {
		return nil, nil, fmt.Errorf("create the prometheus exporter: %w", err)
	}
	return sdkmetric.NewMeterProvider(sdkmetric.WithReader(exporter)), reg, nil
}

// openOperations runs step 2 of §13: /livez answers 200, /readyz answers 503.
func (p *process) openOperations(address string, reg *prometheus.Registry) error {
	mux := http.NewServeMux()
	mux.HandleFunc("/livez", func(w http.ResponseWriter, _ *http.Request) {
		if p.draining.Load() {
			w.WriteHeader(http.StatusServiceUnavailable)
			return
		}
		w.WriteHeader(http.StatusOK)
	})
	mux.HandleFunc("/readyz", func(w http.ResponseWriter, _ *http.Request) {
		if p.ready.Load() && !p.draining.Load() {
			w.WriteHeader(http.StatusOK)
			return
		}
		w.WriteHeader(http.StatusServiceUnavailable)
	})
	mux.Handle("/metrics", promhttp.HandlerFor(reg, promhttp.HandlerOpts{}))

	ln, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("operations.address: %w", err)
	}
	// The operations port serves no data of a project, so it runs without TLS (§10).
	p.ops = &http.Server{Handler: mux, ReadHeaderTimeout: readHeaderTimeout, IdleTimeout: idleTimeout}
	go func() {
		if err := p.ops.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			p.report("operations", err)
		}
	}()
	p.log.Info("operations port open", "address", ln.Addr().String())
	return nil
}

// startPolling runs step 8 of §13 and keeps going, so /readyz turns 503 again
// when a service stops being ready.
func (p *process) startPolling() {
	ctx, cancel := context.WithCancel(context.Background())
	p.stopPolling = cancel
	go func() {
		ticker := time.NewTicker(readyPoll)
		defer ticker.Stop()
		announced := false
		for {
			ready := true
			for _, s := range p.services {
				if err := s.svc.Ready(); err != nil {
					ready = false
					break
				}
			}
			p.ready.Store(ready)
			if ready && !announced {
				announced = true
				p.log.Info("process ready", "components", p.componentNames())
			}
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
			}
		}
	}()
}
