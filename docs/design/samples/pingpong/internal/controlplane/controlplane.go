// Package controlplane is the control plane of the sample: core, signer,
// bundle store, and log in one process, with all state in memory.
package controlplane

import (
	"errors"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

// ErrProof says that the signer found no valid proof for a promotion (D-114).
var ErrProof = errors.New("promotion has no valid proof")

// Target is one slot on one landscape.
type Target struct {
	Landscape string
	Slot      string
}

// Config wires keys and rollout targets.
//
// Rings is trusted configuration here. In the design nothing signed says
// which landscape belongs to a ring yet (Q-232).
type Config struct {
	Bundle     seal.Signer
	Intent     seal.Signer
	Log        seal.Signer
	LogID      string
	People     seal.Keyring
	Landscapes seal.Keyring
	Rings      map[string][]Target
	Now        func() time.Time
}

type release struct {
	manifest *deployv1.ReleaseManifest
	files    []*deployv1.FileRef
}

type landscape struct {
	slots    map[string]*deployv1.SlotIntent
	sequence uint64
	intent   *deployv1.Envelope
	encoded  [][]byte
	attested *deployv1.AttestationHeader
}

// ControlPlane holds the state of one installation.
type ControlPlane struct {
	deployv1.UnimplementedBridgeServiceServer

	cfg        Config
	mu         sync.Mutex
	files      map[string][]byte
	releases   map[string]release
	log        [][]byte
	landscapes map[string]*landscape
}

// New signs an empty intent for every landscape that a ring names.
func New(cfg Config) (*ControlPlane, error) {
	c := &ControlPlane{
		cfg:        cfg,
		files:      map[string][]byte{},
		releases:   map[string]release{},
		landscapes: map[string]*landscape{},
	}
	for _, targets := range cfg.Rings {
		if err := c.enrol(targets); err != nil {
			return nil, err
		}
	}
	return c, nil
}

func (c *ControlPlane) enrol(targets []Target) error {
	for _, t := range targets {
		if _, known := c.landscapes[t.Landscape]; known {
			continue
		}
		c.landscapes[t.Landscape] = &landscape{slots: map[string]*deployv1.SlotIntent{}}
		if err := c.signIntent(t.Landscape); err != nil {
			return err
		}
	}
	return nil
}

// Promote checks the proof, writes the slots of the ring, and signs one new
// intent per landscape.
func (c *ControlPlane) Promote(promotion, gate *deployv1.Envelope) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	p, err := c.checkProof(promotion, gate)
	if err != nil {
		return err
	}
	if err := c.appendLog(&deployv1.LogEntry{Body: &deployv1.LogEntry_Promotion{Promotion: promotion}}); err != nil {
		return err
	}
	if err := c.appendLog(&deployv1.LogEntry{Body: &deployv1.LogEntry_CentralGateResult{CentralGateResult: gate}}); err != nil {
		return err
	}
	return c.dispatch(p)
}

// checkProof is the check of the signer before it signs an intent (D-114).
func (c *ControlPlane) checkProof(promotion, gate *deployv1.Envelope) (*deployv1.Promotion, error) {
	p := &deployv1.Promotion{}
	starter, err := seal.Open(promotion, c.cfg.People, seal.TypePromotion, p)
	if err != nil {
		return nil, fmt.Errorf("%w: promotion: %w", ErrProof, err)
	}
	g := &deployv1.CentralGateResult{}
	approver, err := seal.Open(gate, c.cfg.People, seal.TypeGateResult, g)
	if err != nil {
		return nil, fmt.Errorf("%w: gate result: %w", ErrProof, err)
	}
	if reason := c.proofGap(p, g, starter, approver); reason != "" {
		return nil, fmt.Errorf("%w: %s", ErrProof, reason)
	}
	return p, nil
}

func (c *ControlPlane) proofGap(p *deployv1.Promotion, g *deployv1.CentralGateResult, starter, approver string) string {
	_, built := c.releases[p.GetReleaseManifestDigest()]
	switch {
	case !built:
		return "unknown release " + p.GetReleaseManifestDigest()
	case !strings.HasPrefix(starter, p.GetStartedBy()+"/"):
		return "promotion signed with a key of somebody else"
	case !strings.HasPrefix(approver, g.GetSetBy()+"/"):
		return "gate result signed with a key of somebody else"
	case g.GetPromotionId() != p.GetPromotionId() || g.GetRingId() != p.GetRingId():
		return "gate result belongs to another promotion"
	case g.GetOutcome() != deployv1.GateOutcome_GATE_OUTCOME_PASSED:
		return "gate did not pass"
	case g.GetSetBy() == p.GetStartedBy():
		return "starter approved their own promotion"
	}
	return ""
}

func (c *ControlPlane) dispatch(p *deployv1.Promotion) error {
	rel := c.releases[p.GetReleaseManifestDigest()]
	changed := map[string]bool{}
	for _, t := range c.cfg.Rings[p.GetRingId()] {
		slots := c.landscapes[t.Landscape].slots
		slots[t.Slot] = &deployv1.SlotIntent{
			SlotId:                t.Slot,
			PromotionSequence:     slots[t.Slot].GetPromotionSequence() + 1,
			ReleaseManifestDigest: p.GetReleaseManifestDigest(),
			ReleaseNumber:         rel.manifest.GetReleaseNumber(),
			PromotionId:           p.GetPromotionId(),
			Files:                 rel.files,
			ValuesDigest:          rel.manifest.GetValuesDigest(),
		}
		changed[t.Landscape] = true
	}
	for id := range changed {
		if err := c.signIntent(id); err != nil {
			return err
		}
	}
	return nil
}

// signIntent signs the list of all slots of one landscape (D-036).
func (c *ControlPlane) signIntent(id string) error {
	l := c.landscapes[id]
	ids := make([]string, 0, len(l.slots))
	for slot := range l.slots {
		ids = append(ids, slot)
	}
	slices.Sort(ids)
	encoded, leaves, err := encodeSlots(l.slots, ids)
	if err != nil {
		return err
	}
	header := &deployv1.IntentHeader{
		LandscapeId: id,
		Sequence:    l.sequence + 1,
		SlotCount:   uint32(len(ids)),
		SlotsRoot:   seal.ListRoot(leaves),
	}
	env, err := c.cfg.Intent.Sign(seal.TypeIntent, header)
	if err != nil {
		return err
	}
	l.sequence, l.intent, l.encoded = header.GetSequence(), env, encoded
	return c.appendLog(&deployv1.LogEntry{Body: &deployv1.LogEntry_Intent{Intent: env}})
}

func encodeSlots(slots map[string]*deployv1.SlotIntent, ids []string) (encoded, leaves [][]byte, err error) {
	for _, id := range ids {
		b, err := proto.Marshal(slots[id])
		if err != nil {
			return nil, nil, fmt.Errorf("encode slot %s: %w", id, err)
		}
		encoded = append(encoded, b)
		leaves = append(leaves, seal.Leaf(nil, b))
	}
	return encoded, leaves, nil
}

func (c *ControlPlane) appendLog(entry *deployv1.LogEntry) error {
	b, err := proto.Marshal(entry)
	if err != nil {
		return fmt.Errorf("encode log entry: %w", err)
	}
	c.log = append(c.log, b)
	return nil
}

// checkpoint signs the head of the log (D-116).
func (c *ControlPlane) checkpoint() (*deployv1.Envelope, error) {
	return c.cfg.Log.Sign(seal.TypeCheckpoint, &deployv1.Checkpoint{
		LogId:     c.cfg.LogID,
		Size:      uint64(len(c.log)),
		Root:      seal.LogRoot(c.log),
		CreatedAt: timestamppb.New(c.cfg.Now()),
	})
}

// Attested returns the newest attestation header of a landscape, or nil.
func (c *ControlPlane) Attested(id string) *deployv1.AttestationHeader {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.landscapes[id].attested
}
