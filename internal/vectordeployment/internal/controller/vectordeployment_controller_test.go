package controller_test

import (
	"context"
	"errors"
	"sync/atomic"
	"time"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	. "github.com/konfidence-project/konfidence/internal/vectordeployment/internal/controller"
	"github.com/konfidence-project/konfidence/internal/vectordeployment/internal/controller/mocks"
	pkgctrl "github.com/konfidence-project/konfidence/pkg/controller"
	ocmdescriptor "github.com/konfidence-project/konfidence/pkg/ocm/descriptor"
	testocm "github.com/konfidence-project/konfidence/pkg/testutil/ocm"
	"github.com/konfidence-project/konfidence/pkg/testutil/pki"
	. "github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	"go.uber.org/mock/gomock"
	corev1 "k8s.io/api/core/v1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"ocm.software/open-component-model/bindings/go/oci/compref"
	ociv1 "ocm.software/open-component-model/bindings/go/oci/spec/repository/v1/oci"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// sampleArtifactManifest is what the OCM port mock resolves for the artifact that the sample vector references.
func sampleArtifactManifest() ArtifactManifest {
	return ArtifactManifest{
		Type:           "cloud.konfidence.flux.helm",
		AllowReuse:     true,
		DescriptorJSON: testocm.EncodedDescriptor("github.com/konfidence-project/sample-service-1", "0.0.1"),
	}
}

var _ = Describe("VectorDeployment Controller", Ordered, Serial, func() {

	const (
		controllerName  = "vectordeployment"
		vectorReference = "https://registry.kdenv.lab/sample-project//github.com/konfidence-project/sample-vector:0.3.0"
		ocmName         = "common.konfidence.cloud.example.vector-0.3.0"
		testNamespace   = "default"
		artifactPrefix  = "sample-service-1-0-0-1-"
		timeout         = time.Second * 10
		interval        = time.Millisecond * 250
		landscapeName   = "test-landscape"
	)

	var (
		reconciler     *VectorDeploymentReconciler
		ocmAdapterMock *mocks.MockVectorOcmPort
		mockCtrl       *gomock.Controller
	)

	BeforeAll(func() {
		ctx := context.Background()
		ns := &corev1.Namespace{}
		gomega.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: testNamespace}, ns)).To(gomega.Succeed())
		if ns.Labels == nil {
			ns.Labels = make(map[string]string)
		}
		ns.Labels[pkgctrl.LandscapeNameLabel] = landscapeName
		gomega.Expect(k8sClient.Update(ctx, ns)).To(gomega.Succeed())

		reconciler = &VectorDeploymentReconciler{
			Client:   k8sManager.GetClient(),
			Scheme:   k8sManager.GetScheme(),
			Recorder: k8sManager.GetEventRecorder(VectorDeploymentControllerName),
		}
		SetManifestPollIntervalForTest(reconciler, 20*time.Millisecond)
		gomega.Expect(reconciler.SetupWithManager(k8sManager, controllerName, pkgctrl.NamespaceExclusions{})).To(gomega.Succeed())
	})

	BeforeEach(func() {
		mockCtrl = gomock.NewController(GinkgoT())
		ocmAdapterMock = mocks.NewMockVectorOcmPort(mockCtrl)
		reconciler.OcmAdapter = ocmAdapterMock
	})

	AfterEach(func() {
		ctx := context.Background()
		managerClient := k8sManager.GetClient()

		gomega.Expect(managerClient.DeleteAllOf(ctx, &konfidence.VectorDeployment{}, client.InNamespace(testNamespace))).To(gomega.Succeed())
		gomega.Expect(managerClient.DeleteAllOf(ctx, &konfidence.ArtifactDeployment{}, client.InNamespace(testNamespace))).To(gomega.Succeed())
		gomega.Expect(managerClient.DeleteAllOf(ctx, &konfidence.VectorData{}, client.InNamespace(testNamespace))).To(gomega.Succeed())
		gomega.Eventually(func(g gomega.Gomega) {
			vectorDeployments := &konfidence.VectorDeploymentList{}
			g.Expect(managerClient.List(ctx, vectorDeployments, client.InNamespace(testNamespace))).To(gomega.Succeed())
			g.Expect(vectorDeployments.Items).To(gomega.BeEmpty())

			g.Expect(InflightJobCountForTest(reconciler)).To(gomega.BeZero())
		}, timeout, interval).Should(gomega.Succeed())

		if mockCtrl != nil {
			mockCtrl.Finish()
		}
	})

	It("should successfully reconcile the vector-deployment resource", func() {
		ctx := context.Background()
		// when: GetVectorDescriptor is called on the ocmAdapter mock
		// then: mock should be called with a vector reference and return a VectorDescriptor
		vectorDescriptor := VectorDescriptor{
			References: []compref.Ref{
				{
					Repository: &ociv1.Repository{
						BaseUrl: "https://registry.kdenv.lab",
						SubPath: "sample-project",
					},
					Component: "github.com/konfidence-project/sample-service-1",
					Version:   "0.0.1",
				},
			},
			DescriptorJSON: []byte(`{"meta":{"schemaVersion":"v2"},"component":{"name":"github.com/konfidence-project/sample-vector",` +
				`"version":"0.3.0","labels":[{"name":"konfidence-project/sample-vector",` +
				`"value":"01904be8-bae3-ae70-e4d6-78af41d7e0a2","version":"v1"}],` +
				`"creationTime":"2025-09-22T06:32:45Z","repositoryContexts":null,"provider":"konfidence-project",` +
				`"resources":[],"sources":[],"componentReferences":[{"name":"sample-service-1","version":"0.0.1",` +
				`"componentName":"github.com/konfidence-project/sample-service-1",` +
				`"digest":{"hashAlgorithm":"","normalisationAlgorithm":"","value":""}}]}}`),
		}
		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).Return(vectorDescriptor, nil).AnyTimes()

		// The artifact descriptor is signed and carries label values that a JSON round trip reformats, so the spec
		// can prove below that what a deployer reads back from the API server still verifies.
		signer := testocm.Bind("release", pki.GenerateRSAKeyPair("release-signer"))
		artifactDescriptor, decodeErr := ocmdescriptor.Decode([]byte(`{
			"meta": {"schemaVersion": "v2"},
			"component": {
				"name": "github.com/konfidence-project/sample-service-1",
				"version": "0.0.1",
				"provider": "konfidence-project",
				"resources": [
					{
						"name": "konfidence-manifest", "version": "0.0.1", "relation": "local",
						"type": "cloud.konfidence.artifact.manifest",
						"access": {"type": "localBlob/v1", "localReference": "sha256:aaaa", "mediaType": "application/yaml"},
						"digest": {"hashAlgorithm": "SHA-256", "normalisationAlgorithm": "genericBlobDigest/v1", "value": "aaaa"}
					},
					{
						"name": "sample-service-1-helm-chart", "version": "0.0.1", "relation": "external",
						"type": "helmChart",
						"access": {"type": "helm", "helmChart": "podinfo:6.9.1", "helmRepository": "https://stefanprodan.github.io/podinfo"},
						"digest": {"hashAlgorithm": "SHA-256", "normalisationAlgorithm": "genericBlobDigest/v1", "value": "bbbb"},
						"labels": [
							{"name": "route", "value": "/widget", "signing": true, "version": "v1"},
							{"name": "config", "value": {"zeta": true, "alpha": null, "weight": 1.50, "limit": 1e3, "nested": {"path": "/widget"}}, "signing": true}
						]
					},
					{
						"name": "sample-service-1-image", "version": "0.0.1", "relation": "external",
						"type": "ociImage",
						"access": {"type": "ociArtifact", "imageReference": "stefanprodan/podinfo:6.9.1"},
						"digest": {"hashAlgorithm": "SHA-256", "normalisationAlgorithm": "genericBlobDigest/v1", "value": "cccc"}
					}
				],
				"sources": [],
				"componentReferences": []
			}
		}`))
		gomega.Expect(decodeErr).NotTo(gomega.HaveOccurred())
		testocm.SignDescriptor(ctx, artifactDescriptor, signer)
		artifactDescriptorJSON, encodeErr := ocmdescriptor.Encode(artifactDescriptor)
		gomega.Expect(encodeErr).NotTo(gomega.HaveOccurred())

		// when: GetArtifactManifestByReference is called on the ocmAdapter mock
		// then: mock should be called with a vector reference and an artifact reference, and return a ArtifactManifest
		artifactManifest := ArtifactManifest{
			Type:       "cloud.konfidence.flux.helm",
			AllowReuse: true,
			Tasks: []TaskManifest{
				{
					Name:      "sample-service-1-task-1",
					Type:      "k8s-job",
					DependsOn: nil,
					Spec: "{\"template\":{\"spec\":{\"restartPolicy\":\"Never\"," +
						"\"containers\":[{\"name\":\"sample-service-1-task-1-container\"," +
						"\"image\":\"alpine:3.22.1\",\"command\":[\"echo\"," +
						"\"I am task 1 of service 1\"]}]}},\"backoffLimit\":4}",
				},
				{
					Name:      "sample-service-1-task-2",
					Type:      "k8s-job",
					DependsOn: nil,
					Spec: "{\"template\":{\"spec\":{\"restartPolicy\":\"Never\"," +
						"\"containers\":[{\"name\":\"sample-service-1-task-2-container\"," +
						"\"image\":\"alpine:3.22.1\",\"command\":[\"echo\"," +
						"\"I am task 2 of service 1\"]}]}},\"backoffLimit\":4}",
				},
			},
			DescriptorJSON: artifactDescriptorJSON,
		}

		var manifestDownloads atomic.Int32
		ocmAdapterMock.EXPECT().
			GetArtifactManifestByReference(gomock.Any(), gomock.Any()).
			DoAndReturn(func(context.Context, compref.Ref) (ArtifactManifest, error) {
				manifestDownloads.Add(1)
				return artifactManifest, nil
			}).
			AnyTimes()

		// GIVEN: create a VectorDeployment resource
		vectorDeployment := &konfidence.VectorDeployment{
			TypeMeta: metav1.TypeMeta{
				Kind:       "VectorDeployment",
				APIVersion: "konfidence.cloud/v1alpha1",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      ocmName,
				Namespace: testNamespace,
				Labels:    map[string]string{"app.kubernetes.io/name": "crds"},
			},
			Spec: konfidence.VectorDeploymentSpec{
				Vector: vectorReference,
			},
			Status: konfidence.VectorDeploymentStatus{},
		}

		// WHEN: creating the resource will trigger the reconciler automatically
		err := k8sClient.Create(ctx, vectorDeployment)
		gomega.Expect(err).To(gomega.Succeed())
		By("successfully created VectorDeployment resource")

		// THEN: Verify that the reconciler processed the resource and updated

		By("Verifying ResolvedVectorOcm and VectorDownloaded condition is set")
		actualVectorDeployment := &konfidence.VectorDeployment{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: ocmName, Namespace: testNamespace}, actualVectorDeployment)).To(gomega.Succeed())
			g.Expect(actualVectorDeployment.Status.ResolvedVectorOcm).To(gomega.Not(gomega.BeEmpty()))
			g.Expect(meta.IsStatusConditionTrue(actualVectorDeployment.Status.Conditions, konfidence.VectorDownloadedCondition)).To(gomega.BeTrue())
		}, timeout, interval).Should(gomega.Succeed())

		By("Verifying ArtifactDeployment was created")
		artifactDeploymentList := &konfidence.ArtifactDeploymentList{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.List(ctx, artifactDeploymentList, client.InNamespace(testNamespace))).To(gomega.Succeed())
			g.Expect(artifactDeploymentList.Items).To(gomega.HaveLen(1))
			g.Expect(artifactDeploymentList.Items[0].Name).To(gomega.HavePrefix(artifactPrefix))
			artifactDeployment := &artifactDeploymentList.Items[0]
			g.Expect(artifactDeployment.Spec.Component.Name).To(gomega.Equal("github.com/konfidence-project/sample-service-1"))
			g.Expect(artifactDeployment.Spec.Component.Version).To(gomega.Equal("0.0.1"))
		}, timeout, interval).Should(gomega.Succeed())

		By("Reading the complete component descriptor back the way a deployer does")
		desc, err := ocmdescriptor.FromComponent(artifactDeploymentList.Items[0].Spec.Component)
		gomega.Expect(err).NotTo(gomega.HaveOccurred())
		gomega.Expect(desc.Component.Resources).To(gomega.HaveLen(3))
		gomega.Expect(desc.Component.Resources[0].Type).To(gomega.Equal("cloud.konfidence.artifact.manifest"))
		labels := desc.Component.Resources[1].Labels
		gomega.Expect(labels).To(gomega.HaveLen(2))
		gomega.Expect(labels[0].Name).To(gomega.Equal("route"))
		gomega.Expect(string(labels[0].Value)).To(gomega.MatchJSON(`"/widget"`))
		gomega.Expect(labels[0].Signing).To(gomega.BeTrue())
		gomega.Expect(labels[0].Version).To(gomega.Equal("v1"))
		gomega.Expect(labels[1].Name).To(gomega.Equal("config"))
		gomega.Expect(string(labels[1].Value)).To(gomega.MatchJSON(
			`{"zeta":true,"alpha":null,"weight":1.5,"limit":1000,"nested":{"path":"/widget"}}`))

		By("Verifying its signature after the round trip through the API server")
		gomega.Expect(artifactDeploymentList.Items[0].Spec.Component.Descriptor.Raw).NotTo(gomega.Equal(artifactDescriptorJSON),
			"the API server is expected to re-serialize the descriptor")
		gomega.Expect(testocm.VerifyDescriptor(ctx, desc, signer)).To(gomega.Succeed())

		By("Updating ArtifactDeployment.status")
		artifactDeployment := &konfidence.ArtifactDeployment{}

		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      artifactDeploymentList.Items[0].Name,
				Namespace: testNamespace,
			}, artifactDeployment)).To(gomega.Succeed())

			artifactDeployment.Status.DeploymentResults = []konfidence.DeploymentResult{
				{
					Name: "result-1",
					Type: "test",
					Spec: runtime.RawExtension{
						Raw: []byte(`{"test-deployment-result": true}`),
					},
				},
			}

			meta.SetStatusCondition(&artifactDeployment.Status.Conditions, metav1.Condition{
				Type:               konfidence.ArtifactDeployedCondition,
				Reason:             konfidence.ArtifactDeployedCondition,
				Status:             metav1.ConditionTrue,
				ObservedGeneration: artifactDeployment.Generation,
				LastTransitionTime: metav1.Now(),
			})
			meta.SetStatusCondition(&artifactDeployment.Status.Conditions, metav1.Condition{
				Type:               konfidence.DeploymentResultCreatedCondition,
				Reason:             konfidence.DeploymentResultCreatedCondition,
				Status:             metav1.ConditionTrue,
				ObservedGeneration: artifactDeployment.Generation,
				LastTransitionTime: metav1.Now(),
			})
			meta.SetStatusCondition(&artifactDeployment.Status.Conditions, metav1.Condition{
				Type:               konfidence.ArtifactDeploymentReadyCondition,
				Reason:             konfidence.ArtifactDeploymentReadyCondition,
				Status:             metav1.ConditionTrue,
				ObservedGeneration: artifactDeployment.Generation,
				LastTransitionTime: metav1.Now(),
			})

			g.Expect(k8sClient.Status().Update(ctx, artifactDeployment)).To(gomega.Succeed())
		}, timeout, interval).Should(gomega.Succeed())

		By("Verifying VectorDeployed condition is set")
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: ocmName, Namespace: testNamespace}, actualVectorDeployment)).To(gomega.Succeed())
			g.Expect(meta.IsStatusConditionTrue(actualVectorDeployment.Status.Conditions, konfidence.VectorDeployedCondition)).To(gomega.BeTrue())
		}, timeout, interval).Should(gomega.Succeed())

		By("Verifying VectorDeployment.status.deploymentResults is populated")
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: ocmName, Namespace: testNamespace}, actualVectorDeployment)).To(gomega.Succeed())
			g.Expect(actualVectorDeployment.Status.DeploymentResults).To(gomega.HaveLen(1))
		}, timeout, interval).Should(gomega.Succeed())

		By("Verifying ArtifactDeployment has owner reference pointing to VectorDeployment")
		gomega.Eventually(func(g gomega.Gomega) {
			ad := &konfidence.ArtifactDeployment{}
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name:      artifactDeploymentList.Items[0].Name,
				Namespace: testNamespace,
			}, ad)).To(gomega.Succeed())
			g.Expect(ad.OwnerReferences).ToNot(gomega.BeEmpty())
			foundOwner := false
			for _, ref := range ad.OwnerReferences {
				if ref.UID == vectorDeployment.UID && ref.Kind == konfidence.VectorDeploymentKind {
					foundOwner = true
				}
			}
			g.Expect(foundOwner).To(gomega.BeTrue(), "ArtifactDeployment should have VectorDeployment as owner")
		}, timeout, interval).Should(gomega.Succeed())

		By("Restoring the missing landscape label on an existing ArtifactDeployment")
		gomega.Expect(k8sClient.Get(ctx, types.NamespacedName{
			Name: artifactDeployment.Name, Namespace: testNamespace,
		}, artifactDeployment)).To(gomega.Succeed())

		artifactDeployment.Labels = map[string]string{
			"custom-label": "preserved",
		}

		gomega.Expect(k8sClient.Update(ctx, artifactDeployment)).To(gomega.Succeed())
		gomega.Eventually(func(g gomega.Gomega) {
			ad := &konfidence.ArtifactDeployment{}
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{
				Name: artifactDeployment.Name, Namespace: testNamespace,
			}, ad)).To(gomega.Succeed())

			g.Expect(ad.Labels).To(gomega.HaveKeyWithValue(pkgctrl.LandscapeNameLabel, landscapeName))
			g.Expect(ad.Labels).To(gomega.HaveKeyWithValue("custom-label", "preserved"))
		}, timeout, interval).Should(gomega.Succeed())

		By("Verifying VectorData CR was created with the inlined payload")
		// The vector deployment controller no longer materialises the ConfigMap directly. Its responsibility now ends at
		// emitting a runtime-agnostic VectorData CR with the OCM-resolved bytes + aggregated DeploymentResults.
		// A runtime-specific orchestrator (e.g. kubernetes-landscape-orchestrator) consumes the CR and writes the
		// ConfigMap (or another runtime-shaped artefact). We simulate the orchestrator below.
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: ocmName, Namespace: testNamespace}, actualVectorDeployment)).To(gomega.Succeed())
			g.Expect(meta.IsStatusConditionTrue(actualVectorDeployment.Status.Conditions, konfidence.VectorDataCreatedCondition)).To(gomega.BeTrue())
			g.Expect(actualVectorDeployment.Status.ResultingVectorData).ToNot(gomega.BeNil())
			g.Expect(actualVectorDeployment.Status.ResultingVectorData.Name).To(gomega.Equal(ocmName))

			vectorData := &konfidence.VectorData{}
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: ocmName, Namespace: testNamespace}, vectorData)).To(gomega.Succeed())

			By("VectorData inlines the aggregated DeploymentResults from all ArtifactDeployments")
			g.Expect(vectorData.Spec.DeploymentResults).To(gomega.HaveLen(1))

			By("VectorData has Spec.Features/Spec.Authored nil because this vector did not declare a vector-config OCM resource")
			g.Expect(vectorData.Spec.Features).To(gomega.BeNil())
			g.Expect(vectorData.Spec.Authored).To(gomega.BeNil())

			By("VectorData is owned by the VectorDeployment for cascade-delete")
			g.Expect(vectorData.OwnerReferences).ToNot(gomega.BeEmpty())
			foundOwner := false
			for _, ref := range vectorData.OwnerReferences {
				if ref.UID == actualVectorDeployment.UID && ref.Kind == konfidence.VectorDeploymentKind && ref.Controller != nil && *ref.Controller {
					foundOwner = true
				}
			}
			g.Expect(foundOwner).To(gomega.BeTrue(), "VectorData should be controller-owned by VectorDeployment")
		}, timeout, interval).Should(gomega.Succeed())

		By("Simulating deployer reporting readiness on VectorData")
		gomega.Eventually(func(g gomega.Gomega) {
			vectorData := &konfidence.VectorData{}
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: ocmName, Namespace: testNamespace}, vectorData)).To(gomega.Succeed())
			base := vectorData.DeepCopy()
			if vectorData.Status.DeployerReports == nil {
				vectorData.Status.DeployerReports = map[string]konfidence.DeployerReadinessStatus{}
			}
			for _, dt := range vectorData.Spec.ArtifactTypes {
				vectorData.Status.DeployerReports[string(dt)] = konfidence.DeployerReadinessStatus{
					Ready: true, Reason: "Deployed", LastTransitionTime: metav1.Now(),
				}
			}
			g.Expect(k8sClient.Status().Patch(ctx, vectorData, client.MergeFrom(base))).To(gomega.Succeed())
		}, timeout, interval).Should(gomega.Succeed())

		By("Verifying VectorReady condition is set on VectorDeployment")
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: ocmName, Namespace: testNamespace}, actualVectorDeployment)).To(gomega.Succeed())
			g.Expect(meta.IsStatusConditionTrue(actualVectorDeployment.Status.Conditions, konfidence.VectorReadyCondition)).To(gomega.BeTrue())
		}, timeout, interval).Should(gomega.Succeed())

		By("Verifying manifests were downloaded only once during the lifecycle")
		gomega.Expect(manifestDownloads.Load()).To(gomega.Equal(int32(1)))

		By("Reusing cached manifests when an owned VectorData changes")
		vectorData := &konfidence.VectorData{}
		gomega.Expect(k8sClient.Get(
			ctx,
			types.NamespacedName{
				Name:      ocmName,
				Namespace: testNamespace,
			},
			vectorData,
		)).To(gomega.Succeed())

		if vectorData.Labels == nil {
			vectorData.Labels = map[string]string{}
		}
		vectorData.Labels["test.konfidence.cloud/cache-check"] = "trigger"
		gomega.Expect(k8sClient.Update(ctx, vectorData)).To(gomega.Succeed())

		gomega.Consistently(func(g gomega.Gomega) {
			g.Expect(manifestDownloads.Load()).To(gomega.Equal(int32(1)))

			current := &konfidence.VectorDeployment{}
			g.Expect(k8sClient.Get(
				ctx,
				types.NamespacedName{
					Name:      ocmName,
					Namespace: testNamespace,
				},
				current,
			)).To(gomega.Succeed())

			ready := meta.FindStatusCondition(current.Status.Conditions, konfidence.VectorReadyCondition)
			g.Expect(ready).ToNot(gomega.BeNil())
			g.Expect(ready.Status).To(gomega.Equal(metav1.ConditionTrue))
			g.Expect(ready.ObservedGeneration).To(gomega.Equal(current.Generation))
		}, time.Second, interval).Should(gomega.Succeed())
	})

	It("should recover from an ArtifactDeployment name collision by bumping the collision salt", func() {
		ctx := context.Background()

		const (
			collisionOcmName   = "collision.konfidence.cloud.example.vector-0.3.0"
			collidingComponent = "github.com/konfidence-project/sample-service-1"
			collidingVersion   = "0.0.1"
		)

		// The reused (AllowReuse=true) name has no uid and no salt. Discover it via the real algorithm rather
		// than hardcoding, so the test tracks the naming contract instead of a golden string.
		unsaltedName, _, err := ConstructArtifactDeploymentName(collidingComponent, collidingVersion, nil, 0)
		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		saltedName, _, err := ConstructArtifactDeploymentName(collidingComponent, collidingVersion, nil, 1)
		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		gomega.Expect(saltedName).ToNot(gomega.Equal(unsaltedName))

		vectorDescriptor := sampleService1VectorDescriptor()
		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).Return(vectorDescriptor, nil).AnyTimes()

		artifactManifest := sampleArtifactManifest()
		ocmAdapterMock.EXPECT().GetArtifactManifestByReference(gomock.Any(), gomock.Any()).Return(artifactManifest, nil).MinTimes(1)

		By("Pre-creating a FOREIGN ArtifactDeployment occupying the unsalted name (annotations of a different artifact)")
		foreign := &konfidence.ArtifactDeployment{
			ObjectMeta: metav1.ObjectMeta{
				Name:      unsaltedName,
				Namespace: testNamespace,
				Annotations: map[string]string{
					pkgctrl.ArtifactComponentAnnotation: "github.com/konfidence-project/some-other-service",
					pkgctrl.ArtifactVersionAnnotation:   "9.9.9",
					pkgctrl.AllowReuseAnnotation:        "true",
				},
			},
			Spec: konfidence.ArtifactDeploymentSpec{
				ArtifactType:  konfidence.MustArtifactType("helm.konfidence.cloud"),
				TaskManifests: []konfidence.TaskManifest{},
				Component: konfidence.OCMComponent{
					Name:       "github.com/konfidence-project/some-other-service",
					Version:    "9.9.9",
					Descriptor: runtime.RawExtension{Raw: testocm.EncodedDescriptor("github.com/konfidence-project/some-other-service", "9.9.9")},
				},
			},
		}
		gomega.Expect(k8sClient.Create(ctx, foreign)).To(gomega.Succeed())

		By("Creating the VectorDeployment whose artifact deterministically hashes onto the occupied name")
		vectorDeployment := &konfidence.VectorDeployment{
			TypeMeta:   metav1.TypeMeta{Kind: "VectorDeployment", APIVersion: "konfidence.cloud/v1alpha1"},
			ObjectMeta: metav1.ObjectMeta{Name: collisionOcmName, Namespace: testNamespace},
			Spec:       konfidence.VectorDeploymentSpec{Vector: vectorReference},
		}
		gomega.Expect(k8sClient.Create(ctx, vectorDeployment)).To(gomega.Succeed())

		By("Verifying the collision salt (CollisionCount) is bumped to 1 for the colliding component")
		actual := &konfidence.VectorDeployment{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: collisionOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			ref, ok := actual.Status.ResultingArtifactDeployments[collidingComponent]
			g.Expect(ok).To(gomega.BeTrue(), "colliding component should have a status entry")
			g.Expect(ref.CollisionCount).ToNot(gomega.BeNil(), "collision salt should be set")
			g.Expect(*ref.CollisionCount).To(gomega.Equal(int32(1)))
		}, timeout, interval).Should(gomega.Succeed())

		By("Verifying the recovered ArtifactDeployment is created under the salted name and owned by the VectorDeployment")
		gomega.Eventually(func(g gomega.Gomega) {
			recovered := &konfidence.ArtifactDeployment{}
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: saltedName, Namespace: testNamespace}, recovered)).To(gomega.Succeed())
			g.Expect(recovered.Annotations[pkgctrl.ArtifactComponentAnnotation]).To(gomega.Equal(collidingComponent))
			g.Expect(recovered.Annotations[pkgctrl.ArtifactVersionAnnotation]).To(gomega.Equal(collidingVersion))
			g.Expect(recovered.Labels[pkgctrl.LandscapeNameLabel]).To(gomega.Equal(landscapeName))
			foundOwner := false
			for _, ownerRef := range recovered.OwnerReferences {
				if ownerRef.UID == vectorDeployment.UID {
					foundOwner = true
				}
			}
			g.Expect(foundOwner).To(gomega.BeTrue(), "recovered ArtifactDeployment should be owned by the VectorDeployment")
		}, timeout, interval).Should(gomega.Succeed())

		By("Verifying the foreign ArtifactDeployment was left untouched (not adopted)")
		untouched := &konfidence.ArtifactDeployment{}
		gomega.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: unsaltedName, Namespace: testNamespace}, untouched)).To(gomega.Succeed())
		gomega.Expect(untouched.Annotations[pkgctrl.ArtifactComponentAnnotation]).To(gomega.Equal("github.com/konfidence-project/some-other-service"))
		gomega.Expect(untouched.OwnerReferences).To(gomega.BeEmpty(), "foreign ArtifactDeployment must not be adopted")
	})

	It("should report Stalled once the collision salt is exhausted", func() {
		ctx := context.Background()

		const (
			exhaustedOcmName   = "exhausted.konfidence.cloud.example.vector-0.3.0"
			collidingComponent = "github.com/konfidence-project/sample-service-1"
			collidingVersion   = "0.0.1"
			// The controller gives up at salt 5; each bump requeues after a second.
			lastSalt         = 5
			exhaustedTimeout = 30 * time.Second
		)

		vectorDescriptor := sampleService1VectorDescriptor()
		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).Return(vectorDescriptor, nil).AnyTimes()
		ocmAdapterMock.EXPECT().GetArtifactManifestByReference(gomock.Any(), gomock.Any()).
			Return(sampleArtifactManifest(), nil).MinTimes(1)

		By("Occupying every salted name with a foreign ArtifactDeployment")
		for salt := int32(0); salt <= lastSalt; salt++ {
			name, _, err := ConstructArtifactDeploymentName(collidingComponent, collidingVersion, nil, salt)
			gomega.Expect(err).ToNot(gomega.HaveOccurred())
			gomega.Expect(k8sClient.Create(ctx, &konfidence.ArtifactDeployment{
				ObjectMeta: metav1.ObjectMeta{
					Name:      name,
					Namespace: testNamespace,
					Annotations: map[string]string{
						pkgctrl.ArtifactComponentAnnotation: "github.com/konfidence-project/some-other-service",
						pkgctrl.ArtifactVersionAnnotation:   "9.9.9",
						pkgctrl.AllowReuseAnnotation:        "true",
					},
				},
				Spec: konfidence.ArtifactDeploymentSpec{
					ArtifactType:  konfidence.MustArtifactType("helm.konfidence.cloud"),
					TaskManifests: []konfidence.TaskManifest{},
					Component: konfidence.OCMComponent{
						Name:       "github.com/konfidence-project/some-other-service",
						Version:    "9.9.9",
						Descriptor: runtime.RawExtension{Raw: testocm.EncodedDescriptor("github.com/konfidence-project/some-other-service", "9.9.9")},
					},
				},
			})).To(gomega.Succeed())
		}

		By("Creating the VectorDeployment")
		gomega.Expect(k8sClient.Create(ctx, &konfidence.VectorDeployment{
			TypeMeta:   metav1.TypeMeta{Kind: "VectorDeployment", APIVersion: "konfidence.cloud/v1alpha1"},
			ObjectMeta: metav1.ObjectMeta{Name: exhaustedOcmName, Namespace: testNamespace},
			Spec:       konfidence.VectorDeploymentSpec{Vector: vectorReference},
		})).To(gomega.Succeed())

		By("Verifying it goes Stalled=True with the naming collision reason")
		actual := &konfidence.VectorDeployment{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: exhaustedOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			stalled := meta.FindStatusCondition(actual.Status.Conditions, konfidence.StalledCondition)
			g.Expect(stalled).ToNot(gomega.BeNil())
			g.Expect(stalled.Status).To(gomega.Equal(metav1.ConditionTrue))
			g.Expect(stalled.Reason).To(gomega.Equal(konfidence.VectorDeploymentStalledReasonArtifactDeploymentNamingCollision))
		}, exhaustedTimeout, interval).Should(gomega.Succeed())

		// Nothing owns the foreign ArtifactDeployment, so the retry comes from the error backoff.
		By("Freeing the last salted name")
		lastSaltName, _, err := ConstructArtifactDeploymentName(collidingComponent, collidingVersion, nil, lastSalt)
		gomega.Expect(err).ToNot(gomega.HaveOccurred())
		gomega.Expect(k8sClient.Delete(ctx, &konfidence.ArtifactDeployment{
			ObjectMeta: metav1.ObjectMeta{Name: lastSaltName, Namespace: testNamespace},
		})).To(gomega.Succeed())

		By("Verifying the stall clears once the ArtifactDeployment can be created")
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: exhaustedOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			stalled := meta.FindStatusCondition(actual.Status.Conditions, konfidence.StalledCondition)
			g.Expect(stalled).ToNot(gomega.BeNil())
			g.Expect(stalled.Status).To(gomega.Equal(metav1.ConditionFalse))
			g.Expect(stalled.Reason).To(gomega.Equal(konfidence.StalledReasonNotStalled))
			g.Expect(actual.Status.ResultingArtifactDeployments[collidingComponent].Name).To(gomega.Equal(lastSaltName))
		}, exhaustedTimeout, interval).Should(gomega.Succeed())
	})

	It("should report Stalled when an artifact has no Konfidence manifest", func() {
		ctx := context.Background()

		const missingManifestOcmName = "missing-manifest.konfidence.cloud.example.vector-0.3.0"

		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).Return(sampleService1VectorDescriptor(), nil).AnyTimes()
		ocmAdapterMock.EXPECT().GetArtifactManifestByReference(gomock.Any(), gomock.Any()).
			Return(ArtifactManifest{}, &PermanentError{
				Reason: konfidence.VectorDeploymentStalledReasonManifestMissing,
				Err:    errors.New("no artifact manifest found in component sample-service-1"),
			}).Times(1)

		gomega.Expect(k8sClient.Create(ctx, &konfidence.VectorDeployment{
			TypeMeta:   metav1.TypeMeta{Kind: "VectorDeployment", APIVersion: "konfidence.cloud/v1alpha1"},
			ObjectMeta: metav1.ObjectMeta{Name: missingManifestOcmName, Namespace: testNamespace},
			Spec:       konfidence.VectorDeploymentSpec{Vector: vectorReference},
		})).To(gomega.Succeed())

		actual := &konfidence.VectorDeployment{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: missingManifestOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			stalled := meta.FindStatusCondition(actual.Status.Conditions, konfidence.StalledCondition)
			g.Expect(stalled).ToNot(gomega.BeNil())
			g.Expect(stalled.Status).To(gomega.Equal(metav1.ConditionTrue))
			g.Expect(stalled.Reason).To(gomega.Equal(konfidence.VectorDeploymentStalledReasonManifestMissing))
			g.Expect(stalled.Message).To(gomega.ContainSubstring("sample-service-1"))
		}, timeout, interval).Should(gomega.Succeed())

		gomega.Consistently(func(g gomega.Gomega) {
			deployments := &konfidence.ArtifactDeploymentList{}
			g.Expect(k8sClient.List(ctx, deployments, client.InNamespace(testNamespace))).To(gomega.Succeed())
			g.Expect(deployments.Items).To(gomega.BeEmpty())
		}, 200*time.Millisecond, 20*time.Millisecond).Should(gomega.Succeed())
	})

	It("should report Stalled when the vector fails signature verification", func() {
		ctx := context.Background()

		const unverifiedOcmName = "unverified.konfidence.cloud.example.vector-0.3.0"

		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).Return(VectorDescriptor{}, &PermanentError{
			Reason: konfidence.VectorDeploymentStalledReasonSignatureVerificationFailed,
			Err:    errors.New(`unable to verify ocm descriptor: signature "konfidence" not found in descriptor`),
		}).Times(1)

		gomega.Expect(k8sClient.Create(ctx, &konfidence.VectorDeployment{
			Kind: "VectorDeployment", APIVersion: "konfidence.cloud/v1alpha1",
			Name: unverifiedOcmName, Namespace: testNamespace,
			Spec: konfidence.VectorDeploymentSpec{Vector: vectorReference},
		})).To(gomega.Succeed())

		actual := &konfidence.VectorDeployment{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: unverifiedOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			stalled := meta.FindStatusCondition(actual.Status.Conditions, konfidence.StalledCondition)
			g.Expect(stalled).ToNot(gomega.BeNil())
			g.Expect(stalled.Status).To(gomega.Equal(metav1.ConditionTrue))
			g.Expect(stalled.Reason).To(gomega.Equal(konfidence.VectorDeploymentStalledReasonSignatureVerificationFailed))
			g.Expect(stalled.Message).To(gomega.ContainSubstring("not found in descriptor"))
		}, timeout, interval).Should(gomega.Succeed())
	})

	It("should not report Stalled when fetching an artifact manifest fails", func() {
		ctx := context.Background()

		const fetchFailsOcmName = "fetch-fails.konfidence.cloud.example.vector-0.3.0"

		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).Return(sampleService1VectorDescriptor(), nil).AnyTimes()
		var attempts atomic.Int32
		ocmAdapterMock.EXPECT().GetArtifactManifestByReference(gomock.Any(), gomock.Any()).
			DoAndReturn(func(context.Context, compref.Ref) (ArtifactManifest, error) {
				attempts.Add(1)
				return ArtifactManifest{}, errors.New("registry unavailable")
			}).MinTimes(2)

		gomega.Expect(k8sClient.Create(ctx, &konfidence.VectorDeployment{
			TypeMeta:   metav1.TypeMeta{Kind: "VectorDeployment", APIVersion: "konfidence.cloud/v1alpha1"},
			ObjectMeta: metav1.ObjectMeta{Name: fetchFailsOcmName, Namespace: testNamespace},
			Spec:       konfidence.VectorDeploymentSpec{Vector: vectorReference},
		})).To(gomega.Succeed())

		actual := &konfidence.VectorDeployment{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: fetchFailsOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			g.Expect(meta.IsStatusConditionTrue(actual.Status.Conditions, konfidence.VectorDownloadedCondition)).To(gomega.BeTrue())
		}, timeout, interval).Should(gomega.Succeed())
		gomega.Eventually(attempts.Load, timeout, interval).Should(gomega.BeNumerically(">=", 2))
		gomega.Consistently(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: fetchFailsOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			g.Expect(meta.IsStatusConditionTrue(actual.Status.Conditions, konfidence.StalledCondition)).To(gomega.BeFalse())

			deployments := &konfidence.ArtifactDeploymentList{}
			g.Expect(k8sClient.List(ctx, deployments, client.InNamespace(testNamespace))).To(gomega.Succeed())
			g.Expect(deployments.Items).To(gomega.BeEmpty())
		}, 200*time.Millisecond, 20*time.Millisecond).Should(gomega.Succeed())
	})

	It("should surface a stalled ArtifactDeployment on the parent VectorDeployment", func() {
		ctx := context.Background()

		const stalledOcmName = "stalled.konfidence.cloud.example.vector-0.3.0"

		vectorDescriptor := sampleService1VectorDescriptor()
		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).Return(vectorDescriptor, nil).AnyTimes()
		ocmAdapterMock.EXPECT().GetArtifactManifestByReference(gomock.Any(), gomock.Any()).
			Return(sampleArtifactManifest(), nil).MinTimes(1)

		vectorDeployment := &konfidence.VectorDeployment{
			TypeMeta:   metav1.TypeMeta{Kind: "VectorDeployment", APIVersion: "konfidence.cloud/v1alpha1"},
			ObjectMeta: metav1.ObjectMeta{Name: stalledOcmName, Namespace: testNamespace},
			Spec:       konfidence.VectorDeploymentSpec{Vector: vectorReference},
		}
		gomega.Expect(k8sClient.Create(ctx, vectorDeployment)).To(gomega.Succeed())

		// Checking False first catches a controller that only writes Stalled when blocked.
		By("Verifying the parent reports Stalled=False before anything blocks")
		actual := &konfidence.VectorDeployment{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: stalledOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			condition := meta.FindStatusCondition(actual.Status.Conditions, konfidence.StalledCondition)
			g.Expect(condition).ToNot(gomega.BeNil(), "Stalled must be written on every reconcile, not only when blocked")
			g.Expect(condition.Status).To(gomega.Equal(metav1.ConditionFalse))
		}, timeout, interval).Should(gomega.Succeed())

		By("Waiting for the ArtifactDeployment to be created")
		artifactDeploymentList := &konfidence.ArtifactDeploymentList{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.List(ctx, artifactDeploymentList, client.InNamespace(testNamespace))).To(gomega.Succeed())
			g.Expect(artifactDeploymentList.Items).To(gomega.HaveLen(1))
		}, timeout, interval).Should(gomega.Succeed())
		artifactDeploymentName := artifactDeploymentList.Items[0].Name

		By("Marking the ArtifactDeployment as stalled, as a deployer would")
		artifactDeployment := &konfidence.ArtifactDeployment{}
		gomega.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: artifactDeploymentName, Namespace: testNamespace}, artifactDeployment)).To(gomega.Succeed())
		meta.SetStatusCondition(&artifactDeployment.Status.Conditions, metav1.Condition{
			Type:               konfidence.StalledCondition,
			Status:             metav1.ConditionTrue,
			Reason:             konfidence.ArtifactDeploymentStalledReasonManifestMissing,
			Message:            "no konfidence manifest in artifact",
			ObservedGeneration: artifactDeployment.Generation,
		})
		gomega.Expect(k8sClient.Status().Update(ctx, artifactDeployment)).To(gomega.Succeed())

		// A status-only update, so this also covers the Owns watch.
		By("Verifying the parent goes Stalled=True naming the stalled ArtifactDeployment")
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: stalledOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			condition := meta.FindStatusCondition(actual.Status.Conditions, konfidence.StalledCondition)
			g.Expect(condition).ToNot(gomega.BeNil())
			g.Expect(condition.Status).To(gomega.Equal(metav1.ConditionTrue))
			g.Expect(condition.Reason).To(gomega.Equal(konfidence.VectorDeploymentStalledReasonArtifactDeploymentStalled))
			g.Expect(condition.Message).To(gomega.ContainSubstring(artifactDeploymentName))
			g.Expect(condition.Message).To(gomega.ContainSubstring(konfidence.ArtifactDeploymentStalledReasonManifestMissing))
		}, timeout, interval).Should(gomega.Succeed())

		// The new message proves a reconcile ran.
		By("Verifying the stall holds across reconciles")
		gomega.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: artifactDeploymentName, Namespace: testNamespace}, artifactDeployment)).To(gomega.Succeed())
		meta.SetStatusCondition(&artifactDeployment.Status.Conditions, metav1.Condition{
			Type:               konfidence.StalledCondition,
			Status:             metav1.ConditionTrue,
			Reason:             konfidence.ArtifactDeploymentStalledReasonManifestMissing,
			Message:            "konfidence manifest still missing",
			ObservedGeneration: artifactDeployment.Generation,
		})
		gomega.Expect(k8sClient.Status().Update(ctx, artifactDeployment)).To(gomega.Succeed())
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: stalledOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			stalledCondition := meta.FindStatusCondition(actual.Status.Conditions, konfidence.StalledCondition)
			g.Expect(stalledCondition).ToNot(gomega.BeNil())
			g.Expect(stalledCondition.Status).To(gomega.Equal(metav1.ConditionTrue))
			g.Expect(stalledCondition.Message).To(gomega.ContainSubstring("konfidence manifest still missing"))
		}, timeout, interval).Should(gomega.Succeed())

		By("Marking the ArtifactDeployment as successfully reconciled")
		gomega.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: artifactDeploymentName, Namespace: testNamespace}, artifactDeployment)).To(gomega.Succeed())
		meta.SetStatusCondition(&artifactDeployment.Status.Conditions, metav1.Condition{
			Type:               konfidence.StalledCondition,
			Status:             metav1.ConditionFalse,
			Reason:             konfidence.StalledReasonNotStalled,
			Message:            "No blocking condition detected",
			ObservedGeneration: artifactDeployment.Generation,
		})
		meta.SetStatusCondition(&artifactDeployment.Status.Conditions, metav1.Condition{
			Type:               konfidence.ArtifactDeploymentReadyCondition,
			Status:             metav1.ConditionTrue,
			Reason:             konfidence.ArtifactDeploymentReadyCondition,
			Message:            "simulated by envtest",
			ObservedGeneration: artifactDeployment.Generation,
		})
		gomega.Expect(k8sClient.Status().Update(ctx, artifactDeployment)).To(gomega.Succeed())

		By("Simulating deployer reporting readiness on VectorData")
		vectorData := &konfidence.VectorData{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: stalledOcmName, Namespace: testNamespace}, vectorData)).To(gomega.Succeed())
			base := vectorData.DeepCopy()
			if vectorData.Status.DeployerReports == nil {
				vectorData.Status.DeployerReports = map[string]konfidence.DeployerReadinessStatus{}
			}
			for _, dt := range vectorData.Spec.ArtifactTypes {
				vectorData.Status.DeployerReports[string(dt)] = konfidence.DeployerReadinessStatus{
					Ready: true, Reason: "Deployed", LastTransitionTime: metav1.Now(),
				}
			}
			g.Expect(k8sClient.Status().Patch(ctx, vectorData, client.MergeFrom(base))).To(gomega.Succeed())
		}, timeout, interval).Should(gomega.Succeed())

		By("Verifying the parent recovers and becomes ready once the ArtifactDeployment succeeds")
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: stalledOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			stalledCondition := meta.FindStatusCondition(actual.Status.Conditions, konfidence.StalledCondition)
			g.Expect(stalledCondition).ToNot(gomega.BeNil())
			g.Expect(stalledCondition.Status).To(gomega.Equal(metav1.ConditionFalse))
			g.Expect(meta.IsStatusConditionTrue(actual.Status.Conditions, konfidence.VectorReadyCondition)).To(gomega.BeTrue())
		}, timeout, interval).Should(gomega.Succeed())

		By("Stalling the ArtifactDeployment again after the vector recovered")
		gomega.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: artifactDeploymentName, Namespace: testNamespace}, artifactDeployment)).To(gomega.Succeed())
		meta.SetStatusCondition(&artifactDeployment.Status.Conditions, metav1.Condition{
			Type:               konfidence.StalledCondition,
			Status:             metav1.ConditionTrue,
			Reason:             konfidence.ArtifactDeploymentStalledReasonNoReadyDeploymentTarget,
			Message:            "no Ready DeploymentTarget",
			ObservedGeneration: artifactDeployment.Generation,
		})
		gomega.Expect(k8sClient.Status().Update(ctx, artifactDeployment)).To(gomega.Succeed())

		By("Verifying the parent goes Stalled=True again with the new reason")
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: stalledOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			stalledCondition := meta.FindStatusCondition(actual.Status.Conditions, konfidence.StalledCondition)
			g.Expect(stalledCondition).ToNot(gomega.BeNil())
			g.Expect(stalledCondition.Status).To(gomega.Equal(metav1.ConditionTrue))
			g.Expect(stalledCondition.Message).To(gomega.ContainSubstring(konfidence.ArtifactDeploymentStalledReasonNoReadyDeploymentTarget))
		}, timeout, interval).Should(gomega.Succeed())
	})

	It("should report which step Ready is waiting on", func() {
		ctx := context.Background()

		const readyOcmName = "ready.konfidence.cloud.example.vector-0.3.0"

		vectorDescriptor := sampleService1VectorDescriptor()
		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).Return(vectorDescriptor, nil).AnyTimes()
		manifestStarted := make(chan struct{}, 1)
		releaseManifest := make(chan struct{})
		ocmAdapterMock.EXPECT().GetArtifactManifestByReference(gomock.Any(), gomock.Any()).
			DoAndReturn(func(ctx context.Context, _ compref.Ref) (ArtifactManifest, error) {
				select {
				case manifestStarted <- struct{}{}:
				default:
				}

				select {
				case <-releaseManifest:
					return sampleArtifactManifest(), nil
				case <-ctx.Done():
					return ArtifactManifest{}, ctx.Err()
				}
			}).MinTimes(1)

		gomega.Expect(k8sClient.Create(ctx, &konfidence.VectorDeployment{
			Kind: "VectorDeployment", APIVersion: "konfidence.cloud/v1alpha1",
			Name: readyOcmName, Namespace: testNamespace,
			Spec: konfidence.VectorDeploymentSpec{Vector: vectorReference},
		})).To(gomega.Succeed())

		actual := &konfidence.VectorDeployment{}
		expectReadyWaitingOn := func(reason, message string) {
			gomega.Eventually(func(g gomega.Gomega) {
				g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: readyOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
				ready := meta.FindStatusCondition(actual.Status.Conditions, konfidence.VectorReadyCondition)
				g.Expect(ready).ToNot(gomega.BeNil())
				g.Expect(ready.Status).To(gomega.Equal(metav1.ConditionFalse))
				g.Expect(ready.Reason).To(gomega.Equal(reason))
				g.Expect(ready.Message).To(gomega.Equal(message))
			}, timeout, interval).Should(gomega.Succeed())
		}

		By("Verifying Ready=False waits on the artifact manifest download")
		gomega.Eventually(manifestStarted, timeout).Should(gomega.Receive())
		expectReadyWaitingOn(
			konfidence.VectorReadyReasonArtifactDeploymentsNotReady,
			"Waiting for download of artifactManifests",
		)
		close(releaseManifest)

		By("Marking the ArtifactDeployment as ready")
		artifactDeploymentList := &konfidence.ArtifactDeploymentList{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.List(ctx, artifactDeploymentList, client.InNamespace(testNamespace))).To(gomega.Succeed())
			g.Expect(artifactDeploymentList.Items).To(gomega.HaveLen(1))
		}, timeout, interval).Should(gomega.Succeed())
		expectReadyWaitingOn(
			konfidence.VectorReadyReasonArtifactDeploymentsNotReady,
			"Waiting for the ArtifactDeployments to be ready",
		)
		artifactDeployment := &konfidence.ArtifactDeployment{}
		gomega.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(&artifactDeploymentList.Items[0]), artifactDeployment)).To(gomega.Succeed())
		meta.SetStatusCondition(&artifactDeployment.Status.Conditions, metav1.Condition{
			Type:               konfidence.ArtifactDeploymentReadyCondition,
			Status:             metav1.ConditionTrue,
			Reason:             konfidence.ArtifactDeploymentReadyCondition,
			Message:            "simulated by envtest",
			ObservedGeneration: artifactDeployment.Generation,
		})
		gomega.Expect(k8sClient.Status().Update(ctx, artifactDeployment)).To(gomega.Succeed())

		By("Verifying Ready=False moves on to the VectorData")
		expectReadyWaitingOn(
			konfidence.VectorReadyReasonVectorDataNotReady,
			"Waiting for the VectorData to be materialized",
		)

		By("Simulating deployer reporting readiness on VectorData")
		vectorData := &konfidence.VectorData{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: readyOcmName, Namespace: testNamespace}, vectorData)).To(gomega.Succeed())
			base := vectorData.DeepCopy()
			if vectorData.Status.DeployerReports == nil {
				vectorData.Status.DeployerReports = map[string]konfidence.DeployerReadinessStatus{}
			}
			for _, dt := range vectorData.Spec.ArtifactTypes {
				vectorData.Status.DeployerReports[string(dt)] = konfidence.DeployerReadinessStatus{
					Ready: true, Reason: "Deployed", LastTransitionTime: metav1.Now(),
				}
			}
			g.Expect(k8sClient.Status().Patch(ctx, vectorData, client.MergeFrom(base))).To(gomega.Succeed())
		}, timeout, interval).Should(gomega.Succeed())

		By("Verifying Ready=True once every step is done")
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: readyOcmName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			g.Expect(meta.IsStatusConditionTrue(actual.Status.Conditions, konfidence.VectorReadyCondition)).To(gomega.BeTrue())
		}, timeout, interval).Should(gomega.Succeed())
	})

	It("should cancel a running manifest job when the VectorDeployment is deleted", func() {
		ctx := context.Background()

		const deploymentName = "cancel-running-manifest-job"

		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).
			Return(sampleService1VectorDescriptor(), nil).MinTimes(1)

		manifestStarted := make(chan struct{})
		manifestCanceled := make(chan struct{})
		ocmAdapterMock.EXPECT().GetArtifactManifestByReference(gomock.Any(), gomock.Any()).
			DoAndReturn(func(jobCtx context.Context, _ compref.Ref) (ArtifactManifest, error) {
				close(manifestStarted)
				<-jobCtx.Done()
				close(manifestCanceled)
				return ArtifactManifest{}, jobCtx.Err()
			}).Times(1)

		vectorDeployment := &konfidence.VectorDeployment{
			Kind: "VectorDeployment", APIVersion: "konfidence.cloud/v1alpha1",
			Name:      deploymentName,
			Namespace: testNamespace,
			Spec:      konfidence.VectorDeploymentSpec{Vector: vectorReference},
		}
		gomega.Expect(k8sClient.Create(ctx, vectorDeployment)).To(gomega.Succeed())
		gomega.Eventually(manifestStarted, timeout).Should(gomega.BeClosed())

		gomega.Expect(k8sClient.Delete(ctx, vectorDeployment)).To(gomega.Succeed())
		gomega.Eventually(manifestCanceled, timeout).Should(gomega.BeClosed())
		gomega.Eventually(func() int {
			return InflightJobCountForTest(reconciler)
		}, timeout, interval).Should(gomega.BeZero())

		gomega.Consistently(func(g gomega.Gomega) {
			deployments := &konfidence.ArtifactDeploymentList{}
			g.Expect(k8sClient.List(ctx, deployments, client.InNamespace(testNamespace))).To(gomega.Succeed())
			g.Expect(deployments.Items).To(gomega.BeEmpty())
		}, 200*time.Millisecond, 20*time.Millisecond).Should(gomega.Succeed())
	})

	It("should record each artifact type once even before deployments report results", func() {
		ctx := context.Background()
		const deploymentName = "mixed-artifact-types"
		const helmType konfidence.ArtifactType = "helm.konfidence.cloud"
		const kustomizeType konfidence.ArtifactType = "kustomize.konfidence.cloud"

		descriptor := VectorDescriptor{
			References: []compref.Ref{
				{Component: "github.com/example/app-a", Version: "1.0.0"},
				{Component: "github.com/example/app-b", Version: "1.0.0"},
				{Component: "github.com/example/app-c", Version: "1.0.0"},
				{Component: "github.com/example/app-d", Version: "1.0.0"},
			},
			DescriptorJSON: []byte(`{
				"meta":{"schemaVersion":"v2"},
				"component":{
					"name":"github.com/example/mixed-vector","version":"1.0.0","provider":"example",
					"resources":[],"sources":[],
					"componentReferences":[
						{"name":"app-a","version":"1.0.0","componentName":"github.com/example/app-a"},
						{"name":"app-b","version":"1.0.0","componentName":"github.com/example/app-b"},
						{"name":"app-c","version":"1.0.0","componentName":"github.com/example/app-c"},
						{"name":"app-d","version":"1.0.0","componentName":"github.com/example/app-d"}
					]
				}
			}`),
		}
		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).Return(descriptor, nil).MinTimes(1)
		ocmAdapterMock.EXPECT().GetArtifactManifestByReference(gomock.Any(), gomock.Any()).
			DoAndReturn(func(_ context.Context, ref compref.Ref) (ArtifactManifest, error) {
				if ref.Component == "github.com/example/app-a" || ref.Component == "github.com/example/app-c" {
					return ArtifactManifest{Type: kustomizeType, DescriptorJSON: testocm.EncodedDescriptor(ref.Component, ref.Version)}, nil
				}
				return ArtifactManifest{Type: helmType, DescriptorJSON: testocm.EncodedDescriptor(ref.Component, ref.Version)}, nil
			}).MinTimes(4)

		deployment := &konfidence.VectorDeployment{
			Kind: "VectorDeployment", APIVersion: "konfidence.cloud/v1alpha1",
			Name: deploymentName, Namespace: testNamespace,
			Spec: konfidence.VectorDeploymentSpec{Vector: vectorReference},
		}
		gomega.Expect(k8sClient.Create(ctx, deployment)).To(gomega.Succeed())

		gomega.Eventually(func(g gomega.Gomega) {
			actual := &konfidence.VectorDeployment{}
			g.Expect(k8sClient.Get(ctx, client.ObjectKeyFromObject(deployment), actual)).To(gomega.Succeed())
			g.Expect(actual.Status.ResultingArtifactDeployments).To(gomega.HaveLen(4))
			g.Expect(actual.Status.DeploymentResults).To(gomega.BeEmpty())
			g.Expect(actual.Status.ArtifactTypes).To(gomega.Equal([]konfidence.ArtifactType{helmType, kustomizeType}))
		}, timeout, interval).Should(gomega.Succeed())
	})

	It("should progress without a manifest job when the vector has no artifacts", func() {
		ctx := context.Background()

		const deploymentName = "empty-vector"

		descriptor := VectorDescriptor{
			DescriptorJSON: []byte(`{"meta":{"schemaVersion":"v2"},"component":{"name":"github.com/example/empty-vector",` +
				`"version":"1.0.0","provider":"example","resources":[],"sources":[],"componentReferences":[]}}`),
		}
		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).Return(descriptor, nil).MinTimes(1)

		vectorDeployment := &konfidence.VectorDeployment{
			Kind: "VectorDeployment", APIVersion: "konfidence.cloud/v1alpha1",
			Name:      deploymentName,
			Namespace: testNamespace,
			Spec:      konfidence.VectorDeploymentSpec{Vector: vectorReference},
		}
		gomega.Expect(k8sClient.Create(ctx, vectorDeployment)).To(gomega.Succeed())

		gomega.Eventually(func(g gomega.Gomega) {
			actual := &konfidence.VectorDeployment{}
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: deploymentName, Namespace: testNamespace}, actual)).To(gomega.Succeed())
			g.Expect(actual.Status.ResultingArtifactDeployments).To(gomega.BeEmpty())
			g.Expect(actual.Status.ArtifactTypes).To(gomega.BeEmpty())
			g.Expect(meta.IsStatusConditionTrue(actual.Status.Conditions, konfidence.ArtifactDeploymentsCreatedCondition)).To(gomega.BeTrue())

			vectorData := &konfidence.VectorData{}
			g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: deploymentName, Namespace: testNamespace}, vectorData)).To(gomega.Succeed())
		}, timeout, interval).Should(gomega.Succeed())

		gomega.Expect(InflightJobCountForTest(reconciler)).To(gomega.BeZero())
	})

	It("should stall without processing a vector containing duplicate artifacts", func() {
		ctx := context.Background()

		const deploymentName = "duplicate-artifact-vector"
		const componentName = "github.com/konfidence-project/sample-service"

		descriptor := VectorDescriptor{
			References: []compref.Ref{
				{
					Component: componentName,
					Version:   "1.0.0",
				},
				{
					Component: componentName,
					Version:   "2.0.0",
				},
			},
			DescriptorJSON: []byte(`{
				"meta":{"schemaVersion":"v2"},
				"component":{
					"name":"github.com/konfidence-project/sample-vector",
					"version":"0.3.0",
					"provider":"konfidence-project",
					"resources":[],
					"sources":[],
					"componentReferences":[
						{
							"name":"sample-service-v1",
							"version":"1.0.0",
							"componentName":"github.com/konfidence-project/sample-service"
						},
						{
							"name":"sample-service-v2",
							"version":"2.0.0",
							"componentName":"github.com/konfidence-project/sample-service"
						}
					]
				}
			}`),
		}

		ocmAdapterMock.EXPECT().GetVectorDescriptor(gomock.Any(), gomock.Any()).Return(descriptor, nil).Times(1)

		// No GetArtifactManifestByReference expectation is registered. Any call
		// would fail this test through gomock.

		vectorDeployment := &konfidence.VectorDeployment{
			Kind:       "VectorDeployment",
			APIVersion: "konfidence.cloud/v1alpha1",
			Name:       deploymentName,
			Namespace:  testNamespace,
			Spec: konfidence.VectorDeploymentSpec{
				Vector: vectorReference,
			},
		}
		gomega.Expect(k8sClient.Create(ctx, vectorDeployment)).To(gomega.Succeed())

		actual := &konfidence.VectorDeployment{}
		gomega.Eventually(func(g gomega.Gomega) {
			g.Expect(k8sClient.Get(ctx,
				types.NamespacedName{
					Name:      deploymentName,
					Namespace: testNamespace,
				},
				actual,
			)).To(gomega.Succeed())

			stalled := meta.FindStatusCondition(actual.Status.Conditions, konfidence.StalledCondition)
			g.Expect(stalled).NotTo(gomega.BeNil())
			g.Expect(stalled.Status).To(gomega.Equal(metav1.ConditionTrue))
			g.Expect(stalled.Reason).To(gomega.Equal(konfidence.VectorDeploymentStalledReasonDuplicateArtifact))
			g.Expect(stalled.Message).To(gomega.ContainSubstring(componentName))

			g.Expect(meta.FindStatusCondition(actual.Status.Conditions, konfidence.VectorDownloadedCondition)).To(gomega.BeNil())
			g.Expect(actual.Status.ResolvedVectorOcm).To(gomega.BeEmpty())
		}, timeout, interval).Should(gomega.Succeed())

		gomega.Consistently(func(g gomega.Gomega) {
			deployments := &konfidence.ArtifactDeploymentList{}
			g.Expect(k8sClient.List(ctx, deployments, client.InNamespace(testNamespace))).To(gomega.Succeed())
			g.Expect(deployments.Items).To(gomega.BeEmpty())

			vectorData := &konfidence.VectorData{}
			err := k8sClient.Get(
				ctx,
				types.NamespacedName{
					Name:      deploymentName,
					Namespace: testNamespace,
				},
				vectorData,
			)
			g.Expect(apierrors.IsNotFound(err)).To(gomega.BeTrue())
		}, 200*time.Millisecond, 20*time.Millisecond).Should(gomega.Succeed())
	})
})

func sampleService1VectorDescriptor() VectorDescriptor {
	return VectorDescriptor{
		References: []compref.Ref{
			{
				Repository: &ociv1.Repository{
					BaseUrl: "https://registry.kdenv.lab",
					SubPath: "sample-project",
				},
				Component: "github.com/konfidence-project/sample-service-1",
				Version:   "0.0.1",
			},
		},
		DescriptorJSON: []byte(`{"meta":{"schemaVersion":"v2"},"component":{"name":"github.com/konfidence-project/sample-vector",` +
			`"version":"0.3.0","creationTime":"2025-09-22T06:32:45Z","repositoryContexts":null,"provider":"konfidence-project",` +
			`"resources":[],"sources":[],"componentReferences":[{"name":"sample-service-1","version":"0.0.1",` +
			`"componentName":"github.com/konfidence-project/sample-service-1",` +
			`"digest":{"hashAlgorithm":"","normalisationAlgorithm":"","value":""}}]}}`),
	}
}
