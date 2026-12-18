package core_test

import (
	"context"
	"fmt"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/descope/virtualwebauthn"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// What a client sees of a protected action outside sudo mode, and of a wrong
// proof in the dialog "Confirm it's you".
const (
	sudoRequired = "failed_precondition SUDO_REQUIRED"
	sudoFailed   = "invalid_argument SUDO_FAILED"
)

// The organisation and the people of the tests of sudo mode.
const (
	sudoOrgSlug        = "tidewater-labs"
	sudoAdmin          = "amara.okafor@tidewater.example"
	sudoColleague      = "jonas.weber@tidewater.example"
	sudoPasskeyOrgName = "Tidewater Labs"
)

// sudoMemberWithPasskey creates an organisation as a new superadmin. Its first
// Administrator joins with a passkey, which the person keeps for later logins.
func sudoMemberWithPasskey(p *process) (organisationID string, passkey *savedPasskey) {
	superadmin := p.newBrowser()
	superadmin.setUp()
	organisation, token := p.inviteTo(superadmin, loginOrganisationName, loginOrganisationSlug, loginMemberEmail)
	return organisation.GetId(), p.newBrowser().joinWithPasskey(token, loginMemberName)
}

// sudoSendHeader sets a header of every later call of the browser, such as one
// that a proxy adds.
func (b *browser) sudoSendHeader(name, value string) {
	b.headers.set(name, value)
}

// sudoWithPasskey enters sudo mode in the dialog "Confirm it's you" with the
// passkey. The browser keeps the new cookie.
func (b *browser) sudoWithPasskey(k *savedPasskey) (*authv1alpha1.Session, error) {
	ctx := context.Background()
	begun, err := b.auth().BeginSudo(ctx, &authv1alpha1.BeginSudoRequest{})
	if err != nil {
		return nil, err
	}
	options, err := virtualwebauthn.ParseAssertionOptions(begun.GetRequestOptionsJson())
	if err != nil {
		return nil, err
	}
	res, err := b.auth().FinishSudo(ctx, &authv1alpha1.FinishSudoRequest{
		Proof: &authv1alpha1.FinishSudoRequest_ResponseJson{
			ResponseJson: virtualwebauthn.CreateAssertionResponse(k.rp, k.authenticator, k.credential, *options),
		},
		ChallengeId: begun.GetChallengeId(),
	})
	return res.GetSession(), err
}

// sudoWithCode sends a code in the dialog "Confirm it's you".
func (b *browser) sudoWithCode(code string) error {
	_, err := b.auth().FinishSudo(context.Background(), &authv1alpha1.FinishSudoRequest{
		Proof: &authv1alpha1.FinishSudoRequest_Code{Code: code},
	})
	return err
}

// sudoWrongCode is a code that the authenticator app with the key shows in no
// step around now.
func sudoWrongCode(key string) string {
	now := currentStep(time.Now())
	for n := 0; ; n++ {
		code := fmt.Sprintf("%06d", n)
		taken := false
		for step := now - 2; step <= now+2; step++ {
			taken = taken || testCode(key, step) == code
		}
		if !taken {
			return code
		}
	}
}

// sudoOutcomeWith names what a new browser sees that holds only the cookie.
func sudoOutcomeWith(p *process, cookie *http.Cookie) string {
	b := p.newBrowser()
	b.setCookie(cookie)
	_, err := b.members().ListMyOrganisations(context.Background(), &memberv1alpha1.ListMyOrganisationsRequest{})
	return outcome(err)
}

// sudoRemove removes the member from the organisation of the Administrator.
func sudoRemove(admin *member, b *browser, accountID string) error {
	_, err := b.members().RemoveMember(context.Background(), &memberv1alpha1.RemoveMemberRequest{
		OrganisationId: admin.organisationID, AccountId: accountID,
	})
	return err
}

// sudoIsMember reports whether the Administrator still finds the account
// among the members of the organisation.
func sudoIsMember(admin *member, accountID string) string {
	_, err := admin.b.members().GetMember(context.Background(), &memberv1alpha1.GetMemberRequest{
		OrganisationId: admin.organisationID, AccountId: accountID,
	})
	return outcome(err)
}

var _ = Describe("sudo mode of a session", func() {
	It("starts with a login and lasts the sudo length of the installation", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{sudoLength: "30m"})
		passkey := p.newBrowser().setUp()
		b := p.newBrowser()
		loggedIn := time.Now()

		Expect(b.login(passkey)).To(Succeed())

		session, err := loginSession(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetSudoExpireTime()).NotTo(BeNil(), "the person is in sudo mode")
		Expect(session.GetSudoExpireTime().AsTime()).To(BeTemporally("~", loggedIn.Add(30*time.Minute), time.Minute))
	})

	It("gives the browser a new cookie when the person confirms it's them, and the old cookie opens nothing", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		passkey := p.newBrowser().setUp()
		b := p.newBrowser()
		Expect(b.login(passkey)).To(Succeed())
		old := b.cookie()
		p.expireSudo(b)

		session, err := b.sudoWithPasskey(passkey)

		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetSudoExpireTime().AsTime()).To(BeTemporally(">", time.Now()), "the person is in sudo mode")
		Expect(b.cookie().Value).NotTo(Equal(old.Value), "the browser holds a new cookie")
		Expect(sudoOutcomeWith(p, old)).To(Equal(loginRequired))
	})

	It("keeps the cookie of a confirmation with a code working, and the cookie from before it opens nothing", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin := p.organisationWithAdministrator(superadmin, sudoOrgSlug, sudoAdmin)
		old := admin.b.cookie()

		Expect(admin.b.confirmWithCode(admin)).To(Succeed())

		Expect(sudoOutcomeWith(p, old)).To(Equal(loginRequired))
		Expect(sudoOutcomeWith(p, admin.b.cookie())).To(Equal("success"))
	})

	It("counts each wrong code in the dialog as a login attempt of the address", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin := p.organisationWithAdministrator(superadmin, sudoOrgSlug, sudoAdmin)
		for i := range 5 {
			Expect(outcome(admin.b.sudoWithCode(sudoWrongCode(admin.saved.key)))).To(Equal(sudoFailed), "code %d", i+1)
		}

		err := p.newBrowser().passwordLogin(admin.saved)

		Expect(outcome(err)).To(Equal(loginDelayed))
	})

	It("starts no sudo mode with the passkey of another account, and keeps the session value", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		passkeyOfSuperadmin := superadmin.setUp()
		admin := p.organisationWithAdministrator(superadmin, sudoOrgSlug, sudoAdmin)
		p.expireSudo(admin.b)
		cookie := admin.b.cookie()

		// The issuer verified the assertion; only the core knows whose passkey it is.
		_, err := p.loginIssuerCalls().RenewSudo(context.Background(), &issuerv1.RenewSudoRequest{
			SessionId: admin.b.loginSessionID(),
			Proof:     &issuerv1.RenewSudoRequest_Passkey{Passkey: &issuerv1.PasskeyProof{CredentialId: passkeyOfSuperadmin.credential.ID}},
		})

		Expect(err).To(HaveOccurred())
		session, err := loginSession(admin.b)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetSudoExpireTime()).To(BeNil(), "the person is not in sudo mode")
		Expect(admin.b.cookie().Value).To(Equal(cookie.Value), "the session keeps its value")
	})

	It("refuses a code in the dialog whose time step the account already used", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin := p.organisationWithAdministrator(superadmin, sudoOrgSlug, sudoAdmin)
		Expect(admin.b.confirmWithCode(admin)).To(Succeed())
		p.expireSudo(admin.b)

		err := admin.b.sudoWithCode(testCode(admin.saved.key, admin.saved.lastStep))

		Expect(outcome(err)).To(Equal(sudoFailed))
		session, err := loginSession(admin.b)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetSudoExpireTime()).To(BeNil(), "the person is not in sudo mode")
	})

	It("keeps the person logged in after \"End now\", without sudo mode", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		passkey := p.newBrowser().setUp()
		b := p.newBrowser()
		Expect(b.login(passkey)).To(Succeed())

		_, err := b.auth().EndSudo(context.Background(), &authv1alpha1.EndSudoRequest{})

		Expect(err).NotTo(HaveOccurred())
		session, err := loginSession(b)
		Expect(err).NotTo(HaveOccurred(), "the person is still logged in")
		Expect(session.GetSudoExpireTime()).To(BeNil(), "the person is not in sudo mode")
	})

	It("lets an Administrator remove a member at once after a password login, without the dialog", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin := p.organisationWithAdministrator(superadmin, sudoOrgSlug, sudoAdmin)
		colleague := p.memberWith(admin, sudoColleague, accessv1alpha1.Role_ROLE_VIEWER, "")
		p.expireSudo(admin.b)
		b := p.newBrowser()
		Expect(b.passwordLogin(admin.saved)).To(Succeed())

		Expect(sudoRemove(admin, b, colleague.accountID)).To(Succeed())

		Expect(sudoIsMember(admin, colleague.accountID)).To(Equal("not_found NOT_FOUND"))
	})

	It("lets an Administrator remove a member at once after a passkey login, without \"Confirm it's you\"", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		organisation, token := p.inviteTo(superadmin, sudoPasskeyOrgName, sudoOrgSlug, sudoAdmin)
		joined := p.newBrowser()
		passkey := joined.joinWithPasskey(token, "Amara Okafor")
		session, err := loginSession(joined)
		Expect(err).NotTo(HaveOccurred())
		admin := &member{b: joined, accountID: session.GetAccountId(), organisationID: organisation.GetId()}
		colleague := p.memberWith(admin, sudoColleague, accessv1alpha1.Role_ROLE_VIEWER, "")
		b := p.newBrowser()
		Expect(b.login(passkey)).To(Succeed())

		Expect(sudoRemove(admin, b, colleague.accountID)).To(Succeed())

		Expect(sudoIsMember(admin, colleague.accountID)).To(Equal("not_found NOT_FOUND"))
	})

	It("refuses the removal of a member after \"End now\", and the member stays", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin := p.organisationWithAdministrator(superadmin, sudoOrgSlug, sudoAdmin)
		colleague := p.memberWith(admin, sudoColleague, accessv1alpha1.Role_ROLE_VIEWER, "")
		_, err := admin.b.auth().EndSudo(context.Background(), &authv1alpha1.EndSudoRequest{})
		Expect(err).NotTo(HaveOccurred())

		err = sudoRemove(admin, admin.b, colleague.accountID)

		Expect(outcome(err)).To(Equal(sudoRequired))
		Expect(sudoIsMember(admin, colleague.accountID)).To(Equal("success"))
	})

	It("starts no sudo mode for a caller on the internal port that names no component", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		passkey := p.newBrowser().setUp()
		b := p.newBrowser()
		Expect(b.login(passkey)).To(Succeed())
		p.expireSudo(b)
		cookie := b.cookie()
		nameless := issuerv1connect.NewIssuerServiceClient(connect.NewClient(
			connecthttp.NewTransport(httpClient(), fmt.Sprintf("http://127.0.0.1:%d", p.ports.internal))))

		// The session and the passkey are real, so only the missing name can refuse the call.
		_, err := nameless.RenewSudo(context.Background(), &issuerv1.RenewSudoRequest{
			SessionId: b.loginSessionID(),
			Proof:     &issuerv1.RenewSudoRequest_Passkey{Passkey: &issuerv1.PasskeyProof{CredentialId: passkey.credential.ID}},
		})

		Expect(outcome(err)).To(Equal("permission_denied PERMISSION_DENIED"))
		session, err := loginSession(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetSudoExpireTime()).To(BeNil(), "the person is not in sudo mode")
		holder := p.newBrowser()
		holder.setCookie(cookie)
		_, err = loginSession(holder)
		Expect(err).NotTo(HaveOccurred(), "the cookie from before still opens the session")
	})
})
