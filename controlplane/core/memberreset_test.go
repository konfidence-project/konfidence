package core_test

import (
	"context"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The organisation and the administrator whose login these tests reset.
const (
	resetOrgName   = "Northwind Logistics"
	resetOrgSlug   = "northwind-logistics"
	resetAdminName = "Priya Raman"
	resetAdmin     = "priya.raman@northwind.example"

	resetOldPassword = "tide pools at dawn, 2026"
	resetNewPassword = "lanterns over the harbour, 7"
)

// The outcomes of a call that a client tells apart (member spec §6, access spec §4).
const (
	resetLinkInvalid      = "failed_precondition MEMBER_LINK_INVALID"
	resetNotFound         = "not_found NOT_FOUND"
	resetUnauthenticated  = "unauthenticated UNAUTHENTICATED"
	resetPermissionDenied = "permission_denied PERMISSION_DENIED"
)

var _ = Describe("the reset of the login of an administrator", func() {
	var (
		p            *process
		superadmin   *browser
		organisation *organisationv1alpha1.Organisation
		inviteToken  string
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
		organisation, inviteToken = p.inviteTo(superadmin, resetOrgName, resetOrgSlug, resetAdmin)
	})

	It("ends the session, the password, the authenticator app, and the recovery codes of an administrator, and lets the new login in", func() {
		admin := p.newBrowser()
		old := admin.joinWithPassword(inviteToken, resetAdminName, resetOldPassword)
		account := resetAdministratorOf(superadmin, resetOrgSlug)

		newDevice := p.newBrowser()
		renewed := newDevice.joinWithPassword(p.resetLinkFor(superadmin, organisation.GetId(), account), resetAdminName, resetNewPassword)

		Expect(resetAccountOf(newDevice)).To(Equal(account), "the reset keeps the account and logs it in")
		Expect(resetSessionOutcome(admin)).To(Equal(resetUnauthenticated), "the session before the reset ends")
		Expect(p.newBrowser().passwordLogin(old)).NotTo(Succeed(), "the old password logs nobody in")
		oldApp := &savedPassword{email: renewed.email, password: renewed.password, key: old.key}
		Expect(p.newBrowser().passwordLogin(oldApp)).NotTo(Succeed(), "the old authenticator app logs nobody in")
		oldCodes := &savedPassword{email: renewed.email, password: renewed.password, key: renewed.key, recoveryCodes: old.recoveryCodes}
		Expect(p.newBrowser().useRecoveryCode(oldCodes, old.recoveryCodes[0])).NotTo(Succeed(), "an old recovery code logs nobody in")

		later := p.newBrowser()
		Expect(later.passwordLogin(renewed)).To(Succeed(), "the new password and authenticator app log in")
		Expect(resetAccountOf(later)).To(Equal(account))
	})

	It("ends the passkey of an administrator who joined with a passkey", func() {
		admin := p.newBrowser()
		passkey := admin.joinWithPasskey(inviteToken, resetAdminName)
		account := resetAdministratorOf(superadmin, resetOrgSlug)

		p.newBrowser().joinWithPassword(p.resetLinkFor(superadmin, organisation.GetId(), account), resetAdminName, resetNewPassword)

		Expect(resetSessionOutcome(admin)).To(Equal(resetUnauthenticated), "the session before the reset ends")
		Expect(p.newBrowser().login(passkey)).NotTo(Succeed(), "the old passkey logs nobody in")
	})

	It("keeps the login of an administrator while a reset is begun and never finished", func() {
		admin := p.newBrowser()
		old := admin.joinWithPassword(inviteToken, resetAdminName, resetOldPassword)
		account := resetAdministratorOf(superadmin, resetOrgSlug)
		resetToken := p.resetLinkFor(superadmin, organisation.GetId(), account)

		visitor := p.newBrowser().members()
		_, err := visitor.BeginPassword(context.Background(), &memberv1alpha1.BeginPasswordRequest{
			Token: resetToken, Password: resetNewPassword,
		})
		Expect(err).NotTo(HaveOccurred())
		_, err = visitor.BeginPasskey(context.Background(), &memberv1alpha1.BeginPasskeyRequest{Token: resetToken})
		Expect(err).NotTo(HaveOccurred())

		Expect(resetAccountOf(admin)).To(Equal(account), "the session before the reset still works")
		later := p.newBrowser()
		Expect(later.passwordLogin(old)).To(Succeed(), "the old password and authenticator app still log in")
		Expect(resetAccountOf(later)).To(Equal(account))
	})

	It("opens no page for a member with the reset link of a superadmin", func() {
		superToken := p.superResetLink(superadmin, superadmin.superSession().GetAccountId())
		visitor := p.newBrowser().members()

		_, err := visitor.CheckLink(context.Background(), &memberv1alpha1.CheckLinkRequest{Token: superToken})
		Expect(outcome(err)).To(Equal(resetLinkInvalid))

		_, err = visitor.BeginPassword(context.Background(), &memberv1alpha1.BeginPasswordRequest{
			Token: superToken, Password: resetNewPassword,
		})
		Expect(outcome(err)).To(Equal(resetLinkInvalid), "a superadmin gets no password")
		Expect(p.count(`SELECT count(*) FROM account.password_setup`)).To(BeZero())
	})

	It("creates a reset link only for an administrator of the organisation", func() {
		p.newBrowser().joinWithPasskey(inviteToken, resetAdminName)
		_, otherInvite := p.inviteTo(superadmin, "Contoso Freight", "contoso-freight", "kofi.mensah@contoso.example")
		p.newBrowser().joinWithPasskey(otherInvite, "Kofi Mensah")
		otherAdministrator := resetAdministratorOf(superadmin, "contoso-freight")

		for _, account := range []string{otherAdministrator, superadmin.superSession().GetAccountId()} {
			_, err := superadmin.resetCreateLink(organisation.GetId(), account)
			Expect(outcome(err)).To(Equal(resetNotFound), "the account %s does not administrate %s", account, resetOrgName)
		}

		Expect(p.count(`SELECT count(*) FROM account.link WHERE kind = 'member_reset'`)).To(BeZero())
	})

	It("creates no reset link for a person who is not logged in, nor for a member", func() {
		admin := p.newBrowser()
		admin.joinWithPasskey(inviteToken, resetAdminName)
		account := resetAdministratorOf(superadmin, resetOrgSlug)

		_, err := p.newBrowser().resetCreateLink(organisation.GetId(), account)
		Expect(outcome(err)).To(Equal(resetUnauthenticated))
		_, err = admin.resetCreateLink(organisation.GetId(), account)
		Expect(outcome(err)).To(Equal(resetPermissionDenied), "an administrator cannot reset their own login")

		Expect(p.count(`SELECT count(*) FROM account.link WHERE kind = 'member_reset'`)).To(BeZero())
	})

	It("names no person and no secret in the log when an administrator joins and resets the login", func() {
		old := p.newBrowser().joinWithPassword(inviteToken, resetAdminName, resetOldPassword)
		account := resetAdministratorOf(superadmin, resetOrgSlug)
		resetToken := p.resetLinkFor(superadmin, organisation.GetId(), account)
		renewed := p.newBrowser().joinWithPassword(resetToken, resetAdminName, resetNewPassword)

		logs := p.logs.String()
		Expect(linesWith(logs, `msg="invite accepted"`)).To(ConsistOf(SatisfyAll(
			ContainSubstring("account_id="+account),
			ContainSubstring("organisation_id="+organisation.GetId()),
		)), "the log tells the operator who joined which organisation")
		Expect(linesWith(logs, `msg="member reset link created"`)).To(ConsistOf(SatisfyAll(
			ContainSubstring("account_id="+account),
			ContainSubstring("organisation_id="+organisation.GetId()),
			ContainSubstring("by_account_id="+superadmin.superSession().GetAccountId()),
		)), "the log tells the operator which superadmin created the reset link")
		Expect(linesWith(logs, `msg="member reset finished"`)).To(ConsistOf(
			ContainSubstring("account_id="+account),
		), "the log tells the operator whose login was reset")

		secrets := []string{
			resetAdminName, resetAdmin, resetOrgName, resetOrgSlug,
			inviteToken, resetToken, resetOldPassword, resetNewPassword, old.key, renewed.key,
		}
		secrets = append(secrets, old.recoveryCodes...)
		secrets = append(secrets, renewed.recoveryCodes...)
		for _, secret := range secrets {
			Expect(logs).NotTo(ContainSubstring(secret))
		}
	})
})

// resetAdministratorOf returns the account of the active administrator of an
// organisation, as the superadmin sees it.
func resetAdministratorOf(superadmin *browser, slug string) string {
	administrator := orgOnlyAdministrator(superadmin.orgBySlug(slug))
	Expect(administrator.GetState()).To(Equal(organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_ACTIVE))
	Expect(administrator.GetAccountId()).NotTo(BeEmpty())
	return administrator.GetAccountId()
}

// resetCreateLink asks for a member reset link for an account of an organisation.
func (b *browser) resetCreateLink(organisationID, accountID string) (*memberv1alpha1.CreateResetLinkResponse, error) {
	return b.members().CreateResetLink(context.Background(), &memberv1alpha1.CreateResetLinkRequest{
		OrganisationId: organisationID, AccountId: accountID,
	})
}

// resetLinkFor lets a superadmin create a member reset link, and returns its
// token. The link opens the reset page of the installation.
func (p *process) resetLinkFor(superadmin *browser, organisationID, accountID string) string {
	res, err := superadmin.resetCreateLink(organisationID, accountID)
	Expect(err).NotTo(HaveOccurred())
	Expect(res.GetLink().GetEmail()).To(Equal(resetAdmin), "the superadmin learns whom to send the link to")
	return p.superToken(res.GetLink().GetUrl(), "/reset#")
}

// resetAccountOf returns the account that the session of the browser belongs to.
func resetAccountOf(b *browser) string {
	res, err := b.auth().GetSession(context.Background(), &authv1alpha1.GetSessionRequest{})
	Expect(err).NotTo(HaveOccurred())
	return res.GetSession().GetAccountId()
}

// resetSessionOutcome is what the browser sees when it asks for its session.
func resetSessionOutcome(b *browser) string {
	_, err := b.auth().GetSession(context.Background(), &authv1alpha1.GetSessionRequest{})
	return outcome(err)
}
