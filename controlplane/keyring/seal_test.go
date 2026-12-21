package keyring_test

import (
	"context"
	"crypto"
	"crypto/hpke"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strconv"
	"strings"
	"sync"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gbytes"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/keyring"
	"konfidence.cloud/internal/runtime/runtimetest"
)

const (
	// The context of a registry token is the ID of its registry entry
	// (registry entry spec).
	northwindRegistryEntry = "rge_01ma1rk7h0fb7vv94ka4ch20g4"
	contosoRegistryEntry   = "rge_01ma1rm4p0f57t6bmza7qea9zb"
)

var (
	// registryToken is the token that northwind stores for its ghcr.io entry.
	registryToken = []byte("ghp_northwind_checkout_api_pull_2026")
	// contosoRegistryToken is the token that contoso stores for its entry.
	contosoRegistryToken = []byte("ghp_contoso_billing_api_pull_2026")

	// The info of a seal binds it to the job that pulls checkout-api 1.4.2.
	buildJobInfo = []byte("job 0193f2a4-7c1e-7b3a-9d2f-5e8c1a6b4d70")
	otherJobInfo = []byte("job 0193f2a4-9e05-7c41-8a6b-2f3d7e9c1b58")
)

var _ = Describe("Handing a secret to one job", func() {
	var (
		kekFile string
		keyFile string
	)

	BeforeEach(func() {
		// No test may reach the home folder of the person who runs it.
		GinkgoT().Setenv("HOME", GinkgoT().TempDir())
		GinkgoT().Setenv("XDG_CONFIG_HOME", GinkgoT().TempDir())
		dir := GinkgoT().TempDir()
		kekFile = filepath.Join(dir, "konfidence", "keyring.kek")
		keyFile = filepath.Join(dir, "konfidence", "keyring.json")
	})

	It("seals a registry token so that only the job it was sealed for opens it", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		key := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL, northwind)
		stored := encryptRegistryToken(ctx, k, key, northwind, northwindRegistryEntry, registryToken)
		job := newJobKey()

		res, err := k.client.SealForWorker(ctx, &keyringv1.SealForWorkerRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL,
			OrganisationId: northwind,
			Key:            key.GetKey(),
			Context:        northwindRegistryEntry,
			Ciphertext:     stored,
			RecipientKey:   job.PublicKey().Bytes(),
			Info:           buildJobInfo,
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(res.GetSealed()).NotTo(ContainSubstring(string(registryToken)))

		opened, err := openSeal(job, buildJobInfo, res.GetSealed())
		Expect(err).NotTo(HaveOccurred())
		Expect(opened).To(Equal(registryToken))

		_, err = openSeal(newJobKey(), buildJobInfo, res.GetSealed())
		Expect(err).To(HaveOccurred(), "the key of another job opens the seal")

		_, err = openSeal(job, otherJobInfo, res.GetSealed())
		Expect(err).To(HaveOccurred(), "the seal opens for another job")
	})

	It("seals no registry token for one organisation with the key of another", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL, northwind)
		contosoKey := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL, contoso)
		stored := encryptRegistryToken(ctx, k, contosoKey, contoso, contosoRegistryEntry, contosoRegistryToken)
		job := newJobKey()

		res, err := k.client.SealForWorker(ctx, &keyringv1.SealForWorkerRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL,
			OrganisationId: northwind,
			Key:            contosoKey.GetKey(),
			Context:        contosoRegistryEntry,
			Ciphertext:     stored,
			RecipientKey:   job.PublicKey().Bytes(),
			Info:           buildJobInfo,
		})

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(res.GetSealed()).To(BeEmpty())
		Expect(err.Error()).NotTo(ContainSubstring(string(contosoRegistryToken)))
	})

	Context("with a GitHub App credential", func() {
		const (
			appCredential  = "cre_01ma1rq2s0fb7vv94ka4ch20g4"
			appID          = 914211
			installationID = 50377421
			// installationToken is what GitHub returns for one installation.
			installationToken = "ghs_northwind_checkout_scan_2026"
		)
		var (
			appKey *rsa.PrivateKey
			github *fakeGitHub
		)

		BeforeEach(func() {
			var err error
			appKey, err = rsa.GenerateKey(rand.Reader, 2048)
			Expect(err).NotTo(HaveOccurred())
			github = startFakeGitHub(installationToken)
		})

		// sealAppToken stores the App key as the core does, then asks for a
		// token of storefront-deploy with contents: read.
		sealAppToken := func(ctx context.Context, k *keyringUnderTest, job hpke.PrivateKey) (*keyringv1.SealGitHubAppTokenResponse, error) {
			db := firstStart(ctx, k)
			key := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL, northwind)
			pemKey := pem.EncodeToMemory(&pem.Block{Type: "RSA PRIVATE KEY", Bytes: x509.MarshalPKCS1PrivateKey(appKey)})
			enc, err := k.client.Encrypt(ctx, &keyringv1.EncryptRequest{
				Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL,
				Context:        appCredential,
				Plaintext:      pemKey,
				OrganisationId: northwind,
				Key:            key.GetKey(),
			})
			Expect(err).NotTo(HaveOccurred())
			return k.client.SealGitHubAppToken(ctx, &keyringv1.SealGitHubAppTokenRequest{
				OrganisationId: northwind,
				Key:            key.GetKey(),
				Context:        appCredential,
				Ciphertext:     enc.GetCiphertext(),
				AppId:          appID,
				InstallationId: installationID,
				Repositories:   []string{"storefront-deploy"},
				Permission:     keyringv1.GitHubPermission_GIT_HUB_PERMISSION_CONTENTS_READ,
				RecipientKey:   job.PublicKey().Bytes(),
				Info:           buildJobInfo,
			})
		}

		It("gets a worker an App token only for its repositories, sealed to its job", func(ctx SpecContext) {
			k := startKeyringWith(ctx, configOf(kekFile, keyFile), keyring.WithGitHubAPI(github.server.URL, github.pool()))
			job := newJobKey()

			res, err := sealAppToken(ctx, k, job)

			Expect(err).NotTo(HaveOccurred())
			reqs := github.requests()
			Expect(reqs).To(HaveLen(1))
			got := reqs[0]
			Expect(got.method).To(Equal(http.MethodPost))
			Expect(got.path).To(Equal("/app/installations/50377421/access_tokens"))
			claims := verifyAppJWT(got.authorization, &appKey.PublicKey)
			Expect(claims.Iss).To(BeEquivalentTo("914211"))
			Expect(claims.Exp-claims.Iat).To(BeNumerically("<=", 120), "the JWT lives longer than its call needs")
			Expect(got.body.Repositories).To(Equal([]string{"storefront-deploy"}))
			Expect(got.body.Permissions).To(Equal(map[string]string{"contents": "read"}))

			Expect(res.GetSealed()).NotTo(ContainSubstring(installationToken))
			opened, err := openSeal(job, buildJobInfo, res.GetSealed())
			Expect(err).NotTo(HaveOccurred())
			Expect(string(opened)).To(Equal(installationToken))
		})

		It("names GITHUB_REFUSED when GitHub refuses the App, and keeps the answer of GitHub out of the error", func(ctx SpecContext) {
			github.refuse(http.StatusUnauthorized, `{"message":"A JSON web token could not be decoded secret-detail"}`)
			k := startKeyringWith(ctx, configOf(kekFile, keyFile), keyring.WithGitHubAPI(github.server.URL, github.pool()))

			res, err := sealAppToken(ctx, k, newJobKey())

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
			Expect(errorReason(err)).To(Equal("GITHUB_REFUSED"))
			Expect(err.Error()).NotTo(ContainSubstring("secret-detail"))
			Expect(res.GetSealed()).To(BeEmpty())
		})
	})
})

// startKeyringWith runs a keyring with test options, as startKeyring does.
func startKeyringWith(ctx context.Context, cfg keyring.Config, opts ...keyring.Option) *keyringUnderTest {
	GinkgoHelper()
	log := gbytes.NewBuffer()
	fake := runtimetest.NewCore(GinkgoTB())
	env := fake.RequestPathEnv("keyring")
	env.Logger = slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	svc, err := keyring.New(ctx, env, cfg, opts...)
	Expect(err).NotTo(HaveOccurred())
	return &keyringUnderTest{
		client: keyringv1connect.NewKeyringServiceClient(fake.Dial("keyring")),
		log:    log,
		stop:   fake.Start(svc),
	}
}

// errorReason returns the reason of the ErrorInfo detail of a Connect error.
func errorReason(err error) string {
	var cerr *connect.Error
	if !errors.As(err, &cerr) {
		return ""
	}
	for _, d := range cerr.Details() {
		msg, derr := connectproto.UnmarshalErrorDetail(d)
		if derr != nil {
			continue
		}
		if info, ok := msg.(*errdetails.ErrorInfo); ok {
			return info.GetReason()
		}
	}
	return ""
}

// githubRequest is what the fake GitHub API saw of one call.
type githubRequest struct {
	method, path, authorization string
	body                        struct {
		Repositories []string          `json:"repositories"`
		Permissions  map[string]string `json:"permissions"`
	}
}

// fakeGitHub answers POST /app/installations/{id}/access_tokens over TLS.
type fakeGitHub struct {
	server *httptest.Server
	mu     sync.Mutex
	seen   []githubRequest
	status int
	answer string
}

func startFakeGitHub(token string) *fakeGitHub {
	GinkgoHelper()
	g := &fakeGitHub{status: http.StatusCreated, answer: `{"token":"` + token + `","expires_at":"2026-12-21T13:00:00Z"}`}
	g.server = httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		req := githubRequest{method: r.Method, path: r.URL.Path, authorization: r.Header.Get("Authorization")}
		raw, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(raw, &req.body)
		g.mu.Lock()
		g.seen = append(g.seen, req)
		status, answer := g.status, g.answer
		g.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(status)
		_, _ = io.WriteString(w, answer)
	}))
	DeferCleanup(g.server.Close)
	return g
}

func (g *fakeGitHub) refuse(status int, body string) {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.status, g.answer = status, body
}

func (g *fakeGitHub) requests() []githubRequest {
	g.mu.Lock()
	defer g.mu.Unlock()
	return append([]githubRequest(nil), g.seen...)
}

func (g *fakeGitHub) pool() *x509.CertPool {
	p := x509.NewCertPool()
	p.AddCert(g.server.Certificate())
	return p
}

type appClaims struct {
	Iss any   `json:"iss"`
	Iat int64 `json:"iat"`
	Exp int64 `json:"exp"`
}

// verifyAppJWT checks the RS256 signature of the bearer JWT with the App key
// and returns its claims.
func verifyAppJWT(authorization string, pub *rsa.PublicKey) appClaims {
	GinkgoHelper()
	token, ok := strings.CutPrefix(authorization, "Bearer ")
	Expect(ok).To(BeTrue(), "the call carries no bearer token")
	parts := strings.Split(token, ".")
	Expect(parts).To(HaveLen(3))
	var header struct {
		Alg string `json:"alg"`
	}
	decodeSegment(parts[0], &header)
	Expect(header.Alg).To(Equal("RS256"))
	sig, err := base64.RawURLEncoding.DecodeString(parts[2])
	Expect(err).NotTo(HaveOccurred())
	sum := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	Expect(rsa.VerifyPKCS1v15(pub, crypto.SHA256, sum[:], sig)).To(Succeed(), "the JWT is not signed with the App key")
	var c appClaims
	decodeSegment(parts[1], &c)
	if n, isNumber := c.Iss.(float64); isNumber {
		c.Iss = strconv.FormatFloat(n, 'f', -1, 64)
	}
	return c
}

func decodeSegment(seg string, v any) {
	GinkgoHelper()
	raw, err := base64.RawURLEncoding.DecodeString(seg)
	Expect(err).NotTo(HaveOccurred())
	Expect(json.Unmarshal(raw, v)).To(Succeed())
}

// encryptRegistryToken stores a registry token as the core does when a
// Developer saves a registry entry.
func encryptRegistryToken(ctx context.Context, k *keyringUnderTest, key *keyringv1.StoredKey, organisationID, entry string, token []byte) []byte {
	GinkgoHelper()
	res, err := k.client.Encrypt(ctx, &keyringv1.EncryptRequest{
		Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL,
		Context:        entry,
		Plaintext:      token,
		OrganisationId: organisationID,
		Key:            key.GetKey(),
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetCiphertext()
}

// newJobKey creates the throwaway key pair that a worker creates for one job,
// with the KEM of keyring spec §6.5.
func newJobKey() hpke.PrivateKey {
	GinkgoHelper()
	key, err := hpke.MLKEM768X25519().GenerateKey()
	Expect(err).NotTo(HaveOccurred())
	return key
}

// openSeal opens a seal as a worker does, with the suite of keyring spec §6.5.
func openSeal(job hpke.PrivateKey, info, sealed []byte) ([]byte, error) {
	return hpke.Open(job, hpke.HKDFSHA256(), hpke.AES256GCM(), info, sealed)
}
