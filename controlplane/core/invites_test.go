package core_test

import (
	"context"
	"strings"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The outcomes of an invite that a client tells apart (member spec §6c).
const (
	invitesAlreadyMember          = "already_exists MEMBER_ALREADY_MEMBER"
	invitesNotAllowed             = "permission_denied INVITE_NOT_ALLOWED"
	invitesAdministratorOnProject = "invalid_argument ADMINISTRATOR_ON_PROJECT"
)

var _ = Describe("the invites of an organisation", func() {
	var (
		p          *process
		superadmin *browser
		admin      *member
		payments   *projectv1alpha1.Project
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, membersOrgSlug, membersAdminEmail)
		payments = admin.b.createProject(admin.organisationID, "Payments")
	})

	It("binds an existing member to a project at once, without a link", func() {
		billing := admin.b.createProject(admin.organisationID, "Billing")
		person := p.memberWith(admin, "noor.amini@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, billing.GetId())

		res, err := admin.membersInvite(person.saved.email, accessv1alpha1.Role_ROLE_VIEWER, payments.GetId())

		Expect(err).NotTo(HaveOccurred())
		Expect(res.GetInviteLink()).To(BeNil(), "no link")
		Expect(res.GetBinding().GetAccountId()).To(Equal(person.accountID))
		Expect(res.GetBinding().GetRole()).To(Equal(accessv1alpha1.Role_ROLE_VIEWER))
		Expect(res.GetBinding().GetProjectId()).To(Equal(payments.GetId()))
		Expect(person.invitesReadProject(payments.GetId())).To(Succeed(), "the member reads the project at once")
		Expect(admin.invitesFor(person.saved.email)).To(BeEmpty(), "no invite waits")
	})

	It("answers alike for an address with an account and one without", func() {
		otherAdmin := p.organisationWithAdministrator(superadmin, membersOtherOrgSlug, membersOtherAdmin)
		withAccount := p.memberWith(otherAdmin, "kai.mueller@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, "")
		const withoutAccount = "lea.novak@example.com"

		known, err := admin.membersInvite(withAccount.saved.email, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		Expect(err).NotTo(HaveOccurred())
		unknown, err := admin.membersInvite(withoutAccount, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		Expect(err).NotTo(HaveOccurred())

		for _, res := range []*memberv1alpha1.CreateInviteResponse{known, unknown} {
			Expect(res.GetBinding()).To(BeNil(), "no binding")
			Expect(res.GetInviteLink().GetUrl()).To(HavePrefix(p.origin+"/invite#"), "an invite link")
		}
		Expect(known.GetInviteLink().GetEmail()).To(Equal(withAccount.saved.email))
		Expect(unknown.GetInviteLink().GetEmail()).To(Equal(withoutAccount))
		Expect(known.GetInviteLink().GetExpireTime().AsTime()).To(
			BeTemporally("~", unknown.GetInviteLink().GetExpireTime().AsTime(), time.Minute), "the same life")
	})

	It("refuses to invite an existing member to the organisation a second time", func() {
		person := p.memberWith(admin, "noor.amini@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, "")

		_, err := admin.membersInvite(strings.ToUpper(person.saved.email), accessv1alpha1.Role_ROLE_VIEWER, "")

		Expect(outcome(err)).To(Equal(invitesAlreadyMember))
		Expect(admin.invitesFor(person.saved.email)).To(BeEmpty(), "no link")
		Expect(person.membersOrganisationRole()).To(Equal(accessv1alpha1.Role_ROLE_DEVELOPER), "the role stays")
	})

	It("replaces the old link of a renewed invite", func() {
		const email = "lea.novak@example.com"
		oldToken := p.membersInviteToken(admin, email, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())

		renewed, err := admin.b.members().RenewInvite(context.Background(), &memberv1alpha1.RenewInviteRequest{
			OrganisationId: admin.organisationID, InviteId: admin.invitesOnly(email).GetId(),
		})
		Expect(err).NotTo(HaveOccurred())

		_, err = p.newBrowser().inviteCheck(oldToken)
		Expect(outcome(err)).To(Equal(inviteLinkInvalid), "the old link opens nothing")
		newToken := p.superToken(renewed.GetInviteLink().GetUrl(), "/invite#")
		invited := p.newBrowser()
		invited.joinWithPassword(newToken, "Lea Novak", membersPassword)
		Expect(invited.projects().GetProject(context.Background(), &projectv1alpha1.GetProjectRequest{
			OrganisationId: admin.organisationID, ProjectId: payments.GetId(),
		})).Error().NotTo(HaveOccurred(), "the new link lets the person join the project")
	})

	It("opens nothing with an ended invite, and drops it from the list", func() {
		const email = "lea.novak@example.com"
		token := p.membersInviteToken(admin, email, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())

		Expect(admin.invitesEnd(admin.invitesOnly(email).GetId())).To(Succeed())

		_, err := p.newBrowser().inviteCheck(token)
		Expect(outcome(err)).To(Equal(inviteLinkInvalid))
		Expect(admin.invitesFor(email)).To(BeEmpty())
	})

	It("keeps an expired invite in the list as expired until it ends", func() {
		const email = "lea.novak@example.com"
		p.membersInviteToken(admin, email, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		p.sql(`UPDATE account.link SET expires_at = now() - interval '1 second' WHERE kind = 'invite' AND lower(email) = $1`, email)

		expired := admin.invitesOnly(email)
		Expect(expired.GetExpired()).To(BeTrue(), "the list marks the invite as expired")

		Expect(admin.invitesEnd(expired.GetId())).To(Succeed())
		Expect(admin.invitesFor(email)).To(BeEmpty(), "the ended invite leaves the list")
	})

	It("lets a Project owner add people to their project only while the organisation allows it", func() {
		owner := p.memberWith(admin, "noor.amini@example.com", accessv1alpha1.Role_ROLE_PROJECT_OWNER, payments.GetId())

		_, err := owner.membersInvite("lea.novak@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		Expect(outcome(err)).To(Equal(invitesNotAllowed), "the switch is off")
		Expect(admin.invitesFor("lea.novak@example.com")).To(BeEmpty())

		admin.invitesAllowProjectOwners()
		res, err := owner.membersInvite("lea.novak@example.com", accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())

		Expect(err).NotTo(HaveOccurred())
		Expect(res.GetInviteLink().GetUrl()).To(HavePrefix(p.origin+"/invite#"), "the switch is on")
	})

	It("lets a Project owner grant no Administrator", func() {
		owner := p.memberWith(admin, "noor.amini@example.com", accessv1alpha1.Role_ROLE_PROJECT_OWNER, payments.GetId())
		admin.invitesAllowProjectOwners()

		_, err := owner.membersInvite("lea.novak@example.com", accessv1alpha1.Role_ROLE_ADMINISTRATOR, payments.GetId())
		Expect(outcome(err)).To(Equal(invitesAdministratorOnProject), "Administrator exists only on the organisation")
		_, err = owner.membersInvite("lea.novak@example.com", accessv1alpha1.Role_ROLE_ADMINISTRATOR, "")
		Expect(outcome(err)).To(Equal(membersPermissionDenied), "a Project owner invites nobody to the organisation")

		Expect(admin.invitesFor("lea.novak@example.com")).To(BeEmpty())
	})

	It("keeps the first invite of an address working when it gets an invite to a second project", func() {
		const email = "lea.novak@example.com"
		billing := admin.b.createProject(admin.organisationID, "Billing")
		paymentsToken := p.membersInviteToken(admin, email, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		billingToken := p.membersInviteToken(admin, email, accessv1alpha1.Role_ROLE_VIEWER, billing.GetId())

		invited := p.newBrowser()
		invited.joinWithPassword(paymentsToken, "Lea Novak", membersPassword)
		_, err := invited.inviteJoin(billingToken)

		Expect(err).NotTo(HaveOccurred(), "the second link works too")
		Expect(invitesProjectNames(invited, admin.organisationID)).To(Equal([]string{"Billing", "Payments"}))
	})

	It("ends the first link when an address gets a new invite to the same project", func() {
		const email = "lea.novak@example.com"
		first := p.membersInviteToken(admin, email, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		second := p.membersInviteToken(admin, email, accessv1alpha1.Role_ROLE_VIEWER, payments.GetId())

		_, err := p.newBrowser().inviteCheck(first)
		Expect(outcome(err)).To(Equal(inviteLinkInvalid), "the first link opens nothing")
		Expect(p.newBrowser().inviteCheck(second)).Error().NotTo(HaveOccurred(), "the new link works")
	})
})

// invitesReadProject reads a project as the member.
func (m *member) invitesReadProject(projectID string) error {
	_, err := m.b.projects().GetProject(context.Background(), &projectv1alpha1.GetProjectRequest{
		OrganisationId: m.organisationID, ProjectId: projectID,
	})
	return err
}

// invitesFor lists the invites of the organisation for one address.
func (m *member) invitesFor(email string) []*memberv1alpha1.Invite {
	res, err := m.b.members().ListInvites(context.Background(), &memberv1alpha1.ListInvitesRequest{
		OrganisationId: m.organisationID, Filter: `text : "` + email + `"`,
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetInvites()
}

// invitesOnly returns the one invite of the organisation for an address.
func (m *member) invitesOnly(email string) *memberv1alpha1.Invite {
	invites := m.invitesFor(email)
	Expect(invites).To(HaveLen(1))
	return invites[0]
}

func (m *member) invitesEnd(inviteID string) error {
	_, err := m.b.members().EndInvite(context.Background(), &memberv1alpha1.EndInviteRequest{
		OrganisationId: m.organisationID, InviteId: inviteID,
	})
	return err
}

// invitesAllowProjectOwners turns on the switch that lets Project owners
// invite people to their projects.
func (m *member) invitesAllowProjectOwners() {
	ctx := context.Background()
	current, err := m.b.organisationSettings().GetOrganisationSettings(ctx, &organisationv1alpha1.GetOrganisationSettingsRequest{
		OrganisationId: m.organisationID,
	})
	Expect(err).NotTo(HaveOccurred())
	settings := current.GetSettings()
	settings.ProjectOwnersInvite = true
	_, err = m.b.organisationSettings().UpdateOrganisationSettings(ctx, &organisationv1alpha1.UpdateOrganisationSettingsRequest{
		Settings: settings, UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"project_owners_invite"}},
	})
	Expect(err).NotTo(HaveOccurred())
}

// invitesProjectNames lists the names of the projects that the browser reads
// in an organisation.
func invitesProjectNames(b *browser, organisationID string) []string {
	res, err := b.projects().ListProjects(context.Background(), &projectv1alpha1.ListProjectsRequest{OrganisationId: organisationID})
	Expect(err).NotTo(HaveOccurred())
	names := []string{}
	for _, project := range res.GetProjects() {
		names = append(names, project.GetName())
	}
	return names
}
