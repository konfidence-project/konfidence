// Command pingpong plays one deploy of the Grafana chart between a control
// plane and a bridge, and prints every message that crosses the wire.
package main

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"os"
	"time"

	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/timestamppb"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/bridge"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/controlplane"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

const (
	landscape = "lsc_de_fra_dev_1"
	slot      = "slot_8a40"
	ring      = "ring_dev"
	developer = "usr_44e0"
	approver  = "usr_81c2"
	testdata  = "testdata/grafana"
)

type keys struct {
	bundle, intent, log, developer, approver, landscape seal.Signer
}

func main() {
	if err := run(context.Background(), os.Stdout); err != nil {
		fmt.Fprintln(os.Stderr, "pingpong:", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, out io.Writer) error {
	k := keys{
		bundle: seal.NewSigner("org_7f3a/bundle/1"), intent: seal.NewSigner("org_7f3a/intent/1"),
		log: seal.NewSigner("org_7f3a/log/1"), developer: seal.NewSigner(developer + "/key/1"),
		approver: seal.NewSigner(approver + "/key/1"), landscape: seal.NewSigner(landscape + "/1"),
	}
	cp, err := newControlPlane(k)
	if err != nil {
		return err
	}
	addr, stop, err := serve(cp)
	if err != nil {
		return err
	}
	t := &transcript{out: out}
	conn, err := grpc.NewClient(addr,
		grpc.WithTransportCredentials(insecure.NewCredentials()),
		grpc.WithUnaryInterceptor(t.intercept))
	if err != nil {
		return errors.Join(fmt.Errorf("connect to control plane: %w", err), stop())
	}
	return errors.Join(play(ctx, cp, k, deployv1.NewBridgeServiceClient(conn), t), conn.Close(), stop())
}

func play(ctx context.Context, cp *controlplane.ControlPlane, k keys, client deployv1.BridgeServiceClient, t *transcript) error {
	manifest, err := build(ctx, cp)
	if err != nil {
		return err
	}
	if err = t.show("BUILD    build worker -> bundle store   signed ReleaseManifest", manifest); err != nil {
		return err
	}
	if err = promote(cp, k, seal.Digest(manifest.GetPayload()), t); err != nil {
		return err
	}
	dir, err := os.MkdirTemp("", "pingpong-bridge-")
	if err != nil {
		return fmt.Errorf("make bridge directory: %w", err)
	}
	b, err := newBridge(k, client, dir, t)
	if err != nil {
		return err
	}
	// Round one brings the intent and applies it. Round two attests the result.
	for range 2 {
		if err = b.Sync(ctx); err != nil {
			return err
		}
	}
	head := cp.Attested(landscape)
	_, err = fmt.Fprintf(t.out, "\ncontrol plane holds attestation %d of %s: intent %d, %d deviating slots\nbridge files: %s\n",
		head.GetSequence(), landscape, head.GetIntentSequence(), head.GetDeviatingSlots(), dir)
	return err
}

func newControlPlane(k keys) (*controlplane.ControlPlane, error) {
	return controlplane.New(controlplane.Config{
		Bundle: k.bundle, Intent: k.intent, Log: k.log, LogID: "org_7f3a",
		People:     seal.Keyring{k.developer.ID: k.developer.Public(), k.approver.ID: k.approver.Public()},
		Landscapes: seal.Keyring{k.landscape.ID: k.landscape.Public()},
		Rings:      map[string][]controlplane.Target{ring: {{Landscape: landscape, Slot: slot}}},
		Now:        time.Now,
	})
}

func newBridge(k keys, client deployv1.BridgeServiceClient, dir string, t *transcript) (*bridge.Bridge, error) {
	policy, err := os.ReadFile(testdata + "/policy.yaml")
	if err != nil {
		return nil, fmt.Errorf("read landscape policy: %w", err)
	}
	return bridge.New(bridge.Config{
		Landscape: landscape, Namespace: "monitoring", Key: k.landscape,
		Bundle: seal.Keyring{k.bundle.ID: k.bundle.Public()},
		Intent: seal.Keyring{k.intent.ID: k.intent.Public()},
		Log:    seal.Keyring{k.log.ID: k.log.Public()},
		Client: client, Engine: helmTemplate, Dir: dir, Policy: policy,
		ApproveClusterWide: true,
		Logger:             slog.New(slog.NewTextHandler(t.out, nil)),
		Now:                time.Now,
	}), nil
}

// promote signs a promotion as the developer and an approval as the approver.
func promote(cp *controlplane.ControlPlane, k keys, release string, t *transcript) error {
	promotion, err := k.developer.Sign(seal.TypePromotion, &deployv1.Promotion{
		PromotionId: "prm_0201", ApplicationId: "app_3e91", ReleaseManifestDigest: release,
		RingId: ring, RolloutRuleVersion: 3, StartedBy: developer, StartedAt: timestamppb.Now(),
	})
	if err != nil {
		return err
	}
	gate, err := k.approver.Sign(seal.TypeGateResult, &deployv1.CentralGateResult{
		PromotionId: "prm_0201", RingId: ring, Name: "manual-approval",
		Outcome: deployv1.GateOutcome_GATE_OUTCOME_PASSED, SetBy: approver, SetAt: timestamppb.Now(),
	})
	if err != nil {
		return err
	}
	if err := t.show("PROMOTE  developer -> core   signed Promotion", promotion); err != nil {
		return err
	}
	if err := t.show("APPROVE  approver -> core   signed CentralGateResult", gate); err != nil {
		return err
	}
	return cp.Promote(promotion, gate)
}

// serve runs the control plane as a gRPC server on a free local port.
//
// The sample speaks plaintext on loopback. The design puts TLS on port 443
// in front of the same service (D-015).
func serve(cp *controlplane.ControlPlane) (addr string, stop func() error, err error) {
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return "", nil, fmt.Errorf("listen: %w", err)
	}
	srv := grpc.NewServer()
	deployv1.RegisterBridgeServiceServer(srv, cp)
	done := make(chan error, 1)
	go func() { done <- srv.Serve(listener) }()
	stop = func() error {
		srv.GracefulStop()
		return <-done
	}
	return listener.Addr().String(), stop, nil
}
