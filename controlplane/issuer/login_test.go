package issuer_test

import (
	"context"
	"crypto/rand"
	"encoding/base64"
	"errors"
	"net/http"
	"net/url"
	"sync"
	"time"
	"uuid"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/descope/virtualwebauthn"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/timestamppb"

	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	"konfidence.cloud/api/konfidence/auth/v1alpha1/authv1alpha1connect"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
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
}

// loginCore stands in for the core. It keeps challenges, passkeys, and
// sessions in memory, by the rules of internal API spec §7b.
type loginCore struct {
	issuerv1connect.UnimplementedIssuerServiceHandler

	client *connect.Client
	now    func() time.Time

	mu         sync.Mutex
	challenges map[string]loginChallenge
	passkeys   map[string]*issuerv1.FindPasskeyResponse
	sessions   map[string]loginSession
}

// startLoginCore runs the issuer beside a core without any account.
func startLoginCore(ctx context.Context, now func() time.Time) *loginCore {
	u, err := url.Parse(publicURL)
	Expect(err).NotTo(HaveOccurred())
	fake := runtimetest.NewCore(GinkgoTB(), runtimetest.WithPublicURL(u))
	c := &loginCore{
		now:        now,
		challenges: map[string]loginChallenge{},
		passkeys:   map[string]*issuerv1.FindPasskeyResponse{},
		sessions:   map[string]loginSession{},
	}
	issuerv1connect.RegisterIssuerServiceHandler(fake.Server(), c)

	svc, err := issuer.NewWithClock(ctx, fake.RequestPathEnv("issuer"), now)
	Expect(err).NotTo(HaveOccurred())
	fake.Start(svc)
	c.client = fake.Dial("issuer")
	return c
}

func (c *loginCore) newBrowser() *loginBrowser {
	return &loginBrowser{core: c, auth: authv1alpha1connect.NewAuthServiceClient(c.client)}
}

// setUpSuperadmin registers a passkey through the issuer and stores it for the
// account, as the setup does.
func (c *loginCore) setUpSuperadmin(ctx context.Context) loginPasskey {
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
		AccountId:      adaAccountID,
		UserHandle:     reg.userHandle,
		PublicKey:      res.GetPublicKey(),
		SignCount:      res.GetSignCount(),
		BackupEligible: res.GetBackupEligible(),
		BackupState:    res.GetBackupState(),
	}
	return k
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

func (c *loginCore) liveSessions() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return len(c.sessions)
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
	value := make([]byte, 32)
	if _, err := rand.Read(value); err != nil {
		return nil, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	k, ok := c.passkeys[string(req.GetCredentialId())]
	if !ok || k.GetAccountId() != req.GetAccountId() {
		return nil, connect.NewError(connect.CodeFailedPrecondition, "the passkey belongs to another account")
	}
	k.SignCount, k.BackupState = req.GetSignCount(), req.GetBackupState()
	delete(c.sessions, req.GetReplacedSessionId())

	cookie := base64.RawURLEncoding.EncodeToString(value)
	c.sessions[uuid.New().String()] = loginSession{
		cookie:    cookie,
		accountID: req.GetAccountId(),
		expiresAt: c.now().Add(12 * time.Hour),
	}
	return &issuerv1.CreateSessionResponse{SetCookie: loginCookie(cookie, int((12 * time.Hour).Seconds()))}, nil
}

func (c *loginCore) GetSession(_ context.Context, req *issuerv1.GetSessionRequest) (*issuerv1.GetSessionResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	s, ok := c.sessions[req.GetSessionId()]
	if !ok || !c.now().Before(s.expiresAt) {
		return nil, connect.NewError(connect.CodeNotFound, "no such session")
	}
	return &issuerv1.GetSessionResponse{
		AccountId: s.accountID,
		Name:      adaName,
		Email:     adaEmail,
		ExpiresAt: timestamppb.New(s.expiresAt),
	}, nil
}

func (c *loginCore) EndSession(_ context.Context, req *issuerv1.EndSessionRequest) (*issuerv1.EndSessionResponse, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	delete(c.sessions, req.GetSessionId())
	return &issuerv1.EndSessionResponse{SetCookie: loginCookie("", -1)}, nil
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
