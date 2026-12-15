package controlplane

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"

	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	deployv1 "github.com/konfidence-project/konfidence-design/samples/pingpong/gen/konfidence/deploy/v1"
	"github.com/konfidence-project/konfidence-design/samples/pingpong/internal/seal"
)

const chunkSize = 16 << 10

// ErrReplay says that an attestation does not raise the counter (D-037).
var ErrReplay = errors.New("attestation counter did not rise")

var _ deployv1.BridgeServiceServer = (*ControlPlane)(nil)

// rpcError gives gRPC its status code and keeps the cause for errors.Is.
// status.Error alone drops the cause.
type rpcError struct {
	code codes.Code
	err  error
}

func (e rpcError) Error() string { return e.err.Error() }

func (e rpcError) Unwrap() error { return e.err }

func (e rpcError) GRPCStatus() *status.Status { return status.New(e.code, e.err.Error()) }

// Sync takes an attestation and returns the signed intent (D-038).
//
// The sample does not authenticate the caller. The design uses mutual TLS
// or a signed token for that (D-071).
func (c *ControlPlane) Sync(_ context.Context, req *deployv1.SyncRequest) (*deployv1.SyncResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, err := c.accept(req)
	if errors.Is(err, ErrReplay) {
		return nil, rpcError{codes.FailedPrecondition, err}
	}
	if err != nil {
		return nil, rpcError{codes.InvalidArgument, err}
	}
	checkpoint, err := c.checkpoint()
	if err != nil {
		return nil, rpcError{codes.Internal, err}
	}
	return &deployv1.SyncResponse{
		Intent:     l.intent,
		Slots:      l.encoded,
		Checkpoint: checkpoint,
	}, nil
}

// accept verifies an attestation and keeps its header.
func (c *ControlPlane) accept(req *deployv1.SyncRequest) (*landscape, error) {
	header := &deployv1.AttestationHeader{}
	keyID, err := seal.Open(req.GetAttestation(), c.cfg.Landscapes, seal.TypeAttestation, header)
	if err != nil {
		return nil, fmt.Errorf("attestation: %w", err)
	}
	l, known := c.landscapes[header.GetLandscapeId()]
	if !known || !strings.HasPrefix(keyID, header.GetLandscapeId()+"/") {
		return nil, fmt.Errorf("key %s does not speak for landscape %q", keyID, header.GetLandscapeId())
	}
	if header.GetSequence() <= l.attested.GetSequence() {
		return nil, fmt.Errorf("%w: got %d, have %d", ErrReplay, header.GetSequence(), l.attested.GetSequence())
	}
	if !bytes.Equal(header.GetRoot(), attestationRoot(req.GetLeaves())) || int(header.GetLeafCount()) != len(req.GetLeaves()) {
		return nil, errors.New("attestation: leaves do not match the signed root")
	}
	l.attested = header
	return l, nil
}

// attestationRoot recomputes the root. A redacted leaf brings its digest (R-043).
func attestationRoot(leaves []*deployv1.Leaf) []byte {
	digests := make([][]byte, 0, len(leaves))
	for _, leaf := range leaves {
		digest := leaf.GetRedactedDigest()
		if d := leaf.GetDisclosed(); d != nil {
			digest = seal.Leaf(d.GetSalt(), d.GetEntry())
		}
		digests = append(digests, digest)
	}
	return seal.ListRoot(digests)
}

// FetchFile streams one file of the bundle store from an offset (D-038).
func (c *ControlPlane) FetchFile(req *deployv1.FetchFileRequest, stream grpc.ServerStreamingServer[deployv1.FetchFileResponse]) error {
	c.mu.Lock()
	data, found := c.files[req.GetDigest()]
	c.mu.Unlock()
	if !found {
		return status.Errorf(codes.NotFound, "no file %s", req.GetDigest())
	}
	if req.GetOffset() > uint64(len(data)) {
		return status.Errorf(codes.OutOfRange, "offset %d beyond %d bytes", req.GetOffset(), len(data))
	}
	rest := data[req.GetOffset():]
	for len(rest) > 0 {
		n := min(chunkSize, len(rest))
		if err := stream.Send(&deployv1.FetchFileResponse{Source: &deployv1.FetchFileResponse_Chunk{Chunk: rest[:n]}}); err != nil {
			return err
		}
		rest = rest[n:]
	}
	return nil
}
