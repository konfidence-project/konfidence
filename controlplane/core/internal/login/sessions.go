package login

import (
	"context"
	"errors"

	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/db"
)

// Sessions finds the caller behind a cookie for the access chain (access spec §4.1).
type Sessions struct {
	r db.Reader
}

var _ access.Sessions = (*Sessions)(nil)

// NewSessions returns the lookup of sessions on r.
func NewSessions(r db.Reader) *Sessions { return &Sessions{r: r} }

// FindCaller resolves a cookie value. An unknown, ended, or expired session is
// Anonymous without an error, so a stale cookie never breaks an open method.
func (s *Sessions) FindCaller(ctx context.Context, value string) (access.Caller, error) {
	session, err := account.FindSession(ctx, s.r, account.SessionValue(value))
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
	return access.Caller{Kind: kind, AccountID: session.Account.ID, SessionID: session.ID}, nil
}
