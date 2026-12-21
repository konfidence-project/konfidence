package descriptor_test

import (
	"context"
	"encoding/json"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/runtime"
	k8sjson "k8s.io/apimachinery/pkg/util/json"
	descruntime "ocm.software/open-component-model/bindings/go/descriptor/runtime"
	descv2 "ocm.software/open-component-model/bindings/go/descriptor/v2"
	ocmruntime "ocm.software/open-component-model/bindings/go/runtime"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/konfidence-project/konfidence/pkg/ocm/descriptor"
	testocm "github.com/konfidence-project/konfidence/pkg/testutil/ocm"
	"github.com/konfidence-project/konfidence/pkg/testutil/pki"
)

const (
	componentName    = "github.com/example/checkout"
	componentVersion = "1.2.3"
	signatureName    = "release"
)

// artifact is what a real artifact looks like on the wire: the Konfidence manifests next to deployer resources,
// an access type no OCM scheme knows, and signed labels whose values a JSON round trip likes to reformat.
const artifact = `{
  "meta": {"schemaVersion": "v2"},
  "component": {
    "name": "github.com/example/checkout",
    "version": "1.2.3",
    "provider": "example-org",
    "creationTime": "2026-01-02T03:04:05Z",
    "labels": [{"name": "team", "value": "payments", "signing": true}],
    "repositoryContexts": [{"type": "OCIRegistry/v1", "baseUrl": "registry.example.com", "subPath": "ocm"}],
    "resources": [
      {
        "name": "konfidence-manifest", "version": "1.2.3", "relation": "local",
        "type": "cloud.konfidence.artifact.manifest",
        "access": {"type": "localBlob/v1", "localReference": "sha256:aaaa", "mediaType": "application/yaml"},
        "digest": {"hashAlgorithm": "SHA-256", "normalisationAlgorithm": "genericBlobDigest/v1", "value": "aaaa"}
      },
      {
        "name": "migrate", "version": "1.2.3", "relation": "local",
        "type": "cloud.konfidence.artifact.task.manifest",
        "access": {"type": "localBlob/v1", "localReference": "sha256:bbbb", "mediaType": "application/yaml"},
        "digest": {"hashAlgorithm": "SHA-256", "normalisationAlgorithm": "genericBlobDigest/v1", "value": "bbbb"}
      },
      {
        "name": "site", "version": "1.2.3", "relation": "external",
        "type": "static.example.com",
        "extraIdentity": {"region": "eu"},
        "srcRefs": [{"identitySelector": {"name": "repo"}}],
        "labels": [
          {"name": "route", "value": {"zeta": "/shop", "alpha": null, "weight": 1.50, "limit": 1e3, "text": "ü<&>"}, "signing": true, "version": "v1"},
          {"name": "note", "value": "unsigned"}
        ],
        "access": {"type": "vendorStore/v7", "bucket": "assets", "nested": {"b": 2, "a": [1, 2.50]}},
        "digest": {"hashAlgorithm": "SHA-256", "normalisationAlgorithm": "genericBlobDigest/v1", "value": "cccc"}
      }
    ],
    "sources": [
      {"name": "repo", "version": "1.2.3", "type": "git", "access": {"type": "gitHub/v1", "repoUrl": "github.com/example/checkout", "commit": "abc"}}
    ],
    "componentReferences": [
      {"name": "base", "version": "0.9.0", "componentName": "github.com/example/base",
       "digest": {"hashAlgorithm": "SHA-256", "normalisationAlgorithm": "jsonNormalisation/v4alpha1", "value": "dddd"}}
    ]
  }
}`

// viaAPIServer re-serializes data the way the Kubernetes API server stores an object with preserved unknown
// fields: decoded into generic maps, numbers as int64 or float64, keys written back sorted.
func viaAPIServer(data []byte) []byte {
	GinkgoHelper()
	var generic map[string]any
	Expect(k8sjson.Unmarshal(data, &generic)).To(Succeed())
	stored, err := k8sjson.Marshal(generic)
	Expect(err).NotTo(HaveOccurred())
	return stored
}

var _ = Describe("descriptor codec", func() {
	var (
		ctx     context.Context
		signer  testocm.SignatureBinding
		signed  *descruntime.Descriptor
		encoded []byte
	)

	BeforeEach(func() {
		ctx = context.Background()
		signer = testocm.Bind(signatureName, pki.GenerateRSAKeyPair("release-signer"))

		var err error
		signed, err = descriptor.Decode([]byte(artifact))
		Expect(err).NotTo(HaveOccurred())
		testocm.SignDescriptor(ctx, signed, signer)
		Expect(testocm.VerifyDescriptor(ctx, signed, signer)).To(Succeed())

		encoded, err = descriptor.Encode(signed)
		Expect(err).NotTo(HaveOccurred())
	})

	Describe("Encode", func() {
		It("writes every part of the descriptor in schema v2", func() {
			var wire descv2.Descriptor
			Expect(json.Unmarshal(encoded, &wire)).To(Succeed())

			Expect(wire.Meta.Version).To(Equal("v2"))
			Expect(wire.Component.Provider).To(Equal("example-org"))
			Expect(wire.Component.CreationTime).To(Equal("2026-01-02T03:04:05Z"))
			Expect(wire.Component.Labels).To(HaveLen(1))
			Expect(wire.Component.RepositoryContexts).To(HaveLen(1))
			Expect(wire.Component.Sources).To(HaveLen(1))
			Expect(wire.Component.References).To(HaveLen(1))
			Expect(wire.Signatures).To(HaveLen(1))
			Expect(wire.Signatures[0].Name).To(Equal(signatureName))

			By("keeping the Konfidence manifests next to the deployer resources")
			types := make([]string, len(wire.Component.Resources))
			for i, resource := range wire.Component.Resources {
				types[i] = resource.Type
			}
			Expect(types).To(Equal([]string{
				"cloud.konfidence.artifact.manifest",
				"cloud.konfidence.artifact.task.manifest",
				"static.example.com",
			}))

			By("keeping the fields of a resource, including an access type no scheme knows")
			site := wire.Component.Resources[2]
			Expect(site.ExtraIdentity).To(Equal(ocmruntime.Identity{"region": "eu"}))
			Expect(site.SourceRefs).To(HaveLen(1))
			Expect(site.Digest.Value).To(Equal("cccc"))
			Expect(site.Labels).To(HaveLen(2))
			Expect(site.Labels[0].Signing).To(BeTrue())
			Expect(site.Labels[0].Version).To(Equal("v1"))
			Expect(string(site.Labels[0].Value)).To(MatchJSON(
				`{"zeta": "/shop", "alpha": null, "weight": 1.5, "limit": 1000, "text": "ü<&>"}`))
			Expect(string(site.Access.Data)).To(MatchJSON(
				`{"type": "vendorStore/v7", "bucket": "assets", "nested": {"b": 2, "a": [1, 2.5]}}`))
		})

		It("is stable across a decode", func() {
			decoded, err := descriptor.Decode(encoded)
			Expect(err).NotTo(HaveOccurred())

			Expect(descriptor.Encode(decoded)).To(Equal(encoded))
		})

		It("rejects a descriptor of another schema version", func() {
			signed.Meta.Version = "v3"

			_, err := descriptor.Encode(signed)

			Expect(err).To(MatchError(ContainSubstring(`schema version "v3"`)))
		})

		It("reports a resource without an access", func() {
			signed.Component.Resources[0].Access = nil

			_, err := descriptor.Encode(signed)

			Expect(err).To(MatchError(ContainSubstring("konfidence-manifest")))
		})
	})

	Describe("Decode", func() {
		It("returns the descriptor that was encoded", func() {
			decoded, err := descriptor.Decode(encoded)

			Expect(err).NotTo(HaveOccurred())
			Expect(decoded.Component.Name).To(Equal(componentName))
			Expect(decoded.Component.Version).To(Equal(componentVersion))
			Expect(decoded.Component.Resources).To(HaveLen(3))
			Expect(decoded.Signatures).To(Equal(signed.Signatures))
		})

		DescribeTable("rejects input that is not a component descriptor",
			func(data string) {
				_, err := descriptor.Decode([]byte(data))

				Expect(err).To(HaveOccurred())
			},
			Entry("nothing", ``),
			Entry("JSON null", `null`),
			Entry("invalid JSON", `not-json`),
			Entry("a JSON array", `[]`),
			Entry("an empty object", `{}`),
			Entry("an unrelated object", `{"kind": "ConfigMap"}`),
			Entry("no component version", `{"meta": {"schemaVersion": "v2"}, "component": {"name": "github.com/example/checkout"}}`),
			Entry("another schema version", strings.Replace(artifact, `"schemaVersion": "v2"`, `"schemaVersion": "v3"`, 1)),
			Entry("no meta block", strings.Replace(artifact, `"meta": {"schemaVersion": "v2"},`, ``, 1)),
		)
	})

	Describe("signatures", func() {
		It("verify on the decoded descriptor", func() {
			decoded, err := descriptor.Decode(encoded)
			Expect(err).NotTo(HaveOccurred())

			Expect(testocm.VerifyDescriptor(ctx, decoded, signer)).To(Succeed())
		})

		It("verify after the API server has reordered keys and reformatted numbers", func() {
			stored := viaAPIServer(encoded)
			Expect(stored).NotTo(Equal(encoded), "the round trip must change the bytes for this spec to mean anything")

			decoded, err := descriptor.Decode(stored)
			Expect(err).NotTo(HaveOccurred())

			Expect(testocm.VerifyDescriptor(ctx, decoded, signer)).To(Succeed())
		})

		It("break when a resource is removed, Konfidence manifests included", func() {
			signed.Component.Resources = signed.Component.Resources[2:]
			stripped, err := descriptor.Encode(signed)
			Expect(err).NotTo(HaveOccurred())

			decoded, err := descriptor.Decode(stripped)
			Expect(err).NotTo(HaveOccurred())

			Expect(testocm.VerifyDescriptor(ctx, decoded, signer)).To(MatchError(ContainSubstring("digest mismatch")))
		})

		It("break when a signed label value changes", func() {
			signed.Component.Resources[2].Labels[0].Value = []byte(`{"zeta": "/admin"}`)
			tampered, err := descriptor.Encode(signed)
			Expect(err).NotTo(HaveOccurred())

			decoded, err := descriptor.Decode(tampered)
			Expect(err).NotTo(HaveOccurred())

			Expect(testocm.VerifyDescriptor(ctx, decoded, signer)).To(MatchError(ContainSubstring("digest mismatch")))
		})
	})

	Describe("FromComponent", func() {
		component := func() konfidence.OCMComponent {
			return konfidence.OCMComponent{
				Name:       componentName,
				Version:    componentVersion,
				Descriptor: runtime.RawExtension{Raw: viaAPIServer(encoded)},
			}
		}

		It("decodes the descriptor of the component", func() {
			decoded, err := descriptor.FromComponent(component())

			Expect(err).NotTo(HaveOccurred())
			Expect(decoded.Component.Resources).To(HaveLen(3))
			Expect(testocm.VerifyDescriptor(ctx, decoded, signer)).To(Succeed())
		})

		It("accepts a component without a version", func() {
			c := component()
			c.Version = ""

			_, err := descriptor.FromComponent(c)

			Expect(err).NotTo(HaveOccurred())
		})

		It("reports a component without a descriptor", func() {
			c := component()
			c.Descriptor = runtime.RawExtension{}

			_, err := descriptor.FromComponent(c)

			Expect(err).To(MatchError(ContainSubstring("missing")))
		})

		DescribeTable("rejects a descriptor of another component version",
			func(mutate func(*konfidence.OCMComponent)) {
				c := component()
				mutate(&c)

				_, err := descriptor.FromComponent(c)

				Expect(err).To(MatchError(descriptor.ErrIdentityMismatch))
			},
			Entry("other name", func(c *konfidence.OCMComponent) { c.Name = "github.com/example/other" }),
			Entry("other version", func(c *konfidence.OCMComponent) { c.Version = "9.9.9" }),
		)
	})
})
