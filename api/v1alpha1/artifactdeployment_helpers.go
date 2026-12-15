package v1alpha1

import (
	descriptor "github.com/konfidence-project/konfidence/pkg/ocm/descriptor"
	descv2 "ocm.software/open-component-model/bindings/go/descriptor/v2"
)

// DescriptorFromComponent decodes the raw OCM v2 component version descriptor stored on the
// component. Deployers iterate descriptor.Component.Resources to access all resources, their
// access specs, labels, and digests. Call scheme.Convert on resource.Access to obtain a typed
// access spec (e.g. OCIImage, Helm).
func DescriptorFromComponent(component OCMComponent) (descv2.Descriptor, error) {
	return descriptor.FromRaw(component.Descriptor.Raw)
}
