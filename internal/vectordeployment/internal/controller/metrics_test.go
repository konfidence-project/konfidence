package controller

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
	crmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

var _ = Describe("vector deployment metrics", func() {
	It("registers all collectors on the controller-runtime registry", func() {
		observeManifestCacheLookup(cacheResultMiss)
		observeManifestInvalidation(manifestInvalidationDeleted)
		observeManifestRetry()
		incManifestDownloadsActive()
		decManifestDownloadsActive()
		observeArtifactDeployment(reusePolicyEnabled, artifactDeploymentResultCreated)

		Expect(gatherTypes()).To(SatisfyAll(
			HaveKeyWithValue("konfidence_vectordeployment_manifest_cache_lookups_total", dto.MetricType_COUNTER),
			HaveKeyWithValue("konfidence_vectordeployment_manifest_cache_invalidations_total", dto.MetricType_COUNTER),
			HaveKeyWithValue("konfidence_vectordeployment_manifest_job_retries_total", dto.MetricType_COUNTER),
			HaveKeyWithValue("konfidence_vectordeployment_manifest_downloads_active", dto.MetricType_GAUGE),
			HaveKeyWithValue("konfidence_vectordeployment_artifact_deployments_total", dto.MetricType_COUNTER),
		))
	})

	It("keeps the label set of every collector", func() {
		observeManifestCacheLookup(cacheResultMiss)
		observeManifestInvalidation(manifestInvalidationDeleted)
		observeArtifactDeployment(reusePolicyEnabled, artifactDeploymentResultCreated)

		Expect(gatherLabelNames()).To(SatisfyAll(
			HaveKeyWithValue("konfidence_vectordeployment_manifest_cache_lookups_total", ConsistOf("result")),
			HaveKeyWithValue("konfidence_vectordeployment_manifest_cache_invalidations_total", ConsistOf("reason")),
			HaveKeyWithValue("konfidence_vectordeployment_manifest_job_retries_total", BeEmpty()),
			HaveKeyWithValue("konfidence_vectordeployment_manifest_downloads_active", BeEmpty()),
			HaveKeyWithValue("konfidence_vectordeployment_artifact_deployments_total", ConsistOf("reuse_policy", "result")),
		))
	})

	It("counts manifest job retries", func() {
		before := testutil.ToFloat64(manifestRetries)
		observeManifestRetry()
		Expect(testutil.ToFloat64(manifestRetries) - before).To(Equal(float64(1)))
	})

	It("balances the active download gauge", func() {
		before := testutil.ToFloat64(manifestDownloadsActive)
		incManifestDownloadsActive()
		incManifestDownloadsActive()
		Expect(testutil.ToFloat64(manifestDownloadsActive) - before).To(Equal(float64(2)))
		decManifestDownloadsActive()
		decManifestDownloadsActive()
		Expect(testutil.ToFloat64(manifestDownloadsActive)).To(Equal(before))
	})
})

func gatherTypes() map[string]dto.MetricType {
	families, err := crmetrics.Registry.Gather()
	Expect(err).NotTo(HaveOccurred())

	types := make(map[string]dto.MetricType, len(families))
	for _, family := range families {
		types[family.GetName()] = family.GetType()
	}
	return types
}

func gatherLabelNames() map[string][]string {
	families, err := crmetrics.Registry.Gather()
	Expect(err).NotTo(HaveOccurred())

	labels := make(map[string][]string)
	for _, family := range families {
		for _, metric := range family.GetMetric() {
			names := make([]string, 0, len(metric.GetLabel()))
			for _, pair := range metric.GetLabel() {
				names = append(names, pair.GetName())
			}
			labels[family.GetName()] = names
		}
	}
	return labels
}
