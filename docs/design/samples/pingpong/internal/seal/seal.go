// Package seal signs and checks the messages of the sample.
//
// Every signed message travels in a DSSE envelope. A verifier checks the
// bytes it received and parses them afterwards; it never encodes a message
// again to compare it.
package seal

import (
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"

	"google.golang.org/protobuf/proto"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
)

// Payload types, one per signed message.
const (
	TypeReleaseManifest = "application/vnd.konfidence.release-manifest.v1+proto"
	TypeChartSignature  = "application/vnd.konfidence.chart-signature.v1"
	TypePromotion       = "application/vnd.konfidence.promotion.v1+proto"
	TypeGateResult      = "application/vnd.konfidence.central-gate-result.v1+proto"
	TypeIntent          = "application/vnd.konfidence.intent.v1+proto"
	TypeCheckpoint      = "application/vnd.konfidence.checkpoint.v1+proto"
	TypeAttestation     = "application/vnd.konfidence.attestation.v1+proto"
)

// Media types of the files that an intent names.
const (
	MediaManifest       = "application/vnd.konfidence.release-manifest.v1+dsse"
	MediaChart          = "application/vnd.cncf.helm.chart.content.v1.tar+gzip"
	MediaChartSignature = "application/vnd.konfidence.chart-signature.v1+dsse"
	MediaValues         = "application/yaml"
)

// ErrSignature says that no trusted key signed an envelope.
var ErrSignature = errors.New("no valid signature of a trusted key")

// Keyring holds the public keys a verifier trusts for one purpose.
type Keyring map[string]ed25519.PublicKey

// Signer is one private key with the ID that verifiers know it by.
type Signer struct {
	ID  string
	Key ed25519.PrivateKey
}

// NewSigner derives a key from a label, so that a sample run is repeatable.
func NewSigner(id string) Signer {
	seed := sha256.Sum256([]byte("sample key " + id))
	return Signer{ID: id, Key: ed25519.NewKeyFromSeed(seed[:])}
}

// Public returns the keyring entry of the signer.
func (s Signer) Public() ed25519.PublicKey {
	return s.Key.Public().(ed25519.PublicKey)
}

// PAE is the pre-authentication encoding of DSSE.
func PAE(payloadType string, body []byte) []byte {
	head := fmt.Sprintf("DSSEv1 %d %s %d ", len(payloadType), payloadType, len(body))
	return append([]byte(head), body...)
}

// SignBytes wraps a payload into a signed envelope.
func (s Signer) SignBytes(payloadType string, payload []byte) *deployv1.Envelope {
	return &deployv1.Envelope{
		Payload:     payload,
		PayloadType: payloadType,
		Signatures: []*deployv1.Signature{{
			Sig:   ed25519.Sign(s.Key, PAE(payloadType, payload)),
			Keyid: s.ID,
		}},
	}
}

// Sign encodes a message once and wraps those bytes into a signed envelope.
func (s Signer) Sign(payloadType string, m proto.Message) (*deployv1.Envelope, error) {
	payload, err := proto.Marshal(m)
	if err != nil {
		return nil, fmt.Errorf("encode %s: %w", payloadType, err)
	}
	return s.SignBytes(payloadType, payload), nil
}

// Verify returns the ID of the trusted key that signed the envelope.
func Verify(env *deployv1.Envelope, trusted Keyring, payloadType string) (string, error) {
	if env.GetPayloadType() != payloadType {
		return "", fmt.Errorf("payload type %q, want %q", env.GetPayloadType(), payloadType)
	}
	signed := PAE(payloadType, env.GetPayload())
	for _, sig := range env.GetSignatures() {
		key, ok := trusted[sig.GetKeyid()]
		if ok && ed25519.Verify(key, signed, sig.GetSig()) {
			return sig.GetKeyid(), nil
		}
	}
	return "", ErrSignature
}

// Open verifies an envelope and decodes its payload into the given message.
func Open(env *deployv1.Envelope, trusted Keyring, payloadType string, into proto.Message) (string, error) {
	keyID, err := Verify(env, trusted, payloadType)
	if err != nil {
		return "", err
	}
	if err := proto.Unmarshal(env.GetPayload(), into); err != nil {
		return "", fmt.Errorf("decode %s: %w", payloadType, err)
	}
	return keyID, nil
}

// Sum is the SHA-256 of some bytes.
func Sum(data []byte) []byte {
	sum := sha256.Sum256(data)
	return sum[:]
}

// Digest is the SHA-256 of some bytes in the form that OCI uses.
func Digest(data []byte) string {
	return "sha256:" + hex.EncodeToString(Sum(data))
}

// Leaf is the digest of one entry of a signed list. An intent uses no salt.
func Leaf(salt, entry []byte) []byte {
	h := sha256.New()
	h.Write([]byte("konfidence.leaf.v1\x00"))
	h.Write(salt)
	h.Write(entry)
	return h.Sum(nil)
}

// ListRoot binds the count and the order of the leaf digests.
func ListRoot(leaves [][]byte) []byte {
	h := sha256.New()
	h.Write([]byte("konfidence.root.v1\x00"))
	h.Write(binary.BigEndian.AppendUint32(nil, uint32(len(leaves))))
	for _, leaf := range leaves {
		h.Write(leaf)
	}
	return h.Sum(nil)
}

// LogRoot is the Merkle tree hash of RFC 6962, section 2.1.
// It expects at least one entry.
func LogRoot(entries [][]byte) []byte {
	if len(entries) == 1 {
		return Sum(append([]byte{0x00}, entries[0]...))
	}
	split := 1
	for split*2 < len(entries) {
		split *= 2
	}
	node := append([]byte{0x01}, LogRoot(entries[:split])...)
	return Sum(append(node, LogRoot(entries[split:])...))
}
