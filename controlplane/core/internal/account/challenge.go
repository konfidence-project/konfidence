package account

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

// Challenge holds one ceremony of the issuer between BeginSetup and FinishSetup (D-608).
type Challenge struct {
	ID         uuid.UUID
	LinkID     uuid.UUID
	UserHandle []byte
	Ceremony   []byte
	Name       string
	Email      string
	ExpiresAt  time.Time
}

// ErrChallengeInvalid means the link has no live challenge.
var ErrChallengeInvalid = errors.New("account: no live passkey challenge")

// CreateChallenge stores c as the one challenge of the link, in one statement so
// two calls at once cannot leave two (D-616). The database sets a new ID and the
// expiry to 5 minutes after now(); c.ID and c.ExpiresAt are ignored.
func CreateChallenge(ctx context.Context, tx db.Tx, c Challenge) (Challenge, error) {
	row, err := New(tx).CreateChallenge(ctx, CreateChallengeParams{
		LinkID:     c.LinkID,
		UserHandle: c.UserHandle,
		Ceremony:   c.Ceremony,
		Name:       c.Name,
		Email:      c.Email,
	})
	if err != nil {
		return Challenge{}, fmt.Errorf("account: create challenge: %w", err)
	}
	return Challenge{
		ID:         row.ID,
		LinkID:     row.LinkID,
		UserHandle: row.UserHandle,
		Ceremony:   row.Ceremony,
		Name:       row.Name,
		Email:      row.Email,
		ExpiresAt:  row.ExpiresAt.Time,
	}, nil
}

// FindChallenge returns the live challenge of the link, or ErrChallengeInvalid.
func FindChallenge(ctx context.Context, r db.Reader, linkID uuid.UUID) (Challenge, error) {
	row, err := New(r).FindChallenge(ctx, linkID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Challenge{}, ErrChallengeInvalid
	}
	if err != nil {
		return Challenge{}, fmt.Errorf("account: find challenge: %w", err)
	}
	return Challenge{
		ID:         row.ID,
		LinkID:     row.LinkID,
		UserHandle: row.UserHandle,
		Ceremony:   row.Ceremony,
		Name:       row.Name,
		Email:      row.Email,
		ExpiresAt:  row.ExpiresAt.Time,
	}, nil
}

// DeleteChallenges deletes every challenge of every link of the kind, so a
// finished setup leaves no name or address of another attempt (D-617).
func DeleteChallenges(ctx context.Context, tx db.Tx, kind LinkKind) error {
	if err := New(tx).DeleteChallenges(ctx, AccountLinkKind(kind)); err != nil {
		return fmt.Errorf("account: delete challenges: %w", err)
	}
	return nil
}

// DeleteChallenge deletes the challenge of one link.
func DeleteChallenge(ctx context.Context, tx db.Tx, linkID uuid.UUID) error {
	if err := New(tx).DeleteChallenge(ctx, linkID); err != nil {
		return fmt.Errorf("account: delete challenge: %w", err)
	}
	return nil
}

// CreateLoginChallenge stores the ceremony of a login for 5 minutes and deletes
// up to 100 expired ones (D-644).
func CreateLoginChallenge(ctx context.Context, tx db.Tx, ceremony []byte) (uuid.UUID, error) {
	q := New(tx)
	if err := q.DeleteExpiredLoginChallenges(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("account: delete expired login challenges: %w", err)
	}
	id, err := q.CreateLoginChallenge(ctx, ceremony)
	if err != nil {
		return uuid.Nil, fmt.Errorf("account: create login challenge: %w", err)
	}
	return id, nil
}

// TakeLoginChallenge deletes the challenge and returns its ceremony, or
// ErrChallengeInvalid when it is unknown, taken, or expired.
func TakeLoginChallenge(ctx context.Context, tx db.Tx, id uuid.UUID) ([]byte, error) {
	ceremony, err := New(tx).TakeLoginChallenge(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrChallengeInvalid
	}
	if err != nil {
		return nil, fmt.Errorf("account: take login challenge: %w", err)
	}
	return ceremony, nil
}
