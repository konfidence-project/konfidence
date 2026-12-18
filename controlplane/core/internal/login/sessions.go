package login

import (
	"context"
	"errors"
	"log/slog"

	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/db"
)

// Sessions finds the caller behind a cookie for the access chain (access spec §4.1).
type Sessions struct {
	pool *db.Pool
}

var _ access.Sessions = (*Sessions)(nil)

// NewSessions returns the lookup of sessions on p.
func NewSessions(p *db.Pool) *Sessions { return &Sessions{pool: p} }

// FindCaller resolves a cookie value. An unknown, ended, or expired session is
// Anonymous without an error, so a stale cookie never breaks an open method.
func (s *Sessions) FindCaller(ctx context.Context, value string) (access.Caller, error) {
	session, err := account.FindSession(ctx, s.pool, account.SessionValue(value))
	if errors.Is(err, account.ErrSessionInvalid) {
		return access.Caller{}, nil
	}
	if err != nil {
		return access.Caller{}, err
	}
	kind := access.Superadmin
	if session.Account.Kind == account.KindMember {
		kind = access.Member
	}
	caller := access.Caller{Kind: kind, AccountID: session.Account.ID, SessionID: session.ID}
	// The read returns SudoUntil only while sudo mode lasts, by the clock of
	// the database (account spec §8f).
	if session.SudoUntil != nil {
		caller.SudoUntil = *session.SudoUntil
	}
	// The touch writes at most once a minute. Losing it costs a stale
	// "last active" time and nothing else, so it never fails the request.
	err = s.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		return account.TouchSession(ctx, tx, session.ID)
	})
	if err != nil {
		slog.WarnContext(ctx, "session touch failed", "session_id", session.ID.String())
	}
	return caller, nil
}
