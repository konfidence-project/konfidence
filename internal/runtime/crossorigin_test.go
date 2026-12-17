package runtime_test

import (
	"context"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"konfidence.cloud/internal/runtime"
)

var _ = Describe("The public API of the installation", func() {
	const installation = "https://konfidence.example.com"

	var (
		proc    *process
		created *atomic.Int64
	)

	BeforeEach(func() {
		captureLogs()
		proc = newProcess(GinkgoT().TempDir())
		created = &atomic.Int64{}
		path := proc.writeConfigWith("publicURL: "+installation+"\n", "")
		runProcess(path, []string{"core"}, []runtime.Component{newOrganisationCore(created)})
		Eventually(proc.readyz).WithTimeout(10*time.Second).Should(Equal(http.StatusOK), "the process never reported ready")
	})

	createOrganisation := func(headers map[string]string) (int, string) {
		return postJSON(http.DefaultClient, "http://"+proc.public+createOrganisationSpec.Procedure, headers)
	}

	Context("when a foreign web page sends a request from the browser of a logged-in person", func() {
		It("refuses the request and creates no organisation, while the page of the installation can create one", func() {
			status, _ := createOrganisation(map[string]string{
				"Origin":         "https://foreign.example.net",
				"Sec-Fetch-Site": "cross-site",
			})
			Expect(status).To(Equal(http.StatusForbidden))
			Expect(created.Load()).To(BeZero(), "the foreign page created an organisation")

			// The host of this request is not the one of the public URL, as behind
			// a proxy. Only the trusted origin lets it through.
			status, _ = createOrganisation(map[string]string{"Origin": installation})
			Expect(status).To(Equal(http.StatusOK))
			Expect(created.Load()).To(BeEquivalentTo(1))
		})
	})

	Context("when a tool without a browser calls it", func() {
		It("answers the call", func() {
			status, body := createOrganisation(nil)
			Expect(status).To(Equal(http.StatusOK))
			Expect(body).To(MatchJSON(`"acme"`))
			Expect(created.Load()).To(BeEquivalentTo(1))
		})
	})
})

// createOrganisationSpec is the one procedure on the public port of the test core.
var createOrganisationSpec = connect.Spec{
	StreamType: connect.StreamTypeUnary,
	Procedure:  "/konfidence.test.v1.OrganisationService/CreateOrganisation",
}

// newOrganisationCore is a core whose public API creates the organisation acme.
// It counts the organisations in created.
func newOrganisationCore(created *atomic.Int64) runtime.Component {
	defaults := testConfig{Organisation: "acme", SetupTimeout: 30 * time.Second}
	return runtime.DefineCore(defaults, func(_ context.Context, env runtime.CoreEnv, _ testConfig) (runtime.Service, error) {
		env.Servers.Public.Register(connect.Method{
			Spec: createOrganisationSpec,
			Handler: func(_ context.Context, _ connect.Spec, stream connect.ServerStream) error {
				var req emptypb.Empty
				if err := stream.Receive(&req); err != nil {
					return err
				}
				created.Add(1)
				return stream.Send(wrapperspb.String("acme"))
			},
		})
		return runtime.HandlersOnly(), nil
	})
}

// postJSON sends an empty message as a tool without a generated client does,
// and returns the status and the body of the answer.
func postJSON(client *http.Client, url string, headers map[string]string) (int, string) {
	GinkgoHelper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, url, strings.NewReader("{}"))
	Expect(err).NotTo(HaveOccurred())
	req.Header.Set("Content-Type", "application/json")
	for name, value := range headers {
		req.Header.Set(name, value)
	}
	resp, err := client.Do(req)
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	return resp.StatusCode, string(body)
}
