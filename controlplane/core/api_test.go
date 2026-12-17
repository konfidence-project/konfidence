package core_test

import (
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	setupv1alpha1 "konfidence.cloud/api/konfidence/setup/v1alpha1"
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/controlplane/core/internal/chaintest"
)

var _ = Describe("the public API of the core", func() {
	Context("on a new installation", func() {
		var p *process

		BeforeEach(func() {
			p = startReady(core.Component(), settings{})
		})

		It("tells an anonymous client that the installation needs its setup", func() {
			res, err := p.setupClient().GetSetupState(context.Background(), &setupv1alpha1.GetSetupStateRequest{})

			Expect(err).NotTo(HaveOccurred())
			Expect(res.GetSetupState().GetPhase()).To(Equal(setupv1alpha1.SetupPhase_SETUP_PHASE_REQUIRED))
		})

		It("tells a browser with a stale session cookie that the installation needs its setup", func() {
			ctx, call := connect.NewClientContext(context.Background())
			call.RequestHeader().Set("Cookie", "__Host-konfidence-session=expired-4f2a9c1b")

			res, err := p.setupClient().GetSetupState(ctx, &setupv1alpha1.GetSetupStateRequest{})

			Expect(err).NotTo(HaveOccurred())
			Expect(res.GetSetupState().GetPhase()).To(Equal(setupv1alpha1.SetupPhase_SETUP_PHASE_REQUIRED))
		})

		It("gives the setup state over REST with the same data as over Connect", func() {
			overConnect, err := p.setupClient().GetSetupState(context.Background(), &setupv1alpha1.GetSetupStateRequest{})
			Expect(err).NotTo(HaveOccurred())

			rest := p.get("/api/v1alpha1/setup")

			Expect(rest.status).To(Equal(http.StatusOK))
			Expect(rest.body).To(ContainSubstring(`"SETUP_PHASE_REQUIRED"`))
			overREST := &setupv1alpha1.GetSetupStateResponse{}
			Expect(protojson.Unmarshal([]byte(rest.body), overREST)).To(Succeed())
			Expect(proto.Equal(overREST, overConnect)).To(BeTrue(), "REST %v, Connect %v", overREST, overConnect)
		})

		It("gives a tool an API description that lists the setup state", func() {
			res := p.get("/api/openapi.json")

			Expect(res.status).To(Equal(http.StatusOK))
			Expect(json.Valid([]byte(res.body))).To(BeTrue())
			Expect(res.body).To(ContainSubstring("GetSetupState"))
		})

		It("answers an unknown procedure with not found instead of a page of the UI", func() {
			res := p.do(http.MethodPost, "/konfidence.nothing.v1.NoService/Get", strings.NewReader("{}"),
				http.Header{"Content-Type": {"application/json"}})

			Expect(res.status).To(Equal(http.StatusNotFound))
			Expect(strings.ToLower(res.body)).NotTo(ContainSubstring("<html"))
		})

		It("answers an unknown method of a known service with not found and the reason", func() {
			res := p.do(http.MethodPost, "/konfidence.setup.v1alpha1.SetupService/Nope", strings.NewReader("{}"),
				http.Header{"Content-Type": {"application/json"}})

			Expect(res.status).To(Equal(http.StatusNotFound))
			Expect(res.errorReason()).To(Equal("NOT_FOUND"))
		})

		It("tells a client that sends broken JSON that its request is invalid", func() {
			res := p.do(http.MethodPost, "/konfidence.setup.v1alpha1.SetupService/GetSetupState", strings.NewReader("{bad"),
				http.Header{"Content-Type": {"application/json"}})

			Expect(res.status).To(Equal(http.StatusBadRequest))
			Expect(res.errorReason()).To(Equal("INVALID_REQUEST"))
		})

		It("answers an unknown REST path with not found instead of a page of the UI", func() {
			res := p.get("/api/v1alpha1/nothing")

			Expect(res.status).To(Equal(http.StatusNotFound))
			Expect(strings.ToLower(res.body)).NotTo(ContainSubstring("<html"))
		})

		It("answers a login path with an empty not found while no issuer runs", func() {
			res := p.get("/auth/login")

			Expect(res.status).To(Equal(http.StatusNotFound))
			Expect(res.body).To(BeEmpty())
		})

		It("shows an MCP client no protected resource while no MCP server runs", func() {
			res := p.get("/.well-known/oauth-protected-resource/mcp")

			Expect(res.status).To(Equal(http.StatusNotFound))
			Expect(res.body).To(BeEmpty())
		})
	})

	Context("with the chain test service", func() {
		var (
			p       *process
			service *chaintest.Service
		)

		BeforeEach(func() {
			service = chaintest.New()
			p = startReady(core.NewTestComponent(service.Methods(), nil), settings{})
		})

		It("refuses a request that breaks a validation rule, names the field, and runs no handler", func() {
			anonymous := methodNamed(service.Methods(), "Anonymous")

			err := p.callWithText(anonymous, "")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeInvalidArgument))
			info, bad := errorDetails(err)
			Expect(info.GetDomain()).To(Equal("konfidence.cloud"))
			Expect(info.GetReason()).To(Equal("INVALID_REQUEST"))
			Expect(violatedFields(bad)).To(ContainElement("text"))
			Expect(service.Handled()).NotTo(ContainElement(anonymous.Procedure))

			By("running the handler once the request is valid")
			Expect(p.callWithText(anonymous, "promote checkout-api to 1.4.2")).To(Succeed())
			Expect(service.Handled()).To(ContainElement(anonymous.Procedure))
		})

		It("refuses an anonymous caller of a method for signed-in callers before its handler runs", func() {
			authenticated := methodNamed(service.Methods(), "Authenticated")

			err := p.callWithText(authenticated, "promote checkout-api to 1.4.2")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeUnauthenticated))
			info, _ := errorDetails(err)
			Expect(info.GetDomain()).To(Equal("konfidence.cloud"))
			Expect(info.GetReason()).To(Equal("UNAUTHENTICATED"))
			Expect(service.Handled()).NotTo(ContainElement(authenticated.Procedure))
		})

		It("hides the cause of a failing handler from the client and logs it for the operator", func() {
			err := p.callWithText(methodNamed(service.Methods(), "Failing"), "promote checkout-api to 1.4.2")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeInternal))
			Expect(err.Error()).NotTo(ContainSubstring("konfidence_owner"))
			info, _ := errorDetails(err)
			Expect(info.GetDomain()).To(Equal("konfidence.cloud"))
			Expect(info.GetReason()).To(Equal("INTERNAL"))
			Expect(linesWith(p.logs.String(), chaintest.FailureText)).To(ContainElement(ContainSubstring("/Failing")))
		})

		It("names the invalid input first when an anonymous caller sends it to a method for signed-in callers", func() {
			authenticated := methodNamed(service.Methods(), "Authenticated")

			err := p.callWithText(authenticated, "")

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeInvalidArgument))
			info, bad := errorDetails(err)
			Expect(info.GetReason()).To(Equal("INVALID_REQUEST"))
			Expect(violatedFields(bad)).To(ContainElement("text"))
		})
	})

	DescribeTable("refuses to start with a public method that nobody guards, and names it",
		func(name string) {
			unguarded := slices.DeleteFunc(chaintest.NoRuleMethods(), func(m connect.Method) bool {
				return !strings.HasSuffix(m.Spec.Procedure, "/"+name)
			})
			Expect(unguarded).To(HaveLen(1))
			configPath := writeConfig(configFile(freePorts(), settings{databaseURL: migratedDatabase()}))

			logs, err := runUntilExit(core.NewTestComponent(unguarded, nil), configPath)

			Expect(err).To(HaveOccurred())
			Expect(err.Error() + logs).To(ContainSubstring(unguarded[0].Spec.Procedure))
		},
		Entry("without an access rule", "Unguarded"),
		Entry("with a permission that has no name", "Nameless"),
	)
})
