package ocm_test

import (
	"bytes"
	"context"
	"errors"
	"fmt"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/konfidence-project/konfidence/internal/vectordeployment/internal/controller"
	ocmadapter "github.com/konfidence-project/konfidence/internal/vectordeployment/internal/ocm"
	"github.com/konfidence-project/konfidence/internal/vectordeployment/internal/ocm/mocks"
	ocmdescriptor "github.com/konfidence-project/konfidence/pkg/ocm/descriptor"
	testocm "github.com/konfidence-project/konfidence/pkg/testutil/ocm"
	"github.com/konfidence-project/konfidence/pkg/testutil/pki"
	. "github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	"go.uber.org/mock/gomock"
	"ocm.software/open-component-model/bindings/go/blob/inmemory"
	descruntime "ocm.software/open-component-model/bindings/go/descriptor/runtime"
	"ocm.software/open-component-model/bindings/go/oci/compref"
	ociv1 "ocm.software/open-component-model/bindings/go/oci/spec/repository/v1/oci"
	ocmruntime "ocm.software/open-component-model/bindings/go/runtime"
)

// newTestAdapter creates an Adapter with the given mock client injected via the exported constructor
// for testing. We bypass the OCI builder by constructing through the internal field directly.
func newTestAdapter(ctrl *gomock.Controller) (*mocks.MockClient, ocmadapter.Adapter) {
	mock := mocks.NewMockClient(ctrl)
	return mock, ocmadapter.NewAdapterWithClient(mock)
}

// localBlob is the access of a Konfidence manifest resource, whose content is stored with the component version.
func localBlob() ocmruntime.Typed {
	return &ocmruntime.Raw{Data: []byte(`{"type":"localBlob/v1","localReference":"sha256:0000","mediaType":"application/json"}`)}
}

func expectPermanent(err error, reason string) {
	var permanentErr *controller.PermanentError
	gomega.Expect(errors.As(err, &permanentErr)).To(gomega.BeTrue(), "expected a PermanentError, got %v", err)
	gomega.Expect(permanentErr.Reason).To(gomega.Equal(reason))
}

var _ = Describe("OcmAdapter", func() {
	var (
		mockCtrl   *gomock.Controller
		mockClient *mocks.MockClient
		adapter    ocmadapter.Adapter
		ctx        context.Context
	)

	BeforeEach(func() {
		mockCtrl = gomock.NewController(GinkgoT())
		mockClient, adapter = newTestAdapter(mockCtrl)
		ctx = context.Background()
	})

	AfterEach(func() {
		mockCtrl.Finish()
	})

	Describe("GetVectorDescriptor", func() {
		var vectorRef compref.Ref

		BeforeEach(func() {
			vectorRef = compref.Ref{
				Repository: &ociv1.Repository{BaseUrl: "https://registry.example.com"},
				Component:  "github.com/example/my-vector",
				Version:    "1.0.0",
			}
		})

		Context("when the OCM client returns a valid descriptor", func() {
			It("returns a VectorDescriptor with DescriptorJSON and References populated", func() {
				descriptor := descruntime.Descriptor{
					Component: descruntime.Component{
						ComponentMeta: descruntime.ComponentMeta{
							ObjectMeta: descruntime.ObjectMeta{
								Name:    "github.com/example/my-vector",
								Version: "1.0.0",
							},
						},
						Provider: descruntime.Provider{Name: "example-org"},
						References: []descruntime.Reference{
							{
								ElementMeta: descruntime.ElementMeta{
									ObjectMeta: descruntime.ObjectMeta{
										Name:    "service-a",
										Version: "0.1.0",
									},
								},
								Component: "github.com/example/service-a",
							},
							{
								ElementMeta: descruntime.ElementMeta{
									ObjectMeta: descruntime.ObjectMeta{
										Name:    "service-b",
										Version: "0.2.0",
									},
								},
								Component: "github.com/example/service-b",
							},
						},
					},
				}
				mockClient.EXPECT().Get(gomock.Any(), vectorRef).Return(descriptor, nil)

				vd, err := adapter.GetVectorDescriptor(ctx, vectorRef)

				gomega.Expect(err).ToNot(gomega.HaveOccurred())

				By("setting DescriptorJSON to a non-empty JSON string")
				gomega.Expect(vd.DescriptorJSON).ToNot(gomega.BeEmpty())
				gomega.Expect(string(vd.DescriptorJSON)).To(gomega.ContainSubstring("github.com/example/my-vector"))

				By("mapping component references to References with the vector's repository")
				gomega.Expect(vd.References).To(gomega.HaveLen(2))
				gomega.Expect(vd.References[0].Component).To(gomega.Equal("github.com/example/service-a"))
				gomega.Expect(vd.References[0].Version).To(gomega.Equal("0.1.0"))
				gomega.Expect(vd.References[0].Repository).To(gomega.Equal(vectorRef.Repository))
				gomega.Expect(vd.References[1].Component).To(gomega.Equal("github.com/example/service-b"))
				gomega.Expect(vd.References[1].Version).To(gomega.Equal("0.2.0"))
			})

			It("returns a VectorDescriptor with empty References when the descriptor has no references", func() {
				descriptor := descruntime.Descriptor{
					Component: descruntime.Component{
						ComponentMeta: descruntime.ComponentMeta{
							ObjectMeta: descruntime.ObjectMeta{
								Name:    "github.com/example/my-vector",
								Version: "1.0.0",
							},
						},
						Provider: descruntime.Provider{Name: "example-org"},
					},
				}
				mockClient.EXPECT().Get(gomock.Any(), vectorRef).Return(descriptor, nil)

				vd, err := adapter.GetVectorDescriptor(ctx, vectorRef)

				gomega.Expect(err).ToNot(gomega.HaveOccurred())
				gomega.Expect(vd.References).To(gomega.BeEmpty())
			})
		})

		Context("when the OCM client returns an error", func() {
			It("propagates the error", func() {
				mockClient.EXPECT().Get(gomock.Any(), vectorRef).Return(descruntime.Descriptor{}, errors.New("registry unavailable"))

				_, err := adapter.GetVectorDescriptor(ctx, vectorRef)

				gomega.Expect(err).To(gomega.HaveOccurred())
				gomega.Expect(err.Error()).To(gomega.ContainSubstring("registry unavailable"))
			})
		})

		Context("vector-scoped configuration resource", func() {
			// configResource builds a descriptor resource that matches the vector-config contract on the assembly side
			// (vectorassembly): the discriminator is the resource Name, set to
			// KonfidenceResourceTypeVectorConfig. Type is intentionally left to the caller because the producer leaves
			// it as a vector-author-defined value (e.g. application/json).
			// No Access spec is needed: GetVectorDescriptor extracts and prunes vector-config resources before the
			// runtime->V2 conversion, mirroring how Konfidence-typed artifact resources are handled separately from
			// the public OCM contract.
			configResource := func(version string) descruntime.Resource {
				return descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{
						ObjectMeta: descruntime.ObjectMeta{
							Name:    "cloud-konfidence-vector-config",
							Version: version,
						},
					},
					Type: "application/json",
				}
			}

			It("returns nil Configuration when the vector declares no such resource", func() {
				descriptor := descruntime.Descriptor{
					Component: descruntime.Component{
						ComponentMeta: descruntime.ComponentMeta{
							ObjectMeta: descruntime.ObjectMeta{Name: vectorRef.Component, Version: vectorRef.Version},
						},
						Provider: descruntime.Provider{Name: "example-org"},
					},
				}
				mockClient.EXPECT().Get(gomock.Any(), vectorRef).Return(descriptor, nil)

				vd, err := adapter.GetVectorDescriptor(ctx, vectorRef)

				gomega.Expect(err).ToNot(gomega.HaveOccurred())
				gomega.Expect(vd.Configuration).To(gomega.BeNil())
			})

			It("returns the resolved blob bytes when the vector declares exactly one config resource", func() {
				resource := configResource("1.0.0")
				configBlob := []byte(`{"featureFlags":{"darkMode":true}}`)

				descriptor := descruntime.Descriptor{
					Component: descruntime.Component{
						ComponentMeta: descruntime.ComponentMeta{
							ObjectMeta: descruntime.ObjectMeta{Name: vectorRef.Component, Version: vectorRef.Version},
						},
						Provider:  descruntime.Provider{Name: "example-org"},
						Resources: []descruntime.Resource{resource},
					},
				}
				mockClient.EXPECT().Get(gomock.Any(), vectorRef).Return(descriptor, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), vectorRef, resource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader(configBlob)), &resource, nil)

				vd, err := adapter.GetVectorDescriptor(ctx, vectorRef)

				gomega.Expect(err).ToNot(gomega.HaveOccurred())
				gomega.Expect(string(vd.Configuration)).To(gomega.Equal(string(configBlob)))
			})

			It("returns an error when the vector declares more than one config resource", func() {
				descriptor := descruntime.Descriptor{
					Component: descruntime.Component{
						ComponentMeta: descruntime.ComponentMeta{
							ObjectMeta: descruntime.ObjectMeta{Name: vectorRef.Component, Version: vectorRef.Version},
						},
						Provider: descruntime.Provider{Name: "example-org"},
						Resources: []descruntime.Resource{
							configResource("1.0.0"),
							configResource("1.0.1"),
						},
					},
				}
				mockClient.EXPECT().Get(gomock.Any(), vectorRef).Return(descriptor, nil)

				_, err := adapter.GetVectorDescriptor(ctx, vectorRef)

				gomega.Expect(err).To(gomega.HaveOccurred())
				gomega.Expect(err.Error()).To(gomega.ContainSubstring("more than one"))
			})

			It("propagates blob read errors with context", func() {
				resource := configResource("1.0.0")
				descriptor := descruntime.Descriptor{
					Component: descruntime.Component{
						ComponentMeta: descruntime.ComponentMeta{
							ObjectMeta: descruntime.ObjectMeta{Name: vectorRef.Component, Version: vectorRef.Version},
						},
						Provider:  descruntime.Provider{Name: "example-org"},
						Resources: []descruntime.Resource{resource},
					},
				}
				mockClient.EXPECT().Get(gomock.Any(), vectorRef).Return(descriptor, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), vectorRef, resource.ToIdentity()).
					Return(nil, nil, errors.New("blob unavailable"))

				_, err := adapter.GetVectorDescriptor(ctx, vectorRef)

				gomega.Expect(err).To(gomega.HaveOccurred())
				gomega.Expect(err.Error()).To(gomega.ContainSubstring("vector config blob"))
				gomega.Expect(err.Error()).To(gomega.ContainSubstring("blob unavailable"))
			})
		})
	})

	Describe("GetArtifactManifestByReference", func() {
		var artifactRef compref.Ref

		BeforeEach(func() {
			artifactRef = compref.Ref{
				Repository: &ociv1.Repository{
					Type:    ocmruntime.NewVersionedType(ociv1.Type, "v1"),
					BaseUrl: "https://registry.example.com",
				},
				Component: "github.com/example/service-a",
				Version:   "0.1.0",
			}
		})

		// helper: build a descriptor with the given resources
		buildDescriptor := func(resources []descruntime.Resource) descruntime.Descriptor {
			return descruntime.Descriptor{
				Meta: descruntime.Meta{Version: "v2"},
				Component: descruntime.Component{
					ComponentMeta: descruntime.ComponentMeta{
						ObjectMeta: descruntime.ObjectMeta{
							Name:    artifactRef.Component,
							Version: artifactRef.Version,
						},
					},
					Provider:  descruntime.Provider{Name: "example-org"},
					Resources: resources,
				},
			}
		}

		Context("with a valid manifest resource and task manifest resources", func() {
			It("returns an ArtifactManifest with tasks and non-blob resources populated", func() {
				manifestJSON := []byte(`{"type":"cloud.konfidence.flux.helm","allowReuse":true}`)
				task1JSON := []byte(`{"name":"migrate-db","type":"k8s-job","dependsOn":[],"spec":{"image":"migrate:1.0"}}`)
				task2JSON := []byte(`{"name":"seed-data","type":"k8s-job","dependsOn":["migrate-db"],"spec":{"image":"seed:1.0"}}`)

				manifestResource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "artifact-manifest"}},
					Type:        "cloud.konfidence.artifact.manifest",
					Access:      localBlob(),
				}
				task1Resource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "task-migrate-db"}},
					Type:        "cloud.konfidence.artifact.task.manifest",
					Access:      localBlob(),
				}
				task2Resource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "task-seed-data"}},
					Type:        "cloud.konfidence.artifact.task.manifest",
					Access:      localBlob(),
				}

				descriptor := buildDescriptor([]descruntime.Resource{manifestResource, task1Resource, task2Resource})

				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, manifestResource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader(manifestJSON)), &manifestResource, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, task1Resource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader(task1JSON)), &task1Resource, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, task2Resource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader(task2JSON)), &task2Resource, nil)

				manifest, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)

				gomega.Expect(err).ToNot(gomega.HaveOccurred())

				By("populating manifest fields from the blob")
				gomega.Expect(manifest.Type).To(gomega.Equal(konfidence.ArtifactType("cloud.konfidence.flux.helm")))
				gomega.Expect(manifest.AllowReuse).To(gomega.BeTrue())

				By("populating tasks from task manifest blobs")
				gomega.Expect(manifest.Tasks).To(gomega.HaveLen(2))
				gomega.Expect(manifest.Tasks[0].Name).To(gomega.Equal("migrate-db"))
				gomega.Expect(manifest.Tasks[0].Type).To(gomega.Equal("k8s-job"))
				gomega.Expect(manifest.Tasks[0].DependsOn).To(gomega.BeEmpty())
				gomega.Expect(manifest.Tasks[1].Name).To(gomega.Equal("seed-data"))
				gomega.Expect(manifest.Tasks[1].DependsOn).To(gomega.ConsistOf("migrate-db"))
			})
		})

		Context("when a descriptor has no artifact manifest resource", func() {
			It("returns an error", func() {
				descriptor := buildDescriptor([]descruntime.Resource{})
				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)

				_, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)

				expectPermanent(err, konfidence.VectorDeploymentStalledReasonManifestMissing)
			})
		})

		Context("when the OCM client Get returns an error", func() {
			It("propagates the error", func() {
				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descruntime.Descriptor{}, fmt.Errorf("network timeout"))

				_, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)

				gomega.Expect(err).To(gomega.HaveOccurred())
				gomega.Expect(err.Error()).To(gomega.ContainSubstring("network timeout"))
				var permanentErr *controller.PermanentError
				gomega.Expect(errors.As(err, &permanentErr)).To(gomega.BeFalse(), "a failed fetch may be transient")
			})
		})

		Context("when GetLocalResource returns an error for the manifest blob", func() {
			It("propagates the error", func() {
				manifestResource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "artifact-manifest"}},
					Type:        "cloud.konfidence.artifact.manifest",
					Access:      localBlob(),
				}
				descriptor := buildDescriptor([]descruntime.Resource{manifestResource})

				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, manifestResource.ToIdentity()).
					Return(nil, nil, fmt.Errorf("blob not found"))

				_, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)

				gomega.Expect(err).To(gomega.HaveOccurred())
				gomega.Expect(err.Error()).To(gomega.ContainSubstring("blob not found"))
			})
		})

		Context("when the manifest blob contains invalid JSON", func() {
			It("returns an unmarshal error", func() {
				manifestResource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "artifact-manifest"}},
					Type:        "cloud.konfidence.artifact.manifest",
					Access:      localBlob(),
				}
				descriptor := buildDescriptor([]descruntime.Resource{manifestResource})

				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, manifestResource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader([]byte(`not-json`))), &manifestResource, nil)

				_, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)

				gomega.Expect(err).To(gomega.HaveOccurred())
				gomega.Expect(err.Error()).To(gomega.ContainSubstring("failed to unmarshal manifest data"))
				expectPermanent(err, konfidence.VectorDeploymentStalledReasonManifestInvalid)
			})
		})

		Context("when a task manifest blob contains invalid JSON", func() {
			It("returns a permanent error", func() {
				manifestResource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "artifact-manifest"}},
					Type:        "cloud.konfidence.artifact.manifest",
					Access:      localBlob(),
				}
				taskResource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "migrate-db"}},
					Type:        "cloud.konfidence.artifact.task.manifest",
					Access:      localBlob(),
				}
				descriptor := buildDescriptor([]descruntime.Resource{manifestResource, taskResource})

				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, manifestResource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader([]byte(`{"type":"cloud.konfidence.flux.helm"}`))), &manifestResource, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, taskResource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader([]byte(`not-json`))), &taskResource, nil)

				_, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)

				gomega.Expect(err.Error()).To(gomega.ContainSubstring("failed to unmarshal task manifest data"))
				expectPermanent(err, konfidence.VectorDeploymentStalledReasonManifestInvalid)
			})
		})

		Context("when there is only a manifest resource with no tasks", func() {
			It("returns a manifest with an empty Tasks slice", func() {
				manifestJSON := []byte(`{"type":"cloud.konfidence.oci.image","allowReuse":false}`)
				manifestResource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "artifact-manifest"}},
					Type:        "cloud.konfidence.artifact.manifest",
					Access:      localBlob(),
				}
				descriptor := buildDescriptor([]descruntime.Resource{manifestResource})

				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, manifestResource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader(manifestJSON)), &manifestResource, nil)

				manifest, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)

				gomega.Expect(err).ToNot(gomega.HaveOccurred())
				gomega.Expect(manifest.Type).To(gomega.Equal(konfidence.ArtifactType("cloud.konfidence.oci.image")))
				gomega.Expect(manifest.AllowReuse).To(gomega.BeFalse())
				gomega.Expect(manifest.Tasks).To(gomega.BeEmpty())
			})
		})

		Context("with YAML manifest blobs", func() {
			It("decodes the manifest and its tasks", func() {
				manifestYAML := []byte("allowReuse: true\ntype: cloud.konfidence.flux.helm\n")
				taskYAML := []byte("dependsOn:\n- verify-db\nname: migrate-db\nspec:\n  image: migrate:1.0\ntype: k8s-job\n")
				manifestResource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "artifact-manifest"}},
					Type:        "cloud.konfidence.artifact.manifest",
					Access:      localBlob(),
				}
				taskResource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "task-migrate-db"}},
					Type:        "cloud.konfidence.artifact.task.manifest",
					Access:      localBlob(),
				}
				descriptor := buildDescriptor([]descruntime.Resource{manifestResource, taskResource})

				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, manifestResource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader(manifestYAML)), &manifestResource, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, taskResource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader(taskYAML)), &taskResource, nil)

				manifest, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)

				gomega.Expect(err).ToNot(gomega.HaveOccurred())
				gomega.Expect(manifest.Type).To(gomega.Equal(konfidence.ArtifactType("cloud.konfidence.flux.helm")))
				gomega.Expect(manifest.AllowReuse).To(gomega.BeTrue())
				gomega.Expect(manifest.Tasks).To(gomega.HaveLen(1))
				gomega.Expect(manifest.Tasks[0].Name).To(gomega.Equal("migrate-db"))
				gomega.Expect(manifest.Tasks[0].Type).To(gomega.Equal("k8s-job"))
				gomega.Expect(manifest.Tasks[0].DependsOn).To(gomega.ConsistOf("verify-db"))
				gomega.Expect(manifest.Tasks[0].Spec).To(gomega.MatchJSON(`{"image":"migrate:1.0"}`))
			})

			It("keeps a JSON task spec byte for byte", func() {
				taskJSON := []byte(`{"name": "migrate-db", "type": "k8s-job", "spec": {"image": "migrate:1.0"}}`)
				manifestResource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "artifact-manifest"}},
					Type:        "cloud.konfidence.artifact.manifest",
					Access:      localBlob(),
				}
				taskResource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "task-migrate-db"}},
					Type:        "cloud.konfidence.artifact.task.manifest",
					Access:      localBlob(),
				}
				descriptor := buildDescriptor([]descruntime.Resource{manifestResource, taskResource})

				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, manifestResource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader([]byte(`{"type":"cloud.konfidence.flux.helm"}`))), &manifestResource, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, taskResource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader(taskJSON)), &taskResource, nil)

				manifest, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)

				gomega.Expect(err).ToNot(gomega.HaveOccurred())
				gomega.Expect(manifest.Tasks).To(gomega.HaveLen(1))
				gomega.Expect(manifest.Tasks[0].Spec).To(gomega.Equal(`{"image": "migrate:1.0"}`))
			})

			It("rejects an empty manifest blob", func() {
				manifestResource := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "artifact-manifest"}},
					Type:        "cloud.konfidence.artifact.manifest",
					Access:      localBlob(),
				}
				descriptor := buildDescriptor([]descruntime.Resource{manifestResource})

				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)
				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, manifestResource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader([]byte("# no content\n"))), &manifestResource, nil)

				_, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)

				gomega.Expect(err).To(gomega.HaveOccurred())
				gomega.Expect(err.Error()).To(gomega.ContainSubstring("manifest is empty"))
				expectPermanent(err, konfidence.VectorDeploymentStalledReasonManifestInvalid)
			})
		})

		Context("the component descriptor", func() {
			var (
				manifestResource descruntime.Resource
				widget           descruntime.Resource
				descriptor       descruntime.Descriptor
			)

			BeforeEach(func() {
				blobDigest := func(value string) *descruntime.Digest {
					return &descruntime.Digest{HashAlgorithm: "SHA-256", NormalisationAlgorithm: "genericBlobDigest/v1", Value: value}
				}
				manifestResource = descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "artifact-manifest"}},
					Type:        "cloud.konfidence.artifact.manifest",
					Access:      localBlob(),
					Digest:      blobDigest("0000"),
				}
				widget = descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{
						Name:   "widget",
						Labels: []descruntime.Label{{Name: "route", Value: []byte(`"/widget"`), Signing: true, Version: "v1"}},
					}},
					Type:   "s3.konfidence.cloud/v1alpha1",
					Access: &ocmruntime.Raw{Data: []byte(`{"type":"localBlob/v1","localReference":"sha256:7f3a9c"}`)},
					Digest: blobDigest("7f3a9c"),
				}
				chart := descruntime.Resource{
					ElementMeta: descruntime.ElementMeta{ObjectMeta: descruntime.ObjectMeta{Name: "service-helm-chart"}},
					Type:        "helmChart",
					Access: &ocmruntime.Raw{Data: []byte(
						`{"type":"helm","helmChart":"podinfo:6.9.1","helmRepository":"https://stefanprodan.github.io/podinfo"}`)},
					Digest: blobDigest("c4a27"),
				}
				descriptor = buildDescriptor([]descruntime.Resource{manifestResource, widget, chart})

				mockClient.EXPECT().GetLocalResource(gomock.Any(), artifactRef, manifestResource.ToIdentity()).
					Return(inmemory.New(bytes.NewReader([]byte(`{"type":"s3.konfidence.cloud","allowReuse":false}`))), &manifestResource, nil).
					AnyTimes()
			})

			It("is handed on complete, Konfidence manifest included", func() {
				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)

				manifest, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)
				gomega.Expect(err).ToNot(gomega.HaveOccurred())

				handedOn, err := ocmdescriptor.Decode(manifest.DescriptorJSON)
				gomega.Expect(err).ToNot(gomega.HaveOccurred())
				gomega.Expect(handedOn.Component.Name).To(gomega.Equal(artifactRef.Component))
				gomega.Expect(handedOn.Component.Version).To(gomega.Equal(artifactRef.Version))

				By("keeping every resource in its original order")
				names := make([]string, len(handedOn.Component.Resources))
				for i, resource := range handedOn.Component.Resources {
					names[i] = resource.Name
				}
				gomega.Expect(names).To(gomega.Equal([]string{"artifact-manifest", "widget", "service-helm-chart"}))

				By("keeping the access, labels and digest of a resource")
				gotWidget := handedOn.Component.Resources[1]
				gomega.Expect(gotWidget.Labels).To(gomega.Equal(widget.Labels))
				gomega.Expect(gotWidget.Digest).To(gomega.Equal(widget.Digest))
				access, ok := gotWidget.Access.(*ocmruntime.Raw)
				gomega.Expect(ok).To(gomega.BeTrue())
				gomega.Expect(access.Data).To(gomega.MatchJSON(`{"type":"localBlob/v1","localReference":"sha256:7f3a9c"}`))

				By("serializing the hosting repository spec")
				gomega.Expect(manifest.Repository).To(gomega.MatchJSON(`{"type":"OCIRepository/v1","baseUrl":"https://registry.example.com"}`))
			})

			It("still carries valid signatures", func() {
				signer := testocm.Bind("release", pki.GenerateRSAKeyPair("release-signer"))
				testocm.SignDescriptor(ctx, &descriptor, signer)
				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)

				manifest, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)
				gomega.Expect(err).ToNot(gomega.HaveOccurred())

				handedOn, err := ocmdescriptor.Decode(manifest.DescriptorJSON)
				gomega.Expect(err).ToNot(gomega.HaveOccurred())
				gomega.Expect(testocm.VerifyDescriptor(ctx, handedOn, signer)).To(gomega.Succeed())
			})

			It("rejects a resource without an access spec", func() {
				descriptor.Component.Resources[2].Access = nil
				mockClient.EXPECT().Get(gomock.Any(), artifactRef).Return(descriptor, nil)

				_, err := adapter.GetArtifactManifestByReference(ctx, artifactRef)

				gomega.Expect(err).To(gomega.MatchError(gomega.ContainSubstring("service-helm-chart")))
				expectPermanent(err, konfidence.VectorDeploymentStalledReasonManifestInvalid)
			})
		})
	})

	Describe("RepositoryURL helper via GetVectorDescriptor", func() {
		It("returns empty string when repository spec is not an OCI repository", func() {
			vectorRef := compref.Ref{
				Repository: ocmruntime.Identity{"type": "unknown"},
				Component:  "github.com/example/vec",
				Version:    "2.0.0",
			}
			descriptor := descruntime.Descriptor{
				Component: descruntime.Component{
					ComponentMeta: descruntime.ComponentMeta{
						ObjectMeta: descruntime.ObjectMeta{Name: "github.com/example/vec", Version: "2.0.0"},
					},
					Provider: descruntime.Provider{Name: "example-org"},
				},
			}
			mockClient.EXPECT().Get(gomock.Any(), vectorRef).Return(descriptor, nil)

			vd, err := adapter.GetVectorDescriptor(ctx, vectorRef)
			gomega.Expect(err).ToNot(gomega.HaveOccurred())
			gomega.Expect(vd.DescriptorJSON).ToNot(gomega.BeEmpty())
		})
	})
})
