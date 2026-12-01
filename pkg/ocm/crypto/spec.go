package crypto

import (
	"crypto"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	norm "ocm.software/open-component-model/bindings/go/descriptor/normalisation/json/v4alpha1"
	rsav1alpha1 "ocm.software/open-component-model/bindings/go/rsa/signing/v1alpha1"
)

// SignatureSpec pins the complete cryptographic policy for one named signature.
// Construct via NewSignatureSpec or DefaultSignatureSpec.
type SignatureSpec struct {
	// Name is the OCM signature name matched against the descriptor.
	Name string
	// Algorithm is the RSA signing algorithm.
	Algorithm rsav1alpha1.SignatureAlgorithm
	// MediaType is the signature encoding format.
	MediaType string
	// HashAlgorithm is the hash function used to produce the content digest.
	HashAlgorithm string
	// NormalisationAlgorithm is the serialization normalization algorithm.
	NormalisationAlgorithm string
	// Issuer is the expected certificate issuer DN.
	Issuer *string
}

// NewSignatureSpec constructs a SignatureSpec from the given parameters.
func NewSignatureSpec(
	name string,
	algorithm rsav1alpha1.SignatureAlgorithm,
	mediaType string,
	hashAlgorithm string,
	normalisationAlgorithm string,
	issuer *string,
) SignatureSpec {
	return SignatureSpec{
		Name:                   name,
		Algorithm:              algorithm,
		MediaType:              mediaType,
		HashAlgorithm:          hashAlgorithm,
		NormalisationAlgorithm: normalisationAlgorithm,
		Issuer:                 issuer,
	}
}

// DefaultSignatureSpec returns a SignatureSpec with secure defaults:
//   - Algorithm:              RSASSA-PSS
//   - MediaType:              application/x-pem-file (PEM)
//   - HashAlgorithm:          SHA-256
//   - NormalisationAlgorithm: jsonNormalisation/v4alpha1
func DefaultSignatureSpec(name string, issuer *string) SignatureSpec {
	return NewSignatureSpec(
		name,
		rsav1alpha1.AlgorithmRSASSAPSS,
		rsav1alpha1.MediaTypePEM,
		crypto.SHA256.String(),
		norm.Algorithm,
		issuer,
	)
}

// SpecsFromSignatures converts a []konfidence.Signature into []SignatureSpec.
// Returns an empty slice if signatures is empty — a Signer or Verifier called
// with empty specs is a no-op.
func SpecsFromSignatures(signatures []konfidence.Signature) []SignatureSpec {
	if len(signatures) == 0 {
		return []SignatureSpec{}
	}
	specs := make([]SignatureSpec, len(signatures))
	for i, sig := range signatures {
		specs[i] = NewSignatureSpecFromV1alpha1(sig)
	}
	return specs
}

// SpecsFromOCMCryptoConfig extracts []SignatureSpec from an *konfidence.OCMCryptoConfig.
// Returns an empty slice if cfg is nil or cfg.ArtifactVerificationSignatures is empty.
//
// Deprecated: call SpecsFromSignatures(cfg.ArtifactVerificationSpecs()) or
// SpecsFromSignatures(cfg.VectorVerificationSpecs()) directly for clarity.
func SpecsFromOCMCryptoConfig(cfg *konfidence.OCMCryptoConfig) []SignatureSpec {
	if cfg == nil {
		return []SignatureSpec{}
	}
	return SpecsFromSignatures(cfg.ArtifactVerificationSignatures)
}

// NewSignatureSpecFromV1alpha1 constructs a SignatureSpec from a konfidence.Signature.
// It takes a DefaultSignatureSpec as a base and overrides any corresponding fields that are set on the input konfidence.Signature.
func NewSignatureSpecFromV1alpha1(signature konfidence.Signature) SignatureSpec {
	spec := DefaultSignatureSpec(signature.Name, signature.Issuer)
	if signature.Algorithm != nil {
		spec.Algorithm = rsav1alpha1.SignatureAlgorithm(*signature.Algorithm)
	}
	if signature.SignatureMediaType != nil {
		spec.MediaType = *signature.SignatureMediaType
	}
	if signature.HashAlgorithm != nil {
		spec.HashAlgorithm = *signature.HashAlgorithm
	}
	if signature.NormalisationAlgorithm != nil {
		spec.NormalisationAlgorithm = *signature.NormalisationAlgorithm
	}
	return spec
}
