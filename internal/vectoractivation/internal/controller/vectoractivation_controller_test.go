package controller

import (
	"context"
	"fmt"
	"time"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	leaselock "github.com/konfidence-project/konfidence/internal/vectoractivation/internal/lock"
	"github.com/konfidence-project/konfidence/internal/vectoractivation/internal/usage"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	v1 "k8s.io/api/coordination/v1"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/controller/controllerutil"
)

const (
	StageName            = "stage-dev"
	StageVersionName     = "stage-version-12345"
	VectorActivationName = "activation-12345"
	Vector001            = "https://registry.kdenv.lab/ocm/vector//example.konfidence.cloud/example/vector:0.0.1"
	RegistrationName     = "registration-1"
	RegistrationType     = "registration-type-1"
	Namespace            = "default"
	VectorDeploymentName = "vector-deployment-1"
	timeout              = time.Second * 10
	interval             = time.Millisecond * 150
)

var _ = Describe("VectorActivation Controller", func() {
	BeforeEach(func() {
		ctx = context.Background()
	})

	AfterEach(func() {
		Delete[*konfidence.Stage](ctx, k8sClient, StageName, Namespace)
		Delete[*konfidence.StageVersion](ctx, k8sClient, StageVersionName, Namespace)
		Delete[*konfidence.VectorActivation](ctx, k8sClient, VectorActivationName, Namespace)
		DeleteAll[*v1.Lease, *v1.LeaseList](ctx, k8sClient, client.InNamespace(Namespace))
		DeleteAll[*konfidence.StageVersionUsage, *konfidence.StageVersionUsageList](ctx, k8sClient, client.InNamespace(Namespace))
		Delete[*konfidence.ActivationTaskRegistration](ctx, k8sClient, RegistrationName, Namespace)
		DeleteAll[*konfidence.ActivationTaskExecution, *konfidence.ActivationTaskExecutionList](ctx, k8sClient, client.InNamespace(Namespace))
	})

	Context("When reconciling a vector activation", func() {
		It("should delete activation usage during final cleanup", func() {
			stage := &konfidence.Stage{
				TypeMeta: metav1.TypeMeta{
					APIVersion: "konfidence.cloud/v1alpha1",
					Kind:       "Stage",
				},
				ObjectMeta: metav1.ObjectMeta{
					Name:      "cleanup-stage",
					Namespace: Namespace,
				},
			}
			vectorActivation := &konfidence.VectorActivation{
				TypeMeta: metav1.TypeMeta{
					APIVersion: "konfidence.cloud/v1alpha1",
					Kind:       "VectorActivation",
				},
				ObjectMeta: metav1.ObjectMeta{
					Name:      "cleanup-activation",
					Namespace: Namespace,
					UID:       "cleanup-activation-uid",
				},
				Spec: konfidence.VectorActivationSpec{
					Stage:        stage.Name,
					StageVersion: StageVersionName,
				},
				Status: konfidence.VectorActivationStatus{
					Conditions: []metav1.Condition{{
						Type:               konfidence.ActivationSucceeded,
						Status:             metav1.ConditionTrue,
						Reason:             konfidence.ActivationSucceeded,
						ObservedGeneration: 1,
						LastTransitionTime: metav1.Now(),
					}},
				},
			}

			activationUsage := &konfidence.StageVersionUsage{
				TypeMeta: metav1.TypeMeta{
					APIVersion: "konfidence.cloud/v1alpha1",
					Kind:       "StageVersionUsage",
				},
				ObjectMeta: metav1.ObjectMeta{
					Name:      fmt.Sprintf("%s-%s-activation", stage.Name, vectorActivation.Name),
					Namespace: Namespace,
					Labels: map[string]string{
						usage.ActivationStageVersionUsage: stage.Name,
					},
				},
				Spec: konfidence.StageVersionUsageSpec{
					Reason:          usage.StageVersionUsageActivationType,
					StageVersionRef: &konfidence.StageVersionReference{Name: StageVersionName},
				},
			}
			Create(ctx, k8sClient, activationUsage)

			reconciler := &VectorActivationReconciler{
				Client:       k8sClient,
				Scheme:       k8sManager.GetScheme(),
				ControllerID: ActivationControllerName,
				Recorder:     k8sManager.GetEventRecorder(ActivationControllerName),
			}

			_, err := reconciler.cleanupVectorActivation(ctx, ctrl.Request{NamespacedName: types.NamespacedName{
				Name:      vectorActivation.Name,
				Namespace: Namespace,
			}}, vectorActivation, stage)
			Expect(err).ToNot(HaveOccurred())

			activationUsageLabels := client.MatchingLabels{usage.ActivationStageVersionUsage: stage.Name}
			usageList := &konfidence.StageVersionUsageList{}
			Expect(k8sClient.List(ctx, usageList, client.InNamespace(Namespace), activationUsageLabels)).To(Succeed())
			Expect(usageList.Items).To(BeEmpty(), "expected final cleanup to delete activation usage")
		})

		It("should successfully reconcile the vector activation", func() {

			SetupResources()

			vectorActivation := CreateVectorActivation()

			// assert lease object
			Eventually(func(g Gomega) {
				leaseName := fmt.Sprintf("vectoractivation-%s-lock", StageName)
				lease := &v1.Lease{}
				g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: leaseName, Namespace: Namespace}, lease)).To(Succeed())
				g.Expect(lease).ToNot(BeNil(), "expected Lease to be created for VectorActivationName")
				g.Expect(lease.OwnerReferences).ToNot(BeEmpty(), "expected lease to have owner references")
				g.Expect(lease.OwnerReferences[0].Name).To(Equal(StageName))
				g.Expect(lease.Spec.HolderIdentity).ToNot(BeNil(), "expected lease holder identity to be set")
				g.Expect(*lease.Spec.HolderIdentity).To(Equal(fmt.Sprintf("%s-%s", ActivationControllerName, vectorActivation.UID)))
				g.Expect(lease.Namespace).To(Equal(Namespace))
			}, timeout, interval).Should(Succeed())

			// assert activation usage
			Eventually(func(g Gomega) {
				activationUsageLabels := client.MatchingLabels{usage.ActivationStageVersionUsage: StageName}
				usageList := List[*konfidence.StageVersionUsageList](
					ctx, k8sClient, &konfidence.StageVersionUsageList{}, client.InNamespace(Namespace), activationUsageLabels,
				)

				g.Expect(usageList.Items).To(HaveLen(1))
				activationUsage := &usageList.Items[0]

				g.Expect(activationUsage).ToNot(BeNil(), "expected ActivationUsage to be created for VectorActivationName")
				g.Expect(activationUsage.Name).To(ContainSubstring("activation-"))
				g.Expect(activationUsage.OwnerReferences[0].Kind).To(Equal(vectorActivation.Kind))
				g.Expect(activationUsage.OwnerReferences[0].UID).To(Equal(vectorActivation.UID))
				g.Expect(activationUsage.Namespace).To(Equal(Namespace))
			}, timeout, interval).Should(Succeed())

			// assert status is InProgress
			Eventually(func(g Gomega) {
				vectorActivation = Get(ctx, k8sClient, VectorActivationName, Namespace, &konfidence.VectorActivation{}, false)
				g.Expect(vectorActivation.Status.Conditions).ToNot(BeEmpty())
				latestCondition := vectorActivation.Status.Conditions[len(vectorActivation.Status.Conditions)-1]
				g.Expect(latestCondition.Type).To(Equal(konfidence.ActivationInProgress))
			}, timeout, interval).Should(Succeed())

			// assert activationExecutions are created
			Eventually(func(g Gomega) {
				executionList := &konfidence.ActivationTaskExecutionList{}
				g.Expect(k8sClient.List(ctx, executionList, client.InNamespace(Namespace))).To(Succeed())
				g.Expect(executionList.Items).ToNot(BeEmpty(), "expected ActivationTaskExecutions to be created for VectorActivationName")
				for _, execution := range executionList.Items {
					g.Expect(execution.Name).To(HavePrefix(RegistrationName + "-"))
					g.Expect(execution.Status.Conditions).To(BeEmpty())
					g.Expect(execution.OwnerReferences).ToNot(BeEmpty())
					g.Expect(execution.OwnerReferences[0].UID).To(Equal(vectorActivation.UID))
				}
			}, timeout, interval).Should(Succeed())

			// ACT: update status of executions to Succeeded
			Eventually(func(g Gomega) {
				executionList := &konfidence.ActivationTaskExecutionList{}
				g.Expect(k8sClient.List(ctx, executionList, client.InNamespace(Namespace))).To(Succeed())
				g.Expect(executionList.Items).ToNot(BeEmpty())
				for _, execution := range executionList.Items {
					updated := execution.DeepCopy()
					meta.SetStatusCondition(&updated.Status.Conditions, metav1.Condition{
						Type:               konfidence.ActivationTaskExecutionSucceeded,
						Status:             metav1.ConditionTrue,
						Reason:             konfidence.ActivationTaskExecutionSucceeded,
						Message:            "marked succeeded by test",
						ObservedGeneration: updated.Generation,
						LastTransitionTime: metav1.Now(),
					})
					g.Expect(k8sClient.Status().Patch(ctx, updated, client.MergeFrom(&execution))).To(Succeed())
				}
			}, timeout, interval).Should(Succeed())

			// assert active usage is created (or updated)
			Eventually(func(g Gomega) {
				activeUsageLabels := client.MatchingLabels{usage.ActiveStageVersion: StageName}
				usageList := &konfidence.StageVersionUsageList{}
				g.Expect(k8sClient.List(ctx, usageList, client.InNamespace(Namespace), activeUsageLabels)).To(Succeed())
				g.Expect(usageList.Items).To(HaveLen(1))
				activeUsage := usageList.Items[0]
				g.Expect(activeUsage.Name).To(Equal(fmt.Sprintf("%s-active-usage", StageName)))
				g.Expect(activeUsage.Spec.StageVersionRef.Name).To(Equal(StageVersionName))
				g.Expect(activeUsage.Spec.Reason).To(Equal(usage.StageVersionUsageActiveType))
				g.Expect(activeUsage.OwnerReferences).ToNot(BeEmpty(), "expected active usage to have owner reference")
				g.Expect(activeUsage.OwnerReferences[0].Name).To(Equal(StageName))
			}, timeout, interval).Should(Succeed())

			// assert activation usage is deleted
			Eventually(func(g Gomega) {
				activationUsageLabels := client.MatchingLabels{usage.ActivationStageVersionUsage: StageName}
				usageList := &konfidence.StageVersionUsageList{}
				g.Expect(k8sClient.List(ctx, usageList, client.InNamespace(Namespace), activationUsageLabels)).To(Succeed())
				g.Expect(usageList.Items).To(BeEmpty(), "expected activation usage to be deleted after success")
			}, timeout, interval).Should(Succeed())

			// assert status is Succeeded
			Eventually(func(g Gomega) {
				vectorActivation := &konfidence.VectorActivation{}
				g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: VectorActivationName, Namespace: Namespace}, vectorActivation)).To(Succeed())
				g.Expect(vectorActivation).ToNot(BeNil())
				g.Expect(vectorActivation.Status.Conditions).ToNot(BeEmpty())
				g.Expect(meta.IsStatusConditionTrue(vectorActivation.Status.Conditions, konfidence.ActivationSucceeded)).To(BeTrue())
			}, timeout, interval).Should(Succeed())

			// assert lock is released
			Eventually(func(g Gomega) {
				leaseName := fmt.Sprintf("vectoractivation-%s-lock", StageName)
				lease := &v1.Lease{}
				g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: leaseName, Namespace: Namespace}, lease)).To(Succeed())
				g.Expect(lease.Spec.HolderIdentity).To(BeNil())
				g.Expect(lease.Spec.RenewTime).To(BeNil())
				g.Expect(lease.Spec.AcquireTime).To(BeNil())
			}, timeout, interval).Should(Succeed())
		})

		It("requeues to renew the lease while executions run", func() {
			// GIVEN: an activation whose executions have not finished
			SetupResources()
			CreateVectorActivation()
			Eventually(func(g Gomega) {
				executionList := &konfidence.ActivationTaskExecutionList{}
				g.Expect(k8sClient.List(ctx, executionList, client.InNamespace(Namespace))).To(Succeed())
				g.Expect(executionList.Items).ToNot(BeEmpty())
			}, timeout, interval).Should(Succeed())
			reconciler := &VectorActivationReconciler{
				Client:       k8sClient,
				Scheme:       k8sManager.GetScheme(),
				ControllerID: ActivationControllerName,
				Recorder:     k8sManager.GetEventRecorder(ActivationControllerName),
			}

			// WHEN/THEN: a reconcile comes back before the lease expires
			Eventually(func(g Gomega) {
				result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{
					Name: VectorActivationName, Namespace: Namespace,
				}})
				g.Expect(err).ToNot(HaveOccurred()) // the manager's reconciler can cause conflicts
				g.Expect(result.RequeueAfter).To(Equal(leaselock.DefaultLeaseTTL / 3))
			}, timeout, interval).Should(Succeed())
		})

		It("renews without rewriting the InProgress status", func() {
			// GIVEN: an activation in progress whose executions have not finished
			SetupResources()
			CreateVectorActivation()
			var inProgress metav1.Condition
			Eventually(func(g Gomega) {
				va := Get(ctx, k8sClient, VectorActivationName, Namespace, &konfidence.VectorActivation{}, false)
				c := meta.FindStatusCondition(va.Status.Conditions, konfidence.ActivationInProgress)
				g.Expect(c).ToNot(BeNil())
				inProgress = *c
				executionList := &konfidence.ActivationTaskExecutionList{}
				g.Expect(k8sClient.List(ctx, executionList, client.InNamespace(Namespace))).To(Succeed())
				g.Expect(executionList.Items).ToNot(BeEmpty())
			}, timeout, interval).Should(Succeed())
			reconciler := &VectorActivationReconciler{
				Client:       k8sClient,
				Scheme:       k8sManager.GetScheme(),
				ControllerID: ActivationControllerName,
				Recorder:     k8sManager.GetEventRecorder(ActivationControllerName),
			}
			time.Sleep(1100 * time.Millisecond) // a rewrite would carry a later, second-precision timestamp

			// WHEN: it is reconciled again to renew the lease
			Eventually(func(g Gomega) {
				_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{
					Name: VectorActivationName, Namespace: Namespace,
				}})
				g.Expect(err).ToNot(HaveOccurred()) // the manager's reconciler can cause conflicts
			}, timeout, interval).Should(Succeed())

			// THEN: the InProgress condition is untouched
			va := Get(ctx, k8sClient, VectorActivationName, Namespace, &konfidence.VectorActivation{}, false)
			Expect(meta.FindStatusCondition(va.Status.Conditions, konfidence.ActivationInProgress).LastTransitionTime).
				To(Equal(inProgress.LastTransitionTime))
		})

		It("polls as often as the holder renews while another activation holds the lease", func() {
			// GIVEN: the stage lease is held by another activation
			SetupResources()
			stage := Get(ctx, k8sClient, StageName, Namespace, &konfidence.Stage{}, false)
			acquired, err := leaselock.AcquireResourceLease(ctx, k8sClient, "other-activation-uid", Namespace,
				ActivationControllerName, konfidence.VectorActivationKind, stage)
			Expect(err).ToNot(HaveOccurred())
			Expect(acquired).To(BeTrue())
			CreateVectorActivation()
			reconciler := &VectorActivationReconciler{
				Client:       k8sClient,
				Scheme:       k8sManager.GetScheme(),
				ControllerID: ActivationControllerName,
				Recorder:     k8sManager.GetEventRecorder(ActivationControllerName),
			}

			// WHEN: the waiting activation is reconciled
			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{
				Name: VectorActivationName, Namespace: Namespace,
			}})

			// THEN: it retries after a third of the TTL and creates no executions
			Expect(err).ToNot(HaveOccurred())
			Expect(result.RequeueAfter).To(Equal(leaselock.DefaultLeaseTTL / 3))
			executionList := &konfidence.ActivationTaskExecutionList{}
			Expect(k8sClient.List(ctx, executionList, client.InNamespace(Namespace))).To(Succeed())
			Expect(executionList.Items).To(BeEmpty())
		})

		// failSecondOfTwo starts an activation with two executions and fails the
		// second registration's one while the first still runs. It returns the running one.
		failSecondOfTwo := func() *konfidence.ActivationTaskExecution {
			var running, failed *konfidence.ActivationTaskExecution
			SetupResources()
			second := &konfidence.ActivationTaskRegistration{
				ObjectMeta: metav1.ObjectMeta{Name: RegistrationName + "-second", Namespace: Namespace},
				Spec:       konfidence.ActivationTaskRegistrationSpec{Type: RegistrationType, Spec: runtime.RawExtension{Raw: []byte("{}")}},
			}
			Create(ctx, k8sClient, second)
			DeferCleanup(DeleteObj, ctx, k8sClient, second)
			CreateVectorActivation()
			executionList := &konfidence.ActivationTaskExecutionList{}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.List(ctx, executionList, client.InNamespace(Namespace))).To(Succeed())
				g.Expect(executionList.Items).To(HaveLen(2))
			}, timeout, interval).Should(Succeed())
			for i := range executionList.Items {
				if executionList.Items[i].Labels["registration"] == second.Name {
					failed = executionList.Items[i].DeepCopy()
				} else {
					running = executionList.Items[i].DeepCopy()
				}
			}
			Expect(failed).ToNot(BeNil())
			Expect(running).ToNot(BeNil())
			setExecutionCondition(failed, konfidence.ActivationTaskExecutionFailed)
			return running
		}

		It("keeps the lease while other executions run after one failed, then fails the activation", func() {
			// GIVEN: the second execution failed while the first still runs
			running := failSecondOfTwo()

			// THEN: the activation stays in progress and keeps the lease
			Consistently(func(g Gomega) {
				va := Get(ctx, k8sClient, VectorActivationName, Namespace, &konfidence.VectorActivation{}, false)
				g.Expect(meta.IsStatusConditionTrue(va.Status.Conditions, konfidence.ActivationFailed)).To(BeFalse())
				g.Expect(stageLease().Spec.HolderIdentity).ToNot(BeNil())
			}, 2*time.Second, interval).Should(Succeed())

			// WHEN: the first execution finishes
			setExecutionCondition(running, konfidence.ActivationTaskExecutionSucceeded)

			// THEN: the activation fails with the execution failure and frees the stage
			Eventually(func(g Gomega) {
				va := Get(ctx, k8sClient, VectorActivationName, Namespace, &konfidence.VectorActivation{}, false)
				failedCondition := meta.FindStatusCondition(va.Status.Conditions, konfidence.ActivationFailed)
				g.Expect(failedCondition).ToNot(BeNil())
				g.Expect(failedCondition.Reason).To(Equal(konfidence.ActivationTaskExecutionFailed))
				g.Expect(stageLease().Spec.HolderIdentity).To(BeNil())
			}, timeout, interval).Should(Succeed())
		})

		It("reports the execution failure, not the deadline, when both apply", func() {
			// GIVEN: one execution failed, the other still runs, and the deadline passed
			failSecondOfTwo()
			reconciler := &VectorActivationReconciler{
				Client:       k8sClient,
				Scheme:       k8sManager.GetScheme(),
				ControllerID: ActivationControllerName,
				Recorder:     k8sManager.GetEventRecorder(ActivationControllerName),
				Deadline:     time.Nanosecond,
			}

			// WHEN: the activation is reconciled
			Eventually(func(g Gomega) {
				_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{
					Name: VectorActivationName, Namespace: Namespace,
				}})
				g.Expect(err).ToNot(HaveOccurred()) // the manager's reconciler can cause conflicts
				va := Get(ctx, k8sClient, VectorActivationName, Namespace, &konfidence.VectorActivation{}, false)
				failedCondition := meta.FindStatusCondition(va.Status.Conditions, konfidence.ActivationFailed)
				g.Expect(failedCondition).ToNot(BeNil())

				// THEN: the failure is the reason, and the running execution is left alone
				g.Expect(failedCondition.Reason).To(Equal(konfidence.ActivationTaskExecutionFailed))
			}, timeout, interval).Should(Succeed())
			executionList := &konfidence.ActivationTaskExecutionList{}
			Expect(k8sClient.List(ctx, executionList, client.InNamespace(Namespace))).To(Succeed())
			Expect(executionList.Items).To(HaveLen(2))
		})

		It("fails an activation past its deadline and frees the stage, leaving its executions running", func() {
			// GIVEN: an activation whose executions have not finished
			SetupResources()
			CreateVectorActivation()
			Eventually(func(g Gomega) {
				executionList := &konfidence.ActivationTaskExecutionList{}
				g.Expect(k8sClient.List(ctx, executionList, client.InNamespace(Namespace))).To(Succeed())
				g.Expect(executionList.Items).ToNot(BeEmpty())
			}, timeout, interval).Should(Succeed())
			reconciler := &VectorActivationReconciler{
				Client:       k8sClient,
				Scheme:       k8sManager.GetScheme(),
				ControllerID: ActivationControllerName,
				Recorder:     k8sManager.GetEventRecorder(ActivationControllerName),
				Deadline:     time.Nanosecond,
			}

			// WHEN: it is reconciled after its deadline
			Eventually(func(g Gomega) {
				_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{
					Name: VectorActivationName, Namespace: Namespace,
				}})
				g.Expect(err).ToNot(HaveOccurred()) // the manager's reconciler can cause conflicts
				va := Get(ctx, k8sClient, VectorActivationName, Namespace, &konfidence.VectorActivation{}, false)
				failed := meta.FindStatusCondition(va.Status.Conditions, konfidence.ActivationFailed)
				g.Expect(failed).ToNot(BeNil())
				g.Expect(failed.Reason).To(Equal(konfidence.ActivationFailedReasonDeadlineExceeded))
			}, timeout, interval).Should(Succeed())

			// THEN: the stage lease is free and the executions still exist
			Eventually(func(g Gomega) {
				executionList := &konfidence.ActivationTaskExecutionList{}
				g.Expect(k8sClient.List(ctx, executionList, client.InNamespace(Namespace))).To(Succeed())
				g.Expect(executionList.Items).ToNot(BeEmpty())
				lease := &v1.Lease{}
				g.Expect(k8sClient.Get(ctx, types.NamespacedName{
					Name: fmt.Sprintf("vectoractivation-%s-lock", StageName), Namespace: Namespace,
				}, lease)).To(Succeed())
				g.Expect(lease.Spec.HolderIdentity).To(BeNil())
			}, timeout, interval).Should(Succeed())
		})
	})
})

func CreateVectorActivation() *konfidence.VectorActivation {
	vectorActivation := &konfidence.VectorActivation{
		TypeMeta: metav1.TypeMeta{
			APIVersion: "konfidence.cloud/v1alpha1",
			Kind:       "VectorActivation",
		},
		ObjectMeta: metav1.ObjectMeta{
			Name:      VectorActivationName,
			Namespace: Namespace,
		},
		Spec: konfidence.VectorActivationSpec{
			Vector:           Vector001,
			StageVersion:     StageVersionName,
			Stage:            StageName,
			VectorDeployment: VectorDeploymentName,
		},
	}
	Eventually(func(g Gomega) {
		Create(ctx, k8sClient, vectorActivation)
	}, timeout, interval).Should(Succeed())

	Eventually(func(g Gomega) {
		vectorActivation = &konfidence.VectorActivation{}
		g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: VectorActivationName, Namespace: Namespace}, vectorActivation)).To(Succeed())
	}, timeout, interval).Should(Succeed())
	return vectorActivation
}

// SetupResources creates Resources that can be expected to be present when an activation gets reconciled (e.g.  Stage and StageVersion)
func SetupResources() {
	Eventually(func(g Gomega) {
		stage := &konfidence.Stage{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "konfidence.cloud/v1alpha1",
				Kind:       "Stage",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      StageName,
				Namespace: Namespace,
			},
			Spec: konfidence.StageSpec{
				Vector: Vector001,
			},
		}
		Create(ctx, k8sClient, stage)
		Get(ctx, k8sClient, StageName, Namespace, stage, false)

		stageVersion := &konfidence.StageVersion{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "konfidence.cloud/v1alpha1",
				Kind:       "StageVersion",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      StageVersionName,
				Namespace: Namespace,
			},
			Spec: konfidence.StageVersionSpec{
				Vector:          Vector001,
				StageGeneration: 1,
				StageRef: &konfidence.StageReference{
					Name: StageName,
				},
			},
		}
		Create(ctx, k8sClient, stageVersion)
		Get(ctx, k8sClient, StageVersionName, Namespace, stageVersion, false)
		g.Expect(controllerutil.SetOwnerReference(stage, stageVersion, k8sClient.Scheme())).To(Succeed())
		Update(ctx, k8sClient, stageVersion)

		activationTaskRegistration := &konfidence.ActivationTaskRegistration{
			TypeMeta: metav1.TypeMeta{
				APIVersion: "konfidence.cloud/v1alpha1",
				Kind:       "ActivationTaskRegistration",
			},
			ObjectMeta: metav1.ObjectMeta{
				Name:      RegistrationName,
				Namespace: Namespace,
			},
			Spec: konfidence.ActivationTaskRegistrationSpec{
				Type: RegistrationType,
				Spec: runtime.RawExtension{Raw: []byte("{}")},
			},
		}
		Create(ctx, k8sClient, activationTaskRegistration)
		Get(ctx, k8sClient, RegistrationName, Namespace, activationTaskRegistration, false)
		registrationList := &konfidence.ActivationTaskRegistrationList{}
		List(ctx, k8sClient, registrationList)
		g.Expect(registrationList.Items).ToNot(BeEmpty())
	}, timeout, interval).Should(Succeed())
}

// setExecutionCondition marks execution with a true condition of type typ.
func setExecutionCondition(execution *konfidence.ActivationTaskExecution, typ string) {
	Eventually(func(g Gomega) {
		current := Get(ctx, k8sClient, execution.Name, Namespace, &konfidence.ActivationTaskExecution{}, false)
		meta.SetStatusCondition(&current.Status.Conditions, metav1.Condition{
			Type: typ, Status: metav1.ConditionTrue, Reason: typ, Message: "set by test",
		})
		g.Expect(k8sClient.Status().Update(ctx, current)).To(Succeed())
	}, timeout, interval).Should(Succeed())
}

// stageLease returns the stage's activation lease.
func stageLease() *v1.Lease {
	lease := &v1.Lease{}
	Expect(k8sClient.Get(ctx, types.NamespacedName{
		Name: fmt.Sprintf("vectoractivation-%s-lock", StageName), Namespace: Namespace,
	}, lease)).To(Succeed())
	return lease
}
