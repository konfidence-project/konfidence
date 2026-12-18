package core_test

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 defines the one-time code over HMAC-SHA-1.
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/url"
	"strings"
	"sync/atomic"
	"time"
	"unicode/utf8"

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
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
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
//
// It also serves CredentialService by the rules of issuer spec §5.3, with two
// differences on purpose: a password hash is a plain SHA-256 without Argon2id
// and pepper, and no limit of parallel hashing applies. The tests of the core
// prove what the core stores and counts, and the tests of the issuer prove the
// hashing. The authenticator secret and the recovery codes pass the keyring
// through the core, as with the real issuer.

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
	issuerv1connect.RegisterCredentialServiceHandler(env.Internal, &testCredentials{
		keyring: keyringv1connect.NewKeyringServiceClient(env.Core), sw: sw,
	})
	authv1alpha1connect.RegisterAuthServiceHandler(env.Internal, &testAuth{
		webauthn: w, core: issuerv1connect.NewIssuerServiceClient(env.Core), log: env.Logger, sw: sw,
		keyring: keyringv1connect.NewKeyringServiceClient(env.Core),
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

// testAuth serves the passkey login by the rules of issuer spec §5.2, and
// sudo mode by the rules of §7.1. It reaches challenges, passkeys, and
// sessions only through the core.
type testAuth struct {
	authv1alpha1connect.UnimplementedAuthServiceHandler
	webauthn *webauthn.WebAuthn
	core     issuerv1connect.IssuerServiceClient
	keyring  keyringv1connect.KeyringServiceClient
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
		Client:            callerClient(ctx),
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
	session, err := s.session(ctx)
	if err != nil {
		return nil, err
	}
	return &authv1alpha1.GetSessionResponse{Session: session}, nil
}

// session returns the session of the caller as the client sees it.
func (s *testAuth) session(ctx context.Context) (*authv1alpha1.Session, error) {
	session, err := s.core.GetSession(ctx, &issuerv1.GetSessionRequest{SessionId: callerSession(ctx)})
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, sessionEnded()
	}
	if err != nil {
		return nil, err
	}
	return &authv1alpha1.Session{
		AccountId:      session.GetAccountId(),
		AccountKind:    accountKindOf(session.GetAccountKind()),
		Name:           session.GetName(),
		Email:          session.GetEmail(),
		ExpireTime:     session.GetExpiresAt(),
		SudoExpireTime: session.GetSudoUntil(),
	}, nil
}

func sessionEnded() error {
	return apierror.New(connect.CodeUnauthenticated, apiv1alpha1.ApiErrorReason_UNAUTHENTICATED, "the session ended")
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

// accountKindOf passes the kind that the core returns for a session on to the
// client (issuer spec §5.2).
func accountKindOf(kind issuerv1.AccountKind) authv1alpha1.AccountKind {
	switch kind {
	case issuerv1.AccountKind_ACCOUNT_KIND_SUPERADMIN:
		return authv1alpha1.AccountKind_ACCOUNT_KIND_SUPERADMIN
	case issuerv1.AccountKind_ACCOUNT_KIND_MEMBER:
		return authv1alpha1.AccountKind_ACCOUNT_KIND_MEMBER
	}
	return authv1alpha1.AccountKind_ACCOUNT_KIND_UNSPECIFIED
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

// callerClient passes the client data that the core sent back unchanged
// (issuer spec §7.2). The issuer neither parses nor logs it.
func callerClient(ctx context.Context) *issuerv1.Client {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return nil
	}
	return &issuerv1.Client{
		UserAgent: info.RequestHeader().Get("Konfidence-Client-Agent"),
		IpAddress: info.RequestHeader().Get("Konfidence-Client-Address"),
	}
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

// The rules of issuer spec §5.3 that the test issuer keeps.
const (
	minPasswordRunes    = 15
	maxPasswordRunes    = 128
	authenticatorSecret = 20 // bytes
	recoveryCodeCount   = 10
	recoveryCodeLength  = 8
	recoveryAlphabet    = "23456789abcdefghjkmnpqrstuvwxyz"
	codeStep            = 30 * time.Second
	testPasswordPrefix  = "$test-sha256$"
)

var authenticatorKeyEncoding = base32.StdEncoding.WithPadding(base32.NoPadding)

// testCredentials serves CredentialService. It keeps no state: the core stores
// the hash, the encrypted secret, and the hashes of the codes.
type testCredentials struct {
	issuerv1connect.UnimplementedCredentialServiceHandler
	keyring keyringv1connect.KeyringServiceClient
	sw      *issuerSwitch
}

func (s *testCredentials) HashPassword(_ context.Context, req *issuerv1.HashPasswordRequest) (*issuerv1.HashPasswordResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	if n := utf8.RuneCountInString(req.GetPassword()); n < minPasswordRunes || n > maxPasswordRunes {
		return nil, apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "the password has the wrong length")
	}
	return &issuerv1.HashPasswordResponse{PasswordHash: testPasswordHash(req.GetPassword())}, nil
}

func (s *testCredentials) CreateAuthenticator(ctx context.Context, req *issuerv1.CreateAuthenticatorRequest) (*issuerv1.CreateAuthenticatorResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	key, secret, err := newAuthenticator(ctx, s.keyring, req.GetAccountId())
	if err != nil {
		return nil, err
	}
	return &issuerv1.CreateAuthenticatorResponse{Secret: secret, Key: key, OtpauthUri: otpauthURI(req.GetEmail(), key)}, nil
}

func (s *testCredentials) ConfirmAuthenticator(ctx context.Context, req *issuerv1.ConfirmAuthenticatorRequest) (*issuerv1.ConfirmAuthenticatorResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	key, err := decryptAuthenticator(ctx, s.keyring, req.GetAccountId(), req.GetSecret())
	if err != nil {
		return nil, err
	}
	step, ok := checkCode(key, req.GetCode(), time.Now())
	if !ok {
		return nil, apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "the code is wrong")
	}
	codes, hashes, err := newRecoveryCodes(ctx, s.keyring, req.GetAccountId())
	if err != nil {
		return nil, err
	}
	return &issuerv1.ConfirmAuthenticatorResponse{Step: step, RecoveryCodes: codes, RecoveryCodeHashes: hashes}, nil
}

// testPasswordHash is the stored form of a password at the test issuer. A test
// that acts as the issuer checks a password against it.
func testPasswordHash(password string) string {
	sum := sha256.Sum256([]byte(password))
	return testPasswordPrefix + hex.EncodeToString(sum[:])
}

// newAuthenticator draws a secret and lets the keyring of the core encrypt it
// for the account. It returns the key that the person types into the app.
func newAuthenticator(ctx context.Context, keyring keyringv1connect.KeyringServiceClient, accountID string) (string, *issuerv1.EncryptedSecret, error) {
	raw := make([]byte, authenticatorSecret)
	if _, err := rand.Read(raw); err != nil {
		return "", nil, err
	}
	sealed, err := keyring.Encrypt(ctx, &keyringv1.EncryptRequest{
		Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR, Context: accountID, Plaintext: raw,
	})
	if err != nil {
		return "", nil, err
	}
	return authenticatorKeyEncoding.EncodeToString(raw),
		&issuerv1.EncryptedSecret{Ciphertext: sealed.GetCiphertext(), KeyId: sealed.GetKeyId()}, nil
}

// decryptAuthenticator returns the key of an encrypted secret of the account.
func decryptAuthenticator(ctx context.Context, keyring keyringv1connect.KeyringServiceClient, accountID string, secret *issuerv1.EncryptedSecret) (string, error) {
	opened, err := keyring.Decrypt(ctx, &keyringv1.DecryptRequest{
		Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR, KeyId: secret.GetKeyId(),
		Context: accountID, Ciphertext: secret.GetCiphertext(),
	})
	if err != nil {
		return "", err
	}
	return authenticatorKeyEncoding.EncodeToString(opened.GetPlaintext()), nil
}

func otpauthURI(email, key string) string {
	return fmt.Sprintf("otpauth://totp/Konfidence:%s?secret=%s&issuer=Konfidence", url.PathEscape(email), key)
}

// testCode returns the one-time code that an authenticator app with the key
// shows in the time step (RFC 6238, 30 s, 6 digits).
func testCode(key string, step int64) string {
	raw, err := authenticatorKeyEncoding.DecodeString(key)
	if err != nil {
		panic(fmt.Sprintf("not an authenticator key: %v", err))
	}
	mac := hmac.New(sha1.New, raw)
	_ = binary.Write(mac, binary.BigEndian, step)
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%06d", value%1_000_000)
}

// currentStep is the time step of RFC 6238 at t.
func currentStep(t time.Time) int64 {
	return t.Unix() / int64(codeStep/time.Second)
}

// checkCode accepts the code of the step before, the current one, and the next,
// and returns the step of the code.
func checkCode(key, code string, now time.Time) (int64, bool) {
	current := currentStep(now)
	for step := current - 1; step <= current+1; step++ {
		if hmac.Equal([]byte(testCode(key, step)), []byte(code)) {
			return step, true
		}
	}
	return 0, false
}

// newRecoveryCodes draws 10 codes in their shown form, and their hashes for
// the core.
func newRecoveryCodes(ctx context.Context, keyring keyringv1connect.KeyringServiceClient, accountID string) ([]string, []*issuerv1.RecoveryCodeHash, error) {
	codes := make([]string, 0, recoveryCodeCount)
	hashes := make([]*issuerv1.RecoveryCodeHash, 0, recoveryCodeCount)
	for range recoveryCodeCount {
		raw := make([]byte, recoveryCodeLength)
		if _, err := rand.Read(raw); err != nil {
			return nil, nil, err
		}
		var code strings.Builder
		for i, b := range raw {
			if i == recoveryCodeLength/2 {
				code.WriteByte('-')
			}
			// The small bias of the modulo does not matter to a test.
			code.WriteByte(recoveryAlphabet[int(b)%len(recoveryAlphabet)])
		}
		hash, err := recoveryCodeHash(ctx, keyring, accountID, code.String())
		if err != nil {
			return nil, nil, err
		}
		codes = append(codes, code.String())
		hashes = append(hashes, hash)
	}
	return codes, hashes, nil
}

// recoveryCodeHash is the MAC of the keyring over the account ID, a zero byte,
// and the 8 characters of the code, without letter case, spaces, or hyphens.
func recoveryCodeHash(ctx context.Context, keyring keyringv1connect.KeyringServiceClient, accountID, code string) (*issuerv1.RecoveryCodeHash, error) {
	plain := strings.NewReplacer("-", "", " ", "").Replace(strings.ToLower(code))
	res, err := keyring.Hmac(ctx, &keyringv1.HmacRequest{
		Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE,
		Data:    append(append([]byte(accountID), 0), plain...),
	})
	if err != nil {
		return nil, err
	}
	return &issuerv1.RecoveryCodeHash{Hash: res.GetMac(), KeyId: res.GetKeyId()}, nil
}

// sudoCeremony is what the test issuer stores for a passkey proof of sudo
// mode. It carries the session, so a ceremony works only for its own session.
type sudoCeremony struct {
	SessionID string               `json:"session_id"`
	Session   webauthn.SessionData `json:"session"`
}

// BeginSudo offers the passkeys of the account of the session, and the code
// of its authenticator app (issuer spec §7.1).
func (s *testAuth) BeginSudo(ctx context.Context, _ *authv1alpha1.BeginSudoRequest) (*authv1alpha1.BeginSudoResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	sessionID := callerSession(ctx)
	begun, err := s.core.BeginSudo(ctx, &issuerv1.BeginSudoRequest{SessionId: sessionID})
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, sessionEnded()
	}
	if err != nil {
		return nil, err
	}
	res := &authv1alpha1.BeginSudoResponse{CodeAllowed: begun.GetHasAuthenticator()}
	if len(begun.GetCredentialIds()) == 0 {
		return res, nil
	}
	allowed := make([]protocol.CredentialDescriptor, 0, len(begun.GetCredentialIds()))
	for _, id := range begun.GetCredentialIds() {
		allowed = append(allowed, protocol.CredentialDescriptor{Type: protocol.PublicKeyCredentialType, CredentialID: id})
	}
	assertion, session, err := s.webauthn.BeginDiscoverableLogin(
		webauthn.WithAllowedCredentials(allowed), webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, err
	}
	options, err := json.Marshal(assertion.Response)
	if err != nil {
		return nil, err
	}
	ceremony, err := json.Marshal(sudoCeremony{SessionID: sessionID, Session: *session})
	if err != nil {
		return nil, err
	}
	challenge, err := s.core.CreateLoginChallenge(ctx, &issuerv1.CreateLoginChallengeRequest{Ceremony: ceremony})
	if err != nil {
		return nil, err
	}
	res.RequestOptionsJson = string(options)
	res.ChallengeId = challenge.GetChallengeId()
	return res, nil
}

// FinishSudo renews sudo mode with a passkey or a code. The core answers with
// a new session value, whose cookie the test issuer passes on.
func (s *testAuth) FinishSudo(ctx context.Context, req *authv1alpha1.FinishSudoRequest) (*authv1alpha1.FinishSudoResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	var renewed *issuerv1.RenewSudoResponse
	var err error
	switch proof := req.GetProof().(type) {
	case *authv1alpha1.FinishSudoRequest_ResponseJson:
		renewed, err = s.sudoWithPasskey(ctx, req.GetChallengeId(), proof.ResponseJson)
	case *authv1alpha1.FinishSudoRequest_Code:
		renewed, err = s.sudoWithCode(ctx, proof.Code)
	default:
		return nil, apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "no proof")
	}
	if err != nil {
		return nil, err
	}
	setCookieHeader(ctx, renewed.GetSetCookie())
	// The session keeps its ID, so the old value of the request still names it to the core.
	session, err := s.session(ctx)
	if err != nil {
		return nil, err
	}
	return &authv1alpha1.FinishSudoResponse{Session: session}, nil
}

func (s *testAuth) sudoWithPasskey(ctx context.Context, challengeID, responseJSON string) (*issuerv1.RenewSudoResponse, error) {
	sessionID := callerSession(ctx)
	challenge, err := s.core.TakeLoginChallenge(ctx, &issuerv1.TakeLoginChallengeRequest{ChallengeId: challengeID})
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, s.sudoFailed(ctx, "challenge")
	}
	if err != nil {
		return nil, err
	}
	var ceremony sudoCeremony
	if err := json.Unmarshal(challenge.GetCeremony(), &ceremony); err != nil || ceremony.SessionID != sessionID {
		return nil, s.sudoFailed(ctx, "challenge")
	}
	parsed, err := protocol.ParseCredentialRequestResponseBytes([]byte(responseJSON))
	if err != nil {
		return nil, s.sudoFailed(ctx, "verification")
	}
	credentialID := []byte(parsed.RawID)
	passkey, err := s.core.FindPasskey(ctx, &issuerv1.FindPasskeyRequest{CredentialId: credentialID})
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, s.sudoFailed(ctx, "passkey")
	}
	if err != nil {
		return nil, err
	}
	session, err := json.Marshal(ceremony.Session)
	if err != nil {
		return nil, err
	}
	credential, err := s.verify(session, passkey, &authv1alpha1.FinishPasskeyRequest{CredentialId: credentialID, ResponseJson: responseJSON})
	if err != nil {
		return nil, s.sudoFailed(ctx, "verification")
	}
	renewed, err := s.core.RenewSudo(ctx, &issuerv1.RenewSudoRequest{
		SessionId: sessionID,
		Proof: &issuerv1.RenewSudoRequest_Passkey{Passkey: &issuerv1.PasskeyProof{
			CredentialId: credentialID, SignCount: credential.Authenticator.SignCount, BackupState: credential.Flags.BackupState,
		}},
	})
	return renewed, s.sudoAnswer(ctx, err, "passkey")
}

func (s *testAuth) sudoWithCode(ctx context.Context, code string) (*issuerv1.RenewSudoResponse, error) {
	sessionID := callerSession(ctx)
	found, err := s.core.FindSudoAuthenticator(ctx, &issuerv1.FindSudoAuthenticatorRequest{SessionId: sessionID})
	if err != nil {
		return nil, s.sudoAnswer(ctx, err, "code")
	}
	key, err := decryptAuthenticator(ctx, s.keyring, found.GetAccountId(), found.GetSecret())
	if err != nil {
		return nil, err
	}
	step, ok := checkCode(key, code, time.Now())
	if !ok {
		return nil, s.sudoFailed(ctx, "code")
	}
	renewed, err := s.core.RenewSudo(ctx, &issuerv1.RenewSudoRequest{
		SessionId: sessionID,
		Proof:     &issuerv1.RenewSudoRequest_Code{Code: &issuerv1.CodeProof{Step: step, Authenticator: found.GetAuthenticator()}},
	})
	return renewed, s.sudoAnswer(ctx, err, "code")
}

// sudoAnswer turns an answer of the core into the one for the client. An
// ended session logs the person out, and a waiting address keeps its answer.
func (s *testAuth) sudoAnswer(ctx context.Context, err error, cause string) error {
	switch connect.CodeOf(err) {
	case connect.CodeNotFound:
		if cause == "code" {
			// Also an account without an authenticator. A session that ended fails the next call.
			return s.sudoFailed(ctx, cause)
		}
		return sessionEnded()
	case connect.CodeFailedPrecondition:
		return s.sudoFailed(ctx, cause)
	case connect.CodeResourceExhausted:
		return apierror.Forward(err)
	}
	return err
}

// sudoFailed is the one answer to every wrong proof. Only the log names the
// cause (issuer spec §7.1).
func (s *testAuth) sudoFailed(ctx context.Context, cause string) error {
	s.log.InfoContext(ctx, "sudo failed", "cause", cause)
	return apierror.New(connect.CodeInvalidArgument, authv1alpha1.AuthErrorReason_SUDO_FAILED, "the proof was not accepted")
}

// EndSudo ends sudo mode and keeps the session ("End now").
func (s *testAuth) EndSudo(ctx context.Context, _ *authv1alpha1.EndSudoRequest) (*authv1alpha1.EndSudoResponse, error) {
	if err := s.sw.outage(); err != nil {
		return nil, err
	}
	_, err := s.core.EndSudo(ctx, &issuerv1.EndSudoRequest{SessionId: callerSession(ctx)})
	if connect.CodeOf(err) == connect.CodeNotFound {
		return nil, sessionEnded()
	}
	if err != nil {
		return nil, err
	}
	session, err := s.session(ctx)
	if err != nil {
		return nil, err
	}
	return &authv1alpha1.EndSudoResponse{Session: session}, nil
}
