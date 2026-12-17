package suite

import (
	"context"
	"fmt"
	"strings"

	"github.com/google/uuid"
	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	corev1 "k8s.io/api/core/v1"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

func parameterResourceCopy(ctx context.Context, environment *Environment) client.Object {
	ginkgo.GinkgoHelper()
	parameters := environment.DeploymentTarget.Spec.Parameters
	if parameters == nil {
		ginkgo.Skip("preset target has no parameter reference")
	}
	var resource client.Object
	switch {
	case parameters.APIGroup == "" && parameters.Kind == "Secret":
		resource = &corev1.Secret{}
	case parameters.APIGroup == "" && parameters.Kind == "ConfigMap":
		resource = &corev1.ConfigMap{}
	default:
		ginkgo.Fail("parameter reference must identify a copied core Secret or ConfigMap")
	}
	key := client.ObjectKey{Name: parameters.Name, Namespace: environment.Namespace.Name}
	if err := environment.Client.Get(ctx, key, resource); err != nil {
		ginkgo.Fail("cannot read the copied parameter resource")
	}
	// Preserve contents and user metadata, but strip server-assigned identity and
	// ownership so the same resource can be created again after deletion.
	switch typed := resource.(type) {
	case *corev1.Secret:
		typed.ObjectMeta = fixtureMetadata(typed.ObjectMeta, key.Namespace)
	case *corev1.ConfigMap:
		typed.ObjectMeta = fixtureMetadata(typed.ObjectMeta, key.Namespace)
	}
	return resource
}

func useMissingParameterResource(environment *Environment) {
	ginkgo.GinkgoHelper()
	target := environment.DeploymentTarget
	if target.Spec.Parameters == nil {
		ginkgo.Skip("preset target has no parameter reference")
	}
	// The lifecycle has copied the target but has not created it yet. Only the
	// reference is changed; provider-specific Secret/ConfigMap payloads stay intact.
	target.Spec.Parameters.Name = "missing-" + uuid.NewString()
}

func createForeignTargets(ctx context.Context, environment *Environment) []*konfidence.DeploymentTarget {
	ginkgo.GinkgoHelper()
	target := environment.DeploymentTarget
	_, domain, _ := strings.Cut(string(target.Spec.ArtifactType), ".")
	foreignTypes := []konfidence.ArtifactType{
		konfidence.ArtifactType("conformance-" + uuid.NewString() + "." + domain),
		konfidence.ArtifactType("app." + uuid.NewString() + ".invalid"),
	}
	baselines := make([]*konfidence.DeploymentTarget, 0, len(foreignTypes))
	for _, artifactType := range foreignTypes {
		foreign := &konfidence.DeploymentTarget{ObjectMeta: fixtureMetadata(target.ObjectMeta, environment.Namespace.Name)}
		foreign.Name = "conformance-foreign-" + uuid.NewString()
		target.Spec.DeepCopyInto(&foreign.Spec)
		foreign.Spec.ArtifactType = artifactType
		if err := environment.Client.Create(ctx, foreign); err != nil {
			ginkgo.Fail("cannot create foreign DeploymentTarget")
		}
		baselines = append(baselines, foreign.DeepCopy())
	}
	return baselines
}

func readDeploymentTarget(
	ctx context.Context, g gomega.Gomega, reader client.Reader, target *konfidence.DeploymentTarget,
) *konfidence.DeploymentTarget {
	ginkgo.GinkgoHelper()
	current := &konfidence.DeploymentTarget{}
	err := reader.Get(ctx, client.ObjectKeyFromObject(target), current)
	if err != nil {
		// API response bodies can contain credentials. Let Gomega report only
		// this safe error, never a provider's rejected payload or status message.
		err = fmt.Errorf("cannot read DeploymentTarget")
	}
	g.Expect(err).To(gomega.Succeed())
	return current
}
