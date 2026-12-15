package main

import (
	"context"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"

	"google.golang.org/grpc"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

// transcript prints messages as JSON that a person can read: signed
// payloads and nested messages are decoded, and hashes are hex.
// Strict protojson would show them as base64.
type transcript struct {
	out  io.Writer
	step int
}

func (t *transcript) show(title string, m proto.Message) error {
	text, err := readable(m)
	if err != nil {
		return fmt.Errorf("print %s: %w", title, err)
	}
	t.step++
	_, err = fmt.Fprintf(t.out, "\n== %d  %s\n%s\n", t.step, title, text)
	return err
}

// intercept prints each unary call of the bridge and its answer.
func (t *transcript) intercept(ctx context.Context, method string, req, reply any, cc *grpc.ClientConn, invoke grpc.UnaryInvoker, opts ...grpc.CallOption) error {
	if err := t.show("PING     bridge -> core   SyncRequest", req.(proto.Message)); err != nil {
		return err
	}
	if err := invoke(ctx, method, req, reply, cc, opts...); err != nil {
		return err
	}
	return t.show("PONG     core -> bridge   SyncResponse", reply.(proto.Message))
}

func readable(m proto.Message) ([]byte, error) {
	raw, err := protojson.Marshal(m)
	if err != nil {
		return nil, err
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return nil, err
	}
	return json.MarshalIndent(expand(tree), "", "  ")
}

func expand(node any) any {
	switch n := node.(type) {
	case []any:
		for i := range n {
			n[i] = expand(n[i])
		}
	case map[string]any:
		return expandObject(n)
	}
	return node
}

func expandObject(obj map[string]any) any {
	if payloadType, isEnvelope := obj["payloadType"].(string); isEnvelope {
		return openEnvelope(obj, payloadType)
	}
	for key, value := range obj {
		obj[key] = expandField(key, value)
	}
	return obj
}

func expandField(key string, value any) any {
	switch key {
	case "slotsRoot", "root", "intentDigest", "previousDigest", "salt", "redactedDigest":
		return hex.EncodeToString(bytesOf(value))
	case "entry":
		return decoded(bytesOf(value), &deployv1.SlotEntry{})
	case "slots":
		return decodedSlots(value)
	}
	return expand(value)
}

func decodedSlots(value any) any {
	list, _ := value.([]any)
	for i := range list {
		list[i] = decoded(bytesOf(list[i]), &deployv1.SlotIntent{})
	}
	return list
}

// openEnvelope shows who signed an envelope and what its payload says.
func openEnvelope(obj map[string]any, payloadType string) any {
	var signedBy []string
	signatures, _ := obj["signatures"].([]any)
	for _, s := range signatures {
		sig, _ := s.(map[string]any)
		keyID, _ := sig["keyid"].(string)
		signedBy = append(signedBy, keyID)
	}
	return map[string]any{
		"payloadType": payloadType,
		"signedBy":    signedBy,
		"payload":     openPayload(payloadType, bytesOf(obj["payload"])),
	}
}

func openPayload(payloadType string, payload []byte) any {
	m := map[string]proto.Message{
		seal.TypeReleaseManifest: &deployv1.ReleaseManifest{},
		seal.TypePromotion:       &deployv1.Promotion{},
		seal.TypeGateResult:      &deployv1.CentralGateResult{},
		seal.TypeIntent:          &deployv1.IntentHeader{},
		seal.TypeCheckpoint:      &deployv1.Checkpoint{},
		seal.TypeAttestation:     &deployv1.AttestationHeader{},
	}[payloadType]
	if m == nil {
		return string(payload)
	}
	return decoded(payload, m)
}

// decoded falls back to hex when the bytes are not the expected message,
// because a transcript shows what it got.
func decoded(data []byte, into proto.Message) any {
	if err := proto.Unmarshal(data, into); err != nil {
		return hex.EncodeToString(data)
	}
	raw, err := protojson.Marshal(into)
	if err != nil {
		return hex.EncodeToString(data)
	}
	var tree any
	if err := json.Unmarshal(raw, &tree); err != nil {
		return hex.EncodeToString(data)
	}
	return expand(tree)
}

// bytesOf reads a bytes field of protojson, which is base64 text.
func bytesOf(value any) []byte {
	text, _ := value.(string)
	data, err := base64.StdEncoding.DecodeString(text)
	if err != nil {
		return []byte(text)
	}
	return data
}
