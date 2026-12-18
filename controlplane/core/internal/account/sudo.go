package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

// ErrNoAuthenticator means the account has no authenticator app.
var ErrNoAuthenticator = errors.New("account: no authenticator")

// Authenticator is the authenticator app of an account, and the row it came from.
type Authenticator struct {
	Secret   Secret
	LastStep int64
	Row      RowVersion
}

// ListPasskeyIDs returns the credential IDs of the passkeys of an account, for
// the dialog "Confirm it's you" (login spec §4.3).
func ListPasskeyIDs(ctx context.Context, r db.Reader, accountID uuid.UUID) ([][]byte, error) {
	ids, err := New(r).ListPasskeyIDs(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("account: list passkey ids: %w", err)
	}
	return ids, nil
}

// FindAuthenticator returns the authenticator of an account, or ErrNoAuthenticator.
func FindAuthenticator(ctx context.Context, r db.Reader, accountID uuid.UUID) (Authenticator, error) {
	row, err := New(r).FindAuthenticator(ctx, accountID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Authenticator{}, ErrNoAuthenticator
	}
	if err != nil {
		return Authenticator{}, fmt.Errorf("account: find authenticator: %w", err)
	}
	return Authenticator{
		Secret:   Secret{Ciphertext: row.Secret, KeyID: row.KeyID},
		LastStep: row.LastStep,
		Row:      RowVersion{ID: row.ID, Version: row.Version},
	}, nil
}

// AdvanceStep stores step as the last step of the authenticator row that a
// code was checked against. Of two calls with one step, one succeeds. It
// returns ErrCodeUsed for a used step or a changed authenticator (D-744).
func AdvanceStep(ctx context.Context, tx db.Tx, accountID uuid.UUID, step int64, authenticator RowVersion) error {
	n, err := New(tx).AdvanceAuthenticatorStep(ctx, AdvanceAuthenticatorStepParams{
		Step: step, AccountID: accountID, AuthenticatorID: authenticator.ID, AuthenticatorVersion: authenticator.Version,
	})
	if err != nil {
		return fmt.Errorf("account: advance authenticator step: %w", err)
	}
	if n == 0 {
		return ErrCodeUsed
	}
	return nil
}
