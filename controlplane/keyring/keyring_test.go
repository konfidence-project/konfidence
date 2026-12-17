package keyring_test

import (
	"context"
	"crypto/mldsa"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gbytes"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/keyring"
	"konfidence.cloud/internal/runtime"
	"konfidence.cloud/internal/runtime/runtimetest"
)

const (
	accessTokenType = "application/vnd.konfidence.access-token.v1+protobuf"
	statementType   = "application/vnd.konfidence.statement.v1+protobuf"

	installation = "" // the scope of a key that no organisation owns
	northwind    = "org_01ma1njnr0fb7vv94ka4ch20g4"
	contoso      = "org_01ma1nmgb0f57t6bmza7qea9zb"
)

var (
	accessToken  = []byte("access token of ada.lovelace@example.com")
	passwordHash = []byte("argon2id hash of a password")
)

var _ = Describe("Keeping the keys of an installation", func() {
	var file string

	BeforeEach(func() {
		// No test may reach the home folder of the person who runs it.
		GinkgoT().Setenv("HOME", GinkgoT().TempDir())
		GinkgoT().Setenv("XDG_CONFIG_HOME", GinkgoT().TempDir())
		file = filepath.Join(GinkgoT().TempDir(), "konfidence", "keyring.json")
	})

	It("creates the keys at the first start, in a file that only its owner can read", func(ctx SpecContext) {
		keys, _ := startKeyring(ctx, file)

		signed := signToken(ctx, keys, installation)

		Expect(modeOf(file)).To(Equal(fs.FileMode(0o600)))
		Expect(verify(publicKey(ctx, keys, installation, signed.GetKeyId()), signed)).To(Succeed())
	})

	It("puts the key file into the configuration folder when the operator names no other place", func(ctx SpecContext) {
		configHome := GinkgoT().TempDir()
		GinkgoT().Setenv("XDG_CONFIG_HOME", configHome)

		startKeyring(ctx, "")

		Expect(filepath.Join(configHome, "konfidence", "keyring.json")).To(BeARegularFile())
	})

	It("keeps the keys across a restart, so old signatures and stored passwords stay valid", func(ctx SpecContext) {
		keys, stop := startKeyring(ctx, file)
		signed := signToken(ctx, keys, northwind)
		before := pepper(ctx, keys)
		stop()

		keys, _ = startKeyring(ctx, file)

		Expect(verify(publicKey(ctx, keys, northwind, signed.GetKeyId()), signed)).To(Succeed())
		after := pepper(ctx, keys)
		Expect(after.GetMac()).To(Equal(before.GetMac()))
		Expect(after.GetKeyId()).To(Equal(before.GetKeyId()))
	})

	It("signs for each organisation with its own key, so no organisation passes as another one", func(ctx SpecContext) {
		keys, _ := startKeyring(ctx, file)

		ofNorthwind := signToken(ctx, keys, northwind)
		ofContoso := signToken(ctx, keys, contoso)

		northwindKey := publicKey(ctx, keys, northwind, ofNorthwind.GetKeyId())
		contosoKey := publicKey(ctx, keys, contoso, ofContoso.GetKeyId())
		Expect(verify(northwindKey, ofNorthwind)).To(Succeed())
		Expect(verify(contosoKey, ofContoso)).To(Succeed())
		Expect(verify(contosoKey, ofNorthwind)).NotTo(Succeed())
		Expect(verify(northwindKey, ofContoso)).NotTo(Succeed())
	})

	DescribeTable("refuses to start with a doubtful key file, names it, and leaves it as it is",
		func(ctx SpecContext, spoil func(file string)) {
			_, stop := startKeyring(ctx, file)
			stop()
			secrets := secretsIn(file)
			spoil(file)
			content, mode := contentOf(file), modeOf(file)

			_, err := newKeyring(ctx, runtimetest.NewCore(GinkgoTB()), file)

			Expect(err).To(MatchError(ContainSubstring(file)))
			for _, secret := range secrets {
				Expect(err.Error()).NotTo(ContainSubstring(secret))
			}
			Expect(contentOf(file)).To(Equal(content))
			Expect(modeOf(file)).To(Equal(mode))
		},
		Entry("when its content is broken", func(file string) {
			content := contentOf(file)
			Expect(os.WriteFile(file, content[:len(content)-3], 0o600)).To(Succeed())
		}),
		Entry("when others can read it", func(file string) {
			Expect(os.Chmod(file, 0o644)).To(Succeed())
		}),
	)

	It("refuses a second keyring on the same key file, and the first one still signs", func(ctx SpecContext) {
		first, _ := startKeyring(ctx, file)

		_, err := newKeyring(ctx, runtimetest.NewCore(GinkgoTB()), file)

		Expect(err).To(MatchError(ContainSubstring(file)))
		signed := signToken(ctx, first, northwind)
		Expect(verify(publicKey(ctx, first, northwind, signed.GetKeyId()), signed)).To(Succeed())
	})

	It("signs nothing with a key that it cannot store", func(ctx SpecContext) {
		keys, stop := startKeyring(ctx, file)
		folder := filepath.Dir(file)
		Expect(os.Chmod(folder, 0o500)).To(Succeed())
		DeferCleanup(os.Chmod, folder, fs.FileMode(0o700))

		for _, attempt := range []string{"the first call", "a retry"} {
			signed, err := keys.Sign(ctx, tokenRequest(northwind))

			Expect(connect.CodeOf(err)).To(Equal(connect.CodeInternal), attempt)
			Expect(signed.GetSignature()).To(BeEmpty(), attempt)
		}

		stop()
		Expect(os.Chmod(folder, 0o700)).To(Succeed())
		keys, _ = startKeyring(ctx, file)
		Expect(publicKeys(ctx, keys, northwind)).To(BeEmpty())
	})

	It("leaves no key file behind when the first start cannot store it safely, so the next start asks for a backup", func(ctx SpecContext) {
		folder := filepath.Dir(file)
		Expect(os.MkdirAll(folder, 0o700)).To(Succeed())
		Expect(os.Chmod(folder, 0o300)).To(Succeed())
		DeferCleanup(os.Chmod, folder, fs.FileMode(0o700))

		_, err := newKeyring(ctx, runtimetest.NewCore(GinkgoTB()), file)

		Expect(err).To(MatchError(ContainSubstring(file)))
		Expect(file).NotTo(BeAnExistingFile())
	})

	It("leaves no key file behind when the first start cannot store it safely, so the next start asks for a backup", func(ctx SpecContext) {
		folder := filepath.Dir(file)
		Expect(os.MkdirAll(folder, 0o700)).To(Succeed())
		Expect(os.Chmod(folder, 0o300)).To(Succeed())
		DeferCleanup(os.Chmod, folder, fs.FileMode(0o700))

		_, err := newKeyring(ctx, runtimetest.NewCore(GinkgoTB()), file)

		Expect(err).To(MatchError(ContainSubstring(file)))
		Expect(file).NotTo(BeAnExistingFile())
	})

	It("refuses to sign a statement with a token key", func(ctx SpecContext) {
		keys, _ := startKeyring(ctx, file)

		signed, err := keys.Sign(ctx, &keyringv1.SignRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN,
			OrganisationId: northwind,
			PayloadType:    statementType,
			Payload:        []byte("statement about checkout-api 1.4.2"),
		})

		expectInvalidRequest(err)
		Expect(signed.GetSignature()).To(BeEmpty())
	})

	It("signs tokens and statements of one organisation with two keys, so a token never passes as a statement", func(ctx SpecContext) {
		keys, _ := startKeyring(ctx, file)

		token := signToken(ctx, keys, northwind)
		statement, err := keys.Sign(ctx, &keyringv1.SignRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT,
			OrganisationId: northwind,
			PayloadType:    statementType,
			Payload:        []byte("statement about checkout-api 1.4.2"),
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(statement.GetSignature()).NotTo(BeEmpty())
		Expect(statement.GetKeyId()).NotTo(Equal(token.GetKeyId()))
		for _, k := range publicKeys(ctx, keys, northwind) {
			Expect(k.GetKeyId()).NotTo(Equal(statement.GetKeyId()), "a verifier of tokens finds the key of statements")
		}
	})

	It("writes no key into the log", func(ctx SpecContext) {
		log := gbytes.NewBuffer()
		fake := runtimetest.NewCore(GinkgoTB())
		env := fake.RequestPathEnv("keyring")
		env.Logger = slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
		svc, err := keyring.New(ctx, env, keyring.Config{File: file})
		Expect(err).NotTo(HaveOccurred())
		fake.Start(svc)
		keys := keyringv1connect.NewKeyringServiceClient(fake.Dial("keyring"))

		signToken(ctx, keys, installation)
		signToken(ctx, keys, northwind)
		pepper(ctx, keys)

		lines := string(log.Contents())
		Expect(lines).To(ContainSubstring("keyring file created"), "the test reads the log of the keyring")
		secrets := secretsIn(file)
		Expect(secrets).NotTo(BeEmpty())
		for _, secret := range secrets {
			Expect(lines).NotTo(ContainSubstring(secret))
		}
	})
})

// newKeyring opens the key file as the start of a process does.
func newKeyring(ctx context.Context, fake *runtimetest.Core, file string) (runtime.Service, error) {
	return keyring.New(ctx, fake.RequestPathEnv("keyring"), keyring.Config{File: file})
}

// startKeyring runs a keyring on the file until the test ends or stop runs.
func startKeyring(ctx context.Context, file string) (keys keyringv1connect.KeyringServiceClient, stop func()) {
	GinkgoHelper()
	fake := runtimetest.NewCore(GinkgoTB())
	svc, err := newKeyring(ctx, fake, file)
	Expect(err).NotTo(HaveOccurred())
	stop = fake.Start(svc)
	return keyringv1connect.NewKeyringServiceClient(fake.Dial("keyring")), stop
}

func tokenRequest(organisationID string) *keyringv1.SignRequest {
	return &keyringv1.SignRequest{
		Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN,
		OrganisationId: organisationID,
		PayloadType:    accessTokenType,
		Payload:        accessToken,
	}
}

func signToken(ctx context.Context, keys keyringv1connect.KeyringServiceClient, organisationID string) *keyringv1.SignResponse {
	GinkgoHelper()
	signed, err := keys.Sign(ctx, tokenRequest(organisationID))
	Expect(err).NotTo(HaveOccurred())
	return signed
}

func pepper(ctx context.Context, keys keyringv1connect.KeyringServiceClient) *keyringv1.HmacResponse {
	GinkgoHelper()
	res, err := keys.Hmac(ctx, &keyringv1.HmacRequest{
		Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER,
		Data:    passwordHash,
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(res.GetMac()).To(HaveLen(32))
	return res
}

func publicKeys(ctx context.Context, keys keyringv1connect.KeyringServiceClient, organisationID string) []*keyringv1.PublicKey {
	GinkgoHelper()
	res, err := keys.PublicKeys(ctx, &keyringv1.PublicKeysRequest{
		Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN,
		OrganisationId: organisationID,
	})
	Expect(err).NotTo(HaveOccurred())
	return res.GetKeys()
}

// publicKey finds the key that a signature names, as a verifier does.
func publicKey(ctx context.Context, keys keyringv1connect.KeyringServiceClient, organisationID, keyID string) *mldsa.PublicKey {
	GinkgoHelper()
	for _, k := range publicKeys(ctx, keys, organisationID) {
		if k.GetKeyId() != keyID {
			continue
		}
		key, err := mldsa.NewPublicKey(mldsa.MLDSA65(), k.GetKey())
		Expect(err).NotTo(HaveOccurred())
		return key
	}
	Fail(fmt.Sprintf("the public keys of %q do not hold the key %q", organisationID, keyID))
	return nil
}

// verify checks a signature of accessToken over the pre-authentication
// encoding of DSSE, as a verifier outside Konfidence does.
func verify(key *mldsa.PublicKey, signed *keyringv1.SignResponse) error {
	encoded := fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(accessTokenType), accessTokenType, len(accessToken), accessToken)
	return mldsa.Verify(key, encoded, signed.GetSignature(), nil)
}

// secretsIn returns each secret of the key file in the forms a log or an
// error could show.
func secretsIn(file string) []string {
	GinkgoHelper()
	var stored struct {
		Keys []struct {
			Secret string `json:"secret"`
		} `json:"keys"`
	}
	Expect(json.Unmarshal(contentOf(file), &stored)).To(Succeed())
	var forms []string
	for _, k := range stored.Keys {
		raw, err := base64.StdEncoding.DecodeString(k.Secret)
		Expect(err).NotTo(HaveOccurred())
		Expect(raw).To(HaveLen(32))
		forms = append(forms, k.Secret, base64.RawURLEncoding.EncodeToString(raw), hex.EncodeToString(raw), fmt.Sprintf("%d", raw))
	}
	return forms
}

func contentOf(file string) []byte {
	GinkgoHelper()
	content, err := os.ReadFile(file)
	Expect(err).NotTo(HaveOccurred())
	return content
}

func modeOf(file string) fs.FileMode {
	GinkgoHelper()
	info, err := os.Stat(file)
	Expect(err).NotTo(HaveOccurred())
	return info.Mode().Perm()
}

func expectInvalidRequest(err error) {
	GinkgoHelper()
	var connectErr *connect.Error
	Expect(errors.As(err, &connectErr)).To(BeTrue(), "not a Connect error: %v", err)
	Expect(connectErr.Code()).To(Equal(connect.CodeInvalidArgument))

	var reasons []string
	for _, d := range connectErr.Details() {
		msg, err := connectproto.UnmarshalErrorDetail(d)
		Expect(err).NotTo(HaveOccurred())
		if info, ok := msg.(*errdetails.ErrorInfo); ok {
			reasons = append(reasons, info.GetReason())
		}
	}
	Expect(reasons).To(ConsistOf("INVALID_REQUEST"))
}
