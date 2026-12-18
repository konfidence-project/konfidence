package core_test

import (
	"context"
	"strings"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The organisation whose lists these tests search. Its Administrator is Mara,
// whose name and address hold no "jo".
const (
	filterOrgName   = "Northwind Logistics"
	filterOrgSlug   = "northwind-logistics"
	filterAdminName = "Mara Lindqvist"
	filterAdmin     = "mara.lindqvist@northwind.example"
	filterPassword  = "tide pools at dawn, 2026"
)

const filterRefused = "invalid_argument INVALID_REQUEST"

// filterInviteAndJoin invites a person to the organisation with a role, and lets
// them join with a password under their name.
func (p *process) filterInviteAndJoin(admin *browser, organisationID, name, email string, role accessv1alpha1.Role) {
	created, err := admin.members().CreateInvite(context.Background(), &memberv1alpha1.CreateInviteRequest{
		OrganisationId: organisationID, Email: email, Role: role,
	})
	Expect(err).NotTo(HaveOccurred())
	link := created.GetInviteLink().GetUrl()
	token, found := strings.CutPrefix(link, p.origin+"/invite#")
	Expect(found).To(BeTrue(), "the link %q opens no invite page of %s", link, p.origin)
	p.newBrowser().joinWithPassword(token, name, filterPassword)
}

func filterMemberNames(members []*memberv1alpha1.Member) []string {
	names := make([]string, 0, len(members))
	for _, m := range members {
		names = append(names, m.GetName())
	}
	return names
}

func filterProjectNames(projects []*projectv1alpha1.Project) []string {
	names := make([]string, 0, len(projects))
	for _, pr := range projects {
		names = append(names, pr.GetName())
	}
	return names
}

var _ = Describe("a search of a list", func() {
	var (
		p              *process
		admin          *browser
		organisationID string
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		organisation, token := p.inviteTo(superadmin, filterOrgName, filterOrgSlug, filterAdmin)
		organisationID = organisation.GetId()
		admin = p.newBrowser()
		admin.joinWithPassword(token, filterAdminName, filterPassword)
	})

	listMembers := func(filter string) (*memberv1alpha1.ListMembersResponse, error) {
		return admin.members().ListMembers(context.Background(),
			&memberv1alpha1.ListMembersRequest{OrganisationId: organisationID, Filter: filter})
	}

	listProjects := func(req *projectv1alpha1.ListProjectsRequest) (*projectv1alpha1.ListProjectsResponse, error) {
		req.OrganisationId = organisationID
		return admin.projects().ListProjects(context.Background(), req)
	}

	createProjects := func(names ...string) {
		for _, name := range names {
			admin.createProject(organisationID, name)
		}
	}

	Context("of the members of an organisation", func() {
		BeforeEach(func() {
			p.filterInviteAndJoin(admin, organisationID, "Jonas Berg", "jonas.berg@northwind.example", accessv1alpha1.Role_ROLE_DEVELOPER)
			p.filterInviteAndJoin(admin, organisationID, "Johanna Weber", "johanna.weber@northwind.example", accessv1alpha1.Role_ROLE_VIEWER)
		})

		It("finds people by part of their name, without regard to case", func() {
			listed, err := listMembers(`text : "JO"`)

			Expect(err).NotTo(HaveOccurred())
			Expect(filterMemberNames(listed.GetMembers())).To(ConsistOf("Jonas Berg", "Johanna Weber"))
			Expect(listed.GetTotalSize()).To(BeEquivalentTo(2), "the total counts only the people who match")
		})

		It("narrows the list with a second search, so only the Developer Jonas remains", func() {
			listed, err := listMembers(`text : "jo" AND role = "developer"`)

			Expect(err).NotTo(HaveOccurred())
			Expect(filterMemberNames(listed.GetMembers())).To(ConsistOf("Jonas Berg"))
			Expect(listed.GetTotalSize()).To(BeEquivalentTo(1))
		})
	})

	Context("of the projects of an organisation", func() {
		DescribeTable("finds a project by a name that holds a character with a meaning in a search pattern, and only that project",
			func(filter string, names []string, found string) {
				createProjects(names...)

				listed, err := listProjects(&projectv1alpha1.ListProjectsRequest{Filter: filter})

				Expect(err).NotTo(HaveOccurred())
				Expect(filterProjectNames(listed.GetProjects())).To(ConsistOf(found))
				Expect(listed.GetTotalSize()).To(BeEquivalentTo(1))
			},
			Entry("a percent sign finds only a literal percent sign", `text : "50%"`, []string{"50% rollout", "500 users"}, "50% rollout"),
			Entry("an underscore finds only a literal underscore", `text : "a_b"`, []string{"a_b", "axb"}, "a_b"),
			Entry("an escaped quote finds a name with quotes", `text : "say \"hi\""`, []string{`say "hi"`, "say hi"}, `say "hi"`),
		)

		It("refuses a filter on a field the project list does not know, names the filter, and returns no project", func() {
			createProjects("Payments")

			listed, err := listProjects(&projectv1alpha1.ListProjectsRequest{Filter: `colour = "red"`})

			Expect(outcome(err)).To(Equal(filterRefused))
			_, bad := errorDetails(err)
			Expect(violatedFields(bad)).To(ConsistOf("filter"))
			Expect(listed.GetProjects()).To(BeEmpty())
		})

		It("continues a page only with the filter of that page, and refuses the token with another filter", func() {
			createProjects("Payments EU", "Payments US", "Billing")
			first, err := listProjects(&projectv1alpha1.ListProjectsRequest{Filter: `text : "pay"`, PageSize: 1})
			Expect(err).NotTo(HaveOccurred())
			Expect(first.GetNextPageToken()).NotTo(BeEmpty())

			next, err := listProjects(&projectv1alpha1.ListProjectsRequest{
				Filter: `text : "pay"`, PageSize: 1, PageToken: first.GetNextPageToken(),
			})
			Expect(err).NotTo(HaveOccurred(), "the same filter continues the list")
			Expect(filterProjectNames(next.GetProjects())).To(ConsistOf("Payments US"))

			_, err = listProjects(&projectv1alpha1.ListProjectsRequest{
				Filter: `text : "bill"`, PageSize: 1, PageToken: first.GetNextPageToken(),
			})
			Expect(outcome(err)).To(Equal(filterRefused), "a token never continues a list under another filter")
		})
	})
})
