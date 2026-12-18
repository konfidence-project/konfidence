package core_test

import (
	"context"
	"encoding/base64"
	"fmt"
	"net/http"
	"strings"
	"time"

	"google.golang.org/protobuf/encoding/protojson"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	superadminv1alpha1 "konfidence.cloud/api/konfidence/superadmin/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// What a client sees of a call that needs a login, and of a login that failed.
const (
	loginRequired = "unauthenticated UNAUTHENTICATED"
	loginFailed   = "unauthenticated LOGIN_FAILED"
)

// loginSession asks the core who is logged in in the browser.
func loginSession(b *browser) (*authv1alpha1.Session, error) {
	res, err := b.auth().GetSession(context.Background(), &authv1alpha1.GetSessionRequest{})
	return res.GetSession(), err
}

// loginOutcomeWith names what a new browser sees that holds only the cookie. It
// lists the superadmins, because only the access check guards that call, while
// GetSession looks the session up a second time.
func loginOutcomeWith(p *process, cookie *http.Cookie) string {
	b := p.newBrowser()
	b.setCookie(cookie)
	_, err := b.superadmins().ListSuperadmins(context.Background(), &superadminv1alpha1.ListSuperadminsRequest{})
	return outcome(err)
}

var _ = Describe("the login of a superadmin", func() {
	var p *process

	Context("in an installation under http://localhost", func() {
		var passkey *savedPasskey

		BeforeEach(func() {
			p = startReady(core.NewTestComponent(nil, nil), settings{})
			passkey = p.newBrowser().setUp()
		})

		It("logs the superadmin in with the passkey and shows their name and e-mail address", func() {
			b := p.newBrowser()
			_, err := loginSession(b)
			Expect(outcome(err)).To(Equal(loginRequired), "nobody is logged in before the login")

			Expect(b.login(passkey)).To(Succeed())

			session, err := loginSession(b)
			Expect(err).NotTo(HaveOccurred())
			Expect(session.GetAccountKind()).To(Equal(authv1alpha1.AccountKind_ACCOUNT_KIND_SUPERADMIN))
			Expect(session.GetName()).To(Equal(setupName))
			Expect(session.GetEmail()).To(Equal(setupEmail))
		})

		It("ends a session 12 hours after the login", func() {
			b := p.newBrowser()
			Expect(b.login(passkey)).To(Succeed())
			session, err := loginSession(b)
			Expect(err).NotTo(HaveOccurred())
			Expect(session.GetExpireTime().AsTime()).To(BeTemporally("~", time.Now().Add(12*time.Hour), time.Minute))

			p.sql(`UPDATE account.session SET expires_at = now() - interval '1 second'`)

			_, err = loginSession(b)
			Expect(outcome(err)).To(Equal(loginRequired))
			Expect(loginOutcomeWith(p, b.cookie())).To(Equal(loginRequired), "the old cookie opens no page")
			Expect(b.login(passkey)).To(Succeed(), "the old cookie does not stop a new login")
		})

		It("refuses a passkey response that a second browser sends again", func() {
			b := p.newBrowser()
			response, err := b.finishRequest(passkey)
			Expect(err).NotTo(HaveOccurred())
			_, err = b.auth().FinishPasskey(context.Background(), response)
			Expect(err).NotTo(HaveOccurred())
			thief := p.newBrowser()

			_, err = thief.auth().FinishPasskey(context.Background(), response)

			Expect(outcome(err)).To(Equal(loginFailed))
			Expect(thief.cookie()).To(BeNil(), "a copied response opens no session")
		})

		It("replaces the session of a browser that logs in again", func() {
			b := p.newBrowser()
			Expect(b.login(passkey)).To(Succeed())
			first := b.cookie()
			Expect(loginOutcomeWith(p, first)).To(Equal("success"), "the first session works until the second login")

			Expect(b.login(passkey)).To(Succeed())

			Expect(loginOutcomeWith(p, first)).To(Equal(loginRequired))
			_, err := loginSession(b)
			Expect(err).NotTo(HaveOccurred(), "the second session works")
		})

		It("creates no session for a caller on the internal port that names no component", func() {
			b := p.newBrowser()
			Expect(b.login(passkey)).To(Succeed())
			session, err := loginSession(b)
			Expect(err).NotTo(HaveOccurred())
			sessions := p.count(`SELECT count(*) FROM account.session`)
			// The certificate comes from the trusted CA but names no component.
			nameless := issuerv1connect.NewIssuerServiceClient(p.internalClient())

			// The account and the passkey are real, so only the missing name can refuse the call.
			_, err = nameless.CreateSession(context.Background(), &issuerv1.CreateSessionRequest{
				AccountId:    session.GetAccountId(),
				CredentialId: passkey.credential.ID,
			})

			Expect(outcome(err)).To(Equal("permission_denied PERMISSION_DENIED"))
			Expect(p.count(`SELECT count(*) FROM account.session`)).To(Equal(sessions))
		})

		It("logs a login and a logout without the name, the e-mail address, or the session cookie", func() {
			b := p.newBrowser()
			Expect(b.login(passkey)).To(Succeed())
			cookie := b.cookie()
			Expect(cookie).NotTo(BeNil())
			_, err := b.auth().Logout(context.Background(), &authv1alpha1.LogoutRequest{})
			Expect(err).NotTo(HaveOccurred())

			for _, line := range []string{"level=INFO msg=login ", "level=INFO msg=logout "} {
				Eventually(func() []string { return linesWith(p.logs.String(), line) }, 5*time.Second, 20*time.Millisecond).
					Should(ContainElement(ContainSubstring("account_id=")), "the log names the account by its ID")
			}
			logs := strings.ToLower(p.logs.String())
			for _, secret := range []string{setupName, "Lovelace", setupEmail, cookie.Value} {
				Expect(logs).NotTo(ContainSubstring(strings.ToLower(secret)))
			}
		})

		It("refuses a session cookie copied from the database, because it holds only the hash", func() {
			b := p.newBrowser()
			Expect(b.login(passkey)).To(Succeed())
			cookie := b.cookie()
			Expect(loginOutcomeWith(p, cookie)).To(Equal("success"), "the cookie of the browser works")
			var hash []byte
			ctx := context.Background()
			Expect(p.dbConn(ctx).QueryRow(ctx,
				`SELECT value_hash FROM account.session ORDER BY id DESC LIMIT 1`).Scan(&hash)).To(Succeed())

			copied := *cookie
			copied.Value = base64.RawURLEncoding.EncodeToString(hash)

			Expect(loginOutcomeWith(p, &copied)).To(Equal(loginRequired))
		})
	})

	It("tells a person whose passkey the installation does not know that the login failed", func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		// The browser keeps the passkey of a setup that nobody finished.
		unfinished, err := p.beginSetupAs(p.invite(), "Grace Hopper", "grace.hopper@example.com")
		Expect(err).NotTo(HaveOccurred())
		b := p.newBrowser()
		unknown, _ := b.createPasskey(unfinished.GetCreationOptionsJson())
		p.newBrowser().setUp()

		err = b.login(unknown)

		Expect(outcome(err)).To(Equal(loginFailed))
		Expect(b.cookie()).To(BeNil(), "a failed login opens no session")
	})

	It("hides the session cookie from the scripts of a page and keeps it on HTTPS", func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{publicURL: "https://konfidence.example.com"})
		passkey := p.newBrowser().setUp()
		req, err := p.newBrowser().finishRequest(passkey)
		Expect(err).NotTo(HaveOccurred())
		body, err := protojson.Marshal(req)
		Expect(err).NotTo(HaveOccurred())

		// The test reads the raw header, because a cookie jar drops the attributes.
		res := p.do(http.MethodPost, "/api/v1alpha1/session:finishPasskey", strings.NewReader(string(body)),
			http.Header{"Content-Type": {"application/json"}})

		Expect(res.status).To(Equal(http.StatusOK), res.body)
		Expect(res.header.Values("Set-Cookie")).To(HaveLen(1))
		cookie, err := http.ParseSetCookie(res.header.Get("Set-Cookie"))
		Expect(err).NotTo(HaveOccurred())
		Expect(cookie.Name).To(Equal("__Host-konfidence-session"))
		Expect(cookie.HttpOnly).To(BeTrue(), "no script reads the cookie")
		Expect(cookie.Secure).To(BeTrue(), "the cookie never leaves HTTPS")
		Expect(cookie.SameSite).To(Equal(http.SameSiteLaxMode))
		// A browser drops a __Host- cookie with another path or with a domain.
		Expect(cookie.Path).To(Equal("/"))
		Expect(cookie.Domain).To(BeEmpty())
	})
})

var _ = Describe("the logout of a superadmin in an installation with two replicas of the core", func() {
	It("ends the session on both replicas", func() {
		shared := settings{databaseURL: migratedDatabase(), publicURL: fmt.Sprintf("http://localhost:%d", freePort())}
		first := startReady(core.NewTestComponent(nil, nil), shared)
		second := startReady(core.NewTestComponent(nil, nil), shared)
		passkey := first.newBrowser().setUp()
		b := first.newBrowser()
		Expect(b.login(passkey)).To(Succeed())
		cookie := b.cookie()
		Expect(loginOutcomeWith(second, cookie)).To(Equal("success"), "the session works on the second replica before the logout")

		_, err := b.auth().Logout(context.Background(), &authv1alpha1.LogoutRequest{})

		Expect(err).NotTo(HaveOccurred())
		Expect(b.cookie()).To(BeNil(), "the browser drops the cookie")
		Expect(loginOutcomeWith(first, cookie)).To(Equal(loginRequired))
		Expect(loginOutcomeWith(second, cookie)).To(Equal(loginRequired))
	})
})

var _ = Describe("the login of a member", func() {
	It("logs a member in with a passkey and shows them as a member with their name and e-mail address", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		_, token := p.inviteTo(superadmin, loginOrganisationName, loginOrganisationSlug, loginMemberEmail)
		passkey := p.newBrowser().joinWithPasskey(token, loginMemberName)
		b := p.newBrowser()

		Expect(b.login(passkey)).To(Succeed())

		session, err := loginSession(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetAccountKind()).To(Equal(authv1alpha1.AccountKind_ACCOUNT_KIND_MEMBER))
		Expect(session.GetName()).To(Equal(loginMemberName))
		Expect(session.GetEmail()).To(Equal(loginMemberEmail))
	})

	It("logs a login, sudo mode, and a logout without the name, the address, the browser, or a session cookie", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{trustedProxies: []string{"127.0.0.1/32"}})
		_, passkey := sudoMemberWithPasskey(p)
		b := p.newBrowser()
		b.clientHeader(sessionUserAgent)
		b.sudoSendHeader("X-Forwarded-For", sessionClientAddress)
		Expect(b.login(passkey)).To(Succeed())
		loggedIn := b.cookie()
		_, err := b.sudoWithPasskey(passkey)
		Expect(err).NotTo(HaveOccurred())
		renewed := b.cookie()
		_, err = b.auth().EndSudo(context.Background(), &authv1alpha1.EndSudoRequest{})
		Expect(err).NotTo(HaveOccurred())
		_, err = b.auth().Logout(context.Background(), &authv1alpha1.LogoutRequest{})
		Expect(err).NotTo(HaveOccurred())

		for _, line := range []string{"level=INFO msg=login ", `level=INFO msg="sudo started" `, `level=INFO msg="sudo ended" `, "level=INFO msg=logout "} {
			Eventually(func() []string { return linesWith(p.logs.String(), line) }, 5*time.Second, 20*time.Millisecond).
				Should(ContainElement(ContainSubstring("account_id=")), "the log names the account by its ID")
		}
		logs := strings.ToLower(p.logs.String())
		for _, secret := range []string{loginMemberName, "Hopper", loginMemberEmail, sessionUserAgent, sessionClientAddress, loggedIn.Value, renewed.Value} {
			Expect(logs).NotTo(ContainSubstring(strings.ToLower(secret)))
		}
	})

	It("logs a password login and a logout without the name, the e-mail address, the secrets, or the session cookie", func() {
		p, saved := loginMemberWithPassword(nil)
		b := p.newBrowser()
		Expect(b.passwordLogin(saved)).To(Succeed())
		cookie := b.cookie()
		Expect(cookie).NotTo(BeNil())
		_, err := b.auth().Logout(context.Background(), &authv1alpha1.LogoutRequest{})
		Expect(err).NotTo(HaveOccurred())

		for _, line := range []string{"level=INFO msg=login ", "level=INFO msg=logout "} {
			Eventually(func() []string { return linesWith(p.logs.String(), line) }, 5*time.Second, 20*time.Millisecond).
				Should(ContainElement(ContainSubstring("account_id=")), "the log names the account by its ID")
		}
		logs := strings.ToLower(p.logs.String())
		for _, secret := range []string{loginMemberName, "Hopper", loginMemberEmail, cookie.Value, loginMemberPassword, saved.key} {
			Expect(logs).NotTo(ContainSubstring(strings.ToLower(secret)))
		}
	})
})
