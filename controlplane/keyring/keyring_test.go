package keyring_test

import (
	"context"
	"crypto/mldsa"
	"encoding/base32"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"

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

	ada   = "acc_01ma1pa7x0fb7vv94ka4ch20g4" // the context of the secret of ada.lovelace@example.com
	grace = "acc_01ma1pc3t0f57t6bmza7qea9zb" // the context of the secret of grace.hopper@example.com
)

var (
	accessToken  = []byte("access token of ada.lovelace@example.com")
	passwordHash = []byte("argon2id hash of a password")
	// authenticatorSecret is the secret that ada.lovelace@example.com shares
	// with her authenticator app, the seed of RFC 6238.
	authenticatorSecret = []byte("12345678901234567890")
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

	It("adds the missing keys to the file of the version before, keeps its pepper, and warns that the backup is out of date", func(ctx SpecContext) {
		keys, stop := startKeyring(ctx, file)
		before := pepper(ctx, keys)
		stop()
		keepOnlyThePepper(file)

		keys, log := startKeyringWithLog(ctx, file)

		after := pepper(ctx, keys)
		Expect(after.GetMac()).To(Equal(before.GetMac()))
		Expect(after.GetKeyId()).To(Equal(before.GetKeyId()))
		sealed := encrypt(ctx, keys, ada, authenticatorSecret)
		Expect(decrypt(ctx, keys, ada, sealed)).To(Equal(authenticatorSecret))

		added := map[string]string{} // purpose to key ID
		for _, k := range keysIn(file) {
			if k.Purpose != "pepper" {
				added[k.Purpose] = k.ID
			}
		}
		Expect(added).To(HaveLen(3))
		Expect(added).To(And(HaveKey("login-address"), HaveKey("recovery-code"), HaveKey("authenticator")))
		Expect(modeOf(file)).To(Equal(fs.FileMode(0o600)))
		lines := strings.Split(string(log.Contents()), "\n")
		for purpose, id := range added {
			Expect(lines).To(ContainElement(And(
				ContainSubstring("level=WARN"),
				ContainSubstring(`msg="keyring key created"`),
				ContainSubstring("key_id="+id),
			)), "the warning for the new %s key", purpose)
		}
	})

	It("decrypts the authenticator secret of one account for no other account", func(ctx SpecContext) {
		keys, _ := startKeyring(ctx, file)
		sealed := encrypt(ctx, keys, ada, authenticatorSecret)

		opened, err := keys.Decrypt(ctx, &keyringv1.DecryptRequest{
			Purpose:    keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
			KeyId:      sealed.GetKeyId(),
			Context:    grace,
			Ciphertext: sealed.GetCiphertext(),
		})

		expectInvalidRequest(err)
		Expect(opened.GetPlaintext()).To(BeEmpty())
	})

	It("keeps an authenticator secret readable across a restart", func(ctx SpecContext) {
		keys, stop := startKeyring(ctx, file)
		sealed := encrypt(ctx, keys, ada, authenticatorSecret)
		stop()

		keys, _ = startKeyring(ctx, file)

		Expect(decrypt(ctx, keys, ada, sealed)).To(Equal(authenticatorSecret))
	})

	It("writes no key and no authenticator secret into the log", func(ctx SpecContext) {
		keys, log := startKeyringWithLog(ctx, file)

		signToken(ctx, keys, installation)
		signToken(ctx, keys, northwind)
		pepper(ctx, keys)
		sealed := encrypt(ctx, keys, ada, authenticatorSecret)
		decrypt(ctx, keys, ada, sealed)

		lines := string(log.Contents())
		Expect(lines).To(ContainSubstring("keyring file created"), "the test reads the log of the keyring")
		secrets := secretsIn(file)
		Expect(secrets).NotTo(BeEmpty())
		for _, secret := range append(secrets, formsOf(authenticatorSecret)...) {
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

// startKeyringWithLog runs a keyring on the file and returns its log, at
// every level.
func startKeyringWithLog(ctx context.Context, file string) (keyringv1connect.KeyringServiceClient, *gbytes.Buffer) {
	GinkgoHelper()
	log := gbytes.NewBuffer()
	fake := runtimetest.NewCore(GinkgoTB())
	env := fake.RequestPathEnv("keyring")
	env.Logger = slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	svc, err := keyring.New(ctx, env, keyring.Config{File: file})
	Expect(err).NotTo(HaveOccurred())
	fake.Start(svc)
	return keyringv1connect.NewKeyringServiceClient(fake.Dial("keyring")), log
}

// keepOnlyThePepper turns the key file into one that the version before
// wrote: it knew no purpose but the pepper, and signed nothing yet.
func keepOnlyThePepper(file string) {
	GinkgoHelper()
	var stored map[string]json.RawMessage
	Expect(json.Unmarshal(contentOf(file), &stored)).To(Succeed())
	var keys []map[string]any
	Expect(json.Unmarshal(stored["keys"], &keys)).To(Succeed())
	var kept []map[string]any
	for _, k := range keys {
		if k["purpose"] == "pepper" {
			kept = append(kept, k)
		}
	}
	Expect(kept).To(HaveLen(1))
	raw, err := json.Marshal(kept)
	Expect(err).NotTo(HaveOccurred())
	stored["keys"] = raw
	content, err := json.Marshal(stored)
	Expect(err).NotTo(HaveOccurred())
	Expect(os.WriteFile(file, content, 0o600)).To(Succeed())
}

func encrypt(ctx context.Context, keys keyringv1connect.KeyringServiceClient, account string, plaintext []byte) *keyringv1.EncryptResponse {
	GinkgoHelper()
	sealed, err := keys.Encrypt(ctx, &keyringv1.EncryptRequest{
		Purpose:   keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
		Context:   account,
		Plaintext: plaintext,
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(sealed.GetCiphertext()).NotTo(ContainSubstring(string(plaintext)))
	return sealed
}

func decrypt(ctx context.Context, keys keyringv1connect.KeyringServiceClient, account string, sealed *keyringv1.EncryptResponse) []byte {
	GinkgoHelper()
	opened, err := keys.Decrypt(ctx, &keyringv1.DecryptRequest{
		Purpose:    keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
		KeyId:      sealed.GetKeyId(),
		Context:    account,
		Ciphertext: sealed.GetCiphertext(),
	})
	Expect(err).NotTo(HaveOccurred())
	return opened.GetPlaintext()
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

type storedKey struct {
	ID      string `json:"id"`
	Purpose string `json:"purpose"`
	Secret  string `json:"secret"`
}

func keysIn(file string) []storedKey {
	GinkgoHelper()
	var stored struct {
		Keys []storedKey `json:"keys"`
	}
	Expect(json.Unmarshal(contentOf(file), &stored)).To(Succeed())
	return stored.Keys
}

// secretsIn returns each secret of the key file in the forms a log or an
// error could show.
func secretsIn(file string) []string {
	GinkgoHelper()
	var forms []string
	for _, k := range keysIn(file) {
		raw, err := base64.StdEncoding.DecodeString(k.Secret)
		Expect(err).NotTo(HaveOccurred())
		Expect(raw).To(HaveLen(32))
		forms = append(forms, k.Secret)
		forms = append(forms, formsOf(raw)...)
	}
	return forms
}

// formsOf returns the forms in which a log could show raw bytes. base32 is
// the form in which a person types an authenticator key.
func formsOf(raw []byte) []string {
	return []string{
		string(raw),
		base64.StdEncoding.EncodeToString(raw),
		base64.RawURLEncoding.EncodeToString(raw),
		base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw),
		hex.EncodeToString(raw),
		fmt.Sprintf("%d", raw),
	}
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
