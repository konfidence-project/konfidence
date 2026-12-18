package account

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"fmt"
	"net/netip"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konfidence.cloud/controlplane/core/internal/db"
)

// Session is the row behind a session cookie.
type Session struct {
	ID           uuid.UUID
	Account      Account
	ExpiresAt    time.Time
	SudoUntil    *time.Time // nil without sudo mode
	UserAgent    string
	IPAddress    netip.Addr // the zero value when unknown
	CreatedAt    time.Time  // the login time
	LastActiveAt time.Time
}

// SessionValue is the secret of a session cookie. It never reaches the database.
type SessionValue string

// ErrSessionInvalid means the session is unknown or expired.
var ErrSessionInvalid = errors.New("account: session is unknown or expired")

// maxUserAgent is the longest user agent that CreateSession stores.
const maxUserAgent = 512

// NewSession is the input of CreateSession.
type NewSession struct {
	AccountID  uuid.UUID
	Replaced   uuid.UUID     // the session that this login replaces; zero replaces nothing
	UserAgent  string        // raw, cut to 512 bytes by CreateSession
	IPAddress  netip.Addr    // the zero value when unknown
	SudoLength time.Duration // core.sudo.length
}

func cutUserAgent(s string) string {
	if len(s) <= maxUserAgent {
		return s
	}
	n := maxUserAgent
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}

func ipPtr(a netip.Addr) *netip.Addr {
	if !a.IsValid() {
		return nil
	}
	return &a
}

func newSessionValue() ([]byte, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, fmt.Errorf("account: draw session value: %w", err)
	}
	return raw, nil
}

// CreateSession starts a session of 12 hours in sudo mode, deletes the session
// replaced (the zero value replaces nothing), and deletes up to 100 expired
// sessions (D-645). A member gets last_login_at.
func CreateSession(ctx context.Context, tx db.Tx, n NewSession) (SessionValue, Session, error) {
	raw, err := newSessionValue()
	if err != nil {
		return "", Session{}, err
	}
	q := New(tx)
	if n.Replaced != uuid.Nil {
		if err := q.DeleteSession(ctx, n.Replaced); err != nil {
			return "", Session{}, fmt.Errorf("account: delete replaced session: %w", err)
		}
	}
	if err := q.DeleteExpiredSessions(ctx); err != nil {
		return "", Session{}, fmt.Errorf("account: delete expired sessions: %w", err)
	}
	row, err := q.CreateSession(ctx, CreateSessionParams{
		AccountID:  n.AccountID,
		ValueHash:  hashToken(raw),
		SudoLength: interval(n.SudoLength),
		UserAgent:  cutUserAgent(n.UserAgent),
		IpAddress:  ipPtr(n.IPAddress),
	})
	if err != nil {
		return "", Session{}, fmt.Errorf("account: create session: %w", err)
	}
	if err := q.SetLastLogin(ctx, n.AccountID); err != nil {
		return "", Session{}, fmt.Errorf("account: set last login: %w", err)
	}
	// The session row is visible to its own transaction, so one join gives the account.
	sess, err := FindSessionByID(ctx, tx, row.ID)
	if err != nil {
		return "", Session{}, err
	}
	return SessionValue(base64.RawURLEncoding.EncodeToString(raw)), sess, nil
}

type sessionRow struct {
	ID           uuid.UUID
	ExpiresAt    pgtype.Timestamptz
	SudoUntil    pgtype.Timestamptz
	UserAgent    string
	IpAddress    *netip.Addr
	LoginAt      pgtype.Timestamptz
	LastActiveAt pgtype.Timestamptz
	AccountID    uuid.UUID
	Kind         AccountAccountKind
	Name         string
	Email        string
	UserHandle   []byte
	CreatedAt    pgtype.Timestamptz
}

func toSession(row sessionRow) Session {
	s := Session{
		ID:           row.ID,
		Account:      toAccount(row.AccountID, Kind(row.Kind), row.Name, row.Email, row.UserHandle, row.CreatedAt),
		ExpiresAt:    row.ExpiresAt.Time,
		UserAgent:    row.UserAgent,
		CreatedAt:    row.LoginAt.Time,
		LastActiveAt: row.LastActiveAt.Time,
	}
	if row.SudoUntil.Valid {
		t := row.SudoUntil.Time
		s.SudoUntil = &t
	}
	if row.IpAddress != nil {
		s.IPAddress = *row.IpAddress
	}
	return s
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
	return toSession(sessionRow(row)), nil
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
	return toSession(sessionRow(row)), nil
}

// EndSession deletes the session. It succeeds when the session is gone.
func EndSession(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	if err := New(tx).DeleteSession(ctx, id); err != nil {
		return fmt.Errorf("account: end session: %w", err)
	}
	return nil
}

// TouchSession records the activity of a session. It writes at most once a
// minute and succeeds when the session has ended (D-753).
func TouchSession(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	if err := New(tx).TouchSession(ctx, id); err != nil {
		return fmt.Errorf("account: touch session: %w", err)
	}
	return nil
}

// RenewSudo sets sudo_until and draws a new session value, so the old value
// stops working at the commit. It returns ErrSessionInvalid for an unknown or
// expired session.
func RenewSudo(ctx context.Context, tx db.Tx, sessionID uuid.UUID, length time.Duration) (SessionValue, Session, error) {
	raw, err := newSessionValue()
	if err != nil {
		return "", Session{}, err
	}
	row, err := New(tx).RenewSudo(ctx, RenewSudoParams{
		ValueHash: hashToken(raw),
		Length:    interval(length),
		ID:        sessionID,
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return "", Session{}, ErrSessionInvalid
	}
	if err != nil {
		return "", Session{}, fmt.Errorf("account: renew sudo: %w", err)
	}
	return SessionValue(base64.RawURLEncoding.EncodeToString(raw)), toSession(sessionRow(row)), nil
}

// EndSudo leaves sudo mode. It succeeds when the session no longer exists.
func EndSudo(ctx context.Context, tx db.Tx, sessionID uuid.UUID) error {
	if err := New(tx).EndSudo(ctx, sessionID); err != nil {
		return fmt.Errorf("account: end sudo: %w", err)
	}
	return nil
}

// ListSessions returns the live sessions of the account, the most recently
// active first.
func ListSessions(ctx context.Context, r db.Reader, accountID uuid.UUID) ([]Session, error) {
	rows, err := New(r).ListSessions(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("account: list sessions: %w", err)
	}
	out := make([]Session, len(rows))
	for i, row := range rows {
		out[i] = toSession(sessionRow(row))
	}
	return out, nil
}

// EndSessions deletes every session of the account and returns how many.
func EndSessions(ctx context.Context, tx db.Tx, accountID uuid.UUID) (int, error) {
	n, err := New(tx).DeleteAccountSessions(ctx, accountID)
	if err != nil {
		return 0, fmt.Errorf("account: end sessions: %w", err)
	}
	return int(n), nil
}
