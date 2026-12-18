package login

import (
	"context"
	"errors"

	"github.com/google/uuid"

	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// liveSession finds the session of a sudo call, or answers not_found (login spec §4.3).
func (s *IssuerService) liveSession(ctx context.Context, r db.Reader, id string) (account.Session, error) {
	sessionID, err := uuid.Parse(id)
	if err != nil {
		return account.Session{}, errNotFound("session not found")
	}
	session, err := account.FindSessionByID(ctx, r, sessionID)
	if errors.Is(err, account.ErrSessionInvalid) {
		return account.Session{}, errNotFound("session not found")
	}
	return session, err
}

// BeginSudo returns the passkeys of the account of the session, and whether it
// has an authenticator.
func (s *IssuerService) BeginSudo(ctx context.Context, req *issuerv1.BeginSudoRequest) (*issuerv1.BeginSudoResponse, error) {
	session, err := s.liveSession(ctx, s.pool, req.GetSessionId())
	if err != nil {
		return nil, err
	}
	ids, err := account.ListPasskeyIDs(ctx, s.pool, session.Account.ID)
	if err != nil {
		return nil, err
	}
	_, err = account.FindAuthenticator(ctx, s.pool, session.Account.ID)
	if err != nil && !errors.Is(err, account.ErrNoAuthenticator) {
		return nil, err
	}
	return &issuerv1.BeginSudoResponse{
		AccountId:        publicid.Format(publicid.Account, session.Account.ID),
		CredentialIds:    ids,
		HasAuthenticator: err == nil,
	}, nil
}

// FindSudoAuthenticator counts an attempt for the address of the account, as
// StartCodeLogin does, and returns the encrypted secret.
func (s *IssuerService) FindSudoAuthenticator(ctx context.Context, req *issuerv1.FindSudoAuthenticatorRequest) (*issuerv1.FindSudoAuthenticatorResponse, error) {
	session, err := s.liveSession(ctx, s.pool, req.GetSessionId())
	if err != nil {
		return nil, err
	}
	authenticator, err := account.FindAuthenticator(ctx, s.pool, session.Account.ID)
	if errors.Is(err, account.ErrNoAuthenticator) {
		return nil, errNotFound("authenticator not found")
	}
	if err != nil {
		return nil, err
	}
	hash, err := s.addressHash(ctx, session.Account.Email)
	if err != nil {
		return nil, err
	}
	attempt, err := s.addAttempt(ctx, hash)
	if err != nil {
		return nil, err
	}
	return &issuerv1.FindSudoAuthenticatorResponse{
		AccountId:     publicid.Format(publicid.Account, session.Account.ID),
		Secret:        fromSecret(authenticator.Secret),
		AttemptId:     attempt.ID.String(),
		Authenticator: fromRowVersion(authenticator.Row),
	}, nil
}

// RenewSudo uses the proof and renews sudo mode with a new session value, in
// one transaction. The cookie leaves only after the commit.
func (s *IssuerService) RenewSudo(ctx context.Context, req *issuerv1.RenewSudoRequest) (*issuerv1.RenewSudoResponse, error) {
	session, err := s.liveSession(ctx, s.pool, req.GetSessionId())
	if err != nil {
		return nil, err
	}
	passkey, code := req.GetPasskey(), req.GetCode()
	if (passkey == nil) == (code == nil) {
		return nil, errInvalid("exactly one proof is required")
	}
	// The keyring runs outside every transaction (D-300).
	var hash []byte
	if code != nil {
		if hash, err = s.addressHash(ctx, session.Account.Email); err != nil {
			return nil, err
		}
	}

	var (
		value   account.SessionValue
		renewed account.Session
	)
	err = s.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		if passkey != nil {
			_, owner, err := account.FindPasskey(ctx, tx, passkey.GetCredentialId())
			if errors.Is(err, account.ErrPasskeyNotFound) || (err == nil && owner.ID != session.Account.ID) {
				return errMismatch()
			}
			if err != nil {
				return err
			}
			if err := account.UsePasskey(ctx, tx, passkey.GetCredentialId(), passkey.GetSignCount(), passkey.GetBackupState()); err != nil {
				return err
			}
		} else {
			if err := account.AdvanceStep(ctx, tx, session.Account.ID, code.GetStep(), rowVersion(code.GetAuthenticator())); err != nil {
				return err
			}
			if err := account.ResetAttempts(ctx, tx, hash); err != nil {
				return err
			}
		}
		var err error
		value, renewed, err = account.RenewSudo(ctx, tx, session.ID, s.sudoLength)
		return err
	})
	if errors.Is(err, account.ErrSessionInvalid) {
		return nil, errNotFound("session not found")
	}
	if err != nil {
		return nil, passwordLoginError(err)
	}
	s.log.InfoContext(ctx, "sudo started", "account_id", publicid.Format(publicid.Account, session.Account.ID))
	return &issuerv1.RenewSudoResponse{SetCookie: SessionCookie(s.publicURL, value, renewed.ExpiresAt)}, nil
}

// EndSudo ends sudo mode and keeps the session and its value.
func (s *IssuerService) EndSudo(ctx context.Context, req *issuerv1.EndSudoRequest) (*issuerv1.EndSudoResponse, error) {
	session, err := s.liveSession(ctx, s.pool, req.GetSessionId())
	if err != nil {
		return nil, err
	}
	err = s.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		return account.EndSudo(ctx, tx, session.ID)
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "sudo ended", "account_id", publicid.Format(publicid.Account, session.Account.ID))
	return &issuerv1.EndSudoResponse{}, nil
}
