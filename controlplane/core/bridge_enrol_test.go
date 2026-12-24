package core_test

import (
	"context"
	"crypto/mldsa"
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/google/uuid"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	bridgev1 "konfidence.cloud/api/konfidence/bridge/v1alpha1"
	"konfidence.cloud/api/konfidence/bridge/v1alpha1/bridgev1alpha1connect"
	landscapev1 "konfidence.cloud/api/konfidence/landscape/v1alpha1"
	signedv1 "konfidence.cloud/api/konfidence/signed/v1alpha1"
	"konfidence.cloud/controlplane/core"
)

var _ = Describe("binding an online landscape to a bridge", func() {
	var (
		p      *process
		admin  *member
		client bridgev1alpha1connect.BridgeServiceClient
	)
	BeforeEach(func() {
		p = startReady(core.NewTestComponent(nil, nil), settings{})
		superadmin := p.newBrowser()
		superadmin.setUp()
		admin = p.organisationWithAdministrator(superadmin, "bridge-pair-"+uuid.NewString()[:8], "bridge-admin@example.test")
		client = bridgev1alpha1connect.NewBridgeServiceClient(connect.NewClient(
			connecthttp.NewTransport(httpClient(), fmt.Sprintf("http://127.0.0.1:%d", p.ports.bridge), connecthttp.WithGRPC())))
	})
	issue := func(admin *member, landscape string) string {
		answer, err := landscapeClient(admin).IssueEnrolmentCode(context.Background(), &landscapev1.IssueEnrolmentCodeRequest{
			OrganisationId: admin.organisationID, LandscapeId: landscape,
		})
		Expect(err).NotTo(HaveOccurred())
		return answer.GetCode()
	}
	key := func() *signedv1.PublicKey {
		var seed [32]byte
		_, err := rand.Read(seed[:])
		Expect(err).NotTo(HaveOccurred())
		private, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed[:])
		Expect(err).NotTo(HaveOccurred())
		return &signedv1.PublicKey{Algorithm: "ML-DSA-65", Encoding: private.PublicKey().Bytes()}
	}
	enrol := func(code string, public *signedv1.PublicKey, mode bridgev1.Mode) *bridgev1.EnrolRequest {
		return &bridgev1.EnrolRequest{Kind: &bridgev1.EnrolRequest_Enrolment{Enrolment: &bridgev1.Enrolment{
			Code: code, BridgeKey: public, Mode: mode,
		}}}
	}
	call := func(client bridgev1alpha1connect.BridgeServiceClient, version string, req *bridgev1.EnrolRequest) error {
		ctx, info := connect.NewClientContext(context.Background())
		info.RequestHeader().Set("Konfidence-Bridge-Version", version)
		_, err := client.Enrol(ctx, req)
		return err
	}

	It("binds the first key through the bridge port and keeps it waiting without published keys", func() {
		landscape := landscapeCreate(admin, "bridge-first", nil).GetLandscape()
		code, first, second := issue(admin, landscape.GetId()), key(), key()
		Expect(connect.CodeOf(call(client, "2.0.0", enrol(code, first, bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodeFailedPrecondition))
		Expect(connect.CodeOf(call(client, "2.0.0", enrol(code, first, bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodeFailedPrecondition))
		Expect(connect.CodeOf(call(client, "2.0.0", enrol(code, second, bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodePermissionDenied))
		Expect(connect.CodeOf(call(client, "2.0.0", enrol(code, first, bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodeFailedPrecondition))
		Expect(p.logs.String()).NotTo(ContainSubstring(code))
		Expect(p.logs.String()).NotTo(ContainSubstring(hex.EncodeToString(first.GetEncoding())))
	})

	It("keeps the code usable after a mode mismatch and after an invalid key", func() {
		landscape := landscapeCreate(admin, "bridge-mode", nil).GetLandscape()
		code, public := issue(admin, landscape.GetId()), key()
		err := call(client, "2.0.0", enrol(code, public, bridgev1.Mode_MODE_AIRGAPPED))
		Expect(connect.CodeOf(err)).To(Equal(connect.CodeInvalidArgument))
		Expect(err.Error()).To(ContainSubstring("CONNECTION_MODE_MISMATCH"))
		Expect(err.Error()).To(ContainSubstring("ONLINE"))
		Expect(err.Error()).To(ContainSubstring("AIRGAPPED"))
		for _, invalid := range []*bridgev1.EnrolRequest{
			{}, enrol("", public, bridgev1.Mode_MODE_ONLINE),
			enrol(code, nil, bridgev1.Mode_MODE_ONLINE),
			enrol(code, &signedv1.PublicKey{Algorithm: "ML-DSA-65", Encoding: []byte("bad")}, bridgev1.Mode_MODE_ONLINE),
			enrol(code, public, bridgev1.Mode_MODE_UNSPECIFIED),
		} {
			Expect(connect.CodeOf(call(client, "2.0.0", invalid))).To(Equal(connect.CodeInvalidArgument))
		}
		Expect(connect.CodeOf(call(client, "2.0.0", enrol(code, public, bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodeFailedPrecondition))
	})

	It("refuses a replaced or unknown code without changing the new binding", func() {
		landscape := landscapeCreate(admin, "bridge-reissue", nil).GetLandscape()
		first, firstKey := issue(admin, landscape.GetId()), key()
		Expect(connect.CodeOf(call(client, "2.0.0", enrol(first, firstKey, bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodeFailedPrecondition))
		second, secondKey := issue(admin, landscape.GetId()), key()
		for _, old := range []string{first, strings.Repeat("0", 64)} {
			Expect(connect.CodeOf(call(client, "2.0.0", enrol(old, firstKey, bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodePermissionDenied))
		}
		Expect(connect.CodeOf(call(client, "2.0.0", enrol(second, secondKey, bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodeFailedPrecondition))
	})

	It("expires a code only before its first use, not after it has bound a key", func() {
		short := startReady(core.NewTestComponent(nil, nil), settings{enrolmentCodeLifetime: "1s"})
		browser := short.newBrowser()
		browser.setUp()
		administrator := short.organisationWithAdministrator(browser, "expiry-"+uuid.NewString()[:8], "expiry@example.test")
		bridge := bridgev1alpha1connect.NewBridgeServiceClient(connect.NewClient(
			connecthttp.NewTransport(httpClient(), fmt.Sprintf("http://127.0.0.1:%d", short.ports.bridge), connecthttp.WithGRPC())))
		bound := landscapeCreate(administrator, "bound", nil).GetLandscape()
		boundCode, boundKey := issue(administrator, bound.GetId()), key()
		Expect(connect.CodeOf(call(bridge, "2.0.0", enrol(boundCode, boundKey, bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodeFailedPrecondition))
		unused := landscapeCreate(administrator, "unused", nil).GetLandscape()
		answer, err := landscapeClient(administrator).IssueEnrolmentCode(context.Background(), &landscapev1.IssueEnrolmentCodeRequest{
			OrganisationId: administrator.organisationID, LandscapeId: unused.GetId(),
		})
		Expect(err).NotTo(HaveOccurred())
		Eventually(time.Now, 3*time.Second, 100*time.Millisecond).Should(BeTemporally(">", answer.GetExpireTime().AsTime()))
		Expect(connect.CodeOf(call(bridge, "2.0.0", enrol(answer.GetCode(), key(), bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodePermissionDenied))
		Expect(connect.CodeOf(call(bridge, "2.0.0", enrol(boundCode, boundKey, bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodeFailedPrecondition))
	})

	It("leaves renewal and later calls unavailable without losing the initial binding", func() {
		landscape := landscapeCreate(admin, "bridge-renew", nil).GetLandscape()
		code, public := issue(admin, landscape.GetId()), key()
		Expect(connect.CodeOf(call(client, "2.0.0", &bridgev1.EnrolRequest{Kind: &bridgev1.EnrolRequest_Renewal{
			Renewal: &signedv1.Envelope{},
		}}))).To(Equal(connect.CodeUnimplemented))
		ctx, info := connect.NewClientContext(context.Background())
		info.RequestHeader().Set("Konfidence-Bridge-Version", "2.0.0")
		_, err := client.Challenge(ctx, &bridgev1.ChallengeRequest{})
		Expect(connect.CodeOf(err)).To(Equal(connect.CodeUnimplemented))
		later := []func(context.Context) error{
			func(ctx context.Context) error {
				_, err := client.Authenticate(ctx, &bridgev1.AuthenticateRequest{})
				return err
			},
			func(ctx context.Context) error { _, err := client.Sync(ctx, &bridgev1.SyncRequest{}); return err },
			func(ctx context.Context) error {
				_, err := client.Heartbeat(ctx, &bridgev1.HeartbeatRequest{})
				return err
			},
			func(ctx context.Context) error {
				_, err := client.FetchFile(ctx, &bridgev1.FetchFileRequest{})
				return err
			},
			func(ctx context.Context) error {
				_, err := client.ReportGrants(ctx, &bridgev1.ReportGrantsRequest{})
				return err
			},
		}
		for _, invoke := range later {
			ctx, info := connect.NewClientContext(context.Background())
			info.RequestHeader().Set("Konfidence-Bridge-Version", "2.0.0")
			Expect(connect.CodeOf(invoke(ctx))).To(Equal(connect.CodeUnimplemented))
		}
		Expect(connect.CodeOf(call(client, "2.0.0", enrol(code, public, bridgev1.Mode_MODE_ONLINE)))).To(Equal(connect.CodeFailedPrecondition))
	})

	It("rejects a bridge four minor versions behind before handling a deferred call", func() {
		newer := startReady(core.ComponentWithVersion("2.4.0"), settings{})
		newerClient := bridgev1alpha1connect.NewBridgeServiceClient(connect.NewClient(
			connecthttp.NewTransport(httpClient(), fmt.Sprintf("http://127.0.0.1:%d", newer.ports.bridge), connecthttp.WithGRPC())))
		ctx, info := connect.NewClientContext(context.Background())
		info.RequestHeader().Set("Konfidence-Bridge-Version", "2.0.0")
		_, err := newerClient.Challenge(ctx, &bridgev1.ChallengeRequest{})
		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(err.Error()).To(ContainSubstring("incompatible"))
		Expect(connect.CodeOf(call(newerClient, "2.0.0", &bridgev1.EnrolRequest{}))).To(Equal(connect.CodeFailedPrecondition))
		Expect(newer.logs.String()).To(ContainSubstring("2.0.0"))
		Expect(newer.logs.String()).To(ContainSubstring("2.4.0"))
	})
})
