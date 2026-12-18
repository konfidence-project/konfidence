// Package auth logs a superadmin in with a passkey and answers the session of
// the caller (issuer spec §5.2, §7). It keeps no state: the core holds the
// challenges, the passkeys, and the sessions.
package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"net/url"
	"time"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	"konfidence.cloud/api/konfidence/auth/v1alpha1/authv1alpha1connect"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/controlplane/issuer/internal/authenticator"
	"konfidence.cloud/controlplane/issuer/internal/passkey"
	"konfidence.cloud/controlplane/issuer/internal/password"
)

const (
	errorDomain = "konfidence.cloud"
	// sessionHeader names the session of the caller. The core sets it and
	// nothing else does (internal API spec §7b).
	sessionHeader = "Konfidence-Session-Id"
	// The core sets both headers from the request of the browser (issuer
	// spec §7.2).
	clientAgentHeader   = "Konfidence-Client-Agent"
	clientAddressHeader = "Konfidence-Client-Address"
)

// Service implements AuthService.
type Service struct {
	authv1alpha1connect.UnimplementedAuthServiceHandler
	webauthn *webauthn.WebAuthn
	core     issuerv1connect.IssuerServiceClient
	hasher   *password.Hasher
	auths    *authenticator.Authenticators
	log      *slog.Logger
	now      func() time.Time
}

// New builds the service. The relying party comes only from publicURL.
func New(publicURL *url.URL, core *connect.Client, hasher *password.Hasher, auths *authenticator.Authenticators, log *slog.Logger, now func() time.Time) (*Service, error) {
	w, err := passkey.NewWebAuthn(publicURL)
	if err != nil {
		return nil, err
	}
	return &Service{webauthn: w, core: issuerv1connect.NewIssuerServiceClient(core), hasher: hasher, auths: auths, log: log, now: now}, nil
}

// BeginPasskey answers discoverable login options and stores the ceremony.
func (s *Service) BeginPasskey(ctx context.Context, _ *authv1alpha1.BeginPasskeyRequest) (*authv1alpha1.BeginPasskeyResponse, error) {
	assertion, session, err := s.webauthn.BeginDiscoverableLogin()
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "create login options")
	}
	options, err := json.Marshal(assertion.Response)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "encode login options")
	}
	// The ceremony lives by the clock of the issuer, so a test moves it and
	// both agree in production.
	session.Expires = s.now().Add(passkey.CeremonyLifetime)
	ceremony, err := json.Marshal(session)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "encode ceremony")
	}
	created, err := s.core.CreateLoginChallenge(ctx, &issuerv1.CreateLoginChallengeRequest{Ceremony: ceremony})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "store login challenge")
	}
	return &authv1alpha1.BeginPasskeyResponse{
		ChallengeId:        created.GetChallengeId(),
		RequestOptionsJson: string(options),
	}, nil
}

// FinishPasskey verifies the response and creates the session.
func (s *Service) FinishPasskey(ctx context.Context, req *authv1alpha1.FinishPasskeyRequest) (*authv1alpha1.FinishPasskeyResponse, error) {
	// The challenge goes first, so each response gets one attempt.
	taken, err := s.core.TakeLoginChallenge(ctx, &issuerv1.TakeLoginChallengeRequest{ChallengeId: req.GetChallengeId()})
	if err != nil {
		return nil, s.failed(err, "challenge")
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(taken.GetCeremony(), &session); err != nil {
		return nil, s.failed(nil, "challenge")
	}
	// A ceremony without expiry is refused too.
	if !s.now().Before(session.Expires) {
		return nil, s.failed(nil, "challenge")
	}
	// The check is done. go-webauthn would compare against the wall clock.
	session.Expires = time.Time{}

	parsed, err := protocol.ParseCredentialRequestResponseBytes([]byte(req.GetResponseJson()))
	if err != nil || !bytes.Equal(parsed.RawID, req.GetCredentialId()) {
		return nil, s.failed(nil, "verification")
	}
	found, err := s.core.FindPasskey(ctx, &issuerv1.FindPasskeyRequest{CredentialId: req.GetCredentialId()})
	if err != nil {
		return nil, s.failed(err, "passkey")
	}
	owner := holder{
		handle: found.GetUserHandle(),
		credentials: []webauthn.Credential{{
			ID:        req.GetCredentialId(),
			PublicKey: found.GetPublicKey(),
			Flags: webauthn.CredentialFlags{
				UserPresent:    true,
				UserVerified:   true,
				BackupEligible: found.GetBackupEligible(),
				BackupState:    found.GetBackupState(),
			},
			Authenticator: webauthn.Authenticator{SignCount: found.GetSignCount()},
		}},
	}
	_, credential, err := s.webauthn.ValidatePasskeyLogin(func(_, userHandle []byte) (webauthn.User, error) {
		if !bytes.Equal(userHandle, owner.handle) {
			return nil, errors.New("user handle differs")
		}
		return owner, nil
	}, session, parsed)
	if err != nil {
		return nil, s.failed(nil, "verification")
	}
	if credential.Authenticator.CloneWarning {
		s.log.WarnContext(ctx, "passkey sign count did not grow", "account_id", found.GetAccountId())
	}

	created, err := s.core.CreateSession(ctx, &issuerv1.CreateSessionRequest{
		AccountId:         found.GetAccountId(),
		CredentialId:      req.GetCredentialId(),
		SignCount:         credential.Authenticator.SignCount,
		BackupState:       credential.Flags.BackupState,
		ReplacedSessionId: callerSession(ctx),
		Client:            callerClient(ctx),
	})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "create session")
	}
	setCookie(ctx, created.GetSetCookie())
	return &authv1alpha1.FinishPasskeyResponse{}, nil
}

// GetSession answers the account and the expiry of the session of the caller.
func (s *Service) GetSession(ctx context.Context, _ *authv1alpha1.GetSessionRequest) (*authv1alpha1.GetSessionResponse, error) {
	id := callerSession(ctx)
	if id == "" {
		return nil, unauthenticated(apiv1alpha1.ApiErrorReason_UNAUTHENTICATED.String(), "no session")
	}
	res, err := s.core.GetSession(ctx, &issuerv1.GetSessionRequest{SessionId: id})
	if err != nil {
		if connect.CodeOf(err) == connect.CodeNotFound {
			return nil, unauthenticated(apiv1alpha1.ApiErrorReason_UNAUTHENTICATED.String(), "no session")
		}
		return nil, connect.NewError(connect.CodeInternal, "read session")
	}
	return &authv1alpha1.GetSessionResponse{Session: sessionOf(res)}, nil
}

func sessionOf(res *issuerv1.GetSessionResponse) *authv1alpha1.Session {
	return &authv1alpha1.Session{
		AccountId:      res.GetAccountId(),
		AccountKind:    kindOf(res.GetAccountKind()),
		Name:           res.GetName(),
		Email:          res.GetEmail(),
		ExpireTime:     res.GetExpiresAt(),
		SudoExpireTime: res.GetSudoUntil(),
	}
}

// Logout ends the session of the caller and clears the cookie.
func (s *Service) Logout(ctx context.Context, _ *authv1alpha1.LogoutRequest) (*authv1alpha1.LogoutResponse, error) {
	id := callerSession(ctx)
	if id == "" {
		return &authv1alpha1.LogoutResponse{}, nil
	}
	res, err := s.core.EndSession(ctx, &issuerv1.EndSessionRequest{SessionId: id})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "end session")
	}
	setCookie(ctx, res.GetSetCookie())
	return &authv1alpha1.LogoutResponse{}, nil
}

// failed logs the cause and returns the one refusal of every failed login
// (D-627, D-652). A core outage is no refusal.
func (s *Service) failed(err error, cause string) error {
	if err != nil && connect.CodeOf(err) != connect.CodeNotFound {
		return connect.NewError(connect.CodeInternal, "login unavailable")
	}
	s.log.Info("login failed", "cause", cause)
	return unauthenticated(authv1alpha1.AuthErrorReason_LOGIN_FAILED.String(), "the login failed")
}

func kindOf(k issuerv1.AccountKind) authv1alpha1.AccountKind {
	switch k {
	case issuerv1.AccountKind_ACCOUNT_KIND_SUPERADMIN:
		return authv1alpha1.AccountKind_ACCOUNT_KIND_SUPERADMIN
	case issuerv1.AccountKind_ACCOUNT_KIND_MEMBER:
		return authv1alpha1.AccountKind_ACCOUNT_KIND_MEMBER
	}
	return authv1alpha1.AccountKind_ACCOUNT_KIND_UNSPECIFIED
}

func unauthenticated(reason, message string) error {
	err := connect.NewError(connect.CodeUnauthenticated, message)
	detail, packErr := connectproto.NewErrorDetail(&errdetails.ErrorInfo{Domain: errorDomain, Reason: reason})
	if packErr != nil {
		return err
	}
	return err.WithDetail(detail)
}

func callerSession(ctx context.Context) string {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return ""
	}
	return info.RequestHeader().Get(sessionHeader)
}

// callerClient passes the client data of the core back unchanged and reads no
// other header (issuer spec §7.2).
func callerClient(ctx context.Context) *issuerv1.Client {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return &issuerv1.Client{}
	}
	h := info.RequestHeader()
	return &issuerv1.Client{UserAgent: h.Get(clientAgentHeader), IpAddress: h.Get(clientAddressHeader)}
}

// setCookie passes the cookie of the core on unchanged (issuer spec §7).
func setCookie(ctx context.Context, value string) {
	if info, ok := connect.CallInfoForServerContext(ctx); ok && value != "" {
		info.ResponseHeader().Add("Set-Cookie", value)
	}
}

// holder is the superadmin behind a passkey, as go-webauthn sees it.
type holder struct {
	handle      []byte
	credentials []webauthn.Credential
}

func (h holder) WebAuthnID() []byte          { return h.handle }
func (h holder) WebAuthnName() string        { return "" }
func (h holder) WebAuthnDisplayName() string { return "" }
func (h holder) WebAuthnCredentials() []webauthn.Credential {
	return h.credentials
}
