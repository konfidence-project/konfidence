package account

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konfidence.cloud/controlplane/core/internal/db"
)

// Attempt is one counted check of a password, a code, or a recovery code.
type Attempt struct {
	ID   uuid.UUID
	Wait time.Duration // above zero: the address waits, and nothing was counted
}

// attemptNow is the time that the attempt queries use. A nil now keeps the
// database clock, which is the only clock across core replicas; tests pass a
// clock that they control.
func attemptNow(now func() time.Time) pgtype.Timestamptz {
	if now == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: now(), Valid: true}
}

// AddAttempt counts an attempt before its check. It locks the row of the
// address hash, so parallel attempts count one after the other (D-675).
func AddAttempt(ctx context.Context, tx db.Tx, addressHash []byte, now func() time.Time) (Attempt, error) {
	q := New(tx)
	at := attemptNow(now)
	if err := q.DeleteExpiredAttempts(ctx, at); err != nil {
		return Attempt{}, fmt.Errorf("account: delete expired attempts: %w", err)
	}
	id, err := uuid.NewV7()
	if err != nil {
		return Attempt{}, fmt.Errorf("account: draw attempt id: %w", err)
	}
	row, err := q.AddAttempt(ctx, AddAttemptParams{AddressHash: addressHash, AttemptID: id, Now: at})
	if err == nil {
		return Attempt{ID: row.LastAttemptID}, nil
	}
	if !errors.Is(err, pgx.ErrNoRows) {
		return Attempt{}, fmt.Errorf("account: add attempt: %w", err)
	}
	// The row waits and nothing was counted.
	secs, err := q.FindAttemptWait(ctx, FindAttemptWaitParams{AddressHash: addressHash, Now: at})
	if err != nil {
		return Attempt{}, fmt.Errorf("account: read attempt wait: %w", err)
	}
	wait := time.Duration(secs * float64(time.Second))
	if wait <= 0 {
		wait = time.Millisecond // zero would read as counted
	}
	return Attempt{Wait: wait}, nil
}

// TakeBackAttempt subtracts one attempt. The wait ends only when attemptID is
// still the last attempt.
func TakeBackAttempt(ctx context.Context, tx db.Tx, addressHash []byte, attemptID uuid.UUID, now func() time.Time) error {
	err := New(tx).TakeBackAttempt(ctx, TakeBackAttemptParams{AddressHash: addressHash, AttemptID: attemptID, Now: attemptNow(now)})
	if err != nil {
		return fmt.Errorf("account: take back attempt: %w", err)
	}
	return nil
}

// ResetAttempts deletes the row of the address hash.
func ResetAttempts(ctx context.Context, tx db.Tx, addressHash []byte) error {
	if err := New(tx).ResetAttempts(ctx, addressHash); err != nil {
		return fmt.Errorf("account: reset attempts: %w", err)
	}
	return nil
}
