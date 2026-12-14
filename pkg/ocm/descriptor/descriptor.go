package descriptor

import (
	"encoding/json"
	"fmt"

	descv2 "ocm.software/open-component-model/bindings/go/descriptor/v2"
)

// FromRaw unmarshals a raw OCM v2 component version descriptor JSON blob into a descv2.Descriptor.
// Deployers iterate descriptor.Component.Resources to locate resources by type and obtain their
// access specs. Call scheme.Convert on resource.Access to obtain a typed access spec (e.g. OCIImage, Helm).
func FromRaw(raw []byte) (descv2.Descriptor, error) {
	if len(raw) == 0 {
		return descv2.Descriptor{}, fmt.Errorf("descriptor is empty")
	}

	var descriptor descv2.Descriptor
	if err := json.Unmarshal(raw, &descriptor); err != nil {
		return descv2.Descriptor{}, fmt.Errorf("failed to unmarshal descriptor: %w", err)
	}

	return descriptor, nil
}
