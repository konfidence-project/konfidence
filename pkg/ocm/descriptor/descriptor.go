// Package descriptor is the codec for the OCM component descriptor that an ArtifactDeployment carries in
// spec.component.descriptor.
//
// Core writes the field with [Encode] once it has verified the signatures of the component version. A deployer
// reads it back with [FromComponent] and works on the same model the OCM bindings use everywhere else:
//
//	desc, err := descriptor.FromComponent(artifactDeployment.Spec.Component)
//	if err != nil {
//	    return err
//	}
//	for _, resource := range desc.Component.Resources {
//	    if resource.Type != "helmChart" {
//	        continue // not part of this deployer's packaging contract
//	    }
//	    // fetch resource.Access and check the content against resource.Digest
//	}
//
// # What a signature covers
//
// A verified descriptor does not make every field trustworthy. OCM signs the normalised descriptor, and
// jsonNormalisation/v4alpha1 keeps the name, version, type, relation, extra identity and digest of a resource and
// those of its labels that set signing. It leaves out the access specification, source references and all other
// labels. A deployer that relies on the signature checks fetched content against resource.Digest and makes no
// decision on an unsigned label or on where the content came from.
//
// # Fidelity
//
// The wire form is the OCM descriptor schema v2 as JSON. Encode and Decode add, drop and rewrite nothing, so a
// decoded descriptor normalises to the digest its signatures were created over and pkg/ocm/crypto can verify it
// again. The Kubernetes API server reorders object keys and reformats numbers when it stores the object. The
// signatures survive that because OCM signs the canonical JSON form, which depends on neither.
//
// The descriptor is complete. It includes the Konfidence artifact and task manifests next to the resources a
// deployer cares about, so a deployer selects resources by type and ignores the ones it does not know.
package descriptor

import (
	"encoding/json"
	"errors"
	"fmt"

	descruntime "ocm.software/open-component-model/bindings/go/descriptor/runtime"
	descv2 "ocm.software/open-component-model/bindings/go/descriptor/v2"
	ocmruntime "ocm.software/open-component-model/bindings/go/runtime"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
)

// schemaVersion is the OCM descriptor schema of the wire form.
const schemaVersion = "v2"

// ErrIdentityMismatch reports that a descriptor describes another component version than the OCMComponent
// that carries it.
var ErrIdentityMismatch = errors.New("component descriptor does not match the component identity")

// scheme renders access and repository specs as raw JSON. The set of access types is open, a deployer may define
// its own, so unknown types pass through instead of failing the conversion.
var scheme = ocmruntime.NewScheme(ocmruntime.WithAllowUnknown())

// Encode returns desc in its wire form. It does not modify desc.
func Encode(desc *descruntime.Descriptor) ([]byte, error) {
	v2, err := descruntime.ConvertToV2(scheme, desc)
	if err != nil {
		return nil, fmt.Errorf("convert component descriptor to schema v2: %w", err)
	}
	if err := check(v2); err != nil {
		return nil, err
	}
	data, err := json.Marshal(v2)
	if err != nil {
		return nil, fmt.Errorf("marshal component descriptor: %w", err)
	}
	return data, nil
}

// Decode parses the wire form written by [Encode]. It does not verify signatures.
func Decode(data []byte) (*descruntime.Descriptor, error) {
	if len(data) == 0 {
		return nil, errors.New("component descriptor is missing")
	}
	var v2 descv2.Descriptor
	if err := json.Unmarshal(data, &v2); err != nil {
		return nil, fmt.Errorf("unmarshal component descriptor: %w", err)
	}
	if err := check(&v2); err != nil {
		return nil, err
	}
	desc, err := descruntime.ConvertFromV2(&v2)
	if err != nil {
		return nil, fmt.Errorf("convert component descriptor from schema v2: %w", err)
	}
	return desc, nil
}

// check rejects what is not a schema v2 descriptor of a component version. Encode and Decode share it, so core
// never writes a descriptor that a deployer refuses to read.
func check(v2 *descv2.Descriptor) error {
	if v2.Meta.Version != schemaVersion {
		return fmt.Errorf("component descriptor has schema version %q, want %q", v2.Meta.Version, schemaVersion)
	}
	if v2.Component.Name == "" || v2.Component.Version == "" {
		return errors.New("component descriptor has no component name or version")
	}
	return nil
}

// FromComponent decodes the descriptor of an ArtifactDeployment's spec.component. It returns [ErrIdentityMismatch]
// when the descriptor describes another component version than component names, so a deployer never acts on a
// descriptor that disagrees with the identity it reports and fetches by.
func FromComponent(component konfidence.OCMComponent) (*descruntime.Descriptor, error) {
	desc, err := Decode(component.Descriptor.Raw)
	if err != nil {
		return nil, err
	}
	if desc.Component.Name != component.Name ||
		(component.Version != "" && desc.Component.Version != component.Version) {
		return nil, fmt.Errorf("%w: descriptor is %s:%s, component is %s:%s", ErrIdentityMismatch,
			desc.Component.Name, desc.Component.Version, component.Name, component.Version)
	}
	return desc, nil
}
