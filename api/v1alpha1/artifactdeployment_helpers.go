package v1alpha1

import (
	"encoding/json"
	"fmt"

	descv2 "ocm.software/open-component-model/bindings/go/descriptor/v2"
)

// ResourceFromDescriptor finds the first resource with the given type in the OCM component version
// descriptor stored in component.Descriptor. The returned resource carries the full OCM v2 Resource
// including its Access spec, Labels, and Digest. Deployers call scheme.Convert on resource.Access to
// obtain a typed access spec (e.g. OCIImage, Helm).
func ResourceFromDescriptor(component OCMComponent, resourceType string) (*descv2.Resource, error) {
	if len(component.Descriptor.Raw) == 0 {
		return nil, fmt.Errorf("component %q has no descriptor", component.Name)
	}

	var descriptor descv2.Descriptor
	if err := json.Unmarshal(component.Descriptor.Raw, &descriptor); err != nil {
		return nil, fmt.Errorf("failed to unmarshal descriptor for component %q: %w", component.Name, err)
	}

	for i := range descriptor.Component.Resources {
		if descriptor.Component.Resources[i].Type == resourceType {
			return &descriptor.Component.Resources[i], nil
		}
	}

	return nil, fmt.Errorf("no resource of type %q found in component %q", resourceType, component.Name)
}
