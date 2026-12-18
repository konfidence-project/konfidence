package core_test

import (
	"context"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The invited administrator of most of these tests, with the address of orgAdminEmail.
const (
	inviteName     = "Lin Chen"
	invitePassword = "correct horse battery staple"
)

// A second person, administrator of a second organisation.
const (
	inviteOtherName     = "Omar Haddad"
	inviteOtherEmail    = "omar.haddad@umbra.example"
	inviteOtherPassword = "twelve tiny turtles tango at dawn"
	inviteOtherOrgName  = "Umbra Foods"
	inviteOtherOrgSlug  = "umbra-foods"
)

// The outcomes of a member call that a client tells apart (member spec §6).
const (
	inviteSucceeded       = setupSucceeded
	inviteLinkInvalid     = "failed_precondition MEMBER_LINK_INVALID"
	inviteCodeInvalid     = "failed_precondition AUTHENTICATOR_CODE_INVALID"
	inviteAccountExists   = "failed_precondition MEMBER_ACCOUNT_EXISTS"
	inviteAccountMismatch = "failed_precondition MEMBER_ACCOUNT_MISMATCH"
)

var _ = Describe("the invite of an administrator", func() {
	var (
		p          *process
		superadmin *browser
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
	})

	It("lets an invited person join with a password and an authenticator app, and shows them as active", func() {
		organisation, token := p.inviteTo(superadmin, orgName, orgSlug, orgAdminEmail)
		b := p.newBrowser()

		saved := b.joinWithPassword(token, inviteName, invitePassword)

		Expect(saved.recoveryCodes).To(HaveLen(10), "the person saves 10 recovery codes")
		session, err := loginSession(b)
		Expect(err).NotTo(HaveOccurred(), "the person is logged in after joining")
		Expect(session.GetAccountKind()).To(Equal(authv1alpha1.AccountKind_ACCOUNT_KIND_MEMBER))
		Expect(session.GetName()).To(Equal(inviteName))
		Expect(session.GetEmail()).To(Equal(orgAdminEmail))
		Expect(b.inviteMyOrganisations()).To(ConsistOf(inviteMatchesOrganisation(organisation)))
		Expect(orgOnlyAdministrator(superadmin.orgBySlug(orgSlug)).GetState()).To(
			Equal(organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_ACTIVE),
			"the superadmin sees the administrator as active")
	})

	It("lets an invited person join with a passkey", func() {
		organisation, token := p.inviteTo(superadmin, orgName, orgSlug, orgAdminEmail)
		b := p.newBrowser()

		b.joinWithPasskey(token, inviteName)

		session, err := loginSession(b)
		Expect(err).NotTo(HaveOccurred(), "the person is logged in after joining")
		Expect(session.GetAccountKind()).To(Equal(authv1alpha1.AccountKind_ACCOUNT_KIND_MEMBER))
		Expect(session.GetName()).To(Equal(inviteName))
		Expect(session.GetEmail()).To(Equal(orgAdminEmail))
		Expect(b.inviteMyOrganisations()).To(ConsistOf(inviteMatchesOrganisation(organisation)))
	})

	It("creates nothing for a person who chose a password but never added the authenticator app", func() {
		_, token := p.inviteTo(superadmin, orgName, orgSlug, orgAdminEmail)
		b := p.newBrowser()

		res, err := b.inviteBeginPassword(token, inviteName, invitePassword)
		Expect(err).NotTo(HaveOccurred())
		Expect(res.GetKey()).To(HaveLen(32), "the page shows the key for the authenticator app")

		_, err = loginSession(b)
		Expect(outcome(err)).To(Equal(loginRequired), "nobody is logged in")
		Expect(p.inviteMembers()).To(BeZero(), "no account exists")
		Expect(orgOnlyAdministrator(superadmin.orgBySlug(orgSlug)).GetState()).To(
			Equal(organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_INVITED))
		p.newBrowser().joinWithPasskey(token, inviteName)
		Expect(p.inviteMembers()).To(Equal(1), "the invite still works")
	})

	It("lets a person who mistyped the code of the authenticator app try again with the same key", func() {
		organisation, token := p.inviteTo(superadmin, orgName, orgSlug, orgAdminEmail)
		b := p.newBrowser()
		begun, err := b.inviteBeginPassword(token, inviteName, invitePassword)
		Expect(err).NotTo(HaveOccurred())

		_, err = b.inviteFinishPassword(token, inviteWrongCode(begun.GetKey()))

		Expect(outcome(err)).To(Equal(inviteCodeInvalid))
		Expect(p.inviteMembers()).To(BeZero(), "a wrong code creates no account")

		finished, err := b.inviteFinishPassword(token, testCode(begun.GetKey(), inviteStep()))

		Expect(err).NotTo(HaveOccurred(), "the key on the page still works")
		Expect(finished.GetRecoveryCodes()).To(HaveLen(10))
		_, err = loginSession(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(b.inviteMyOrganisations()).To(ConsistOf(inviteMatchesOrganisation(organisation)))
	})

	It("lets an invite create one account when a person finishes it twice at the same time", func() {
		_, token := p.inviteTo(superadmin, orgName, orgSlug, orgAdminEmail)
		first, second := p.newBrowser(), p.newBrowser()
		begun, err := first.inviteBeginPassword(token, inviteName, invitePassword)
		Expect(err).NotTo(HaveOccurred())
		code := testCode(begun.GetKey(), inviteStep())

		outcomes := make(chan string, 2)
		for _, b := range []*browser{first, second} {
			go func() {
				defer GinkgoRecover()
				_, err := b.inviteFinishPassword(token, code)
				outcomes <- outcome(err)
			}()
		}

		Expect([]string{<-outcomes, <-outcomes}).To(ConsistOf(inviteSucceeded, inviteLinkInvalid))
		Expect(p.inviteMembers()).To(Equal(1), "one account exists")
		var loggedIn int
		for _, b := range []*browser{first, second} {
			if _, err := loginSession(b); err == nil {
				loggedIn++
			}
		}
		Expect(loggedIn).To(Equal(1), "only the browser that won is logged in")
	})

	DescribeTable("opens no step of joining with an invite that no longer works",
		func(end func(organisation *organisationv1alpha1.Organisation)) {
			// An existing member holds the address of one invite, so the
			// joining with a login is open to them.
			_, umbraToken := p.inviteTo(superadmin, inviteOtherOrgName, inviteOtherOrgSlug, orgAdminEmail)
			member := p.newBrowser()
			member.joinWithPassword(umbraToken, inviteName, invitePassword)
			acme, joinToken := p.inviteTo(superadmin, orgName, orgSlug, orgAdminEmail)

			// A new person began both ways to join while the invite worked.
			nordwind, newToken := p.inviteTo(superadmin, "Nordwind Energy", "nordwind-energy", inviteOtherEmail)
			person := p.newBrowser()
			options, err := person.inviteBeginPasskey(newToken, inviteOtherName)
			Expect(err).NotTo(HaveOccurred())
			_, responseJSON := person.createPasskey(options)
			begun, err := person.inviteBeginPassword(newToken, inviteOtherName, inviteOtherPassword)
			Expect(err).NotTo(HaveOccurred())

			end(acme)
			end(nordwind)

			for _, token := range []string{joinToken, newToken} {
				_, err := person.inviteCheck(token)
				Expect(outcome(err)).To(Equal(inviteLinkInvalid), "the page shows a dead invite")
			}
			_, err = person.inviteBeginPasskey(newToken, inviteOtherName)
			Expect(outcome(err)).To(Equal(inviteLinkInvalid), "no new passkey")
			Expect(person.inviteFinishPasskey(newToken, responseJSON)).To(
				WithTransform(outcome, Equal(inviteLinkInvalid)), "no passkey begun earlier")
			_, err = person.inviteBeginPassword(newToken, inviteOtherName, inviteOtherPassword)
			Expect(outcome(err)).To(Equal(inviteLinkInvalid), "no new password")
			_, err = person.inviteFinishPassword(newToken, testCode(begun.GetKey(), inviteStep()))
			Expect(outcome(err)).To(Equal(inviteLinkInvalid), "no password begun earlier")
			_, err = member.inviteJoin(joinToken)
			Expect(outcome(err)).To(Equal(inviteLinkInvalid), "no joining with a login")

			Expect(p.inviteMembers()).To(Equal(1), "only the earlier member exists")
			Expect(inviteSlugs(member.inviteMyOrganisations())).To(Equal([]string{inviteOtherOrgSlug}))
		},
		Entry("an invite past its expiry", func(*organisationv1alpha1.Organisation) {
			p.sql(`UPDATE account.link SET expires_at = now() - interval '1 second' WHERE kind = 'invite'`)
		}),
		Entry("an invite that a new link replaced", func(organisation *organisationv1alpha1.Organisation) {
			superadmin.orgNewInviteLink(organisation)
		}),
	)

	It("lets a person with an account join a second organisation after logging in", func() {
		_, umbraToken := p.inviteTo(superadmin, inviteOtherOrgName, inviteOtherOrgSlug, orgAdminEmail)
		saved := p.newBrowser().joinWithPassword(umbraToken, inviteName, invitePassword)
		acme, acmeToken := p.inviteTo(superadmin, orgName, orgSlug, orgAdminEmail)
		b := p.newBrowser()

		checked, err := b.inviteCheck(acmeToken)
		Expect(err).NotTo(HaveOccurred())
		Expect(checked.GetAccountExists()).To(BeTrue(), "the page asks the person to log in")
		Expect(checked.GetOrganisationName()).To(Equal(orgName))
		Expect(b.passwordLogin(saved)).To(Succeed())

		joined, err := b.inviteJoin(acmeToken)

		Expect(err).NotTo(HaveOccurred())
		Expect(joined.GetOrganisation()).To(inviteMatchesOrganisation(acme))
		Expect(inviteSlugs(b.inviteMyOrganisations())).To(Equal([]string{orgSlug, inviteOtherOrgSlug}),
			"both organisations, ordered by name")
		Expect(p.inviteMembers()).To(Equal(1), "the person keeps one account")
	})

	It("refuses to create a second account for the address of a member, and keeps their login", func() {
		_, umbraToken := p.inviteTo(superadmin, inviteOtherOrgName, inviteOtherOrgSlug, orgAdminEmail)
		saved := p.newBrowser().joinWithPassword(umbraToken, inviteName, invitePassword)
		_, acmeToken := p.inviteTo(superadmin, orgName, orgSlug, orgAdminEmail)
		stranger := p.newBrowser()

		_, err := stranger.inviteBeginPassword(acmeToken, "Mallory Moss", "a password that takes the account over")
		Expect(outcome(err)).To(Equal(inviteAccountExists), "no new password")
		_, err = stranger.inviteBeginPasskey(acmeToken, "Mallory Moss")
		Expect(outcome(err)).To(Equal(inviteAccountExists), "no new passkey")

		b := p.newBrowser()
		Expect(b.passwordLogin(saved)).To(Succeed(), "the old password and authenticator app still work")
		session, err := loginSession(b)
		Expect(err).NotTo(HaveOccurred())
		Expect(session.GetName()).To(Equal(inviteName))
		Expect(inviteSlugs(b.inviteMyOrganisations())).To(Equal([]string{inviteOtherOrgSlug}))
		Expect(p.inviteMembers()).To(Equal(1))
	})

	It("lets nobody but the invited person join with an invite", func() {
		_, umbraToken := p.inviteTo(superadmin, inviteOtherOrgName, inviteOtherOrgSlug, inviteOtherEmail)
		other := p.newBrowser()
		other.joinWithPassword(umbraToken, inviteOtherName, inviteOtherPassword)
		acme, acmeToken := p.inviteTo(superadmin, orgName, orgSlug, orgAdminEmail)

		_, err := other.inviteJoin(acmeToken)
		Expect(outcome(err)).To(Equal(inviteAccountMismatch), "not a member with another address")
		_, err = superadmin.inviteJoin(acmeToken)
		Expect(outcome(err)).To(Equal(inviteAccountMismatch), "not a superadmin")

		Expect(inviteSlugs(other.inviteMyOrganisations())).To(Equal([]string{inviteOtherOrgSlug}))
		Expect(orgOnlyAdministrator(superadmin.orgBySlug(orgSlug)).GetState()).To(
			Equal(organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_INVITED))
		invited := p.newBrowser()
		invited.joinWithPasskey(acmeToken, inviteName)
		Expect(invited.inviteMyOrganisations()).To(ConsistOf(inviteMatchesOrganisation(acme)),
			"the invite still works for the invited person")
	})

	It("shows a member only the organisations they belong to", func() {
		acme, acmeToken := p.inviteTo(superadmin, orgName, orgSlug, orgAdminEmail)
		lin := p.newBrowser()
		lin.joinWithPassword(acmeToken, inviteName, invitePassword)
		umbra, umbraToken := p.inviteTo(superadmin, inviteOtherOrgName, inviteOtherOrgSlug, inviteOtherEmail)
		omar := p.newBrowser()
		omar.joinWithPasskey(umbraToken, inviteOtherName)

		Expect(lin.inviteMyOrganisations()).To(ConsistOf(inviteMatchesOrganisation(acme)))
		Expect(omar.inviteMyOrganisations()).To(ConsistOf(inviteMatchesOrganisation(umbra)))
	})

	It("keeps no password, authenticator key, recovery code, or invite link readable in a copy of the database", func() {
		_, token := p.inviteTo(superadmin, orgName, orgSlug, orgAdminEmail)
		saved := p.newBrowser().joinWithPassword(token, inviteName, invitePassword)

		database := p.inviteDatabaseText()

		Expect(database).To(ContainSubstring(strings.ToLower(orgAdminEmail)), "the copy holds the rows of the member")
		for what, secret := range inviteSecretsOf(saved, token) {
			Expect(database).NotTo(ContainSubstring(secret), "the copy holds the %s", what)
		}
	})
})

var _ = Describe("the invite of a Developer to a project", func() {
	It("lets an invited Developer of a project join with that role only", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin := p.organisationWithAdministrator(superadmin, membersOrgSlug, membersAdminEmail)
		payments := admin.b.createProject(admin.organisationID, "Payments")
		admin.b.createProject(admin.organisationID, "Billing")
		token := p.membersInviteToken(admin, inviteOtherEmail, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())

		developer := p.newBrowser()
		developer.joinWithPassword(token, inviteOtherName, inviteOtherPassword)

		Expect(invitesProjectNames(developer, admin.organisationID)).To(Equal([]string{"Payments"}),
			"the Developer sees only the project of the invite")
		access, err := developer.roles().GetMyAccess(context.Background(), &accessv1alpha1.GetMyAccessRequest{
			OrganisationId: admin.organisationID, ProjectId: payments.GetId(),
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(access.GetOrganisationRole()).To(Equal(accessv1alpha1.Role_ROLE_UNSPECIFIED), "no role on the organisation")
		Expect(access.GetProjectRole()).To(Equal(accessv1alpha1.Role_ROLE_DEVELOPER))
	})
})

// inviteMatchesOrganisation matches the entry of an organisation in the list
// of a member.
func inviteMatchesOrganisation(o *organisationv1alpha1.Organisation) OmegaMatcher {
	return And(
		WithTransform((*memberv1alpha1.MyOrganisation).GetId, Equal(o.GetId())),
		WithTransform((*memberv1alpha1.MyOrganisation).GetName, Equal(o.GetName())),
		WithTransform((*memberv1alpha1.MyOrganisation).GetSlug, Equal(o.GetSlug())),
	)
}

func inviteSlugs(organisations []*memberv1alpha1.MyOrganisation) []string {
	slugs := []string{}
	for _, o := range organisations {
		slugs = append(slugs, o.GetSlug())
	}
	return slugs
}

// inviteStep is the time step of RFC 6238 that an authenticator app shows now.
func inviteStep() int64 {
	return time.Now().Unix() / 30
}

// inviteWrongCode is a code of 6 digits that the authenticator app of key
// shows in no step around now.
func inviteWrongCode(key string) string {
	now := inviteStep()
	valid := map[string]bool{}
	for step := now - 2; step <= now+2; step++ {
		valid[testCode(key, step)] = true
	}
	for n := 0; ; n++ {
		code := fmt.Sprintf("%06d", n)
		if !valid[code] {
			return code
		}
	}
}

func (b *browser) inviteCheck(token string) (*memberv1alpha1.CheckLinkResponse, error) {
	return b.members().CheckLink(context.Background(), &memberv1alpha1.CheckLinkRequest{Token: token})
}

// inviteBeginPasskey asks for the creation options of a passkey.
func (b *browser) inviteBeginPasskey(token, name string) (string, error) {
	res, err := b.members().BeginPasskey(context.Background(), &memberv1alpha1.BeginPasskeyRequest{
		Token: token, Name: name,
	})
	return res.GetCreationOptionsJson(), err
}

func (b *browser) inviteFinishPasskey(token, responseJSON string) error {
	_, err := b.members().FinishPasskey(context.Background(), &memberv1alpha1.FinishPasskeyRequest{
		Token: token, ResponseJson: responseJSON,
	})
	return err
}

func (b *browser) inviteBeginPassword(token, name, password string) (*memberv1alpha1.BeginPasswordResponse, error) {
	return b.members().BeginPassword(context.Background(), &memberv1alpha1.BeginPasswordRequest{
		Token: token, Name: name, Password: password,
	})
}

func (b *browser) inviteFinishPassword(token, code string) (*memberv1alpha1.FinishPasswordResponse, error) {
	return b.members().FinishPassword(context.Background(), &memberv1alpha1.FinishPasswordRequest{
		Token: token, Code: code,
	})
}

func (b *browser) inviteJoin(token string) (*memberv1alpha1.JoinOrganisationResponse, error) {
	return b.members().JoinOrganisation(context.Background(), &memberv1alpha1.JoinOrganisationRequest{Token: token})
}

// inviteMyOrganisations lists the organisations of the person logged in.
func (b *browser) inviteMyOrganisations() []*memberv1alpha1.MyOrganisation {
	res, err := b.members().ListMyOrganisations(context.Background(), &memberv1alpha1.ListMyOrganisationsRequest{})
	Expect(err).NotTo(HaveOccurred())
	return res.GetOrganisations()
}

// inviteMembers counts the accounts of members in the database.
func (p *process) inviteMembers() int {
	return p.count(`SELECT count(*) FROM account.account WHERE kind = 'member'`)
}

// inviteDatabaseText returns every row of every table as PostgreSQL prints it,
// in lowercase. bytea columns appear as hex.
func (p *process) inviteDatabaseText() string {
	ctx := context.Background()
	conn := p.dbConn(ctx)
	rows, err := conn.Query(ctx, `SELECT format('%I.%I', schemaname, tablename) FROM pg_tables
		WHERE schemaname NOT IN ('pg_catalog', 'information_schema')`)
	Expect(err).NotTo(HaveOccurred())
	var tables []string
	for rows.Next() {
		var table string
		Expect(rows.Scan(&table)).To(Succeed())
		tables = append(tables, table)
	}
	Expect(rows.Err()).NotTo(HaveOccurred())
	Expect(tables).To(ContainElement("account.account"))

	var all strings.Builder
	for _, table := range tables {
		var text *string
		Expect(conn.QueryRow(ctx, `SELECT string_agg(t::text, E'\n') FROM `+table+` t`).Scan(&text)).To(Succeed())
		if text != nil {
			all.WriteString(*text)
			all.WriteString("\n")
		}
	}
	return strings.ToLower(all.String())
}

// inviteSecretsOf names every form in which a login secret of the person, or
// the token of the invite, would show in a copy of the database, in lowercase.
func inviteSecretsOf(saved *savedPassword, token string) map[string]string {
	secret, err := base32.StdEncoding.WithPadding(base32.NoPadding).DecodeString(saved.key)
	Expect(err).NotTo(HaveOccurred())
	rawToken, err := base64.RawURLEncoding.DecodeString(token)
	Expect(err).NotTo(HaveOccurred())

	secrets := map[string]string{
		"password":                        strings.ToLower(saved.password),
		"authenticator key":               strings.ToLower(saved.key),
		"authenticator secret":            hex.EncodeToString(secret),
		"token of the invite":             strings.ToLower(token),
		"token of the invite as raw data": hex.EncodeToString(rawToken),
	}
	Expect(saved.recoveryCodes).To(HaveLen(10))
	for i, code := range saved.recoveryCodes {
		secrets[fmt.Sprintf("recovery code %d", i+1)] = strings.ToLower(code)
		secrets[fmt.Sprintf("recovery code %d without its hyphen", i+1)] = strings.ToLower(strings.ReplaceAll(code, "-", ""))
	}
	return secrets
}
