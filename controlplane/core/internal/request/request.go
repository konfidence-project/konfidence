// Package request keeps the request ID of a create or start for 24 hours, so
// a retry returns the first response and changes nothing (SPEC.md).
package request

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"fmt"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
)

// Key names one intended change: the caller, the method, and the request ID.
type Key struct {
	CallerID  uuid.UUID // access.Caller.AccountID
	Method    string    // connect.Spec.Procedure
	RequestID uuid.UUID // the request_id of the request
}

// Do runs run once per key and stores resp with the change, in tx.
// A retry with the same request fills resp from the record and skips run.
// A retry with another request returns failed_precondition with REQUEST_ID_REUSED.
func Do(ctx context.Context, tx db.Tx, key Key, req, resp proto.Message, run func() error) error {
	hash, err := hashRequest(req)
	if err != nil {
		return internal(err)
	}
	q := New(tx)

	// The lock makes a parallel retry wait until this transaction ends. A hash
	// collision only makes two keys wait for each other: the lookup below
	// still matches on the full key.
	if err := q.LockRequest(ctx, LockRequestParams(key)); err != nil {
		return internal(err)
	}

	found, err := answer(ctx, q, key, hash, resp)
	if err != nil || found {
		return err
	}

	if err := run(); err != nil {
		return err
	}

	stored, err := proto.MarshalOptions{Deterministic: true}.Marshal(resp)
	if err != nil {
		return internal(err)
	}
	if err := q.CreateRequest(ctx, CreateRequestParams{
		CallerID:    key.CallerID,
		Method:      key.Method,
		RequestID:   key.RequestID,
		RequestHash: hash,
		Response:    stored,
	}); err != nil {
		return internal(err)
	}
	if err := q.DeleteExpiredRequests(ctx); err != nil {
		return internal(err)
	}
	return nil
}

// Find fills resp from a live record of the key and returns true.
// It returns false without a live record, and REQUEST_ID_REUSED for a record of another request.
// It takes no lock: Do still decides when the handler goes on.
func Find(ctx context.Context, q db.Reader, key Key, req, resp proto.Message) (bool, error) {
	hash, err := hashRequest(req)
	if err != nil {
		return false, internal(err)
	}
	return answer(ctx, New(q), key, hash, resp)
}

// answer is the one lookup of Do and Find, so both answer a record alike.
func answer(ctx context.Context, q *Queries, key Key, hash []byte, resp proto.Message) (bool, error) {
	rec, err := q.FindRequest(ctx, FindRequestParams(key))
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, internal(err)
	}
	if !bytes.Equal(rec.RequestHash, hash) {
		return false, apierror.New(connect.CodeFailedPrecondition, apiv1alpha1.ApiErrorReason_REQUEST_ID_REUSED,
			"the request id was used for another request")
	}
	if err := proto.Unmarshal(rec.Response, resp); err != nil {
		return false, internal(err)
	}
	return true, nil
}

// hashRequest hashes a copy of req without its request_id, so two requests
// that differ only in the ID hash the same.
func hashRequest(req proto.Message) ([]byte, error) {
	c := proto.Clone(req)
	m := c.ProtoReflect()
	if fd := m.Descriptor().Fields().ByName("request_id"); fd != nil {
		m.Clear(fd)
	}
	b, err := proto.MarshalOptions{Deterministic: true}.Marshal(c)
	if err != nil {
		return nil, err
	}
	sum := sha256.Sum256(b)
	return sum[:], nil
}

func internal(err error) error {
	return apierror.New(connect.CodeInternal, apiv1alpha1.ApiErrorReason_INTERNAL, "request record failed").WithCause(fmt.Errorf("request: %w", err))
}
