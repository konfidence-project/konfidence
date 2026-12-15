// Package bridge is the bridge of the sample: it syncs with the control
// plane, fetches and verifies the files of a release, hands them to an
// engine, and attests what runs.
package bridge

import (
	"bytes"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

// ErrStaleIntent says that the control plane sent an older intent (D-037).
var ErrStaleIntent = errors.New("intent is older than the applied one")

// Release is what the bridge hands to the engine.
type Release struct {
	Name       string
	Namespace  string
	ChartPath  string
	ValuesPath string
}

// Engine applies a release and returns the manifests it applied.
// The design uses Flux or Argo CD here (D-061).
type Engine func(ctx context.Context, r Release) ([]byte, error)

// Config wires one bridge to its landscape.
type Config struct {
	Landscape string
	// Namespace of the project. The intent carries none yet.
	Namespace string
	Key       seal.Signer
	Bundle    seal.Keyring
	Intent    seal.Keyring
	Log       seal.Keyring
	Client    deployv1.BridgeServiceClient
	Engine    Engine
	// Dir keeps fetched files by digest.
	Dir string
	// Policy holds the values of the landscape policy. They win (D-077).
	Policy []byte
	// ApproveClusterWide is the approval of the landscape admin.
	ApproveClusterWide bool
	// ApproveDowngrade is the approval that D-115 asks for.
	ApproveDowngrade bool
	Logger           *slog.Logger
	Now              func() time.Time
}

type running struct {
	promotion uint64
	release   uint64
	entry     *deployv1.SlotEntry
}

// Bridge holds what one landscape applied and attested.
type Bridge struct {
	cfg          Config
	sequence     uint64
	previous     []byte
	intent       uint64
	intentDigest []byte
	logSize      uint64
	checkpoint   *deployv1.Envelope
	slots        map[string]running
}

// New returns a bridge that has applied nothing.
func New(cfg Config) *Bridge {
	return &Bridge{cfg: cfg, slots: map[string]running{}}
}

// Entries returns what the bridge would attest now, ordered by slot.
func (b *Bridge) Entries() []*deployv1.SlotEntry {
	ids := make([]string, 0, len(b.slots))
	for id := range b.slots {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	entries := make([]*deployv1.SlotEntry, 0, len(ids))
	for _, id := range ids {
		entries = append(entries, b.slots[id].entry)
	}
	return entries
}

// Sync plays one round: attest, receive the intent, verify it, apply it.
func (b *Bridge) Sync(ctx context.Context) error {
	req, err := b.attest()
	if err != nil {
		return err
	}
	resp, err := b.cfg.Client.Sync(ctx, req)
	if err != nil {
		return fmt.Errorf("sync: %w", err)
	}
	slots, err := b.openIntent(resp)
	if err != nil {
		return err
	}
	if err := b.keepCheckpoint(resp.GetCheckpoint()); err != nil {
		return err
	}
	for _, slot := range slots {
		b.reconcile(ctx, slot)
	}
	return nil
}

// attest signs a header over one salted leaf per slot (D-037, D-112).
func (b *Bridge) attest() (*deployv1.SyncRequest, error) {
	leaves, digests, deviating, err := b.leaves()
	if err != nil {
		return nil, err
	}
	header := &deployv1.AttestationHeader{
		LandscapeId:    b.cfg.Landscape,
		Sequence:       b.sequence + 1,
		IntentSequence: b.intent,
		IntentDigest:   b.intentDigest,
		PreviousDigest: b.previous,
		DeviatingSlots: proto.Uint32(deviating),
		LeafCount:      uint32(len(leaves)),
		Root:           seal.ListRoot(digests),
		CreatedAt:      timestamppb.New(b.cfg.Now()),
	}
	env, err := b.cfg.Key.Sign(seal.TypeAttestation, header)
	if err != nil {
		return nil, err
	}
	b.sequence, b.previous = header.GetSequence(), seal.Sum(env.GetPayload())
	return &deployv1.SyncRequest{Attestation: env, Leaves: leaves, KnownCheckpoint: b.checkpoint}, nil
}

func (b *Bridge) leaves() (leaves []*deployv1.Leaf, digests [][]byte, deviating uint32, err error) {
	for _, entry := range b.Entries() {
		encoded, err := proto.Marshal(entry)
		if err != nil {
			return nil, nil, 0, fmt.Errorf("encode slot entry %s: %w", entry.GetSlotId(), err)
		}
		salt := make([]byte, 32)
		if _, err := rand.Read(salt); err != nil {
			return nil, nil, 0, fmt.Errorf("draw salt: %w", err)
		}
		if entry.GetStatus() != deployv1.SlotStatus_SLOT_STATUS_APPLIED {
			deviating++
		}
		leaves = append(leaves, &deployv1.Leaf{Content: &deployv1.Leaf_Disclosed{
			Disclosed: &deployv1.Disclosed{Salt: salt, Entry: encoded},
		}})
		digests = append(digests, seal.Leaf(salt, encoded))
	}
	return leaves, digests, deviating, nil
}

// openIntent verifies signature, counter, and root before it trusts a slot.
func (b *Bridge) openIntent(resp *deployv1.SyncResponse) ([]*deployv1.SlotIntent, error) {
	header := &deployv1.IntentHeader{}
	if _, err := seal.Open(resp.GetIntent(), b.cfg.Intent, seal.TypeIntent, header); err != nil {
		return nil, fmt.Errorf("intent: %w", err)
	}
	if header.GetLandscapeId() != b.cfg.Landscape {
		return nil, fmt.Errorf("intent is for landscape %q", header.GetLandscapeId())
	}
	if header.GetSequence() < b.intent {
		return nil, fmt.Errorf("%w: got %d, applied %d", ErrStaleIntent, header.GetSequence(), b.intent)
	}
	slots, leaves, err := decodeSlots(resp.GetSlots())
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(header.GetSlotsRoot(), seal.ListRoot(leaves)) || int(header.GetSlotCount()) != len(slots) {
		return nil, errors.New("intent: slots do not match the signed root")
	}
	b.intent, b.intentDigest = header.GetSequence(), seal.Sum(resp.GetIntent().GetPayload())
	return slots, nil
}

func decodeSlots(encoded [][]byte) (slots []*deployv1.SlotIntent, leaves [][]byte, err error) {
	for _, e := range encoded {
		slot := &deployv1.SlotIntent{}
		if err := proto.Unmarshal(e, slot); err != nil {
			return nil, nil, fmt.Errorf("decode slot: %w", err)
		}
		slots = append(slots, slot)
		leaves = append(leaves, seal.Leaf(nil, e))
	}
	return slots, leaves, nil
}

// keepCheckpoint stores the head of the log (D-116).
// A real bridge also checks a consistency proof between two heads.
func (b *Bridge) keepCheckpoint(env *deployv1.Envelope) error {
	head := &deployv1.Checkpoint{}
	if _, err := seal.Open(env, b.cfg.Log, seal.TypeCheckpoint, head); err != nil {
		return fmt.Errorf("checkpoint: %w", err)
	}
	if head.GetSize() < b.logSize {
		return fmt.Errorf("checkpoint: log shrank from %d to %d entries", b.logSize, head.GetSize())
	}
	b.logSize, b.checkpoint = head.GetSize(), env
	return nil
}
