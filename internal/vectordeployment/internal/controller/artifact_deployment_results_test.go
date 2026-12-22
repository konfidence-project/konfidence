package controller

import (
	"context"

	"github.com/go-logr/logr"
	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	pkgctrl "github.com/konfidence-project/konfidence/pkg/controller"
	"github.com/konfidence-project/konfidence/pkg/observability"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/prometheus/client_golang/prometheus"
	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"k8s.io/client-go/tools/events"
	"ocm.software/open-component-model/bindings/go/oci/compref"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
)

var _ = Describe("Deployment results of ArtifactDeployments", func() {
	const namespace = "default"

	var (
		scheme   *runtime.Scheme
		metrics  *observability.Metrics
		vd       *konfidence.VectorDeployment
		artifact resolvedArtifactManifest
		result   konfidence.DeploymentResult
	)

	BeforeEach(func() {
		scheme = runtime.NewScheme()
		Expect(corev1.AddToScheme(scheme)).To(Succeed())
		Expect(konfidence.AddToScheme(scheme)).To(Succeed())

		var err error
		metrics, err = observability.New(prometheus.NewPedanticRegistry())
		Expect(err).NotTo(HaveOccurred())

		vd = &konfidence.VectorDeployment{
			Name:      "vector",
			Namespace: namespace,
			UID:       types.UID("vector-uid"),
		}

		artifact = resolvedArtifactManifest{
			Reference: compref.Ref{
				Component: "example.com/artifact",
				Version:   "1.0.0",
			},
			Manifest: ArtifactManifest{
				Type:       konfidence.MustArtifactType("artifact.example.test"),
				AllowReuse: true,
			},
		}

		result = konfidence.DeploymentResult{
			Name: "web",
			Type: "test",
			Spec: runtime.RawExtension{Raw: []byte(`{"port":8080}`)},
		}
	})

	// existingDeployment returns the ArtifactDeployment the reconciler would create for artifact, with the given
	// results and conditions already reported by a deployer.
	existingDeployment := func(results []konfidence.DeploymentResult, conditions ...metav1.Condition) *konfidence.ArtifactDeployment {
		name, hash, err := ConstructArtifactDeploymentName(artifact.Reference.Component, artifact.Reference.Version, nil, 0)
		Expect(err).NotTo(HaveOccurred())

		ad := (&VectorDeploymentReconciler{}).
			constructArtifactDeployment(artifact.Reference, artifact.Manifest, vd, name, hash, nil, "test")
		ad.Status.DeploymentResults = results
		for _, c := range conditions {
			meta.SetStatusCondition(&ad.Status.Conditions, c)
		}
		return ad
	}

	newReconciler := func(objects ...runtime.Object) *VectorDeploymentReconciler {
		allObjects := append([]runtime.Object{&corev1.Namespace{
			Name:   namespace,
			Labels: map[string]string{pkgctrl.LandscapeNameLabel: "test"},
		}}, objects...)

		return &VectorDeploymentReconciler{
			Client:   fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(allObjects...).Build(),
			Scheme:   scheme,
			Recorder: events.NewFakeRecorder(20),
			Metrics:  metrics,
		}
	}

	condition := func(conditionType string, status metav1.ConditionStatus) metav1.Condition {
		return metav1.Condition{Type: conditionType, Status: status, Reason: "Test", LastTransitionTime: metav1.Now()}
	}

	It("copies the results of a deployment that is still reconciling", func() {
		r := newReconciler(existingDeployment([]konfidence.DeploymentResult{result},
			condition(konfidence.ArtifactDeploymentReconcilingCondition, metav1.ConditionTrue),
			condition(konfidence.ArtifactDeploymentReadyCondition, metav1.ConditionFalse),
		))

		ready, err := r.handleArtifactDeployments(context.Background(), []resolvedArtifactManifest{artifact}, vd, logr.Discard())
		Expect(err).NotTo(HaveOccurred())
		Expect(ready).To(BeFalse())
		Expect(vd.Status.DeploymentResults).To(HaveKeyWithValue(artifact.Reference.Component, ConsistOf(result)))
	})

	It("copies the results of a ready deployment that reports only spec conditions", func() {
		r := newReconciler(existingDeployment([]konfidence.DeploymentResult{result},
			condition(konfidence.ArtifactDeploymentReadyCondition, metav1.ConditionTrue),
		))

		ready, err := r.handleArtifactDeployments(context.Background(), []resolvedArtifactManifest{artifact}, vd, logr.Discard())
		Expect(err).NotTo(HaveOccurred())
		Expect(ready).To(BeTrue())
		Expect(vd.Status.DeploymentResults).To(HaveKeyWithValue(artifact.Reference.Component, ConsistOf(result)))
	})

	It("keeps the results of a stalled deployment", func() {
		r := newReconciler(existingDeployment([]konfidence.DeploymentResult{result},
			condition(konfidence.StalledCondition, metav1.ConditionTrue),
			condition(konfidence.ArtifactDeploymentReadyCondition, metav1.ConditionFalse),
		))

		ready, err := r.handleArtifactDeployments(context.Background(), []resolvedArtifactManifest{artifact}, vd, logr.Discard())
		Expect(err).NotTo(HaveOccurred())
		Expect(ready).To(BeFalse())
		Expect(vd.Status.DeploymentResults).To(HaveKeyWithValue(artifact.Reference.Component, ConsistOf(result)))
	})

	It("drops the results once the deployer has withdrawn them", func() {
		vd.Status.DeploymentResults = map[string]konfidence.ComponentDeploymentResults{
			artifact.Reference.Component: {result},
		}
		r := newReconciler(existingDeployment(nil,
			condition(konfidence.ArtifactDeploymentReadyCondition, metav1.ConditionFalse),
		))

		ready, err := r.handleArtifactDeployments(context.Background(), []resolvedArtifactManifest{artifact}, vd, logr.Discard())
		Expect(err).NotTo(HaveOccurred())
		Expect(ready).To(BeFalse())
		Expect(vd.Status.DeploymentResults).To(BeNil())
	})
})
