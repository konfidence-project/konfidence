package bridge

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/types"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"gopkg.in/yaml.v3"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

var _ = Describe("Bridge", func() {
	var w *testWorld

	BeforeEach(func() {
		w = newTestWorld()
	})

	Describe("Sync", func() {
		Context("with a promoted release", func() {
			It("applies the release and attests it", func() {
				release := w.promote(7)
				b := New(w.cfg)
				rounds(b, 2)

				Expect(b.Entries()).To(HaveLen(1))
				Expect(b.Entries()[0].GetStatus()).To(Equal(deployv1.SlotStatus_SLOT_STATUS_APPLIED))
				Expect(b.Entries()[0].GetReleaseManifestDigest()).To(Equal(release))
				head := w.cp.Attested(testLandscape)
				Expect(head.GetSequence()).To(BeEquivalentTo(2))
				Expect(head.GetDeviatingSlots()).To(BeZero())
				Expect(head.GetIntentDigest()).ToNot(BeEmpty())
			})
		})

		// D-077: the landscape policy wins over the values of the project.
		Context("with values in the landscape policy", func() {
			It("hands the engine the merged values and attests both digests", func() {
				w.cfg.Policy = []byte("limits:\n  memory: 384Mi\n")
				var handed map[string]any
				w.cfg.Engine = func(_ context.Context, r Release) ([]byte, error) {
					raw, err := readFile(r.ValuesPath)
					Expect(err).ToNot(HaveOccurred())
					Expect(yaml.Unmarshal(raw, &handed)).To(Succeed())
					return nil, nil
				}
				w.promote(7)
				b := New(w.cfg)
				rounds(b, 1)

				Expect(handed).To(Equal(map[string]any{"limits": map[string]any{"memory": "384Mi"}, "replicas": 1}))
				entry := b.Entries()[0]
				Expect(entry.GetEffectiveValuesDigest()).ToNot(Equal(entry.GetDeliveredValuesDigest()))
			})
		})

		// Grant decision: cluster-wide resources always need the admin's approval.
		Context("with a chart that renders cluster-wide resources", func() {
			BeforeEach(func() {
				w.cfg.Engine = func(context.Context, Release) ([]byte, error) {
					return []byte("kind: ClusterRole\n---\nkind: Deployment\n"), nil
				}
				w.promote(7)
			})

			It("refuses the slot without the approval of the admin", func() {
				b := New(w.cfg)
				rounds(b, 2)

				Expect(b.Entries()[0].GetStatus()).To(Equal(deployv1.SlotStatus_SLOT_STATUS_REFUSED))
				Expect(b.Entries()[0].GetGates()[0].GetName()).To(Equal(gateClusterWide))
				Expect(w.cp.Attested(testLandscape).GetDeviatingSlots()).To(BeEquivalentTo(1))
			})

			It("applies the slot with the approval and reports the gate", func() {
				w.cfg.ApproveClusterWide = true
				b := New(w.cfg)
				rounds(b, 1)

				Expect(b.Entries()[0].GetStatus()).To(Equal(deployv1.SlotStatus_SLOT_STATUS_APPLIED))
				Expect(b.Entries()[0].GetGates()[0].GetOutcome()).To(Equal(deployv1.GateOutcome_GATE_OUTCOME_PASSED))
			})
		})

		// D-115: a move to an older release needs an approval on the landscape.
		Context("with an intent that moves a slot to an older release", func() {
			var newer string

			BeforeEach(func() {
				newer = w.promote(7)
			})

			It("keeps the newer release without the approval", func() {
				b := New(w.cfg)
				rounds(b, 1)
				w.promote(6)
				rounds(b, 1)

				Expect(b.Entries()[0].GetStatus()).To(Equal(deployv1.SlotStatus_SLOT_STATUS_REFUSED))
				Expect(b.Entries()[0].GetReleaseManifestDigest()).To(Equal(newer))
				Expect(b.Entries()[0].GetGates()[0].GetName()).To(Equal(gateDowngrade))
			})

			It("applies the older release with the approval", func() {
				w.cfg.ApproveDowngrade = true
				b := New(w.cfg)
				rounds(b, 1)
				older := w.promote(6)
				rounds(b, 1)

				Expect(b.Entries()[0].GetStatus()).To(Equal(deployv1.SlotStatus_SLOT_STATUS_APPLIED))
				Expect(b.Entries()[0].GetReleaseManifestDigest()).To(Equal(older))
			})
		})

		Context("with an intent that another key signed", func() {
			It("returns an error and applies nothing", func() {
				w.promote(7)
				other := seal.NewSigner("intent of somebody else")
				w.cfg.Intent = seal.Keyring{"intent": other.Public()}
				b := New(w.cfg)

				Expect(b.Sync(context.Background())).To(MatchError(seal.ErrSignature))
				Expect(b.Entries()).To(BeEmpty())
			})
		})

		// D-110: the bundle signature is checked before anything is applied.
		Context("with a release manifest that another key signed", func() {
			It("reports the slot as failed and never calls the engine", func() {
				w.promote(7)
				other := seal.NewSigner("bundle of somebody else")
				w.cfg.Bundle = seal.Keyring{"bundle": other.Public()}
				called := false
				w.cfg.Engine = func(context.Context, Release) ([]byte, error) {
					called = true
					return nil, nil
				}
				b := New(w.cfg)
				rounds(b, 1)

				Expect(b.Entries()[0].GetStatus()).To(Equal(deployv1.SlotStatus_SLOT_STATUS_FAILED))
				Expect(called).To(BeFalse())
			})
		})
	})

	// The control plane wraps its errors, and the code must still cross the wire.
	Describe("the gRPC transport", func() {
		It("carries the status code of a replayed attestation", func() {
			req, err := New(w.cfg).attest()
			Expect(err).ToNot(HaveOccurred())
			_, err = w.cfg.Client.Sync(context.Background(), req)
			Expect(err).ToNot(HaveOccurred())

			_, err = w.cfg.Client.Sync(context.Background(), req)
			Expect(status.Code(err)).To(Equal(codes.FailedPrecondition))
		})
	})

	// D-038: the intent names each file by digest.
	DescribeTable("checkFile",
		func(data string, match types.GomegaMatcher) {
			ref := &deployv1.FileRef{Digest: seal.Digest([]byte("chart bytes")), Size: 11}
			Expect(checkFile(ref, []byte(data))).To(match)
		},
		Entry("the file the intent names", "chart bytes", Succeed()),
		Entry("a file with one changed byte", "chart bytez", MatchError(ContainSubstring("digest"))),
		Entry("a file that is too short", "chart", MatchError(ContainSubstring("size"))),
	)
})
