package core_test

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	"konfidence.cloud/api/konfidence/application/v1alpha1/applicationv1alpha1connect"
	landscapev1alpha1 "konfidence.cloud/api/konfidence/landscape/v1alpha1"
	"konfidence.cloud/api/konfidence/landscape/v1alpha1/landscapev1alpha1connect"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/api/konfidence/repository/v1alpha1/repositoryv1alpha1connect"
	"konfidence.cloud/controlplane/core"
)

// The organisation and the people of these tests.
const (
	valuesOrgSlug   = "northwind-logistics"
	valuesAdmin     = "priya.raman@northwind.example"
	valuesDeveloper = "jonas.weber@northwind.example"
	valuesViewer    = "mara.okafor@northwind.example"
)

// The application of these tests, as its Developer enters it.
const (
	valuesApplicationName        = "checkout-api"
	valuesApplicationDescription = "Takes the orders of the web shop"
	valuesBranch                 = "release/winter-sale"
	valuesChartPath              = "deploy/charts/checkout"
	valuesFilePath               = "deploy/settings/production.yaml"
)

// Two saves of the same values, before and after the Developer scales up.
const (
	valuesTwoReplicas  = "replicaCount: 2\ningress:\n  host: orders.shop.example\n"
	valuesFiveReplicas = "replicaCount: 5\ningress:\n  host: orders.shop.example\n"
)

const valuesPermissionDenied = "permission_denied PERMISSION_DENIED"

var _ = Describe("the values of an application", func() {
	var (
		p         *process
		admin     *member
		developer *member
		project   *projectv1alpha1.Project
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, valuesOrgSlug, valuesAdmin)
		project = admin.b.createProject(admin.organisationID, "Web shop")
		developer = p.memberWith(admin, valuesDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, project.GetId())
	})

	It("keep the first version unchanged when a Developer saves a second one", func() {
		application := valuesCreateApplication(admin, developer, project.GetId())

		first, err := valuesSave(developer, project.GetId(), valuesOfApplication(application, valuesTwoReplicas))
		Expect(err).NotTo(HaveOccurred())
		Expect(first.GetValues().GetNumber()).To(BeEquivalentTo(1))
		second, err := valuesSave(developer, project.GetId(), valuesOfApplication(application, valuesFiveReplicas))
		Expect(err).NotTo(HaveOccurred())
		Expect(second.GetValues().GetNumber()).To(BeEquivalentTo(2))

		newest := valuesList(developer, project.GetId(), application.GetId(), false)
		Expect(newest).To(HaveLen(1), "without the history, the list holds the newest version only")
		Expect(newest).To(HaveKeyWithValue(int64(2), HaveField("GetYaml()", valuesFiveReplicas)))

		history := valuesList(developer, project.GetId(), application.GetId(), true)
		Expect(history).To(HaveLen(2))
		Expect(history).To(HaveKeyWithValue(int64(1), HaveField("GetYaml()", valuesTwoReplicas)))
		Expect(history).To(HaveKeyWithValue(int64(2), HaveField("GetYaml()", valuesFiveReplicas)))
		Expect(proto.Equal(history[1], first.GetValues())).To(BeTrue(),
			"after the first save: %v\nafter the second save: %v", first.GetValues(), history[1])
	})

	It("get one version from a save that a client retries", func() {
		application := valuesCreateApplication(admin, developer, project.GetId())
		save := &applicationv1alpha1.SaveValuesRequest{
			OrganisationId: developer.organisationID,
			ProjectId:      project.GetId(),
			Values:         valuesOfApplication(application, valuesTwoReplicas),
			RequestId:      uuid.NewString(),
		}

		first, err := valuesClient(developer).SaveValues(context.Background(), save)
		Expect(err).NotTo(HaveOccurred())
		retried, err := valuesClient(developer).SaveValues(context.Background(), save)
		Expect(err).NotTo(HaveOccurred())

		Expect(proto.Equal(retried, first)).To(BeTrue(), "first: %v\nretried: %v", first, retried)
		Expect(valuesList(developer, project.GetId(), application.GetId(), true)).To(HaveLen(1))
	})

	It("stay with their ring when the rollout graph gets another ring", func() {
		application := valuesCreateApplication(admin, developer, project.GetId())
		first, err := valuesSave(developer, project.GetId(), valuesOfRing(application, "production", valuesTwoReplicas))
		Expect(err).NotTo(HaveOccurred())
		landscape := applicationLandscape(admin, "antwerp", "canary")

		valuesReplaceRings(admin, project, application, append(application.GetGraph().GetRings(),
			&applicationv1alpha1.Ring{Name: "canary", LandscapeIds: []string{landscape}}))

		Expect(valuesList(developer, project.GetId(), application.GetId(), false)).To(
			HaveKeyWithValue(int64(1), HaveField("GetScopeId()", "production")))
		second, err := valuesSave(developer, project.GetId(), valuesOfRing(application, "production", valuesFiveReplicas))
		Expect(err).NotTo(HaveOccurred())
		Expect(second.GetValues().GetNumber()).To(Equal(first.GetValues().GetNumber() + 1))
	})

	It("leave the list when their ring leaves the rollout graph", func() {
		application := valuesCreateApplication(admin, developer, project.GetId())
		_, err := valuesSave(developer, project.GetId(), valuesOfRing(application, "production", valuesTwoReplicas))
		Expect(err).NotTo(HaveOccurred())
		landscape := applicationLandscape(admin, "antwerp", "canary")

		valuesReplaceRings(admin, project, application,
			[]*applicationv1alpha1.Ring{{Name: "canary", LandscapeIds: []string{landscape}}})

		Expect(valuesList(developer, project.GetId(), application.GetId(), true)).To(BeEmpty())
	})

	It("refuse a text with two YAML documents, and store nothing", func() {
		application := valuesCreateApplication(admin, developer, project.GetId())

		_, err := valuesSave(developer, project.GetId(),
			valuesOfApplication(application, valuesTwoReplicas+"---\n"+valuesFiveReplicas))

		Expect(outcome(err)).To(Equal(applicationInvalidRequest))
		Expect(valuesList(developer, project.GetId(), application.GetId(), true)).To(BeEmpty())
	})

	It("refuse a save by a Viewer, for the application and for the whole project, and store nothing", func() {
		application := valuesCreateApplication(admin, developer, project.GetId())
		viewer := p.memberWith(admin, valuesViewer, accessv1alpha1.Role_ROLE_VIEWER, project.GetId())

		_, err := valuesSave(viewer, project.GetId(), valuesOfApplication(application, valuesFiveReplicas))
		Expect(outcome(err)).To(Equal(valuesPermissionDenied), "values of the application")
		_, err = valuesSave(viewer, project.GetId(), &applicationv1alpha1.Values{
			Level: applicationv1alpha1.ValueLevel_VALUE_LEVEL_PROJECT, Yaml: valuesFiveReplicas,
		})
		Expect(outcome(err)).To(Equal(valuesPermissionDenied), "values of the project")

		Expect(p.count(`SELECT count(*) FROM application."values"`)).To(BeZero())
	})

	It("stay out of the log, like the branch and the configured paths of the application", func() {
		application := valuesCreateApplication(admin, developer, project.GetId())
		_, err := valuesSave(developer, project.GetId(), valuesOfApplication(application, valuesTwoReplicas))
		Expect(err).NotTo(HaveOccurred())

		logs := p.logs.String()
		Expect(logs).To(ContainSubstring("project created"), "the test reads the log of the core")
		for _, hidden := range []string{
			valuesApplicationName, valuesApplicationDescription,
			valuesBranch, valuesChartPath, valuesFilePath,
			"replicaCount", "orders.shop.example",
		} {
			Expect(logs).NotTo(ContainSubstring(hidden))
		}
	})
})

// valuesCreateApplication creates an application as the Developer. Its chart and
// its values file lie in one public repository, and its one ring holds a
// landscape that the Administrator created.
func valuesCreateApplication(admin, developer *member, projectID string) *applicationv1alpha1.Application {
	ctx := context.Background()
	landscape, err := landscapev1alpha1connect.NewLandscapeServiceClient(admin.b.client).CreateLandscape(ctx,
		&landscapev1alpha1.CreateLandscapeRequest{
			OrganisationId: admin.organisationID,
			Landscape: &landscapev1alpha1.Landscape{
				Name: "rotterdam", ConnectionMode: landscapev1alpha1.ConnectionMode_CONNECTION_MODE_ONLINE,
			},
			RequestId: uuid.NewString(),
		})
	Expect(err).NotTo(HaveOccurred())
	repository, err := repositoryv1alpha1connect.NewRepositoryServiceClient(developer.b.client).CreateRepository(ctx,
		&repositoryv1alpha1.CreateRepositoryRequest{
			OrganisationId: developer.organisationID,
			ProjectId:      projectID,
			Repository:     &repositoryv1alpha1.Repository{Url: "https://github.com/northwind/web-shop"},
		})
	Expect(err).NotTo(HaveOccurred())

	source := func(role applicationv1alpha1.SourceRole, path string) *applicationv1alpha1.Source {
		return &applicationv1alpha1.Source{
			Role:         role,
			Kind:         applicationv1alpha1.SourceKind_SOURCE_KIND_GIT,
			RepositoryId: repository.GetRepository().GetId(),
			Ref:          &applicationv1alpha1.Source_Branch{Branch: valuesBranch},
			Paths:        []string{path},
		}
	}
	created, err := valuesClient(developer).CreateApplication(ctx, &applicationv1alpha1.CreateApplicationRequest{
		OrganisationId: developer.organisationID,
		ProjectId:      projectID,
		Application: &applicationv1alpha1.Application{
			Name:        valuesApplicationName,
			Description: valuesApplicationDescription,
			Sources: []*applicationv1alpha1.Source{
				source(applicationv1alpha1.SourceRole_SOURCE_ROLE_CHART, valuesChartPath),
				source(applicationv1alpha1.SourceRole_SOURCE_ROLE_VALUES, valuesFilePath),
			},
			Graph: &applicationv1alpha1.Graph{Rings: []*applicationv1alpha1.Ring{
				{Name: "production", LandscapeIds: []string{landscape.GetLandscape().GetId()}},
			}},
		},
		RequestId: uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
	return created.GetApplication()
}

func valuesClient(m *member) applicationv1alpha1connect.ApplicationServiceClient {
	return applicationv1alpha1connect.NewApplicationServiceClient(m.b.client)
}

// valuesOfApplication is the input of a save on the level of the application.
func valuesOfApplication(application *applicationv1alpha1.Application, yaml string) *applicationv1alpha1.Values {
	return &applicationv1alpha1.Values{
		Level:         applicationv1alpha1.ValueLevel_VALUE_LEVEL_APPLICATION,
		ApplicationId: application.GetId(),
		Yaml:          yaml,
	}
}

// valuesOfRing is the input of a save on the level of one ring.
func valuesOfRing(application *applicationv1alpha1.Application, ring, yaml string) *applicationv1alpha1.Values {
	return &applicationv1alpha1.Values{
		Level:         applicationv1alpha1.ValueLevel_VALUE_LEVEL_RING,
		ApplicationId: application.GetId(),
		ScopeId:       ring,
		Yaml:          yaml,
	}
}

// valuesReplaceRings gives the application these rings, without an edge.
func valuesReplaceRings(m *member, project *projectv1alpha1.Project, application *applicationv1alpha1.Application, rings []*applicationv1alpha1.Ring) {
	GinkgoHelper()
	Expect(applicationReplaceGraph(m, project, application, &applicationv1alpha1.Graph{Rings: rings})).To(Succeed())
}

// valuesSave saves the values as the member, with a new request ID.
func valuesSave(m *member, projectID string, values *applicationv1alpha1.Values) (*applicationv1alpha1.SaveValuesResponse, error) {
	return valuesClient(m).SaveValues(context.Background(), &applicationv1alpha1.SaveValuesRequest{
		OrganisationId: m.organisationID,
		ProjectId:      projectID,
		Values:         values,
		RequestId:      uuid.NewString(),
	})
}

// valuesList lists the values of the application by version number, with every
// older version if history is set.
func valuesList(m *member, projectID, applicationID string, history bool) map[int64]*applicationv1alpha1.Values {
	listed, err := valuesClient(m).ListValues(context.Background(), &applicationv1alpha1.ListValuesRequest{
		OrganisationId: m.organisationID,
		ProjectId:      projectID,
		ApplicationId:  applicationID,
		IncludeHistory: history,
	})
	Expect(err).NotTo(HaveOccurred())
	versions := map[int64]*applicationv1alpha1.Values{}
	for _, values := range listed.GetValues() {
		versions[values.GetNumber()] = values
	}
	Expect(versions).To(HaveLen(len(listed.GetValues())), "no version number repeats")
	return versions
}
