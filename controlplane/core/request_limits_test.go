package core_test

import (
	"context"
	"fmt"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/structpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

// The organisation and the people of these tests.
const (
	requestLimitsOrgSlug   = "northwind-traders"
	requestLimitsAdmin     = "amara.okafor@northwind.example"
	requestLimitsDeveloper = "jonas.weber@northwind.example"
)

// requestLimitsRings is far above the 50 rings that a rollout graph may hold.
const requestLimitsRings = 5000

// The core bounds the cost of a request before its handler runs (public API spec §3, §11, D-942).
var _ = Describe("the cost of a request that a client sends", func() {
	var (
		p         *process
		admin     *member
		payments  *projectv1alpha1.Project
		developer *member
		checkout  *applicationv1alpha1.Application
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, requestLimitsOrgSlug, requestLimitsAdmin)
		payments = admin.b.createProject(admin.organisationID, "Payments")
		developer = p.memberWith(admin, requestLimitsDeveloper, accessv1alpha1.Role_ROLE_DEVELOPER, payments.GetId())
		canary := applicationLandscape(admin, "frankfurt-canary", "canary")
		checkout = applicationCheckout(
			applicationRepository(developer, payments, "https://github.com/northwind/checkout-api"),
			canary,
			applicationLandscapeGroup(admin, "production", "production"),
		)
		checkout.Graph = requestLimitsChain(requestLimitsRings, canary)
	})

	Context("when a caller without a session sends an application with a graph of 5,000 rings", func() {
		It("refuses the caller as unauthenticated before it checks the graph", func() {
			anonymous := &member{b: p.newBrowser(), organisationID: admin.organisationID}

			_, err := applicationCreate(anonymous, payments, checkout, uuid.NewString())

			Expect(outcome(err)).To(Equal(loginRequired))
		})
	})

	Context("when a member sends an application with a graph of 5,000 rings", func() {
		It("refuses the graph within a second, names the rings, and creates no application", func() {
			started := time.Now()
			_, err := applicationCreate(developer, payments, checkout, uuid.NewString())
			took := time.Since(started)

			Expect(outcome(err)).To(Equal(inputRulesRefused))
			_, bad := errorDetails(err)
			Expect(violatedFields(bad)).To(ContainElement(HaveSuffix("rings")))
			Expect(took).To(BeNumerically("<", time.Second), "the refusal took %s", took)
			Expect(applicationList(developer, payments).GetApplications()).To(BeEmpty())
		})
	})

	Context("when the wizard saves a draft nested 40 levels deep", func() {
		It("refuses the draft and stores none", func() {
			_, err := applicationsOf(developer).SaveDraft(context.Background(), &applicationv1alpha1.SaveDraftRequest{
				OrganisationId: developer.organisationID,
				ProjectId:      payments.GetId(),
				Draft:          &applicationv1alpha1.Draft{Step: 2, Body: requestLimitsNested(40)},
			})

			Expect(outcome(err)).To(Equal(inputRulesRefused))
			Expect(applicationDraft(developer, payments)).To(BeNil())
		})
	})

	// Go's \S counts only ASCII spaces, so a no-break space passed as a name (project spec §7).
	Context("when the name of a new project is only a no-break space", func() {
		It("refuses the project and lists none by that name", func() {
			_, err := projectCreate(admin, "\u00a0", "Card and SEPA payments of the shop", uuid.NewString())

			Expect(outcome(err)).To(HavePrefix("invalid_argument"))
			names := []string{}
			for _, project := range projectList(admin, "").GetProjects() {
				names = append(names, project.GetName())
			}
			Expect(names).To(ConsistOf("Payments"))
		})
	})
})

// requestLimitsChain is a rollout graph of n rings in a row, each after the one
// before, all on the same landscape.
func requestLimitsChain(n int, landscapeID string) *applicationv1alpha1.Graph {
	graph := &applicationv1alpha1.Graph{}
	for i := range n {
		graph.Rings = append(graph.Rings, &applicationv1alpha1.Ring{Name: fmt.Sprintf("ring-%d", i), LandscapeIds: []string{landscapeID}})
		if i > 0 {
			graph.Edges = append(graph.Edges, &applicationv1alpha1.Edge{FromRing: fmt.Sprintf("ring-%d", i-1), ToRing: fmt.Sprintf("ring-%d", i)})
		}
	}
	return graph
}

// requestLimitsNested is a draft body whose "next" key nests a mapping depth times.
func requestLimitsNested(depth int) *structpb.Struct {
	body := map[string]any{"name": "checkout-api"}
	for range depth {
		body = map[string]any{"next": body}
	}
	nested, err := structpb.NewStruct(body)
	Expect(err).NotTo(HaveOccurred())
	return nested
}
