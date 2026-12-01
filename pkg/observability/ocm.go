package observability

import (
	"time"

	"github.com/prometheus/client_golang/prometheus"
	"github.com/prometheus/client_golang/prometheus/promauto"
	crmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

// metricsNamespace prefixes every Konfidence metric, so all components share one konfidence_ namespace.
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

	vectorCacheLookups = promauto.With(crmetrics.Registry).NewCounterVec(prometheus.CounterOpts{
		Namespace: metricsNamespace,
		Subsystem: "vectorassembly",
		Name:      "vector_cache_lookups_total",
		Help:      "Vector assembly LRU cache lookups.",
	}, []string{"result"})
)

const (
	ConsumerVectorDeployment = "vector_deployment"
	ConsumerVectorAssembly   = "vector_assembly"
	CacheResultHit           = "hit"
	CacheResultMiss          = "miss"

	ManifestInvalidationDeleted           = "deleted"
	ManifestInvalidationEmptyReferences   = "empty_references"
	ManifestInvalidationUIDChanged        = "uid_changed"
	ManifestInvalidationGenerationChanged = "generation_changed"
	ManifestInvalidationReferencesChanged = "references_changed"

	ReusePolicyEnabled                = "enabled"
	ReusePolicyDisabled               = "disabled"
	ArtifactDeploymentResultCreated   = "created"
	ArtifactDeploymentResultReused    = "reused"
	ArtifactDeploymentResultCollision = "collision"
	ArtifactDeploymentResultError     = "error"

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

func ObserveSignatureCacheLookup(result string) {
	signatureCacheLookups.WithLabelValues(result).Inc()
}

func ObserveSignatureCrypto(result string) {
	signatureCrypto.WithLabelValues(result).Inc()
}

func ObserveManifestCacheLookup(result string) {
	manifestCacheLookups.WithLabelValues(result).Inc()
}

func ObserveManifestInvalidation(reason string) {
	manifestInvalidations.WithLabelValues(reason).Inc()
}

func ObserveManifestRetry() {
	manifestRetries.Inc()
}

func IncManifestDownloadsActive() {
	manifestDownloadsActive.Inc()
}

func DecManifestDownloadsActive() {
	manifestDownloadsActive.Dec()
}

func ObserveArtifactDeployment(policy, result string) {
	artifactDeployments.WithLabelValues(policy, result).Inc()
}

func ObserveVectorCacheLookup(result string) {
	vectorCacheLookups.WithLabelValues(result).Inc()
}
