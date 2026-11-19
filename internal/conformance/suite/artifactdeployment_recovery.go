package suite

import (
	"context"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	"k8s.io/apimachinery/pkg/api/meta"
)

func restorePresetTarget(ctx context.Context, environment *Environment) {
	ginkgo.GinkgoHelper()
	target := environment.Inputs.DeploymentTarget.DeepCopy()
	target.ObjectMeta = fixtureMetadata(target.ObjectMeta, environment.Namespace.Name)
	target.Status = konfidence.DeploymentTargetStatus{}
	if err := environment.Client.Create(ctx, target); err != nil {
		ginkgo.Fail("cannot recreate the preset target for recovery")
	}
	environment.DeploymentTarget = target
	expectTargetAccepted(ctx, environment)
}

func expectArtifactReady(ctx context.Context, environment *Environment, artifact *konfidence.ArtifactDeployment) {
	ginkgo.GinkgoHelper()
	gomega.Eventually(func(g gomega.Gomega) {
		status := readArtifactDeployment(ctx, g, environment, artifact).Status
		g.Expect(meta.IsStatusConditionTrue(status.Conditions, konfidence.ArtifactDeploymentReadyCondition)).
			To(gomega.BeTrue(), "the preset must deploy successfully; a working destination and artifact are required")
	}).WithContext(ctx).Should(gomega.Succeed())
}

func observeArtifactRecovery(
	ctx context.Context, environment *Environment, artifact *konfidence.ArtifactDeployment,
	check func(gomega.Gomega, konfidence.ArtifactDeploymentStatus),
) {
	ginkgo.GinkgoHelper()
	observeArtifactStatus(ctx, environment, artifact, check)
	restorePresetTarget(ctx, environment)
	gomega.Eventually(func(g gomega.Gomega) {
		status := readArtifactDeployment(ctx, g, environment, artifact).Status
		// Invariant violations fail immediately, even if a later status would
		// satisfy them. Only waiting for readiness is retried.
		check(gomega.Default, status)
		g.Expect(meta.IsStatusConditionTrue(status.Conditions, konfidence.ArtifactDeploymentReadyCondition)).
			To(gomega.BeTrue(), "artifact must recover to readiness after its target is restored")
	}).WithContext(ctx).Should(gomega.Succeed())
	observeArtifactStatus(ctx, environment, artifact, check)
}

func warnIfArtifactConditionRemains(
	ctx context.Context, environment *Environment, artifact *konfidence.ArtifactDeployment, condition, keyword string,
) {
	ginkgo.GinkgoHelper()
	present := false
	observeArtifactStatus(ctx, environment, artifact, func(g gomega.Gomega, status konfidence.ArtifactDeploymentStatus) {
		g.Expect(meta.IsStatusConditionTrue(status.Conditions, konfidence.ArtifactDeploymentReadyCondition)).
			To(gomega.BeTrue(), "artifact must remain ready before checking condition removal")
		if meta.FindStatusCondition(status.Conditions, condition) != nil {
			present = true
		}
	})
	if present {
		ginkgo.AddReportEntry("WARNING ["+keyword+"]",
			condition+" should be removed after readiness, not retained with either True or False.",
			ginkgo.ReportEntryVisibilityAlways)
	}
}
