package metrics

import (
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus/testutil"
	dto "github.com/prometheus/client_model/go"
	crmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

var _ = Describe("OCM adapter metrics", func() {
	// The collectors are process-wide, so every spec starts from empty series.
	BeforeEach(func() {
		descriptorRequests.Reset()
		descriptorDuration.Reset()
		localResourceReads.Reset()
		localResourceBytes.Reset()
		signatureRequests.Reset()
	})

	It("registers all collectors on the controller-runtime registry", func() {
		ObserveDescriptorRequest(ConsumerVectorDeployment, "vector", ResultSuccess, time.Second)
		ObserveLocalResourceRead(ConsumerVectorDeployment, "vector_config", ResultSuccess, 1)
		ObserveSignatureRequest(ConsumerVectorDeployment, "vector", ResultSuccess)

		families, err := crmetrics.Registry.Gather()
		Expect(err).NotTo(HaveOccurred())

		types := make(map[string]dto.MetricType, len(families))
		for _, family := range families {
			types[family.GetName()] = family.GetType()
		}

		Expect(types).To(SatisfyAll(
			HaveKeyWithValue("konfidence_ocm_descriptor_requests_total", dto.MetricType_COUNTER),
			HaveKeyWithValue("konfidence_ocm_descriptor_request_duration_seconds", dto.MetricType_HISTOGRAM),
			HaveKeyWithValue("konfidence_ocm_local_resource_reads_total", dto.MetricType_COUNTER),
			HaveKeyWithValue("konfidence_ocm_local_resource_read_bytes_total", dto.MetricType_COUNTER),
			HaveKeyWithValue("konfidence_ocm_signature_requests_total", dto.MetricType_COUNTER),
		))
	})

	It("keeps the label set of every collector", func() {
		ObserveDescriptorRequest(ConsumerVectorDeployment, "vector", ResultSuccess, time.Second)
		ObserveLocalResourceRead(ConsumerVectorDeployment, "vector_config", ResultSuccess, 1)
		ObserveSignatureRequest(ConsumerVectorDeployment, "vector", ResultSuccess)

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

		Expect(labels).To(SatisfyAll(
			HaveKeyWithValue("konfidence_ocm_descriptor_requests_total", ConsistOf("consumer", "descriptor_kind", "result")),
			HaveKeyWithValue("konfidence_ocm_descriptor_request_duration_seconds", ConsistOf("consumer", "descriptor_kind", "result")),
			HaveKeyWithValue("konfidence_ocm_local_resource_reads_total", ConsistOf("consumer", "resource_class", "result")),
			HaveKeyWithValue("konfidence_ocm_local_resource_read_bytes_total", ConsistOf("consumer", "resource_class")),
			HaveKeyWithValue("konfidence_ocm_signature_requests_total", ConsistOf("consumer", "descriptor_kind", "result")),
		))
	})

	It("records descriptor count and duration together", func() {
		ObserveDescriptorRequest(ConsumerVectorDeployment, "vector", ResultSuccess, 250*time.Millisecond)

		counter := descriptorRequests.WithLabelValues(ConsumerVectorDeployment, "vector", ResultSuccess)
		Expect(testutil.ToFloat64(counter)).To(Equal(float64(1)))

		families, err := crmetrics.Registry.Gather()
		Expect(err).NotTo(HaveOccurred())

		var histogram *dto.Histogram
		for _, family := range families {
			if family.GetName() == "konfidence_ocm_descriptor_request_duration_seconds" {
				Expect(family.GetMetric()).To(HaveLen(1))
				histogram = family.GetMetric()[0].GetHistogram()
			}
		}
		Expect(histogram).NotTo(BeNil())
		Expect(histogram.GetSampleCount()).To(Equal(uint64(1)))
		Expect(histogram.GetSampleSum()).To(BeNumerically("~", 0.25, 0.001))
	})

	It("records bytes only for successful reads", func() {
		ObserveLocalResourceRead(ConsumerVectorDeployment, "vector_config", ResultFailure, 100)
		ObserveLocalResourceRead(ConsumerVectorDeployment, "vector_config", ResultSuccess, 42)

		Expect(testutil.ToFloat64(localResourceReads.WithLabelValues(ConsumerVectorDeployment, "vector_config", ResultFailure))).To(Equal(float64(1)))
		Expect(testutil.ToFloat64(localResourceBytes.WithLabelValues(ConsumerVectorDeployment, "vector_config"))).To(Equal(float64(42)))
	})
})
