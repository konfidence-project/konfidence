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

	It("VerificationSpecs returns nil when cfg is nil", func() {
		var cfg *konfidence.OCMCryptoConfig
		Expect(cfg.VerificationSpecs()).To(BeNil())
	})

	It("SigningSpecs returns SigningSignatures", func() {
		cfg := &konfidence.OCMCryptoConfig{
			SigningSignatures: []konfidence.Signature{{Name: "sign-a"}},
		}
		Expect(SpecsFromSignatures(cfg.SigningSpecs())).To(Equal(
			[]SignatureSpec{DefaultSignatureSpec("sign-a", nil)},
		))
	})

	It("VerificationSpecs returns VerificationSignatures", func() {
		cfg := &konfidence.OCMCryptoConfig{
			VerificationSignatures: []konfidence.Signature{{Name: "verify-a"}},
		}
		Expect(SpecsFromSignatures(cfg.VerificationSpecs())).To(Equal(
			[]SignatureSpec{DefaultSignatureSpec("verify-a", nil)},
		))
	})

	It("SigningSpecs and VerificationSpecs are independent", func() {
		cfg := &konfidence.OCMCryptoConfig{
			SigningSignatures:      []konfidence.Signature{{Name: "sign-only"}},
			VerificationSignatures: []konfidence.Signature{{Name: "verify-only"}},
		}
		Expect(cfg.SigningSpecs()).To(HaveLen(1))
		Expect(cfg.SigningSpecs()[0].Name).To(Equal("sign-only"))
		Expect(cfg.VerificationSpecs()).To(HaveLen(1))
		Expect(cfg.VerificationSpecs()[0].Name).To(Equal("verify-only"))
	})
})
