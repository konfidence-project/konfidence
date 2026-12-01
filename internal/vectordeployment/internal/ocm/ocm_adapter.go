package ocm

//go:generate go run go.uber.org/mock/mockgen -destination=mocks/mock_ocm_client.go -package=mocks github.com/konfidence-project/konfidence/pkg/ocm/repository Client

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	"github.com/konfidence-project/konfidence/pkg/observability"
	"github.com/konfidence-project/konfidence/pkg/ocm/crypto"
	pkgocm "github.com/konfidence-project/konfidence/pkg/ocm/repository"
	"github.com/konfidence-project/konfidence/pkg/ocm/util"
	"ocm.software/open-component-model/bindings/go/credentials"
	descruntime "ocm.software/open-component-model/bindings/go/descriptor/runtime"
	"ocm.software/open-component-model/bindings/go/oci/compref"
	ocmruntime "ocm.software/open-component-model/bindings/go/runtime"
	ctrl "sigs.k8s.io/controller-runtime"

	"github.com/konfidence-project/konfidence/internal/vectordeployment/internal/controller"
)

// Adapter implements the VectorOcmPort interface.
type Adapter struct {
	client                     pkgocm.Client
	verifier                   crypto.Verifier
	resolver                   credentials.Resolver
	vectorSpecs, artifactSpecs []crypto.SignatureSpec
	metrics                    *observability.Metrics
}

var _ controller.VectorOcmPort = (*Adapter)(nil)

// NewAdapter builds an Adapter from a shared Verifier, a resolver, and two
// spec slices. An empty spec slice disables verification for that code path
// (the shared Verifier no-ops on empty specs).
func NewAdapter(
	ctx context.Context,
	resolver credentials.Resolver,
	verifier crypto.Verifier,
	vectorSpecs, artifactSpecs []crypto.SignatureSpec,
	metrics *observability.Metrics,
) (Adapter, error) {
	ocmClient, err := pkgocm.NewOciClientBuilder().
		WithLogger(ctrl.Log).
		WithResolver(resolver).
		Build(ctx)

	if err != nil {
		return Adapter{}, fmt.Errorf("unable to build ocm client: %w", err)
	}

	return Adapter{
		client:        ocmClient,
		verifier:      verifier,
		resolver:      resolver,
		vectorSpecs:   vectorSpecs,
		artifactSpecs: artifactSpecs,
		metrics:       metrics,
	}, nil
}

// NewAdapterWithClient creates an Adapter using the provided client. Intended for testing.
// Verification is disabled: the verifier is built with no specs, and the empty
// vector/artifact spec slices make every Verify call a no-op.
func NewAdapterWithClient(client pkgocm.Client) Adapter {
	verifier, _ := crypto.NewVerifierBuilder().Build()
	return Adapter{client: client, verifier: verifier, metrics: nil}
}

// NewOCMAdapter creates an Adapter from an already-constructed OCI client,
// resolver, verifier, and signature spec slices. Used when the OCI client is built
// externally (e.g. per-reconcile with a project-scoped resolver).
func NewOCMAdapter(
	client pkgocm.Client,
	resolver credentials.Resolver,
	verifier crypto.Verifier,
	vectorSpecs, artifactSpecs []crypto.SignatureSpec,
) Adapter {
	return Adapter{
		client:        client,
		verifier:      verifier,
		resolver:      resolver,
		vectorSpecs:   vectorSpecs,
		artifactSpecs: artifactSpecs,
	}
}

const (
	konfidenceResourceTypeArtifactManifest     = "cloud.konfidence.artifact.manifest"
	konfidenceResourceTypeArtifactTaskManifest = "cloud.konfidence.artifact.task.manifest"

	resourceClassVectorConfig         = "vector_config"
	resourceClassArtifactManifest     = "artifact_manifest"
	resourceClassArtifactTaskManifest = "artifact_task_manifest"
)

func (a Adapter) GetVectorDescriptor(ctx context.Context, ref compref.Ref) (result controller.VectorDescriptor, err error) {
	started := time.Now()
	descriptor, err := a.client.Get(ctx, ref)
	a.metrics.ObserveDescriptorRequest(observability.ConsumerVectorDeployment, "vector", classifyError(err), time.Since(started))
	if err != nil {
		return controller.VectorDescriptor{},
			fmt.Errorf("unable to get descriptor for component %q version %q: %w", ref.Component, ref.Version, err)
	}

	verifyErr := a.verifier.Verify(ctx, a.resolver, a.vectorSpecs, []*descruntime.Descriptor{&descriptor})
	a.metrics.ObserveSignatureRequest(observability.ConsumerVectorDeployment, "vector", verificationResult(a.vectorSpecs, verifyErr))
	if verifyErr != nil {
		return controller.VectorDescriptor{}, permanent(
			konfidence.VectorDeploymentStalledReasonSignatureVerificationFailed,
			fmt.Errorf("unable to verify ocm descriptor for reference (%s): %w", ref.String(), verifyErr),
		)
	}

	vectorConfigResourceCount := 0
	for i := range descriptor.Component.Resources {
		if descriptor.Component.Resources[i].Name == util.KonfidenceResourceNameVectorConfig {
			vectorConfigResourceCount++
		}
	}

	// Extract the optional, singleton vector-scoped configuration resource and strip it from the descriptor before V2
	// serialization. The resource is a Konfidence-internal concern, not part of the public OCM contract that is later
	// re-read from the persisted JSON, so removing it keeps the V2 representation clean and avoids serialization
	// problems for access types that may not be wired into the runtime registry of every consumer (e.g. tests).
	vectorConfig, prunedResources, err := util.ExtractVectorConfigResource(ctx, a.client, ref, descriptor.Component.Resources)
	if vectorConfigResourceCount == 1 {
		a.metrics.ObserveLocalResourceRead(observability.ConsumerVectorDeployment, resourceClassVectorConfig, classifyError(err), len(vectorConfig))
	}
	if err != nil {
		return controller.VectorDescriptor{}, err
	}

	descriptor.Component.Resources = prunedResources

	// Convert runtime descriptor to v2 and then marshal to JSON.
	// descruntime.Descriptor.MarshalJSON() is intentionally unsupported; ConvertToV2 is required.
	v2Desc, err := descruntime.ConvertToV2(ocmruntime.NewScheme(), &descriptor)
	if err != nil {
		return controller.VectorDescriptor{},
			fmt.Errorf("failed to convert descriptor to v2 for component %q version %q: %w",
				descriptor.Component.Name, descriptor.Component.Version, err)
	}
	v2DescriptorJSON, err := json.Marshal(v2Desc)
	if err != nil {
		return controller.VectorDescriptor{},
			fmt.Errorf("failed to marshal component spec for component %q version %q: %w",
				descriptor.Component.Name, descriptor.Component.Version, err)
	}

	refs := make([]compref.Ref, len(descriptor.Component.References))
	for i, componentRef := range descriptor.Component.References {
		refs[i] = compref.Ref{
			Repository: ref.Repository,
			Component:  componentRef.Component,
			Version:    componentRef.Version,
		}
	}

	return controller.VectorDescriptor{
		References:     refs,
		DescriptorJSON: v2DescriptorJSON,
		Configuration:  vectorConfig,
	}, nil
}

func (a Adapter) readLocalResource(ctx context.Context, ref compref.Ref, resource *descruntime.Resource, class string) ([]byte, error) {
	data, err := util.GetLocalResourceBlob(ctx, a.client, ref, resource)
	a.metrics.ObserveLocalResourceRead(observability.ConsumerVectorDeployment, class, classifyError(err), len(data))
	return data, err
}

// GetArtifactManifestByReference fetches the artifact manifest for the given artifact reference.
func (a Adapter) GetArtifactManifestByReference(ctx context.Context, ref compref.Ref) (result controller.ArtifactManifest, err error) {
	started := time.Now()
	descriptor, err := a.client.Get(ctx, ref)
	a.metrics.ObserveDescriptorRequest(observability.ConsumerVectorDeployment, "artifact", classifyError(err), time.Since(started))
	if err != nil {
		return controller.ArtifactManifest{}, fmt.Errorf("failed to fetch artifact descriptor for %s: %w", ref.String(), err)
	}

	verifyErr := a.verifier.Verify(ctx, a.resolver, a.artifactSpecs, []*descruntime.Descriptor{&descriptor})
	a.metrics.ObserveSignatureRequest(observability.ConsumerVectorDeployment, "artifact", verificationResult(a.artifactSpecs, verifyErr))
	if verifyErr != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return controller.ArtifactManifest{}, ctxErr
		}

		return controller.ArtifactManifest{}, permanent(konfidence.VectorDeploymentStalledReasonSignatureVerificationFailed,
			fmt.Errorf("unable to verify ocm descriptor for reference (%s): %w", ref.String(), verifyErr))
	}

	var konfidenceArtifactManifest *controller.ArtifactManifest
	var taskManifests []controller.TaskManifest
	artifactResources := make([]controller.OCMResource, 0, len(descriptor.Component.Resources))

	var repositoryJSON []byte
	if ref.Repository != nil {
		repositoryJSON, err = json.Marshal(ref.Repository)
		if err != nil {
			return controller.ArtifactManifest{}, permanent(konfidence.VectorDeploymentStalledReasonManifestInvalid,
				fmt.Errorf("failed to marshal repository spec for %s: %w", ref.String(), err))
		}
	}

	for i := range descriptor.Component.Resources {
		if err := ctx.Err(); err != nil {
			return controller.ArtifactManifest{}, err
		}

		resource := &descriptor.Component.Resources[i]

		switch resource.Type {
		case konfidenceResourceTypeArtifactManifest:
			data, err := a.readLocalResource(ctx, ref, resource, resourceClassArtifactManifest)
			if err != nil {
				return controller.ArtifactManifest{}, fmt.Errorf("failed to get manifest blob for resource %s in component %s: %w", resource.Name, ref.String(), err)
			}

			var konfidenceManifestDto struct {
				Type       konfidence.ArtifactType `json:"type"`
				AllowReuse bool                    `json:"allowReuse"`
			}
			if err := util.UnmarshalManifest(data, &konfidenceManifestDto); err != nil {
				return controller.ArtifactManifest{}, permanent(konfidence.VectorDeploymentStalledReasonManifestInvalid,
					fmt.Errorf("failed to unmarshal manifest data for resource %s in component %s: %w", resource.Name, ref.String(), err))
			}

			konfidenceArtifactManifest = &controller.ArtifactManifest{
				Type:       konfidenceManifestDto.Type,
				AllowReuse: konfidenceManifestDto.AllowReuse,
			}

		case konfidenceResourceTypeArtifactTaskManifest:
			data, err := a.readLocalResource(ctx, ref, resource, resourceClassArtifactTaskManifest)
			if err != nil {
				return controller.ArtifactManifest{}, fmt.Errorf("failed to get task manifest blob for resource %s in component %s: %w", resource.Name, ref.String(), err)
			}

			var konfidenceTaskManifestDto struct {
				Name      string          `json:"name"`
				Type      string          `json:"type"`
				DependsOn []string        `json:"dependsOn"`
				Spec      json.RawMessage `json:"spec"`
			}
			if err := util.UnmarshalManifest(data, &konfidenceTaskManifestDto); err != nil {
				return controller.ArtifactManifest{}, permanent(konfidence.VectorDeploymentStalledReasonManifestInvalid,
					fmt.Errorf("failed to unmarshal task manifest data for resource %s in component %s: %w", resource.Name, ref.String(), err))
			}

			taskManifests = append(taskManifests, controller.TaskManifest{
				Name:      konfidenceTaskManifestDto.Name,
				Type:      konfidenceTaskManifestDto.Type,
				DependsOn: konfidenceTaskManifestDto.DependsOn,
				Spec:      string(konfidenceTaskManifestDto.Spec),
			})

		default:
			if resource.Access == nil {
				return controller.ArtifactManifest{}, permanent(konfidence.VectorDeploymentStalledReasonManifestInvalid,
					fmt.Errorf("missing access spec for resource %s in component %s", resource.Name, ref.String()))
			}
			data, err := json.Marshal(resource.Access)
			if err != nil {
				return controller.ArtifactManifest{}, permanent(konfidence.VectorDeploymentStalledReasonManifestInvalid,
					fmt.Errorf("failed to marshal access spec for resource %s in component %s: %w", resource.Name, ref.String(), err))
			}

			labels := make([]controller.OCMLabel, len(resource.Labels))
			for j, l := range resource.Labels {
				labels[j] = controller.OCMLabel{
					Name:    l.Name,
					Value:   l.Value,
					Signing: l.Signing,
					Version: l.Version,
				}
			}
			var digest *controller.OCMDigest
			if resource.Digest != nil {
				digest = &controller.OCMDigest{
					HashAlgorithm:          resource.Digest.HashAlgorithm,
					NormalisationAlgorithm: resource.Digest.NormalisationAlgorithm,
					Value:                  resource.Digest.Value,
				}
			}

			artifactResources = append(artifactResources, controller.OCMResource{
				Name:    resource.Name,
				Type:    resource.Type,
				Content: data,
				Labels:  labels,
				Digest:  digest,
			})
		}
	}

	if konfidenceArtifactManifest == nil {
		return controller.ArtifactManifest{}, permanent(konfidence.VectorDeploymentStalledReasonManifestMissing,
			fmt.Errorf("no artifact manifest found in component %s", ref.String()))
	}

	konfidenceArtifactManifest.Tasks = taskManifests
	konfidenceArtifactManifest.Resources = artifactResources
	konfidenceArtifactManifest.Repository = repositoryJSON

	return *konfidenceArtifactManifest, nil
}

func permanent(reason string, err error) error {
	return &controller.PermanentError{Reason: reason, Err: err}
}

func classifyError(err error) string {
	switch {
	case err == nil:
		return "success"
	case errors.Is(err, context.Canceled):
		return "canceled"
	case errors.Is(err, context.DeadlineExceeded):
		return "timeout"
	case errors.Is(err, pkgocm.ErrNotFound):
		return "not_found"
	case errors.Is(err, pkgocm.ErrInvalidComponentReference):
		return "invalid_reference"
	default:
		return "error"
	}
}

func verificationResult(specs []crypto.SignatureSpec, err error) string {
	if len(specs) == 0 {
		return "skipped"
	}
	if err != nil {
		return "failure"
	}
	return "success"
}
