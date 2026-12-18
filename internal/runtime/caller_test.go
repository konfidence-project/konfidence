package runtime_test

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/pem"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"

	"konfidence.cloud/internal/runtime"
)

// componentHeader names the caller of an internal call while identities are off.
const componentHeader = "Konfidence-Component"

var _ = Describe("A component that calls the core over the network", func() {
	var proc *process

	BeforeEach(func() {
		captureLogs()
		proc = newProcess(GinkgoT().TempDir())
	})

	startCore := func(configPath string) {
		GinkgoHelper()
		runProcess(configPath, []string{"core"}, []runtime.Component{newCallerCore()})
		Eventually(proc.readyz).WithTimeout(10*time.Second).Should(Equal(http.StatusOK), "the process never reported ready")
	}

	Context("when the operator turned identities off and the issuer calls without a certificate", func() {
		It("reaches the core, and the core sees the issuer", func() {
			startCore(proc.writeConfig())

			status, body := postJSON(http.DefaultClient, "http://"+proc.internal+whoAmISpec.Procedure,
				map[string]string{componentHeader: "issuer"})
			Expect(status).To(Equal(http.StatusOK))
			Expect(body).To(MatchJSON(`["issuer"]`))
		})
	})

	Context("when a web page rebinds its DNS name to the loopback address", func() {
		It("answers 403 to a Host that is no loopback IP address", func() {
			startCore(proc.writeConfig())

			status, _ := postJSONAs(http.DefaultClient, "http://"+proc.internal+whoAmISpec.Procedure,
				"rebind.example:8445", map[string]string{componentHeader: "issuer"})
			Expect(status).To(Equal(http.StatusForbidden))
		})

		DescribeTable("serves a Host that is a loopback IP address",
			func(host string) {
				startCore(proc.writeConfig())

				status, body := postJSONAs(http.DefaultClient, "http://"+proc.internal+whoAmISpec.Procedure,
					host, map[string]string{componentHeader: "issuer"})
				Expect(status).To(Equal(http.StatusOK))
				Expect(body).To(MatchJSON(`["issuer"]`))
			},
			Entry("127.0.0.1 with a port", "127.0.0.1:8445"),
			Entry("127.0.0.1 without a port", "127.0.0.1"),
			Entry("another address of 127.0.0.0/8", "127.1.2.3:8445"),
			Entry("::1 with a port", "[::1]:8445"),
			Entry("::1 without a port", "[::1]"),
		)

		It("answers 403 to a Host of localhost, a name that resolves as the host file says", func() {
			startCore(proc.writeConfig())

			status, _ := postJSONAs(http.DefaultClient, "http://"+proc.internal+whoAmISpec.Procedure,
				"localhost:8445", map[string]string{componentHeader: "issuer"})
			Expect(status).To(Equal(http.StatusForbidden))
		})
	})

	Context("when a browser calls the internal port while identities are off", func() {
		DescribeTable("answers 403 to a request that carries a browser header",
			func(header, value string) {
				startCore(proc.writeConfig())

				status, _ := postJSON(http.DefaultClient, "http://"+proc.internal+whoAmISpec.Procedure,
					map[string]string{componentHeader: "issuer", header: value})
				Expect(status).To(Equal(http.StatusForbidden))
			},
			Entry("Origin", "Origin", "https://evil.example"),
			Entry("Sec-Fetch-Site", "Sec-Fetch-Site", "cross-site"),
		)
	})

	Context("when identities are on and a caller sends a foreign Host and an Origin", func() {
		It("leaves both to the certificate and serves the call", func() {
			ca := newIdentityCA()
			startCore(proc.writeConfigWithIdentity(ca))
			builder := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
				MinVersion:   tls.VersionTLS12,
				RootCAs:      ca.pool(),
				Certificates: []tls.Certificate{ca.issue("builder").certificate()},
			}}}
			DeferCleanup(builder.CloseIdleConnections)

			status, body := postJSONAs(builder, "https://"+proc.internal+whoAmISpec.Procedure,
				"core.konfidence.svc:8445", map[string]string{"Origin": "https://evil.example"})
			Expect(status).To(Equal(http.StatusOK))
			Expect(body).To(MatchJSON(`["builder"]`))
		})
	})

	Context("when a builder with a certificate claims to be the issuer", func() {
		It("stays the builder for the core", func() {
			ca := newIdentityCA()
			startCore(proc.writeConfigWithIdentity(ca))
			builder := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
				MinVersion:   tls.VersionTLS12,
				RootCAs:      ca.pool(),
				Certificates: []tls.Certificate{ca.issue("builder").certificate()},
			}}}
			DeferCleanup(builder.CloseIdleConnections)

			status, body := postJSON(builder, "https://"+proc.internal+whoAmISpec.Procedure,
				map[string]string{componentHeader: "issuer"})
			Expect(status).To(Equal(http.StatusOK))
			Expect(body).To(MatchJSON(`["builder"]`))
		})
	})
})

// postJSONAs is postJSON with the Host header set to host. net/http takes the
// Host of a request from the field, not from the header map.
func postJSONAs(client *http.Client, target, host string, headers map[string]string) (int, string) {
	GinkgoHelper()
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, target, strings.NewReader("{}"))
	Expect(err).NotTo(HaveOccurred())
	req.Host = host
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

// whoAmISpec is the one procedure on the internal port of the test core.
var whoAmISpec = connect.Spec{
	StreamType: connect.StreamTypeUnary,
	Procedure:  "/konfidence.test.v1.CallerService/WhoAmI",
}

// newCallerCore is a core that answers an internal call with the components
// that it sees as the caller.
func newCallerCore() runtime.Component {
	defaults := testConfig{Organisation: "acme", SetupTimeout: 30 * time.Second}
	return runtime.DefineCore(defaults, func(_ context.Context, env runtime.CoreEnv, _ testConfig) (runtime.Service, error) {
		env.Servers.Internal.Register(connect.Method{
			Spec: whoAmISpec,
			Handler: func(ctx context.Context, _ connect.Spec, stream connect.ServerStream) error {
				var req emptypb.Empty
				if err := stream.Receive(&req); err != nil {
					return err
				}
				callers := &structpb.ListValue{}
				for _, name := range runtime.CallerComponents(ctx) {
					callers.Values = append(callers.Values, structpb.NewStringValue(name))
				}
				return stream.Send(callers)
			},
		})
		return runtime.HandlersOnly(), nil
	})
}

// writeConfigWithIdentity writes the configuration of p with a certificate of
// ca for the core in place of "identity: disabled".
func (p *process) writeConfigWithIdentity(ca *identityCA) string {
	GinkgoHelper()
	core := ca.issue("core")
	files := map[string][]byte{"identity.crt": core.cert, "identity.key": core.key, "identity-ca.crt": ca.pem}
	for name, content := range files {
		Expect(os.WriteFile(filepath.Join(p.dir, name), content, 0o600)).To(Succeed())
	}

	path := p.writeConfig()
	base, err := os.ReadFile(path)
	Expect(err).NotTo(HaveOccurred())
	const disabled = "identity: disabled\n"
	Expect(string(base)).To(ContainSubstring(disabled))
	identity := fmt.Sprintf("identity: { cert: %q, key: %q, ca: %q }\n",
		filepath.Join(p.dir, "identity.crt"), filepath.Join(p.dir, "identity.key"), filepath.Join(p.dir, "identity-ca.crt"))
	Expect(os.WriteFile(path, []byte(strings.Replace(string(base), disabled, identity, 1)), 0o600)).To(Succeed())
	return path
}

// identityCA issues the identity certificates of one installation.
type identityCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  []byte
}

// identityPair is a certificate and its key, both as PEM.
type identityPair struct{ cert, key []byte }

func newIdentityCA() *identityCA {
	GinkgoHelper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	Expect(err).NotTo(HaveOccurred())
	tmpl := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "konfidence identity ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	Expect(err).NotTo(HaveOccurred())
	cert, err := x509.ParseCertificate(der)
	Expect(err).NotTo(HaveOccurred())
	return &identityCA{cert: cert, key: key, pem: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}

// issue returns the identity certificate of a process that runs component.
func (ca *identityCA) issue(component string) identityPair {
	GinkgoHelper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	Expect(err).NotTo(HaveOccurred())
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: component},
		URIs:         []*url.URL{{Scheme: "spiffe", Host: "konfidence", Path: "/component/" + component}},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, ca.cert, &key.PublicKey, ca.key)
	Expect(err).NotTo(HaveOccurred())
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	Expect(err).NotTo(HaveOccurred())
	return identityPair{
		cert: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		key:  pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}),
	}
}

func (ca *identityCA) pool() *x509.CertPool {
	pool := x509.NewCertPool()
	pool.AddCert(ca.cert)
	return pool
}

func (p identityPair) certificate() tls.Certificate {
	GinkgoHelper()
	cert, err := tls.X509KeyPair(p.cert, p.key)
	Expect(err).NotTo(HaveOccurred())
	return cert
}
