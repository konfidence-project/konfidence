package core_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/descope/virtualwebauthn"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	. "github.com/onsi/gomega"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	"konfidence.cloud/api/konfidence/auth/v1alpha1/authv1alpha1connect"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/internal/runtime"
)

// The layout spec forbids a test of the core to import the issuer, so the
// suite runs its own issuer under the same name (setup spec §10). It follows
// the rules of a registration in issuer spec §5.1 and of a login in §5.2, and
// keeps no state.
//
// It differs on purpose from controlplane/issuer/internal/passkey in one way:
// it lets go-webauthn judge the expiry of a ceremony by the wall clock, where
// the real issuer judges it by a clock of its own. The core tests move an
// expiry in the database instead, so they need no clock.

type testIssuerConfig struct{}

// issuerOutage is the cause of a failure of the test issuer. A client of the
// core must never see it (public API spec §10).
const issuerOutage = "the passkey store of the issuer is unreachable"

// issuerSwitch lets a test break the issuer of a running process, and call the
// core in its name.
type issuerSwitch struct {
	broken atomic.Bool
	core   atomic.Pointer[connect.Client]
}

// fail makes every later call of the issuer fail with issuerOutage.
func (s *issuerSwitch) fail() { s.broken.Store(true) }

func (s *issuerSwitch) outage() error {
	if s.broken.Load() {
		return connect.NewError(connect.CodeUnavailable, issuerOutage)
	}
	return nil
}

// asIssuer calls the core as the test issuer does, through its Env.Core.
func (p *process) asIssuer() *connect.Client {
	return p.issuer.core.Load()
}

func testIssuer(sw *issuerSwitch) runtime.Component {
	return runtime.DefineRequestPath("issuer", testIssuerConfig{},
		func(ctx context.Context, env runtime.RequestPathEnv, cfg testIssuerConfig) (runtime.Service, error) {
			return newTestIssuer(ctx, env, cfg, sw)
		})
}

func newTestIssuer(_ context.Context, env runtime.RequestPathEnv, _ testIssuerConfig, sw *issuerSwitch) (runtime.Service, error) {
	if env.PublicURL == nil {
		return nil, errors.New("test issuer: publicURL is empty")
	}
	timeout := webauthn.TimeoutConfig{Enforce: true, Timeout: 5 * time.Minute, TimeoutUVD: 5 * time.Minute}
	w, err := webauthn.New(&webauthn.Config{
		RPID:                  env.PublicURL.Hostname(),
		RPDisplayName:         "Konfidence",
		RPOrigins:             []string{env.PublicURL.Scheme + "://" + env.PublicURL.Host},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
	})
	if err != nil {
		return nil, err
	}
	issuerv1connect.RegisterPasskeyServiceHandler(env.Internal, &testPasskeys{webauthn: w, sw: sw})
	authv1alpha1connect.RegisterAuthServiceHandler(env.Internal, &testAuth{
		webauthn: w, core: issuerv1connect.NewIssuerServiceClient(env.Core), log: env.Logger, sw: sw,
	})
	sw.core.Store(env.Core)
	return runtime.HandlersOnly(), nil
}

type testPasskeys struct {
	issuerv1connect.UnimplementedPasskeyServiceHandler
	webauthn *webauthn.WebAuthn
	sw       *issuerSwitch
}

// passkeyUser is the account the core is about to create, as go-webauthn
// sees it.
type passkeyUser struct {
	handle      []byte
	name        string
	displayName string
}

func (u passkeyUser) WebAuthnID() []byte                         { return u.handle }
func (u passkeyUser) WebAuthnName() string                       { return u.name }
func (u passkeyUser) WebAuthnDisplayName() string                { return u.displayName }
func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential { return nil }

func (s *testPasskeys) BeginRegistration(_ context.Context, req *issuerv1.BeginRegistrationRequest) (*issuerv1.BeginRegistrationResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	user := passkeyUser{handle: req.GetUserHandle(), name: req.GetUserName(), displayName: req.GetUserDisplayName()}
	creation, session, err := s.webauthn.BeginRegistration(user)
	if err != nil {
		return nil, refused()
	}
	options, err := json.Marshal(creation.Response)
	if err != nil {
		return nil, err
	}
	ceremony, err := json.Marshal(session)
	if err != nil {
		return nil, err
	}
	return &issuerv1.BeginRegistrationResponse{CreationOptionsJson: string(options), Ceremony: ceremony}, nil
}

func (s *testPasskeys) FinishRegistration(_ context.Context, req *issuerv1.FinishRegistrationRequest) (*issuerv1.FinishRegistrationResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(req.GetCeremony(), &session); err != nil {
		return nil, refused()
	}
	if !bytes.Equal(session.UserID, req.GetUserHandle()) {
		return nil, refused()
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes([]byte(req.GetResponseJson()))
	if err != nil {
		return nil, refused()
	}
	// go-webauthn refuses an expired ceremony here by the wall clock. The real
	// issuer checks the expiry first by its own clock (see the top of the file).
	credential, err := s.webauthn.CreateCredential(passkeyUser{handle: req.GetUserHandle()}, session, parsed)
	if err != nil {
		return nil, refused()
	}
	transports := make([]string, 0, len(credential.Transport))
	for _, t := range credential.Transport {
		transports = append(transports, string(t))
	}
	return &issuerv1.FinishRegistrationResponse{
		CredentialId:   credential.ID,
		PublicKey:      credential.PublicKey,
		SignCount:      credential.Authenticator.SignCount,
		Aaguid:         credential.Authenticator.AAGUID,
		Transports:     transports,
		BackupEligible: credential.Flags.BackupEligible,
		BackupState:    credential.Flags.BackupState,
	}, nil
}

// refused is the answer of issuer spec §5.1 to every refused registration.
func refused() error {
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "the passkey registration was refused")
}

// loginUser is the account behind a stored passkey, as go-webauthn sees it.
type loginUser struct {
	passkeyUser
	credential webauthn.Credential
}

func (u loginUser) WebAuthnCredentials() []webauthn.Credential {
	return []webauthn.Credential{u.credential}
}

// testAuth serves the passkey login by the rules of issuer spec §5.2. It
// reaches challenges, passkeys, and sessions only through the core.
type testAuth struct {
	authv1alpha1connect.UnimplementedAuthServiceHandler
	webauthn *webauthn.WebAuthn
	core     issuerv1connect.IssuerServiceClient
	log      *slog.Logger
	sw       *issuerSwitch
}

func (s *testAuth) BeginPasskey(ctx context.Context, _ *authv1alpha1.BeginPasskeyRequest) (*authv1alpha1.BeginPasskeyResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	assertion, session, err := s.webauthn.BeginDiscoverableLogin()
	if err != nil {
		return nil, err
	}
	options, err := json.Marshal(assertion.Response)
	if err != nil {
		return nil, err
	}
	ceremony, err := json.Marshal(session)
	if err != nil {
		return nil, err
	}
	res, err := s.core.CreateLoginChallenge(ctx, &issuerv1.CreateLoginChallengeRequest{Ceremony: ceremony})
	if err != nil {
		return nil, err
	}
	return &authv1alpha1.BeginPasskeyResponse{ChallengeId: res.GetChallengeId(), RequestOptionsJson: string(options)}, nil
}

func (s *testAuth) FinishPasskey(ctx context.Context, req *authv1alpha1.FinishPasskeyRequest) (*authv1alpha1.FinishPasskeyResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	challenge, err := s.core.TakeLoginChallenge(ctx, &issuerv1.TakeLoginChallengeRequest{ChallengeId: req.GetChallengeId()})
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, s.loginFailed(ctx, "challenge")
	}
	if err != nil {
		return nil, err
	}
	passkey, err := s.core.FindPasskey(ctx, &issuerv1.FindPasskeyRequest{CredentialId: req.GetCredentialId()})
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, s.loginFailed(ctx, "passkey")
	}
	if err != nil {
		return nil, err
	}
	credential, err := s.verify(challenge.GetCeremony(), passkey, req)
	if err != nil {
		return nil, s.loginFailed(ctx, "verification")
	}
	if credential.Authenticator.CloneWarning {
		s.log.WarnContext(ctx, "sign count did not grow", "account_id", passkey.GetAccountId())
	}
	created, err := s.core.CreateSession(ctx, &issuerv1.CreateSessionRequest{
		AccountId:         passkey.GetAccountId(),
		CredentialId:      req.GetCredentialId(),
		SignCount:         credential.Authenticator.SignCount,
		BackupState:       credential.Flags.BackupState,
		ReplacedSessionId: callerSession(ctx),
	})
	if err != nil {
		return nil, err
	}
	setCookieHeader(ctx, created.GetSetCookie())
	return &authv1alpha1.FinishPasskeyResponse{}, nil
}

// verify checks the response of the browser against the passkey that the core
// stored under the credential ID of the request.
func (s *testAuth) verify(ceremony []byte, passkey *issuerv1.FindPasskeyResponse, req *authv1alpha1.FinishPasskeyRequest) (*webauthn.Credential, error) {
	var session webauthn.SessionData
	if err := json.Unmarshal(ceremony, &session); err != nil {
		return nil, err
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes([]byte(req.GetResponseJson()))
	if err != nil {
		return nil, err
	}
	// go-webauthn refuses a response with another credential ID or user handle
	// than this user has.
	user := loginUser{
		passkeyUser: passkeyUser{handle: passkey.GetUserHandle()},
		credential: webauthn.Credential{
			ID:            req.GetCredentialId(),
			PublicKey:     passkey.GetPublicKey(),
			Flags:         webauthn.CredentialFlags{BackupEligible: passkey.GetBackupEligible(), BackupState: passkey.GetBackupState()},
			Authenticator: webauthn.Authenticator{SignCount: passkey.GetSignCount()},
		},
	}
	return s.webauthn.ValidateDiscoverableLogin(func(_, _ []byte) (webauthn.User, error) { return user, nil }, session, parsed)
}

func (s *testAuth) GetSession(ctx context.Context, _ *authv1alpha1.GetSessionRequest) (*authv1alpha1.GetSessionResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	session, err := s.core.GetSession(ctx, &issuerv1.GetSessionRequest{SessionId: callerSession(ctx)})
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, apierror.New(connect.CodeUnauthenticated, apiv1alpha1.ApiErrorReason_UNAUTHENTICATED, "the session ended")
	}
	if err != nil {
		return nil, err
	}
	return &authv1alpha1.GetSessionResponse{Session: &authv1alpha1.Session{
		AccountId:   session.GetAccountId(),
		AccountKind: authv1alpha1.AccountKind_ACCOUNT_KIND_SUPERADMIN,
		Name:        session.GetName(),
		Email:       session.GetEmail(),
		ExpireTime:  session.GetExpiresAt(),
	}}, nil
}

func (s *testAuth) Logout(ctx context.Context, _ *authv1alpha1.LogoutRequest) (*authv1alpha1.LogoutResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	ended, err := s.core.EndSession(ctx, &issuerv1.EndSessionRequest{SessionId: callerSession(ctx)})
	if err != nil {
		return nil, err
	}
	setCookieHeader(ctx, ended.GetSetCookie())
	return &authv1alpha1.LogoutResponse{}, nil
}

// loginFailed is the one answer to every failed login. Only the log names the
// cause (issuer spec §5.2).
func (s *testAuth) loginFailed(ctx context.Context, cause string) error {
	s.log.InfoContext(ctx, "login failed", "cause", cause)
	return apierror.New(connect.CodeUnauthenticated, authv1alpha1.AuthErrorReason_LOGIN_FAILED, "login failed")
}

// callerSession returns the ID of the session that the core names in a
// forwarded call, or an empty string (internal API spec §7b).
func callerSession(ctx context.Context) string {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return ""
	}
	return info.RequestHeader().Get("Konfidence-Session-Id")
}

// setCookieHeader passes the cookie of the core on unchanged.
func setCookieHeader(ctx context.Context, setCookie string) {
	if info, ok := connect.CallInfoForServerContext(ctx); ok {
		info.ResponseHeader().Set("Set-Cookie", setCookie)
	}
}

// savedPasskey is a passkey that a person keeps on a device after a setup.
type savedPasskey struct {
	rp            virtualwebauthn.RelyingParty
	authenticator virtualwebauthn.Authenticator // Options.UserHandle is set
	credential    virtualwebauthn.Credential
}

// newPasskey answers creation options as a browser on origin does with a
// passkey of a verified user. A login returns the user handle of the options.
func newPasskey(creationOptionsJSON, origin string) (k *savedPasskey, responseJSON string) {
	options, err := virtualwebauthn.ParseAttestationOptions(creationOptionsJSON)
	Expect(err).NotTo(HaveOccurred())
	k = &savedPasskey{
		rp: virtualwebauthn.RelyingParty{ID: options.RelyingPartyID, Name: options.RelyingPartyName, Origin: origin},
		authenticator: virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{
			UserHandle: []byte(options.UserID),
		}),
		credential: virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2),
	}
	return k, virtualwebauthn.CreateAttestationResponse(k.rp, k.authenticator, k.credential, *options)
}

// browserCreatesPasskey is newPasskey for a test that never logs in with the
// passkey.
func browserCreatesPasskey(creationOptionsJSON, origin string) string {
	_, responseJSON := newPasskey(creationOptionsJSON, origin)
	return responseJSON
}
