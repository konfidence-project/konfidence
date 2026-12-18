package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

// PasswordSetup is the row of an unfinished password with its authenticator (D-676).
type PasswordSetup struct {
	ID           uuid.UUID
	LinkID       uuid.UUID
	AccountID    uuid.UUID // the future account of an invite
	Name         string
	PasswordHash string
	Secret       Secret
}

// ErrSetupInvalid means the link has no live password setup.
var ErrSetupInvalid = errors.New("account: no live password setup")

// CreatePasswordSetup stores s as the one setup of its link for 1 hour, in one
// statement, and deletes up to 100 expired setups. The database sets s.ID.
func CreatePasswordSetup(ctx context.Context, tx db.Tx, s PasswordSetup) error {
	q := New(tx)
	if err := q.DeleteExpiredPasswordSetups(ctx); err != nil {
		return fmt.Errorf("account: delete expired password setups: %w", err)
	}
	_, err := q.CreatePasswordSetup(ctx, CreatePasswordSetupParams{
		LinkID:       s.LinkID,
		AccountID:    s.AccountID,
		Name:         s.Name,
		PasswordHash: s.PasswordHash,
		Secret:       s.Secret.Ciphertext,
		KeyID:        s.Secret.KeyID,
	})
	if err != nil {
		return fmt.Errorf("account: create password setup: %w", err)
	}
	return nil
}

// FindPasswordSetup returns the live setup of the link, or ErrSetupInvalid.
func FindPasswordSetup(ctx context.Context, r db.Reader, linkID uuid.UUID) (PasswordSetup, error) {
	row, err := New(r).FindPasswordSetup(ctx, linkID)
	if errors.Is(err, pgx.ErrNoRows) {
		return PasswordSetup{}, ErrSetupInvalid
	}
	if err != nil {
		return PasswordSetup{}, fmt.Errorf("account: find password setup: %w", err)
	}
	return PasswordSetup{
		ID:           row.ID,
		LinkID:       row.LinkID,
		AccountID:    row.AccountID,
		Name:         row.Name,
		PasswordHash: row.PasswordHash,
		Secret:       toSecret(row.Secret, row.KeyID),
	}, nil
}

// DeletePasswordSetup deletes the setup of the link. It succeeds when none exists.
func DeletePasswordSetup(ctx context.Context, tx db.Tx, linkID uuid.UUID) error {
	if err := New(tx).DeletePasswordSetup(ctx, linkID); err != nil {
		return fmt.Errorf("account: delete password setup: %w", err)
	}
	return nil
}
