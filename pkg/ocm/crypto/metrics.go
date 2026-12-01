package crypto

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	crmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

const metricsNamespace = "konfidence"

// Collectors register on controller-runtime's registry because the operator's
// manager already serves it on its metrics endpoint.
var (
	signatureCacheLookups = promauto.With(crmetrics.Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "ocm",
		Name:      "signature_cache_lookups_total",
		Help:      "OCM signature verification cache lookups.",
	}, []string{"result"})

	signatureCrypto = promauto.With(crmetrics.Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "ocm",
		Name:      "signature_crypto_operations_total",
		Help:      "Actual cryptographic signature operations.",
	}, []string{"result"})
)

const (
	cacheResultHit  = "hit"
	cacheResultMiss = "miss"

	cryptoResultSuccess = "success"
	cryptoResultFailure = "failure"
)

func observeSignatureCacheLookup(result string) {
	signatureCacheLookups.WithLabelValues(result).Inc()
}

func observeSignatureCrypto(result string) {
	signatureCrypto.WithLabelValues(result).Inc()
}
