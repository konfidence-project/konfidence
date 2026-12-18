package issuer_test

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/descope/virtualwebauthn"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	"konfidence.cloud/api/konfidence/auth/v1alpha1/authv1alpha1connect"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/issuer"
	"konfidence.cloud/internal/runtime/runtimetest"
)

const (
	adaAccountID = "acc_01jfzq3v8xe5t7k2m9rdw4hc6e"
	adaName      = "Ada Lovelace"
	adaEmail     = "ada.lovelace@example.com"
)

var _ = Describe("Logging in as a superadmin with a passkey", func() {
	var (
		clock   *testClock
		core    *loginCore
		ada     loginPasskey
		browser *loginBrowser
	)

	BeforeEach(func(ctx SpecContext) {
		clock = &testClock{now: time.Date(2026, 12, 17, 9, 0, 0, 0, time.UTC)}
		core = startLoginCore(ctx, clock.Now)
		ada = core.setUpSuperadmin(ctx)
		browser = core.newBrowser()
	})

	It("logs a superadmin in with the passkey of the setup, and the next call knows the account", func(ctx SpecContext) {
		Expect(browser.login(ctx, ada)).To(Succeed())

		session, err := browser.session(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetAccountId()).To(Equal(adaAccountID))
		Expect(session.GetName()).To(Equal(adaName))
		Expect(session.GetEmail()).To(Equal(adaEmail))
		Expect(session.GetExpireTime().AsTime()).To(Equal(clock.Now().Add(12 * time.Hour)))
	})

	It("refuses a passkey response used a second time, so a copied response opens no session", func(ctx SpecContext) {
		response := browser.answerLogin(ctx, ada, publicURL)
		Expect(browser.finishLogin(ctx, response)).To(Succeed())
		thief := core.newBrowser()

		err := thief.finishLogin(ctx, response)

		loginRefusal(err)
		Expect(thief.cookie).To(BeEmpty())
		Expect(core.liveSessions()).To(Equal(1), "only the first login holds a session")
	})

	It("refuses a login finished after 5 minutes, and the person logs in after starting again", func(ctx SpecContext) {
		response := browser.answerLogin(ctx, ada, publicURL)
		clock.Advance(5*time.Minute + time.Second)

		loginRefusal(browser.finishLogin(ctx, response))
		Expect(core.liveSessions()).To(BeZero())

		Expect(browser.login(ctx, ada)).To(Succeed())
		session, err := browser.session(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetAccountId()).To(Equal(adaAccountID))
	})

	It("refuses a passkey that no account holds with the message of every other failure", func(ctx SpecContext) {
		unknown := browser.login(ctx, newLoginPasskey())

		usedTwice := browser.answerLogin(ctx, ada, publicURL)
		Expect(browser.finishLogin(ctx, usedTwice)).To(Succeed())
		otherOrigin := browser.answerLogin(ctx, ada, "https://konfidence-login.example.net")

		message := loginRefusal(unknown)
		Expect(message).NotTo(BeEmpty())
		Expect(loginRefusal(browser.finishLogin(ctx, usedTwice))).To(Equal(message))
		Expect(loginRefusal(browser.finishLogin(ctx, otherOrigin))).To(Equal(message))
		Expect(loginRefusal(browser.login(ctx, ada.withoutUserVerification()))).To(Equal(message))
	})

	It("refuses a passkey response signed for another origin, so no session exists", func(ctx SpecContext) {
		response := browser.answerLogin(ctx, ada, "https://konfidence-login.example.net")

		loginRefusal(browser.finishLogin(ctx, response))

		Expect(browser.cookie).To(BeEmpty())
		Expect(core.liveSessions()).To(BeZero())
	})

	It("refuses a passkey response without user verification, so no session exists", func(ctx SpecContext) {
		loginRefusal(browser.login(ctx, ada.withoutUserVerification()))

		Expect(browser.cookie).To(BeEmpty())
		Expect(core.liveSessions()).To(BeZero())
	})

	It("ends the session at logout, so the old cookie opens nothing", func(ctx SpecContext) {
		Expect(browser.login(ctx, ada)).To(Succeed())
		oldCookie := browser.cookie
		Expect(core.opens(oldCookie)).To(BeTrue())

		Expect(browser.logout(ctx)).To(Succeed())

		Expect(core.opens(oldCookie)).To(BeFalse())
		Expect(browser.cookie).To(BeEmpty(), "the browser drops the cookie")
	})

	It("ends the session from before when a person logs in again in the same browser", func(ctx SpecContext) {
		Expect(browser.login(ctx, ada)).To(Succeed())
		oldCookie := browser.cookie
		Expect(core.opens(oldCookie)).To(BeTrue())

		Expect(browser.login(ctx, ada)).To(Succeed())

		Expect(core.opens(oldCookie)).To(BeFalse())
		session, err := browser.session(ctx)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetAccountId()).To(Equal(adaAccountID))
	})
})

// loginPasskey is a passkey on the device of a person.
type loginPasskey struct {
	authenticator virtualwebauthn.Authenticator
	credential    virtualwebauthn.Credential
}

// newLoginPasskey returns a passkey that no account holds yet.
func newLoginPasskey() loginPasskey {
	userHandle := make([]byte, 32)
	_, err := rand.Read(userHandle)
	Expect(err).NotTo(HaveOccurred())
	return loginPasskey{
		authenticator: virtualwebauthn.NewAuthenticatorWithOptions(virtualwebauthn.AuthenticatorOptions{UserHandle: userHandle}),
		credential:    virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2),
	}
}

// withoutUserVerification is the same passkey on a device that asks for no
// fingerprint and no PIN.
func (k loginPasskey) withoutUserVerification() loginPasskey {
	k.authenticator.Options.UserNotVerified = true
	return k
}

// loginBrowser is one browser behind the public port. It keeps the cookie and
// sends each call the way the core forwards it.
type loginBrowser struct {
	core   *loginCore
	auth   authv1alpha1connect.AuthServiceClient
	cookie string
}

// forward prepares a call as the core does: it names the session behind the
// cookie, and sends nothing without one (internal API spec §7b).
func (b *loginBrowser) forward(ctx context.Context) (context.Context, *connect.CallInfo) {
	ctx, call := connect.NewClientContext(ctx)
	if id, ok := b.core.sessionBehind(b.cookie); ok {
		call.RequestHeader().Set("Konfidence-Session-Id", id)
	}
	return ctx, call
}

// keepCookie stores or drops the cookie, as a browser does with Set-Cookie.
func (b *loginBrowser) keepCookie(call *connect.CallInfo) {
	for _, line := range call.ResponseHeader().Values("Set-Cookie") {
		cookie, err := http.ParseSetCookie(line)
		Expect(err).NotTo(HaveOccurred())
		if cookie.MaxAge < 0 {
			b.cookie = ""
			continue
		}
		b.cookie = cookie.Value
	}
}

// answerLogin starts a login and signs its challenge on a page of origin.
func (b *loginBrowser) answerLogin(ctx context.Context, k loginPasskey, origin string) *authv1alpha1.FinishPasskeyRequest {
	ctx, _ = b.forward(ctx)
	begun, err := b.auth.BeginPasskey(ctx, &authv1alpha1.BeginPasskeyRequest{})
	Expect(err).NotTo(HaveOccurred())
	options, err := virtualwebauthn.ParseAssertionOptions(begun.GetRequestOptionsJson())
	Expect(err).NotTo(HaveOccurred())

	rp := virtualwebauthn.RelyingParty{ID: options.RelyingPartyID, Origin: origin}
	return &authv1alpha1.FinishPasskeyRequest{
		ChallengeId:  begun.GetChallengeId(),
		CredentialId: k.credential.ID,
		ResponseJson: virtualwebauthn.CreateAssertionResponse(rp, k.authenticator, k.credential, *options),
	}
}

func (b *loginBrowser) finishLogin(ctx context.Context, response *authv1alpha1.FinishPasskeyRequest) error {
	ctx, call := b.forward(ctx)
	_, err := b.auth.FinishPasskey(ctx, response)
	b.keepCookie(call)
	return err
}

func (b *loginBrowser) login(ctx context.Context, k loginPasskey) error {
	return b.finishLogin(ctx, b.answerLogin(ctx, k, publicURL))
}

func (b *loginBrowser) session(ctx context.Context) (*authv1alpha1.Session, error) {
	ctx, _ = b.forward(ctx)
	res, err := b.auth.GetSession(ctx, &authv1alpha1.GetSessionRequest{})
	return res.GetSession(), err
}

func (b *loginBrowser) logout(ctx context.Context) error {
	ctx, call := b.forward(ctx)
	_, err := b.auth.Logout(ctx, &authv1alpha1.LogoutRequest{})
	b.keepCookie(call)
	return err
}

// loginRefusal checks that err is the one refusal of a login, and returns its
// message.
func loginRefusal(err error) string {
	GinkgoHelper()
	var connectErr *connect.Error
	Expect(errors.As(err, &connectErr)).To(BeTrue(), "not a Connect error: %v", err)
	Expect(connectErr.Code()).To(Equal(connect.CodeUnauthenticated))

	var reasons []string
	for _, d := range connectErr.Details() {
		msg, err := connectproto.UnmarshalErrorDetail(d)
		Expect(err).NotTo(HaveOccurred())
		if info, ok := msg.(*errdetails.ErrorInfo); ok {
			reasons = append(reasons, info.GetReason())
		}
	}
	Expect(reasons).To(ConsistOf("LOGIN_FAILED"))
	return connectErr.Message()
}

type loginChallenge struct {
	ceremony  []byte
	expiresAt time.Time
}

type loginSession struct {
	cookie    string
	accountID string
	expiresAt time.Time
	// sudoUntil is zero without sudo mode.
	sudoUntil time.Time
	// client is what the issuer passed back of Konfidence-Client-Agent and
	// Konfidence-Client-Address (issuer spec §7.2).
	client *issuerv1.Client
}

// loginSudoLength is core.sudo.length of this core.
const loginSudoLength = time.Hour

// loginAccount is an account as the core stores it.
type loginAccount struct {
	id, name, email string
	kind            issuerv1.AccountKind
	passwordHash    string
	secret          *issuerv1.EncryptedSecret
	lastStep        int64
	recoveryCodes   []*loginRecoveryCode
	// The ID and the version column of the password row and of the
	// authenticator row, which the core hands out and checks (D-744).
	passwordRow, authenticatorRow         string
	passwordVersion, authenticatorVersion int64
}

type loginRecoveryCode struct {
	hash *issuerv1.RecoveryCodeHash
	used bool
}

// loginAttempt is one failed attempt for an address, until it is taken back.
type loginAttempt struct {
	id string
	at time.Time
}

// passwordLogin is a password login between its calls. It passed the
// password, and after a recovery code it holds the new authenticator.
type passwordLogin struct {
	accountID string
	recovered bool
	newSecret *issuerv1.EncryptedSecret
	expiresAt time.Time
}

// loginCore stands in for the core. It keeps challenges, passkeys, accounts,
// attempts, and sessions in memory, by the rules of internal API spec §7b. It
// also forwards the keyring calls of the issuer to a keyring in memory.
type loginCore struct {
	issuerv1connect.UnimplementedIssuerServiceHandler

	client  *connect.Client
	now     func() time.Time
	keyring *loginKeyring
	log     *loginLog

	mu         sync.Mutex
	challenges map[string]loginChallenge
	passkeys   map[string]*issuerv1.FindPasskeyResponse
	sessions   map[string]loginSession
	accounts   map[string]*loginAccount
	attempts   map[string][]loginAttempt
	logins     map[string]*passwordLogin

	derivations atomic.Int64 // Argon2id derivations of the issuer
	codeStarted func()       // runs after StartCodeLogin answered, without the lock
}

// loginTB hands the log of the issuer to the test, besides the output of the
// spec.
type loginTB struct {
	testing.TB
	out io.Writer
}

func (t loginTB) Output() io.Writer { return t.out }

// startLoginCore runs the issuer beside a core without any account.
func startLoginCore(ctx context.Context, now func() time.Time) *loginCore {
	u, err := url.Parse(publicURL)
	Expect(err).NotTo(HaveOccurred())
	log := &loginLog{}
	tb := loginTB{TB: GinkgoTB(), out: io.MultiWriter(log, GinkgoWriter)}
	fake := runtimetest.NewCore(tb, runtimetest.WithPublicURL(u))
	c := &loginCore{
		now:        now,
		keyring:    newLoginKeyring(),
		log:        log,
		challenges: map[string]loginChallenge{},
		passkeys:   map[string]*issuerv1.FindPasskeyResponse{},
		sessions:   map[string]loginSession{},
		accounts:   map[string]*loginAccount{},
		attempts:   map[string][]loginAttempt{},
		logins:     map[string]*passwordLogin{},
	}
	issuerv1connect.RegisterIssuerServiceHandler(fake.Server(), c)
	keyringv1connect.RegisterKeyringServiceHandler(fake.Server(), c.keyring)

	svc, err := issuer.NewWithHashCounter(ctx, fake.RequestPathEnv("issuer"), now, func() { c.derivations.Add(1) })
	Expect(err).NotTo(HaveOccurred())
	fake.Start(svc)
	c.client = fake.Dial("issuer")
	return c
}

func (c *loginCore) newBrowser() *loginBrowser {
	return &loginBrowser{core: c, auth: authv1alpha1connect.NewAuthServiceClient(c.client)}
}

// credentials is the client the core uses to prepare passwords and
// authenticators.
func (c *loginCore) credentials() issuerv1connect.CredentialServiceClient {
	return issuerv1connect.NewCredentialServiceClient(c.client)
}

// setUpSuperadmin registers a passkey through the issuer and stores it for the
// account, as the setup does.
func (c *loginCore) setUpSuperadmin(ctx context.Context) loginPasskey {
	c.mu.Lock()
	c.accounts[adaAccountID] = &loginAccount{
		id: adaAccountID, name: adaName, email: adaEmail,
		kind: issuerv1.AccountKind_ACCOUNT_KIND_SUPERADMIN,
	}
	c.mu.Unlock()
	return c.addPasskey(ctx, adaAccountID)
}

// addPasskey registers a passkey through the issuer and stores it for the
// account, as the core does when a person adds one.
func (c *loginCore) addPasskey(ctx context.Context, accountID string) loginPasskey {
	GinkgoHelper()
	passkeys := issuerv1connect.NewPasskeyServiceClient(c.client)
	reg := beginRegistration(ctx, passkeys)
	k := newLoginPasskey()
	k.authenticator.Options.UserHandle = reg.userHandle

	res, err := finishRegistration(ctx, passkeys, reg,
		virtualwebauthn.CreateAttestationResponse(relyingParty(reg, publicURL), k.authenticator, k.credential, *reg.options))
	Expect(err).NotTo(HaveOccurred())

	c.mu.Lock()
	defer c.mu.Unlock()
	c.passkeys[string(res.GetCredentialId())] = &issuerv1.FindPasskeyResponse{
		AccountId:      accountID,
		UserHandle:     reg.userHandle,
		PublicKey:      res.GetPublicKey(),
		SignCount:      res.GetSignCount(),
		BackupEligible: res.GetBackupEligible(),
		BackupState:    res.GetBackupState(),
	}
	return k
}

// storeMember keeps a member with a password and an authenticator, as the
// core does when the person finishes an invite.
func (c *loginCore) storeMember(a *loginAccount) {
	c.mu.Lock()
	defer c.mu.Unlock()
	a.kind = issuerv1.AccountKind_ACCOUNT_KIND_MEMBER
	a.passwordRow, a.passwordVersion = uuid.New().String(), 1
	a.authenticatorRow, a.authenticatorVersion = uuid.New().String(), 1
	c.accounts[a.id] = a
}

// replacePassword changes the password row of the member as a reset does: the
// row gets a new version.
func (c *loginCore) replacePassword(email string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.accountOfLocked(email).passwordVersion++
}

// removeAccount deletes the member while a login of them is under way.
func (c *loginCore) removeAccount(email string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.accounts, c.accountOfLocked(email).id)
}

// replaceAuthenticator stores a new authenticator for the member as a
// recovery does, and returns the key of its app.
func (c *loginCore) replaceAuthenticator(ctx context.Context, m loginMember) string {
	GinkgoHelper()
	created, err := c.credentials().CreateAuthenticator(ctx, &issuerv1.CreateAuthenticatorRequest{AccountId: m.accountID, Email: m.email})
	Expect(err).NotTo(HaveOccurred())
	c.mu.Lock()
	defer c.mu.Unlock()
	a := c.accountOfLocked(m.email)
	a.secret = created.GetSecret()
	a.authenticatorVersion++
	return created.GetKey()
}

// afterCodeStarted runs f once the core answered StartCodeLogin, as a change
// of another login would between the two calls of one.
func (c *loginCore) afterCodeStarted(f func()) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.codeStarted = f
}

// openLogins counts the password logins that wait for their second factor.
func (c *loginCore) openLogins() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.logins)
}

// sessionBehind returns the ID of the live session that the cookie opens.
func (c *loginCore) sessionBehind(cookie string) (string, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	for id, s := range c.sessions {
		if s.cookie == cookie && c.now().Before(s.expiresAt) {
			return id, true
		}
	}
	return "", false
}

func (c *loginCore) opens(cookie string) bool {
	_, ok := c.sessionBehind(cookie)
	return ok
}

// sudoMode reports whether the session that the cookie opens is in sudo mode,
// by the clock of the core.
func (c *loginCore) sudoMode(cookie string) bool {
	id, ok := c.sessionBehind(cookie)
	c.mu.Lock()
	defer c.mu.Unlock()
	return ok && c.now().Before(c.sessions[id].sudoUntil)
}

// unusedRecoveryCodes counts the recovery codes of the member that still work.
func (c *loginCore) unusedRecoveryCodes(email string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	n := 0
	for _, rc := range c.accountOfLocked(email).recoveryCodes {
		if !rc.used {
			n++
		}
	}
	return n
}

func (c *loginCore) liveSessions() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.sessions)
}

// failedAttempts is the count of failed logins that the core holds for an
// address.
func (c *loginCore) failedAttempts(email string) int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.attempts[loginAddress(email)])
}

// loginAddress is the normalised form of an address, as the account lookup
// uses it.
func loginAddress(email string) string {
	return strings.ToLower(strings.TrimSpace(email))
}

func (c *loginCore) accountOfLocked(email string) *loginAccount {
	for _, a := range c.accounts {
		if a.kind == issuerv1.AccountKind_ACCOUNT_KIND_MEMBER && loginAddress(a.email) == loginAddress(email) {
			return a
		}
	}
	return nil
}

// waitLocked returns how long the address still waits: from the sixth
// attempt on, 1 s that doubles up to 5 minutes (issuer spec §5.4).
func (c *loginCore) waitLocked(address string) time.Duration {
	attempts := c.attempts[address]
	if len(attempts) < 5 {
		return 0
	}
	wait := time.Second
	for i := 5; i < len(attempts) && wait < 5*time.Minute; i++ {
		wait *= 2
	}
	wait = min(wait, 5*time.Minute)
	var last time.Time
	for _, a := range attempts {
		if a.at.After(last) {
			last = a.at
		}
	}
	return max(last.Add(wait).Sub(c.now()), 0)
}

func (c *loginCore) addAttemptLocked(address string) string {
	id := uuid.New().String()
	c.attempts[address] = append(c.attempts[address], loginAttempt{id: id, at: c.now()})
	return id
}

func (c *loginCore) takeBackLocked(address, attemptID string) {
	kept := c.attempts[address][:0]
	for _, a := range c.attempts[address] {
		if a.id != attemptID {
			kept = append(kept, a)
		}
	}
	c.attempts[address] = kept
}

// loginOfLocked returns a live password login in the given state.
func (c *loginCore) loginOfLocked(id string, recovered bool) (*passwordLogin, *loginAccount, error) {
	l, ok := c.logins[id]
	if !ok || l.recovered != recovered || !c.now().Before(l.expiresAt) {
		return nil, nil, connect.NewError(connect.CodeNotFound, "no such login challenge")
	}
	return l, c.accounts[l.accountID], nil
}

// newSessionLocked creates a session, which starts in sudo mode, because a
// login is a second factor (issuer spec §7.1).
func (c *loginCore) newSessionLocked(accountID, replaced string, client *issuerv1.Client) (string, error) {
	cookie, err := loginSessionValue()
	if err != nil {
		return "", err
	}
	delete(c.sessions, replaced)
	c.sessions[uuid.New().String()] = loginSession{
		cookie:    cookie,
		accountID: accountID,
		expiresAt: c.now().Add(12 * time.Hour),
		sudoUntil: c.now().Add(loginSudoLength),
		client:    client,
	}
	return loginCookie(cookie, int((12 * time.Hour).Seconds())), nil
}

// loginSessionValue is 32 random bytes, base64url without padding.
func loginSessionValue() (string, error) {
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(value), nil
}

// liveSessionLocked returns the session with the ID, or not_found once it
// ended.
func (c *loginCore) liveSessionLocked(id string) (loginSession, error) {
	s, ok := c.sessions[id]
	if !ok || !c.now().Before(s.expiresAt) {
		return loginSession{}, connect.NewError(connect.CodeNotFound, "no such session")
	}
	return s, nil
}

func (c *loginCore) CreateLoginChallenge(_ context.Context, req *issuerv1.CreateLoginChallengeRequest) (*issuerv1.CreateLoginChallengeResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	id := uuid.New().String()
	c.challenges[id] = loginChallenge{ceremony: req.GetCeremony(), expiresAt: c.now().Add(5 * time.Minute)}
	return &issuerv1.CreateLoginChallengeResponse{ChallengeId: id}, nil
}

func (c *loginCore) TakeLoginChallenge(_ context.Context, req *issuerv1.TakeLoginChallengeRequest) (*issuerv1.TakeLoginChallengeResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	ch, ok := c.challenges[req.GetChallengeId()]
	delete(c.challenges, req.GetChallengeId())
	if !ok || !c.now().Before(ch.expiresAt) {
		return nil, connect.NewError(connect.CodeNotFound, "no such login challenge")
	}
	return &issuerv1.TakeLoginChallengeResponse{Ceremony: ch.ceremony}, nil
}

func (c *loginCore) FindPasskey(_ context.Context, req *issuerv1.FindPasskeyRequest) (*issuerv1.FindPasskeyResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k, ok := c.passkeys[string(req.GetCredentialId())]
	if !ok {
		return nil, connect.NewError(connect.CodeNotFound, "no such passkey")
	}
	return &issuerv1.FindPasskeyResponse{
		AccountId:      k.GetAccountId(),
		UserHandle:     k.GetUserHandle(),
		PublicKey:      k.GetPublicKey(),
		SignCount:      k.GetSignCount(),
		BackupEligible: k.GetBackupEligible(),
		BackupState:    k.GetBackupState(),
	}, nil
}

func (c *loginCore) CreateSession(_ context.Context, req *issuerv1.CreateSessionRequest) (*issuerv1.CreateSessionResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	k, ok := c.passkeys[string(req.GetCredentialId())]
	if !ok || k.GetAccountId() != req.GetAccountId() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the passkey belongs to another account")
	}
	k.SignCount, k.BackupState = req.GetSignCount(), req.GetBackupState()
	setCookie, err := c.newSessionLocked(req.GetAccountId(), req.GetReplacedSessionId(), req.GetClient())
	if err != nil {
		return nil, err
	}
	return &issuerv1.CreateSessionResponse{SetCookie: setCookie}, nil
}

func (c *loginCore) StartPasswordLogin(_ context.Context, req *issuerv1.StartPasswordLoginRequest) (*issuerv1.StartPasswordLoginResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	address := loginAddress(req.GetEmail())
	if wait := c.waitLocked(address); wait > 0 {
		return nil, loginDelayed(wait)
	}
	// An unknown address gets the same shape, with an empty version.
	res := &issuerv1.StartPasswordLoginResponse{AttemptId: c.addAttemptLocked(address), Password: &issuerv1.Version{}}
	if a := c.accountOfLocked(address); a != nil && a.passwordHash != "" {
		res.AccountId, res.PasswordHash = a.id, a.passwordHash
		res.Password = &issuerv1.Version{Id: a.passwordRow, Version: a.passwordVersion}
	}
	return res, nil
}

func (c *loginCore) AcceptPassword(_ context.Context, req *issuerv1.AcceptPasswordRequest) (*issuerv1.AcceptPasswordResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	address := loginAddress(req.GetEmail())
	a := c.accountOfLocked(address)
	if a == nil || a.id != req.GetAccountId() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "address does not name the account")
	}
	if v := req.GetPassword(); v.GetId() != a.passwordRow || v.GetVersion() != a.passwordVersion {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the password changed")
	}
	c.takeBackLocked(address, req.GetAttemptId())
	id := uuid.New().String()
	c.logins[id] = &passwordLogin{accountID: a.id, expiresAt: c.now().Add(5 * time.Minute)}
	return &issuerv1.AcceptPasswordResponse{ChallengeId: id}, nil
}

func (c *loginCore) StartCodeLogin(_ context.Context, req *issuerv1.StartCodeLoginRequest) (*issuerv1.StartCodeLoginResponse, error) {
	res, after, err := c.startCodeLogin(req)
	if after != nil {
		after()
	}
	return res, err
}

func (c *loginCore) startCodeLogin(req *issuerv1.StartCodeLoginRequest) (*issuerv1.StartCodeLoginResponse, func(), error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, a, err := c.loginOfLocked(req.GetChallengeId(), false)
	if err != nil {
		return nil, nil, err
	}
	address := loginAddress(a.email)
	if wait := c.waitLocked(address); wait > 0 {
		return nil, nil, loginDelayed(wait)
	}
	return &issuerv1.StartCodeLoginResponse{
		AccountId:     a.id,
		Email:         a.email,
		Secret:        a.secret,
		AttemptId:     c.addAttemptLocked(address),
		Authenticator: &issuerv1.Version{Id: a.authenticatorRow, Version: a.authenticatorVersion},
	}, c.codeStarted, nil
}

func (c *loginCore) FinishCodeLogin(_ context.Context, req *issuerv1.FinishCodeLoginRequest) (*issuerv1.FinishCodeLoginResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	_, a, err := c.loginOfLocked(req.GetChallengeId(), false)
	if err != nil {
		return nil, err
	}
	if v := req.GetAuthenticator(); v.GetId() != a.authenticatorRow || v.GetVersion() != a.authenticatorVersion {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the authenticator changed")
	}
	if req.GetStep() <= a.lastStep {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the time step is used")
	}
	a.lastStep = req.GetStep()
	a.authenticatorVersion++
	delete(c.logins, req.GetChallengeId())
	delete(c.attempts, loginAddress(a.email))
	setCookie, err := c.newSessionLocked(a.id, req.GetReplacedSessionId(), req.GetClient())
	if err != nil {
		return nil, err
	}
	return &issuerv1.FinishCodeLoginResponse{SetCookie: setCookie}, nil
}

func (c *loginCore) UseRecoveryCode(_ context.Context, req *issuerv1.UseRecoveryCodeRequest) (*issuerv1.UseRecoveryCodeResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, a, err := c.loginOfLocked(req.GetChallengeId(), false)
	if err != nil {
		return nil, err
	}
	for _, rc := range a.recoveryCodes {
		if !rc.used && rc.hash.GetKeyId() == req.GetCode().GetKeyId() && bytes.Equal(rc.hash.GetHash(), req.GetCode().GetHash()) {
			rc.used = true
			c.takeBackLocked(loginAddress(a.email), req.GetAttemptId())
			l.recovered, l.newSecret = true, req.GetNewSecret()
			return &issuerv1.UseRecoveryCodeResponse{}, nil
		}
	}
	return nil, connect.NewError(connect.CodeFailedPrecondition, "no such recovery code")
}

func (c *loginCore) FindNewAuthenticator(_ context.Context, req *issuerv1.FindNewAuthenticatorRequest) (*issuerv1.FindNewAuthenticatorResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, a, err := c.loginOfLocked(req.GetChallengeId(), true)
	if err != nil {
		return nil, err
	}
	return &issuerv1.FindNewAuthenticatorResponse{AccountId: a.id, Secret: l.newSecret}, nil
}

func (c *loginCore) FinishNewAuthenticator(_ context.Context, req *issuerv1.FinishNewAuthenticatorRequest) (*issuerv1.FinishNewAuthenticatorResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	l, a, err := c.loginOfLocked(req.GetChallengeId(), true)
	if err != nil {
		return nil, err
	}
	// The core refuses a time step that the account used, as for a code login.
	if req.GetStep() <= a.lastStep {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the time step is used")
	}
	a.secret, a.lastStep = l.newSecret, req.GetStep()
	a.authenticatorVersion++
	a.recoveryCodes = nil
	for _, h := range req.GetRecoveryCodeHashes() {
		a.recoveryCodes = append(a.recoveryCodes, &loginRecoveryCode{hash: h})
	}
	delete(c.logins, req.GetChallengeId())
	delete(c.attempts, loginAddress(a.email))
	setCookie, err := c.newSessionLocked(a.id, req.GetReplacedSessionId(), req.GetClient())
	if err != nil {
		return nil, err
	}
	return &issuerv1.FinishNewAuthenticatorResponse{SetCookie: setCookie}, nil
}

func (c *loginCore) GetSession(_ context.Context, req *issuerv1.GetSessionRequest) (*issuerv1.GetSessionResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := c.liveSessionLocked(req.GetSessionId())
	if err != nil {
		return nil, err
	}
	a, ok := c.accounts[s.accountID]
	if !ok {
		return nil, connect.NewError(connect.CodeNotFound, "no such account")
	}
	res := &issuerv1.GetSessionResponse{
		AccountId:   a.id,
		Name:        a.name,
		Email:       a.email,
		ExpiresAt:   timestamppb.New(s.expiresAt),
		AccountKind: a.kind,
	}
	if c.now().Before(s.sudoUntil) {
		res.SudoUntil = timestamppb.New(s.sudoUntil)
	}
	return res, nil
}

func (c *loginCore) EndSession(_ context.Context, req *issuerv1.EndSessionRequest) (*issuerv1.EndSessionResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sessions, req.GetSessionId())
	return &issuerv1.EndSessionResponse{SetCookie: loginCookie("", -1)}, nil
}

func (c *loginCore) BeginSudo(_ context.Context, req *issuerv1.BeginSudoRequest) (*issuerv1.BeginSudoResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := c.liveSessionLocked(req.GetSessionId())
	if err != nil {
		return nil, err
	}
	res := &issuerv1.BeginSudoResponse{AccountId: s.accountID}
	for id, k := range c.passkeys {
		if k.GetAccountId() == s.accountID {
			res.CredentialIds = append(res.CredentialIds, []byte(id))
		}
	}
	if a := c.accounts[s.accountID]; a != nil && a.kind == issuerv1.AccountKind_ACCOUNT_KIND_MEMBER && a.secret != nil {
		res.HasAuthenticator = true
	}
	return res, nil
}

func (c *loginCore) FindSudoAuthenticator(_ context.Context, req *issuerv1.FindSudoAuthenticatorRequest) (*issuerv1.FindSudoAuthenticatorResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := c.liveSessionLocked(req.GetSessionId())
	if err != nil {
		return nil, err
	}
	a := c.accounts[s.accountID]
	if a == nil || a.secret == nil {
		return nil, connect.NewError(connect.CodeNotFound, "no authenticator")
	}
	address := loginAddress(a.email)
	if wait := c.waitLocked(address); wait > 0 {
		return nil, loginDelayed(wait)
	}
	return &issuerv1.FindSudoAuthenticatorResponse{
		AccountId:     a.id,
		Secret:        a.secret,
		AttemptId:     c.addAttemptLocked(address),
		Authenticator: &issuerv1.Version{Id: a.authenticatorRow, Version: a.authenticatorVersion},
	}, nil
}

func (c *loginCore) RenewSudo(_ context.Context, req *issuerv1.RenewSudoRequest) (*issuerv1.RenewSudoResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := c.liveSessionLocked(req.GetSessionId())
	if err != nil {
		return nil, err
	}
	if err := c.useSudoProofLocked(s.accountID, req); err != nil {
		return nil, err
	}
	cookie, err := loginSessionValue()
	if err != nil {
		return nil, err
	}
	s.cookie, s.sudoUntil = cookie, c.now().Add(loginSudoLength)
	c.sessions[req.GetSessionId()] = s
	return &issuerv1.RenewSudoResponse{SetCookie: loginCookie(cookie, int(s.expiresAt.Sub(c.now()).Seconds()))}, nil
}

// useSudoProofLocked checks and uses the passkey or the code that renews sudo
// mode, by the rules of internal API spec §7b.
func (c *loginCore) useSudoProofLocked(accountID string, req *issuerv1.RenewSudoRequest) error {
	if p := req.GetPasskey(); p != nil {
		k, ok := c.passkeys[string(p.GetCredentialId())]
		if !ok || k.GetAccountId() != accountID {
			return connect.NewError(connect.CodeFailedPrecondition, "the passkey belongs to another account")
		}
		k.SignCount, k.BackupState = p.GetSignCount(), p.GetBackupState()
		return nil
	}
	p := req.GetCode()
	a := c.accounts[accountID]
	if p == nil || a == nil {
		return connect.NewError(connect.CodeInvalidArgument, "no proof")
	}
	if v := p.GetAuthenticator(); v.GetId() != a.authenticatorRow || v.GetVersion() != a.authenticatorVersion {
		return connect.NewError(connect.CodeFailedPrecondition, "the authenticator changed")
	}
	if p.GetStep() <= a.lastStep {
		return connect.NewError(connect.CodeFailedPrecondition, "the time step is used")
	}
	a.lastStep = p.GetStep()
	a.authenticatorVersion++
	delete(c.attempts, loginAddress(a.email))
	return nil
}

func (c *loginCore) EndSudo(_ context.Context, req *issuerv1.EndSudoRequest) (*issuerv1.EndSudoResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, err := c.liveSessionLocked(req.GetSessionId())
	if err != nil {
		return nil, err
	}
	s.sudoUntil = time.Time{}
	c.sessions[req.GetSessionId()] = s
	return &issuerv1.EndSudoResponse{}, nil
}

// loginDelayed is the answer of the core while an address waits.
func loginDelayed(wait time.Duration) error {
	err := connect.NewError(connect.CodeResourceExhausted, "the address waits")
	info, infoErr := connectproto.NewErrorDetail(&errdetails.ErrorInfo{Domain: "konfidence.cloud", Reason: "LOGIN_DELAYED"})
	retry, retryErr := connectproto.NewErrorDetail(&errdetails.RetryInfo{RetryDelay: durationpb.New(wait)})
	if infoErr != nil || retryErr != nil {
		return connect.NewError(connect.CodeInternal, "encode error details")
	}
	return err.WithDetail(info).WithDetail(retry)
}

// loginCookie builds the cookie of issuer spec §7. A negative maxAge removes it.
func loginCookie(value string, maxAge int) string {
	return (&http.Cookie{
		Name:     "__Host-konfidence-session",
		Value:    value,
		Path:     "/",
		MaxAge:   maxAge,
		Secure:   true,
		HttpOnly: true,
		SameSite: http.SameSiteLaxMode,
	}).String()
}

// loginKeyring stands in for the keyring behind the core: the pepper, the key
// of recovery codes, and the key of authenticators (keyring spec §6).
type loginKeyring struct {
	keyringv1connect.UnimplementedKeyringServiceHandler

	pepper, recoveryCode, authenticator []byte

	mu      sync.Mutex
	peppers int           // how often the pepper was applied
	held    int           // pepper calls that wait for release
	hold    chan struct{} // closed or nil: the pepper answers at once
}

const (
	loginPepperKeyID        = "key_01jg0b2c4d6e8f0g2h4j6k8m0n"
	loginRecoveryCodeKeyID  = "key_01jg0b2c4d6e8f0g2h4j6k8m0p"
	loginAuthenticatorKeyID = "key_01jg0b2c4d6e8f0g2h4j6k8m0q"
)

func newLoginKeyring() *loginKeyring {
	key := func() []byte {
		b := make([]byte, 32)
		_, err := rand.Read(b)
		Expect(err).NotTo(HaveOccurred())
		return b
	}
	return &loginKeyring{pepper: key(), recoveryCode: key(), authenticator: key()}
}

// pepperWork is how often the keyring applied the pepper, once per hashed
// password.
func (k *loginKeyring) pepperWork() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.peppers
}

// holdPepper makes every later pepper call wait until release, so a hash
// keeps its turn as long as the test wants.
func (k *loginKeyring) holdPepper() (release func()) {
	k.mu.Lock()
	defer k.mu.Unlock()
	hold := make(chan struct{})
	k.hold = hold
	var once sync.Once
	return func() {
		once.Do(func() {
			k.mu.Lock()
			k.hold = nil
			k.mu.Unlock()
			close(hold)
		})
	}
}

// waitingHashes is the count of hashes that wait for the pepper.
func (k *loginKeyring) waitingHashes() int {
	k.mu.Lock()
	defer k.mu.Unlock()
	return k.held
}

func (k *loginKeyring) Hmac(ctx context.Context, req *keyringv1.HmacRequest) (*keyringv1.HmacResponse, error) {
	var key []byte
	var keyID string
	switch req.GetPurpose() {
	case keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER:
		key, keyID = k.pepper, loginPepperKeyID
	case keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE:
		key, keyID = k.recoveryCode, loginRecoveryCodeKeyID
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, "purpose not served")
	}
	if req.GetKeyId() != "" && req.GetKeyId() != keyID {
		return nil, connect.NewError(connect.CodeNotFound, "no such key")
	}
	if len(req.GetData()) == 0 || len(req.GetData()) > 1024 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "data breaks its rule")
	}

	if req.GetPurpose() == keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER {
		k.mu.Lock()
		k.peppers++
		hold := k.hold
		if hold != nil {
			k.held++
		}
		k.mu.Unlock()
		if hold != nil {
			select {
			case <-hold:
			case <-ctx.Done():
			}
			k.mu.Lock()
			k.held--
			k.mu.Unlock()
		}
	}

	mac := hmac.New(sha256.New, key)
	mac.Write(req.GetData())
	return &keyringv1.HmacResponse{Mac: mac.Sum(nil), KeyId: keyID}, nil
}

func (k *loginKeyring) Encrypt(_ context.Context, req *keyringv1.EncryptRequest) (*keyringv1.EncryptResponse, error) {
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR || req.GetContext() == "" || len(req.GetPlaintext()) == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "field breaks its rule")
	}
	aead := k.aead()
	nonce := make([]byte, aead.NonceSize())
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	return &keyringv1.EncryptResponse{
		Ciphertext: aead.Seal(nonce, nonce, req.GetPlaintext(), []byte(req.GetContext())),
		KeyId:      loginAuthenticatorKeyID,
	}, nil
}

func (k *loginKeyring) Decrypt(_ context.Context, req *keyringv1.DecryptRequest) (*keyringv1.DecryptResponse, error) {
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR {
		return nil, connect.NewError(connect.CodeInvalidArgument, "purpose not served")
	}
	if req.GetKeyId() != loginAuthenticatorKeyID {
		return nil, connect.NewError(connect.CodeNotFound, "no such key")
	}
	aead := k.aead()
	ct := req.GetCiphertext()
	if len(ct) < aead.NonceSize()+aead.Overhead()+1 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "ciphertext breaks its rule")
	}
	plain, err := aead.Open(nil, ct[:aead.NonceSize()], ct[aead.NonceSize():], []byte(req.GetContext()))
	if err != nil {
		return nil, connect.NewError(connect.CodeInvalidArgument, "ciphertext does not fit")
	}
	return &keyringv1.DecryptResponse{Plaintext: plain}, nil
}

func (k *loginKeyring) aead() cipher.AEAD {
	block, err := aes.NewCipher(k.authenticator)
	Expect(err).NotTo(HaveOccurred())
	aead, err := cipher.NewGCM(block)
	Expect(err).NotTo(HaveOccurred())
	return aead
}

// loginLog keeps every line that the issuer logs.
type loginLog struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *loginLog) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

// lines returns the lines of the log without their time, whose digits could
// look like a one-time code.
func (l *loginLog) lines() []string {
	l.mu.Lock()
	defer l.mu.Unlock()
	var lines []string
	for _, line := range strings.Split(strings.TrimSpace(l.buf.String()), "\n") {
		lines = append(lines, loginLogTime.ReplaceAllString(line, ""))
	}
	return lines
}

var loginLogTime = regexp.MustCompile(`^time=\S+ `)
