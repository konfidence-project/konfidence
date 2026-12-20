package core_test

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	"konfidence.cloud/api/konfidence/application/v1alpha1/applicationv1alpha1connect"
	landscapev1alpha1 "konfidence.cloud/api/konfidence/landscape/v1alpha1"
	"konfidence.cloud/api/konfidence/landscape/v1alpha1/landscapev1alpha1connect"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/api/konfidence/repository/v1alpha1/repositoryv1alpha1connect"
	"konfidence.cloud/controlplane/core"
)

// The two organisations of these tests, and the people in them.
const (
	scopeOrgSlug      = "northwind-logistics"
	scopeOtherOrgSlug = "contoso-freight"
	scopeAdmin        = "priya.raman@northwind.example"
	scopeOtherAdmin   = "kofi.mensah@contoso.example"
	scopeDeveloper    = "jonas.weber@northwind.example"
)

var _ = Describe("the reach of a role over applications, landscapes, and values", func() {
	var (
		p          *process
		superadmin *browser
		admin      *member
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, scopeOrgSlug, scopeAdmin)
	})

	It("lets a Developer edit an application of their project, and hides an application of another project", func() {
		payments := admin.b.createProject(admin.organisationID, "Payments").GetId()
		billing := admin.b.createProject(admin.organisationID, "Billing").GetId()
		landscape := scopeCreateLandscape(admin, "prod-eu-1", map[string]string{"stage": "prod"})
		checkout := scopeCreateApplication(admin, payments, "checkout-api", landscape.GetId())
		invoices := scopeCreateApplication(admin, billing, "invoice-api", landscape.GetId())
		developer := p.memberWith(admin, scopeDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, payments)

		Expect(scopeDescribe(developer, payments, checkout, "Takes the orders of the shop")).To(Succeed())
		Expect(scopeDescription(admin, payments, checkout.GetId())).To(Equal("Takes the orders of the shop"))

		err := scopeDescribe(developer, billing, invoices, "Takes the orders of the shop")
		Expect(outcome(err)).To(Equal(accessNotFound))
		Expect(scopeDescription(admin, billing, invoices.GetId())).To(BeEmpty(), "the application of the other project stays as it was")
	})

	It("hides a landscape of another organisation from an Administrator who sets its labels, and keeps the labels", func() {
		other := p.organisationWithAdministrator(superadmin, scopeOtherOrgSlug, scopeOtherAdmin)
		foreign := scopeCreateLandscape(other, "prod-eu-1", map[string]string{"stage": "prod"})

		for _, organisationID := range []string{admin.organisationID, other.organisationID} {
			_, err := scopeLandscapes(admin).SetLabels(context.Background(), &landscapev1alpha1.SetLabelsRequest{
				OrganisationId: organisationID,
				LandscapeId:    foreign.GetId(),
				Labels:         map[string]string{"stage": "dev"},
				Etag:           foreign.GetEtag(),
			})
			Expect(outcome(err)).To(Equal(accessNotFound), "the request names the organisation %s", organisationID)
		}

		listed, err := scopeLandscapes(other).ListLandscapes(context.Background(), &landscapev1alpha1.ListLandscapesRequest{
			OrganisationId: other.organisationID,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(listed.GetLandscapes()).To(HaveLen(1))
		Expect(listed.GetLandscapes()[0].GetLabels()).To(Equal(map[string]string{"stage": "prod"}))
	})

	It("hides another project from a Developer who saves values for the whole project, and stores no values", func() {
		payments := admin.b.createProject(admin.organisationID, "Payments").GetId()
		billing := admin.b.createProject(admin.organisationID, "Billing").GetId()
		developer := p.memberWith(admin, scopeDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, payments)

		_, err := scopeApplications(developer).SaveValues(context.Background(), &applicationv1alpha1.SaveValuesRequest{
			OrganisationId: admin.organisationID,
			ProjectId:      billing,
			Values: &applicationv1alpha1.Values{
				Level: applicationv1alpha1.ValueLevel_VALUE_LEVEL_PROJECT,
				Yaml:  "replicaCount: 3\n",
			},
			RequestId: uuid.NewString(),
		})
		Expect(outcome(err)).To(Equal(accessNotFound))

		stored, err := scopeApplications(admin).ListValues(context.Background(), &applicationv1alpha1.ListValuesRequest{
			OrganisationId: admin.organisationID, ProjectId: billing, IncludeHistory: true,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(stored.GetValues()).To(BeEmpty())
	})
})

func scopeApplications(m *member) applicationv1alpha1connect.ApplicationServiceClient {
	return applicationv1alpha1connect.NewApplicationServiceClient(m.b.client)
}

func scopeLandscapes(m *member) landscapev1alpha1connect.LandscapeServiceClient {
	return landscapev1alpha1connect.NewLandscapeServiceClient(m.b.client)
}

// scopeCreateLandscape creates an online landscape in the organisation of the Administrator.
func scopeCreateLandscape(admin *member, name string, labels map[string]string) *landscapev1alpha1.Landscape {
	created, err := scopeLandscapes(admin).CreateLandscape(context.Background(), &landscapev1alpha1.CreateLandscapeRequest{
		OrganisationId: admin.organisationID,
		Landscape: &landscapev1alpha1.Landscape{
			Name:           name,
			ConnectionMode: landscapev1alpha1.ConnectionMode_CONNECTION_MODE_ONLINE,
			Labels:         labels,
		},
		RequestId: uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
	return created.GetLandscape()
}

// scopeCreateApplication creates an application without a description. Its
// chart lies in a public repository, and its one ring holds the landscape.
func scopeCreateApplication(admin *member, projectID, name, landscapeID string) *applicationv1alpha1.Application {
	ctx := context.Background()
	repository, err := repositoryv1alpha1connect.NewRepositoryServiceClient(admin.b.client).CreateRepository(ctx,
		&repositoryv1alpha1.CreateRepositoryRequest{
			OrganisationId: admin.organisationID,
			ProjectId:      projectID,
			Repository:     &repositoryv1alpha1.Repository{Url: "https://github.com/northwind/" + name},
		})
	Expect(err).NotTo(HaveOccurred())

	created, err := scopeApplications(admin).CreateApplication(ctx, &applicationv1alpha1.CreateApplicationRequest{
		OrganisationId: admin.organisationID,
		ProjectId:      projectID,
		Application: &applicationv1alpha1.Application{
			Name: name,
			Sources: []*applicationv1alpha1.Source{{
				Role:         applicationv1alpha1.SourceRole_SOURCE_ROLE_CHART,
				Kind:         applicationv1alpha1.SourceKind_SOURCE_KIND_GIT,
				RepositoryId: repository.GetRepository().GetId(),
				Ref:          &applicationv1alpha1.Source_Branch{Branch: "main"},
				Paths:        []string{"deploy/chart"},
			}},
			Graph: &applicationv1alpha1.Graph{
				Rings: []*applicationv1alpha1.Ring{{Name: "production", LandscapeIds: []string{landscapeID}}},
			},
		},
		RequestId: uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
	return created.GetApplication()
}

// scopeDescribe changes the description from the version that read holds.
func scopeDescribe(m *member, projectID string, read *applicationv1alpha1.Application, description string) error {
	_, err := scopeApplications(m).UpdateApplication(context.Background(), &applicationv1alpha1.UpdateApplicationRequest{
		OrganisationId: m.organisationID,
		ProjectId:      projectID,
		Application: &applicationv1alpha1.Application{
			Id: read.GetId(), Name: read.GetName(), Description: description, Etag: read.GetEtag(),
		},
		UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"description"}},
	})
	return err
}

func scopeDescription(m *member, projectID, applicationID string) string {
	got, err := scopeApplications(m).GetApplication(context.Background(), &applicationv1alpha1.GetApplicationRequest{
		OrganisationId: m.organisationID, ProjectId: projectID, ApplicationId: applicationID,
	})
	Expect(err).NotTo(HaveOccurred())
	return got.GetApplication().GetDescription()
}
