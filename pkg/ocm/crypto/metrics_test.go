package crypto

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	dto "github.com/prometheus/client_model/go"
	crmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

var _ = Describe("signature metrics", func() {
	It("registers the collectors on the controller-runtime registry", func() {
		observeSignatureCacheLookup(cacheResultHit)
		observeSignatureCrypto(cryptoResultSuccess)

		Expect(gatherTypes()).To(SatisfyAll(
			HaveKeyWithValue("konfidence_ocm_signature_cache_lookups_total", dto.MetricType_COUNTER),
			HaveKeyWithValue("konfidence_ocm_signature_crypto_operations_total", dto.MetricType_COUNTER),
		))
	})

	It("keeps the label set of every collector", func() {
		observeSignatureCacheLookup(cacheResultHit)
		observeSignatureCrypto(cryptoResultSuccess)

		Expect(gatherLabelNames()).To(SatisfyAll(
			HaveKeyWithValue("konfidence_ocm_signature_cache_lookups_total", ConsistOf("result")),
			HaveKeyWithValue("konfidence_ocm_signature_crypto_operations_total", ConsistOf("result")),
		))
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
