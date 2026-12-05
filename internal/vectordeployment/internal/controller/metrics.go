package controller

import (
	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	crmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

const metricsNamespace = "konfidence"

// Collectors register on controller-runtime's registry because the operator's
// manager already serves it on its metrics endpoint.
var (
	manifestCacheLookups = promauto.With(crmetrics.Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "vectordeployment",
		Name:      "manifest_cache_lookups_total",
		Help: "Artifact manifest result-cache lookups. A miss means no completed cached result was available; " +
			"repeated polls of one job are each misses.",
	}, []string{"result"})

	manifestInvalidations = promauto.With(crmetrics.Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "vectordeployment",
		Name:      "manifest_cache_invalidations_total",
		Help:      "Artifact manifest job-cache invalidations.",
	}, []string{"reason"})

	manifestRetries = promauto.With(crmetrics.Registry).NewCounter(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "vectordeployment",
		Name:      "manifest_job_retries_total",
		Help:      "Transient artifact manifest job retries.",
	})

	manifestDownloadsActive = promauto.With(crmetrics.Registry).NewGauge(prometheus.GaugeOpts{
		Namespace: metricsNamespace,
		Subsystem: "vectordeployment",
		Name:      "manifest_downloads_active",
		Help:      "Currently active artifact manifest downloads.",
	})

	artifactDeployments = promauto.With(crmetrics.Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "vectordeployment",
		Name:      "artifact_deployments_total",
		Help:      "ArtifactDeployment handling results.",
	}, []string{"reuse_policy", "result"})
)

const (
	cacheResultHit  = "hit"
	cacheResultMiss = "miss"

	manifestInvalidationDeleted           = "deleted"
	manifestInvalidationEmptyReferences   = "empty_references"
	manifestInvalidationUIDChanged        = "uid_changed"
	manifestInvalidationGenerationChanged = "generation_changed"
	manifestInvalidationReferencesChanged = "references_changed"

	reusePolicyEnabled                = "enabled"
	reusePolicyDisabled               = "disabled"
	artifactDeploymentResultCreated   = "created"
	artifactDeploymentResultReused    = "reused"
	artifactDeploymentResultCollision = "collision"
	artifactDeploymentResultError     = "error"
)

func observeManifestCacheLookup(result string) {
	manifestCacheLookups.WithLabelValues(result).Inc()
}

func observeManifestInvalidation(reason string) {
	manifestInvalidations.WithLabelValues(reason).Inc()
}

func observeManifestRetry() {
	manifestRetries.Inc()
}

func incManifestDownloadsActive() {
	manifestDownloadsActive.Inc()
}

func decManifestDownloadsActive() {
	manifestDownloadsActive.Dec()
}

func observeArtifactDeployment(policy, result string) {
	artifactDeployments.WithLabelValues(policy, result).Inc()
}
