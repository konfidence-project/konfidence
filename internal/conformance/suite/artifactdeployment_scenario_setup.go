package suite

import (
	"context"
	"fmt"
	"reflect"
	"strings"

	"github.com/google/uuid"
	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/meta"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func removeDefaultTarget(ctx context.Context, environment *Environment) {
	ginkgo.GinkgoHelper()
	if err := environment.Client.Delete(ctx, environment.DeploymentTarget); err != nil {
		ginkgo.Fail("cannot remove the copied DeploymentTarget")
	}
	gomega.Eventually(func(g gomega.Gomega) {
		err := environment.Client.Get(ctx, client.ObjectKeyFromObject(environment.DeploymentTarget), &konfidence.DeploymentTarget{})
		g.Expect(apierrors.IsNotFound(err)).To(gomega.BeTrue(), "matching target must be absent before submitting the artifact")
	}).WithContext(ctx).Should(gomega.Succeed())
}

func createReadyForeignTargets(ctx context.Context, environment *Environment) {
	ginkgo.GinkgoHelper()
	// Readiness is deliberately seeded on our isolated, unsupported-type
	// fixtures. This tests matching independently of readiness without needing
	// another installed provider or touching any preset status.
	for _, target := range createForeignTargets(ctx, environment) {
		current := readDeploymentTarget(ctx, gomega.Default, environment.Client, target)
		meta.SetStatusCondition(&current.Status.Conditions, metav1.Condition{
			Type: konfidence.DeploymentTargetReadyCondition, Status: metav1.ConditionTrue,
			Reason: "ConformanceFixture", Message: "Ready status seeded for exact-type selection testing.",
		})
		if err := environment.Client.Status().Update(ctx, current); err != nil {
			ginkgo.Fail("cannot prepare the unrelated target's ready status")
		}
	}
	ginkgo.AddReportEntry("fixture", "Unrelated targets have test-seeded Ready=True conditions; no destination connectivity is implied.")
}

func createForeignArtifacts(ctx context.Context, environment *Environment) []*konfidence.ArtifactDeployment {
	ginkgo.GinkgoHelper()
	load := environment.artifactSpecLoader
	if load == nil {
		load = resolvePresetArtifact
	}
	spec, err := load(ctx, environment)
	gomega.Expect(err).To(gomega.Succeed())
	_, domain, _ := strings.Cut(string(spec.ArtifactType), ".")
	foreignTypes := []konfidence.ArtifactType{
		konfidence.ArtifactType("conformance-" + uuid.NewString() + "." + domain),
		konfidence.ArtifactType("app." + uuid.NewString() + ".invalid"),
	}
	artifacts := make([]*konfidence.ArtifactDeployment, 0, len(foreignTypes))
	for _, artifactType := range foreignTypes {
		artifact := &konfidence.ArtifactDeployment{
			ObjectMeta: metav1.ObjectMeta{Name: "foreign-" + uuid.NewString(), Namespace: environment.Namespace.Name},
			Spec:       *spec.DeepCopy(),
		}
		artifact.Spec.ArtifactType = artifactType
		if err := environment.Client.Create(ctx, artifact); err != nil {
			ginkgo.Fail("cannot create foreign ArtifactDeployment")
		}
		artifacts = append(artifacts, artifact.DeepCopy())
	}
	return artifacts
}

func readArtifactDeployment(
	ctx context.Context, g gomega.Gomega, environment *Environment, artifact *konfidence.ArtifactDeployment,
) *konfidence.ArtifactDeployment {
	ginkgo.GinkgoHelper()
	current := &konfidence.ArtifactDeployment{}
	err := environment.Client.Get(ctx, client.ObjectKeyFromObject(artifact), current)
	if err != nil {
		err = fmt.Errorf("cannot read ArtifactDeployment")
	}
	g.Expect(err).To(gomega.Succeed())
	return current
}

func expectForeignArtifactsUntouched(ctx context.Context, environment *Environment, artifacts []*konfidence.ArtifactDeployment) {
	ginkgo.GinkgoHelper()
	gomega.Consistently(func(g gomega.Gomega) {
		for _, baseline := range artifacts {
			current := readArtifactDeployment(ctx, g, environment, baseline)
			unchanged := reflect.DeepEqual(baseline.Spec, current.Spec) &&
				reflect.DeepEqual(baseline.Status, current.Status) &&
				reflect.DeepEqual(baseline.Labels, current.Labels) &&
				reflect.DeepEqual(baseline.Annotations, current.Annotations) &&
				reflect.DeepEqual(baseline.Finalizers, current.Finalizers) &&
				reflect.DeepEqual(baseline.OwnerReferences, current.OwnerReferences) &&
				reflect.DeepEqual(baseline.DeletionTimestamp, current.DeletionTimestamp)
			g.Expect(unchanged).To(gomega.BeTrue(), "foreign artifact must remain untouched")
		}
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
	current := readArtifactDeployment(ctx, g, environment, artifact)
	stalled := meta.FindStatusCondition(current.Status.Conditions, konfidence.StalledCondition)
	g.Expect(stalled).NotTo(gomega.BeNil(), "artifact must report that deployment is blocked")
	g.Expect(stalled.Status).To(gomega.Equal(metav1.ConditionTrue))
	g.Expect(stalled.Reason).To(gomega.Equal(konfidence.ArtifactDeploymentStalledReasonNoReadyDeploymentTarget))
	g.Expect(meta.IsStatusConditionFalse(current.Status.Conditions, konfidence.ArtifactDeploymentReadyCondition)).
		To(gomega.BeTrue(), "blocked artifact must report Ready=False")
	g.Expect(meta.IsStatusConditionTrue(current.Status.Conditions, konfidence.ArtifactDeploymentReconcilingCondition)).
		To(gomega.BeFalse(), "blocked artifact must not report active deployment")
}
