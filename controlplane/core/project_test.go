package core_test

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The organisation, its Administrator, and the people of these tests.
const (
	projectOrgSlug   = "northwind-logistics"
	projectAdmin     = "priya.raman@northwind.example"
	projectDeveloper = "jonas.weber@northwind.example"
	projectViewer    = "mara.okafor@northwind.example"

	projectOtherOrgSlug = "contoso-freight"
	projectOtherAdmin   = "kofi.mensah@contoso.example"
)

// The outcomes of a call that a client tells apart (project spec §9).
const (
	projectNotFound         = "not_found NOT_FOUND"
	projectPermissionDenied = "permission_denied PERMISSION_DENIED"
	projectStaleEtag        = "aborted STALE_ETAG"
	projectRequestIDReused  = "failed_precondition REQUEST_ID_REUSED"
)

var _ = Describe("the projects of an organisation", func() {
	var (
		p          *process
		superadmin *browser
		admin      *member
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, projectOrgSlug, projectAdmin)
	})

	It("shows a project that an Administrator creates in the list, with its name and description", func() {
		created, err := projectCreate(admin, "Payments", "Card and SEPA payments of the shop", uuid.NewString())
		Expect(err).NotTo(HaveOccurred())

		listed := projectList(admin, "")
		Expect(listed.GetProjects()).To(HaveLen(1))
		Expect(listed.GetProjects()[0].GetId()).To(Equal(created.GetProject().GetId()))
		Expect(listed.GetProjects()[0].GetName()).To(Equal("Payments"))
		Expect(listed.GetProjects()[0].GetDescription()).To(Equal("Card and SEPA payments of the shop"))
	})

	It("makes one project of a create that a client retries with the same request ID", func() {
		requestID := uuid.NewString()
		first, err := projectCreate(admin, "Payments", "", requestID)
		Expect(err).NotTo(HaveOccurred())
		second, err := projectCreate(admin, "Payments", "", requestID)
		Expect(err).NotTo(HaveOccurred())

		Expect(second.GetProject().GetId()).To(Equal(first.GetProject().GetId()), "the retry answers with the first project")
		Expect(p.count(`SELECT count(*) FROM project.project`)).To(Equal(1))
	})

	It("refuses a retry that changes the project under the same request ID, and keeps one project", func() {
		requestID := uuid.NewString()
		_, err := projectCreate(admin, "Payments", "", requestID)
		Expect(err).NotTo(HaveOccurred())

		_, err = projectCreate(admin, "Billing", "", requestID)
		Expect(outcome(err)).To(Equal(projectRequestIDReused))
		Expect(projectNames(projectList(admin, ""))).To(ConsistOf("Payments"))
	})

	It("lists for a Developer only the project they hold a role on, with a total of one", func() {
		payments := admin.b.createProject(admin.organisationID, "Payments")
		admin.b.createProject(admin.organisationID, "Billing")
		developer := p.memberWith(admin, projectDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())

		listed := projectList(developer, "")
		Expect(projectNames(listed)).To(ConsistOf("Payments"))
		Expect(listed.GetTotalSize()).To(BeEquivalentTo(1))
	})

	It("lists no project for a member without a role", func() {
		payments := admin.b.createProject(admin.organisationID, "Payments")
		developer := p.memberWith(admin, projectDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		projectUnbind(admin, payments.GetId(), developer.accountID)

		listed := projectList(developer, "")
		Expect(listed.GetProjects()).To(BeEmpty())
		Expect(listed.GetTotalSize()).To(BeZero())
	})

	It("hides a project of another organisation from an Administrator", func() {
		other := p.organisationWithAdministrator(superadmin, projectOtherOrgSlug, projectOtherAdmin)
		foreign := other.b.createProject(other.organisationID, "Customs")

		_, err := admin.b.projects().GetProject(context.Background(), &projectv1alpha1.GetProjectRequest{
			OrganisationId: admin.organisationID, ProjectId: foreign.GetId(),
		})
		Expect(outcome(err)).To(Equal(projectNotFound))
	})

	It("refuses a rename by a Viewer of the project, and keeps the name", func() {
		payments := admin.b.createProject(admin.organisationID, "Payments")
		viewer := p.memberWith(admin, projectViewer, accessv1alpha1.Role_ROLE_VIEWER, payments.GetId())

		_, err := projectRename(viewer, payments, "Payouts")
		Expect(outcome(err)).To(Equal(projectPermissionDenied))
		Expect(projectGet(admin, payments.GetId()).GetName()).To(Equal("Payments"))
	})

	It("keeps the first of two edits that start from the same version of a project", func() {
		payments := admin.b.createProject(admin.organisationID, "Payments")

		_, err := projectRename(admin, payments, "Payouts")
		Expect(err).NotTo(HaveOccurred())
		_, err = projectRename(admin, payments, "Settlements")
		Expect(outcome(err)).To(Equal(projectStaleEtag))

		Expect(projectGet(admin, payments.GetId()).GetName()).To(Equal("Payouts"))
	})

	It("finds a renamed project by its old link, with the new name", func() {
		payments := admin.b.createProject(admin.organisationID, "Payments")

		_, err := projectRename(admin, payments, "Payouts")
		Expect(err).NotTo(HaveOccurred())

		Expect(projectGet(admin, payments.GetId()).GetName()).To(Equal("Payouts"))
	})

	It("finds a project in the project switcher by part of its name, in any letter case", func() {
		admin.b.createProject(admin.organisationID, "Payments")
		_, err := projectCreate(admin, "Billing", "Sends the invoices that customers pay", uuid.NewString())
		Expect(err).NotTo(HaveOccurred())

		Expect(projectNames(projectList(admin, `text : "PAY"`))).To(ConsistOf("Payments"))
	})

	It("lands a person on the project they opened last", func() {
		admin.b.createProject(admin.organisationID, "Atlas")
		billing := admin.b.createProject(admin.organisationID, "Billing")

		projectVisit(admin, billing.GetId())

		Expect(projectLanding(admin).GetProject().GetId()).To(Equal(billing.GetId()))
	})

	It("lands a person who lost their last project on the first project they read by name", func() {
		admin.b.createProject(admin.organisationID, "Aardvark")
		atlas := admin.b.createProject(admin.organisationID, "Atlas")
		billing := admin.b.createProject(admin.organisationID, "Billing")
		zephyr := admin.b.createProject(admin.organisationID, "Zephyr")
		developer := p.memberWith(admin, projectDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, zephyr.GetId())
		projectBind(admin, atlas.GetId(), developer.accountID, accessv1alpha1.Role_ROLE_DEVELOPER)
		projectBind(admin, billing.GetId(), developer.accountID, accessv1alpha1.Role_ROLE_DEVELOPER)

		projectVisit(developer, billing.GetId())
		projectUnbind(admin, billing.GetId(), developer.accountID)

		Expect(projectLanding(developer).GetProject().GetId()).To(Equal(atlas.GetId()),
			"Aardvark sorts first, but the person cannot read it")
	})

	It("lands a person without any project nowhere", func() {
		payments := admin.b.createProject(admin.organisationID, "Payments")
		developer := p.memberWith(admin, projectDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		projectUnbind(admin, payments.GetId(), developer.accountID)

		landing := projectLanding(developer)
		Expect(landing.GetProject()).To(BeNil(), "the answer holds no project")
	})

	It("names no project and no description in the log", func() {
		created, err := projectCreate(admin, "Quarterly Payroll Run", "Salaries of the warehouse crews in Rotterdam", uuid.NewString())
		Expect(err).NotTo(HaveOccurred())
		_, err = projectRename(admin, created.GetProject(), "Annual Bonus Payout")
		Expect(err).NotTo(HaveOccurred())

		logs := p.logs.String()
		Expect(logs).To(ContainSubstring("project created"))
		Expect(logs).To(ContainSubstring("project updated"))
		Expect(logs).NotTo(ContainSubstring("Quarterly Payroll Run"))
		Expect(logs).NotTo(ContainSubstring("Salaries of the warehouse crews in Rotterdam"))
		Expect(logs).NotTo(ContainSubstring("Annual Bonus Payout"))
	})

	It("pages a list of 120 projects in three pages of at most 50, each with a total of 120", func() {
		for i := 1; i <= 120; i++ {
			admin.b.createProject(admin.organisationID, fmt.Sprintf("checkout-service-%03d", i))
		}

		var sizes []int
		token := ""
		for {
			page := projectPage(admin, 50, token)
			sizes = append(sizes, len(page.GetProjects()))
			Expect(page.GetTotalSize()).To(BeEquivalentTo(120), "page %d", len(sizes))
			token = page.GetNextPageToken()
			if token == "" || len(sizes) > 3 {
				break
			}
		}
		Expect(sizes).To(Equal([]int{50, 50, 20}))
	})

	It("shows every project once to a client that pages while others add projects", func() {
		var before []string
		for i := 0; i < 30; i++ {
			before = append(before, admin.b.createProject(admin.organisationID, fmt.Sprintf("inventory-%02d", i)).GetId())
		}

		seen := map[string]int{}
		token := ""
		for pages := 0; pages < 10; pages++ {
			page := projectPage(admin, 10, token)
			for _, project := range page.GetProjects() {
				seen[project.GetId()]++
			}
			admin.b.createProject(admin.organisationID, fmt.Sprintf("accounting-%02d", pages))
			admin.b.createProject(admin.organisationID, fmt.Sprintf("warehouse-%02d", pages))
			token = page.GetNextPageToken()
			if token == "" {
				break
			}
		}

		for _, id := range before {
			Expect(seen).To(HaveKeyWithValue(id, 1), "a project of the first state shows exactly once")
		}
		for id, n := range seen {
			Expect(n).To(Equal(1), "project %s shows more than once", id)
		}
	})
})

// projectCreate creates a project as the member, with a request ID of the client.
func projectCreate(m *member, name, description, requestID string) (*projectv1alpha1.CreateProjectResponse, error) {
	return m.b.projects().CreateProject(context.Background(), &projectv1alpha1.CreateProjectRequest{
		OrganisationId: m.organisationID,
		Project:        &projectv1alpha1.Project{Name: name, Description: description},
		RequestId:      requestID,
	})
}

// projectList lists the projects that the member reads, with a filter of the client.
func projectList(m *member, filter string) *projectv1alpha1.ListProjectsResponse {
	listed, err := m.b.projects().ListProjects(context.Background(), &projectv1alpha1.ListProjectsRequest{
		OrganisationId: m.organisationID, Filter: filter,
	})
	Expect(err).NotTo(HaveOccurred())
	return listed
}

// projectPage reads one page of the projects that the member reads.
func projectPage(m *member, size int32, token string) *projectv1alpha1.ListProjectsResponse {
	listed, err := m.b.projects().ListProjects(context.Background(), &projectv1alpha1.ListProjectsRequest{
		OrganisationId: m.organisationID, PageSize: size, PageToken: token,
	})
	Expect(err).NotTo(HaveOccurred())
	return listed
}

func projectNames(listed *projectv1alpha1.ListProjectsResponse) []string {
	var names []string
	for _, project := range listed.GetProjects() {
		names = append(names, project.GetName())
	}
	return names
}

func projectGet(m *member, projectID string) *projectv1alpha1.Project {
	got, err := m.b.projects().GetProject(context.Background(), &projectv1alpha1.GetProjectRequest{
		OrganisationId: m.organisationID, ProjectId: projectID,
	})
	Expect(err).NotTo(HaveOccurred())
	return got.GetProject()
}

// projectRename renames the project from the version that read holds, as a
// form that was opened on read does.
func projectRename(m *member, read *projectv1alpha1.Project, name string) (*projectv1alpha1.UpdateProjectResponse, error) {
	return m.b.projects().UpdateProject(context.Background(), &projectv1alpha1.UpdateProjectRequest{
		Project: &projectv1alpha1.Project{
			Id: read.GetId(), OrganisationId: read.GetOrganisationId(), Name: name, Etag: read.GetEtag(),
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
	})
}

func projectVisit(m *member, projectID string) {
	_, err := m.b.projects().MarkProjectVisited(context.Background(), &projectv1alpha1.MarkProjectVisitedRequest{
		OrganisationId: m.organisationID, ProjectId: projectID,
	})
	Expect(err).NotTo(HaveOccurred())
}

func projectLanding(m *member) *projectv1alpha1.GetLandingProjectResponse {
	landing, err := m.b.projects().GetLandingProject(context.Background(), &projectv1alpha1.GetLandingProjectRequest{
		OrganisationId: m.organisationID,
	})
	Expect(err).NotTo(HaveOccurred())
	return landing
}

// projectBind grants the account a role on the project, as the Administrator does in People.
func projectBind(admin *member, projectID, accountID string, role accessv1alpha1.Role) {
	_, err := admin.b.bindings().CreateBinding(context.Background(), &accessv1alpha1.CreateBindingRequest{
		OrganisationId: admin.organisationID,
		ProjectId:      projectID,
		Binding:        &accessv1alpha1.Binding{AccountId: accountID, Role: role},
		RequestId:      uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
}

// projectUnbind removes the role of the account on the project, as the Administrator does in People.
func projectUnbind(admin *member, projectID, accountID string) {
	ctx := context.Background()
	listed, err := admin.b.bindings().ListBindings(ctx, &accessv1alpha1.ListBindingsRequest{
		OrganisationId: admin.organisationID, ProjectId: projectID,
	})
	Expect(err).NotTo(HaveOccurred())
	for _, binding := range listed.GetBindings() {
		if binding.GetAccountId() != accountID || binding.GetInherited() {
			continue
		}
		_, err := admin.b.bindings().DeleteBinding(ctx, &accessv1alpha1.DeleteBindingRequest{
			OrganisationId: admin.organisationID, ProjectId: projectID, Id: binding.GetId(), Etag: binding.GetEtag(),
		})
		Expect(err).NotTo(HaveOccurred())
		return
	}
	Fail(fmt.Sprintf("the account %s holds no role on the project %s", accountID, projectID))
}
