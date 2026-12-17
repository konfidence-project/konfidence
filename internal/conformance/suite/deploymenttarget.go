package suite

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const controllerIdentityWarning = "WARNING [0031]"

func registerDeploymentTargetScenarios(environment *Environment) {
	ginkgo.Describe("DeploymentTarget", ginkgo.Label("DeploymentTarget"), func() {
		// Common setup (client, copied preset, namespace, and cleanup)
		// belongs to lifecycle.go. Only target-specific setup is registered here.
		ginkgo.Context("ownership and selection", func() {
			var foreignTargets []*konfidence.DeploymentTarget

			// Setup: the outer JustBeforeEach has created the baseline target.
			// Prove the deployer is active before observing foreign targets.
			ginkgo.JustBeforeEach(func(ctx ginkgo.SpecContext) {
				expectTargetAccepted(ctx, environment)
				foreignTargets = createForeignTargets(ctx, environment)
			}, ginkgo.NodeTimeout(environment.options.Timeout))

			// Tests: each keyword has its own independently reported spec.
			ginkgo.It("[0018] reconciles only targets with a supported artifact type", ginkgo.Label("0018"),
				func(ctx ginkgo.SpecContext) {
					expectForeignTargetsUntouched(ctx, environment, foreignTargets, false)
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0019] does not update the status of foreign targets", ginkgo.Label("0019"),
				func(ctx ginkgo.SpecContext) {
					expectForeignTargetsUntouched(ctx, environment, foreignTargets, true)
				}, ginkgo.SpecTimeout(environment.options.Timeout))
		})

		ginkgo.Context("with valid parameters", func() {
			// Setup: the common lifecycle creates the unmodified preset copy.
			// Test.
			ginkgo.It("[0027] sets Ready=True after accepting the target", ginkgo.Label("0027"),
				func(ctx ginkgo.SpecContext) {
					expectTargetAccepted(ctx, environment)
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0031] publishes controller identity (advisory presence check)", ginkgo.Label("0031"),
				func(ctx ginkgo.SpecContext) {
					expectTargetAccepted(ctx, environment)
					current := readDeploymentTarget(ctx, gomega.Default, environment.Client, environment.DeploymentTarget)
					// No name/version grammar is defined by the spec. Check presence
					// without imposing a format or turning this SHOULD into a failure.
					if strings.TrimSpace(current.Status.Controller) == "" {
						ginkgo.AddReportEntry(
							controllerIdentityWarning,
							"status.controller is empty; the deployer should publish its name and release version.",
							ginkgo.ReportEntryVisibilityAlways,
						)
					}
				}, ginkgo.SpecTimeout(environment.options.Timeout))
		})

		ginkgo.Context("when a referenced resource disappears and returns", func() {
			var parameters client.Object

			// Setup: keep a clean snapshot of the per-case dependency, never the
			// resource in the preset namespace. The framework creates the target.
			ginkgo.BeforeEach(func(ctx ginkgo.SpecContext) {
				parameters = parameterResourceCopy(ctx, environment)
			})
			ginkgo.JustBeforeEach(func(ctx ginkgo.SpecContext) {
				expectTargetAccepted(ctx, environment)
			})

			// Test: resource changes alone must trigger both status transitions.
			ginkgo.It("[0026] re-evaluates the target when its parameter resource changes", ginkgo.Label("0026"),
				func(ctx ginkgo.SpecContext) {
					baseline := readDeploymentTarget(ctx, gomega.Default, environment.Client, environment.DeploymentTarget)
					if err := environment.Client.Delete(ctx, parameters); err != nil {
						ginkgo.Fail("cannot delete the copied parameter resource")
					}
					gomega.Eventually(func(g gomega.Gomega) {
						current := parameters.DeepCopyObject().(client.Object)
						err := environment.Client.Get(ctx, client.ObjectKeyFromObject(parameters), current)
						g.Expect(apierrors.IsNotFound(err)).To(gomega.BeTrue(), "parameter resource must disappear")
					}).WithContext(ctx).Should(gomega.Succeed())
					expectTargetReadinessWithoutSpecChange(ctx, environment, baseline, metav1.ConditionFalse)

					if err := environment.Client.Create(ctx, parameters); err != nil {
						ginkgo.Fail("cannot restore the copied parameter resource")
					}
					expectTargetReadinessWithoutSpecChange(ctx, environment, baseline, metav1.ConditionTrue)
				}, ginkgo.SpecTimeout(environment.options.Timeout))
		})

		ginkgo.Context("with a missing parameter resource", func() {
			// Setup: derive the invalid reference BEFORE the common
			// JustBeforeEach submits the target, avoiding transient/stale readiness.
			ginkgo.BeforeEach(func() {
				useMissingParameterResource(environment)
			})

			// Tests.
			ginkgo.It("[0022] rejects invalid parameters", ginkgo.Label("0022"), func(ctx ginkgo.SpecContext) {
				gomega.Eventually(func(g gomega.Gomega) {
					current := readDeploymentTarget(ctx, g, environment.Client, environment.DeploymentTarget)
					g.Expect(meta.IsStatusConditionFalse(current.Status.Conditions, konfidence.DeploymentTargetReadyCondition)).
						To(gomega.BeTrue(), "missing parameter resource must result in Ready=False")
				}).WithContext(ctx).Should(gomega.Succeed())
			}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0029] reports Ready=False with a reason and message", ginkgo.Label("0029"),
				func(ctx ginkgo.SpecContext) {
					gomega.Eventually(func(g gomega.Gomega) {
						current := readDeploymentTarget(ctx, g, environment.Client, environment.DeploymentTarget)
						condition := meta.FindStatusCondition(current.Status.Conditions, konfidence.DeploymentTargetReadyCondition)
						g.Expect(condition).NotTo(gomega.BeNil(), "Ready condition must be present")
						g.Expect(condition.Status).To(gomega.Equal(metav1.ConditionFalse))
						// Failure output contains only empty strings, not provider-owned explanations.
						g.Expect(strings.TrimSpace(condition.Reason)).NotTo(gomega.BeEmpty(), "reason must not be empty")
						g.Expect(strings.TrimSpace(condition.Message)).NotTo(gomega.BeEmpty(), "message must not be empty")
					}).WithContext(ctx).Should(gomega.Succeed())
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.Context("with an ArtifactDeployment", func() {
				var artifact *konfidence.ArtifactDeployment

				// Setup: establish an explicitly rejected target before submitting a
				// valid artifact. This must not pass merely because a controller is idle.
				ginkgo.JustBeforeEach(func(ctx ginkgo.SpecContext) {
					gomega.Eventually(func(g gomega.Gomega) {
						current := readDeploymentTarget(ctx, g, environment.Client, environment.DeploymentTarget)
						g.Expect(meta.IsStatusConditionFalse(current.Status.Conditions, konfidence.DeploymentTargetReadyCondition)).
							To(gomega.BeTrue(), "target must be rejected before the artifact is created")
					}).WithContext(ctx).Should(gomega.Succeed())
					artifact = createPresetArtifactDeployment(ctx, environment)
				})

				// Tests: status-level evidence, not proof about runtime API calls.
				ginkgo.It("[0045] stalls when there is no ready target", ginkgo.Label("0045"), func(ctx ginkgo.SpecContext) {
					expectArtifactBlocked(ctx, environment, artifact)
				}, ginkgo.SpecTimeout(environment.options.Timeout))

				ginkgo.It("[0023] keeps deployment blocked while the target is invalid (status-level check)", ginkgo.Label("0023"),
					func(ctx ginkgo.SpecContext) {
						ginkgo.AddReportEntry("coverage", "Control-plane status only; does not prove that no runtime deployment calls occurred.")
						expectArtifactBlocked(ctx, environment, artifact)
						gomega.Consistently(func(g gomega.Gomega) {
							expectBlockedArtifactStatus(ctx, g, environment, artifact)
						}).WithContext(ctx).Should(gomega.Succeed())
					}, ginkgo.SpecTimeout(environment.options.Timeout))
			})
		})
	})
}

func expectTargetReadinessWithoutSpecChange(
	ctx context.Context, environment *Environment, baseline *konfidence.DeploymentTarget, status metav1.ConditionStatus,
) {
	ginkgo.GinkgoHelper()
	gomega.Eventually(func(g gomega.Gomega) {
		current := readDeploymentTarget(ctx, g, environment.Client, baseline)
		g.Expect(reflect.DeepEqual(current.Spec, baseline.Spec)).To(gomega.BeTrue(), "target spec must remain unchanged")
		g.Expect(current.Generation).To(gomega.Equal(baseline.Generation), "target generation must remain unchanged")
		ready := meta.FindStatusCondition(current.Status.Conditions, konfidence.DeploymentTargetReadyCondition)
		g.Expect(ready).NotTo(gomega.BeNil(), "Ready condition must be present after dependency changes")
		g.Expect(ready.Status).To(gomega.Equal(status))
	}).WithContext(ctx).Should(gomega.Succeed())
}

func expectArtifactBlocked(ctx context.Context, environment *Environment, artifact *konfidence.ArtifactDeployment) {
	ginkgo.GinkgoHelper()
	gomega.Eventually(func(g gomega.Gomega) {
		expectBlockedArtifactStatus(ctx, g, environment, artifact)
	}).WithContext(ctx).Should(gomega.Succeed())
}

func expectBlockedArtifactStatus(
	ctx context.Context, g gomega.Gomega, environment *Environment, artifact *konfidence.ArtifactDeployment,
) {
	ginkgo.GinkgoHelper()
	current := &konfidence.ArtifactDeployment{}
	err := environment.Client.Get(ctx, client.ObjectKeyFromObject(artifact), current)
	if err != nil {
		err = fmt.Errorf("cannot read ArtifactDeployment")
	}
	g.Expect(err).To(gomega.Succeed())
	stalled := meta.FindStatusCondition(current.Status.Conditions, konfidence.StalledCondition)
	g.Expect(stalled).NotTo(gomega.BeNil(), "artifact must report that deployment is blocked")
	g.Expect(stalled.Status).To(gomega.Equal(metav1.ConditionTrue))
	g.Expect(stalled.Reason).To(gomega.Equal(konfidence.ArtifactDeploymentStalledReasonNoReadyDeploymentTarget))
	g.Expect(meta.IsStatusConditionFalse(current.Status.Conditions, konfidence.ArtifactDeploymentReadyCondition)).
		To(gomega.BeTrue(), "blocked artifact must report Ready=False")
	g.Expect(meta.IsStatusConditionTrue(current.Status.Conditions, konfidence.ArtifactDeploymentReconcilingCondition)).
		To(gomega.BeFalse(), "blocked artifact must not report active deployment")
}

// Contract assertions used by the keyword specs above.
func expectTargetAccepted(ctx context.Context, environment *Environment) {
	ginkgo.GinkgoHelper()
	gomega.Eventually(func(g gomega.Gomega) {
		current := readDeploymentTarget(ctx, g, environment.Client, environment.DeploymentTarget)
		g.Expect(meta.IsStatusConditionTrue(current.Status.Conditions, konfidence.DeploymentTargetReadyCondition)).
			To(gomega.BeTrue(), "valid target must become Ready=True")
	}).WithContext(ctx).Should(gomega.Succeed())
}

func expectForeignTargetsUntouched(
	ctx context.Context, environment *Environment, baselines []*konfidence.DeploymentTarget, statusOnly bool,
) {
	ginkgo.GinkgoHelper()
	gomega.Consistently(func(g gomega.Gomega) {
		for _, baseline := range baselines {
			current := readDeploymentTarget(ctx, g, environment.Client, baseline)
			unchanged := reflect.DeepEqual(baseline.Status, current.Status)
			if !statusOnly {
				unchanged = unchanged && reflect.DeepEqual(baseline.Spec, current.Spec) &&
					reflect.DeepEqual(baseline.Finalizers, current.Finalizers) &&
					reflect.DeepEqual(baseline.Labels, current.Labels) &&
					reflect.DeepEqual(baseline.Annotations, current.Annotations) &&
					reflect.DeepEqual(baseline.OwnerReferences, current.OwnerReferences) &&
					reflect.DeepEqual(baseline.DeletionTimestamp, current.DeletionTimestamp)
			}
			// Boolean comparisons avoid dumping credential-bearing target values.
			g.Expect(unchanged).To(gomega.BeTrue(), "foreign DeploymentTarget was modified")
		}
	}).WithContext(ctx).Should(gomega.Succeed())
}
