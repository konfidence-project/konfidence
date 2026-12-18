package account

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konfidence.cloud/controlplane/core/internal/db"
)

// PasswordLogin is a login whose password was correct and whose second factor is open.
type PasswordLogin struct {
	ID            uuid.UUID
	Account       Account
	AddressHash   []byte
	Secret        Secret
	Authenticator RowVersion // the row that Secret came from
	NewSecret     *Secret    // set once a recovery code passed
}

// RowVersion names one state of a row: its ID and its version column (D-744).
type RowVersion struct {
	ID      uuid.UUID
	Version int64
}

var (
	// ErrPasswordLoginInvalid means no live password login is in the asked state.
	ErrPasswordLoginInvalid = errors.New("account: no live password login in this state")
	// ErrCodeUsed means the code or recovery code is unknown or used, or that
	// the authenticator behind a code is gone or has another version.
	ErrCodeUsed = errors.New("account: code is unknown or used")
	// ErrPasswordChanged means the password row is gone or has another version
	// than the one that a login read.
	ErrPasswordChanged = errors.New("account: password changed")
)

// Password is the stored hash of a member, and the row that it came from.
type Password struct {
	AccountID uuid.UUID
	Hash      string
	Row       RowVersion
}

// FindPassword finds a member with a password. It compares with lower(email).
func FindPassword(ctx context.Context, r db.Reader, email string) (Password, error) {
	row, err := New(r).FindPasswordHash(ctx, email)
	if errors.Is(err, pgx.ErrNoRows) {
		return Password{}, ErrAccountNotFound
	}
	if err != nil {
		return Password{}, fmt.Errorf("account: find password hash: %w", err)
	}
	return Password{AccountID: row.ID, Hash: row.PasswordHash, Row: RowVersion{ID: row.PasswordID, Version: row.PasswordVersion}}, nil
}

// LockPassword returns ErrPasswordChanged unless the member still has the
// password row that a login read. It holds a share lock until the transaction
// ends, so a reset waits instead of slipping between the check and the login.
func LockPassword(ctx context.Context, tx db.Tx, email string, accountID uuid.UUID, row RowVersion) error {
	_, err := New(tx).LockPassword(ctx, LockPasswordParams{
		Email: email, AccountID: accountID, PasswordID: row.ID, PasswordVersion: row.Version,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrPasswordChanged
	}
	if err != nil {
		return fmt.Errorf("account: lock password: %w", err)
	}
	return nil
}

// FindPasswordHash finds a member with a password. It compares with lower(email).
func FindPasswordHash(ctx context.Context, r db.Reader, email string) (accountID uuid.UUID, passwordHash string, err error) {
	p, err := FindPassword(ctx, r, email)
	return p.AccountID, p.Hash, err
}

// CreatePasswordLogin stores the row for 5 minutes and deletes up to 100 expired ones.
func CreatePasswordLogin(ctx context.Context, tx db.Tx, accountID uuid.UUID, addressHash []byte) (uuid.UUID, error) {
	q := New(tx)
	if err := q.DeleteExpiredPasswordLogins(ctx); err != nil {
		return uuid.Nil, fmt.Errorf("account: delete expired password logins: %w", err)
	}
	id, err := q.CreatePasswordLogin(ctx, CreatePasswordLoginParams{AccountID: accountID, AddressHash: addressHash})
	if err != nil {
		return uuid.Nil, fmt.Errorf("account: create password login: %w", err)
	}
	return id, nil
}

// FindPasswordLogin returns the live password login, or ErrPasswordLoginInvalid.
func FindPasswordLogin(ctx context.Context, r db.Reader, id uuid.UUID) (PasswordLogin, error) {
	row, err := New(r).FindPasswordLogin(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return PasswordLogin{}, ErrPasswordLoginInvalid
	}
	if err != nil {
		return PasswordLogin{}, fmt.Errorf("account: find password login: %w", err)
	}
	l := PasswordLogin{
		ID:            row.ID,
		Account:       toAccount(row.AccountID, Kind(row.Kind), row.Name, row.Email, row.UserHandle, row.CreatedAt),
		AddressHash:   row.AddressHash,
		Secret:        toSecret(row.Secret, row.KeyID),
		Authenticator: RowVersion{ID: row.AuthenticatorID, Version: row.AuthenticatorVersion},
	}
	if row.NewSecret != nil {
		s := toSecret(row.NewSecret, row.NewKeyID.String)
		l.NewSecret = &s
	}
	return l, nil
}

// FinishCodeLogin stores step as last_step and deletes the login. It accepts a
// login without a new secret only. Of two calls with one code, one succeeds.
// It returns ErrCodeUsed unless the account still has the authenticator row
// that the code was checked against (D-744).
func FinishCodeLogin(ctx context.Context, tx db.Tx, id uuid.UUID, step int64, authenticator RowVersion) (PasswordLogin, error) {
	l, err := FindPasswordLogin(ctx, tx, id)
	if err != nil {
		return PasswordLogin{}, err
	}
	if l.NewSecret != nil {
		return PasswordLogin{}, ErrPasswordLoginInvalid
	}
	q := New(tx)
	// The delete comes first: of two calls with one login, one gets the row.
	if _, err := q.TakePasswordLoginWithCode(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return PasswordLogin{}, ErrPasswordLoginInvalid
	} else if err != nil {
		return PasswordLogin{}, fmt.Errorf("account: take password login: %w", err)
	}
	n, err := q.AdvanceAuthenticatorStep(ctx, AdvanceAuthenticatorStepParams{
		Step: step, AccountID: l.Account.ID, AuthenticatorID: authenticator.ID, AuthenticatorVersion: authenticator.Version,
	})
	if err != nil {
		return PasswordLogin{}, fmt.Errorf("account: advance authenticator step: %w", err)
	}
	if n == 0 {
		return PasswordLogin{}, ErrCodeUsed
	}
	return l, nil
}

// UseRecoveryCode deletes the code, stores next in the login, and lets the
// login live 1 hour from now. It accepts a login without a new secret only.
func UseRecoveryCode(ctx context.Context, tx db.Tx, id uuid.UUID, code RecoveryCodeHash, next Secret) (PasswordLogin, error) {
	l, err := FindPasswordLogin(ctx, tx, id)
	if err != nil {
		return PasswordLogin{}, err
	}
	if l.NewSecret != nil {
		return PasswordLogin{}, ErrPasswordLoginInvalid
	}
	q := New(tx)
	// The code goes first, so a wrong code leaves no new secret behind.
	n, err := q.DeleteRecoveryCode(ctx, DeleteRecoveryCodeParams{AccountID: l.Account.ID, CodeHash: code.Hash})
	if err != nil {
		return PasswordLogin{}, fmt.Errorf("account: delete recovery code: %w", err)
	}
	if n == 0 {
		return PasswordLogin{}, ErrCodeUsed
	}
	n, err = q.StoreNewSecret(ctx, StoreNewSecretParams{
		NewSecret: next.Ciphertext,
		NewKeyID:  pgtype.Text{String: next.KeyID, Valid: true},
		ID:        id,
	})
	if err != nil {
		return PasswordLogin{}, fmt.Errorf("account: store new secret: %w", err)
	}
	if n == 0 {
		return PasswordLogin{}, ErrPasswordLoginInvalid
	}
	l.NewSecret = &next
	return l, nil
}

// FinishNewAuthenticator replaces the authenticator, its last step, and every
// recovery code of the account, and deletes the login (D-680). It accepts a
// login with a new secret only. The returned Secret is the new one.
func FinishNewAuthenticator(ctx context.Context, tx db.Tx, id uuid.UUID, step int64, codes []RecoveryCodeHash) (PasswordLogin, error) {
	l, err := FindPasswordLogin(ctx, tx, id)
	if err != nil {
		return PasswordLogin{}, err
	}
	if l.NewSecret == nil {
		return PasswordLogin{}, ErrPasswordLoginInvalid
	}
	q := New(tx)
	taken, err := q.TakePasswordLoginWithNewSecret(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return PasswordLogin{}, ErrPasswordLoginInvalid
	}
	if err != nil {
		return PasswordLogin{}, fmt.Errorf("account: take password login: %w", err)
	}
	n, err := q.ReplaceAuthenticator(ctx, ReplaceAuthenticatorParams{
		Secret:    taken.NewSecret,
		KeyID:     taken.NewKeyID.String,
		Step:      step,
		AccountID: taken.AccountID,
	})
	if err != nil {
		return PasswordLogin{}, fmt.Errorf("account: replace authenticator: %w", err)
	}
	if n == 0 {
		// The step is not higher than the last one, so the code was used.
		return PasswordLogin{}, ErrCodeUsed
	}
	if err := q.DeleteRecoveryCodes(ctx, taken.AccountID); err != nil {
		return PasswordLogin{}, fmt.Errorf("account: delete recovery codes: %w", err)
	}
	if err := insertRecoveryCodes(ctx, q, taken.AccountID, codes); err != nil {
		return PasswordLogin{}, err
	}
	l.Secret, l.NewSecret = *l.NewSecret, nil
	return l, nil
}
