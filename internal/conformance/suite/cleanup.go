package suite

import (
	"context"
	"fmt"
	"reflect"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/util/wait"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

// cleanupArtifacts keeps the target and credentials available until every
// ArtifactDeployment is gone. It never removes finalizers or runtime resources.
func cleanupArtifacts(ctx context.Context, environment *Environment) error {
	artifacts := &konfidence.ArtifactDeploymentList{}
	if err := environment.Client.List(ctx, artifacts, client.InNamespace(environment.Namespace.Name)); err != nil {
		return fmt.Errorf("cannot list test ArtifactDeployments")
	}
	for i := range artifacts.Items {
		if err := environment.Client.Delete(ctx, &artifacts.Items[i]); err != nil && !apierrors.IsNotFound(err) {
			return fmt.Errorf("cannot request ArtifactDeployment deletion")
		}
	}
	// Only restore access after requesting deletion, so restoring the target
	// cannot intentionally start a new deployment of a blocked test artifact.
	if err := environment.Client.List(ctx, artifacts, client.InNamespace(environment.Namespace.Name)); err != nil {
		return fmt.Errorf("cannot list pending ArtifactDeployments")
	}
	for _, artifact := range artifacts.Items {
		if artifact.Spec.ArtifactType == environment.Inputs.DeploymentTarget.Spec.ArtifactType {
			if err := restoreCleanupTarget(ctx, environment); err != nil {
				return err
			}
			break
		}
	}
	return wait.PollUntilContextCancel(ctx, scenarioPollInterval, true, func(ctx context.Context) (bool, error) {
		pending := &konfidence.ArtifactDeploymentList{}
		if err := environment.Client.List(ctx, pending, client.InNamespace(environment.Namespace.Name)); err != nil {
			return false, fmt.Errorf("cannot observe ArtifactDeployment cleanup")
		}
		return len(pending.Items) == 0, nil
	})
}

func restoreCleanupTarget(ctx context.Context, environment *Environment) error {
	preset := environment.Inputs.DeploymentTarget
	key := client.ObjectKey{Name: preset.Name, Namespace: environment.Namespace.Name}
	current := &konfidence.DeploymentTarget{}
	err := environment.Client.Get(ctx, key, current)
	if apierrors.IsNotFound(err) {
		restored := preset.DeepCopy()
		restored.ObjectMeta = fixtureMetadata(preset.ObjectMeta, key.Namespace)
		restored.Status = konfidence.DeploymentTargetStatus{}
		if err := environment.Client.Create(ctx, restored); err != nil {
			return fmt.Errorf("cannot restore the preset target for artifact cleanup")
		}
		return nil
	}
	if err != nil {
		return fmt.Errorf("cannot read the target during artifact cleanup")
	}
	if current.DeletionTimestamp != nil || current.Spec.ArtifactType != preset.Spec.ArtifactType {
		return fmt.Errorf("original target configuration is unavailable for artifact cleanup")
	}
	if !reflect.DeepEqual(current.Spec.Parameters, preset.Spec.Parameters) {
		current.Spec.Parameters = preset.Spec.DeepCopy().Parameters
		if err := environment.Client.Update(ctx, current); err != nil {
			return fmt.Errorf("cannot restore the preset parameters for artifact cleanup")
		}
	}
	return nil
}
