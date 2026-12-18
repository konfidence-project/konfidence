package runtime_test

import (
	"bytes"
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
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/internal/runtime"
)

// The drain of runtime §15 ends within 30 s; the margin covers a slow CI host.
const drainTimeout = 35 * time.Second

var _ = Describe("A konfidence process", func() {
	var (
		logs *syncBuffer
		dir  string
	)

	BeforeEach(func() {
		logs = captureLogs()
		dir = GinkgoT().TempDir()
	})

	Context("when a component fails after the process reported ready", func() {
		It("stops the process with a failure and logs the component and its error", func() {
			fail := make(chan error, 1)
			proc := newProcess(dir)
			done := proc.start(newTestCore(coreOptions{fail: fail}))

			Eventually(proc.readyz).WithTimeout(10 * time.Second).Should(Equal(http.StatusOK))
			fail <- fmt.Errorf("lost the connection to the database")

			var err error
			Eventually(done).WithTimeout(drainTimeout).Should(Receive(&err))
			Expect(err).To(HaveOccurred())
			Expect(strings.Split(logs.String(), "\n")).To(ContainElement(And(
				ContainSubstring("component=core"),
				ContainSubstring("lost the connection to the database"),
			)))
		})
	})

	Context("when the section of a component names an unset variable", func() {
		It("refuses to start and names the variable", func() {
			const variable = "KONFIDENCE_TEST_UNSET_ORGANISATION"
			_, isSet := os.LookupEnv(variable)
			Expect(isSet).To(BeFalse(), "the test needs %s unset", variable)

			proc := newProcess(dir)
			proc.organisation = "${" + variable + "}"
			done := proc.start(newTestCore(coreOptions{}))

			var err error
			Eventually(done).WithTimeout(10 * time.Second).Should(Receive(&err))
			Expect(err).To(HaveOccurred())
			Expect(err.Error() + logs.String()).To(And(
				ContainSubstring(variable),
				ContainSubstring("organisation"),
			))
			Expect(proc.readyz()).NotTo(Equal(http.StatusOK))
		})
	})

	Context("when an installation without certificates names an internal address open to the network", func() {
		DescribeTable("refuses to start and names the address key and identity",
			func(host string) {
				proc := newProcess(dir)
				_, port, err := net.SplitHostPort(proc.internal)
				Expect(err).NotTo(HaveOccurred())
				proc.internal = net.JoinHostPort(host, port)

				done := proc.start(newTestCore(coreOptions{}))

				var runErr error
				Eventually(done).WithTimeout(10 * time.Second).Should(Receive(&runErr))
				Expect(runErr).To(HaveOccurred())
				Expect(runErr.Error()).To(And(
					ContainSubstring("core.listen.internal.address"),
					ContainSubstring("identity"),
				))
				Expect(proc.readyz()).NotTo(Equal(http.StatusOK))
			},
			Entry("when the address names no host", ""),
			Entry("when the address names every IPv4 interface", "0.0.0.0"),
			Entry("when the address names every IPv6 interface", "::"),
			Entry("when the address names a host on the network", "konfidence.example.com"),
			Entry("when the address names localhost", "localhost"),
		)
	})

	Context("when a component records a value on its meter", func() {
		It("shows the value on the metrics page of the operations port", func() {
			proc := newProcess(dir)
			proc.start(newTestCore(coreOptions{setupReads: 3}))

			Eventually(proc.readyz).WithTimeout(10 * time.Second).Should(Equal(http.StatusOK))
			Eventually(proc.metrics).Should(MatchRegexp(`(?m)^setup_reads\S*(\{[^}]*\})? 3$`))
		})
	})

	Context("when the operator renews the certificate of the public port", func() {
		It("serves the renewed certificate on new connections without a restart", func() {
			proc := newProcess(dir)
			proc.publicTLS = true
			first := writeCertificate(dir, "konfidence.example.com", 1)
			proc.start(newTestCore(coreOptions{}))

			Eventually(proc.readyz).WithTimeout(10 * time.Second).Should(Equal(http.StatusOK))
			Expect(proc.publicCertificateSerial()).To(Equal(first))

			renewed := writeCertificate(dir, "konfidence.example.com", 2)
			Eventually(proc.publicCertificateSerial).WithTimeout(30 * time.Second).
				WithPolling(500 * time.Millisecond).Should(Equal(renewed))
		})
	})
})

var _ = Describe("The defaults of the configuration file", func() {
	It("lists every component of the registry with its defaults", func() {
		var out bytes.Buffer
		Expect(runtime.WriteDefaults(&out, []runtime.Component{newTestCore(coreOptions{})})).To(Succeed())

		Expect(out.String()).To(And(
			MatchRegexp(`(?m)^core:`),
			MatchRegexp(`(?m)^\s+organisation: acme$`),
			MatchRegexp(`(?m)^\s+setupTimeout: 30s$`),
		))
	})
})

// testConfig is the section of the test core. The slice registers no other
// component, so the tests put their keys here.
type testConfig struct {
	Organisation string        `yaml:"organisation"`
	SetupTimeout time.Duration `yaml:"setupTimeout"`
}

type coreOptions struct {
	fail       <-chan error // a value makes the core fail after start
	setupReads int64        // recorded on the meter of the core at start
}

func newTestCore(opts coreOptions) runtime.Component {
	defaults := testConfig{Organisation: "acme", SetupTimeout: 30 * time.Second}
	return runtime.DefineCore(defaults, func(ctx context.Context, env runtime.CoreEnv, _ testConfig) (runtime.Service, error) {
		reads, err := env.Meter.Int64Counter("setup_reads")
		if err != nil {
			return nil, err
		}
		reads.Add(ctx, opts.setupReads)
		return testService{fail: opts.fail}, nil
	})
}

type testService struct{ fail <-chan error }

func (s testService) Run(ctx context.Context) error {
	select {
	case <-ctx.Done():
		return nil
	case err := <-s.fail:
		return err
	}
}

func (testService) Ready() error { return nil }

// process is one `konfidence run core` with a configuration file in dir.
type process struct {
	dir          string
	organisation string
	publicTLS    bool
	public       string
	bridge       string
	internal     string
	operations   string
}

func newProcess(dir string) *process {
	return &process{
		dir:          dir,
		organisation: "acme",
		public:       freeAddress(),
		bridge:       freeAddress(),
		internal:     freeAddress(),
		operations:   freeAddress(),
	}
}

func (p *process) writeConfig() string {
	publicTLS := "disabled"
	if p.publicTLS {
		publicTLS = fmt.Sprintf("{ cert: %s, key: %s }",
			filepath.Join(p.dir, "public.crt"), filepath.Join(p.dir, "public.key"))
	}
	config := fmt.Sprintf(`identity: disabled
operations: { address: %q }
telemetry:
  otlp: { endpoint: "" }
core:
  listen:
    public:   { address: %q, tls: %s }
    bridge:   { address: %q, tls: disabled }
    internal: { address: %q }
  organisation: %q
`, p.operations, p.public, publicTLS, p.bridge, p.internal, p.organisation)
	path := filepath.Join(p.dir, "konfidence.yaml")
	Expect(os.WriteFile(path, []byte(config), 0o600)).To(Succeed())
	return path
}

// start runs the process until the test ends and returns where its result arrives.
func (p *process) start(core runtime.Component) <-chan error {
	path := p.writeConfig()
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	finished := make(chan struct{})
	go func() {
		defer GinkgoRecover()
		defer close(finished)
		done <- runtime.Run(ctx, path, []string{"core"}, []runtime.Component{core})
	}()
	DeferCleanup(func() {
		cancel()
		Eventually(finished).WithTimeout(drainTimeout).Should(BeClosed())
	})
	return done
}

func (p *process) readyz() int {
	resp, err := http.Get("http://" + p.operations + "/readyz")
	if err != nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

func (p *process) metrics() string {
	resp, err := http.Get("http://" + p.operations + "/metrics")
	if err != nil {
		return ""
	}
	defer func() { _ = resp.Body.Close() }()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		return ""
	}
	return string(body)
}

// publicCertificateSerial opens a new TLS connection to the public port and
// returns the serial number of the certificate it serves.
func (p *process) publicCertificateSerial() int64 {
	conn, err := tls.Dial("tcp", p.public, &tls.Config{InsecureSkipVerify: true}) //nolint:gosec // the test reads the served certificate, it trusts nothing
	if err != nil {
		return 0
	}
	defer func() { _ = conn.Close() }()
	return conn.ConnectionState().PeerCertificates[0].SerialNumber.Int64()
}

// writeCertificate replaces public.crt and public.key in dir with a
// self-signed certificate and returns its serial number.
func writeCertificate(dir, host string, serial int64) int64 {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	Expect(err).NotTo(HaveOccurred())
	tmpl := &x509.Certificate{
		SerialNumber: big.NewInt(serial),
		Subject:      pkix.Name{CommonName: host},
		DNSNames:     []string{host},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, tmpl, tmpl, &key.PublicKey, key)
	Expect(err).NotTo(HaveOccurred())
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	Expect(err).NotTo(HaveOccurred())

	// The key goes first so a reload never pairs the new certificate with the old key for long.
	replaceFile(filepath.Join(dir, "public.key"), pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}))
	replaceFile(filepath.Join(dir, "public.crt"), pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}))
	return serial
}

// replaceFile swaps the file in one rename, as a Kubernetes secret update does.
func replaceFile(path string, content []byte) {
	tmp := path + ".new"
	Expect(os.WriteFile(tmp, content, 0o600)).To(Succeed())
	Expect(os.Rename(tmp, path)).To(Succeed())
}

func freeAddress() string {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = l.Close() }()
	return l.Addr().String()
}

// captureLogs points the default logger, which the runtime logs through, at a
// buffer for the length of the test.
func captureLogs() *syncBuffer {
	buf := &syncBuffer{}
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(buf, nil)))
	DeferCleanup(func() { slog.SetDefault(previous) })
	return buf
}

type syncBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (b *syncBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.Write(p)
}

func (b *syncBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.buf.String()
}
