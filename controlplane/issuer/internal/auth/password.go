package auth

import (
	"context"
	"errors"
	"strings"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/controlplane/issuer/internal/password"
)

const (
	maxEmail        = 254
	maxPasswordSize = 1024
	maxRecoverySize = 64
)

// LoginPassword checks the password and answers the challenge for the code
// (issuer spec §5.4).
func (s *Service) LoginPassword(ctx context.Context, req *authv1alpha1.LoginPasswordRequest) (*authv1alpha1.LoginPasswordResponse, error) {
	if len(req.GetEmail()) > maxEmail || len(req.GetPassword()) == 0 || len(req.GetPassword()) > maxPasswordSize {
		return nil, invalidRequest("the address or the password has the wrong size")
	}
	// The turn comes before the attempt, so a busy installation counts none.
	release, err := s.hasher.Turn(ctx)
	if err != nil {
		return nil, turnError(err)
	}
	defer release()

	started, err := s.core.StartPasswordLogin(ctx, &issuerv1.StartPasswordLoginRequest{Email: req.GetEmail()})
	if err != nil {
		return nil, s.coreFailure(err)
	}
	// An empty hash does the dummy work, so every address costs the same.
	ok, err := s.hasher.Verify(ctx, req.GetPassword(), started.GetPasswordHash())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "check password")
	}
	if !ok || started.GetAccountId() == "" {
		return nil, s.failed(nil, "password")
	}
	accepted, err := s.core.AcceptPassword(ctx, &issuerv1.AcceptPasswordRequest{
		Email:     req.GetEmail(),
		AccountId: started.GetAccountId(),
		AttemptId: started.GetAttemptId(),
		Password:  started.GetPassword(),
	})
	if err != nil {
		// The password changed or the account is gone while the issuer hashed (D-744).
		if connect.CodeOf(err) == connect.CodeFailedPrecondition {
			return nil, s.failed(nil, "password")
		}
		return nil, s.coreFailure(err)
	}
	return &authv1alpha1.LoginPasswordResponse{ChallengeId: accepted.GetChallengeId()}, nil
}

// VerifyCode checks the one-time code and opens the session.
func (s *Service) VerifyCode(ctx context.Context, req *authv1alpha1.VerifyCodeRequest) (*authv1alpha1.VerifyCodeResponse, error) {
	started, err := s.core.StartCodeLogin(ctx, &issuerv1.StartCodeLoginRequest{ChallengeId: req.GetChallengeId()})
	if err != nil {
		return nil, s.coreFailure(err)
	}
	step, ok, err := s.auths.Check(ctx, started.GetAccountId(), started.GetSecret(), req.GetCode())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "check code")
	}
	if !ok {
		return nil, s.failed(nil, "code")
	}
	finished, err := s.core.FinishCodeLogin(ctx, &issuerv1.FinishCodeLoginRequest{
		ChallengeId:       req.GetChallengeId(),
		Step:              step,
		ReplacedSessionId: callerSession(ctx),
		Authenticator:     started.GetAuthenticator(),
		Client:            callerClient(ctx),
	})
	if err != nil {
		// The core refuses a step that the account already used, and a code
		// of an authenticator that changed since StartCodeLogin (D-744).
		if connect.CodeOf(err) == connect.CodeFailedPrecondition {
			return nil, s.failed(nil, "code")
		}
		return nil, s.coreFailure(err)
	}
	setCookie(ctx, finished.GetSetCookie())
	return &authv1alpha1.VerifyCodeResponse{}, nil
}

// UseRecoveryCode spends a recovery code and answers a new authenticator.
// Only ConfirmAuthenticator makes it valid.
func (s *Service) UseRecoveryCode(ctx context.Context, req *authv1alpha1.UseRecoveryCodeRequest) (*authv1alpha1.UseRecoveryCodeResponse, error) {
	if n := len(req.GetRecoveryCode()); n == 0 || n > maxRecoverySize {
		return nil, invalidRequest("the recovery code has the wrong size")
	}
	started, err := s.core.StartCodeLogin(ctx, &issuerv1.StartCodeLoginRequest{ChallengeId: req.GetChallengeId()})
	if err != nil {
		return nil, s.coreFailure(err)
	}
	if strings.Map(dropSeparators, req.GetRecoveryCode()) == "" {
		return nil, s.failed(nil, "recovery_code")
	}
	hash, err := s.auths.HashRecoveryCode(ctx, started.GetAccountId(), req.GetRecoveryCode())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "hash recovery code")
	}
	secret, key, uri, err := s.auths.Create(ctx, started.GetAccountId(), started.GetEmail())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "create authenticator")
	}
	_, err = s.core.UseRecoveryCode(ctx, &issuerv1.UseRecoveryCodeRequest{
		ChallengeId: req.GetChallengeId(),
		Code:        hash,
		NewSecret:   secret,
		AttemptId:   started.GetAttemptId(),
	})
	if err != nil {
		if connect.CodeOf(err) == connect.CodeFailedPrecondition {
			return nil, s.failed(nil, "recovery_code")
		}
		return nil, s.coreFailure(err)
	}
	return &authv1alpha1.UseRecoveryCodeResponse{Key: key, OtpauthUri: uri}, nil
}

// ConfirmAuthenticator checks the first code of the new authenticator, opens
// the session, and hands out the recovery codes once.
func (s *Service) ConfirmAuthenticator(ctx context.Context, req *authv1alpha1.ConfirmAuthenticatorRequest) (*authv1alpha1.ConfirmAuthenticatorResponse, error) {
	found, err := s.core.FindNewAuthenticator(ctx, &issuerv1.FindNewAuthenticatorRequest{ChallengeId: req.GetChallengeId()})
	if err != nil {
		return nil, s.coreFailure(err)
	}
	step, ok, err := s.auths.Check(ctx, found.GetAccountId(), found.GetSecret(), req.GetCode())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "check code")
	}
	if !ok {
		return nil, newAuthenticatorInvalid()
	}
	codes, hashes, err := s.auths.NewRecoveryCodes(ctx, found.GetAccountId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "create recovery codes")
	}
	finished, err := s.core.FinishNewAuthenticator(ctx, &issuerv1.FinishNewAuthenticatorRequest{
		ChallengeId:        req.GetChallengeId(),
		Step:               step,
		RecoveryCodeHashes: hashes,
		ReplacedSessionId:  callerSession(ctx),
		Client:             callerClient(ctx),
	})
	if err != nil {
		if connect.CodeOf(err) == connect.CodeFailedPrecondition {
			return nil, newAuthenticatorInvalid()
		}
		return nil, s.coreFailure(err)
	}
	setCookie(ctx, finished.GetSetCookie())
	return &authv1alpha1.ConfirmAuthenticatorResponse{RecoveryCodes: codes}, nil
}

// coreFailure maps an answer of the core that no login rule refuses. A wait
// goes on with its RetryInfo unchanged.
func (s *Service) coreFailure(err error) error {
	switch connect.CodeOf(err) {
	case connect.CodeNotFound:
		s.log.Info("login failed", "cause", "challenge")
		return detailed(connect.CodeFailedPrecondition, "the login has expired", authv1alpha1.AuthErrorReason_LOGIN_EXPIRED.String())
	case connect.CodeResourceExhausted:
		s.log.Info("login failed", "cause", "delayed")
		// A remote error does not cross a handler, so the copy is local.
		var ce *connect.Error
		if !errors.As(err, &ce) {
			return connect.NewError(connect.CodeInternal, "login unavailable")
		}
		local := connect.NewError(ce.Code(), ce.Message())
		for _, d := range ce.Details() {
			local = local.WithDetail(d)
		}
		return local
	}
	return connect.NewError(connect.CodeInternal, "login unavailable")
}

func turnError(err error) error {
	if errors.Is(err, password.ErrBusy) {
		return detailed(connect.CodeUnavailable, "too many logins at once", authv1alpha1.AuthErrorReason_LOGIN_BUSY.String())
	}
	return connect.NewError(connect.CodeInternal, "wait for hashing")
}

func newAuthenticatorInvalid() error {
	return detailed(connect.CodeFailedPrecondition, "the code is wrong", authv1alpha1.AuthErrorReason_NEW_AUTHENTICATOR_CODE_INVALID.String())
}

func invalidRequest(message string) error {
	return detailed(connect.CodeInvalidArgument, message, apiv1alpha1.ApiErrorReason_INVALID_REQUEST.String())
}

func dropSeparators(r rune) rune {
	if r == ' ' || r == '-' {
		return -1
	}
	return r
}

func detailed(code connect.Code, message, reason string) error {
	err := connect.NewError(code, message)
	detail, packErr := connectproto.NewErrorDetail(&errdetails.ErrorInfo{Domain: errorDomain, Reason: reason})
	if packErr != nil {
		return err
	}
	return err.WithDetail(detail)
}
