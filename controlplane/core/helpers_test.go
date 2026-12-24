package core_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math/big"
	"net"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/descope/virtualwebauthn"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	"konfidence.cloud/api/konfidence/access/v1alpha1/accessv1alpha1connect"
	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	"konfidence.cloud/api/konfidence/auth/v1alpha1/authv1alpha1connect"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/api/konfidence/member/v1alpha1/memberv1alpha1connect"
	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	"konfidence.cloud/api/konfidence/organisation/v1alpha1/organisationv1alpha1connect"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/api/konfidence/project/v1alpha1/projectv1alpha1connect"
	setupv1alpha1 "konfidence.cloud/api/konfidence/setup/v1alpha1"
	"konfidence.cloud/api/konfidence/setup/v1alpha1/setupv1alpha1connect"
	"konfidence.cloud/api/konfidence/superadmin/v1alpha1/superadminv1alpha1connect"
	"konfidence.cloud/controlplane/core"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db/dbtest"
	"konfidence.cloud/internal/runtime"
)

// migrations is the tree that the binary embeds. The tests run in the
// directory of the package, so the same files lie beside them.
func migrations() fs.FS {
	return os.DirFS("migrations")
}

// migratedDatabase returns the URL of a clone of the template database, which
// holds every migration of the binary.
func migratedDatabase() string {
	url, cleanup, err := dbtest.Clone(context.Background(), migrations())
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(cleanup)
	return url
}

// emptyDatabase returns the URL of a database without any migration, as a new
// installation has before its first `konfidence schema migrate`.
func emptyDatabase() string {
	url, cleanup, err := dbtest.Empty(context.Background())
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(cleanup)
	return url
}

type ports struct {
	public, bridge, internal, operations int
}

// freePorts picks four different ports. It holds each one open until all are
// picked, because the system may hand out a closed port again.
func freePorts() ports {
	GinkgoHelper()
	var picked [4]int
	for i := range picked {
		l, err := net.Listen("tcp", "127.0.0.1:0")
		Expect(err).NotTo(HaveOccurred())
		defer func() { _ = l.Close() }()
		picked[i] = l.Addr().(*net.TCPAddr).Port
	}
	return ports{public: picked[0], bridge: picked[1], internal: picked[2], operations: picked[3]}
}

func freePort() int {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = l.Close() }()
	return l.Addr().(*net.TCPAddr).Port
}

// tlsFiles names the certificate and key files of a listener.
type tlsFiles struct {
	cert, key string
}

// settings are the values an operator puts into the configuration file.
type settings struct {
	databaseURL string
	devServer   string
	publicTLS   *tlsFiles
	// publicURL defaults to http://localhost and the public port, which a
	// passkey accepts. Replicas behind one address share a value.
	publicURL        string
	withoutPublicURL bool
	logLink          bool
	// sudoLength is core.sudo.length, such as "30m". Empty keeps the default.
	sudoLength            string
	enrolmentCodeLifetime string
	// trustedProxies is core.http.trustedProxies. Nil leaves the key out.
	trustedProxies []string
}

func publicURLOf(p ports, s settings) string {
	if s.publicURL != "" {
		return s.publicURL
	}
	return fmt.Sprintf("http://localhost:%d", p.public)
}

func configFile(p ports, s settings) string {
	publicTLS := "disabled"
	if s.publicTLS != nil {
		publicTLS = fmt.Sprintf("{ cert: %q, key: %q }", s.publicTLS.cert, s.publicTLS.key)
	}
	ui := ""
	if s.devServer != "" {
		ui = fmt.Sprintf("  ui:\n    devServer: %q\n", s.devServer)
	}
	if s.logLink {
		ui += "  setup:\n    logLink: true\n"
	}
	if s.sudoLength != "" {
		ui += fmt.Sprintf("  sudo:\n    length: %q\n", s.sudoLength)
	}
	if s.enrolmentCodeLifetime != "" {
		ui += fmt.Sprintf("  enrolment:\n    codeLifetime: %q\n", s.enrolmentCodeLifetime)
	}
	if s.trustedProxies != nil {
		quoted := make([]string, 0, len(s.trustedProxies))
		for _, cidr := range s.trustedProxies {
			quoted = append(quoted, fmt.Sprintf("%q", cidr))
		}
		ui += fmt.Sprintf("  http:\n    trustedProxies: [%s]\n", strings.Join(quoted, ", "))
	}
	publicURL := ""
	if !s.withoutPublicURL {
		publicURL = fmt.Sprintf("publicURL: %q\n", publicURLOf(p, s))
	}
	identity := writeIdentity()
	// Block style keeps ", key: " unique to the public port, which a test
	// misspells on purpose.
	return publicURL + fmt.Sprintf(`identity:
  cert: %q
  key: %q
  ca: %q
operations: { address: "127.0.0.1:%d" }

core:
  listen:
    public:   { address: "127.0.0.1:%d", tls: %s }
    bridge:   { address: "127.0.0.1:%d", tls: disabled }
    internal: { address: "127.0.0.1:%d" }
  bridge:
    publicAddress: "127.0.0.1:%d"
  database:
    url: %q
%s`, identity.cert, identity.key, identity.ca, p.operations, p.public, publicTLS, p.bridge, p.internal, p.bridge, s.databaseURL, ui)
}

// identityFiles names the files under identity: the certificate of the core,
// its key, and the CA that every caller of the internal port must come from.
type identityFiles struct {
	cert, key, ca string
}

// componentURI is the URI SAN that names a component (runtime spec §10).
func componentURI(name string) *url.URL {
	return &url.URL{Scheme: "spiffe", Host: "konfidence", Path: "/component/" + name}
}

// certificateAuthority signs every identity certificate of the tests.
type certificateAuthority struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
}

// testCA is the one CA of the test process. Each core trusts it through its
// identity.ca, so a caller proves its component with a certificate from it.
var testCA = sync.OnceValue(func() *certificateAuthority {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	Expect(err).NotTo(HaveOccurred())
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(time.Now().UnixNano()),
		Subject:               pkix.Name{CommonName: "konfidence test ca"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
		BasicConstraintsValid: true,
		IsCA:                  true,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	Expect(err).NotTo(HaveOccurred())
	cert, err := x509.ParseCertificate(der)
	Expect(err).NotTo(HaveOccurred())
	return &certificateAuthority{cert: cert, key: key}
})

// issue signs a certificate for server and client use that names the given
// components, or no component at all.
func (ca *certificateAuthority) issue(components ...string) tls.Certificate {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	Expect(err).NotTo(HaveOccurred())
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "konfidence test identity"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
	}
	for _, name := range components {
		template.URIs = append(template.URIs, componentURI(name))
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca.cert, &key.PublicKey, ca.key)
	Expect(err).NotTo(HaveOccurred())
	return tls.Certificate{Certificate: [][]byte{der}, PrivateKey: key}
}

// writeIdentity writes the identity of a core that runs the issuer and the
// keyring beside it, for 127.0.0.1.
func writeIdentity() identityFiles {
	ca := testCA()
	cert := ca.issue("core", "issuer", "keyring")
	keyDER, err := x509.MarshalPKCS8PrivateKey(cert.PrivateKey)
	Expect(err).NotTo(HaveOccurred())

	dir := GinkgoT().TempDir()
	files := identityFiles{
		cert: filepath.Join(dir, "identity.crt"),
		key:  filepath.Join(dir, "identity.key"),
		ca:   filepath.Join(dir, "ca.crt"),
	}
	Expect(os.WriteFile(files.cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: cert.Certificate[0]}), 0o600)).To(Succeed())
	Expect(os.WriteFile(files.key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600)).To(Succeed())
	Expect(os.WriteFile(files.ca, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: ca.cert.Raw}), 0o600)).To(Succeed())
	return files
}

// internalClient calls the internal port of the core over TLS, with a client
// certificate of the test CA that names the given components, or none.
func (p *process) internalClient(components ...string) *connect.Client {
	ca := testCA()
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	transport := &http.Transport{TLSClientConfig: &tls.Config{
		RootCAs:      roots,
		Certificates: []tls.Certificate{ca.issue(components...)},
		MinVersion:   tls.VersionTLS12,
	}}
	client := &http.Client{Timeout: 5 * time.Second, Transport: transport}
	return connect.NewClient(connecthttp.NewTransport(client, fmt.Sprintf("https://127.0.0.1:%d", p.ports.internal)))
}

func writeConfig(content string) string {
	path := filepath.Join(GinkgoT().TempDir(), "konfidence.yaml")
	Expect(os.WriteFile(path, []byte(content), 0o600)).To(Succeed())
	return path
}

// logBuffer collects what the process logs, safe for the goroutines of the
// process and the reads of the test.
type logBuffer struct {
	mu  sync.Mutex
	buf bytes.Buffer
}

func (l *logBuffer) Write(p []byte) (int, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.Write(p)
}

func (l *logBuffer) String() string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.buf.String()
}

// captureLogs sends the log of the process into a buffer until the test ends.
// The time attribute is dropped, so a test can search the lines for numbers.
func captureLogs() *logBuffer {
	logs := &logBuffer{}
	previous := slog.Default()
	DeferCleanup(func() { slog.SetDefault(previous) })
	slog.SetDefault(slog.New(slog.NewTextHandler(io.MultiWriter(logs, GinkgoWriter), &slog.HandlerOptions{
		Level: slog.LevelDebug,
		ReplaceAttr: func(groups []string, a slog.Attr) slog.Attr {
			if len(groups) == 0 && a.Key == slog.TimeKey {
				return slog.Attr{}
			}
			return a
		},
	})))
	return logs
}

// process is one running `konfidence run all` with the core, the issuer, and
// the keyring.
type process struct {
	ports       ports
	configPath  string
	logs        *logBuffer
	scheme      string
	origin      string // the public URL, where a browser opens the UI
	databaseURL string
	issuer      *issuerSwitch
	keyring     *keyringRecord
}

// registry is what `konfidence run all` runs: the core beside the issuer and
// the keyring (core spec §9).
func registry(component runtime.Component, issuer *issuerSwitch, keyring *keyringRecord) []runtime.Component {
	return []runtime.Component{component, testIssuer(issuer), testKeyring(keyring)}
}

// start runs the core in the background until the test ends, and returns once
// its public port accepts connections.
func start(component runtime.Component, s settings) *process {
	p := &process{
		ports: freePorts(), logs: captureLogs(), scheme: "http", databaseURL: s.databaseURL,
		issuer: &issuerSwitch{}, keyring: &keyringRecord{},
	}
	p.origin = publicURLOf(p.ports, s)
	if s.publicTLS != nil {
		p.scheme = "https"
	}
	p.configPath = writeConfig(configFile(p.ports, s))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		defer GinkgoRecover()
		done <- runtime.Run(ctx, p.configPath, []string{"all"}, registry(component, p.issuer, p.keyring))
	}()
	DeferCleanup(func() {
		cancel()
		Eventually(done, 35*time.Second).Should(Receive(BeNil()), "a process exits with 0 after a signal")
	})

	Eventually(func() error {
		select {
		case err := <-done:
			return StopTrying(fmt.Sprintf("the process exited before it opened its public port: %v\n%s", err, p.logs))
		default:
		}
		conn, err := net.DialTimeout("tcp", p.publicAddress(), time.Second)
		if err != nil {
			return err
		}
		return conn.Close()
	}, 15*time.Second, 50*time.Millisecond).Should(Succeed())
	return p
}

// startReady starts the core on a migrated database and waits until it
// reports ready.
func startReady(component runtime.Component, s settings) *process {
	if s.databaseURL == "" {
		s.databaseURL = migratedDatabase()
	}
	p := start(component, s)
	Eventually(p.readyz, 15*time.Second, 100*time.Millisecond).Should(Equal(http.StatusOK))
	return p
}

// runUntilExit runs the core and returns the error of its exit and its log.
// An error stands for exit code 1.
func runUntilExit(component runtime.Component, configPath string) (string, error) {
	return runRegistryUntilExit(configPath, registry(component, &issuerSwitch{}, &keyringRecord{}))
}

// runRegistryUntilExit runs exactly the given components, such as the core
// without the issuer, and returns the error of the exit and the log.
func runRegistryUntilExit(configPath string, components []runtime.Component) (string, error) {
	logs := captureLogs()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := runtime.Run(ctx, configPath, []string{"all"}, components)
	Expect(ctx.Err()).NotTo(HaveOccurred(), "the process did not exit on its own")
	return logs.String(), err
}

func (p *process) publicAddress() string {
	return fmt.Sprintf("127.0.0.1:%d", p.ports.public)
}

func (p *process) publicURL() string {
	return p.scheme + "://" + p.publicAddress()
}

func (p *process) readyz() int {
	resp, err := httpClient().Get(fmt.Sprintf("http://127.0.0.1:%d/readyz", p.ports.operations))
	if err != nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

func httpClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second}
}

// response is what a client sees of one HTTP answer.
type response struct {
	status int
	header http.Header
	body   string
}

// errorReason decodes the reason of a Connect error in JSON.
func (r response) errorReason() string {
	var body struct {
		Details []struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"details"`
	}
	Expect(json.Unmarshal([]byte(r.body), &body)).To(Succeed(), r.body)
	for _, d := range body.Details {
		if d.Type != "google.rpc.ErrorInfo" {
			continue
		}
		raw, err := base64.RawStdEncoding.DecodeString(strings.TrimRight(d.Value, "="))
		Expect(err).NotTo(HaveOccurred())
		info := &errdetails.ErrorInfo{}
		Expect(proto.Unmarshal(raw, info)).To(Succeed())
		return info.GetReason()
	}
	return ""
}

func (p *process) do(method, path string, body io.Reader, header http.Header) response {
	req, err := http.NewRequest(method, p.publicURL()+path, body)
	Expect(err).NotTo(HaveOccurred())
	for k, v := range header {
		req.Header[k] = v
	}
	resp, err := httpClient().Do(req)
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = resp.Body.Close() }()
	data, err := io.ReadAll(resp.Body)
	Expect(err).NotTo(HaveOccurred())
	return response{status: resp.StatusCode, header: resp.Header, body: string(data)}
}

func (p *process) get(path string) response {
	return p.do(http.MethodGet, path, nil, nil)
}

func (p *process) connectClient() *connect.Client {
	return connect.NewClient(connecthttp.NewTransport(httpClient(), p.publicURL()))
}

func (p *process) setupClient() setupv1alpha1connect.SetupServiceClient {
	return setupv1alpha1connect.NewSetupServiceClient(p.connectClient())
}

// methodNamed finds the method of a service by its short name, such as
// "Authenticated".
func methodNamed(methods []connect.Method, name string) connect.Spec {
	for _, m := range methods {
		if strings.HasSuffix(m.Spec.Procedure, "/"+name) {
			return m.Spec
		}
	}
	Fail("no method " + name)
	return connect.Spec{}
}

// callWithText calls a method of the chain test service over Connect with the
// given text in its request.
func (p *process) callWithText(spec connect.Spec, text string) error {
	desc := spec.Schema.(protoreflect.MethodDescriptor)
	req := dynamicpb.NewMessage(desc.Input())
	req.Set(desc.Input().Fields().ByName("text"), protoreflect.ValueOfString(text))
	res := dynamicpb.NewMessage(desc.Output())
	return p.connectClient().CallUnary(context.Background(), spec, req, res)
}

// errorDetails decodes the details of a Connect error that the client got.
func errorDetails(err error) (*errdetails.ErrorInfo, *errdetails.BadRequest) {
	var connectErr *connect.Error
	Expect(errors.As(err, &connectErr)).To(BeTrue(), "not a Connect error: %v", err)
	var info *errdetails.ErrorInfo
	var bad *errdetails.BadRequest
	for _, d := range connectErr.Details() {
		msg, err := connectproto.UnmarshalErrorDetail(d)
		Expect(err).NotTo(HaveOccurred())
		switch m := msg.(type) {
		case *errdetails.ErrorInfo:
			info = m
		case *errdetails.BadRequest:
			bad = m
		}
	}
	return info, bad
}

func violatedFields(bad *errdetails.BadRequest) []string {
	var fields []string
	for _, v := range bad.GetFieldViolations() {
		fields = append(fields, v.GetField())
	}
	return fields
}

// selfSignedCertificate writes a certificate for 127.0.0.1 and its key, and
// returns the files and the certificate.
func selfSignedCertificate() (tlsFiles, *x509.Certificate) {
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	Expect(err).NotTo(HaveOccurred())
	template := &x509.Certificate{
		SerialNumber: big.NewInt(time.Now().UnixNano()),
		Subject:      pkix.Name{CommonName: "konfidence.example.com"},
		DNSNames:     []string{"konfidence.example.com"},
		IPAddresses:  []net.IP{net.ParseIP("127.0.0.1")},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth},
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	Expect(err).NotTo(HaveOccurred())
	cert, err := x509.ParseCertificate(der)
	Expect(err).NotTo(HaveOccurred())
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	Expect(err).NotTo(HaveOccurred())

	dir := GinkgoT().TempDir()
	files := tlsFiles{cert: filepath.Join(dir, "public.crt"), key: filepath.Join(dir, "public.key")}
	Expect(os.WriteFile(files.cert, pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}), 0o600)).To(Succeed())
	Expect(os.WriteFile(files.key, pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER}), 0o600)).To(Succeed())
	return files, cert
}

// trustingClient trusts only the given certificate.
func trustingClient(cert *x509.Certificate) *http.Client {
	pool := x509.NewCertPool()
	pool.AddCert(cert)
	return &http.Client{
		Timeout:   5 * time.Second,
		Transport: &http.Transport{TLSClientConfig: &tls.Config{RootCAs: pool, MinVersion: tls.VersionTLS12}},
	}
}

// The person of every setup in these tests.
const (
	setupName  = "Ada Lovelace"
	setupEmail = "ada.lovelace@example.com"
)

// The outcomes of a call that a client tells apart, such as the code and the
// reason of setup spec §6.
const (
	setupSucceeded      = "success"
	setupClosed         = "not_found SETUP_CLOSED"
	setupLinkInvalid    = "failed_precondition SETUP_LINK_INVALID"
	setupPasskeyInvalid = "failed_precondition SETUP_PASSKEY_INVALID"
	setupInvalidRequest = "invalid_argument INVALID_REQUEST"
)

// outcome names what a client sees of the answer to a call: "success", or the
// code and the reason.
func outcome(err error) string {
	if err == nil {
		return setupSucceeded
	}
	var connectErr *connect.Error
	Expect(errors.As(err, &connectErr)).To(BeTrue(), "not a Connect error: %v", err)
	info, _ := errorDetails(err)
	return connectErr.Code().String() + " " + info.GetReason()
}

// invite asks for a setup link as `konfidence superadmin invite` does, and
// returns the token of the link.
func (p *process) invite() string {
	link, _, err := core.InviteSuperadminTraced(context.Background(), p.configPath)
	Expect(err).NotTo(HaveOccurred())
	token, found := strings.CutPrefix(link, p.origin+"/setup#")
	Expect(found).To(BeTrue(), "the link %q opens no setup page of %s", link, p.origin)
	return token
}

func (p *process) beginSetup(token string) (*setupv1alpha1.BeginSetupResponse, error) {
	return p.beginSetupAs(token, setupName, setupEmail)
}

// beginSetupAs begins a setup for another person than the one of most tests.
func (p *process) beginSetupAs(token, name, email string) (*setupv1alpha1.BeginSetupResponse, error) {
	return p.setupClient().BeginSetup(context.Background(), &setupv1alpha1.BeginSetupRequest{
		Token: token, Name: name, Email: email,
	})
}

func (p *process) finishSetup(token, responseJSON string) error {
	_, err := p.setupClient().FinishSetup(context.Background(), &setupv1alpha1.FinishSetupRequest{
		Token: token, ResponseJson: responseJSON,
	})
	return err
}

// createPasskey begins a setup with the link and lets a browser on the
// public URL create the passkey. It returns the response of the browser.
func (p *process) createPasskey(token string) string {
	return p.createPasskeyAs(token, setupName, setupEmail)
}

// createPasskeyAs is createPasskey for another person.
func (p *process) createPasskeyAs(token, name, email string) string {
	res, err := p.beginSetupAs(token, name, email)
	Expect(err).NotTo(HaveOccurred())
	return browserCreatesPasskey(res.GetCreationOptionsJson(), p.origin)
}

// setUp runs a whole setup from a new link, and returns the link and the
// response of the browser that finished it.
func (p *process) setUp() (token, responseJSON string) {
	token = p.invite()
	responseJSON = p.createPasskey(token)
	Expect(p.finishSetup(token, responseJSON)).To(Succeed())
	return token, responseJSON
}

// browser is one browser profile on the public URL, with a cookie jar. Two
// browsers of one process share nothing.
type browser struct {
	p       *process
	jar     http.CookieJar
	client  *connect.Client
	headers *browserHeaders
}

func (p *process) newBrowser() *browser {
	jar, err := cookiejar.New(nil)
	Expect(err).NotTo(HaveOccurred())
	headers := &browserHeaders{header: http.Header{}}
	httpClient := httpClient()
	httpClient.Jar = jar
	httpClient.Transport = headers
	return &browser{p: p, jar: jar, headers: headers, client: connect.NewClient(connecthttp.NewTransport(httpClient, p.publicURL()))}
}

// browserHeaders adds the headers that a browser sends with every request,
// such as its User-Agent, over those of the Connect client.
type browserHeaders struct {
	mu     sync.Mutex
	header http.Header
}

func (h *browserHeaders) set(name, value string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.header.Set(name, value)
}

func (h *browserHeaders) RoundTrip(req *http.Request) (*http.Response, error) {
	h.mu.Lock()
	header := h.header.Clone()
	h.mu.Unlock()
	sent := req.Clone(req.Context())
	for name, values := range header {
		sent.Header[name] = values
	}
	return http.DefaultTransport.RoundTrip(sent)
}

// clientHeader sets the User-Agent of every later call of the browser.
func (b *browser) clientHeader(userAgent string) {
	b.headers.set("User-Agent", userAgent)
}

func (b *browser) setup() setupv1alpha1connect.SetupServiceClient {
	return setupv1alpha1connect.NewSetupServiceClient(b.client)
}

func (b *browser) auth() authv1alpha1connect.AuthServiceClient {
	return authv1alpha1connect.NewAuthServiceClient(b.client)
}

func (b *browser) organisations() organisationv1alpha1connect.OrganisationServiceClient {
	return organisationv1alpha1connect.NewOrganisationServiceClient(b.client)
}

func (b *browser) superadmins() superadminv1alpha1connect.SuperadminServiceClient {
	return superadminv1alpha1connect.NewSuperadminServiceClient(b.client)
}

func (b *browser) members() memberv1alpha1connect.MemberServiceClient {
	return memberv1alpha1connect.NewMemberServiceClient(b.client)
}

func (b *browser) roles() accessv1alpha1connect.RoleServiceClient {
	return accessv1alpha1connect.NewRoleServiceClient(b.client)
}

func (b *browser) bindings() accessv1alpha1connect.BindingServiceClient {
	return accessv1alpha1connect.NewBindingServiceClient(b.client)
}

func (b *browser) projects() projectv1alpha1connect.ProjectServiceClient {
	return projectv1alpha1connect.NewProjectServiceClient(b.client)
}

func (b *browser) organisationSettings() organisationv1alpha1connect.OrganisationSettingsServiceClient {
	return organisationv1alpha1connect.NewOrganisationSettingsServiceClient(b.client)
}

// address is where the jar keeps the cookies: the address that the test dials.
func (b *browser) address() *url.URL {
	u, err := url.Parse(b.p.publicURL())
	Expect(err).NotTo(HaveOccurred())
	return u
}

// cookie returns the session cookie that the browser sends, or nil. The jar
// keeps only its name and its value.
func (b *browser) cookie() *http.Cookie {
	for _, c := range b.jar.Cookies(b.address()) {
		if c.Name == "konfidence-session" || c.Name == "__Host-konfidence-session" {
			return c
		}
	}
	return nil
}

// setCookie puts a cookie into the browser, such as one from another browser.
func (b *browser) setCookie(c *http.Cookie) {
	b.jar.SetCookies(b.address(), []*http.Cookie{c})
}

// setUp runs a whole setup from a new link. The browser is logged in afterwards.
func (b *browser) setUp() *savedPasskey {
	token := b.p.invite()
	res, err := b.setup().BeginSetup(context.Background(), &setupv1alpha1.BeginSetupRequest{
		Token: token, Name: setupName, Email: setupEmail,
	})
	Expect(err).NotTo(HaveOccurred())
	k, responseJSON := b.createPasskey(res.GetCreationOptionsJson())
	Expect(b.finishSetup(token, responseJSON)).To(Succeed())
	return k
}

func (b *browser) finishSetup(token, responseJSON string) error {
	_, err := b.setup().FinishSetup(context.Background(), &setupv1alpha1.FinishSetupRequest{
		Token: token, ResponseJson: responseJSON,
	})
	return err
}

// createPasskey answers creation options with a new passkey, and returns the
// passkey for later logins.
func (b *browser) createPasskey(creationOptionsJSON string) (k *savedPasskey, responseJSON string) {
	return newPasskey(creationOptionsJSON, b.p.origin)
}

// login logs the browser in with a saved passkey.
func (b *browser) login(k *savedPasskey) error {
	req, err := b.finishRequest(k)
	if err != nil {
		return err
	}
	_, err = b.auth().FinishPasskey(context.Background(), req)
	return err
}

// finishRequest begins a login and signs its challenge with the passkey. The
// caller sends the request, so a test can send it late, twice, or changed.
func (b *browser) finishRequest(k *savedPasskey) (*authv1alpha1.FinishPasskeyRequest, error) {
	res, err := b.auth().BeginPasskey(context.Background(), &authv1alpha1.BeginPasskeyRequest{})
	if err != nil {
		return nil, err
	}
	options, err := virtualwebauthn.ParseAssertionOptions(res.GetRequestOptionsJson())
	if err != nil {
		return nil, err
	}
	return &authv1alpha1.FinishPasskeyRequest{
		ChallengeId:  res.GetChallengeId(),
		CredentialId: k.credential.ID,
		ResponseJson: virtualwebauthn.CreateAssertionResponse(k.rp, k.authenticator, k.credential, *options),
	}, nil
}

// randomToken is a token of the right form that no link holds.
func randomToken() string {
	raw := make([]byte, 32)
	_, err := rand.Read(raw)
	Expect(err).NotTo(HaveOccurred())
	return base64.RawURLEncoding.EncodeToString(raw)
}

// dbConn opens a connection of the test to the database of the process, as
// an operator with psql has, until the test ends.
func (p *process) dbConn(ctx context.Context) *pgx.Conn {
	conn, err := pgx.Connect(ctx, p.databaseURL)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// sql changes the database of the process behind its back.
func (p *process) sql(statement string, args ...any) {
	ctx := context.Background()
	_, err := p.dbConn(ctx).Exec(ctx, statement, args...)
	Expect(err).NotTo(HaveOccurred())
}

func (p *process) count(query string, args ...any) int {
	ctx := context.Background()
	var n int
	Expect(p.dbConn(ctx).QueryRow(ctx, query, args...).Scan(&n)).To(Succeed())
	return n
}

// challengesOf counts the passkey challenges that the database holds for
// the link of token.
func (p *process) challengesOf(token string) int {
	return p.count(`SELECT count(*) FROM account.passkey_challenge
		WHERE link_id = (SELECT id FROM account.link WHERE token_hash = $1)`, tokenHash(token))
}

// holdChallenges keeps every write to the passkey challenges waiting, as a
// slow database does, until the returned release runs. The calls that wait
// then run at the same time.
func (p *process) holdChallenges() (release func()) {
	ctx := context.Background()
	tx, err := p.dbConn(ctx).Begin(ctx)
	Expect(err).NotTo(HaveOccurred())
	_, err = tx.Exec(ctx, `LOCK TABLE account.passkey_challenge IN EXCLUSIVE MODE`)
	Expect(err).NotTo(HaveOccurred())
	var once sync.Once
	release = func() { once.Do(func() { Expect(tx.Commit(ctx)).To(Succeed()) }) }
	DeferCleanup(release)
	return release
}

// waitingOnLocks counts the sessions of the process that wait for a lock.
func (p *process) waitingOnLocks() int {
	return p.count(`SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event_type = 'Lock'`)
}

// slowCommitDatabase is a migrated database whose commits holdCommits can hold.
// Every session of the process on it waits for a standby, once one is set.
func slowCommitDatabase() string {
	u, err := url.Parse(migratedDatabase())
	Expect(err).NotTo(HaveOccurred())
	q := u.Query()
	q.Set("synchronous_commit", "on")
	u.RawQuery = q.Encode()
	return u.String()
}

// holdCommits keeps every commit on a slowCommitDatabase waiting, as a slow disk
// does, until the returned release runs. A held transaction has passed its
// serialization check, and no other session sees its rows yet. PostgreSQL has no
// direct switch for that state, so the commits wait for a standby that never comes.
func (p *process) holdCommits() (release func()) {
	ctx := context.Background()
	admin := p.dbConn(ctx)
	reload := func(statements ...string) {
		for _, s := range append(statements, `SELECT pg_reload_conf()`) {
			_, err := admin.Exec(ctx, s)
			Expect(err).NotTo(HaveOccurred())
		}
	}
	var once sync.Once
	release = func() {
		once.Do(func() {
			reload(`ALTER SYSTEM RESET synchronous_standby_names`, `ALTER SYSTEM RESET synchronous_commit`)
		})
	}
	DeferCleanup(release)
	// The standby setting spans the server, so every other database commits locally.
	reload(`ALTER SYSTEM SET synchronous_commit = 'local'`, `ALTER SYSTEM SET synchronous_standby_names = 'no_such_standby'`)

	// The server applies a reload later, so a probe commits until one commit hangs.
	probe := p.dbConn(ctx)
	go func() {
		for {
			if _, err := probe.Exec(ctx, `SELECT pg_logical_emit_message(true, 'probe', '')`); err != nil {
				return
			}
		}
	}()
	Eventually(p.heldCommits, 5*time.Second, 20*time.Millisecond).Should(Equal(1), "the server holds commits")
	_, err := admin.Exec(ctx, `SELECT pg_terminate_backend($1)`, probe.PgConn().PID())
	Expect(err).NotTo(HaveOccurred())
	Eventually(p.heldCommits, 5*time.Second, 20*time.Millisecond).Should(BeZero(), "the probe is gone")
	return release
}

// heldCommits counts the sessions whose commit holdCommits holds.
func (p *process) heldCommits() int {
	return p.count(`SELECT count(*) FROM pg_stat_activity
		WHERE datname = current_database() AND wait_event = 'SyncRep'`)
}

func (p *process) superadmins() int {
	return p.count(`SELECT count(*) FROM account.account WHERE kind = 'superadmin'`)
}

// tokenHash is what the database holds of a token (account spec §2).
func tokenHash(token string) []byte {
	raw, err := base64.RawURLEncoding.DecodeString(token)
	Expect(err).NotTo(HaveOccurred())
	sum := sha256.Sum256(raw)
	return sum[:]
}

// inviteTo creates an organisation as the superadmin, with the address of its
// first administrator, and returns the token of the invite link.
func (p *process) inviteTo(superadmin *browser, name, slug, email string) (organisation *organisationv1alpha1.Organisation, token string) {
	created, err := superadmin.organisations().CreateOrganisation(context.Background(),
		&organisationv1alpha1.CreateOrganisationRequest{Name: name, Slug: slug, AdministratorEmail: email})
	Expect(err).NotTo(HaveOccurred())
	link := created.GetInviteLink().GetUrl()
	token, found := strings.CutPrefix(link, p.origin+"/invite#")
	Expect(found).To(BeTrue(), "the link %q opens no invite page of %s", link, p.origin)
	return created.GetOrganisation(), token
}

// joinWithPasskey accepts an invite with a new passkey. The browser is logged
// in afterwards, and the person keeps the passkey for later logins.
func (b *browser) joinWithPasskey(token, name string) *savedPasskey {
	ctx := context.Background()
	begun, err := b.members().BeginPasskey(ctx, &memberv1alpha1.BeginPasskeyRequest{Token: token, Name: name})
	Expect(err).NotTo(HaveOccurred())
	k, responseJSON := b.createPasskey(begun.GetCreationOptionsJson())
	_, err = b.members().FinishPasskey(ctx, &memberv1alpha1.FinishPasskeyRequest{Token: token, ResponseJson: responseJSON})
	Expect(err).NotTo(HaveOccurred())
	return k
}

// savedPassword is what a person keeps after they chose a password.
type savedPassword struct {
	email, password, key string
	recoveryCodes        []string
	// lastStep is the time step of the last code that the core took. The core
	// takes no step twice, so the next login uses a later one.
	lastStep int64
}

// joinWithPassword accepts an invite, or finishes a member reset, with a
// password and a new authenticator app. The browser is logged in afterwards.
func (b *browser) joinWithPassword(token, name, password string) *savedPassword {
	ctx := context.Background()
	link, err := b.members().CheckLink(ctx, &memberv1alpha1.CheckLinkRequest{Token: token})
	Expect(err).NotTo(HaveOccurred())
	begun, err := b.members().BeginPassword(ctx, &memberv1alpha1.BeginPasswordRequest{Token: token, Name: name, Password: password})
	Expect(err).NotTo(HaveOccurred())
	step := currentStep(time.Now())
	finished, err := b.members().FinishPassword(ctx, &memberv1alpha1.FinishPasswordRequest{
		Token: token, Code: testCode(begun.GetKey(), step),
	})
	Expect(err).NotTo(HaveOccurred())
	return &savedPassword{
		email: link.GetEmail(), password: password, key: begun.GetKey(),
		recoveryCodes: finished.GetRecoveryCodes(), lastStep: step,
	}
}

// passwordLogin logs the browser in with the password and a code of the
// authenticator app. The test acts as the issuer: it calls the core in the
// order of issuer spec §5.4, and answers the client as the issuer does.
func (b *browser) passwordLogin(s *savedPassword) error {
	ctx := context.Background()
	challengeID, _, err := b.loginAcceptPassword(s)
	if err != nil {
		return err
	}
	started, err := b.p.loginIssuerCalls().StartCodeLogin(ctx, &issuerv1.StartCodeLoginRequest{ChallengeId: challengeID})
	if err != nil {
		return loginIssuerAnswer(err)
	}
	key, err := decryptAuthenticator(ctx, b.p.loginKeyring(), started.GetAccountId(), started.GetSecret())
	if err != nil {
		return err
	}
	if key != s.key {
		return loginIssuerRefusal() // the code of the app fits no stored authenticator
	}
	finished, err := b.p.loginIssuerCalls().FinishCodeLogin(ctx, &issuerv1.FinishCodeLoginRequest{
		ChallengeId: challengeID, Step: s.lastStep + 1, ReplacedSessionId: b.loginSessionID(),
		Authenticator: started.GetAuthenticator(),
	})
	if err != nil {
		return loginIssuerAnswer(err)
	}
	s.lastStep++
	b.loginKeepCookie(finished.GetSetCookie())
	return nil
}

// useRecoveryCode logs in with the password, then sends the recovery code as
// the issuer does, with the secret of a new authenticator app. It opens no
// session (D-680).
func (b *browser) useRecoveryCode(s *savedPassword, code string) error {
	_, err := b.loginRecover(s, code)
	return err
}

// loginRecovery is a password login whose recovery code passed. It waits for
// the code of the new authenticator app.
type loginRecovery struct {
	challengeID, accountID string
	key                    string // the key of the new authenticator app
}

func (b *browser) loginRecover(s *savedPassword, code string) (loginRecovery, error) {
	ctx := context.Background()
	challengeID, _, err := b.loginAcceptPassword(s)
	if err != nil {
		return loginRecovery{}, err
	}
	started, err := b.p.loginIssuerCalls().StartCodeLogin(ctx, &issuerv1.StartCodeLoginRequest{ChallengeId: challengeID})
	if err != nil {
		return loginRecovery{}, loginIssuerAnswer(err)
	}
	hash, err := recoveryCodeHash(ctx, b.p.loginKeyring(), started.GetAccountId(), code)
	if err != nil {
		return loginRecovery{}, err
	}
	key, secret, err := newAuthenticator(ctx, b.p.loginKeyring(), started.GetAccountId())
	if err != nil {
		return loginRecovery{}, err
	}
	_, err = b.p.loginIssuerCalls().UseRecoveryCode(ctx, &issuerv1.UseRecoveryCodeRequest{
		ChallengeId: challengeID, Code: hash, NewSecret: secret, AttemptId: started.GetAttemptId(),
	})
	if err != nil {
		return loginRecovery{}, loginIssuerAnswer(err)
	}
	return loginRecovery{challengeID: challengeID, accountID: started.GetAccountId(), key: key}, nil
}

// loginFinishNewAuthenticator confirms the new authenticator app of a
// recovery with its code, as the issuer does. The browser is logged in
// afterwards, and the person keeps the new key and the new recovery codes.
func (b *browser) loginFinishNewAuthenticator(s *savedPassword, r loginRecovery) (*savedPassword, error) {
	ctx := context.Background()
	found, err := b.p.loginIssuerCalls().FindNewAuthenticator(ctx, &issuerv1.FindNewAuthenticatorRequest{ChallengeId: r.challengeID})
	if err != nil {
		return nil, loginIssuerAnswer(err)
	}
	key, err := decryptAuthenticator(ctx, b.p.loginKeyring(), found.GetAccountId(), found.GetSecret())
	if err != nil {
		return nil, err
	}
	if key != r.key {
		return nil, apierror.New(connect.CodeFailedPrecondition, authv1alpha1.AuthErrorReason_NEW_AUTHENTICATOR_CODE_INVALID,
			"the code of the new authenticator app is wrong")
	}
	codes, hashes, err := newRecoveryCodes(ctx, b.p.loginKeyring(), found.GetAccountId())
	if err != nil {
		return nil, err
	}
	step := s.lastStep + 1
	finished, err := b.p.loginIssuerCalls().FinishNewAuthenticator(ctx, &issuerv1.FinishNewAuthenticatorRequest{
		ChallengeId: r.challengeID, Step: step, RecoveryCodeHashes: hashes, ReplacedSessionId: b.loginSessionID(),
	})
	if err != nil {
		return nil, loginIssuerAnswer(err)
	}
	b.loginKeepCookie(finished.GetSetCookie())
	return &savedPassword{email: s.email, password: s.password, key: r.key, recoveryCodes: codes, lastStep: step}, nil
}

// loginAcceptPassword checks the password as the issuer does, and returns the
// password login that waits for the second factor.
func (b *browser) loginAcceptPassword(s *savedPassword) (challengeID, accountID string, err error) {
	ctx := context.Background()
	started, err := b.p.loginIssuerCalls().StartPasswordLogin(ctx, &issuerv1.StartPasswordLoginRequest{Email: s.email})
	if err != nil {
		return "", "", loginIssuerAnswer(err)
	}
	if started.GetPasswordHash() == "" || started.GetPasswordHash() != testPasswordHash(s.password) {
		return "", "", loginIssuerRefusal()
	}
	accepted, err := b.p.loginIssuerCalls().AcceptPassword(ctx, &issuerv1.AcceptPasswordRequest{
		Email: s.email, AccountId: started.GetAccountId(), AttemptId: started.GetAttemptId(),
		Password: started.GetPassword(),
	})
	if err != nil {
		return "", "", loginIssuerAnswer(err)
	}
	return accepted.GetChallengeId(), started.GetAccountId(), nil
}

// loginIssuerCalls is IssuerService of the core, called in the name of the issuer.
func (p *process) loginIssuerCalls() issuerv1connect.IssuerServiceClient {
	return issuerv1connect.NewIssuerServiceClient(p.asIssuer())
}

// loginKeyring is KeyringService of the core, called in the name of the issuer.
func (p *process) loginKeyring() keyringv1connect.KeyringServiceClient {
	return keyringv1connect.NewKeyringServiceClient(p.asIssuer())
}

// loginIssuerAnswer turns an answer of the core into the one that the issuer
// gives the client (issuer spec §5.4). A waiting address keeps its answer.
func loginIssuerAnswer(err error) error {
	switch connect.CodeOf(err) {
	case connect.CodeNotFound:
		return apierror.New(connect.CodeFailedPrecondition, authv1alpha1.AuthErrorReason_LOGIN_EXPIRED, "the login expired")
	case connect.CodeFailedPrecondition:
		return loginIssuerRefusal()
	}
	return err
}

// loginIssuerRefusal is the one answer of the issuer to a wrong password, code,
// or recovery code.
func loginIssuerRefusal() error {
	return apierror.New(connect.CodeUnauthenticated, authv1alpha1.AuthErrorReason_LOGIN_FAILED, "login failed")
}

// loginSessionID is the ID of the session that the browser holds, as the core
// names it to the issuer, or an empty string without one.
func (b *browser) loginSessionID() string {
	c := b.cookie()
	if c == nil {
		return ""
	}
	raw, err := base64.RawURLEncoding.DecodeString(c.Value)
	Expect(err).NotTo(HaveOccurred())
	sum := sha256.Sum256(raw)
	ctx := context.Background()
	var id string
	err = b.p.dbConn(ctx).QueryRow(ctx,
		`SELECT id::text FROM account.session WHERE value_hash = $1 AND expires_at > now()`, sum[:]).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return ""
	}
	Expect(err).NotTo(HaveOccurred())
	return id
}

// loginKeepCookie stores the cookie of the core in the browser, as the issuer
// passes it on unchanged.
func (b *browser) loginKeepCookie(setCookie string) {
	c, err := http.ParseSetCookie(setCookie)
	Expect(err).NotTo(HaveOccurred())
	b.setCookie(c)
}

// memberPassword is the password of every member that joins through
// organisationWithAdministrator or memberWith.
const memberPassword = "a quiet harbour under winter stars"

// member is a person who joined an organisation with a password, logged in in b.
type member struct {
	b              *browser
	saved          *savedPassword
	accountID      string // acc_…
	organisationID string // org_…
}

// organisationWithAdministrator creates an organisation as the superadmin. Its
// first Administrator joins with a password in a new browser.
func (p *process) organisationWithAdministrator(superadmin *browser, slug, email string) *member {
	organisation, token := p.inviteTo(superadmin, slug, slug, email)
	return p.joinAsMember(token, email, organisation.GetId())
}

// memberWith invites the address with the role, to the project or with an
// empty projectID to the organisation. The person joins with a password in a
// new browser.
func (p *process) memberWith(by *member, email string, role accessv1alpha1.Role, projectID string) *member {
	created, err := by.b.members().CreateInvite(context.Background(), &memberv1alpha1.CreateInviteRequest{
		OrganisationId: by.organisationID, Email: email, Role: role, ProjectId: projectID,
	})
	Expect(err).NotTo(HaveOccurred())
	link := created.GetInviteLink().GetUrl()
	token, found := strings.CutPrefix(link, p.origin+"/invite#")
	Expect(found).To(BeTrue(), "the link %q opens no invite page of %s", link, p.origin)
	return p.joinAsMember(token, email, by.organisationID)
}

// joinAsMember accepts an invite with a password in a new browser. The name
// of the person is the local part of the address.
func (p *process) joinAsMember(token, email, organisationID string) *member {
	b := p.newBrowser()
	name, _, _ := strings.Cut(email, "@")
	saved := b.joinWithPassword(token, name, memberPassword)
	res, err := b.auth().GetSession(context.Background(), &authv1alpha1.GetSessionRequest{})
	Expect(err).NotTo(HaveOccurred())
	return &member{b: b, saved: saved, accountID: res.GetSession().GetAccountId(), organisationID: organisationID}
}

// createProject creates a project in the organisation, with a new request ID.
func (b *browser) createProject(organisationID, name string) *projectv1alpha1.Project {
	res, err := b.projects().CreateProject(context.Background(), &projectv1alpha1.CreateProjectRequest{
		OrganisationId: organisationID,
		Project:        &projectv1alpha1.Project{Name: name},
		RequestId:      uuid.NewString(),
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetProject()
}

// expireSudo moves the end of sudo mode of the session of b into the past, as
// if its length ran out.
func (p *process) expireSudo(b *browser) {
	id := b.loginSessionID()
	Expect(id).NotTo(BeEmpty(), "the browser holds a live session")
	p.sql(`UPDATE account.session SET sudo_until = now() - interval '1 second' WHERE id = $1::uuid`, id)
}

// confirmWithCode enters sudo mode in the dialog "Confirm it's you" with the
// next code of the authenticator app of m. The browser keeps the new cookie.
func (b *browser) confirmWithCode(m *member) error {
	ctx := context.Background()
	if _, err := b.auth().BeginSudo(ctx, &authv1alpha1.BeginSudoRequest{}); err != nil {
		return err
	}
	// The core takes no step twice, and the issuer accepts one step of tolerance.
	// A code of a later step therefore waits for its time.
	step := max(m.saved.lastStep+1, currentStep(time.Now()))
	Eventually(func() int64 { return currentStep(time.Now()) + 1 }, 2*codeStep, time.Second).
		Should(BeNumerically(">=", step))
	_, err := b.auth().FinishSudo(ctx, &authv1alpha1.FinishSudoRequest{
		Proof: &authv1alpha1.FinishSudoRequest_Code{Code: testCode(m.saved.key, step)},
	})
	if err != nil {
		return err
	}
	m.saved.lastStep = step
	return nil
}
