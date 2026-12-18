package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

// Secret is an encrypted authenticator secret.
type Secret struct {
	Ciphertext []byte
	KeyID      string
}

// RecoveryCodeHash is the MAC of one recovery code.
type RecoveryCodeHash struct {
	Hash  []byte
	KeyID string
}

// PasswordData is the password login data of a member.
type PasswordData struct {
	PasswordHash  string
	Secret        Secret
	LastStep      int64
	RecoveryCodes []RecoveryCodeHash // 10
}

// LoginData is what CreateMember and ReplaceLoginData store. Exactly one of
// both fields is set.
type LoginData struct {
	Passkey  *Passkey
	Password *PasswordData
}

var errLoginData = errors.New("account: login data needs exactly one of passkey and password")

func (d LoginData) valid() bool {
	return (d.Passkey != nil) != (d.Password != nil)
}

// FindMember returns the member with the ID, or ErrAccountNotFound.
func FindMember(ctx context.Context, r db.Reader, id uuid.UUID) (Account, error) {
	row, err := New(r).FindMember(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrAccountNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("account: find member: %w", err)
	}
	return toAccount(row.ID, KindMember, row.Name, row.Email, row.UserHandle, row.CreatedAt), nil
}

// FindMemberByEmail compares with lower(email) (D-689).
func FindMemberByEmail(ctx context.Context, r db.Reader, email string) (Account, error) {
	row, err := New(r).FindMemberByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrAccountNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("account: find member by address: %w", err)
	}
	return toAccount(row.ID, KindMember, row.Name, row.Email, row.UserHandle, row.CreatedAt), nil
}

// LockMember locks the row of a member until the transaction ends. A
// superadmin matches nothing.
func LockMember(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	if _, err := New(tx).LockMember(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return ErrAccountNotFound
	} else if err != nil {
		return fmt.Errorf("account: lock member: %w", err)
	}
	return nil
}

// CreateMember inserts the member under a.ID with its login data. a.Kind is
// ignored: this function creates members only.
func CreateMember(ctx context.Context, tx db.Tx, a Account, d LoginData) error {
	if !d.valid() {
		return errLoginData
	}
	err := New(tx).CreateMemberAccount(ctx, CreateMemberAccountParams{
		ID:         a.ID,
		Name:       a.Name,
		Email:      a.Email,
		UserHandle: a.UserHandle,
	})
	if isEmailTaken(err) {
		return ErrEmailTaken
	}
	if err != nil {
		return fmt.Errorf("account: create member: %w", err)
	}
	return storeLoginData(ctx, tx, a.ID, d)
}

// ReplaceLoginData deletes all login data of the member and its password
// logins, then its sessions, and stores d. A login in progress cannot outlive
// the reset in this order (D-679).
func ReplaceLoginData(ctx context.Context, tx db.Tx, accountID uuid.UUID, d LoginData) error {
	if !d.valid() {
		return errLoginData
	}
	if err := LockMember(ctx, tx, accountID); err != nil { // refuses a superadmin (D-646)
		return err
	}
	q := New(tx)
	steps := []struct {
		name string
		do   func(context.Context, uuid.UUID) error
	}{
		{"password", q.DeletePassword},
		{"passkeys", q.DeletePasskeys},
		{"authenticator", q.DeleteAuthenticator},
		{"recovery codes", q.DeleteRecoveryCodes},
		{"password logins", q.DeletePasswordLogins},
		{"sessions", q.DeleteAccountSessions},
	}
	for _, s := range steps {
		if err := s.do(ctx, accountID); err != nil {
			return fmt.Errorf("account: delete %s: %w", s.name, err)
		}
	}
	return storeLoginData(ctx, tx, accountID, d)
}

func storeLoginData(ctx context.Context, tx db.Tx, accountID uuid.UUID, d LoginData) error {
	if d.Passkey != nil {
		return AddPasskey(ctx, tx, accountID, *d.Passkey)
	}
	p := d.Password
	q := New(tx)
	if err := q.CreatePassword(ctx, CreatePasswordParams{AccountID: accountID, PasswordHash: p.PasswordHash}); err != nil {
		return fmt.Errorf("account: create password: %w", err)
	}
	if err := q.CreateAuthenticator(ctx, CreateAuthenticatorParams{
		AccountID: accountID,
		Secret:    p.Secret.Ciphertext,
		KeyID:     p.Secret.KeyID,
		LastStep:  p.LastStep,
	}); err != nil {
		return fmt.Errorf("account: create authenticator: %w", err)
	}
	return insertRecoveryCodes(ctx, q, accountID, p.RecoveryCodes)
}

func insertRecoveryCodes(ctx context.Context, q *Queries, accountID uuid.UUID, codes []RecoveryCodeHash) error {
	hashes := make([][]byte, len(codes))
	keyIDs := make([]string, len(codes))
	for i, c := range codes {
		hashes[i], keyIDs[i] = c.Hash, c.KeyID
	}
	if err := q.CreateRecoveryCodes(ctx, CreateRecoveryCodesParams{AccountID: accountID, CodeHashes: hashes, KeyIds: keyIDs}); err != nil {
		return fmt.Errorf("account: create recovery codes: %w", err)
	}
	return nil
}

// CreateMembership adds a membership. An existing one counts as success. A
// superadmin or an unknown account gets ErrAccountNotFound (D-438).
func CreateMembership(ctx context.Context, tx db.Tx, accountID, organisationID uuid.UUID) error {
	n, err := New(tx).CreateMembership(ctx, CreateMembershipParams{AccountID: accountID, OrganisationID: organisationID})
	if err != nil {
		return fmt.Errorf("account: create membership: %w", err)
	}
	if n > 0 {
		return nil
	}
	// No new row: the account is no member, or the membership exists already.
	isMember, err := New(tx).MemberExists(ctx, accountID)
	if err != nil {
		return fmt.Errorf("account: find member: %w", err)
	}
	if !isMember {
		return ErrAccountNotFound
	}
	return nil
}

func toSecret(ciphertext []byte, keyID string) Secret {
	return Secret{Ciphertext: ciphertext, KeyID: keyID}
}
