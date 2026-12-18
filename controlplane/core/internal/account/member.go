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
		{"sessions", func(ctx context.Context, id uuid.UUID) error {
			_, err := q.DeleteAccountSessions(ctx, id)
			return err
		}},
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
		// A reset link of the member must not outlive the new membership (D-805).
		if err := New(tx).EndMemberResetLinks(ctx, uuid.NullUUID{UUID: accountID, Valid: true}); err != nil {
			return fmt.Errorf("account: end member reset links: %w", err)
		}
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

// Member is one member of one organisation, for the member list and the member page.
type Member struct {
	AccountID        uuid.UUID
	Name             string
	Email            string
	OrganisationRole string // a value of binding.role, empty without a binding on the organisation
	ProjectCount     int    // projects with a binding of the member
	LastLoginAt      *time.Time
}

// MemberFilter holds the terms of a listfilter.Filter. Every entry MUST hold.
type MemberFilter struct {
	TextPatterns []string // LIKE patterns on the name or the address
	Roles        []string // a value of binding.role, or "none" for no role on the organisation
}

// MemberCursor is the last member of the previous page.
type MemberCursor struct {
	Name string
	ID   uuid.UUID
}

func toMember(id uuid.UUID, name, email string, lastLogin pgtype.Timestamptz, role string, projects int32) Member {
	m := Member{AccountID: id, Name: name, Email: email, OrganisationRole: role, ProjectCount: int(projects)}
	if lastLogin.Valid {
		t := lastLogin.Time
		m.LastLoginAt = &t
	}
	return m
}

// nonNil keeps an empty filter an empty array: "= ALL (NULL)" matches nothing,
// "= ALL ('{}')" matches everything.
func nonNil[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// DeleteMembership deletes the membership and returns how many the account
// still holds. The caller deletes the bindings first and calls EndSessions at
// zero (D-781).
func DeleteMembership(ctx context.Context, tx db.Tx, accountID, organisationID uuid.UUID) (int, error) {
	q := New(tx)
	n, err := q.DeleteMembership(ctx, DeleteMembershipParams{AccountID: accountID, OrganisationID: organisationID})
	if err != nil {
		return 0, fmt.Errorf("account: delete membership: %w", err)
	}
	if n == 0 {
		return 0, ErrMembershipNotFound
	}
	remaining, err := q.CountMemberships(ctx, accountID)
	if err != nil {
		return 0, fmt.Errorf("account: count memberships: %w", err)
	}
	return int(remaining), nil
}

// CountMemberships counts the memberships of the account at the time of the call.
func CountMemberships(ctx context.Context, r db.Reader, accountID uuid.UUID) (int, error) {
	n, err := New(r).CountMemberships(ctx, accountID)
	if err != nil {
		return 0, fmt.Errorf("account: count memberships: %w", err)
	}
	return int(n), nil
}

// FindMembership returns the member of one organisation, or ErrMembershipNotFound.
func FindMembership(ctx context.Context, r db.Reader, accountID, organisationID uuid.UUID) (Member, error) {
	row, err := New(r).FindMembership(ctx, FindMembershipParams{AccountID: accountID, OrganisationID: organisationID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Member{}, ErrMembershipNotFound
	}
	if err != nil {
		return Member{}, fmt.Errorf("account: find membership: %w", err)
	}
	return toMember(row.ID, row.Name, row.Email, row.LastLoginAt, row.OrganisationRole, row.ProjectCount), nil
}

// ListMembers returns up to limit members ordered by name, then ID, after the
// cursor, and the number of all matches.
func ListMembers(ctx context.Context, r db.Reader, organisationID uuid.UUID, f MemberFilter, after MemberCursor, limit int) ([]Member, int, error) {
	q := New(r)
	rows, err := q.ListMembers(ctx, ListMembersParams{
		OrganisationID: organisationID,
		TextPatterns:   nonNil(f.TextPatterns),
		Roles:          nonNil(f.Roles),
		AfterName:      after.Name,
		AfterID:        after.ID,
		N:              int32(limit), //nolint:gosec // callers bound the page size
	})
	if err != nil {
		return nil, 0, fmt.Errorf("account: list members: %w", err)
	}
	total, err := q.CountMembers(ctx, CountMembersParams{
		OrganisationID: organisationID,
		TextPatterns:   nonNil(f.TextPatterns),
		Roles:          nonNil(f.Roles),
	})
	if err != nil {
		return nil, 0, fmt.Errorf("account: count members: %w", err)
	}
	page := make([]Member, len(rows))
	for i, row := range rows {
		page[i] = toMember(row.ID, row.Name, row.Email, row.LastLoginAt, row.OrganisationRole, row.ProjectCount)
	}
	return page, int(total), nil
}
