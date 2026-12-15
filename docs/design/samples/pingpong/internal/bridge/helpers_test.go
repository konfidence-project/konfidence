package bridge

import (
	"context"
	"log/slog"
	"net"
	"os"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/grpc/test/bufconn"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/controlplane"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

const (
	testLandscape = "lsc_1"
	testSlot      = "slot_1"
	testRing      = "ring_dev"
)

type testWorld struct {
	cp        *controlplane.ControlPlane
	cfg       Config
	developer seal.Signer
	approver  seal.Signer
	promoted  int
}

// newTestWorld starts a control plane behind a real gRPC server on an
// in-memory listener and returns a bridge configuration that trusts its
// keys. The engine renders nothing.
func newTestWorld() *testWorld {
	bundle, intent, log := seal.NewSigner("bundle"), seal.NewSigner("intent"), seal.NewSigner("log")
	landscape := seal.NewSigner(testLandscape + "/1")
	w := &testWorld{developer: seal.NewSigner("usr_dev/key/1"), approver: seal.NewSigner("usr_app/key/1")}
	now := func() time.Time { return time.Unix(1797235200, 0) }
	cp, err := controlplane.New(controlplane.Config{
		Bundle: bundle, Intent: intent, Log: log, LogID: "org_1",
		People:     seal.Keyring{w.developer.ID: w.developer.Public(), w.approver.ID: w.approver.Public()},
		Landscapes: seal.Keyring{landscape.ID: landscape.Public()},
		Rings:      map[string][]controlplane.Target{testRing: {{Landscape: testLandscape, Slot: testSlot}}},
		Now:        now,
	})
	Expect(err).ToNot(HaveOccurred())
	listener := bufconn.Listen(1 << 20)
	server := grpc.NewServer()
	deployv1.RegisterBridgeServiceServer(server, cp)
	go func() {
		defer GinkgoRecover()
		Expect(server.Serve(listener)).To(Succeed())
	}()
	DeferCleanup(server.Stop)
	conn, err := grpc.NewClient("passthrough:///control-plane",
		grpc.WithContextDialer(func(ctx context.Context, _ string) (net.Conn, error) { return listener.DialContext(ctx) }),
		grpc.WithTransportCredentials(insecure.NewCredentials()))
	Expect(err).ToNot(HaveOccurred())
	DeferCleanup(conn.Close)
	w.cp = cp
	w.cfg = Config{
		Landscape: testLandscape, Namespace: "demo", Key: landscape,
		Bundle: seal.Keyring{bundle.ID: bundle.Public()},
		Intent: seal.Keyring{intent.ID: intent.Public()},
		Log:    seal.Keyring{log.ID: log.Public()},
		Client: deployv1.NewBridgeServiceClient(conn),
		Engine: func(context.Context, Release) ([]byte, error) { return []byte("kind: Deployment\n"), nil },
		Dir:    GinkgoT().TempDir(),
		Logger: slog.New(slog.DiscardHandler),
		Now:    now,
	}
	return w
}

// promote builds a release with the given number and promotes it with a
// complete proof. It returns the digest of the release manifest.
func (w *testWorld) promote(release uint64) string {
	w.promoted++
	id := "prm_" + string(rune('0'+w.promoted))
	manifest, err := w.cp.Build(controlplane.BuildInput{
		ApplicationID: "app_1", ReleaseNumber: release, ChartName: "demo", ChartVersion: "1.0.0",
		Chart: []byte("chart of release " + id), Values: []byte("limits:\n  memory: 512Mi\nreplicas: 1\n"),
	})
	Expect(err).ToNot(HaveOccurred())
	digest := seal.Digest(manifest.GetPayload())
	promotion, err := w.developer.Sign(seal.TypePromotion, &deployv1.Promotion{
		PromotionId: id, ReleaseManifestDigest: digest, RingId: testRing, StartedBy: "usr_dev",
	})
	Expect(err).ToNot(HaveOccurred())
	gate, err := w.approver.Sign(seal.TypeGateResult, &deployv1.CentralGateResult{
		PromotionId: id, RingId: testRing, Name: "manual-approval",
		Outcome: deployv1.GateOutcome_GATE_OUTCOME_PASSED, SetBy: "usr_app",
	})
	Expect(err).ToNot(HaveOccurred())
	Expect(w.cp.Promote(promotion, gate)).To(Succeed())
	return digest
}

// rounds plays the given number of sync rounds.
func rounds(b *Bridge, n int) {
	for range n {
		Expect(b.Sync(context.Background())).To(Succeed())
	}
}

func readFile(path string) ([]byte, error) {
	return os.ReadFile(path)
}
