// Package account owns the accounts, passkeys, links, and passkey challenges
// of an installation. The rules are in SPEC.md.
package account

import (
	"context"
	"crypto/rand"
	"fmt"

	"github.com/google/uuid"

	"konfidence.cloud/controlplane/core/internal/db"
)

// Passkey is the public part of a WebAuthn credential. The authenticator keeps
// the private key.
type Passkey struct {
	CredentialID   []byte
	PublicKey      []byte
	SignCount      uint32
	AAGUID         []byte
	Transports     []string
	BackupEligible bool
	BackupState    bool
}

// NewSuperadmin is the input of CreateSuperadmin.
type NewSuperadmin struct {
	Name       string
	Email      string
	UserHandle []byte
	Passkey    Passkey
}

const userHandleLen = 32

// NewUserHandle returns the 32 random bytes that name an account to its passkeys.
func NewUserHandle() ([]byte, error) {
	h := make([]byte, userHandleLen)
	if _, err := rand.Read(h); err != nil {
		return nil, fmt.Errorf("account: draw user handle: %w", err)
	}
	return h, nil
}

// LockSetup lets one transaction at a time finish a setup or create a setup
// link. A serialization failure alone does not wait for a slow commit of the
// other transaction, so its retries can run out before the superadmin is
// visible (D-642).
func LockSetup(ctx context.Context, tx db.Tx) error {
	if err := New(tx).LockSetup(ctx); err != nil {
		return fmt.Errorf("account: lock setup: %w", err)
	}
	return nil
}

// SuperadminExists answers whether any account of the kind superadmin exists.
func SuperadminExists(ctx context.Context, r db.Reader) (bool, error) {
	ok, err := New(r).SuperadminExists(ctx)
	if err != nil {
		return false, fmt.Errorf("account: check superadmin: %w", err)
	}
	return ok, nil
}

// CreateSuperadmin inserts the account and its first passkey in the
// transaction of the caller. It does not verify the address (D-607).
func CreateSuperadmin(ctx context.Context, tx db.Tx, s NewSuperadmin) (uuid.UUID, error) {
	q := New(tx)
	id, err := q.CreateAccount(ctx, CreateAccountParams{
		Kind:       AccountAccountKindSuperadmin,
		Name:       s.Name,
		Email:      s.Email,
		UserHandle: s.UserHandle,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("account: create superadmin: %w", err)
	}
	transports := s.Passkey.Transports
	if transports == nil {
		transports = []string{} // the column is NOT NULL
	}
	err = q.CreatePasskey(ctx, CreatePasskeyParams{
		AccountID:      id,
		CredentialID:   s.Passkey.CredentialID,
		PublicKey:      s.Passkey.PublicKey,
		SignCount:      int64(s.Passkey.SignCount),
		Aaguid:         s.Passkey.AAGUID,
		Transports:     transports,
		BackupEligible: s.Passkey.BackupEligible,
		BackupState:    s.Passkey.BackupState,
	})
	if err != nil {
		return uuid.Nil, fmt.Errorf("account: create passkey: %w", err)
	}
	return id, nil
}
