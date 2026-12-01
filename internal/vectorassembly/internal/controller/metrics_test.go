package controller

import (
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	dto "github.com/prometheus/client_model/go"
	crmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

var _ = Describe("vector assembly metrics", func() {
	It("registers the collector on the controller-runtime registry", func() {
		observeVectorCacheLookup(cacheResultHit)

		Expect(gatherTypes()).To(
			HaveKeyWithValue("konfidence_vectorassembly_vector_cache_lookups_total", dto.MetricType_COUNTER))
	})

	It("keeps the label set of the collector", func() {
		observeVectorCacheLookup(cacheResultHit)

		Expect(gatherLabelNames()).To(
			HaveKeyWithValue("konfidence_vectorassembly_vector_cache_lookups_total", ConsistOf("result")))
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
