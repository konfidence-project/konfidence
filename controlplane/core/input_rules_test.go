package core_test

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"
	"google.golang.org/protobuf/types/known/structpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	landscapev1alpha1 "konfidence.cloud/api/konfidence/landscape/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The organisation and the people of these tests.
const (
	inputRulesOrgSlug   = "fabrikam-foods"
	inputRulesAdmin     = "leila.haddad@fabrikam.example"
	inputRulesDeveloper = "tom.becker@fabrikam.example"
)

// inputRulesRefused is the outcome of a request that breaks an input rule (public API spec §10).
const inputRulesRefused = "invalid_argument INVALID_REQUEST"

var _ = Describe("the input that a client sends", func() {
	var (
		p     *process
		admin *member
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, inputRulesOrgSlug, inputRulesAdmin)
	})

	// An update may leave out what it does not change (public API spec §8, D-932).
	Context("when an update carries only what changes", func() {
		It("changes the description of a project and keeps its name", func() {
			payments := admin.b.createProject(admin.organisationID, "Payments")

			_, err := admin.b.projects().UpdateProject(context.Background(), &projectv1alpha1.UpdateProjectRequest{
				Project: &projectv1alpha1.Project{
					Id:             payments.GetId(),
					OrganisationId: admin.organisationID,
					Description:    "Card and SEPA payments of the shop",
					Etag:           payments.GetEtag(),
				},
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"description"}},
			})
			Expect(err).NotTo(HaveOccurred())

			stored := projectGet(admin, payments.GetId())
			Expect(stored.GetDescription()).To(Equal("Card and SEPA payments of the shop"))
			Expect(stored.GetName()).To(Equal("Payments"))
		})

		It("changes the description of an application and keeps its name, sources, and rollout graph", func() {
			payments := admin.b.createProject(admin.organisationID, "Payments")
			developer := p.memberWith(admin, inputRulesDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
			checkout := applicationCheckout(
				applicationRepository(developer, payments, "https://github.com/fabrikam/checkout-api"),
				applicationLandscape(admin, "frankfurt-canary", "canary"),
				applicationLandscapeGroup(admin, "production", "production"),
			)
			created, err := applicationCreate(developer, payments, checkout, uuid.NewString())
			Expect(err).NotTo(HaveOccurred())

			_, err = applicationsOf(developer).UpdateApplication(context.Background(), &applicationv1alpha1.UpdateApplicationRequest{
				OrganisationId: developer.organisationID,
				ProjectId:      payments.GetId(),
				Application: &applicationv1alpha1.Application{
					Id:          created.GetId(),
					Description: "Checkout of the web shop and the app",
					Etag:        created.GetEtag(),
				},
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"description"}},
			})
			Expect(err).NotTo(HaveOccurred())

			stored := applicationGet(developer, payments, created.GetId())
			Expect(stored.GetDescription()).To(Equal("Checkout of the web shop and the app"))
			Expect(stored.GetName()).To(Equal("checkout-api"))
			Expect(stored.GetSources()).To(HaveLen(2))
			applicationExpectGraph(stored.GetGraph(), checkout.GetGraph())
		})

		// A landscape group has no description, so its two fields stand in for it.
		It("changes the labels that a landscape group selects and keeps its name", func() {
			group := inputRulesCreateGroup(admin, "production", map[string]string{"stage": "prod"})

			inputRulesUpdateGroup(admin, &landscapev1alpha1.LandscapeGroup{
				Id: group.GetId(), Selector: map[string]string{"stage": "production"}, Etag: group.GetEtag(),
			}, "selector")

			stored := inputRulesOnlyGroup(admin)
			Expect(stored.GetSelector()).To(Equal(map[string]string{"stage": "production"}))
			Expect(stored.GetName()).To(Equal("production"))
		})

		It("renames a landscape group and keeps the labels that it selects", func() {
			group := inputRulesCreateGroup(admin, "production", map[string]string{"stage": "prod"})

			inputRulesUpdateGroup(admin, &landscapev1alpha1.LandscapeGroup{
				Id: group.GetId(), Name: "production-europe", Etag: group.GetEtag(),
			}, "name")

			stored := inputRulesOnlyGroup(admin)
			Expect(stored.GetName()).To(Equal("production-europe"))
			Expect(stored.GetSelector()).To(Equal(map[string]string{"stage": "prod"}))
		})
	})

	// Postgres stores no NUL character, so the core refuses it as input (public API spec §11, D-931).
	Context("when a text holds a NUL character", func() {
		DescribeTable("refuses a new project and stores nothing",
			func(name, description string) {
				_, err := projectCreate(admin, name, description, uuid.NewString())

				Expect(outcome(err)).To(Equal(inputRulesRefused))
				Expect(projectList(admin, "").GetProjects()).To(BeEmpty())
			},
			Entry("in its name", "Pay\x00ments", "Card and SEPA payments of the shop"),
			Entry("in its description", "Payments", "Card and SEPA\x00 payments of the shop"),
		)

		DescribeTable("refuses a draft of the wizard and keeps the draft that the person saved before",
			func(key, value string) {
				payments := admin.b.createProject(admin.organisationID, "Payments")
				developer := p.memberWith(admin, inputRulesDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
				saved := applicationDraftBody("checkout-api")
				applicationSaveDraft(developer, payments, 2, saved)

				// The wizard nests its input, so the character sits below the first level.
				body, err := structpb.NewStruct(map[string]any{
					"name":    "checkout-api",
					"sources": []any{map[string]any{"role": "CHART", key: value}},
				})
				Expect(err).NotTo(HaveOccurred())
				_, err = applicationsOf(developer).SaveDraft(context.Background(), &applicationv1alpha1.SaveDraftRequest{
					OrganisationId: developer.organisationID,
					ProjectId:      payments.GetId(),
					Draft:          &applicationv1alpha1.Draft{Step: 3, Body: body},
				})

				Expect(outcome(err)).To(Equal(inputRulesRefused))
				applicationExpectDraft(applicationDraft(developer, payments), 2, saved)
			},
			Entry("in a value", "branch", "ma\x00in"),
			Entry("in a key", "bra\x00nch", "main"),
		)
	})
})

func inputRulesCreateGroup(m *member, name string, selector map[string]string) *landscapev1alpha1.LandscapeGroup {
	GinkgoHelper()
	res, err := landscapeClient(m).CreateLandscapeGroup(context.Background(), &landscapev1alpha1.CreateLandscapeGroupRequest{
		OrganisationId: m.organisationID,
		LandscapeGroup: &landscapev1alpha1.LandscapeGroup{Name: name, Selector: selector},
		RequestId:      uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetLandscapeGroup()
}

// inputRulesUpdateGroup sends the group as it is, so a test decides what the client leaves out.
func inputRulesUpdateGroup(m *member, group *landscapev1alpha1.LandscapeGroup, changed string) {
	GinkgoHelper()
	_, err := landscapeClient(m).UpdateLandscapeGroup(context.Background(), &landscapev1alpha1.UpdateLandscapeGroupRequest{
		OrganisationId: m.organisationID,
		LandscapeGroup: group,
		UpdateMask:     &fieldmaskpb.FieldMask{Paths: []string{changed}},
	})
	Expect(err).NotTo(HaveOccurred())
}

// inputRulesOnlyGroup reads the one landscape group of the organisation.
func inputRulesOnlyGroup(m *member) *landscapev1alpha1.LandscapeGroup {
	GinkgoHelper()
	listed, err := landscapeClient(m).ListLandscapeGroups(context.Background(), &landscapev1alpha1.ListLandscapeGroupsRequest{
		OrganisationId: m.organisationID,
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(listed.GetLandscapeGroups()).To(HaveLen(1))
	return listed.GetLandscapeGroups()[0]
}
