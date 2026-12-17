package descriptor_test

import (
	. "github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"

	"github.com/konfidence-project/konfidence/pkg/ocm/descriptor"
)

var _ = Describe("FromRaw", func() {
	Context("when the raw bytes are empty", func() {
		It("returns an error", func() {
			_, err := descriptor.FromRaw(nil)
			gomega.Expect(err).To(gomega.HaveOccurred())
			gomega.Expect(err.Error()).To(gomega.ContainSubstring("empty"))
		})
	})

	Context("when the raw bytes are invalid JSON", func() {
		It("returns an unmarshal error", func() {
			_, err := descriptor.FromRaw([]byte(`not-json`))
			gomega.Expect(err).To(gomega.HaveOccurred())
			gomega.Expect(err.Error()).To(gomega.ContainSubstring("failed to unmarshal descriptor"))
		})
	})

	Context("when the raw bytes are a valid v2 descriptor", func() {
		It("returns the descriptor with all resources", func() {
			raw := []byte(`{
				"meta": {"schemaVersion": "v2"},
				"component": {
					"name": "github.com/example/my-service",
					"version": "1.0.0",
					"provider": "example-org",
					"resources": [
						{
							"name": "service-chart",
							"type": "helmChart",
							"version": "1.0.0",
							"relation": "external",
							"access": {"type": "helm/v1", "helmRepository": "https://charts.example.com", "helmChart": "my-service", "version": "1.0.0"}
						},
						{
							"name": "service-image",
							"type": "ociImage",
							"version": "1.0.0",
							"relation": "external",
							"access": {"type": "ociArtifact/v1", "imageReference": "registry.example.com/my-service:1.0.0"}
						}
					]
				}
			}`)

			desc, err := descriptor.FromRaw(raw)

			gomega.Expect(err).ToNot(gomega.HaveOccurred())
			gomega.Expect(desc.Component.Name).To(gomega.Equal("github.com/example/my-service"))
			gomega.Expect(desc.Component.Version).To(gomega.Equal("1.0.0"))
			gomega.Expect(desc.Component.Resources).To(gomega.HaveLen(2))
			gomega.Expect(desc.Component.Resources[0].Type).To(gomega.Equal("helmChart"))
			gomega.Expect(desc.Component.Resources[1].Type).To(gomega.Equal("ociImage"))
		})

		It("returns a descriptor with an empty resources slice when no resources are present", func() {
			raw := []byte(`{
				"meta": {"schemaVersion": "v2"},
				"component": {
					"name": "github.com/example/my-service",
					"version": "1.0.0",
					"provider": "example-org",
					"resources": []
				}
			}`)

			desc, err := descriptor.FromRaw(raw)

			gomega.Expect(err).ToNot(gomega.HaveOccurred())
			gomega.Expect(desc.Component.Resources).To(gomega.BeEmpty())
		})
	})
})
