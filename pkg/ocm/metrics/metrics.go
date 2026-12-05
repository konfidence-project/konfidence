// Package metrics holds the OCM adapter metrics shared by the vector
// deployment and vector assembly adapters, which record the same series in one binary.
package metrics

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	crmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

const metricsNamespace = "konfidence"

// Collectors register on controller-runtime's registry because the operator's
// manager already serves it on its metrics endpoint.
var (
	descriptorRequests = promauto.With(crmetrics.Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "ocm",
		Name:      "descriptor_requests_total",
		Help:      "Logical OCM component descriptor requests.",
	}, []string{"consumer", "descriptor_kind", "result"})

	descriptorDuration = promauto.With(crmetrics.Registry).NewHistogramVec(prometheus.HistogramOpts{
		Namespace: metricsNamespace,
		Subsystem: "ocm",
		Name:      "descriptor_request_duration_seconds",
		Help:      "Duration of logical OCM component descriptor requests.",
		Buckets:   prometheus.ExponentialBuckets(0.01, 2.5, 10),
	}, []string{"consumer", "descriptor_kind", "result"})

	localResourceReads = promauto.With(crmetrics.Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "ocm",
		Name:      "local_resource_reads_total",
		Help:      "Complete reads of OCM local resources.",
	}, []string{"consumer", "resource_class", "result"})

	localResourceBytes = promauto.With(crmetrics.Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "ocm",
		Name:      "local_resource_read_bytes_total",
		Help:      "Bytes read from OCM local resources.",
	}, []string{"consumer", "resource_class"})

	signatureRequests = promauto.With(crmetrics.Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "ocm",
		Name:      "signature_requests_total",
		Help:      "Logical OCM signature verification requests.",
	}, []string{"consumer", "descriptor_kind", "result"})
)

const (
	ConsumerVectorDeployment = "vector_deployment"
	ConsumerVectorAssembly   = "vector_assembly"

	ResultSuccess = "success"
	ResultFailure = "failure"
)

func ObserveDescriptorRequest(consumer, kind, result string, duration time.Duration) {
	descriptorRequests.WithLabelValues(consumer, kind, result).Inc()
	descriptorDuration.WithLabelValues(consumer, kind, result).Observe(duration.Seconds())
}

func ObserveLocalResourceRead(consumer, class, result string, bytes int) {
	localResourceReads.WithLabelValues(consumer, class, result).Inc()
	if result == ResultSuccess {
		localResourceBytes.WithLabelValues(consumer, class).Add(float64(bytes))
	}
}

func ObserveSignatureRequest(consumer, kind, result string) {
	signatureRequests.WithLabelValues(consumer, kind, result).Inc()
}
