package controlplane

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/proto"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

// proofCase is one promotion with its approval, and who signs each.
type proofCase struct {
	promotion       *deployv1.Promotion
	gate            *deployv1.CentralGateResult
	promotionSigner seal.Signer
	gateSigner      seal.Signer
}

var _ = Describe("ControlPlane", func() {
	var w *testWorld

	BeforeEach(func() {
		w = newTestWorld()
	})

	Describe("Promote", func() {
		// D-114: the signer signs an intent only with proof of the promotion.
		DescribeTable("with a proof",
			func(change func(c *proofCase, w *testWorld), match types.GomegaMatcher) {
				c := &proofCase{
					promotion:       &deployv1.Promotion{PromotionId: "prm_1", ReleaseManifestDigest: w.release, RingId: testRing, StartedBy: "usr_dev"},
					gate:            &deployv1.CentralGateResult{PromotionId: "prm_1", RingId: testRing, Name: "manual-approval", Outcome: deployv1.GateOutcome_GATE_OUTCOME_PASSED, SetBy: "usr_app"},
					promotionSigner: w.developer,
					gateSigner:      w.approver,
				}
				change(c, w)
				promotion, err := c.promotionSigner.Sign(seal.TypePromotion, c.promotion)
				Expect(err).ToNot(HaveOccurred())
				gate, err := c.gateSigner.Sign(seal.TypeGateResult, c.gate)
				Expect(err).ToNot(HaveOccurred())

				Expect(w.cp.Promote(promotion, gate)).To(match)
			},
			Entry("that is complete", func(*proofCase, *testWorld) {}, Succeed()),
			Entry("signed with a key the signer does not know", func(c *proofCase, w *testWorld) {
				c.promotionSigner = w.stranger
			}, MatchError(ErrProof)),
			Entry("whose starter approved it themself", func(c *proofCase, w *testWorld) {
				c.gate.SetBy, c.gateSigner = "usr_dev", w.developer
			}, MatchError(ErrProof)),
			Entry("whose gate failed", func(c *proofCase, _ *testWorld) {
				c.gate.Outcome = deployv1.GateOutcome_GATE_OUTCOME_FAILED
			}, MatchError(ErrProof)),
			Entry("whose approval belongs to another promotion", func(c *proofCase, _ *testWorld) {
				c.gate.PromotionId = "prm_2"
			}, MatchError(ErrProof)),
			Entry("for a release that nobody built", func(c *proofCase, _ *testWorld) {
				c.promotion.ReleaseManifestDigest = "sha256:0000"
			}, MatchError(ErrProof)),
		)
	})

	Describe("Sync", func() {
		sync := func(req *deployv1.SyncRequest) error {
			_, err := w.cp.Sync(context.Background(), req)
			return err
		}

		Context("with a rising attestation counter", func() {
			It("keeps the newest header", func() {
				Expect(sync(w.attestation(1))).To(Succeed())
				Expect(sync(w.attestation(2))).To(Succeed())
				Expect(w.cp.Attested(testLandscape).GetSequence()).To(BeEquivalentTo(2))
			})
		})

		// D-037: two counters that only rise stop replays.
		Context("with an attestation it saw before", func() {
			It("rejects the replay", func() {
				first := w.attestation(1)
				Expect(sync(first)).To(Succeed())

				err := sync(first)
				Expect(err).To(MatchError(ErrReplay))
				Expect(status.Code(err)).To(Equal(codes.FailedPrecondition))
			})
		})

		Context("with a leaf that changed after signing", func() {
			It("rejects the attestation", func() {
				entry, err := proto.Marshal(&deployv1.SlotEntry{SlotId: "slot_1", Status: deployv1.SlotStatus_SLOT_STATUS_FAILED})
				Expect(err).ToNot(HaveOccurred())
				req := w.attestation(1, &deployv1.Leaf{Content: &deployv1.Leaf_Disclosed{Disclosed: &deployv1.Disclosed{Salt: []byte("salt"), Entry: entry}}})
				applied, err := proto.Marshal(&deployv1.SlotEntry{SlotId: "slot_1", Status: deployv1.SlotStatus_SLOT_STATUS_APPLIED})
				Expect(err).ToNot(HaveOccurred())
				req.Leaves[0].GetDisclosed().Entry = applied

				Expect(sync(req)).To(MatchError(ContainSubstring("signed root")))
			})
		})

		// R-043: an operator can redact a slot, and the signature still holds.
		Context("with a slot that the operator redacted", func() {
			It("accepts the attestation", func() {
				req := w.attestation(1,
					&deployv1.Leaf{Content: &deployv1.Leaf_Disclosed{Disclosed: &deployv1.Disclosed{Salt: []byte("salt a"), Entry: []byte("entry a")}}},
					&deployv1.Leaf{Content: &deployv1.Leaf_Disclosed{Disclosed: &deployv1.Disclosed{Salt: []byte("salt b"), Entry: []byte("entry b")}}},
				)
				hidden := req.Leaves[1].GetDisclosed()
				req.Leaves[1] = &deployv1.Leaf{Content: &deployv1.Leaf_RedactedDigest{RedactedDigest: seal.Leaf(hidden.GetSalt(), hidden.GetEntry())}}

				Expect(sync(req)).To(Succeed())
			})
		})

		Context("with a key of another landscape", func() {
			It("rejects the attestation", func() {
				req := w.attestation(1)
				other := seal.NewSigner("lsc_2/1")
				req.Attestation = other.SignBytes(seal.TypeAttestation, req.GetAttestation().GetPayload())

				Expect(sync(req)).To(MatchError(seal.ErrSignature))
			})
		})
	})
})
