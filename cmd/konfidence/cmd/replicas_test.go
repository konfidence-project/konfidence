package cmd_test

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/hmac"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/tls"
	"crypto/x509"
	"crypto/x509/pkix"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"errors"
	"fmt"
	"io"
	"math/big"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
	"github.com/jackc/pgx/v5"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
)

const (
	accessTokenType = "application/vnd.konfidence.access-token.v1+protobuf"
	// passwordHash is what the issuer peppers: the hash of a password of a member.
	passwordHash = "$argon2id$v=19$m=65536,t=3,p=4$c2FsdHNhbHRzYWx0$Zm9yIGFkYS5sb3ZlbGFjZUBleGFtcGxlLmNvbQ"
	recoveryCode = "k7qm-4xzt-91pd"
	// authenticatorSecret is the secret a person shares with their authenticator app.
	authenticatorSecret = "JBSWY3DPEHPK3PXPJBSWY3DPEHPK3PXP"
)

var _ = Describe("Two core replicas on one database", func() {
	var inst *installation

	BeforeEach(func() {
		inst = newInstallation()
	})

	It("verifies a token that one replica signed with the key that the other replica signs with", func(ctx SpecContext) {
		first := inst.startReplica(inst.kekFile)
		second := inst.startReplica(inst.kekFile)

		atFirst, err := first.keyring().Sign(ctx, installationToken("access token of ada.lovelace@example.com"))
		Expect(err).NotTo(HaveOccurred())
		atSecond, err := second.keyring().Sign(ctx, installationToken("access token of grace.hopper@example.com"))
		Expect(err).NotTo(HaveOccurred())

		Expect(atSecond.GetKeyId()).To(Equal(atFirst.GetKeyId()))
		key := inst.storedPublicKey(ctx, atFirst.GetKeyId())
		Expect(verify(key, "access token of ada.lovelace@example.com", atFirst)).To(Succeed())
		Expect(verify(key, "access token of grace.hopper@example.com", atSecond)).To(Succeed())
	})

	It("accepts at one replica a password that the other replica hashed", func(ctx SpecContext) {
		first := inst.startReplica(inst.kekFile)
		second := inst.startReplica(inst.kekFile)

		atFirst, err := first.keyring().Hmac(ctx, pepper(passwordHash))
		Expect(err).NotTo(HaveOccurred())
		atSecond, err := second.keyring().Hmac(ctx, pepper(passwordHash))
		Expect(err).NotTo(HaveOccurred())

		Expect(atSecond.GetMac()).To(Equal(atFirst.GetMac()))
		Expect(atSecond.GetKeyId()).To(Equal(atFirst.GetKeyId()))
	})

	It("ends with one token key of the installation when both replicas sign first at the same time", func(ctx SpecContext) {
		const callsPerReplica = 8
		replicas := inst.startReplicasAtOnce(2)

		n := len(replicas) * callsPerReplica
		payloads := make([]string, n)
		signed := make([]*keyringv1.SignResponse, n)
		failures := make([]error, n)
		// Closing start releases every caller at once, so the first signatures
		// of both replicas meet in the database.
		start := make(chan struct{})
		var wg sync.WaitGroup
		for i := range n {
			r := replicas[i%len(replicas)]
			payloads[i] = fmt.Sprintf("access token %d of ada.lovelace@example.com", i)
			wg.Go(func() {
				<-start
				signed[i], failures[i] = r.keyring().Sign(ctx, installationToken(payloads[i]))
			})
		}
		close(start)
		wg.Wait()

		Expect(errors.Join(failures...)).NotTo(HaveOccurred())
		stored := inst.storedKeyIDs(ctx, "token")
		Expect(stored).To(HaveLen(1))
		key := inst.storedPublicKey(ctx, stored[0])
		for i, s := range signed {
			Expect(s.GetKeyId()).To(Equal(stored[0]))
			Expect(verify(key, payloads[i], s)).To(Succeed())
		}
	})
})

var _ = Describe("An upgrade of an installation of version 0.2.0", func() {
	It("keeps the passwords, the recovery codes, and the authenticators of the key file", func(ctx SpecContext) {
		inst := newInstallation()
		file := inst.writeKeyFile()
		r := inst.startReplica(inst.kekFile)

		Expect(inst.allStoredKeyIDs(ctx)).To(ConsistOf(file.ids()))
		created := inst.storedCreationTimes(ctx)
		for _, k := range file.keys() {
			Expect(created).To(HaveKeyWithValue(k.ID, BeTemporally("==", k.CreatedAt)), "the creation time of the %s key", k.Purpose)
		}

		peppered, err := r.keyring().Hmac(ctx, pepper(passwordHash))
		Expect(err).NotTo(HaveOccurred())
		Expect(peppered.GetKeyId()).To(Equal(file.pepper.ID))
		Expect(peppered.GetMac()).To(Equal(mac(file.pepper, passwordHash)))

		hashed, err := r.keyring().Hmac(ctx, &keyringv1.HmacRequest{
			Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE,
			Data:    []byte(recoveryCode),
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(hashed.GetKeyId()).To(Equal(file.recoveryCode.ID))
		Expect(hashed.GetMac()).To(Equal(mac(file.recoveryCode, recoveryCode)))

		account := newID("acc_")
		decrypted, err := r.keyring().Decrypt(ctx, &keyringv1.DecryptRequest{
			Purpose:    keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
			KeyId:      file.authenticator.ID,
			Context:    account,
			Ciphertext: encrypt(file.authenticator, account, authenticatorSecret),
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(string(decrypted.GetPlaintext())).To(Equal(authenticatorSecret))
	})
})

var _ = Describe("A start with a KEK that is not the one of the database", func() {
	var (
		inst   *installation
		before []string
	)

	BeforeEach(func(ctx SpecContext) {
		inst = newInstallation()
		inst.startReplica(inst.kekFile).stop()
		before = inst.storedRows(ctx)
		Expect(before).NotTo(BeEmpty())
	})

	It("stops at another KEK, names both KEKs, and leaves the stored keys as they were", func(ctx SpecContext) {
		otherKEK := filepath.Join(GinkgoT().TempDir(), "keyring.kek")
		other := writeKEK(otherKEK)

		out, code := inst.runUntilExit(otherKEK)

		Expect(code).To(BeNumerically(">", 0))
		Expect(out).To(And(ContainSubstring(kekID(inst.kek)), ContainSubstring(kekID(other))))
		Expect(inst.storedRows(ctx)).To(Equal(before))
	})

	It("stops without a KEK file, creates none, and leaves the stored keys as they were", func(ctx SpecContext) {
		missing := filepath.Join(GinkgoT().TempDir(), "keyring.kek")

		out, code := inst.runUntilExit(missing)

		Expect(code).To(BeNumerically(">", 0))
		Expect(out).To(ContainSubstring(missing))
		Expect(missing).NotTo(BeAnExistingFile())
		Expect(inst.storedRows(ctx)).To(Equal(before))
	})
})

// installation is one database, one KEK file, one CA of the identity
// certificates, and the folder of one operator.
type installation struct {
	dir         string
	databaseURL string
	kekFile     string
	kek         []byte
	keyFile     string
	ca          *testCA
	identity    identityFiles
}

// newInstallation creates a database, migrates it through `konfidence schema
// migrate`, and keeps every file of the keyring in a temporary folder.
func newInstallation() *installation {
	GinkgoHelper()
	dir := GinkgoT().TempDir()
	ca := newTestCA()
	inst := &installation{
		dir:         dir,
		databaseURL: newDatabase(),
		kekFile:     filepath.Join(dir, "secrets", "keyring.kek"),
		keyFile:     filepath.Join(dir, "keyring.json"),
		ca:          ca,
		identity:    ca.writeIdentity(filepath.Join(dir, "tls")),
	}
	out, code := inst.run(inst.configFor(freePorts(), inst.kekFile), "schema", "migrate")
	Expect(code).To(Equal(0), out)
	return inst
}

// configFor writes the configuration file of one replica. Replicas differ only
// in their ports, and share the identity certificate of the installation.
func (inst *installation) configFor(p ports, kekFile string) string {
	GinkgoHelper()
	content := fmt.Sprintf(`publicURL: "http://localhost:%d"
identity: { cert: %q, key: %q, ca: %q }
operations: { address: "127.0.0.1:%d" }

core:
  listen:
    public:   { address: "127.0.0.1:%d", tls: disabled }
    bridge:   { address: "127.0.0.1:%d", tls: disabled }
    internal: { address: "127.0.0.1:%d" }
  bridge:
    publicAddress: "127.0.0.1:%d"
  database:
    url: %q

keyring:
  kek:
    file: %q
  file: %q
`, p.public, inst.identity.cert, inst.identity.key, inst.identity.ca, p.operations, p.public, p.bridge, p.internal, p.bridge, inst.databaseURL, kekFile, inst.keyFile)
	path := filepath.Join(GinkgoT().TempDir(), "konfidence.yaml")
	Expect(os.WriteFile(path, []byte(content), 0o600)).To(Succeed())
	return path
}

// command builds `konfidence <args>` as a process of its own, with a home
// folder that is not the one of the person who runs the tests.
func (inst *installation) command(args ...string) *exec.Cmd {
	c := exec.Command(konfidenceBinary(), args...)
	c.Env = append(os.Environ(),
		runAsBinary+"=1",
		"HOME="+inst.dir,
		"XDG_CONFIG_HOME="+filepath.Join(inst.dir, ".config"),
	)
	return c
}

// run runs a command to its end and returns its output and exit code.
func (inst *installation) run(configPath string, args ...string) (string, int) {
	GinkgoHelper()
	c := inst.command(append(args, "--config", configPath)...)
	out := &syncBuffer{}
	c.Stdout = io.MultiWriter(out, GinkgoWriter)
	c.Stderr = c.Stdout
	Expect(c.Start()).To(Succeed())
	exited := make(chan error, 1)
	go func() { exited <- c.Wait() }()
	select {
	case err := <-exited:
		return out.String(), exitCode(err)
	case <-time.After(90 * time.Second):
		_ = c.Process.Kill()
		Fail("konfidence " + args[0] + " did not exit on its own:\n" + out.String())
		return "", -1
	}
}

// runUntilExit starts a replica with the given KEK file and returns what it
// printed and its exit code.
func (inst *installation) runUntilExit(kekFile string) (string, int) {
	GinkgoHelper()
	return inst.run(inst.configFor(freePorts(), kekFile), "run", "all")
}

// replica is one running `konfidence run all`.
type replica struct {
	ports     ports
	cmd       *exec.Cmd
	output    *syncBuffer
	exited    chan error
	callerTLS *tls.Config
}

// startReplica starts a replica with the given KEK file and waits until it
// reports ready.
func (inst *installation) startReplica(kekFile string) *replica {
	GinkgoHelper()
	r := inst.launch(kekFile)
	r.waitReady()
	inst.readKEK()
	return r
}

// startReplicasAtOnce starts n replicas side by side before any of them is
// ready, as a rollout of several pods does.
func (inst *installation) startReplicasAtOnce(n int) []*replica {
	GinkgoHelper()
	replicas := make([]*replica, n)
	for i := range replicas {
		replicas[i] = inst.launch(inst.kekFile)
	}
	for _, r := range replicas {
		r.waitReady()
	}
	inst.readKEK()
	return replicas
}

func (inst *installation) launch(kekFile string) *replica {
	GinkgoHelper()
	p := freePorts()
	r := &replica{
		ports:     p,
		cmd:       inst.command("run", "all", "--config", inst.configFor(p, kekFile)),
		output:    &syncBuffer{},
		exited:    make(chan error, 1),
		callerTLS: inst.ca.clientTLS("issuer"),
	}
	r.cmd.Stdout = io.MultiWriter(r.output, GinkgoWriter)
	r.cmd.Stderr = r.cmd.Stdout
	Expect(r.cmd.Start()).To(Succeed())
	go func() { r.exited <- r.cmd.Wait() }()
	DeferCleanup(r.stopIfRunning)
	return r
}

func (inst *installation) readKEK() {
	GinkgoHelper()
	content, err := os.ReadFile(inst.kekFile)
	Expect(err).NotTo(HaveOccurred(), "the first start creates the KEK file")
	inst.kek, err = base64.StdEncoding.DecodeString(string(bytes.TrimSuffix(content, []byte("\n"))))
	Expect(err).NotTo(HaveOccurred())
}

func (r *replica) waitReady() {
	GinkgoHelper()
	Eventually(func() error {
		select {
		case err := <-r.exited:
			r.exited <- err
			return StopTrying(fmt.Sprintf("the replica exited before it turned ready: %v\n%s", err, r.output))
		default:
		}
		if code := r.readyz(); code != http.StatusOK {
			return fmt.Errorf("readyz answers %d", code)
		}
		return nil
	}, 90*time.Second, 100*time.Millisecond).Should(Succeed())
}

func (r *replica) readyz() int {
	resp, err := httpClient().Get(fmt.Sprintf("http://127.0.0.1:%d/readyz", r.ports.operations))
	if err != nil {
		return 0
	}
	defer func() { _ = resp.Body.Close() }()
	return resp.StatusCode
}

// stop sends SIGTERM and expects a clean exit, as an operator stops a pod.
func (r *replica) stop() {
	GinkgoHelper()
	Expect(r.cmd.Process.Signal(syscall.SIGTERM)).To(Succeed())
	var err error
	Eventually(r.exited, 35*time.Second).Should(Receive(&err))
	// The result goes back, so stopIfRunning sees an exited replica.
	r.exited <- err
	Expect(err).NotTo(HaveOccurred(), "a replica exits with 0 after SIGTERM:\n%s", r.output)
}

// stopIfRunning reads only the channel. The field ProcessState of the command
// belongs to the goroutine that waits for the process.
func (r *replica) stopIfRunning() {
	select {
	case err := <-r.exited:
		r.exited <- err
		return
	default:
	}
	_ = r.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case err := <-r.exited:
		GinkgoWriter.Printf("replica stopped at the end of the test: %v\n", err)
	case <-time.After(35 * time.Second):
		_ = r.cmd.Process.Kill()
	}
}

// keyring is KeyringService on the internal port, called by the issuer: the
// client presents a certificate that names the issuer.
func (r *replica) keyring() keyringv1connect.KeyringServiceClient {
	client := &http.Client{Timeout: 10 * time.Second, Transport: &http.Transport{
		// Each transport gets its own copy: a transport writes its protocols
		// into the config, and the callers of one test run side by side.
		TLSClientConfig:   r.callerTLS.Clone(),
		ForceAttemptHTTP2: true,
	}}
	base := fmt.Sprintf("https://127.0.0.1:%d", r.ports.internal)
	return keyringv1connect.NewKeyringServiceClient(connect.NewClient(connecthttp.NewTransport(client, base)))
}

func installationToken(payload string) *keyringv1.SignRequest {
	return &keyringv1.SignRequest{
		Purpose:     keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN,
		PayloadType: accessTokenType,
		Payload:     []byte(payload),
	}
}

func pepper(data string) *keyringv1.HmacRequest {
	return &keyringv1.HmacRequest{Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER, Data: []byte(data)}
}

// verify checks a signature over the pre-authentication encoding of DSSE, as a
// verifier outside Konfidence does.
func verify(key *mldsa.PublicKey, payload string, signed *keyringv1.SignResponse) error {
	encoded := fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(accessTokenType), accessTokenType, len(payload), payload)
	return mldsa.Verify(key, encoded, signed.GetSignature(), nil)
}

// kekID is the public name of a KEK, as an operator compares it.
func kekID(kek []byte) string {
	sum := sha256.Sum256(append([]byte("konfidence.keyring.kek-id.v1"), kek...))
	return "kek_" + hex.EncodeToString(sum[:8])
}

// writeKEK writes a KEK file as an operator puts it into a Secret.
func writeKEK(path string) []byte {
	GinkgoHelper()
	kek := make([]byte, 32)
	_, _ = rand.Read(kek)
	Expect(os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(kek)+"\n"), 0o600)).To(Succeed())
	return kek
}

// fileKey is one key of a key file of version 0.2.0.
type fileKey struct {
	ID        string    `json:"id"`
	Purpose   string    `json:"purpose"`
	Algorithm string    `json:"algorithm"`
	CreatedAt time.Time `json:"created_at"`
	Secret    string    `json:"secret"`
}

func (k fileKey) secret() []byte {
	GinkgoHelper()
	s, err := base64.StdEncoding.DecodeString(k.Secret)
	Expect(err).NotTo(HaveOccurred())
	return s
}

// keyFile holds the keys that an installation of version 0.2.0 created.
type keyFile struct {
	pepper, loginAddress, recoveryCode, authenticator, token fileKey
}

func (f keyFile) keys() []fileKey {
	return []fileKey{f.pepper, f.loginAddress, f.recoveryCode, f.authenticator, f.token}
}

func (f keyFile) ids() []string {
	ids := make([]string, 0, 5)
	for _, k := range f.keys() {
		ids = append(ids, k.ID)
	}
	return ids
}

// writeKeyFile writes the key file of an installation of version 0.2.0 that
// already signed a token of the installation.
func (inst *installation) writeKeyFile() keyFile {
	GinkgoHelper()
	// Each key gets its own creation time, so a test sees a time that moved to
	// another key.
	created := time.Date(2026, 11, 3, 9, 14, 0, 0, time.UTC)
	newKey := func(purpose, algorithm string) fileKey {
		secret := make([]byte, 32)
		_, _ = rand.Read(secret)
		created = created.Add(37 * time.Hour)
		return fileKey{ID: newID("key_"), Purpose: purpose, Algorithm: algorithm, CreatedAt: created, Secret: base64.StdEncoding.EncodeToString(secret)}
	}
	f := keyFile{
		pepper:        newKey("pepper", "HMAC-SHA-256"),
		loginAddress:  newKey("login-address", "HMAC-SHA-256"),
		recoveryCode:  newKey("recovery-code", "HMAC-SHA-256"),
		authenticator: newKey("authenticator", "AES-256-GCM"),
		token:         newKey("token", "ML-DSA-65"),
	}
	content, err := json.MarshalIndent(map[string]any{
		"version": 1,
		"keys":    []fileKey{f.token, f.pepper, f.loginAddress, f.recoveryCode, f.authenticator},
	}, "", "  ")
	Expect(err).NotTo(HaveOccurred())
	Expect(os.WriteFile(inst.keyFile, content, 0o600)).To(Succeed())
	return f
}

func mac(k fileKey, data string) []byte {
	GinkgoHelper()
	h := hmac.New(sha256.New, k.secret())
	h.Write([]byte(data))
	return h.Sum(nil)
}

// encrypt seals a secret as version 0.2.0 did: nonce, ciphertext, and tag, with
// the context as additional data.
func encrypt(k fileKey, context, plaintext string) []byte {
	GinkgoHelper()
	block, err := aes.NewCipher(k.secret())
	Expect(err).NotTo(HaveOccurred())
	gcm, err := cipher.NewGCM(block)
	Expect(err).NotTo(HaveOccurred())
	nonce := make([]byte, gcm.NonceSize())
	_, _ = rand.Read(nonce)
	return gcm.Seal(nonce, nonce, []byte(plaintext), []byte(context))
}

// newID builds an ID of public API spec §6: a prefix and a UUIDv7 in 26
// lowercase Crockford base32 characters.
func newID(prefix string) string {
	var u [16]byte
	_, _ = rand.Read(u[:])
	var ms [8]byte
	binary.BigEndian.PutUint64(ms[:], uint64(time.Now().UnixMilli()))
	copy(u[:6], ms[2:])
	u[6] = u[6]&0x0f | 0x70
	u[8] = u[8]&0x3f | 0x80

	const crockford = "0123456789abcdefghjkmnpqrstvwxyz"
	out := make([]byte, 26)
	var acc, bits uint
	pos := len(out) - 1
	for i := len(u) - 1; i >= 0; i-- {
		acc |= uint(u[i]) << bits
		for bits += 8; bits >= 5; bits -= 5 {
			out[pos] = crockford[acc&31]
			pos--
			acc >>= 5
		}
	}
	out[pos] = crockford[acc&31]
	return prefix + string(out)
}

// storedKeyIDs reads the key IDs of one purpose of the installation from the
// table of the core.
func (inst *installation) storedKeyIDs(ctx context.Context, purpose string) []string {
	GinkgoHelper()
	return inst.queryStrings(ctx, `SELECT key_id FROM keyring.key WHERE purpose = $1 AND organisation_id IS NULL ORDER BY key_id`, purpose)
}

func (inst *installation) allStoredKeyIDs(ctx context.Context) []string {
	GinkgoHelper()
	return inst.queryStrings(ctx, `SELECT key_id FROM keyring.key ORDER BY key_id`)
}

// storedCreationTimes maps the key ID of every stored key to its column
// created_at.
func (inst *installation) storedCreationTimes(ctx context.Context) map[string]time.Time {
	GinkgoHelper()
	rows, err := inst.connect(ctx).Query(ctx, `SELECT key_id, created_at FROM keyring.key`)
	Expect(err).NotTo(HaveOccurred())
	times := map[string]time.Time{}
	var (
		id string
		at time.Time
	)
	_, err = pgx.ForEachRow(rows, []any{&id, &at}, func() error {
		times[id] = at
		return nil
	})
	Expect(err).NotTo(HaveOccurred())
	return times
}

// storedRows is every stored key as one line, wrapped bytes included, so a
// test sees any change.
func (inst *installation) storedRows(ctx context.Context) []string {
	GinkgoHelper()
	return inst.queryStrings(ctx, `SELECT concat_ws(' ', key_id, purpose, coalesce(organisation_id::text, '-'), algorithm, kek_id, encode(wrapped_key, 'hex'), coalesce(encode(public_key, 'hex'), '-'), created_at::text)
		FROM keyring.key ORDER BY key_id`)
}

func (inst *installation) storedPublicKey(ctx context.Context, keyID string) *mldsa.PublicKey {
	GinkgoHelper()
	conn := inst.connect(ctx)
	var encoded []byte
	Expect(conn.QueryRow(ctx, `SELECT public_key FROM keyring.key WHERE key_id = $1`, keyID).Scan(&encoded)).To(Succeed())
	key, err := mldsa.NewPublicKey(mldsa.MLDSA65(), encoded)
	Expect(err).NotTo(HaveOccurred())
	return key
}

func (inst *installation) queryStrings(ctx context.Context, query string, args ...any) []string {
	GinkgoHelper()
	rows, err := inst.connect(ctx).Query(ctx, query, args...)
	Expect(err).NotTo(HaveOccurred())
	values, err := pgx.CollectRows(rows, pgx.RowTo[string])
	Expect(err).NotTo(HaveOccurred())
	return values
}

func (inst *installation) connect(ctx context.Context) *pgx.Conn {
	GinkgoHelper()
	conn, err := pgx.Connect(ctx, inst.databaseURL)
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(func() { _ = conn.Close(context.Background()) })
	return conn
}

// newDatabase creates an empty database on the Postgres of the checkout and
// drops it when the test ends.
func newDatabase() string {
	GinkgoHelper()
	admin := os.Getenv("KONFIDENCE_TEST_DATABASE_URL")
	Expect(admin).NotTo(BeEmpty(), "KONFIDENCE_TEST_DATABASE_URL names the Postgres of the tests")
	suffix := make([]byte, 8)
	_, _ = rand.Read(suffix)
	name := fmt.Sprintf("kf_replicas_%d_%s", os.Getpid(), hex.EncodeToString(suffix))
	execAdmin(admin, "CREATE DATABASE "+name)
	DeferCleanup(func() { execAdmin(admin, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)") })
	u, err := url.Parse(admin)
	Expect(err).NotTo(HaveOccurred())
	u.Path = "/" + name
	return u.String()
}

func execAdmin(adminURL, stmt string) {
	GinkgoHelper()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	conn, err := pgx.Connect(ctx, adminURL)
	Expect(err).NotTo(HaveOccurred())
	defer func() { _ = conn.Close(ctx) }()
	_, err = conn.Exec(ctx, stmt)
	Expect(err).NotTo(HaveOccurred())
}

// konfidenceBinary is the test binary, which acts as konfidence under runAsBinary.
func konfidenceBinary() string {
	GinkgoHelper()
	path, err := os.Executable()
	Expect(err).NotTo(HaveOccurred())
	return path
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	var exitErr *exec.ExitError
	if errors.As(err, &exitErr) {
		return exitErr.ExitCode()
	}
	return -1
}

// testCA issues the identity certificates of one installation, as cert-manager
// does for the pods of a cluster.
type testCA struct {
	cert *x509.Certificate
	key  *ecdsa.PrivateKey
	pem  []byte
}

func newTestCA() *testCA {
	GinkgoHelper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	Expect(err).NotTo(HaveOccurred())
	template := &x509.Certificate{
		SerialNumber:          big.NewInt(1),
		Subject:               pkix.Name{CommonName: "konfidence test CA"},
		NotBefore:             time.Now().Add(-time.Hour),
		NotAfter:              time.Now().Add(24 * time.Hour),
		IsCA:                  true,
		BasicConstraintsValid: true,
		KeyUsage:              x509.KeyUsageCertSign | x509.KeyUsageDigitalSignature,
	}
	der, err := x509.CreateCertificate(rand.Reader, template, template, &key.PublicKey, key)
	Expect(err).NotTo(HaveOccurred())
	cert, err := x509.ParseCertificate(der)
	Expect(err).NotTo(HaveOccurred())
	return &testCA{cert: cert, key: key, pem: pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der})}
}

// issue creates a certificate for server and client use that names the given
// components in URI SANs, and 127.0.0.1 as the address it serves.
func (ca *testCA) issue(components ...string) (certPEM, keyPEM []byte) {
	GinkgoHelper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	Expect(err).NotTo(HaveOccurred())
	serial, err := rand.Int(rand.Reader, new(big.Int).Lsh(big.NewInt(1), 62))
	Expect(err).NotTo(HaveOccurred())
	template := &x509.Certificate{
		SerialNumber: serial,
		Subject:      pkix.Name{CommonName: "konfidence test identity"},
		NotBefore:    time.Now().Add(-time.Hour),
		NotAfter:     time.Now().Add(24 * time.Hour),
		KeyUsage:     x509.KeyUsageDigitalSignature,
		ExtKeyUsage:  []x509.ExtKeyUsage{x509.ExtKeyUsageServerAuth, x509.ExtKeyUsageClientAuth},
		IPAddresses:  []net.IP{net.IPv4(127, 0, 0, 1)},
		DNSNames:     []string{"localhost"},
	}
	for _, name := range components {
		u, err := url.Parse("spiffe://konfidence/component/" + name)
		Expect(err).NotTo(HaveOccurred())
		template.URIs = append(template.URIs, u)
	}
	der, err := x509.CreateCertificate(rand.Reader, template, ca.cert, &key.PublicKey, ca.key)
	Expect(err).NotTo(HaveOccurred())
	keyDER, err := x509.MarshalPKCS8PrivateKey(key)
	Expect(err).NotTo(HaveOccurred())
	return pem.EncodeToMemory(&pem.Block{Type: "CERTIFICATE", Bytes: der}),
		pem.EncodeToMemory(&pem.Block{Type: "PRIVATE KEY", Bytes: keyDER})
}

// identityFiles are the paths under the key `identity` of a configuration.
type identityFiles struct {
	cert, key, ca string
}

// writeIdentity writes the identity of a pod of `run all`: one certificate
// that names every component of the process.
func (ca *testCA) writeIdentity(dir string) identityFiles {
	GinkgoHelper()
	Expect(os.MkdirAll(dir, 0o700)).To(Succeed())
	certPEM, keyPEM := ca.issue("core", "issuer", "keyring")
	files := identityFiles{
		cert: filepath.Join(dir, "tls.crt"),
		key:  filepath.Join(dir, "tls.key"),
		ca:   filepath.Join(dir, "ca.crt"),
	}
	Expect(os.WriteFile(files.cert, certPEM, 0o600)).To(Succeed())
	Expect(os.WriteFile(files.key, keyPEM, 0o600)).To(Succeed())
	Expect(os.WriteFile(files.ca, ca.pem, 0o600)).To(Succeed())
	return files
}

// clientTLS is the TLS of a caller on the internal port whose certificate
// names one component.
func (ca *testCA) clientTLS(component string) *tls.Config {
	GinkgoHelper()
	certPEM, keyPEM := ca.issue(component)
	cert, err := tls.X509KeyPair(certPEM, keyPEM)
	Expect(err).NotTo(HaveOccurred())
	roots := x509.NewCertPool()
	roots.AddCert(ca.cert)
	return &tls.Config{
		Certificates: []tls.Certificate{cert},
		RootCAs:      roots,
		MinVersion:   tls.VersionTLS13,
	}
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

func httpClient() *http.Client {
	return &http.Client{Timeout: 5 * time.Second}
}

// syncBuffer collects the output of a process, safe for the goroutine that
// copies it and the reads of the test.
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
