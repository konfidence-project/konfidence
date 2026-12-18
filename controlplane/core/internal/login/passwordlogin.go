package login

import (
	"context"
	"errors"
	"strings"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/durationpb"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

func errPrecondition(message string) error {
	return apierror.New(connect.CodeFailedPrecondition, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, message)
}

// errDelayed tells the issuer how long the address waits, rounded up to full seconds.
func errDelayed(wait time.Duration) error {
	seconds := (wait + time.Second - 1) / time.Second * time.Second
	return apierror.New(connect.CodeResourceExhausted, authv1alpha1.AuthErrorReason_LOGIN_DELAYED, "the address waits",
		&errdetails.RetryInfo{RetryDelay: durationpb.New(seconds)})
}

// addressHash asks the keyring for the MAC of the lowercase address. It runs
// outside every transaction (D-300).
func (s *IssuerService) addressHash(ctx context.Context, email string) ([]byte, error) {
	if email == "" {
		return nil, errInvalid("email is empty")
	}
	ctx, cancel := context.WithTimeout(ctx, issuerDeadline)
	defer cancel()
	res, err := s.keyring.Hmac(ctx, &keyringv1.HmacRequest{
		Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS,
		Data:    []byte(strings.ToLower(email)),
	})
	if err != nil {
		return nil, errIssuer("Hmac", err)
	}
	return res.GetMac(), nil
}

// addAttempt counts an attempt and commits it before anything is checked.
func (s *IssuerService) addAttempt(ctx context.Context, hash []byte) (account.Attempt, error) {
	var attempt account.Attempt
	err := s.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) (err error) {
		attempt, err = account.AddAttempt(ctx, tx, hash, s.now)
		return err
	})
	if err != nil {
		return account.Attempt{}, err
	}
	if attempt.Wait > 0 {
		return account.Attempt{}, errDelayed(attempt.Wait)
	}
	return attempt, nil
}

func parseUUID(s, field string) (uuid.UUID, error) {
	id, err := uuid.Parse(s)
	if err != nil {
		return uuid.Nil, errInvalid(field + " is invalid")
	}
	return id, nil
}

// rowVersion reads a Version of the issuer. An empty or unreadable one becomes
// the nil UUID, which names no row. The account functions then answer as for a
// row that changed, after their own checks of the state of the login.
func rowVersion(v *issuerv1.Version) account.RowVersion {
	id, err := uuid.Parse(v.GetId())
	if err != nil {
		return account.RowVersion{}
	}
	return account.RowVersion{ID: id, Version: v.GetVersion()}
}

func fromRowVersion(v account.RowVersion) *issuerv1.Version {
	return &issuerv1.Version{Id: v.ID.String(), Version: v.Version}
}

func parseReplaced(s string) (uuid.UUID, error) {
	if s == "" {
		return uuid.Nil, nil
	}
	return parseUUID(s, "replaced_session_id")
}

func toSecret(s *issuerv1.EncryptedSecret) (account.Secret, bool) {
	if len(s.GetCiphertext()) == 0 {
		return account.Secret{}, false
	}
	return account.Secret{Ciphertext: s.GetCiphertext(), KeyID: s.GetKeyId()}, true
}

func fromSecret(s account.Secret) *issuerv1.EncryptedSecret {
	return &issuerv1.EncryptedSecret{Ciphertext: s.Ciphertext, KeyId: s.KeyID}
}

// passwordLoginError maps the failures of the account functions of a password login.
func passwordLoginError(err error) error {
	switch {
	case errors.Is(err, account.ErrPasswordLoginInvalid):
		return errNotFound("login not found")
	case errors.Is(err, account.ErrCodeUsed):
		return errPrecondition("code is unknown or used")
	case errors.Is(err, account.ErrPasswordChanged):
		return errPrecondition("password changed")
	}
	return err
}

// StartPasswordLogin counts an attempt for the address and returns the stored
// hash. An unknown address, and a superadmin, get the same answer with empty fields.
func (s *IssuerService) StartPasswordLogin(ctx context.Context, req *issuerv1.StartPasswordLoginRequest) (*issuerv1.StartPasswordLoginResponse, error) {
	hash, err := s.addressHash(ctx, req.GetEmail())
	if err != nil {
		return nil, err
	}
	attempt, err := s.addAttempt(ctx, hash)
	if err != nil {
		return nil, err
	}
	// An unknown address gets the same fields, with an empty version.
	res := &issuerv1.StartPasswordLoginResponse{AttemptId: attempt.ID.String(), Password: &issuerv1.Version{}}
	found, err := account.FindPassword(ctx, s.pool, req.GetEmail())
	if errors.Is(err, account.ErrAccountNotFound) {
		return res, nil
	}
	if err != nil {
		return nil, err
	}
	res.AccountId = publicid.Format(publicid.Account, found.AccountID)
	res.PasswordHash = found.Hash
	res.Password = fromRowVersion(found.Row)
	return res, nil
}

// AcceptPassword takes back the attempt and creates the login challenge.
func (s *IssuerService) AcceptPassword(ctx context.Context, req *issuerv1.AcceptPasswordRequest) (*issuerv1.AcceptPasswordResponse, error) {
	accountID, err := publicid.Parse(publicid.Account, req.GetAccountId())
	if err != nil {
		return nil, errInvalid("account_id is invalid")
	}
	attemptID, err := parseUUID(req.GetAttemptId(), "attempt_id")
	if err != nil {
		return nil, err
	}
	hash, err := s.addressHash(ctx, req.GetEmail())
	if err != nil {
		return nil, err
	}
	password := rowVersion(req.GetPassword())
	var challengeID uuid.UUID
	err = s.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		// The lock holds until the challenge exists, so a reset that comes
		// later ends it (D-744, D-679).
		if err := account.LockPassword(ctx, tx, req.GetEmail(), accountID, password); err != nil {
			return err
		}
		if err := account.TakeBackAttempt(ctx, tx, hash, attemptID, s.now); err != nil {
			return err
		}
		challengeID, err = account.CreatePasswordLogin(ctx, tx, accountID, hash)
		return err
	})
	if err != nil {
		return nil, passwordLoginError(err)
	}
	return &issuerv1.AcceptPasswordResponse{ChallengeId: challengeID.String()}, nil
}

// StartCodeLogin counts an attempt for the address of the password login and
// returns the encrypted secret.
func (s *IssuerService) StartCodeLogin(ctx context.Context, req *issuerv1.StartCodeLoginRequest) (*issuerv1.StartCodeLoginResponse, error) {
	id, err := uuid.Parse(req.GetChallengeId())
	if err != nil {
		return nil, errNotFound("login not found")
	}
	l, err := account.FindPasswordLogin(ctx, s.pool, id)
	if err == nil && l.NewSecret != nil {
		err = account.ErrPasswordLoginInvalid
	}
	if err != nil {
		return nil, passwordLoginError(err)
	}
	attempt, err := s.addAttempt(ctx, l.AddressHash)
	if err != nil {
		return nil, err
	}
	return &issuerv1.StartCodeLoginResponse{
		AccountId:     publicid.Format(publicid.Account, l.Account.ID),
		Email:         l.Account.Email,
		Secret:        fromSecret(l.Secret),
		AttemptId:     attempt.ID.String(),
		Authenticator: fromRowVersion(l.Authenticator),
	}, nil
}

// finishLogin runs finish, resets the count, and creates the session in one transaction.
func (s *IssuerService) finishLogin(ctx context.Context, replacedID string, client *issuerv1.Client, finish func(context.Context, db.Tx) (account.PasswordLogin, error)) (string, error) {
	replaced, err := parseReplaced(replacedID)
	if err != nil {
		return "", err
	}
	var (
		value   account.SessionValue
		session account.Session
		owner   uuid.UUID
	)
	err = s.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		l, err := finish(ctx, tx)
		if err != nil {
			return err
		}
		owner = l.Account.ID
		if err := account.ResetAttempts(ctx, tx, l.AddressHash); err != nil {
			return err
		}
		value, session, err = account.CreateSession(ctx, tx, s.newSession(l.Account.ID, replaced, client))
		return err
	})
	if err != nil {
		return "", passwordLoginError(err)
	}
	s.log.InfoContext(ctx, "login", "account_id", publicid.Format(publicid.Account, owner))
	return SessionCookie(s.publicURL, value, session.ExpiresAt), nil
}

// FinishCodeLogin uses the time step and the challenge, resets the count, and creates a session.
func (s *IssuerService) FinishCodeLogin(ctx context.Context, req *issuerv1.FinishCodeLoginRequest) (*issuerv1.FinishCodeLoginResponse, error) {
	id, err := uuid.Parse(req.GetChallengeId())
	if err != nil {
		return nil, errNotFound("login not found")
	}
	authenticator := rowVersion(req.GetAuthenticator())
	cookie, err := s.finishLogin(ctx, req.GetReplacedSessionId(), req.GetClient(), func(ctx context.Context, tx db.Tx) (account.PasswordLogin, error) {
		return account.FinishCodeLogin(ctx, tx, id, req.GetStep(), authenticator)
	})
	if err != nil {
		return nil, err
	}
	return &issuerv1.FinishCodeLoginResponse{SetCookie: cookie}, nil
}

// UseRecoveryCode uses the code, takes back the attempt, and stores the new
// secret in the challenge. It creates no session (D-680).
func (s *IssuerService) UseRecoveryCode(ctx context.Context, req *issuerv1.UseRecoveryCodeRequest) (*issuerv1.UseRecoveryCodeResponse, error) {
	id, err := uuid.Parse(req.GetChallengeId())
	if err != nil {
		return nil, errNotFound("login not found")
	}
	attemptID, err := parseUUID(req.GetAttemptId(), "attempt_id")
	if err != nil {
		return nil, err
	}
	next, ok := toSecret(req.GetNewSecret())
	if !ok || len(req.GetCode().GetHash()) == 0 {
		return nil, errInvalid("code and new_secret are required")
	}
	code := account.RecoveryCodeHash{Hash: req.GetCode().GetHash(), KeyID: req.GetCode().GetKeyId()}

	var owner uuid.UUID
	err = s.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		l, err := account.UseRecoveryCode(ctx, tx, id, code, next)
		if err != nil {
			return err
		}
		owner = l.Account.ID
		return account.TakeBackAttempt(ctx, tx, l.AddressHash, attemptID, s.now)
	})
	if err != nil {
		return nil, passwordLoginError(err)
	}
	s.log.InfoContext(ctx, "recovery code used", "account_id", publicid.Format(publicid.Account, owner))
	return &issuerv1.UseRecoveryCodeResponse{}, nil
}

// FindNewAuthenticator returns the new secret of a login whose recovery code passed.
func (s *IssuerService) FindNewAuthenticator(ctx context.Context, req *issuerv1.FindNewAuthenticatorRequest) (*issuerv1.FindNewAuthenticatorResponse, error) {
	id, err := uuid.Parse(req.GetChallengeId())
	if err != nil {
		return nil, errNotFound("login not found")
	}
	l, err := account.FindPasswordLogin(ctx, s.pool, id)
	if err == nil && l.NewSecret == nil {
		err = account.ErrPasswordLoginInvalid
	}
	if err != nil {
		return nil, passwordLoginError(err)
	}
	return &issuerv1.FindNewAuthenticatorResponse{
		AccountId: publicid.Format(publicid.Account, l.Account.ID),
		Secret:    fromSecret(*l.NewSecret),
	}, nil
}

// FinishNewAuthenticator replaces the authenticator and the recovery codes,
// resets the count, and creates a session.
func (s *IssuerService) FinishNewAuthenticator(ctx context.Context, req *issuerv1.FinishNewAuthenticatorRequest) (*issuerv1.FinishNewAuthenticatorResponse, error) {
	id, err := uuid.Parse(req.GetChallengeId())
	if err != nil {
		return nil, errNotFound("login not found")
	}
	hashes := req.GetRecoveryCodeHashes()
	if len(hashes) != 10 {
		return nil, errInvalid("recovery_code_hashes needs 10 entries")
	}
	codes := make([]account.RecoveryCodeHash, len(hashes))
	for i, h := range hashes {
		codes[i] = account.RecoveryCodeHash{Hash: h.GetHash(), KeyID: h.GetKeyId()}
	}
	cookie, err := s.finishLogin(ctx, req.GetReplacedSessionId(), req.GetClient(), func(ctx context.Context, tx db.Tx) (account.PasswordLogin, error) {
		return account.FinishNewAuthenticator(ctx, tx, id, req.GetStep(), codes)
	})
	if err != nil {
		return nil, err
	}
	return &issuerv1.FinishNewAuthenticatorResponse{SetCookie: cookie}, nil
}
