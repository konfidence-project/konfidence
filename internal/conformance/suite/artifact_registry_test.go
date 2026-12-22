package suite

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strconv"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/konfidence-project/konfidence/internal/conformance/setup"
	descriptorcodec "github.com/konfidence-project/konfidence/pkg/ocm/descriptor"
	pkgocm "github.com/konfidence-project/konfidence/pkg/ocm/repository"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	"github.com/opencontainers/go-digest"
	ocispec "github.com/opencontainers/image-spec/specs-go/v1"
	ocmdescriptor "ocm.software/open-component-model/bindings/go/oci/spec/descriptor"
	"oras.land/oras-go/v2/registry"
)

func registerArtifactRegistryImplementationSpecs() {
	ginkgo.DescribeTable("Preset artifact registry resolution", func(byDigest bool) {
		server, manifestDigest := artifactRegistryFixture()
		defer server.Close()
		host := server.Listener.Addr().String()
		ginkgo.GinkgoT().Setenv(pkgocm.PlainHTTPHostsEnv, host)
		image := host + "/component-descriptors/example.com/conformance-app:1.0.0"
		if byDigest {
			image = host + "/component-descriptors/example.com/conformance-app@" + manifestDigest
		}
		ref, err := registry.ParseReference(image)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		target := &konfidence.DeploymentTarget{Spec: konfidence.DeploymentTargetSpec{ArtifactType: "app.example.com"}}
		spec, err := resolvePresetArtifact(context.Background(), &Environment{
			Inputs: &setup.Inputs{ArtifactReference: ref}, DeploymentTarget: target,
		})
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		gomega.Expect(spec.Component.Name).To(gomega.Equal("example.com/conformance-app"))
		gomega.Expect(spec.Component.Version).To(gomega.Equal("1.0.0"))
		gomega.Expect(spec.ArtifactType).To(gomega.Equal(target.Spec.ArtifactType))
		descriptor, err := descriptorcodec.FromComponent(spec.Component)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		gomega.Expect(descriptor.Component.Resources).To(gomega.HaveLen(2))
		gomega.Expect(descriptor.Component.Resources[0].Name).To(gomega.Equal("konfidence-manifest"))
		gomega.Expect(descriptor.Component.Resources[1].Name).To(gomega.Equal("chart"))
	},
		ginkgo.Entry("OCI tag and a local manifest blob", false),
		ginkgo.Entry("OCI digest and a local manifest blob", true),
	)
}

func artifactRegistryFixture() (*httptest.Server, string) {
	ginkgo.GinkgoHelper()
	blobs := map[string][]byte{}
	addBlob := func(mediaType string, data []byte) ocispec.Descriptor {
		d := ocispec.Descriptor{MediaType: mediaType, Digest: digest.FromBytes(data), Size: int64(len(data))}
		blobs[d.Digest.String()] = data
		return d
	}
	manifestBlob := addBlob("application/yaml", []byte("type: app.example.com\n"))
	descriptorJSON := `{"meta":{"schemaVersion":"v2"},"component":{
		"name":"example.com/conformance-app","version":"1.0.0","provider":"example.com",
		"repositoryContexts":[],"sources":[],"componentReferences":[],
		"resources":[
			{"name":"konfidence-manifest","version":"1.0.0","type":"cloud.konfidence.artifact.manifest","relation":"local",
			 "access":{"type":"localBlob","localReference":"` + manifestBlob.Digest.String() + `","mediaType":"application/yaml","size":` +
		strconv.FormatInt(manifestBlob.Size, 10) + `}},
			{"name":"chart","version":"1.0.0","type":"helmChart","relation":"external",
			 "access":{"type":"helm/v1","helmChart":"app:1.0.0","helmRepository":"https://example.com"}}
		]}}`
	descriptorBlob := addBlob(ocmdescriptor.MediaTypeComponentDescriptorJSON, []byte(descriptorJSON))
	config, err := json.Marshal(map[string]any{"componentDescriptorLayer": descriptorBlob})
	gomega.Expect(err).NotTo(gomega.HaveOccurred())
	configBlob := addBlob("application/vnd.ocm.software.component.config.v1+json", config)
	manifest, err := json.Marshal(map[string]any{
		"schemaVersion": 2, "mediaType": ocispec.MediaTypeImageManifest,
		"config": configBlob, "layers": []ocispec.Descriptor{descriptorBlob, manifestBlob},
	})
	gomega.Expect(err).NotTo(gomega.HaveOccurred())
	manifestDescriptor := addBlob(ocispec.MediaTypeImageManifest, manifest)
	root := "/v2/component-descriptors/example.com/conformance-app/"
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/v2/" {
			w.WriteHeader(http.StatusOK)
			return
		}
		key := ""
		switch {
		case r.URL.Path == root+"manifests/1.0.0", r.URL.Path == root+"manifests/"+manifestDescriptor.Digest.String():
			key = manifestDescriptor.Digest.String()
			w.Header().Set("Content-Type", ocispec.MediaTypeImageManifest)
		default:
			for dgst := range blobs {
				if r.URL.Path == root+"blobs/"+dgst {
					key = dgst
					break
				}
			}
		}
		data, found := blobs[key]
		if !found {
			http.NotFound(w, r)
			return
		}
		w.Header().Set("Docker-Content-Digest", key)
		w.Header().Set("Content-Length", strconv.Itoa(len(data)))
		if r.Method != http.MethodHead {
			_, _ = w.Write(data)
		}
	}))
	return server, manifestDescriptor.Digest.String()
}
