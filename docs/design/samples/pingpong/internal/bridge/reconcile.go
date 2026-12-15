package bridge

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

const (
	gateDowngrade   = "downgrade-approval"
	gateClusterWide = "cluster-wide-resources"
)

// reconcile brings one slot to its intent and records the outcome.
func (b *Bridge) reconcile(ctx context.Context, slot *deployv1.SlotIntent) {
	current := b.slots[slot.GetSlotId()]
	if current.promotion == slot.GetPromotionSequence() {
		return
	}
	next := running{promotion: slot.GetPromotionSequence(), release: current.release}
	next.entry = b.decide(ctx, slot, current)
	if next.entry.GetStatus() == deployv1.SlotStatus_SLOT_STATUS_APPLIED {
		next.release = slot.GetReleaseNumber()
	}
	b.slots[slot.GetSlotId()] = next
}

func (b *Bridge) decide(ctx context.Context, slot *deployv1.SlotIntent, current running) *deployv1.SlotEntry {
	if slot.GetReleaseNumber() < current.release && !b.cfg.ApproveDowngrade {
		return b.kept(slot.GetSlotId(), current.entry, deployv1.SlotStatus_SLOT_STATUS_REFUSED, gateDowngrade)
	}
	entry, err := b.apply(ctx, slot, current)
	if err != nil {
		b.cfg.Logger.Warn("slot failed", "slot", slot.GetSlotId(), "error", err)
		return b.kept(slot.GetSlotId(), current.entry, deployv1.SlotStatus_SLOT_STATUS_FAILED, "")
	}
	return entry
}

// kept reports that the slot still runs what it ran, and why.
func (b *Bridge) kept(slotID string, current *deployv1.SlotEntry, status deployv1.SlotStatus, failedGate string) *deployv1.SlotEntry {
	entry := &deployv1.SlotEntry{SlotId: slotID}
	if current != nil {
		entry = proto.Clone(current).(*deployv1.SlotEntry)
	}
	entry.Status = status
	entry.ObservedAt = timestamppb.New(b.cfg.Now())
	entry.Gates = nil
	if failedGate != "" {
		entry.Gates = []*deployv1.LandscapeGateResult{{Name: failedGate, Outcome: deployv1.GateOutcome_GATE_OUTCOME_FAILED}}
	}
	return entry
}

// apply verifies every file before the engine sees one of them.
//
// The sample engine only renders. A real bridge checks the rendered
// manifests before the engine applies them.
func (b *Bridge) apply(ctx context.Context, slot *deployv1.SlotIntent, current running) (*deployv1.SlotEntry, error) {
	paths, err := b.fetchAll(ctx, slot.GetFiles())
	if err != nil {
		return nil, err
	}
	manifest, err := b.verifyRelease(slot, paths)
	if err != nil {
		return nil, err
	}
	effective, valuesPath, err := b.effectiveValues(slot, paths)
	if err != nil {
		return nil, err
	}
	chart := manifest.GetCharts()[0]
	rendered, err := b.cfg.Engine(ctx, Release{
		Name: chart.GetName(), Namespace: b.cfg.Namespace,
		ChartPath: paths[chart.GetFile().GetDigest()], ValuesPath: valuesPath,
	})
	if err != nil {
		return nil, fmt.Errorf("engine: %w", err)
	}
	gates := clusterWideGate(rendered)
	if len(gates) > 0 && !b.cfg.ApproveClusterWide {
		return b.kept(slot.GetSlotId(), current.entry, deployv1.SlotStatus_SLOT_STATUS_REFUSED, gateClusterWide), nil
	}
	return &deployv1.SlotEntry{
		SlotId:                slot.GetSlotId(),
		ReleaseManifestDigest: slot.GetReleaseManifestDigest(),
		DeliveredValuesDigest: slot.GetValuesDigest(),
		EffectiveValuesDigest: effective,
		Status:                deployv1.SlotStatus_SLOT_STATUS_APPLIED,
		Gates:                 gates,
		ObservedAt:            timestamppb.New(b.cfg.Now()),
	}, nil
}

// clusterWideGate reports the cluster-wide kinds a chart renders, if any.
// Those need the approval of the landscape admin.
func clusterWideGate(rendered []byte) []*deployv1.LandscapeGateResult {
	var kinds []string
	for line := range strings.Lines(string(rendered)) {
		kind, isKind := strings.CutPrefix(strings.TrimSpace(line), "kind: ")
		if isKind && (strings.HasPrefix(kind, "Cluster") || kind == "CustomResourceDefinition") {
			kinds = append(kinds, kind)
		}
	}
	if len(kinds) == 0 {
		return nil
	}
	return []*deployv1.LandscapeGateResult{{
		Name:          gateClusterWide,
		Outcome:       deployv1.GateOutcome_GATE_OUTCOME_PASSED,
		PayloadDigest: seal.Digest([]byte(strings.Join(kinds, "\n"))),
	}}
}

// fetchAll returns the local path of every file that the bundle store holds.
// An image stays in its source registry, and the sample does not pull it.
func (b *Bridge) fetchAll(ctx context.Context, files []*deployv1.FileRef) (map[string]string, error) {
	paths := map[string]string{}
	for _, ref := range files {
		if ref.GetSource() != deployv1.FileSource_FILE_SOURCE_BUNDLE_STORE {
			continue
		}
		path, err := b.fetch(ctx, ref)
		if err != nil {
			return nil, fmt.Errorf("fetch %s: %w", ref.GetDigest(), err)
		}
		paths[ref.GetDigest()] = path
	}
	return paths, nil
}

func (b *Bridge) fetch(ctx context.Context, ref *deployv1.FileRef) (string, error) {
	path := filepath.Join(b.cfg.Dir, strings.ReplaceAll(ref.GetDigest(), ":", "-"))
	if held, err := os.ReadFile(path); err == nil && checkFile(ref, held) == nil {
		return path, nil
	}
	data, err := b.download(ctx, ref.GetDigest())
	if err != nil {
		return "", err
	}
	if err := checkFile(ref, data); err != nil {
		return "", err
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return "", fmt.Errorf("keep file: %w", err)
	}
	b.cfg.Logger.Info("file fetched and verified", "digest", ref.GetDigest(), "bytes", len(data), "type", ref.GetMediaType())
	return path, nil
}

// download reads one file from the start. The sample does not resume.
func (b *Bridge) download(ctx context.Context, digest string) ([]byte, error) {
	stream, err := b.cfg.Client.FetchFile(ctx, &deployv1.FetchFileRequest{Digest: digest})
	if err != nil {
		return nil, err
	}
	var data []byte
	for {
		msg, err := stream.Recv()
		if errors.Is(err, io.EOF) {
			return data, nil
		}
		if err != nil {
			return nil, err
		}
		data = append(data, msg.GetChunk()...)
	}
}

// checkFile compares a file with the size and the digest that the intent names.
func checkFile(ref *deployv1.FileRef, data []byte) error {
	if uint64(len(data)) != ref.GetSize() {
		return fmt.Errorf("size %d, intent says %d", len(data), ref.GetSize())
	}
	if got := seal.Digest(data); got != ref.GetDigest() {
		return fmt.Errorf("digest %s, intent says %s", got, ref.GetDigest())
	}
	return nil
}
