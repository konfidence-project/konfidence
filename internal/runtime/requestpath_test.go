package runtime_test

import (
	"context"
	"net/http"
	"os"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/types/known/emptypb"

	"konfidence.cloud/internal/runtime"
)

var _ = Describe("An issuer beside the core", func() {
	var (
		logs *syncBuffer
		proc *process
	)

	BeforeEach(func() {
		logs = captureLogs()
		proc = newProcess(GinkgoT().TempDir())
	})

	Context("when the operator starts the core alone while the issuer exists", func() {
		It("refuses to start and names the issuer, because split mode does not exist yet", func() {
			registry := []runtime.Component{newTestCore(coreOptions{}), newTestIssuer(&atomic.Bool{})}
			done := runProcess(proc.writeConfigWith("", ""), []string{"core"}, registry)

			var err error
			Eventually(done).WithTimeout(10 * time.Second).Should(Receive(&err))
			Expect(err).To(HaveOccurred())
			Expect(err.Error() + logs.String()).To(ContainSubstring("issuer"))
			Expect(proc.readyz()).NotTo(Equal(http.StatusOK))
		})
	})

	Context("when the configuration names an upstream for the issuer that runs in the process of the core", func() {
		It("refuses to start and names the upstream", func() {
			const upstream = "  upstreams:\n    issuer: { address: \"issuer.konfidence.svc:8445\" }\n"
			registry := []runtime.Component{newTestCore(coreOptions{}), newTestIssuer(&atomic.Bool{})}
			done := runProcess(proc.writeConfigWith("", upstream), []string{"core", "issuer"}, registry)

			var err error
			Eventually(done).WithTimeout(10 * time.Second).Should(Receive(&err))
			Expect(err).To(HaveOccurred())
			Expect(err.Error() + logs.String()).To(ContainSubstring("upstreams"))
		})
	})

	Context("when the core calls the issuer while it holds a database transaction", func() {
		It("refuses the call before the issuer sees it, so a slow issuer cannot hold the transaction open", func() {
			reached := &atomic.Bool{}
			clients := make(chan *connect.Client, 1)
			registry := []runtime.Component{newDialingCore(clients), newTestIssuer(reached)}
			done := runProcess(proc.writeConfigWith("", ""), []string{"all"}, registry)

			Eventually(proc.readyz).WithTimeout(10*time.Second).Should(Equal(http.StatusOK), "the process never reported ready")
			Expect(done).NotTo(Receive())
			var issuer *connect.Client
			Expect(clients).To(Receive(&issuer))

			inTransaction := runtime.MarkTransaction(context.Background())
			err := issuer.CallUnary(inTransaction, issuerPingSpec, &emptypb.Empty{}, &emptypb.Empty{})
			Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
			Expect(reached.Load()).To(BeFalse(), "the issuer received a call from inside a transaction")

			// Without this, a client that refuses every call would pass.
			Expect(issuer.CallUnary(context.Background(), issuerPingSpec, &emptypb.Empty{}, &emptypb.Empty{})).
				To(Succeed(), "the issuer must still answer the same call outside a transaction")
			Expect(reached.Load()).To(BeTrue())
		})
	})
})

// issuerPingSpec is the one procedure of the test issuer.
var issuerPingSpec = connect.Spec{
	StreamType: connect.StreamTypeUnary,
	Procedure:  "/konfidence.test.v1.IssuerService/Ping",
}

type issuerConfig struct{}

// newTestIssuer is a request-path component named issuer. It sets reached
// once a call arrives at its handler.
func newTestIssuer(reached *atomic.Bool) runtime.Component {
	return runtime.DefineRequestPath("issuer", issuerConfig{}, func(_ context.Context, env runtime.RequestPathEnv, _ issuerConfig) (runtime.Service, error) {
		env.Internal.Register(connect.Method{
			Spec: issuerPingSpec,
			Handler: func(_ context.Context, _ connect.Spec, stream connect.ServerStream) error {
				reached.Store(true)
				var req emptypb.Empty
				if err := stream.Receive(&req); err != nil {
					return err
				}
				return stream.Send(&emptypb.Empty{})
			},
		})
		return runtime.HandlersOnly(), nil
	})
}

// newDialingCore is a core that hands its client of the issuer to the test.
// It dials in its constructor, as the core of the product does.
func newDialingCore(clients chan<- *connect.Client) runtime.Component {
	defaults := testConfig{Organisation: "acme", SetupTimeout: 30 * time.Second}
	return runtime.DefineCore(defaults, func(_ context.Context, env runtime.CoreEnv, _ testConfig) (runtime.Service, error) {
		issuer, err := env.Dial("issuer")
		if err != nil {
			return nil, err
		}
		clients <- issuer
		return runtime.HandlersOnly(), nil
	})
}

// writeConfigWith writes the configuration of p with extra top-level lines in
// front and extra lines at the end of the core section, which comes last.
func (p *process) writeConfigWith(topLevel, coreKeys string) string {
	path := p.writeConfig()
	base, err := os.ReadFile(path)
	Expect(err).NotTo(HaveOccurred())
	Expect(os.WriteFile(path, []byte(topLevel+string(base)+coreKeys), 0o600)).To(Succeed())
	return path
}

// runProcess runs `konfidence run <names>` until the test ends and returns
// where its result arrives.
func runProcess(configPath string, names []string, registry []runtime.Component) <-chan error {
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer GinkgoRecover()
		defer close(finished)
		done <- runtime.Run(ctx, configPath, names, registry)
	}()
	DeferCleanup(func() {
		cancel()
		Eventually(finished).WithTimeout(drainTimeout).Should(BeClosed())
	})
	return done
}
