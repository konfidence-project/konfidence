package account

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konfidence.cloud/controlplane/core/internal/db"
)

// Session is the row behind a session cookie.
type Session struct {
	ID        uuid.UUID
	Account   Account
	ExpiresAt time.Time
}

// SessionValue is the secret of a session cookie. It never reaches the database.
type SessionValue string

// ErrSessionInvalid means the session is unknown or expired.
var ErrSessionInvalid = errors.New("account: session is unknown or expired")

// CreateSession starts a session of 12 hours, deletes the session replaced
// (the zero value replaces nothing), and deletes up to 100 expired sessions (D-645).
func CreateSession(ctx context.Context, tx db.Tx, accountID uuid.UUID, replaced uuid.UUID) (SessionValue, Session, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", Session{}, fmt.Errorf("account: draw session value: %w", err)
	}
	q := New(tx)
	if replaced != uuid.Nil {
		if err := q.DeleteSession(ctx, replaced); err != nil {
			return "", Session{}, fmt.Errorf("account: delete replaced session: %w", err)
		}
	}
	if err := q.DeleteExpiredSessions(ctx); err != nil {
		return "", Session{}, fmt.Errorf("account: delete expired sessions: %w", err)
	}
	row, err := q.CreateSession(ctx, CreateSessionParams{AccountID: accountID, ValueHash: hashToken(raw)})
	if err != nil {
		return "", Session{}, fmt.Errorf("account: create session: %w", err)
	}
	// The session row is visible to its own transaction, so one join gives the account.
	sess, err := FindSessionByID(ctx, tx, row.ID)
	if err != nil {
		return "", Session{}, err
	}
	return SessionValue(base64.RawURLEncoding.EncodeToString(raw)), sess, nil
}

func toSession(id uuid.UUID, expires pgtype.Timestamptz, accountID uuid.UUID, kind AccountAccountKind, name, email string, handle []byte, createdAt pgtype.Timestamptz) Session {
	return Session{ID: id, Account: toAccount(accountID, Kind(kind), name, email, handle, createdAt), ExpiresAt: expires.Time}
}

// FindSession looks a session up by the hash of its value.
func FindSession(ctx context.Context, r db.Reader, value SessionValue) (Session, error) {
	raw, err := base64.RawURLEncoding.Strict().DecodeString(string(value))
	if err != nil || len(raw) != tokenBytes {
		return Session{}, ErrSessionInvalid
	}
	row, err := New(r).FindSession(ctx, hashToken(raw))
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrSessionInvalid
	}
	if err != nil {
		return Session{}, fmt.Errorf("account: find session: %w", err)
	}
	return toSession(row.ID, row.ExpiresAt, row.AccountID, row.Kind, row.Name, row.Email, row.UserHandle, row.CreatedAt), nil
}

// FindSessionByID returns a live session by its ID.
func FindSessionByID(ctx context.Context, r db.Reader, id uuid.UUID) (Session, error) {
	row, err := New(r).FindSessionByID(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Session{}, ErrSessionInvalid
	}
	if err != nil {
		return Session{}, fmt.Errorf("account: find session by id: %w", err)
	}
	return toSession(row.ID, row.ExpiresAt, row.AccountID, row.Kind, row.Name, row.Email, row.UserHandle, row.CreatedAt), nil
}

// EndSession deletes the session. It succeeds when the session is gone.
func EndSession(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	if err := New(tx).DeleteSession(ctx, id); err != nil {
		return fmt.Errorf("account: end session: %w", err)
	}
	return nil
}
