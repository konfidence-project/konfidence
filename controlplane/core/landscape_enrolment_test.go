package core_test

import (
	"context"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	bridgev1 "konfidence.cloud/api/konfidence/bridge/v1alpha1"
	"konfidence.cloud/api/konfidence/bridge/v1alpha1/bridgev1alpha1connect"
	landscapev1 "konfidence.cloud/api/konfidence/landscape/v1alpha1"
	signedv1 "konfidence.cloud/api/konfidence/signed/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

var _ = Describe("confirming a landscape's bridge through the public API", func() {
	var (
		p     *process
		admin *member
	)
	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		browser := p.newBrowser()
		browser.setUp()
		admin = p.organisationWithAdministrator(browser, "confirm-"+uuid.NewString()[:8], "confirm-admin@example.test")
	})
	get := func(caller *member, id string) (*landscapev1.Landscape, error) {
		result, err := landscapeClient(caller).GetLandscape(context.Background(), &landscapev1.GetLandscapeRequest{
			OrganisationId: caller.organisationID, LandscapeId: id,
		})
		if err != nil {
			return nil, err
		}
		return result.GetLandscape(), nil
	}
	approve := func(caller *member, id string) (*landscapev1.Landscape, error) {
		result, err := landscapeClient(caller).ApproveEnrolment(context.Background(), &landscapev1.ApproveEnrolmentRequest{
			OrganisationId: caller.organisationID, LandscapeId: id,
		})
		if err != nil {
			return nil, err
		}
		return result.GetLandscape(), nil
	}
	confirm := func(caller *member, id, fingerprint string) (*landscapev1.Landscape, error) {
		result, err := landscapeClient(caller).ConfirmEnrolment(context.Background(), &landscapev1.ConfirmEnrolmentRequest{
			OrganisationId: caller.organisationID, LandscapeId: id, Fingerprint: fingerprint,
		})
		if err != nil {
			return nil, err
		}
		return result.GetLandscape(), nil
	}
	bind := func(id string) string {
		answer, err := landscapeClient(admin).IssueEnrolmentCode(context.Background(), &landscapev1.IssueEnrolmentCodeRequest{
			OrganisationId: admin.organisationID, LandscapeId: id,
		})
		Expect(err).NotTo(HaveOccurred())
		var seed [32]byte
		_, err = rand.Read(seed[:])
		Expect(err).NotTo(HaveOccurred())
		private, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed[:])
		Expect(err).NotTo(HaveOccurred())
		public := private.PublicKey().Bytes()
		client := bridgev1alpha1connect.NewBridgeServiceClient(connect.NewClient(
			connecthttp.NewTransport(httpClient(), fmt.Sprintf("http://127.0.0.1:%d", p.ports.bridge), connecthttp.WithGRPC())))
		ctx, info := connect.NewClientContext(context.Background())
		info.RequestHeader().Set("Konfidence-Bridge-Version", "2.0.0")
		_, err = client.Enrol(ctx, &bridgev1.EnrolRequest{Kind: &bridgev1.EnrolRequest_Enrolment{
			Enrolment: &bridgev1.Enrolment{
				Code: answer.GetCode(), Mode: bridgev1.Mode_MODE_ONLINE,
				BridgeKey: &signedv1.PublicKey{Algorithm: "ML-DSA-65", Encoding: public},
			},
		}})
		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition), "initial binding waits for approval and keysets")
		hash := sha256.Sum256(public)
		return hex.EncodeToString(hash[:])
	}

	It("lets an Administrator confirm a matching bridge key and shows all three states", func() {
		id := landscapeCreate(admin, "confirm-bridge", nil).GetLandscape().GetId()
		fingerprint := bind(id)
		waiting, err := get(admin, id)
		Expect(err).NotTo(HaveOccurred())
		Expect(waiting.GetKeyReceived()).To(BeTrue())
		Expect(waiting.GetKeyConfirmed()).To(BeFalse())
		Expect(waiting.GetApproved()).To(BeFalse())
		Expect(waiting.GetEnrolmentState()).To(Equal(landscapev1.EnrolmentState_ENROLMENT_STATE_PENDING))
		enrolled, err := confirm(admin, id, strings.ToUpper(fingerprint))
		Expect(err).NotTo(HaveOccurred())
		Expect(enrolled.GetKeyFingerprint()).To(Equal(fingerprint))
		Expect(enrolled.GetKeyConfirmed()).To(BeTrue())
		Expect(enrolled.GetApproved()).To(BeTrue())
		Expect(enrolled.GetEnrolmentState()).To(Equal(landscapev1.EnrolmentState_ENROLMENT_STATE_ENROLLED))
	})

	It("retains Administrator approval before the bridge key arrives", func() {
		id := landscapeCreate(admin, "approve-first", nil).GetLandscape().GetId()
		waiting, err := approve(admin, id)
		Expect(err).NotTo(HaveOccurred())
		Expect(waiting.GetApproved()).To(BeTrue())
		Expect(waiting.GetKeyReceived()).To(BeFalse())
		Expect(waiting.GetEnrolmentState()).To(Equal(landscapev1.EnrolmentState_ENROLMENT_STATE_PENDING))
		_, err = confirm(admin, id, strings.Repeat("a", 64))
		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(err.Error()).To(ContainSubstring("NO_BRIDGE_KEY"))
		fingerprint := bind(id)
		pending, err := get(admin, id)
		Expect(err).NotTo(HaveOccurred())
		Expect(pending.GetApproved()).To(BeTrue())
		Expect(pending.GetKeyReceived()).To(BeTrue())
		enrolled, err := confirm(admin, id, fingerprint)
		Expect(err).NotTo(HaveOccurred())
		Expect(enrolled.GetEnrolmentState()).To(Equal(landscapev1.EnrolmentState_ENROLMENT_STATE_ENROLLED))
	})

	It("refuses an incorrect fingerprint without changing the pending key", func() {
		id := landscapeCreate(admin, "wrong-fingerprint", nil).GetLandscape().GetId()
		fingerprint := bind(id)
		wrong := strings.Repeat("a", 64)
		if wrong == fingerprint {
			wrong = strings.Repeat("b", 64)
		}
		_, err := confirm(admin, id, wrong)
		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(err.Error()).To(ContainSubstring("FINGERPRINT_MISMATCH"))
		waiting, err := get(admin, id)
		Expect(err).NotTo(HaveOccurred())
		Expect(waiting.GetKeyConfirmed()).To(BeFalse())
		Expect(waiting.GetEnrolmentState()).To(Equal(landscapev1.EnrolmentState_ENROLMENT_STATE_PENDING))
		Expect(waiting.GetKeyFingerprint()).To(Equal(fingerprint))
		Expect(p.logs.String()).NotTo(ContainSubstring(fingerprint))
	})

	It("does not let a project Developer confirm or approve", func() {
		id := landscapeCreate(admin, "restricted-approval", nil).GetLandscape().GetId()
		fingerprint := bind(id)
		project := admin.b.createProject(admin.organisationID, "Restricted approval")
		developer := p.memberWith(admin, "approval-developer@example.test", accessv1.Role_ROLE_DEVELOPER, project.GetId())
		_, err := confirm(developer, id, fingerprint)
		Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
		_, err = approve(developer, id)
		Expect(connect.CodeOf(err)).To(Equal(connect.CodePermissionDenied))
		waiting, err := get(admin, id)
		Expect(err).NotTo(HaveOccurred())
		Expect(waiting.GetApproved()).To(BeFalse())
		Expect(waiting.GetKeyConfirmed()).To(BeFalse())
	})

	It("shows only basic landscape fields to a member without landscape.read", func() {
		id := landscapeCreate(admin, "limited-detail", map[string]string{"stage": "test"}).GetLandscape().GetId()
		_ = bind(id)
		project := admin.b.createProject(admin.organisationID, "Read access")
		guest := p.memberWith(admin, "approval-guest@example.test", accessv1.Role_ROLE_DEVELOPER, project.GetId())
		projectUnbind(admin, project.GetId(), guest.accountID)
		limited, err := get(guest, id)
		Expect(err).NotTo(HaveOccurred())
		Expect(limited.GetName()).To(Equal("limited-detail"))
		Expect(limited.GetLabels()).To(Equal(map[string]string{"stage": "test"}))
		Expect(limited.GetKeyFingerprint()).To(BeEmpty())
		Expect(limited.GetKeyReceived()).To(BeFalse())
		Expect(limited.GetKeyConfirmed()).To(BeFalse())
		Expect(limited.GetApproved()).To(BeFalse())
		full, err := get(admin, id)
		Expect(err).NotTo(HaveOccurred())
		Expect(full.GetKeyReceived()).To(BeTrue())
		Expect(full.GetKeyFingerprint()).NotTo(BeEmpty())
	})
})
