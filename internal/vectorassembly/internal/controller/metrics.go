package controller

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	crmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

const metricsNamespace = "konfidence"

// Collectors register on controller-runtime's registry because the operator's
// manager already serves it on its metrics endpoint.
var vectorCacheLookups = promauto.With(crmetrics.Registry).NewCounterVec(prometheus.CounterOpts{
	Namespace: metricsNamespace,
	Subsystem: "vectorassembly",
	Name:      "vector_cache_lookups_total",
	Help:      "Vector assembly LRU cache lookups.",
}, []string{"result"})

const (
	cacheResultHit  = "hit"
	cacheResultMiss = "miss"
)

func observeVectorCacheLookup(result string) {
	vectorCacheLookups.WithLabelValues(result).Inc()
}
