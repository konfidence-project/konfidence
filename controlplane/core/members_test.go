package core_test

import (
	"context"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The organisations of these tests, each with its first Administrator.
const (
	membersOrgSlug      = "harbour-freight"
	membersAdminEmail   = "ines.duarte@harbour.example"
	membersOtherOrgSlug = "lakeside-bakery"
	membersOtherAdmin   = "tomas.berg@lakeside.example"

	membersPassword = "seven quiet herons over the bay"
)

// The outcomes of a management call that a client tells apart (member spec §6c).
const (
	membersSucceeded         = setupSucceeded
	membersNotFound          = "not_found NOT_FOUND"
	membersUnauthenticated   = "unauthenticated UNAUTHENTICATED"
	membersPermissionDenied  = "permission_denied PERMISSION_DENIED"
	membersInvalidRequest    = "invalid_argument INVALID_REQUEST"
	membersSudoRequired      = "failed_precondition SUDO_REQUIRED"
	membersSelf              = "failed_precondition MEMBER_SELF"
	membersLastAdministrator = "failed_precondition LAST_ADMINISTRATOR"
)

var _ = Describe("the members of an organisation", func() {
	var (
		p          *process
		superadmin *browser
		admin      *member
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, membersOrgSlug, membersAdminEmail)
	})

	It("takes the organisation from a removed member at once, and keeps their other organisation working", func() {
		otherAdmin := p.organisationWithAdministrator(superadmin, membersOtherOrgSlug, membersOtherAdmin)
		person := p.memberWith(admin, "noor.amini@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, "")
		inOther := p.membersJoin(otherAdmin, person, accessv1alpha1.Role_ROLE_DEVELOPER, "")

		Expect(admin.membersRemove(person)).To(Succeed())

		Expect(outcome(person.membersMyAccess())).To(Equal(membersNotFound), "the organisation is gone for the person")
		Expect(inOther.membersMyAccess()).To(Succeed(), "the other organisation still works in the same session")
	})

	It("logs out a removed member who belongs to no other organisation", func() {
		person := p.memberWith(admin, "noor.amini@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, "")

		Expect(admin.membersRemove(person)).To(Succeed())

		_, err := loginSession(person.b)
		Expect(outcome(err)).To(Equal(membersUnauthenticated), "the next call of the person needs a new login")
	})

	It("refuses an Administrator who removes themself", func() {
		Expect(outcome(admin.membersRemove(admin))).To(Equal(membersSelf))

		Expect(admin.membersOrganisationRole()).To(Equal(accessv1alpha1.Role_ROLE_ADMINISTRATOR), "nothing changed")
	})

	It("removes nobody outside sudo mode, and removes the member once the Administrator confirms it's them", func() {
		person := p.memberWith(admin, "noor.amini@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, "")
		p.expireSudo(admin.b)

		Expect(outcome(admin.membersRemove(person))).To(Equal(membersSudoRequired))
		Expect(person.membersMyAccess()).To(Succeed(), "the member stays")

		Expect(admin.b.confirmWithCode(admin)).To(Succeed())
		Expect(admin.membersRemove(person)).To(Succeed())
		_, err := admin.membersGet(person)
		Expect(outcome(err)).To(Equal(membersNotFound), "the member is gone")
	})

	It("lets an Administrator log a member out everywhere without sudo mode", func() {
		otherAdmin := p.organisationWithAdministrator(superadmin, membersOtherOrgSlug, membersOtherAdmin)
		person := p.memberWith(admin, "noor.amini@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, "")
		inOther := p.membersJoin(otherAdmin, person, accessv1alpha1.Role_ROLE_DEVELOPER, "")
		laptop := p.newBrowser()
		Expect(laptop.passwordLogin(person.saved)).To(Succeed())
		onLaptop := &member{b: laptop, saved: person.saved, accountID: person.accountID, organisationID: person.organisationID}
		Expect(onLaptop.membersMyAccess()).To(Succeed(), "the second login works before")
		p.expireSudo(admin.b)

		_, err := admin.b.members().EndMemberSessions(context.Background(), &memberv1alpha1.EndMemberSessionsRequest{
			OrganisationId: admin.organisationID, AccountId: person.accountID,
		})
		Expect(err).NotTo(HaveOccurred())

		Expect(outcome(person.membersMyAccess())).To(Equal(membersUnauthenticated), "logged out of this organisation")
		Expect(outcome(inOther.membersMyAccess())).To(Equal(membersUnauthenticated), "logged out of the other organisation")
		Expect(outcome(onLaptop.membersMyAccess())).To(Equal(membersUnauthenticated), "logged out on the second browser")
	})

	It("finds members by part of their name and by their role, with the total of the matches", func() {
		p.membersNew(admin, "Jonas Weber", "jonas.weber@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, "")
		p.membersNew(admin, "Jonna Lind", "jonna.lind@example.com", accessv1alpha1.Role_ROLE_VIEWER, "")
		p.membersNew(admin, "Mara Costa", "mara.costa@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, "")

		res, err := admin.membersList(`text : "jon" AND role = "developer"`)

		Expect(err).NotTo(HaveOccurred())
		Expect(membersNames(res.GetMembers())).To(Equal([]string{"Jonas Weber"}))
		Expect(res.GetTotalSize()).To(BeEquivalentTo(1))
	})

	It("tells a client with a broken filter that the filter is the cause", func() {
		_, err := admin.membersList(`role > "x"`)

		Expect(outcome(err)).To(Equal(membersInvalidRequest))
		_, bad := errorDetails(err)
		Expect(violatedFields(bad)).To(ConsistOf("filter"))
	})

	It("shows a Developer no member list", func() {
		developer := p.memberWith(admin, "noor.amini@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, "")

		_, err := developer.membersList("")

		Expect(outcome(err)).To(Equal(membersPermissionDenied))
	})

	It("shows nobody outside the organisation its members", func() {
		outsider := p.organisationWithAdministrator(superadmin, membersOtherOrgSlug, membersOtherAdmin)

		_, err := outsider.b.members().ListMembers(context.Background(), &memberv1alpha1.ListMembersRequest{
			OrganisationId: admin.organisationID,
		})

		Expect(outcome(err)).To(Equal(membersNotFound))
	})

	It("shows when a member last logged in, and no time for a member who never did", func() {
		before := time.Now().Add(-time.Minute)
		loggedIn := p.memberWith(admin, "noor.amini@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, "")
		Expect(loggedIn.b.passwordLogin(loggedIn.saved)).To(Succeed())
		never := p.memberWith(admin, "kai.mueller@harbour.example", accessv1alpha1.Role_ROLE_VIEWER, "")
		// A member who joined before the installation recorded logins holds no login time.
		p.sql(`UPDATE account.account SET last_login_at = NULL WHERE lower(email) = lower($1)`, never.saved.email)

		res, err := admin.membersList("")

		Expect(err).NotTo(HaveOccurred())
		byAccount := map[string]*memberv1alpha1.Member{}
		for _, m := range res.GetMembers() {
			byAccount[m.GetAccountId()] = m
		}
		Expect(byAccount).To(HaveKey(loggedIn.accountID))
		Expect(byAccount[loggedIn.accountID].GetLastLoginTime().AsTime()).To(BeTemporally(">", before))
		Expect(byAccount).To(HaveKey(never.accountID))
		Expect(byAccount[never.accountID].GetLastLoginTime()).To(BeNil(), "no login time for a member who never logged in")
	})

	It("shows the sessions of a member with their browser, their address, and their login time", func() {
		const userAgent = "Mozilla/5.0 (X11; Linux x86_64; rv:133.0) Gecko/20100101 Firefox/133.0"
		person, passkey := p.membersNewWithPasskey(admin, "Noor Amini", "noor.amini@example.com", accessv1alpha1.Role_ROLE_DEVELOPER)
		laptop := p.newBrowser()
		laptop.clientHeader(userAgent)
		before := time.Now().Add(-time.Second)

		Expect(laptop.login(passkey)).To(Succeed())

		res, err := admin.membersGet(person)
		Expect(err).NotTo(HaveOccurred())
		Expect(res.GetSessions()).To(ContainElement(SatisfyAll(
			WithTransform((*memberv1alpha1.MemberSession).GetUserAgent, Equal(userAgent)),
			WithTransform((*memberv1alpha1.MemberSession).GetIpAddress, Equal("127.0.0.1")),
			WithTransform(func(s *memberv1alpha1.MemberSession) time.Time { return s.GetLoginTime().AsTime() },
				BeTemporally("~", before, time.Minute)),
		)), "the session of the laptop shows its browser, address, and login time")
	})
})

// The last Administrator can only be removed by another Administrator, so the
// case needs two removals that cross each other.
var _ = Describe("the removal of the last Administrator", func() {
	It("keeps the last Administrator when two Administrators remove each other at the same time", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{databaseURL: slowCommitDatabase()})
		superadmin := p.newBrowser()
		superadmin.setUp()
		first := p.organisationWithAdministrator(superadmin, membersOrgSlug, membersAdminEmail)
		second := p.memberWith(first, "kai.mueller@harbour.example", accessv1alpha1.Role_ROLE_ADMINISTRATOR, "")

		release := p.holdCommits()
		removedSecond := make(chan string, 1)
		go func() {
			defer GinkgoRecover()
			removedSecond <- outcome(first.membersRemove(second))
		}()
		Eventually(p.heldCommits, 5*time.Second, 20*time.Millisecond).Should(Equal(1), "the first removal waits for its commit")
		removedFirst := make(chan string, 1)
		go func() {
			defer GinkgoRecover()
			removedFirst <- outcome(second.membersRemove(first))
		}()
		Eventually(p.waitingOnLocks, 5*time.Second, 20*time.Millisecond).Should(BeNumerically(">=", 1),
			"the second removal waits for the organisation")
		release()

		Expect(<-removedSecond).To(Equal(membersSucceeded))
		Expect(<-removedFirst).To(Equal(membersLastAdministrator), "the organisation keeps one Administrator")
		Expect(first.membersOrganisationRole()).To(Equal(accessv1alpha1.Role_ROLE_ADMINISTRATOR), "the last Administrator stays")
	})
})

// membersRemove removes a member from the organisation of the Administrator.
func (m *member) membersRemove(person *member) error {
	_, err := m.b.members().RemoveMember(context.Background(), &memberv1alpha1.RemoveMemberRequest{
		OrganisationId: m.organisationID, AccountId: person.accountID,
	})
	return err
}

func (m *member) membersGet(person *member) (*memberv1alpha1.GetMemberResponse, error) {
	return m.b.members().GetMember(context.Background(), &memberv1alpha1.GetMemberRequest{
		OrganisationId: m.organisationID, AccountId: person.accountID,
	})
}

func (m *member) membersList(filter string) (*memberv1alpha1.ListMembersResponse, error) {
	return m.b.members().ListMembers(context.Background(), &memberv1alpha1.ListMembersRequest{
		OrganisationId: m.organisationID, Filter: filter,
	})
}

// membersMyAccess asks the core what the member may do in their organisation.
// It fails as every call into that organisation fails.
func (m *member) membersMyAccess() error {
	_, err := m.b.roles().GetMyAccess(context.Background(), &accessv1alpha1.GetMyAccessRequest{
		OrganisationId: m.organisationID,
	})
	return err
}

// membersOrganisationRole is the role of the member on their organisation.
func (m *member) membersOrganisationRole() accessv1alpha1.Role {
	res, err := m.b.roles().GetMyAccess(context.Background(), &accessv1alpha1.GetMyAccessRequest{
		OrganisationId: m.organisationID,
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetOrganisationRole()
}

// membersInvite invites an address with a role to the organisation of the
// inviter, or to one of its projects.
func (m *member) membersInvite(email string, role accessv1alpha1.Role, projectID string) (*memberv1alpha1.CreateInviteResponse, error) {
	return m.b.members().CreateInvite(context.Background(), &memberv1alpha1.CreateInviteRequest{
		OrganisationId: m.organisationID, Email: email, Role: role, ProjectId: projectID,
	})
}

// membersInviteToken invites an address that holds no membership, and returns
// the token of the invite link.
func (p *process) membersInviteToken(by *member, email string, role accessv1alpha1.Role, projectID string) string {
	res, err := by.membersInvite(email, role, projectID)
	Expect(err).NotTo(HaveOccurred())
	Expect(res.GetInviteLink()).NotTo(BeNil(), "an address without a membership gets an invite link")
	return p.superToken(res.GetInviteLink().GetUrl(), "/invite#")
}

// membersJoin lets a person who is a member elsewhere accept an invite to the
// organisation of by. It returns the person as a member of that organisation,
// in the same browser.
func (p *process) membersJoin(by, person *member, role accessv1alpha1.Role, projectID string) *member {
	token := p.membersInviteToken(by, person.saved.email, role, projectID)
	_, err := person.b.inviteJoin(token)
	Expect(err).NotTo(HaveOccurred())
	return &member{b: person.b, saved: person.saved, accountID: person.accountID, organisationID: by.organisationID}
}

// membersNew invites a new person by name, and lets them join with a password
// in a browser of their own.
func (p *process) membersNew(by *member, name, email string, role accessv1alpha1.Role, projectID string) *member {
	token := p.membersInviteToken(by, email, role, projectID)
	b := p.newBrowser()
	saved := b.joinWithPassword(token, name, membersPassword)
	return &member{b: b, saved: saved, accountID: resetAccountOf(b), organisationID: by.organisationID}
}

// membersNewWithPasskey invites a new person to the organisation, and lets
// them join with a passkey that they keep for later logins.
func (p *process) membersNewWithPasskey(by *member, name, email string, role accessv1alpha1.Role) (*member, *savedPasskey) {
	token := p.membersInviteToken(by, email, role, "")
	b := p.newBrowser()
	passkey := b.joinWithPasskey(token, name)
	return &member{b: b, accountID: resetAccountOf(b), organisationID: by.organisationID}, passkey
}

func membersNames(members []*memberv1alpha1.Member) []string {
	names := []string{}
	for _, m := range members {
		names = append(names, m.GetName())
	}
	return names
}

// membersOtherCase writes an address in another letter case, as a person types it.
func membersOtherCase(email string) string {
	local, domain, _ := strings.Cut(email, "@")
	return strings.ToUpper(local[:1]) + local[1:] + "@" + strings.ToUpper(domain)
}
