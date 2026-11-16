package controller_test

import (
	"context"
	"time"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/konfidence-project/konfidence/internal/stage/internal/controller"
	pkgctrl "github.com/konfidence-project/konfidence/pkg/controller"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

var _ = Describe("StageVersion Controller", Ordered, func() {
	var (
		k8sClient client.Client
		cancel    context.CancelFunc
	)

	BeforeAll(func() {
		k8sClient, cancel = StartTestManagerWithReconciler(func(mgr ctrl.Manager) error {
			return (&controller.StageVersionReconciler{
				Client:   mgr.GetClient(),
				Scheme:   mgr.GetScheme(),
				Recorder: mgr.GetEventRecorder(controller.StageVersionControllerName),
			}).SetupWithManager(mgr, pkgctrl.NamespaceExclusions{})
		},
		)
	})

	AfterAll(func() {
		cancel()
	})

	const (
		StageDev        = "stage-dev"
		StageVersionDev = "stage-version-dev"
		Namespace       = "default"
		Vector001       = "https://registry.kdenv.lab/ocm/vector//example.konfidence.cloud/example/vector:0.0.1"
		VectorName001   = "example.konfidence.cloud.example.vector-0.0.1"
		timeout         = time.Second * 10
		interval        = time.Millisecond * 250
	)

	BeforeEach(func() {
		controller.CleanupResources(k8sClient)
	})

	AfterEach(func() {
		controller.CleanupResources(k8sClient)
	})

	Context("When reconciling a stageVersion", func() {
		It("should successfully reconcile the stageVersion", func() {
			ctx := context.Background()
			controller.CreateStageVersion(ctx, k8sClient, StageDev, StageVersionDev, Namespace, Vector001, VectorName001)

			// check that the stageVersion has been created and has valid properties
			stageVersion := &konfidence.StageVersion{}
			stageVersionLookupKey := types.NamespacedName{Name: StageVersionDev, Namespace: Namespace}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, stageVersionLookupKey, stageVersion)).To(Succeed())
				g.Expect(stageVersion.Name).To(Equal(StageVersionDev))
				g.Expect(stageVersion.Status.Conditions).To(HaveLen(1))
				g.Expect(meta.IsStatusConditionTrue(stageVersion.Status.Conditions, konfidence.VectorDeploymentCreatedCondition)).To(BeTrue())
				g.Expect(stageVersion.Status.VectorDeploymentRef).To(Equal(&konfidence.LocalObjectReference{Name: StageVersionDev}))
			}, timeout, interval).Should(Succeed())

			// check that the vectorDeployment has been created and has valid properties
			vectorDeployment := &konfidence.VectorDeployment{}
			vectorDeploymentLookupKey := types.NamespacedName{Name: StageVersionDev, Namespace: Namespace}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, vectorDeploymentLookupKey, vectorDeployment)).To(Succeed())
				g.Expect(vectorDeployment.Spec.Vector).To(Equal(stageVersion.Spec.Vector))
				g.Expect(vectorDeployment.Labels[pkgctrl.StageVersionNameLabel]).To(Equal(StageVersionDev))
				g.Expect(vectorDeployment.GetOwnerReferences()).To(HaveLen(1))
				g.Expect(controller.HasOwnerReference(vectorDeployment.GetOwnerReferences(), metav1.OwnerReference{
					Kind: konfidence.StageVersionKind,
					Name: StageVersionDev,
				})).To(BeTrue())
				g.Expect(vectorDeployment.Spec.Vector).To(Equal(Vector001))
			}, timeout, interval).Should(Succeed())

			// mark vectorDeployment as ready
			vectorDeployment.Labels = map[string]string{"custom-label": "preserved"}
			Expect(k8sClient.Update(ctx, vectorDeployment)).To(Succeed())
			Expect(k8sClient.Get(ctx, stageVersionLookupKey, stageVersion)).To(Succeed())
			stageVersion.Annotations = map[string]string{"test.konfidence.cloud/reconcile": "labels"}
			Expect(k8sClient.Update(ctx, stageVersion)).To(Succeed())
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, vectorDeploymentLookupKey, vectorDeployment)).To(Succeed())
				g.Expect(vectorDeployment.Labels).To(HaveKeyWithValue(pkgctrl.StageVersionNameLabel, StageVersionDev))
				g.Expect(vectorDeployment.Labels).To(HaveKeyWithValue("custom-label", "preserved"))
			}, timeout, interval).Should(Succeed())

			meta.SetStatusCondition(&vectorDeployment.Status.Conditions, metav1.Condition{
				Type:               konfidence.VectorReadyCondition,
				Status:             metav1.ConditionTrue,
				Reason:             konfidence.VectorReadyCondition,
				Message:            "Vector deployment is ready",
				ObservedGeneration: vectorDeployment.Generation,
				LastTransitionTime: metav1.Now(),
			})

			Expect(k8sClient.Status().Update(ctx, vectorDeployment)).To(Succeed())

			// check that the vectorMigration has been created and has valid properties
			vectorMigration := &konfidence.VectorMigration{}
			vectorMigrationLookupKey := types.NamespacedName{Name: StageVersionDev, Namespace: Namespace}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, vectorMigrationLookupKey, vectorMigration)).To(Succeed())
				g.Expect(vectorMigration.GetOwnerReferences()).To(HaveLen(1))
				g.Expect(controller.HasOwnerReference(vectorMigration.GetOwnerReferences(), metav1.OwnerReference{
					Kind: konfidence.StageVersionKind,
					Name: StageVersionDev,
				})).To(BeTrue())
				g.Expect(vectorMigration.Spec.Vector).To(Equal(Vector001))
				g.Expect(vectorMigration.Spec.StageVersion).To(Equal(StageVersionDev))
			}, timeout, interval).Should(Succeed())

			// check that the stageVersion has status vectorMigrationCreated
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, stageVersionLookupKey, stageVersion)).To(Succeed())
				g.Expect(stageVersion.Name).To(Equal(StageVersionDev))
				g.Expect(stageVersion.Status.Conditions).To(HaveLen(2))
				g.Expect(meta.IsStatusConditionTrue(stageVersion.Status.Conditions, konfidence.VectorMigrationCreatedCondition)).To(BeTrue())
			}, timeout, interval).Should(Succeed())

			// mark vectorMigration as successful
			meta.SetStatusCondition(&vectorMigration.Status.Conditions, metav1.Condition{
				Type:               konfidence.VectorMigrationSucceeded,
				Status:             metav1.ConditionTrue,
				Reason:             konfidence.VectorMigrationSucceeded,
				Message:            "VectorMigration succeeded",
				ObservedGeneration: vectorMigration.Generation,
				LastTransitionTime: metav1.Now()})

			Expect(k8sClient.Status().Update(ctx, vectorMigration)).To(Succeed())

			// check that the vectorActivation has been created and has valid properties
			vectorActivation := &konfidence.VectorActivation{}
			vectorActivationLookupKey := types.NamespacedName{Name: StageVersionDev, Namespace: Namespace}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, vectorActivationLookupKey, vectorActivation)).To(Succeed())
				g.Expect(vectorActivation.Spec.Stage).To(Equal(StageDev))
				g.Expect(vectorActivation.Spec.StageVersion).To(Equal(StageVersionDev))
				g.Expect(vectorActivation.Spec.Vector).To(Equal(Vector001))
				g.Expect(vectorActivation.Spec.VectorDeployment).To(Equal(StageVersionDev))
				g.Expect(vectorActivation.GetOwnerReferences()).To(HaveLen(1))
				g.Expect(controller.HasOwnerReference(vectorActivation.GetOwnerReferences(), metav1.OwnerReference{
					Kind: konfidence.StageVersionKind,
					Name: StageVersionDev,
				})).To(BeTrue())
			}, timeout, interval).Should(Succeed())

			// Activation creation and the StageVersion status patch are separate writes.
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, stageVersionLookupKey, stageVersion)).To(Succeed())
				g.Expect(meta.IsStatusConditionTrue(stageVersion.Status.Conditions, konfidence.VectorMigratedCondition)).To(BeTrue())
				g.Expect(meta.IsStatusConditionTrue(stageVersion.Status.Conditions, konfidence.VectorActivationCreatedCondition)).To(BeTrue())
			}, timeout, interval).Should(Succeed())

			// activation creation alone must not make the StageVersion ready
			Consistently(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, stageVersionLookupKey, stageVersion)).To(Succeed())
				g.Expect(meta.IsStatusConditionTrue(stageVersion.Status.Conditions, konfidence.StageVersionReady)).To(BeFalse())
			}, time.Second, interval).Should(Succeed())

			meta.SetStatusCondition(&vectorActivation.Status.Conditions, metav1.Condition{
				Type:               konfidence.ActivationSucceeded,
				Status:             metav1.ConditionTrue,
				Reason:             konfidence.ActivationSucceeded,
				Message:            "Vector activation succeeded",
				ObservedGeneration: vectorActivation.Generation,
				LastTransitionTime: metav1.Now(),
			})
			Expect(k8sClient.Status().Update(ctx, vectorActivation)).To(Succeed())

			// check that the stageVersion is ready only after activation succeeded
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, stageVersionLookupKey, stageVersion)).To(Succeed())
				g.Expect(stageVersion.Name).To(Equal(StageVersionDev))
				g.Expect(stageVersion.Status.Conditions).To(HaveLen(5))
				g.Expect(meta.IsStatusConditionTrue(stageVersion.Status.Conditions, konfidence.VectorMigratedCondition)).To(BeTrue())
				g.Expect(meta.IsStatusConditionTrue(stageVersion.Status.Conditions, konfidence.VectorActivationCreatedCondition)).To(BeTrue())
				g.Expect(meta.IsStatusConditionTrue(stageVersion.Status.Conditions, konfidence.StageVersionReady)).To(BeTrue())
			}, timeout, interval).Should(Succeed())
		})

		It("should not create the vectorMigration while the vectorDeployment is only deployed but not ready", func() {
			ctx := context.Background()
			controller.CreateStageVersion(ctx, k8sClient, StageDev, StageVersionDev, Namespace, Vector001, VectorName001)

			vectorDeployment := &konfidence.VectorDeployment{}
			vectorDeploymentLookupKey := types.NamespacedName{Name: StageVersionDev, Namespace: Namespace}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, vectorDeploymentLookupKey, vectorDeployment)).To(Succeed())
			}, timeout, interval).Should(Succeed())

			// mark vectorDeployment as deployed only
			meta.SetStatusCondition(&vectorDeployment.Status.Conditions, metav1.Condition{
				Type:               konfidence.VectorDeployedCondition,
				Status:             metav1.ConditionTrue,
				Reason:             konfidence.VectorDeployedCondition,
				Message:            "Vector has been successfully deployed",
				ObservedGeneration: vectorDeployment.Generation,
				LastTransitionTime: metav1.Now(),
			})
			Expect(k8sClient.Status().Update(ctx, vectorDeployment)).To(Succeed())

			// the vectorMigration must not be created until VectorReady is set
			vectorMigrationLookupKey := types.NamespacedName{Name: StageVersionDev, Namespace: Namespace}
			Consistently(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, vectorMigrationLookupKey, &konfidence.VectorMigration{})).ToNot(Succeed())
			}, time.Second*2, interval).Should(Succeed())
		})
	})

	Context("When a stageVersion carries credentials", func() {
		const (
			credSVVector = "https://registry.example/ocm//example/app:2.0.0"
			credSVStage  = "cred-sv-stage"
			credSVName   = "cred-sv"
			credSVLabel  = "cred-sv-ref"
		)

		It("copies credentials, verifyVector, and verifyArtifacts to the VectorDeployment", func() {
			ctx := context.Background()

			stageVersion := &konfidence.StageVersion{
				ObjectMeta: metav1.ObjectMeta{
					Name:      credSVName,
					Namespace: Namespace,
					Labels: map[string]string{
						pkgctrl.StageNameLabel:       credSVStage,
						pkgctrl.VectorReferenceLabel: credSVLabel,
					},
				},
				Spec: konfidence.StageVersionSpec{
					Vector:          credSVVector,
					StageGeneration: 1,
					StageRef:        &konfidence.StageReference{Name: credSVStage},
					Credentials: &konfidence.Credentials{
						OCM: &konfidence.OCMCredentials{
							Refs: []konfidence.CredentialRef{{Name: "sv-ocm-secret"}},
						},
					},
					VerifyVector: &konfidence.Verify{
						Signatures: []konfidence.Signature{{Name: "sv-vector-sig"}},
					},
					VerifyArtifacts: &konfidence.Verify{
						Signatures: []konfidence.Signature{{Name: "sv-artifact-sig"}},
					},
				},
			}
			Expect(k8sClient.Create(ctx, stageVersion)).To(Succeed())

			vdKey := types.NamespacedName{Name: credSVName, Namespace: Namespace}
			Eventually(func(g Gomega) {
				vd := &konfidence.VectorDeployment{}
				g.Expect(k8sClient.Get(ctx, vdKey, vd)).To(Succeed())
				g.Expect(vd.Spec.Vector).To(Equal(credSVVector))
				g.Expect(vd.Spec.Credentials).NotTo(BeNil())
				g.Expect(vd.Spec.Credentials.OCM).NotTo(BeNil())
				g.Expect(vd.Spec.Credentials.OCM.Refs).To(ConsistOf(konfidence.CredentialRef{Name: "sv-ocm-secret"}))
				g.Expect(vd.Spec.VerifyVector).NotTo(BeNil())
				g.Expect(vd.Spec.VerifyVector.Signatures).To(ConsistOf(konfidence.Signature{Name: "sv-vector-sig"}))
				g.Expect(vd.Spec.VerifyArtifacts).NotTo(BeNil())
				g.Expect(vd.Spec.VerifyArtifacts.Signatures).To(ConsistOf(konfidence.Signature{Name: "sv-artifact-sig"}))
			}, timeout, interval).Should(Succeed())
		})
	})
})
