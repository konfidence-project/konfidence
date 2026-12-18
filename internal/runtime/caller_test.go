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
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"time"

	"connectrpc.com/connect/v2"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"google.golang.org/protobuf/types/known/emptypb"
	"google.golang.org/protobuf/types/known/structpb"

	"konfidence.cloud/internal/runtime"
)

var _ = Describe("A component that calls the core over the network", func() {
	var proc *process

	BeforeEach(func() {
		captureLogs()
		proc = newProcess(GinkgoT().TempDir())
	})

	Context("when the builder calls with its certificate", func() {
		It("is the builder for the core, as its certificate names it", func() {
			ca := newIdentityCA()
			runProcess(proc.writeConfigWithIdentity(ca), []string{"core"}, []runtime.Component{newCallerCore()})
			Eventually(proc.readyz).WithTimeout(10*time.Second).Should(Equal(http.StatusOK), "the process never reported ready")
			builder := &http.Client{Transport: &http.Transport{TLSClientConfig: &tls.Config{
				MinVersion:   tls.VersionTLS12,
				RootCAs:      ca.pool(),
				Certificates: []tls.Certificate{ca.issue("builder").certificate()},
			}}}
			DeferCleanup(builder.CloseIdleConnections)

			status, body := postJSON(builder, "https://"+proc.internal+whoAmISpec.Procedure, nil)
			Expect(status).To(Equal(http.StatusOK))
			Expect(body).To(MatchJSON(`["builder"]`))
		})
	})
})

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
// ca for the core and an internal address.
func (p *process) writeConfigWithIdentity(ca *identityCA) string {
	GinkgoHelper()
	core := ca.issue("core")
	files := map[string][]byte{"identity.crt": core.cert, "identity.key": core.key, "identity-ca.crt": ca.pem}
	for name, content := range files {
		Expect(os.WriteFile(filepath.Join(p.dir, name), content, 0o600)).To(Succeed())
	}
	p.identity = fmt.Sprintf("{ cert: %q, key: %q, ca: %q }",
		filepath.Join(p.dir, "identity.crt"), filepath.Join(p.dir, "identity.key"), filepath.Join(p.dir, "identity-ca.crt"))
	p.listenInternal = true
	return p.writeConfig()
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
