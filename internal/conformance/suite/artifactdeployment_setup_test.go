package suite

import (
	"fmt"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	descruntime "ocm.software/open-component-model/bindings/go/descriptor/runtime"
	ocmruntime "ocm.software/open-component-model/bindings/go/runtime"
)

func fixtureArtifactDescriptor() *descruntime.Descriptor {
	descriptor := &descruntime.Descriptor{}
	descriptor.Component.Name = "example.com/conformance-app"
	descriptor.Component.Version = "1.0.0"
	manifest := descruntime.Resource{Type: artifactManifestType}
	manifest.Name = "konfidence-manifest"
	payload := descruntime.Resource{
		Type: "helmChart", Access: &ocmruntime.Raw{Data: []byte(`{"type":"helm/v1","helmChart":"app:1.0.0","helmRepository":"https://example.com"}`)},
		Digest: &descruntime.Digest{HashAlgorithm: "SHA-256", NormalisationAlgorithm: "genericBlobDigest/v1", Value: "fixture-digest"},
	}
	payload.Name = "chart"
	payload.Labels = []descruntime.Label{{Name: "example.com/path", Value: []byte(`"/app"`), Signing: true}}
	descriptor.Component.Resources = []descruntime.Resource{manifest, payload}
	return descriptor
}

func fixtureArtifactSpec(artifactType konfidence.ArtifactType) (konfidence.ArtifactDeploymentSpec, error) {
	return buildArtifactDeploymentSpec(fixtureArtifactDescriptor(), []byte(`{"type":"OCIRepository/v1","baseUrl":"registry.example.com"}`),
		artifactType, func(*descruntime.Resource) ([]byte, error) {
			return []byte(fmt.Sprintf("type: %s\n", artifactType)), nil
		})
}

func registerArtifactSetupImplementationSpecs() {
	ginkgo.Describe("Preset ArtifactDeployment construction", func() {
		ginkgo.It("preserves the component, repository, resources, labels, and digests", func() {
			spec, err := fixtureArtifactSpec("app.example.com")
			gomega.Expect(err).NotTo(gomega.HaveOccurred())
			gomega.Expect(spec.ArtifactType).To(gomega.Equal(konfidence.ArtifactType("app.example.com")))
			gomega.Expect(spec.Component.Name).To(gomega.Equal("example.com/conformance-app"))
			gomega.Expect(spec.Component.Version).To(gomega.Equal("1.0.0"))
			gomega.Expect(string(spec.Component.Repository.Raw)).To(gomega.ContainSubstring("registry.example.com"))
			gomega.Expect(spec.Component.Resources).To(gomega.HaveLen(1))
			resource := spec.Component.Resources[0]
			gomega.Expect(resource.Name).To(gomega.Equal("chart"))
			gomega.Expect(resource.Type).To(gomega.Equal("helmChart"))
			gomega.Expect(string(resource.Content.Raw)).To(gomega.ContainSubstring("helmRepository"))
			gomega.Expect(resource.Labels).To(gomega.HaveLen(1))
			gomega.Expect(string(resource.Labels[0].Value.Raw)).To(gomega.Equal(`"/app"`))
			gomega.Expect(resource.Labels[0].Signing).To(gomega.BeTrue())
			gomega.Expect(resource.Digest.Value).To(gomega.Equal("fixture-digest"))
			gomega.Expect(spec.TaskManifests).To(gomega.BeEmpty(), "conformance deployments run without tasks")
		})
		ginkgo.DescribeTable("rejects invalid baseline artifacts before creation",
			func(fixture string) {
				descriptor := fixtureArtifactDescriptor()
				payload := []byte("type: app.example.com\n")
				switch fixture {
				case "missing":
					descriptor.Component.Resources = descriptor.Component.Resources[1:]
				case "duplicate":
					descriptor.Component.Resources = append(descriptor.Component.Resources, descriptor.Component.Resources[0])
				case "name":
					descriptor.Component.Resources[0].Name = "wrong-name"
				case "type":
					payload = []byte("type: different.example.com\n")
				case "malformed":
					payload = []byte("not: [valid")
				case "access":
					descriptor.Component.Resources[1].Access = nil
				case "identity":
					descriptor.Component.Name = ""
				}
				_, err := buildArtifactDeploymentSpec(descriptor, nil, "app.example.com",
					func(*descruntime.Resource) ([]byte, error) { return payload, nil })
				gomega.Expect(err).To(gomega.HaveOccurred())
			},
			ginkgo.Entry("missing manifest", "missing"),
			ginkgo.Entry("duplicate manifests", "duplicate"),
			ginkgo.Entry("wrong manifest name", "name"),
			ginkgo.Entry("mismatched type", "type"),
			ginkgo.Entry("malformed manifest", "malformed"),
			ginkgo.Entry("resource without access", "access"),
			ginkgo.Entry("missing component identity", "identity"),
		)
		ginkgo.It("ignores task manifests without fetching them or mapping them as resources", func() {
			descriptor := fixtureArtifactDescriptor()
			task := descruntime.Resource{Type: taskManifestType}
			task.Name = "migration"
			descriptor.Component.Resources = append(descriptor.Component.Resources, task)
			spec, err := buildArtifactDeploymentSpec(descriptor, nil, "app.example.com", func(resource *descruntime.Resource) ([]byte, error) {
				if resource.Type == taskManifestType {
					return nil, fmt.Errorf("task manifests must not be fetched")
				}
				return []byte("type: app.example.com\n"), nil
			})
			gomega.Expect(err).NotTo(gomega.HaveOccurred())
			gomega.Expect(spec.TaskManifests).To(gomega.BeEmpty())
			gomega.Expect(spec.Component.Resources).To(gomega.HaveLen(1))
		})
	})
}
