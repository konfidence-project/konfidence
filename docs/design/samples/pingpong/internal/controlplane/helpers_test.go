package controlplane

import (
	"time"

	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/proto"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

const (
	testLandscape = "lsc_1"
	testRing      = "ring_dev"
)

type testWorld struct {
	cp        *ControlPlane
	developer seal.Signer
	approver  seal.Signer
	stranger  seal.Signer
	landscape seal.Signer
	release   string
}

func newTestWorld() *testWorld {
	w := &testWorld{
		developer: seal.NewSigner("usr_dev/key/1"),
		approver:  seal.NewSigner("usr_app/key/1"),
		stranger:  seal.NewSigner("usr_dev/key/9"),
		landscape: seal.NewSigner(testLandscape + "/1"),
	}
	cp, err := New(Config{
		Bundle: seal.NewSigner("bundle"), Intent: seal.NewSigner("intent"), Log: seal.NewSigner("log"),
		LogID:      "org_1",
		People:     seal.Keyring{w.developer.ID: w.developer.Public(), w.approver.ID: w.approver.Public()},
		Landscapes: seal.Keyring{w.landscape.ID: w.landscape.Public()},
		Rings:      map[string][]Target{testRing: {{Landscape: testLandscape, Slot: "slot_1"}}},
		Now:        func() time.Time { return time.Unix(1797235200, 0) },
	})
	Expect(err).ToNot(HaveOccurred())
	manifest, err := cp.Build(BuildInput{ApplicationID: "app_1", ReleaseNumber: 7, ChartName: "demo", ChartVersion: "1.0.0", Chart: []byte("chart"), Values: []byte("a: 1\n")})
	Expect(err).ToNot(HaveOccurred())
	w.cp, w.release = cp, seal.Digest(manifest.GetPayload())
	return w
}

// attestation signs a header over the given leaves, as a bridge would.
func (w *testWorld) attestation(sequence uint64, leaves ...*deployv1.Leaf) *deployv1.SyncRequest {
	header := &deployv1.AttestationHeader{
		LandscapeId: testLandscape, Sequence: sequence,
		LeafCount: uint32(len(leaves)), Root: attestationRoot(leaves),
		DeviatingSlots: proto.Uint32(0),
	}
	env, err := w.landscape.Sign(seal.TypeAttestation, header)
	Expect(err).ToNot(HaveOccurred())
	return &deployv1.SyncRequest{Attestation: env, Leaves: leaves}
}
