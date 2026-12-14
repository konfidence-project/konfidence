package controller

import (
	"context"

	"github.com/konfidence-project/konfidence/api/v1alpha1"
	"ocm.software/open-component-model/bindings/go/oci/compref"
)

// PermanentError is an OCM failure that retrying the same, immutable version cannot fix. Reason is the Stalled
// reason to report.
type PermanentError struct {
	Reason string
	Err    error
}

func (e *PermanentError) Error() string { return e.Err.Error() }

func (e *PermanentError) Unwrap() error { return e.Err }

//go:generate go run go.uber.org/mock/mockgen -destination=./mocks/mock_ocm_port.go -package=mocks github.com/konfidence-project/konfidence/internal/vectordeployment/internal/controller VectorOcmPort

// VectorOcmPort defines a subset of functionalities from the OCM library.
type VectorOcmPort interface {
	GetVectorDescriptor(ctx context.Context, ref compref.Ref) (VectorDescriptor, error)
	GetArtifactManifestByReference(ctx context.Context, ref compref.Ref) (ArtifactManifest, error)
}

type VectorDescriptor struct {
	References     []compref.Ref
	DescriptorJSON []byte

	// Configuration carries the raw bytes of the optional vector-scoped configuration
	// resource (the OCM resource named "cloud-konfidence-vector-config" on the vector
	// component, produced during vector assembly). The resource is optional and
	// at most one is permitted per vector. The value is nil when the vector descriptor
	// does not declare such a resource. The byte slice is opaque to the controller;
	// downstream consumers (currently the per-landscape vector data service, future)
	// interpret it.
	Configuration []byte
}

type ArtifactManifest struct {
	Type       v1alpha1.ArtifactType
	AllowReuse bool
	Tasks      []TaskManifest
	// DescriptorJSON holds the full OCM v2 component version descriptor JSON.
	// Konfidence-internal resources (artifact manifest, task manifests) are stripped before storage.
	// Use v1alpha1.DescriptorFromComponent to unmarshal and iterate resources by type.
	// Consumers, such as deployers, that import github.com/konfidence-project/konfidence/api/v1alpha1 get it without a new dependency.
	DescriptorJSON []byte
	Repository     []byte
}

type TaskManifest struct {
	Name      string
	Type      string
	DependsOn []string
	Spec      string
}
