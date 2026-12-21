package core_test

import (
	"context"

	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/structpb"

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

// The organisation and the people of the application tests.
const (
	applicationOrgSlug        = "tailspin-outfitters"
	applicationOtherOrgSlug   = "contoso-freight"
	applicationOtherAdmin     = "kofi.mensah@contoso.example"
	applicationAdmin          = "ines.carvalho@tailspin.example"
	applicationDeveloper      = "oskar.nyberg@tailspin.example"
	applicationColleague      = "hana.suzuki@tailspin.example"
	applicationProductManager = "marcus.adeyemi@tailspin.example"
)

// The outcomes of a call that a client tells apart (application spec §9).
const (
	applicationInvalidRequest = "invalid_argument INVALID_REQUEST"
	applicationNotFound       = "not_found NOT_FOUND"
	applicationStaleEtag      = "aborted STALE_ETAG"
)

var _ = Describe("an application of a project", func() {
	var (
		p          *process
		superadmin *browser
		admin      *member
		developer  *member
		payments   *projectv1alpha1.Project
		// checkout is a valid application. A test changes only what it is about.
		checkout *applicationv1alpha1.Application
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin = p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, applicationOrgSlug, applicationAdmin)
		payments = admin.b.createProject(admin.organisationID, "Payments")
		developer = p.memberWith(admin, applicationDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())

		checkout = applicationCheckout(
			applicationRepository(developer, payments, "https://github.com/tailspin/checkout-api"),
			applicationLandscape(admin, "frankfurt-canary", "canary"),
			applicationLandscapeGroup(admin, "production", "production"),
		)
	})

	It("takes a Developer from a draft in the wizard to an application with its sources and rollout graph, and leaves no draft", func() {
		applicationSaveDraft(developer, payments, 5, applicationDraftBody("checkout-api"))

		created, err := applicationCreate(developer, payments, checkout, uuid.NewString())
		Expect(err).NotTo(HaveOccurred())

		stored := applicationGet(developer, payments, created.GetId())
		Expect(stored.GetName()).To(Equal("checkout-api"))
		Expect(stored.GetDescription()).To(Equal("Checkout of the web shop"))
		Expect(stored.GetSources()).To(HaveLen(2))
		for i, source := range checkout.GetSources() {
			Expect(proto.Equal(withoutScanState(stored).GetSources()[i], source)).To(BeTrue(),
				"source %d\nstored: %v\nsent: %v", i, stored.GetSources()[i], source)
		}
		applicationExpectGraph(stored.GetGraph(), checkout.GetGraph())
		Expect(applicationDraft(developer, payments)).To(BeNil(), "the create deletes the draft")
	})

	It("makes one application of a create that a client retries, and answers both calls the same", func() {
		requestID := uuid.NewString()
		first, err := applicationCreate(developer, payments, checkout, requestID)
		Expect(err).NotTo(HaveOccurred())
		second, err := applicationCreate(developer, payments, checkout, requestID)
		Expect(err).NotTo(HaveOccurred())

		Expect(proto.Equal(first, second)).To(BeTrue(), "first: %v\nsecond: %v", first, second)
		Expect(applicationList(developer, payments).GetApplications()).To(HaveLen(1))
	})

	It("refuses an application whose rollout graph loops, creates nothing, and keeps the draft", func() {
		body := applicationDraftBody("checkout-api")
		applicationSaveDraft(developer, payments, 5, body)
		checkout.Graph.Edges = append(checkout.Graph.Edges,
			&applicationv1alpha1.Edge{FromRing: "production", ToRing: "canary"})

		_, err := applicationCreate(developer, payments, checkout, uuid.NewString())

		Expect(outcome(err)).To(Equal(applicationInvalidRequest))
		Expect(applicationList(developer, payments).GetApplications()).To(BeEmpty())
		applicationExpectDraft(applicationDraft(developer, payments), 5, body)
	})

	It("refuses an application that has values sources but no Helm chart", func() {
		checkout.Sources = checkout.GetSources()[1:]

		_, err := applicationCreate(developer, payments, checkout, uuid.NewString())

		Expect(outcome(err)).To(Equal(applicationInvalidRequest))
		Expect(applicationList(developer, payments).GetApplications()).To(BeEmpty())
	})

	It("refuses a Helm chart from an OCI registry, which Konfidence does not support yet", func() {
		checkout.Sources[0].Kind = applicationv1alpha1.SourceKind_SOURCE_KIND_OCI

		_, err := applicationCreate(developer, payments, checkout, uuid.NewString())

		Expect(outcome(err)).To(Equal(applicationInvalidRequest))
		Expect(applicationList(developer, payments).GetApplications()).To(BeEmpty())
	})

	It("refuses a values source that is no YAML file", func() {
		checkout.Sources[1].Paths = []string{"deploy/values.yaml", "README.md"}

		_, err := applicationCreate(developer, payments, checkout, uuid.NewString())

		Expect(outcome(err)).To(Equal(applicationInvalidRequest))
		Expect(applicationList(developer, payments).GetApplications()).To(BeEmpty())
	})

	It("hides a repository of another project from a Developer who names it as a source, and changes nothing", func() {
		created, err := applicationCreate(developer, payments, checkout, uuid.NewString())
		Expect(err).NotTo(HaveOccurred())
		body := applicationDraftBody("refunds-api")
		applicationSaveDraft(developer, payments, 5, body)
		billing := admin.b.createProject(admin.organisationID, "Billing")
		foreign := applicationRepository(admin, billing, "https://github.com/tailspin/invoices")
		refunds := proto.CloneOf(checkout)
		refunds.Name = "refunds-api"
		refunds.Sources[0].RepositoryId = foreign

		_, err = applicationCreate(developer, payments, refunds, uuid.NewString())
		Expect(outcome(err)).To(Equal(applicationNotFound), "a new application")
		_, err = applicationsOf(developer).ReplaceSources(context.Background(), &applicationv1alpha1.ReplaceSourcesRequest{
			OrganisationId: developer.organisationID,
			ProjectId:      payments.GetId(),
			ApplicationId:  created.GetId(),
			Sources:        refunds.GetSources(),
			Etag:           created.GetEtag(),
		})
		Expect(outcome(err)).To(Equal(applicationNotFound), "the sources of an existing application")

		Expect(applicationList(developer, payments).GetApplications()).To(HaveLen(1))
		Expect(proto.Equal(withoutScanState(applicationGet(developer, payments, created.GetId())), withoutScanState(created))).To(BeTrue(), "the application stays as it was")
		applicationExpectDraft(applicationDraft(developer, payments), 5, body)
	})

	It("hides a landscape of another organisation from a Developer who puts it into a ring", func() {
		other := p.organisationWithAdministrator(superadmin, applicationOtherOrgSlug, applicationOtherAdmin)
		checkout.Graph.Rings[0].LandscapeIds = []string{applicationLandscape(other, "frankfurt-canary", "canary")}

		_, err := applicationCreate(developer, payments, checkout, uuid.NewString())

		Expect(outcome(err)).To(Equal(applicationNotFound))
		Expect(applicationList(developer, payments).GetApplications()).To(BeEmpty())
	})

	It("brings a person back to the last step and input of the draft they left", func() {
		applicationSaveDraft(developer, payments, 2, applicationDraftBody("checkout"))
		body := applicationDraftBody("checkout-api")
		applicationSaveDraft(developer, payments, 3, body)

		applicationExpectDraft(applicationDraft(developer, payments), 3, body)
	})

	It("shows a draft to its author only, not to another Developer of the project", func() {
		colleague := p.memberWith(admin, applicationColleague, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		body := applicationDraftBody("checkout-api")
		applicationSaveDraft(developer, payments, 2, body)

		Expect(applicationDraft(colleague, payments)).To(BeNil())
		Expect(applicationList(colleague, payments).GetDraft()).To(BeNil())
		applicationExpectDraft(applicationList(developer, payments).GetDraft(), 2, body)
	})

	It("keeps the first of two changes to a rollout graph that started from the same state, and refuses the second", func() {
		manager := p.memberWith(admin, applicationProductManager, accessv1alpha1.Role_ROLE_PRODUCT_MANAGER, payments.GetId())
		created, err := applicationCreate(manager, payments, checkout, uuid.NewString())
		Expect(err).NotTo(HaveOccurred())
		canary, production := checkout.GetGraph().GetRings()[0], checkout.GetGraph().GetRings()[1]
		parallel := &applicationv1alpha1.Graph{Rings: []*applicationv1alpha1.Ring{canary, production}}
		canaryOnly := &applicationv1alpha1.Graph{Rings: []*applicationv1alpha1.Ring{canary}}

		Expect(applicationReplaceGraph(manager, payments, created, parallel)).To(Succeed())
		err = applicationReplaceGraph(manager, payments, created, canaryOnly)

		Expect(outcome(err)).To(Equal(applicationStaleEtag))
		applicationExpectGraph(applicationGet(manager, payments, created.GetId()).GetGraph(), parallel)
	})
})

// applicationCheckout is checkout-api with its chart and its production values
// in one repository. It goes to one landscape first, then to a landscape group.
func applicationCheckout(repositoryID, landscapeID, landscapeGroupID string) *applicationv1alpha1.Application {
	return &applicationv1alpha1.Application{
		Name:        "checkout-api",
		Description: "Checkout of the web shop",
		Sources: []*applicationv1alpha1.Source{
			{
				Role:         applicationv1alpha1.SourceRole_SOURCE_ROLE_CHART,
				Kind:         applicationv1alpha1.SourceKind_SOURCE_KIND_GIT,
				RepositoryId: repositoryID,
				Ref:          &applicationv1alpha1.Source_TagPattern{TagPattern: "v1.*"},
				Paths:        []string{"charts/checkout-api"},
			},
			{
				Role:         applicationv1alpha1.SourceRole_SOURCE_ROLE_VALUES,
				Kind:         applicationv1alpha1.SourceKind_SOURCE_KIND_GIT,
				RepositoryId: repositoryID,
				Ref:          &applicationv1alpha1.Source_Branch{Branch: "main"},
				Paths:        []string{"deploy/values.yaml", "deploy/values-production.yaml"},
			},
		},
		Graph: &applicationv1alpha1.Graph{
			Rings: []*applicationv1alpha1.Ring{
				{Name: "canary", LandscapeIds: []string{landscapeID}},
				{Name: "production", LandscapeGroupIds: []string{landscapeGroupID}},
			},
			Edges: []*applicationv1alpha1.Edge{{FromRing: "canary", ToRing: "production"}},
		},
	}
}

// applicationsOf is ApplicationService on the public port, in the browser of m.
func applicationsOf(m *member) applicationv1alpha1connect.ApplicationServiceClient {
	return applicationv1alpha1connect.NewApplicationServiceClient(m.b.client)
}

func applicationCreate(m *member, project *projectv1alpha1.Project, application *applicationv1alpha1.Application, requestID string) (*applicationv1alpha1.Application, error) {
	res, err := applicationsOf(m).CreateApplication(context.Background(), &applicationv1alpha1.CreateApplicationRequest{
		OrganisationId: m.organisationID,
		ProjectId:      project.GetId(),
		Application:    application,
		RequestId:      requestID,
	})
	if err != nil {
		return nil, err
	}
	return res.GetApplication(), nil
}

func applicationGet(m *member, project *projectv1alpha1.Project, applicationID string) *applicationv1alpha1.Application {
	res, err := applicationsOf(m).GetApplication(context.Background(), &applicationv1alpha1.GetApplicationRequest{
		OrganisationId: m.organisationID,
		ProjectId:      project.GetId(),
		ApplicationId:  applicationID,
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetApplication()
}

func applicationList(m *member, project *projectv1alpha1.Project) *applicationv1alpha1.ListApplicationsResponse {
	res, err := applicationsOf(m).ListApplications(context.Background(), &applicationv1alpha1.ListApplicationsRequest{
		OrganisationId: m.organisationID,
		ProjectId:      project.GetId(),
	})
	Expect(err).NotTo(HaveOccurred())
	return res
}

// applicationReplaceGraph replaces the rollout graph from the state of the
// application that the caller read.
func applicationReplaceGraph(m *member, project *projectv1alpha1.Project, read *applicationv1alpha1.Application, graph *applicationv1alpha1.Graph) error {
	_, err := applicationsOf(m).ReplaceGraph(context.Background(), &applicationv1alpha1.ReplaceGraphRequest{
		OrganisationId: m.organisationID,
		ProjectId:      project.GetId(),
		ApplicationId:  read.GetId(),
		Graph:          graph,
		Etag:           read.GetEtag(),
	})
	return err
}

// applicationDraftBody is what the wizard holds after its first steps. The core
// does not read it.
func applicationDraftBody(name string) *structpb.Struct {
	body, err := structpb.NewStruct(map[string]any{
		"name":    name,
		"sources": []any{map[string]any{"role": "CHART", "branch": "main"}},
	})
	Expect(err).NotTo(HaveOccurred())
	return body
}

func applicationSaveDraft(m *member, project *projectv1alpha1.Project, step int32, body *structpb.Struct) {
	_, err := applicationsOf(m).SaveDraft(context.Background(), &applicationv1alpha1.SaveDraftRequest{
		OrganisationId: m.organisationID,
		ProjectId:      project.GetId(),
		Draft:          &applicationv1alpha1.Draft{Step: step, Body: body},
	})
	Expect(err).NotTo(HaveOccurred())
}

// applicationDraft returns the draft of m in the project, or nil without one.
func applicationDraft(m *member, project *projectv1alpha1.Project) *applicationv1alpha1.Draft {
	res, err := applicationsOf(m).GetDraft(context.Background(), &applicationv1alpha1.GetDraftRequest{
		OrganisationId: m.organisationID,
		ProjectId:      project.GetId(),
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetDraft()
}

func applicationExpectDraft(draft *applicationv1alpha1.Draft, step int32, body *structpb.Struct) {
	GinkgoHelper()
	Expect(draft).NotTo(BeNil(), "the person has a draft")
	Expect(draft.GetStep()).To(Equal(step))
	Expect(proto.Equal(draft.GetBody(), body)).To(BeTrue(), "stored: %v\nsaved: %v", draft.GetBody(), body)
}

// applicationExpectGraph compares two rollout graphs. The order of rings,
// members, and edges carries no meaning.
func applicationExpectGraph(got, want *applicationv1alpha1.Graph) {
	GinkgoHelper()
	Expect(applicationRings(got)).To(ConsistOf(applicationRings(want)))
	Expect(applicationEdges(got)).To(ConsistOf(applicationEdges(want)))
}

// applicationRings names each member of each ring, as "ring: member".
func applicationRings(graph *applicationv1alpha1.Graph) []string {
	members := []string{}
	for _, ring := range graph.GetRings() {
		for _, id := range ring.GetLandscapeGroupIds() {
			members = append(members, ring.GetName()+": "+id)
		}
		for _, id := range ring.GetLandscapeIds() {
			members = append(members, ring.GetName()+": "+id)
		}
	}
	return members
}

// applicationEdges names each edge, as "from -> to".
func applicationEdges(graph *applicationv1alpha1.Graph) []string {
	edges := []string{}
	for _, edge := range graph.GetEdges() {
		edges = append(edges, edge.GetFromRing()+" -> "+edge.GetToRing())
	}
	return edges
}

// applicationRepository adds a public repository to the project and returns its ID.
func applicationRepository(m *member, project *projectv1alpha1.Project, url string) string {
	client := repositoryv1alpha1connect.NewRepositoryServiceClient(m.b.client)
	res, err := client.CreateRepository(context.Background(), &repositoryv1alpha1.CreateRepositoryRequest{
		OrganisationId: m.organisationID,
		ProjectId:      project.GetId(),
		Repository:     &repositoryv1alpha1.Repository{Url: url},
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetRepository().GetId()
}

// withoutScanState returns a copy of the application without the scan state of
// its sources, which the scanner changes and a caller never sends.
func withoutScanState(a *applicationv1alpha1.Application) *applicationv1alpha1.Application {
	c := proto.CloneOf(a)
	for _, src := range c.GetSources() {
		src.ScanState = nil
	}
	return c
}

// applicationLandscape creates a landscape of the stage and returns its ID.
func applicationLandscape(m *member, name, stage string) string {
	client := landscapev1alpha1connect.NewLandscapeServiceClient(m.b.client)
	res, err := client.CreateLandscape(context.Background(), &landscapev1alpha1.CreateLandscapeRequest{
		OrganisationId: m.organisationID,
		Landscape: &landscapev1alpha1.Landscape{
			Name:           name,
			ConnectionMode: landscapev1alpha1.ConnectionMode_CONNECTION_MODE_ONLINE,
			Labels:         map[string]string{"stage": stage},
		},
		RequestId: uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetLandscape().GetId()
}

// applicationLandscapeGroup creates a landscape group over every landscape of
// the stage and returns its ID.
func applicationLandscapeGroup(m *member, name, stage string) string {
	client := landscapev1alpha1connect.NewLandscapeServiceClient(m.b.client)
	res, err := client.CreateLandscapeGroup(context.Background(), &landscapev1alpha1.CreateLandscapeGroupRequest{
		OrganisationId: m.organisationID,
		LandscapeGroup: &landscapev1alpha1.LandscapeGroup{
			Name:     name,
			Selector: map[string]string{"stage": stage},
		},
		RequestId: uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetLandscapeGroup().GetId()
}
