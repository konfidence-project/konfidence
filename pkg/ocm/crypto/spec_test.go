package crypto

import (
	"crypto"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	konfidence "github.com/konfidence-project/konfidence/api/v1alpha1"
	norm "ocm.software/open-component-model/bindings/go/descriptor/normalisation/json/v4alpha1"
	rsav1alpha1 "ocm.software/open-component-model/bindings/go/rsa/signing/v1alpha1"
)

var _ = Describe("SpecsFromSignatures", func() {
	DescribeTable("converts []Signature into []SignatureSpec",
		func(sigs []konfidence.Signature, expected []SignatureSpec) {
			Expect(SpecsFromSignatures(sigs)).To(Equal(expected))
		},
		Entry("returns []SignatureSpec{} when nil", nil, []SignatureSpec{}),
		Entry("returns []SignatureSpec{} when empty", []konfidence.Signature{}, []SignatureSpec{}),
		Entry("single signature with defaults",
			[]konfidence.Signature{{Name: "sig-a"}},
			[]SignatureSpec{
				{
					Name:                   "sig-a",
					Algorithm:              rsav1alpha1.AlgorithmRSASSAPSS,
					MediaType:              rsav1alpha1.MediaTypePEM,
					HashAlgorithm:          crypto.SHA256.String(),
					NormalisationAlgorithm: norm.Algorithm,
					Issuer:                 nil,
				},
			},
		),
		Entry("single signature with all fields overridden",
			[]konfidence.Signature{{
				Name:                   "sig-b",
				Algorithm:              new("RSA_FANCY"),
				SignatureMediaType:     new("myMediaType"),
				HashAlgorithm:          new("SHA256"),
				NormalisationAlgorithm: new("my_norm"),
				Issuer:                 new("my_issuer"),
			}},
			[]SignatureSpec{{
				Name:                   "sig-b",
				Algorithm:              "RSA_FANCY",
				MediaType:              "myMediaType",
				HashAlgorithm:          "SHA256",
				NormalisationAlgorithm: "my_norm",
				Issuer:                 new("my_issuer"),
			}},
		),
		Entry("multiple signatures",
			[]konfidence.Signature{
				{Name: "sig-1"},
				{Name: "sig-2", Issuer: new("CN=ca2")},
			},
			[]SignatureSpec{
				DefaultSignatureSpec("sig-1", nil),
				DefaultSignatureSpec("sig-2", new("CN=ca2")),
			},
		),
	)
})

var _ = Describe("OCMCryptoConfig accessors", func() {
	It("SigningSpecs returns nil when cfg is nil", func() {
		var cfg *konfidence.OCMCryptoConfig
		Expect(cfg.SigningSpecs()).To(BeNil())
	})

	It("VectorVerificationSpecs returns nil when cfg is nil", func() {
		var cfg *konfidence.OCMCryptoConfig
		Expect(cfg.VectorVerificationSpecs()).To(BeNil())
	})

	It("ArtifactVerificationSpecs returns nil when cfg is nil", func() {
		var cfg *konfidence.OCMCryptoConfig
		Expect(cfg.ArtifactVerificationSpecs()).To(BeNil())
	})

	It("SigningSpecs returns SigningSignatures", func() {
		cfg := &konfidence.OCMCryptoConfig{
			SigningSignatures: []konfidence.Signature{{Name: "sign-a"}},
		}
		Expect(SpecsFromSignatures(cfg.SigningSpecs())).To(Equal(
			[]SignatureSpec{DefaultSignatureSpec("sign-a", nil)},
		))
	})

	It("VectorVerificationSpecs returns VectorVerificationSignatures", func() {
		cfg := &konfidence.OCMCryptoConfig{
			VectorVerificationSignatures: []konfidence.Signature{{Name: "vec-verify-a"}},
		}
		Expect(SpecsFromSignatures(cfg.VectorVerificationSpecs())).To(Equal(
			[]SignatureSpec{DefaultSignatureSpec("vec-verify-a", nil)},
		))
	})

	It("ArtifactVerificationSpecs returns ArtifactVerificationSignatures", func() {
		cfg := &konfidence.OCMCryptoConfig{
			ArtifactVerificationSignatures: []konfidence.Signature{{Name: "art-verify-a"}},
		}
		Expect(SpecsFromSignatures(cfg.ArtifactVerificationSpecs())).To(Equal(
			[]SignatureSpec{DefaultSignatureSpec("art-verify-a", nil)},
		))
	})

	It("signing and verification specs are independent", func() {
		cfg := &konfidence.OCMCryptoConfig{
			SigningSignatures:              []konfidence.Signature{{Name: "sign-only"}},
			VectorVerificationSignatures:   []konfidence.Signature{{Name: "vec-verify-only"}},
			ArtifactVerificationSignatures: []konfidence.Signature{{Name: "art-verify-only"}},
		}
		Expect(cfg.SigningSpecs()).To(HaveLen(1))
		Expect(cfg.SigningSpecs()[0].Name).To(Equal("sign-only"))
		Expect(cfg.VectorVerificationSpecs()).To(HaveLen(1))
		Expect(cfg.VectorVerificationSpecs()[0].Name).To(Equal("vec-verify-only"))
		Expect(cfg.ArtifactVerificationSpecs()).To(HaveLen(1))
		Expect(cfg.ArtifactVerificationSpecs()[0].Name).To(Equal("art-verify-only"))
	})
})
