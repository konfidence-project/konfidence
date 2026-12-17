package suite

import (
	"context"
	"reflect"
	"strings"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
)

func registerArtifactDeploymentScenarios(environment *Environment) {
	ginkgo.Describe("ArtifactDeployment", ginkgo.Label("ArtifactDeployment"), func() {
		ginkgo.BeforeEach(func() {
			ginkgo.AddReportEntry("coverage", "Observed control-plane behavior only; no runtime calls, resources, or deployment health are inspected.")
			ginkgo.AddReportEntry("observation", "Status checks sample updates; they cannot establish every intermediate state.")
		})

		ginkgo.Context("with a working target", func() {
			var artifact *konfidence.ArtifactDeployment
			ginkgo.JustBeforeEach(func(ctx ginkgo.SpecContext) {
				expectTargetAccepted(ctx, environment)
				artifact = createPresetArtifactDeployment(ctx, environment)
			})

			ginkgo.It("[0057] removes Reconciling after readiness (advisory)", ginkgo.Label("0057"),
				func(ctx ginkgo.SpecContext) {
					expectArtifactReady(ctx, environment, artifact)
					warnIfArtifactConditionRemains(ctx, environment, artifact, konfidence.ArtifactDeploymentReconcilingCondition, "0057")
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0071] reports Ready=True for the working preset (status-level check)", ginkgo.Label("0071"),
				func(ctx ginkgo.SpecContext) {
					expectArtifactReady(ctx, environment, artifact)
					gomega.Consistently(func(g gomega.Gomega) {
						status := readArtifactDeployment(ctx, g, environment, artifact).Status
						g.Expect(meta.IsStatusConditionTrue(status.Conditions, konfidence.ArtifactDeploymentReadyCondition)).
							To(gomega.BeTrue(), "deployed preset must remain ready")
					}).WithContext(ctx).Should(gomega.Succeed())
				}, ginkgo.SpecTimeout(environment.options.Timeout))
		})

		ginkgo.Context("ownership and selection", func() {
			var foreign []*konfidence.ArtifactDeployment
			ginkgo.JustBeforeEach(func(ctx ginkgo.SpecContext) {
				expectTargetAccepted(ctx, environment)
				removeDefaultTarget(ctx, environment)
				supported := createPresetArtifactDeployment(ctx, environment)
				expectArtifactBlocked(ctx, environment, supported)
				foreign = createForeignArtifacts(ctx, environment)
			})

			ginkgo.It("[0035] selects artifacts by their exact supported type", ginkgo.Label("0035"),
				func(ctx ginkgo.SpecContext) {
					expectForeignArtifactsUntouched(ctx, environment, foreign)
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0037] leaves artifacts with unknown types untouched", ginkgo.Label("0037"),
				func(ctx ginkgo.SpecContext) {
					expectForeignArtifactsUntouched(ctx, environment, foreign)
				}, ginkgo.SpecTimeout(environment.options.Timeout))
		})

		ginkgo.Context("with a rejected target", func() {
			var artifact *konfidence.ArtifactDeployment
			ginkgo.BeforeEach(func() { useMissingParameterResource(environment) })
			ginkgo.JustBeforeEach(func(ctx ginkgo.SpecContext) {
				expectTargetReadinessWithoutSpecChange(ctx, environment, environment.DeploymentTarget.DeepCopy(), metav1.ConditionFalse)
				artifact = createPresetArtifactDeployment(ctx, environment)
			})
			ginkgo.It("[0043] blocks deployment to a target that is not ready", ginkgo.Label("0043"),
				func(ctx ginkgo.SpecContext) {
					expectArtifactBlocked(ctx, environment, artifact)
				}, ginkgo.SpecTimeout(environment.options.Timeout))
		})

		ginkgo.Context("with only a target for a different type", func() {
			var artifact *konfidence.ArtifactDeployment
			ginkgo.JustBeforeEach(func(ctx ginkgo.SpecContext) {
				expectTargetAccepted(ctx, environment)
				// Create the unrelated target before removing the matching one.
				createReadyForeignTargets(ctx, environment)
				removeDefaultTarget(ctx, environment)
				artifact = createPresetArtifactDeployment(ctx, environment)
			})
			ginkgo.It("[0044] requires a target with an exactly matching artifact type", ginkgo.Label("0044"),
				func(ctx ginkgo.SpecContext) {
					expectArtifactBlocked(ctx, environment, artifact)
				}, ginkgo.SpecTimeout(environment.options.Timeout))
		})

		ginkgo.Context("without a target", func() {
			var artifact *konfidence.ArtifactDeployment
			ginkgo.JustBeforeEach(func(ctx ginkgo.SpecContext) {
				// Establish a live deployer before checking its response to a
				// missing target. No artifact exists when the target is removed.
				expectTargetAccepted(ctx, environment)
				removeDefaultTarget(ctx, environment)
				artifact = createPresetArtifactDeployment(ctx, environment)
			})

			ginkgo.It("[0045] stalls when no ready target exists", ginkgo.Label("0045"),
				func(ctx ginkgo.SpecContext) {
					expectArtifactBlocked(ctx, environment, artifact)
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0053] never reports multiple true lifecycle conditions", ginkgo.Label("0053"),
				func(ctx ginkgo.SpecContext) {
					observeArtifactRecovery(ctx, environment, artifact, func(g gomega.Gomega, status konfidence.ArtifactDeploymentStatus) {
						count := 0
						for _, name := range artifactLifecycleConditions {
							if meta.IsStatusConditionTrue(status.Conditions, name) {
								count++
							}
						}
						g.Expect(count).To(gomega.BeNumerically("<=", 1), "lifecycle conditions must be mutually exclusive")
					})
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0054] includes Ready after the first observed status update", ginkgo.Label("0054"),
				func(ctx ginkgo.SpecContext) {
					observeArtifactRecovery(ctx, environment, artifact, func(g gomega.Gomega, status konfidence.ArtifactDeploymentStatus) {
						g.Expect(meta.FindStatusCondition(status.Conditions, konfidence.ArtifactDeploymentReadyCondition)).
							NotTo(gomega.BeNil(), "Ready must be present after a status update")
					})
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0055] reports Ready as True or False", ginkgo.Label("0055"),
				func(ctx ginkgo.SpecContext) {
					observeArtifactRecovery(ctx, environment, artifact, func(g gomega.Gomega, status konfidence.ArtifactDeploymentStatus) {
						ready := meta.FindStatusCondition(status.Conditions, konfidence.ArtifactDeploymentReadyCondition)
						g.Expect(ready).NotTo(gomega.BeNil(), "Ready must be present")
						g.Expect(ready.Status).To(gomega.BeElementOf(metav1.ConditionTrue, metav1.ConditionFalse))
					})
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0058] reports Stalled when a missing target blocks progress", ginkgo.Label("0058"),
				func(ctx ginkgo.SpecContext) {
					expectArtifactStalled(ctx, environment, artifact)
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0059] removes Stalled after recovery (advisory)", ginkgo.Label("0059"),
				func(ctx ginkgo.SpecContext) {
					expectArtifactStalled(ctx, environment, artifact)
					restorePresetTarget(ctx, environment)
					expectArtifactReady(ctx, environment, artifact)
					warnIfArtifactConditionRemains(ctx, environment, artifact, konfidence.StalledCondition, "0059")
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0062] avoids false abnormal-true conditions (advisory)", ginkgo.Label("0062"),
				func(ctx ginkgo.SpecContext) {
					reportedFalse := false
					observeArtifactRecovery(ctx, environment, artifact, func(_ gomega.Gomega, status konfidence.ArtifactDeploymentStatus) {
						for _, name := range []string{konfidence.ArtifactDeploymentReconcilingCondition, konfidence.StalledCondition} {
							if condition := meta.FindStatusCondition(status.Conditions, name); condition != nil && condition.Status == metav1.ConditionFalse {
								reportedFalse = true
							}
						}
					})
					if reportedFalse {
						ginkgo.AddReportEntry("WARNING [0062]",
							"Reconciling=False or Stalled=False was reported; abnormal-true conditions should be absent instead.",
							ginkgo.ReportEntryVisibilityAlways)
					}
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0066] does not report active progress while blocked on a missing target", ginkgo.Label("0066"),
				func(ctx ginkgo.SpecContext) {
					expectArtifactStalled(ctx, environment, artifact)
					observeArtifactStatus(ctx, environment, artifact, func(g gomega.Gomega, status konfidence.ArtifactDeploymentStatus) {
						g.Expect(meta.IsStatusConditionTrue(status.Conditions, konfidence.ArtifactDeploymentReconcilingCondition)).
							To(gomega.BeFalse(), "a missing target requires external intervention")
					})
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0068] reports Stalled when progress requires external intervention", ginkgo.Label("0068"),
				func(ctx ginkgo.SpecContext) {
					expectArtifactStalled(ctx, environment, artifact)
				}, ginkgo.SpecTimeout(environment.options.Timeout))

			ginkgo.It("[0070] explains stalled reconciliation (advisory presence check)", ginkgo.Label("0070"),
				func(ctx ginkgo.SpecContext) {
					expectArtifactStalled(ctx, environment, artifact)
					status := readArtifactDeployment(ctx, gomega.Default, environment, artifact).Status
					stalled := meta.FindStatusCondition(status.Conditions, konfidence.StalledCondition)
					if strings.TrimSpace(stalled.Reason) == "" || strings.TrimSpace(stalled.Message) == "" {
						ginkgo.AddReportEntry("WARNING [0070]",
							"Stalled should have a nonblank reason and actionable message; only presence is checked.",
							ginkgo.ReportEntryVisibilityAlways)
					}
				}, ginkgo.SpecTimeout(environment.options.Timeout))
		})
	})
}

var artifactLifecycleConditions = []string{
	konfidence.ArtifactDeploymentReadyCondition,
	konfidence.ArtifactDeploymentReconcilingCondition,
	konfidence.StalledCondition,
}

// observeArtifactStatus checks the first nonzero status observed and all samples
// in the observation window. Polling cannot establish every intermediate update.
func observeArtifactStatus(
	ctx context.Context, environment *Environment, artifact *konfidence.ArtifactDeployment,
	check func(gomega.Gomega, konfidence.ArtifactDeploymentStatus),
) {
	ginkgo.GinkgoHelper()
	var status konfidence.ArtifactDeploymentStatus
	gomega.Eventually(func(g gomega.Gomega) {
		status = readArtifactDeployment(ctx, g, environment, artifact).Status
		g.Expect(reflect.ValueOf(status).IsZero()).To(gomega.BeFalse(), "deployer must publish an artifact status")
	}).WithContext(ctx).Should(gomega.Succeed())
	check(gomega.Default, status)
	gomega.Consistently(func(g gomega.Gomega) {
		check(g, readArtifactDeployment(ctx, g, environment, artifact).Status)
	}).WithContext(ctx).Should(gomega.Succeed())
}

func expectArtifactStalled(ctx context.Context, environment *Environment, artifact *konfidence.ArtifactDeployment) {
	ginkgo.GinkgoHelper()
	gomega.Eventually(func(g gomega.Gomega) {
		status := readArtifactDeployment(ctx, g, environment, artifact).Status
		g.Expect(meta.IsStatusConditionTrue(status.Conditions, konfidence.StalledCondition)).
			To(gomega.BeTrue(), "artifact must report stalled reconciliation")
	}).WithContext(ctx).Should(gomega.Succeed())
}
