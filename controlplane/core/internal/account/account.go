// Package account owns the accounts, memberships, login data, links, sessions,
// and unfinished logins of an installation. The rules are in SPEC.md.
package account

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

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

// Kind is the kind of an account (D-472).
type Kind string

// The kinds of account.
const (
	KindSuperadmin Kind = "superadmin"
	KindMember     Kind = "member"
)

// Account is one person in an installation.
type Account struct {
	ID         uuid.UUID
	Kind       Kind
	Name       string
	Email      string
	UserHandle []byte
	CreatedAt  time.Time
}

var (
	// ErrEmailTaken means the address belongs to another account of this kind.
	ErrEmailTaken = errors.New("account: address belongs to an account of this kind")
	// ErrAccountNotFound means no account of the asked kind matches.
	ErrAccountNotFound = errors.New("account: no such account")
	// ErrPasskeyNotFound means no passkey matches.
	ErrPasskeyNotFound = errors.New("account: no such passkey")
	// ErrMembershipNotFound means the account holds no membership in the organisation.
	ErrMembershipNotFound = errors.New("account: no such membership")
)

const (
	userHandleLen = 32
	// The unique indexes on lower(email), one per kind (migrations 00003 and 00008).
	superadminEmailConstraint = "account_superadmin_email_key"
	memberEmailConstraint     = "account_member_email_key"
)

func toAccount(id uuid.UUID, kind Kind, name, email string, handle []byte, createdAt pgtype.Timestamptz) Account {
	return Account{ID: id, Kind: kind, Name: name, Email: email, UserHandle: handle, CreatedAt: createdAt.Time}
}

func isEmailTaken(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505" &&
		(pgErr.ConstraintName == superadminEmailConstraint || pgErr.ConstraintName == memberEmailConstraint)
}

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

// AccountExists answers whether the installation holds any account. The start
// of the keyring needs it to tell a fresh installation from a lost one.
func AccountExists(ctx context.Context, r db.Reader) (bool, error) {
	ok, err := New(r).AccountExists(ctx)
	if err != nil {
		return false, fmt.Errorf("account: check accounts: %w", err)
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
	if isEmailTaken(err) {
		return uuid.Nil, ErrEmailTaken
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("account: create superadmin: %w", err)
	}
	if err := AddPasskey(ctx, tx, id, s.Passkey); err != nil {
		return uuid.Nil, err
	}
	return id, nil
}

// AddPasskey adds a passkey and keeps every earlier passkey and session of the
// account (D-646).
func AddPasskey(ctx context.Context, tx db.Tx, accountID uuid.UUID, p Passkey) error {
	transports := p.Transports
	if transports == nil {
		transports = []string{} // the column is NOT NULL
	}
	err := New(tx).CreatePasskey(ctx, CreatePasskeyParams{
		AccountID:      accountID,
		CredentialID:   p.CredentialID,
		PublicKey:      p.PublicKey,
		SignCount:      int64(p.SignCount),
		Aaguid:         p.AAGUID,
		Transports:     transports,
		BackupEligible: p.BackupEligible,
		BackupState:    p.BackupState,
	})
	if err != nil {
		return fmt.Errorf("account: create passkey: %w", err)
	}
	return nil
}

// FindPasskey returns the passkey with its account, or ErrPasskeyNotFound.
func FindPasskey(ctx context.Context, r db.Reader, credentialID []byte) (Passkey, Account, error) {
	row, err := New(r).FindPasskey(ctx, credentialID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Passkey{}, Account{}, ErrPasskeyNotFound
	}
	if err != nil {
		return Passkey{}, Account{}, fmt.Errorf("account: find passkey: %w", err)
	}
	p := Passkey{
		CredentialID:   row.CredentialID,
		PublicKey:      row.PublicKey,
		SignCount:      uint32(row.SignCount), // the column checks 0 to 4294967295
		AAGUID:         row.Aaguid,
		Transports:     row.Transports,
		BackupEligible: row.BackupEligible,
		BackupState:    row.BackupState,
	}
	return p, toAccount(row.AccountID, Kind(row.Kind), row.Name, row.Email, row.UserHandle, row.CreatedAt), nil
}

// UsePasskey stores the sign count and backup state of a login.
func UsePasskey(ctx context.Context, tx db.Tx, credentialID []byte, signCount uint32, backupState bool) error {
	n, err := New(tx).UsePasskey(ctx, UsePasskeyParams{
		SignCount:    int64(signCount),
		BackupState:  backupState,
		CredentialID: credentialID,
	})
	if err != nil {
		return fmt.Errorf("account: use passkey: %w", err)
	}
	if n == 0 {
		return ErrPasskeyNotFound
	}
	return nil
}

// EmailTaken answers whether a superadmin holds the address, in any letter case.
func EmailTaken(ctx context.Context, r db.Reader, email string) (bool, error) {
	ok, err := New(r).EmailTaken(ctx, email)
	if err != nil {
		return false, fmt.Errorf("account: check address: %w", err)
	}
	return ok, nil
}

// FindSuperadmin returns the superadmin with the ID, or ErrAccountNotFound.
func FindSuperadmin(ctx context.Context, r db.Reader, id uuid.UUID) (Account, error) {
	row, err := New(r).FindSuperadmin(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrAccountNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("account: find superadmin: %w", err)
	}
	return toAccount(row.ID, KindSuperadmin, row.Name, row.Email, row.UserHandle, row.CreatedAt), nil
}

// FindSuperadminByEmail compares with lower(email).
func FindSuperadminByEmail(ctx context.Context, r db.Reader, email string) (Account, error) {
	row, err := New(r).FindSuperadminByEmail(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return Account{}, ErrAccountNotFound
	}
	if err != nil {
		return Account{}, fmt.Errorf("account: find superadmin by address: %w", err)
	}
	return toAccount(row.ID, KindSuperadmin, row.Name, row.Email, row.UserHandle, row.CreatedAt), nil
}

// ListSuperadmins returns up to limit superadmins ordered by id, after the ID
// after, and the total number of superadmins.
func ListSuperadmins(ctx context.Context, r db.Reader, after uuid.UUID, limit int) ([]Account, int, error) {
	q := New(r)
	rows, err := q.ListSuperadmins(ctx, ListSuperadminsParams{After: after, N: int32(limit)}) //nolint:gosec // callers bound the page size
	if err != nil {
		return nil, 0, fmt.Errorf("account: list superadmins: %w", err)
	}
	total, err := q.CountSuperadmins(ctx)
	if err != nil {
		return nil, 0, fmt.Errorf("account: count superadmins: %w", err)
	}
	page := make([]Account, len(rows))
	for i, row := range rows {
		page[i] = toAccount(row.ID, KindSuperadmin, row.Name, row.Email, row.UserHandle, row.CreatedAt)
	}
	return page, int(total), nil
}
