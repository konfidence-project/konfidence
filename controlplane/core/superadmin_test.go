package core_test

import (
	"context"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	superadminv1alpha1 "konfidence.cloud/api/konfidence/superadmin/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The person who joins the first superadmin in these tests.
const (
	superName  = "Grace Hopper"
	superEmail = "grace.hopper@example.com"
)

// The refusals of superadmin spec §5 that a client tells apart.
const (
	superLinkInvalid     = "failed_precondition SUPERADMIN_LINK_INVALID"
	superEmailTaken      = "already_exists EMAIL_TAKEN"
	superUnauthenticated = "unauthenticated UNAUTHENTICATED"
)

var _ = Describe("the superadmins of an installation", func() {
	var (
		p          *process
		ada        *browser
		adaPasskey *savedPasskey
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		ada = p.newBrowser()
		adaPasskey = ada.setUp()
	})

	It("lets a second superadmin join through a link of the first one, and logs them in", func() {
		grace := p.newBrowser()

		grace.superJoin(p.superLink(ada))

		Expect(ada.superEmails()).To(ConsistOf(setupEmail, superEmail))
		Expect(grace.superSession().GetEmail()).To(Equal(superEmail))
		_, err := grace.organisations().ListOrganisations(context.Background(), &organisationv1alpha1.ListOrganisationsRequest{})
		Expect(err).NotTo(HaveOccurred(), "the new superadmin sees the organisations")
	})

	It("refuses a new superadmin with the e-mail address of another one, in any letter case", func() {
		_, err := p.newBrowser().superBegin(p.superLink(ada), superName, strings.ToUpper(setupEmail))

		Expect(outcome(err)).To(Equal(superEmailTaken))
		Expect(ada.superEmails()).To(ConsistOf(setupEmail))
	})

	It("creates one superadmin when two browsers finish the same superadmin link at the same time", func() {
		token := p.superLink(ada)
		browsers := []*browser{p.newBrowser(), p.newBrowser()}
		options, err := browsers[0].superBegin(token, superName, superEmail)
		Expect(err).NotTo(HaveOccurred())
		_, response := browsers[0].createPasskey(options)

		// The held lock keeps the first finish open until the second one waits for it.
		release := p.holdChallenges()
		outcomes := make(chan string, len(browsers))
		for _, b := range browsers {
			go func() {
				defer GinkgoRecover()
				outcomes <- outcome(b.superFinish(token, response))
			}()
		}
		Eventually(p.waitingOnLocks, 3*time.Second, 20*time.Millisecond).Should(Equal(2), "both browsers finish at once")
		release()

		var answers []string
		for range browsers {
			var answer string
			Eventually(outcomes, 5*time.Second).Should(Receive(&answer))
			answers = append(answers, answer)
		}
		Expect(answers).To(ConsistOf(setupSucceeded, superLinkInvalid))
		Expect(ada.superEmails()).To(ConsistOf(setupEmail, superEmail))
	})

	It("gives a superadmin who lost the passkey a new one for the same account", func() {
		grace := p.newBrowser()
		grace.superJoin(p.superLink(ada))
		account := grace.superSession().GetAccountId()

		newDevice := p.newBrowser()
		token := p.superResetLink(ada, account)
		link, err := newDevice.superCheck(token)
		Expect(err).NotTo(HaveOccurred())
		Expect(link.GetEmail()).To(Equal(superEmail))
		newPasskey := newDevice.superReset(token)

		Expect(newDevice.superSession().GetAccountId()).To(Equal(account))
		later := p.newBrowser()
		Expect(later.login(newPasskey)).To(Succeed(), "the new passkey logs in")
		Expect(later.superSession().GetAccountId()).To(Equal(account))
		Expect(ada.superEmails()).To(ConsistOf(setupEmail, superEmail))
	})

	It("still accepts the earlier passkey of a superadmin after a reset", func() {
		account := ada.superSession().GetAccountId()
		p.newBrowser().superReset(p.superResetLink(ada, account))

		oldDevice := p.newBrowser()
		Expect(oldDevice.login(adaPasskey)).To(Succeed())

		Expect(oldDevice.superSession().GetAccountId()).To(Equal(account))
	})

	It("ends the earlier reset link of a superadmin once a new one exists", func() {
		account := ada.superSession().GetAccountId()
		earlier := p.superResetLink(ada, account)
		latest := p.superResetLink(ada, account)

		_, err := p.newBrowser().superBeginReset(earlier)

		Expect(outcome(err)).To(Equal(superLinkInvalid))
		_, err = p.newBrowser().superBeginReset(latest)
		Expect(err).NotTo(HaveOccurred(), "the latest link works")
	})

	DescribeTable("refuses an expired link",
		func(expiredLinkRefusal func() error) {
			Expect(outcome(expiredLinkRefusal())).To(Equal(superLinkInvalid))
		},
		Entry("for a new superadmin", func() error {
			token := p.superLink(ada)
			p.superExpire(token)
			_, err := p.newBrowser().superCheck(token)
			Expect(outcome(err)).To(Equal(superLinkInvalid), "the page learns it before it shows a form")
			_, err = p.newBrowser().superBegin(token, superName, superEmail)
			return err
		}),
		Entry("for a new passkey", func() error {
			token := p.superResetLink(ada, ada.superSession().GetAccountId())
			p.superExpire(token)
			_, err := p.newBrowser().superCheck(token)
			Expect(outcome(err)).To(Equal(superLinkInvalid), "the page learns it before it names an address")
			_, err = p.newBrowser().superBeginReset(token)
			return err
		}),
	)

	It("creates no second superadmin from a reset link", func() {
		token := p.superResetLink(ada, ada.superSession().GetAccountId())

		_, err := p.newBrowser().superBegin(token, superName, superEmail)

		Expect(outcome(err)).To(Equal(superLinkInvalid))
		Expect(ada.superEmails()).To(ConsistOf(setupEmail))
	})

	It("sends a member with a reset link on to the reset of a member, without naming the e-mail address", func() {
		organisation, inviteToken := p.inviteTo(ada, resetOrgName, resetOrgSlug, resetAdmin)
		p.newBrowser().joinWithPasskey(inviteToken, resetAdminName)
		token := p.resetLinkFor(ada, organisation.GetId(), resetAdministratorOf(ada, resetOrgSlug))

		link, err := p.newBrowser().superCheck(token)

		Expect(err).NotTo(HaveOccurred())
		Expect(link.GetKind()).To(Equal(superadminv1alpha1.LinkKind_LINK_KIND_MEMBER_RESET))
		Expect(link.GetEmail()).To(BeEmpty())
	})

	It("creates no link for a person who is not logged in", func() {
		account := ada.superSession().GetAccountId()
		stranger := p.newBrowser().superadmins()

		_, err := stranger.CreateSuperadminLink(context.Background(), &superadminv1alpha1.CreateSuperadminLinkRequest{})
		Expect(outcome(err)).To(Equal(superUnauthenticated))
		_, err = stranger.CreateResetLink(context.Background(), &superadminv1alpha1.CreateResetLinkRequest{SuperadminId: account})
		Expect(outcome(err)).To(Equal(superUnauthenticated))

		Expect(p.count(`SELECT count(*) FROM account.link WHERE kind IN ('superadmin', 'reset')`)).To(BeZero())
	})

	It("lets the only superadmin back in through a reset link from the server, in any letter case of the e-mail address", func() {
		account := ada.superSession().GetAccountId()

		link, _, err := core.ResetSuperadminTraced(context.Background(), p.configPath, strings.ToUpper(setupEmail))
		Expect(err).NotTo(HaveOccurred())
		newDevice := p.newBrowser()
		newDevice.superReset(p.superToken(link, "/reset#"))

		Expect(newDevice.superSession().GetAccountId()).To(Equal(account))
	})

	It("leaves a line in the log when the server creates a reset link, without the e-mail address and the token", func() {
		account := ada.superSession().GetAccountId()

		link, _, err := core.ResetSuperadminTraced(context.Background(), p.configPath, setupEmail)
		Expect(err).NotTo(HaveOccurred())

		logs := p.logs.String()
		Expect(linesWith(logs, `msg="reset link created" account_id=`+account)).To(HaveLen(1))
		Expect(logs).NotTo(ContainSubstring(setupEmail))
		Expect(logs).NotTo(ContainSubstring(p.superToken(link, "/reset#")))
	})

	It("tells an operator who mistypes the e-mail address that no superadmin has it, and creates no link", func() {
		link, _, err := core.ResetSuperadminTraced(context.Background(), p.configPath, "ada.lovelase@example.com")

		Expect(err).To(MatchError(core.ErrNoSuperadmin))
		Expect(err).To(MatchError(ContainSubstring("no superadmin has this address")))
		Expect(link).To(BeEmpty())
		Expect(p.count(`SELECT count(*) FROM account.link WHERE kind = 'reset'`)).To(BeZero())
	})

	It("names no person and no token in the log when a superadmin joins and gets a new passkey", func() {
		joinToken := p.superLink(ada)
		grace := p.newBrowser()
		grace.superJoin(joinToken)
		account := grace.superSession().GetAccountId()
		resetToken := p.superResetLink(ada, account)
		p.newBrowser().superReset(resetToken)

		logs := p.logs.String()
		for _, line := range []string{"superadmin link created", "superadmin created", "reset link created", "superadmin reset finished"} {
			Expect(linesWith(logs, `msg="`+line+`"`)).NotTo(BeEmpty(), "the log tells the operator: %s", line)
		}
		for _, secret := range []string{setupName, setupEmail, superName, superEmail, joinToken, resetToken} {
			Expect(logs).NotTo(ContainSubstring(secret))
		}
	})
})

var _ = Describe("the check of a link", func() {
	It("tells a used setup link apart from a link that never existed", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		usedSetupToken, _ := p.setUp()
		visitor := p.newBrowser().superadmins()

		used, err := visitor.CheckLink(context.Background(), &superadminv1alpha1.CheckLinkRequest{Token: usedSetupToken})
		Expect(err).NotTo(HaveOccurred())
		Expect(used.GetKind()).To(Equal(superadminv1alpha1.LinkKind_LINK_KIND_SETUP))

		_, err = visitor.CheckLink(context.Background(), &superadminv1alpha1.CheckLinkRequest{Token: randomToken()})
		Expect(outcome(err)).To(Equal(superLinkInvalid))
	})
})

// superToken returns the token of a link that opens the given page of the
// public URL, such as "/reset#".
func (p *process) superToken(link, page string) string {
	token, found := strings.CutPrefix(link, p.origin+page)
	Expect(found).To(BeTrue(), "the link %q does not open %s%s", link, p.origin, page)
	return token
}

// superLink lets a logged-in superadmin create a superadmin link, and returns
// its token.
func (p *process) superLink(by *browser) string {
	res, err := by.superadmins().CreateSuperadminLink(context.Background(), &superadminv1alpha1.CreateSuperadminLinkRequest{})
	Expect(err).NotTo(HaveOccurred())
	return p.superToken(res.GetLink().GetUrl(), "/setup#")
}

// superResetLink lets a logged-in superadmin create a reset link for an
// account, and returns its token.
func (p *process) superResetLink(by *browser, accountID string) string {
	res, err := by.superadmins().CreateResetLink(context.Background(), &superadminv1alpha1.CreateResetLinkRequest{SuperadminId: accountID})
	Expect(err).NotTo(HaveOccurred())
	return p.superToken(res.GetLink().GetUrl(), "/reset#")
}

// superExpire moves the expiry of a link into the past.
func (p *process) superExpire(token string) {
	p.sql(`UPDATE account.link SET expires_at = now() - interval '1 second' WHERE token_hash = $1`, tokenHash(token))
}

// superBegin begins a superadmin link and returns the creation options.
func (b *browser) superBegin(token, name, email string) (string, error) {
	res, err := b.superadmins().BeginSuperadmin(context.Background(), &superadminv1alpha1.BeginSuperadminRequest{
		Token: token, Name: name, Email: email,
	})
	return res.GetCreationOptionsJson(), err
}

func (b *browser) superFinish(token, responseJSON string) error {
	_, err := b.superadmins().FinishSuperadmin(context.Background(), &superadminv1alpha1.FinishSuperadminRequest{
		Token: token, ResponseJson: responseJSON,
	})
	return err
}

// superCheck asks for the kind of a link, as the page does before it shows a form.
func (b *browser) superCheck(token string) (*superadminv1alpha1.CheckLinkResponse, error) {
	return b.superadmins().CheckLink(context.Background(), &superadminv1alpha1.CheckLinkRequest{Token: token})
}

// superJoin finishes a superadmin link as the second person of these tests.
func (b *browser) superJoin(token string) {
	link, err := b.superCheck(token)
	Expect(err).NotTo(HaveOccurred())
	Expect(link.GetKind()).To(Equal(superadminv1alpha1.LinkKind_LINK_KIND_SUPERADMIN))
	Expect(link.GetEmail()).To(BeEmpty())
	options, err := b.superBegin(token, superName, superEmail)
	Expect(err).NotTo(HaveOccurred())
	_, response := b.createPasskey(options)
	Expect(b.superFinish(token, response)).To(Succeed())
}

// superBeginReset begins a reset link and returns the creation options.
func (b *browser) superBeginReset(token string) (string, error) {
	res, err := b.superadmins().BeginReset(context.Background(), &superadminv1alpha1.BeginResetRequest{Token: token})
	return res.GetCreationOptionsJson(), err
}

// superReset finishes a reset link and returns the new passkey.
func (b *browser) superReset(token string) *savedPasskey {
	link, err := b.superCheck(token)
	Expect(err).NotTo(HaveOccurred())
	Expect(link.GetKind()).To(Equal(superadminv1alpha1.LinkKind_LINK_KIND_RESET))
	Expect(link.GetEmail()).NotTo(BeEmpty(), "the page names the account")
	options, err := b.superBeginReset(token)
	Expect(err).NotTo(HaveOccurred())
	passkey, response := b.createPasskey(options)
	_, err = b.superadmins().FinishReset(context.Background(), &superadminv1alpha1.FinishResetRequest{
		Token: token, ResponseJson: response,
	})
	Expect(err).NotTo(HaveOccurred())
	return passkey
}

// superSession returns the session that the browser holds.
func (b *browser) superSession() *authv1alpha1.Session {
	res, err := b.auth().GetSession(context.Background(), &authv1alpha1.GetSessionRequest{})
	Expect(err).NotTo(HaveOccurred())
	return res.GetSession()
}

// superEmails returns the address of every superadmin in the list.
func (b *browser) superEmails() []string {
	res, err := b.superadmins().ListSuperadmins(context.Background(), &superadminv1alpha1.ListSuperadminsRequest{})
	Expect(err).NotTo(HaveOccurred())
	var emails []string
	for _, s := range res.GetSuperadmins() {
		emails = append(emails, s.GetEmail())
	}
	return emails
}
