package core_test

import (
	"context"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/fieldmaskpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	landscapev1alpha1 "konfidence.cloud/api/konfidence/landscape/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/api/konfidence/repository/v1alpha1/repositoryv1alpha1connect"
	"konfidence.cloud/controlplane/core"
)

// The organisation and the Administrator of these tests.
const (
	pagingOrgSlug = "fabrikam-foods"
	pagingAdmin   = "lena.hoffmann@fabrikam.example"
)

var _ = Describe("a client that works with applications, repositories, and landscapes", func() {
	var (
		admin   *member
		project *projectv1alpha1.Project
	)

	BeforeEach(func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, pagingOrgSlug, pagingAdmin)
		project = admin.b.createProject(admin.organisationID, "Orders")
	})

	It("reads every entry of each list exactly once, page by page", func() {
		ctx := context.Background()
		org, prj := admin.organisationID, project.GetId()
		repositories := repositoryv1alpha1connect.NewRepositoryServiceClient(admin.b.client)
		for i := range 3 {
			landscapeID := applicationLandscape(admin, fmt.Sprintf("landscape-%d", i), "prod")
			groupID := applicationLandscapeGroup(admin, fmt.Sprintf("group-%d", i), "prod")
			repositoryID := applicationRepository(admin, project, fmt.Sprintf("https://github.com/fabrikam/shop-%d", i))
			credential := credentialWithToken(repositoryToken())
			credential.metadata["name"] = fmt.Sprintf("reader-%d", i)
			Expect(repositoryOutcome(credentialCreate(admin, prj, credential, uuid.NewString()))).To(Equal("success"))
			application := applicationCheckout(repositoryID, landscapeID, groupID)
			application.Name = fmt.Sprintf("shop-%d", i)
			created, err := applicationCreate(admin, project, application, uuid.NewString())
			Expect(err).NotTo(HaveOccurred())
			_, err = valuesSave(admin, prj, valuesOfApplication(created, valuesTwoReplicas))
			Expect(err).NotTo(HaveOccurred())
		}

		pagingExpectThree("applications", func(token string) ([]string, string, error) {
			res, err := applicationsOf(admin).ListApplications(ctx, &applicationv1alpha1.ListApplicationsRequest{
				OrganisationId: org, ProjectId: prj, PageSize: 2, PageToken: token,
			})
			return pagingKeys(res.GetApplications(), (*applicationv1alpha1.Application).GetId), res.GetNextPageToken(), err
		})
		pagingExpectThree("values", func(token string) ([]string, string, error) {
			res, err := applicationsOf(admin).ListValues(ctx, &applicationv1alpha1.ListValuesRequest{
				OrganisationId: org, ProjectId: prj, PageSize: 2, PageToken: token,
			})
			return pagingKeys(res.GetValues(), (*applicationv1alpha1.Values).GetApplicationId), res.GetNextPageToken(), err
		})
		pagingExpectThree("repositories", func(token string) ([]string, string, error) {
			res, err := repositories.ListRepositories(ctx, &repositoryv1alpha1.ListRepositoriesRequest{
				OrganisationId: org, ProjectId: prj, PageSize: 2, PageToken: token,
			})
			return pagingKeys(res.GetRepositories(), (*repositoryv1alpha1.Repository).GetId), res.GetNextPageToken(), err
		})
		pagingExpectThree("credentials", func(token string) ([]string, string, error) {
			res, err := repositories.ListCredentials(ctx, &repositoryv1alpha1.ListCredentialsRequest{
				OrganisationId: org, ProjectId: prj, PageSize: 2, PageToken: token,
			})
			return pagingKeys(res.GetCredentials(), (*repositoryv1alpha1.Credential).GetId), res.GetNextPageToken(), err
		})
		pagingExpectThree("landscapes", func(token string) ([]string, string, error) {
			res, err := landscapeClient(admin).ListLandscapes(ctx, &landscapev1alpha1.ListLandscapesRequest{
				OrganisationId: org, PageSize: 2, PageToken: token,
			})
			return pagingKeys(res.GetLandscapes(), (*landscapev1alpha1.Landscape).GetId), res.GetNextPageToken(), err
		})
		pagingExpectThree("landscape groups", func(token string) ([]string, string, error) {
			res, err := landscapeClient(admin).ListLandscapeGroups(ctx, &landscapev1alpha1.ListLandscapeGroupsRequest{
				OrganisationId: org, PageSize: 2, PageToken: token,
			})
			return pagingKeys(res.GetLandscapeGroups(), (*landscapev1alpha1.LandscapeGroup).GetId), res.GetNextPageToken(), err
		})
	})

	It("learns that an update names an ID of another type, instead of a missing resource", func() {
		ctx := context.Background()
		org, prj := admin.organisationID, project.GetId()
		landscapeID := applicationLandscape(admin, "rotterdam", "prod")
		groupID := applicationLandscapeGroup(admin, "production", "prod")
		repositoryID := applicationRepository(admin, project, "https://github.com/fabrikam/shop")
		application, err := applicationCreate(admin, project, applicationCheckout(repositoryID, landscapeID, groupID), uuid.NewString())
		Expect(err).NotTo(HaveOccurred())

		wrong := proto.CloneOf(application)
		wrong.Id = repositoryID
		_, err = applicationsOf(admin).UpdateApplication(ctx, &applicationv1alpha1.UpdateApplicationRequest{
			OrganisationId: org, ProjectId: prj, Application: wrong,
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"description"}},
		})
		Expect(outcome(err)).To(Equal(applicationInvalidRequest), "an application")

		_, err = repositoryv1alpha1connect.NewRepositoryServiceClient(admin.b.client).UpdateRepository(ctx,
			&repositoryv1alpha1.UpdateRepositoryRequest{
				OrganisationId: org, ProjectId: prj,
				Repository: &repositoryv1alpha1.Repository{Id: application.GetId(), Etag: application.GetEtag()},
				UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"credential_id"}},
			})
		Expect(outcome(err)).To(Equal(applicationInvalidRequest), "a repository")

		_, err = landscapeClient(admin).UpdateLandscapeGroup(ctx, &landscapev1alpha1.UpdateLandscapeGroupRequest{
			OrganisationId: org,
			LandscapeGroup: &landscapev1alpha1.LandscapeGroup{
				Id: landscapeID, Name: "production", Selector: map[string]string{"stage": "prod"}, Etag: application.GetEtag(),
			},
			UpdateMask: &fieldmaskpb.FieldMask{Paths: []string{"name"}},
		})
		Expect(outcome(err)).To(Equal(applicationInvalidRequest), "a landscape group")
	})
})

// pagingExpectThree reads a list to its end, which holds three entries on two pages.
func pagingExpectThree(list string, page func(token string) ([]string, string, error)) {
	GinkgoHelper()
	first, token, err := page("")
	Expect(err).NotTo(HaveOccurred(), list)
	Expect(first).To(HaveLen(2), list)
	Expect(token).NotTo(BeEmpty(), list)
	second, token, err := page(token)
	Expect(err).NotTo(HaveOccurred(), list)
	Expect(second).To(HaveLen(1), list)
	Expect(token).To(BeEmpty(), list)
	Expect(first).NotTo(ContainElement(second[0]), list)
}

func pagingKeys[T any](entries []*T, key func(*T) string) []string {
	var keys []string
	for _, entry := range entries {
		keys = append(keys, key(entry))
	}
	return keys
}
