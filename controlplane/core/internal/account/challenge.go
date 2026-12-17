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

// CreateChallenge replaces every challenge of the link with c. The database
// sets the expiry to 5 minutes after now(); c.ID and c.ExpiresAt are ignored.
func CreateChallenge(ctx context.Context, tx db.Tx, c Challenge) (Challenge, error) {
	q := New(tx)
	if err := q.DeleteChallengesOfLink(ctx, c.LinkID); err != nil {
		return Challenge{}, fmt.Errorf("account: delete challenges: %w", err)
	}
	row, err := q.CreateChallenge(ctx, CreateChallengeParams{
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

// DeleteChallenge deletes the challenge, so it works once.
func DeleteChallenge(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	if err := New(tx).DeleteChallenge(ctx, id); err != nil {
		return fmt.Errorf("account: delete challenge: %w", err)
	}
	return nil
}
