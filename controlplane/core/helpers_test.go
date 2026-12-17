package core_test

import (
	"bytes"
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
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
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/api/konfidence/setup/v1alpha1/setupv1alpha1connect"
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

func freePorts() ports {
	return ports{public: freePort(), bridge: freePort(), internal: freePort(), operations: freePort()}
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
	return fmt.Sprintf(`identity: disabled
operations: { address: "127.0.0.1:%d" }

core:
  listen:
    public:   { address: "127.0.0.1:%d", tls: %s }
    bridge:   { address: "127.0.0.1:%d", tls: disabled }
    internal: { address: "127.0.0.1:%d" }
  database:
    url: %q
%s`, p.operations, p.public, publicTLS, p.bridge, p.internal, s.databaseURL, ui)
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

// process is one running `konfidence run all` with the core.
type process struct {
	ports      ports
	configPath string
	logs       *logBuffer
	scheme     string
}

// start runs the core in the background until the test ends, and returns once
// its public port accepts connections.
func start(component runtime.Component, s settings) *process {
	p := &process{ports: freePorts(), logs: captureLogs(), scheme: "http"}
	if s.publicTLS != nil {
		p.scheme = "https"
	}
	p.configPath = writeConfig(configFile(p.ports, s))

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		defer GinkgoRecover()
		done <- runtime.Run(ctx, p.configPath, []string{"all"}, []runtime.Component{component})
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
	logs := captureLogs()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	err := runtime.Run(ctx, configPath, []string{"all"}, []runtime.Component{component})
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
