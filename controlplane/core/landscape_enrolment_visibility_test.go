package core_test

import (
	"context"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"fmt"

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

var _ = Describe("landscape enrolment visibility on list and detail", func() {
	It("hides the bridge fingerprint from a member without a role, and shows it to a project reader", func() {
		p := startReady(core.NewTestComponent(nil, nil), settings{})
		browser := p.newBrowser()
		browser.setUp()
		admin := p.organisationWithAdministrator(browser, "read-"+uuid.NewString()[:8], "read-admin@example.test")
		id := landscapeCreate(admin, "visibility", nil).GetLandscape().GetId()
		issued, err := landscapeClient(admin).IssueEnrolmentCode(context.Background(), &landscapev1.IssueEnrolmentCodeRequest{
			OrganisationId: admin.organisationID, LandscapeId: id,
		})
		Expect(err).NotTo(HaveOccurred())
		var seed [32]byte
		_, err = rand.Read(seed[:])
		Expect(err).NotTo(HaveOccurred())
		private, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed[:])
		Expect(err).NotTo(HaveOccurred())
		key := private.PublicKey().Bytes()
		fingerprint := sha256.Sum256(key)
		bridge := bridgev1alpha1connect.NewBridgeServiceClient(connect.NewClient(
			connecthttp.NewTransport(httpClient(), fmt.Sprintf("http://127.0.0.1:%d", p.ports.bridge), connecthttp.WithGRPC())))
		ctx, info := connect.NewClientContext(context.Background())
		info.RequestHeader().Set("Konfidence-Bridge-Version", "2.0.0")
		_, err = bridge.Enrol(ctx, &bridgev1.EnrolRequest{Kind: &bridgev1.EnrolRequest_Enrolment{
			Enrolment: &bridgev1.Enrolment{
				Code: issued.GetCode(), Mode: bridgev1.Mode_MODE_ONLINE,
				BridgeKey: &signedv1.PublicKey{Algorithm: "ML-DSA-65", Encoding: key},
			},
		}})
		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))

		project := admin.b.createProject(admin.organisationID, "Visibility")
		reader := p.memberWith(admin, "landscape-reader@example.test", accessv1.Role_ROLE_DEVELOPER, project.GetId())
		unbound := p.memberWith(admin, "landscape-unbound@example.test", accessv1.Role_ROLE_DEVELOPER, project.GetId())
		projectUnbind(admin, project.GetId(), unbound.accountID)

		fullList := landscapeList(reader).GetLandscapes()
		limitedList := landscapeList(unbound).GetLandscapes()
		Expect(fullList).To(HaveLen(1))
		Expect(limitedList).To(HaveLen(1))
		Expect(fullList[0].GetKeyReceived()).To(BeTrue())
		Expect(fullList[0].GetKeyFingerprint()).To(Equal(hex.EncodeToString(fingerprint[:])))
		Expect(limitedList[0].GetKeyFingerprint()).To(BeEmpty())
		Expect(limitedList[0].GetKeyReceived()).To(BeFalse())
		Expect(limitedList[0].GetKeyConfirmed()).To(BeFalse())
		Expect(limitedList[0].GetApproved()).To(BeFalse())
		Expect(limitedList[0].GetName()).To(Equal("visibility"))

		read, err := landscapeClient(reader).GetLandscape(context.Background(), &landscapev1.GetLandscapeRequest{
			OrganisationId: reader.organisationID, LandscapeId: id,
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(read.GetLandscape().GetKeyReceived()).To(BeTrue())
		Expect(read.GetLandscape().GetKeyFingerprint()).To(Equal(hex.EncodeToString(fingerprint[:])))
		Expect(p.logs.String()).NotTo(ContainSubstring(issued.GetCode()))
		Expect(p.logs.String()).NotTo(ContainSubstring(hex.EncodeToString(key)))
		Expect(p.logs.String()).NotTo(ContainSubstring(hex.EncodeToString(fingerprint[:])))
	})
})
