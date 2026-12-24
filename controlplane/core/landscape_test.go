package core_test

import (
	"context"
	"encoding/json"
	"strings"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"google.golang.org/protobuf/encoding/protojson"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	landscapev1alpha1 "konfidence.cloud/api/konfidence/landscape/v1alpha1"
	"konfidence.cloud/api/konfidence/landscape/v1alpha1/landscapev1alpha1connect"
	"konfidence.cloud/controlplane/core"
)

// The organisation and the people of these tests.
const (
	landscapeOrgSlug = "meridian-rail"
	landscapeAdmin   = "ines.carvalho@meridian-rail.example"
	landscapeGuest   = "tomasz.zielinski@meridian-rail.example"
)

var _ = Describe("the landscapes of an organisation", func() {
	var (
		p     *process
		admin *member
	)

	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, landscapeOrgSlug, landscapeAdmin)
	})

	It("keeps a new landscape waiting for its bridge, and hands out no one-time code", func() {
		created := landscapeCreate(admin, "prod-eu-west", map[string]string{"stage": "prod"})

		Expect(created.GetLandscape().GetEnrolmentState()).To(Equal(landscapev1alpha1.EnrolmentState_ENROLMENT_STATE_PENDING))
		Expect(created.GetLandscape().GetKeyFingerprint()).To(BeEmpty(), "no bridge has shown a key yet")

		// Read as a REST client does, so a code in any field of the answer shows up.
		answer := landscapeAnswer(created)
		Expect(answer).To(HaveLen(1), "the answer holds the landscape and nothing beside it")
		Expect(answer).To(HaveKey("landscape"))
		for field := range answer["landscape"] {
			Expect(strings.ToLower(field)).NotTo(ContainSubstring("code"), "the landscape carries no one-time code")
		}

		listed := landscapeList(admin)
		Expect(listed.GetLandscapes()).To(HaveLen(1))
		Expect(listed.GetLandscapes()[0].GetId()).To(Equal(created.GetLandscape().GetId()))
		Expect(listed.GetLandscapes()[0].GetName()).To(Equal("prod-eu-west"))
		Expect(listed.GetLandscapes()[0].GetEnrolmentState()).To(Equal(landscapev1alpha1.EnrolmentState_ENROLMENT_STATE_PENDING))
	})

	It("hands out each pairing code only once and replaces it on the next issue", func() {
		created := landscapeCreate(admin, "pair-online", nil).GetLandscape()
		issue := func() *landscapev1alpha1.IssueEnrolmentCodeResponse {
			answer, err := landscapeClient(admin).IssueEnrolmentCode(context.Background(), &landscapev1alpha1.IssueEnrolmentCodeRequest{
				OrganisationId: admin.organisationID, LandscapeId: created.GetId(),
			})
			Expect(err).NotTo(HaveOccurred())
			return answer
		}
		first := issue()
		Expect(first.GetCode()).To(HaveLen(64), "the code has 256 bits of random input")
		Expect(first.GetExpireTime().AsTime()).To(BeTemporally("~", time.Now().Add(24*time.Hour), time.Minute))
		second := issue()
		Expect(second.GetCode()).NotTo(Equal(first.GetCode()))
		listed := landscapeList(admin).GetLandscapes()
		Expect(listed).To(HaveLen(1))
		body, err := json.Marshal(listed)
		Expect(err).NotTo(HaveOccurred())
		Expect(string(body)).NotTo(ContainSubstring(first.GetCode()))
		Expect(string(body)).NotTo(ContainSubstring(second.GetCode()))
		Expect(p.logs.String()).NotTo(ContainSubstring(first.GetCode()))
		Expect(p.logs.String()).NotTo(ContainSubstring(second.GetCode()))
	})

	It("refuses a pairing code for a landscape that is not online", func() {
		created, err := landscapeClient(admin).CreateLandscape(context.Background(), &landscapev1alpha1.CreateLandscapeRequest{
			OrganisationId: admin.organisationID,
			RequestId:      uuid.NewString(),
			Landscape: &landscapev1alpha1.Landscape{
				Name: "offline-pair", ConnectionMode: landscapev1alpha1.ConnectionMode_CONNECTION_MODE_OFFLINE,
			},
		})
		Expect(err).NotTo(HaveOccurred())
		_, err = landscapeClient(admin).IssueEnrolmentCode(context.Background(), &landscapev1alpha1.IssueEnrolmentCodeRequest{
			OrganisationId: admin.organisationID, LandscapeId: created.GetLandscape().GetId(),
		})
		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
	})

	It("lets the Administrator issue a code but not a member without landscape management", func() {
		created := landscapeCreate(admin, "restricted-pair", nil).GetLandscape()
		project := admin.b.createProject(admin.organisationID, "Pairing access")
		guest := p.memberWith(admin, landscapeGuest, accessv1alpha1.Role_ROLE_DEVELOPER, project.GetId())
		_, err := landscapeClient(guest).IssueEnrolmentCode(context.Background(), &landscapev1alpha1.IssueEnrolmentCodeRequest{
			OrganisationId: admin.organisationID, LandscapeId: created.GetId(),
		})
		Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
	})

	It("shows a member without a role only the name, the labels, and the deploy mode of a landscape", func() {
		created := landscapeCreate(admin, "prod-eu-west", map[string]string{"stage": "prod"}).GetLandscape()
		project := admin.b.createProject(admin.organisationID, "Timetable")
		guest := p.memberWith(admin, landscapeGuest, accessv1alpha1.Role_ROLE_DEVELOPER, project.GetId())
		projectUnbind(admin, project.GetId(), guest.accountID)

		listed := landscapeList(guest).GetLandscapes()

		Expect(listed).To(HaveLen(1))
		Expect(listed[0].GetName()).To(Equal("prod-eu-west"))
		Expect(listed[0].GetLabels()).To(Equal(map[string]string{"stage": "prod"}))
		Expect(listed[0].GetDeployMode()).To(Equal(created.GetDeployMode()))
		Expect(listed[0].GetConnectionMode()).To(Equal(landscapev1alpha1.ConnectionMode_CONNECTION_MODE_UNSPECIFIED))
		Expect(listed[0].GetEnrolmentState()).To(Equal(landscapev1alpha1.EnrolmentState_ENROLMENT_STATE_UNSPECIFIED))
		Expect(listed[0].GetKeyFingerprint()).To(BeEmpty())
	})

	It("names no landscape and no label in the log", func() {
		created := landscapeCreate(admin, "rotterdam-harbour-7", map[string]string{"customer-tier": "platinum-freight"})

		labelled, err := landscapeClient(admin).SetLabels(context.Background(), &landscapev1alpha1.SetLabelsRequest{
			OrganisationId: admin.organisationID,
			LandscapeId:    created.GetLandscape().GetId(),
			Labels:         map[string]string{"cargo-class": "refrigerated-goods"},
			Etag:           created.GetLandscape().GetEtag(),
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(labelled.GetLandscape().GetLabels()).To(Equal(map[string]string{"cargo-class": "refrigerated-goods"}))

		logs := strings.ToLower(p.logs.String())
		Expect(logs).To(ContainSubstring(created.GetLandscape().GetId()), "the log names the landscape by its ID")
		for _, private := range []string{
			"rotterdam-harbour-7", "customer-tier", "platinum-freight", "cargo-class", "refrigerated-goods",
		} {
			Expect(logs).NotTo(ContainSubstring(private))
		}
	})
})

func landscapeClient(m *member) landscapev1alpha1connect.LandscapeServiceClient {
	return landscapev1alpha1connect.NewLandscapeServiceClient(m.b.client)
}

// landscapeCreate creates an online landscape as the member, with a new request ID.
func landscapeCreate(m *member, name string, labels map[string]string) *landscapev1alpha1.CreateLandscapeResponse {
	created, err := landscapeClient(m).CreateLandscape(context.Background(), &landscapev1alpha1.CreateLandscapeRequest{
		OrganisationId: m.organisationID,
		Landscape: &landscapev1alpha1.Landscape{
			Name:           name,
			ConnectionMode: landscapev1alpha1.ConnectionMode_CONNECTION_MODE_ONLINE,
			Labels:         labels,
		},
		RequestId: uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
	return created
}

func landscapeList(m *member) *landscapev1alpha1.ListLandscapesResponse {
	listed, err := landscapeClient(m).ListLandscapes(context.Background(), &landscapev1alpha1.ListLandscapesRequest{
		OrganisationId: m.organisationID,
	})
	Expect(err).NotTo(HaveOccurred())
	return listed
}

// landscapeAnswer returns the fields of the answer to a create, as a REST client reads them.
func landscapeAnswer(created *landscapev1alpha1.CreateLandscapeResponse) map[string]map[string]any {
	body, err := protojson.Marshal(created)
	Expect(err).NotTo(HaveOccurred())
	var answer map[string]map[string]any
	Expect(json.Unmarshal(body, &answer)).To(Succeed(), "the answer holds only the landscape")
	return answer
}
