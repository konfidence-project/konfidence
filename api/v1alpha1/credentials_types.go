package v1alpha1

// OCMCryptoConfig consolidates all OCM-layer security concerns for a resource:
// registry access credentials, signing keys, and verification keys.
// All referenced Secrets must be in the same namespace as the holding resource.
// Omitting OCMCryptoConfig entirely runs the OCM client unauthenticated with signing
// and verification disabled, which is suitable for public registries.
//
// Project-level OCMCryptoConfig is the authoritative source for all landscapes within
// that project. Landscapes access the project namespace Secrets directly — no
// cross-namespace Secret copying is required.
type OCMCryptoConfig struct {
	// RegistrySecret names the Secret in the same namespace that holds OCM
	// registry credentials. The Secret must contain either a `.ocmconfig` key
	// (OCM native format) or a `.dockerconfigjson` key (OCI/Docker format).
	// When omitted, the OCM client runs unauthenticated.
	// +optional
	RegistrySecret *SecretRef `json:"registrySecret,omitempty"`

	// SigningKeySecret names the Secret in the same namespace that holds the
	// private key(s) used to sign vectors on assembly. The Secret must contain
	// PEM-encoded RSA private keys. When omitted, signing is disabled.
	// Only meaningful on VectorTemplate; ignored on Project.
	// +optional
	SigningKeySecret *SecretRef `json:"signingKeySecret,omitempty"`

	// VerificationKeySecret names the Secret in the same namespace that holds
	// the public key(s) used to verify artifact and vector signatures. The
	// Secret must contain PEM-encoded RSA public keys or certificates. When
	// omitted, signature verification is disabled.
	// +optional
	VerificationKeySecret *SecretRef `json:"verificationKeySecret,omitempty"`

	// SigningSignatures lists the named signature configurations used when
	// signing vectors on assembly. Each entry pins algorithm, media type, hash,
	// normalisation, and issuer for one named signature. When omitted, signing
	// is disabled regardless of SigningKeySecret.
	// Only meaningful on VectorTemplate; ignored on Project.
	// +optional
	// +kubebuilder:validation:MaxItems=16
	SigningSignatures []Signature `json:"signingSignatures,omitempty"`

	// VerificationSignatures lists the named signature configurations used when
	// verifying artifacts and vectors. Each entry pins the expected algorithm,
	// media type, hash, normalisation, and issuer for one named signature. When
	// omitted, verification is disabled regardless of VerificationKeySecret.
	// +optional
	// +kubebuilder:validation:MaxItems=16
	VerificationSignatures []Signature `json:"verificationSignatures,omitempty"`
}

// SigningSpecs returns the signature specs used for signing, or nil if signing is not configured.
func (c *OCMCryptoConfig) SigningSpecs() []Signature {
	if c == nil {
		return nil
	}
	return c.SigningSignatures
}

// VerificationSpecs returns the signature specs used for verification, or nil if verification is not configured.
func (c *OCMCryptoConfig) VerificationSpecs() []Signature {
	if c == nil {
		return nil
	}
	return c.VerificationSignatures
}

// SecretRef references a Secret by name within the same namespace as the holding resource.
type SecretRef struct {
	// Name is the name of the Secret.
	// +kubebuilder:validation:MinLength=1
	Name string `json:"name"`
}
