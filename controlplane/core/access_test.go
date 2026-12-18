package core_test

import (
	"context"
	"errors"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The two organisations of these tests, and the people in them.
const (
	accessOrgSlug        = "northwind-logistics"
	accessOtherOrgSlug   = "contoso-freight"
	accessAdmin          = "priya.raman@northwind.example"
	accessOtherAdmin     = "kofi.mensah@contoso.example"
	accessColleague      = "jonas.weber@northwind.example"
	accessSecondPerson   = "mara.lindqvist@northwind.example"
	accessNewcomer       = "lena.hoffmann@northwind.example"
	accessPaymentsName   = "Payments"
	accessBillingName    = "Billing"
	accessShippingName   = "Shipping"
	accessRenamedName    = "Payments Platform"
	accessPermissionBind = "role.bind"
)

// The outcomes of a call that a client tells apart (access spec §8, binding
// spec §6.1, member spec §4a, public API spec §10).
const (
	accessSucceeded         = "success"
	accessNotFound          = "not_found NOT_FOUND"
	accessInviteNotAllowed  = "permission_denied INVITE_NOT_ALLOWED"
	accessLastAdministrator = "failed_precondition LAST_ADMINISTRATOR"
	accessSudoRequired      = "failed_precondition SUDO_REQUIRED"
)

var _ = Describe("what the roles of a person let them reach", func() {
	var (
		p          *process
		superadmin *browser
		admin      *member
		payments   *projectv1alpha1.Project
		billing    *projectv1alpha1.Project
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, accessOrgSlug, accessAdmin)
		payments = admin.b.createProject(admin.organisationID, accessPaymentsName)
		billing = admin.b.createProject(admin.organisationID, accessBillingName)
	})

	It("hides another project from a Project owner, in a read and in the list", func() {
		owner := p.memberWith(admin, accessColleague, accessv1alpha1.Role_ROLE_PROJECT_OWNER, payments.GetId())

		Expect(outcome(accessReadProject(owner, billing.GetId()))).To(Equal(accessNotFound))
		Expect(accessProjectNames(owner)).To(Equal([]string{accessPaymentsName}), "the list holds only the own project")
	})

	It("hides every object of another organisation from its members", func() {
		other := p.organisationWithAdministrator(superadmin, accessOtherOrgSlug, accessOtherAdmin)
		shipping := other.b.createProject(other.organisationID, accessShippingName)

		_, err := admin.b.projects().GetProject(context.Background(), &projectv1alpha1.GetProjectRequest{
			OrganisationId: other.organisationID, ProjectId: shipping.GetId(),
		})
		Expect(outcome(err)).To(Equal(accessNotFound), "the project of the other organisation")

		_, err = admin.b.projects().GetProject(context.Background(), &projectv1alpha1.GetProjectRequest{
			OrganisationId: admin.organisationID, ProjectId: shipping.GetId(),
		})
		Expect(outcome(err)).To(Equal(accessNotFound), "the same project asked for through the own organisation")
	})

	It("stops a permission at the next call after an administrator removes its role", func() {
		colleague := p.memberWith(admin, accessColleague, accessv1alpha1.Role_ROLE_VIEWER, "")
		ownership, err := accessBind(admin, payments.GetId(), colleague.accountID, accessv1alpha1.Role_ROLE_PROJECT_OWNER)
		Expect(err).NotTo(HaveOccurred())
		Expect(outcome(accessRenameProject(colleague, payments, accessRenamedName))).To(Equal(accessSucceeded),
			"the Project owner renames the project")

		_, err = admin.b.bindings().DeleteBinding(context.Background(), &accessv1alpha1.DeleteBindingRequest{
			OrganisationId: admin.organisationID, ProjectId: payments.GetId(), Id: ownership.GetId(),
		})
		Expect(err).NotTo(HaveOccurred())

		renamed := accessProject(admin, payments.GetId())
		Expect(outcome(accessRenameProject(colleague, renamed, accessPaymentsName))).To(Equal("permission_denied PERMISSION_DENIED"),
			"the Viewer of the organisation still reads the project, and no longer renames it")
	})

	It("refuses a Project owner who binds Administrator to a colleague on the organisation", func() {
		owner := p.memberWith(admin, accessColleague, accessv1alpha1.Role_ROLE_PROJECT_OWNER, payments.GetId())
		colleague := p.memberWith(admin, accessSecondPerson, accessv1alpha1.Role_ROLE_VIEWER, billing.GetId())

		_, err := accessBind(owner, "", colleague.accountID, accessv1alpha1.Role_ROLE_ADMINISTRATOR)
		Expect(accessCode(err)).To(Equal("permission_denied"))
		Expect(accessMyAccess(colleague, "").GetOrganisationRole()).To(Equal(accessv1alpha1.Role_ROLE_UNSPECIFIED),
			"the colleague holds no role on the organisation")
	})

	It("lets a member read a project once its Project owner binds them as Developer, while project owners may add people", func() {
		owner := p.memberWith(admin, accessColleague, accessv1alpha1.Role_ROLE_PROJECT_OWNER, payments.GetId())
		developer := p.memberWith(admin, accessSecondPerson, accessv1alpha1.Role_ROLE_VIEWER, billing.GetId())
		Expect(outcome(accessReadProject(developer, payments.GetId()))).To(Equal(accessNotFound), "before the binding")

		// D-812: with the switch off, which is the default, the binding is refused.
		_, err := accessBind(owner, payments.GetId(), developer.accountID, accessv1alpha1.Role_ROLE_DEVELOPER)
		Expect(outcome(err)).To(Equal("permission_denied PROJECT_OWNERS_MAY_NOT_ADD"))
		Expect(outcome(accessReadProject(developer, payments.GetId()))).To(Equal(accessNotFound), "after the refusal")

		accessLetProjectOwnersInvite(admin)
		_, err = accessBind(owner, payments.GetId(), developer.accountID, accessv1alpha1.Role_ROLE_DEVELOPER)
		Expect(err).NotTo(HaveOccurred())

		Expect(outcome(accessReadProject(developer, payments.GetId()))).To(Equal(accessSucceeded))
	})

	It("keeps a Project owner from inviting to their project while project owners may not add people", func() {
		owner := p.memberWith(admin, accessColleague, accessv1alpha1.Role_ROLE_PROJECT_OWNER, payments.GetId())

		_, err := owner.b.members().CreateInvite(context.Background(), &memberv1alpha1.CreateInviteRequest{
			OrganisationId: owner.organisationID,
			Email:          accessNewcomer,
			Role:           accessv1alpha1.Role_ROLE_DEVELOPER,
			ProjectId:      payments.GetId(),
		})
		Expect(outcome(err)).To(Equal(accessInviteNotAllowed))
		Expect(accessMyAccess(owner, payments.GetId()).GetCanInvite()).To(BeFalse(), "the page offers no Invite")
	})

	It("tells a Project owner that they may invite to their project while project owners may add people", func() {
		owner := p.memberWith(admin, accessColleague, accessv1alpha1.Role_ROLE_PROJECT_OWNER, payments.GetId())
		accessLetProjectOwnersInvite(admin)

		access := accessMyAccess(owner, payments.GetId())
		Expect(access.GetProjectRole()).To(Equal(accessv1alpha1.Role_ROLE_PROJECT_OWNER))
		Expect(access.GetCanInvite()).To(BeTrue())
	})

	It("tells a Viewer that they may neither bind roles nor invite on their project", func() {
		viewer := p.memberWith(admin, accessColleague, accessv1alpha1.Role_ROLE_VIEWER, payments.GetId())
		accessLetProjectOwnersInvite(admin)

		access := accessMyAccess(viewer, payments.GetId())
		Expect(access.GetPermissions()).To(ContainElement("project.read"), "the Viewer reads the project")
		Expect(access.GetPermissions()).NotTo(ContainElement(accessPermissionBind))
		Expect(access.GetCanInvite()).To(BeFalse())
	})

	It("lets a Developer of the organisation open every project of it", func() {
		developer := p.memberWith(admin, accessColleague, accessv1alpha1.Role_ROLE_DEVELOPER, "")

		Expect(outcome(accessReadProject(developer, payments.GetId()))).To(Equal(accessSucceeded))
		Expect(outcome(accessReadProject(developer, billing.GetId()))).To(Equal(accessSucceeded))
	})

	It("keeps the Administrator role of the last Administrator who removes it from themself", func() {
		Expect(admin.b.confirmWithCode(admin)).To(Succeed(), "the Administrator is in sudo mode")
		own := accessOrganisationBindingOf(admin, admin.accountID)

		_, err := admin.b.bindings().DeleteBinding(context.Background(), &accessv1alpha1.DeleteBindingRequest{
			OrganisationId: admin.organisationID, Id: own.GetId(), Etag: own.GetEtag(),
		})
		Expect(outcome(err)).To(Equal(accessLastAdministrator))
		Expect(accessMyAccess(admin, "").GetOrganisationRole()).To(Equal(accessv1alpha1.Role_ROLE_ADMINISTRATOR))
	})

	It("refuses an Administrator who grants Administrator outside sudo mode, and changes nothing", func() {
		colleague := p.memberWith(admin, accessColleague, accessv1alpha1.Role_ROLE_VIEWER, payments.GetId())
		p.expireSudo(admin.b)

		_, err := accessBind(admin, "", colleague.accountID, accessv1alpha1.Role_ROLE_ADMINISTRATOR)
		Expect(outcome(err)).To(Equal(accessSudoRequired))
		Expect(accessMyAccess(colleague, "").GetOrganisationRole()).To(Equal(accessv1alpha1.Role_ROLE_UNSPECIFIED),
			"the colleague holds no role on the organisation")
	})

	It("lets an Administrator change a Developer to a Viewer outside sudo mode", func() {
		colleague := p.memberWith(admin, accessColleague, accessv1alpha1.Role_ROLE_DEVELOPER, "")
		p.expireSudo(admin.b)
		current := accessOrganisationBindingOf(admin, colleague.accountID)

		_, err := admin.b.bindings().UpdateBinding(context.Background(), &accessv1alpha1.UpdateBindingRequest{
			OrganisationId: admin.organisationID,
			Binding:        &accessv1alpha1.Binding{Id: current.GetId(), Role: accessv1alpha1.Role_ROLE_VIEWER, Etag: current.GetEtag()},
			UpdateMask:     &fieldmaskpb.FieldMask{Paths: []string{"role"}},
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(accessMyAccess(colleague, "").GetOrganisationRole()).To(Equal(accessv1alpha1.Role_ROLE_VIEWER))
	})

	It("lists no project to a member without any role", func() {
		colleague := p.memberWith(admin, accessColleague, accessv1alpha1.Role_ROLE_VIEWER, payments.GetId())
		for _, b := range accessBindingsOf(admin, colleague.accountID) {
			_, err := admin.b.bindings().DeleteBinding(context.Background(), &accessv1alpha1.DeleteBindingRequest{
				OrganisationId: admin.organisationID, ProjectId: b.GetProjectId(), Id: b.GetId(),
			})
			Expect(err).NotTo(HaveOccurred())
		}

		list, err := colleague.b.projects().ListProjects(context.Background(), &projectv1alpha1.ListProjectsRequest{
			OrganisationId: colleague.organisationID,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(list.GetProjects()).To(BeEmpty())
		Expect(list.GetTotalSize()).To(BeZero())
	})

	It("hides the roles of another organisation from a member", func() {
		other := p.organisationWithAdministrator(superadmin, accessOtherOrgSlug, accessOtherAdmin)

		_, err := admin.b.roles().ListRoles(context.Background(), &accessv1alpha1.ListRolesRequest{
			OrganisationId: other.organisationID,
		})
		Expect(outcome(err)).To(Equal(accessNotFound))
	})

	It("hides every project from a superadmin", func() {
		_, err := superadmin.projects().GetProject(context.Background(), &projectv1alpha1.GetProjectRequest{
			OrganisationId: admin.organisationID, ProjectId: payments.GetId(),
		})
		Expect(outcome(err)).To(Equal(accessNotFound))
	})
})

// accessReadProject opens the project as the member does.
func accessReadProject(m *member, projectID string) error {
	_, err := m.b.projects().GetProject(context.Background(), &projectv1alpha1.GetProjectRequest{
		OrganisationId: m.organisationID, ProjectId: projectID,
	})
	return err
}

// accessProject reads the current state of a project, etag included.
func accessProject(m *member, projectID string) *projectv1alpha1.Project {
	resp, err := m.b.projects().GetProject(context.Background(), &projectv1alpha1.GetProjectRequest{
		OrganisationId: m.organisationID, ProjectId: projectID,
	})
	Expect(err).NotTo(HaveOccurred())
	return resp.GetProject()
}

// accessRenameProject renames the project from the state the member last saw.
func accessRenameProject(m *member, project *projectv1alpha1.Project, name string) error {
	_, err := m.b.projects().UpdateProject(context.Background(), &projectv1alpha1.UpdateProjectRequest{
		Project: &projectv1alpha1.Project{
			Id: project.GetId(), OrganisationId: project.GetOrganisationId(), Name: name, Etag: project.GetEtag(),
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
	})
	return err
}

// accessProjectNames lists the names of every project that the member sees.
func accessProjectNames(m *member) []string {
	resp, err := m.b.projects().ListProjects(context.Background(), &projectv1alpha1.ListProjectsRequest{
		OrganisationId: m.organisationID, PageSize: 50,
	})
	Expect(err).NotTo(HaveOccurred())
	names := []string{}
	for _, project := range resp.GetProjects() {
		names = append(names, project.GetName())
	}
	return names
}

// accessBind binds the role to the account on a project, or on the
// organisation for an empty projectID, in the name of the member.
func accessBind(by *member, projectID, accountID string, role accessv1alpha1.Role) (*accessv1alpha1.Binding, error) {
	resp, err := by.b.bindings().CreateBinding(context.Background(), &accessv1alpha1.CreateBindingRequest{
		OrganisationId: by.organisationID,
		ProjectId:      projectID,
		Binding:        &accessv1alpha1.Binding{AccountId: accountID, Role: role},
		RequestId:      uuid.NewString(),
	})
	return resp.GetBinding(), err
}

// accessBindingsOf returns every binding of the account in the organisation of
// the administrator, as the member page shows them.
func accessBindingsOf(admin *member, accountID string) []*accessv1alpha1.Binding {
	resp, err := admin.b.members().GetMember(context.Background(), &memberv1alpha1.GetMemberRequest{
		OrganisationId: admin.organisationID, AccountId: accountID,
	})
	Expect(err).NotTo(HaveOccurred())
	return resp.GetBindings()
}

// accessOrganisationBindingOf returns the binding of the account on the
// organisation of the administrator.
func accessOrganisationBindingOf(admin *member, accountID string) *accessv1alpha1.Binding {
	for _, b := range accessBindingsOf(admin, accountID) {
		if b.GetProjectId() == "" {
			return b
		}
	}
	Fail("the account holds no role on the organisation")
	return nil
}

// accessMyAccess asks what the member may do on the organisation, or on the
// project for a non-empty projectID.
func accessMyAccess(m *member, projectID string) *accessv1alpha1.GetMyAccessResponse {
	resp, err := m.b.roles().GetMyAccess(context.Background(), &accessv1alpha1.GetMyAccessRequest{
		OrganisationId: m.organisationID, ProjectId: projectID,
	})
	Expect(err).NotTo(HaveOccurred())
	return resp
}

// accessLetProjectOwnersInvite turns on the switch that lets project owners add
// people to their projects (D-784).
func accessLetProjectOwnersInvite(admin *member) {
	current, err := admin.b.organisationSettings().GetOrganisationSettings(context.Background(),
		&organisationv1alpha1.GetOrganisationSettingsRequest{OrganisationId: admin.organisationID})
	Expect(err).NotTo(HaveOccurred())
	_, err = admin.b.organisationSettings().UpdateOrganisationSettings(context.Background(),
		&organisationv1alpha1.UpdateOrganisationSettingsRequest{
			Settings: &organisationv1alpha1.OrganisationSettings{
				OrganisationId:      admin.organisationID,
				ProjectOwnersInvite: true,
				Etag:                current.GetSettings().GetEtag(),
			},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"project_owners_invite"}},
		})
	Expect(err).NotTo(HaveOccurred())
}

// accessCode names only the code of a refusal, for an outcome whose reason the
// spec leaves open.
func accessCode(err error) string {
	Expect(err).To(HaveOccurred())
	var connectErr *connect.Error
	Expect(errors.As(err, &connectErr)).To(BeTrue(), "not a Connect error: %v", err)
	return connectErr.Code().String()
}
