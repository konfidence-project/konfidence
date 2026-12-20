package keyring_test

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base32"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"
	"github.com/onsi/gomega/gbytes"
	"github.com/onsi/gomega/types"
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

	// The context of a webhook secret is the ID of its endpoint (notifier spec).
	northwindEndpoint = "end_01ma1rb9w0fb7vv94ka4ch20g4"
	contosoEndpoint   = "end_01ma1rd2k0f57t6bmza7qea9zb"

	// The context of a Git secret is the ID of its credential (repository spec).
	northwindCredential = "crd_01ma1rg5t0fb7vv94ka4ch20g4"

	gitSecretLimit = 8 * 1024 // the largest Git secret in bytes (keyring spec §6)
)

var (
	accessToken  = []byte("access token of ada.lovelace@example.com")
	statement    = []byte("statement: checkout-api went from 1.4.1 to 1.4.2 in production")
	passwordHash = []byte("argon2id hash of a password")
	recoveryCode = []byte("7kq2-m9xd-4hpt")
	// authenticatorSecret is the secret that ada.lovelace@example.com shares
	// with her authenticator app, the seed of RFC 6238.
	authenticatorSecret = []byte("12345678901234567890")
	// webhookSecret is the secret of the endpoint of northwind that receives
	// release events.
	webhookSecret = []byte("whsec_northwind_release_events_2026")
	// gitToken is the access token that northwind stores for its repository.
	gitToken     = []byte("github_pat_northwind_checkout_api_2026")
	releaseEvent = []byte(`{"type":"release.created","release":"checkout-api 1.4.2"}`)

	// installationPurposes are the keys of the installation that the core
	// creates at the first start (keyring spec §4).
	installationPurposes = []keyringv1.KeyPurpose{
		keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER,
		keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS,
		keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE,
		keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
	}
)

var _ = Describe("Keeping the keys of an installation", func() {
	var (
		dir     string
		kekFile string
		keyFile string // the key file of version 0.2.0; missing unless a test writes it
	)

	BeforeEach(func() {
		// No test may reach the home folder of the person who runs it.
		GinkgoT().Setenv("HOME", GinkgoT().TempDir())
		GinkgoT().Setenv("XDG_CONFIG_HOME", GinkgoT().TempDir())
		dir = GinkgoT().TempDir()
		kekFile = filepath.Join(dir, "konfidence", "keyring.kek")
		keyFile = filepath.Join(dir, "konfidence", "keyring.json")
	})

	It("creates the KEK at the first start in a file that only its owner can read, warns the operator to back it up, and signs with the new keys", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))

		db := firstStart(ctx, k)

		Expect(modeOf(kekFile)).To(Equal(fs.FileMode(0o600)))
		Expect(logLines(k.log)).To(ContainElement(And(
			ContainSubstring("level=WARN"),
			ContainSubstring(`msg="keyring kek created"`),
			ContainSubstring("path="+kekFile),
			ContainSubstring("kek_id="+kekIDOf(kekFile)),
		)))
		token := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, installation)
		signed := signToken(ctx, k, token, installation)
		Expect(verifyToken(publicKeyOf(token), signed)).To(Succeed())
	})

	It("puts the KEK into the configuration folder when the operator names no other place", func(ctx SpecContext) {
		configHome := GinkgoT().TempDir()
		GinkgoT().Setenv("XDG_CONFIG_HOME", configHome)
		k := startKeyring(ctx, configOf("", ""))

		firstStart(ctx, k)

		Expect(filepath.Join(configHome, "konfidence", "keyring.kek")).To(BeARegularFile())
	})

	It("keeps the keys across a restart, so old signatures and stored passwords stay valid", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		token := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, northwind)
		before := pepper(ctx, k, db)
		k.stop()

		k = startKeyring(ctx, configOf(kekFile, keyFile))
		unlockStored(ctx, k, db)

		Expect(verifyToken(publicKeyOf(token), signToken(ctx, k, token, northwind))).To(Succeed())
		after := pepper(ctx, k, db)
		Expect(after.GetMac()).To(Equal(before.GetMac()))
		Expect(after.GetKeyId()).To(Equal(before.GetKeyId()))
	})

	It("lets two keyrings on one KEK sign with a key that only one of them created, so two core replicas serve the same tokens", func(ctx SpecContext) {
		first := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, first)
		second := startKeyring(ctx, configOf(kekFile, keyFile))
		unlockStored(ctx, second, db)

		token := db.keyOf(ctx, first, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, northwind)

		Expect(verifyToken(publicKeyOf(token), signToken(ctx, second, token, northwind))).To(Succeed())
	})

	It("signs for each organisation with its own key, so no organisation passes as another one", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		northwindKey := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, northwind)
		contosoKey := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, contoso)

		ofNorthwind := signToken(ctx, k, northwindKey, northwind)
		ofContoso := signToken(ctx, k, contosoKey, contoso)

		Expect(verifyToken(publicKeyOf(northwindKey), ofNorthwind)).To(Succeed())
		Expect(verifyToken(publicKeyOf(contosoKey), ofContoso)).To(Succeed())
		Expect(verifyToken(publicKeyOf(contosoKey), ofNorthwind)).NotTo(Succeed())
		Expect(verifyToken(publicKeyOf(northwindKey), ofContoso)).NotTo(Succeed())
	})

	It("signs nothing for an organisation with the key of another organisation, so the core cannot move a key", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		northwindKey := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, northwind)

		signed, err := k.client.Sign(ctx, &keyringv1.SignRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN,
			OrganisationId: contoso,
			PayloadType:    accessTokenType,
			Payload:        accessToken,
			Key:            northwindKey.GetKey(),
			PublicKey:      northwindKey.GetPublicKey(),
		})

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(signed.GetSignature()).To(BeEmpty())
	})

	DescribeTable("refuses to sign a statement with a token key, so a token never passes as a statement",
		func(ctx SpecContext, purpose keyringv1.KeyPurpose, refusal connect.Code) {
			k := startKeyring(ctx, configOf(kekFile, keyFile))
			db := firstStart(ctx, k)
			token := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, northwind)

			signed, err := k.client.Sign(ctx, &keyringv1.SignRequest{
				Purpose:        purpose,
				OrganisationId: northwind,
				PayloadType:    statementType,
				Payload:        statement,
				Key:            token.GetKey(),
				PublicKey:      token.GetPublicKey(),
			})

			Expect(connect.CodeOf(err)).To(Equal(refusal))
			Expect(signed.GetSignature()).To(BeEmpty())
		},
		Entry("when the request names the key a token key", keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, connect.CodeInvalidArgument),
		Entry("when the request names the key a statement key", keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT, connect.CodeFailedPrecondition),
	)

	It("refuses the keys of a database whose KEK it does not hold, and names both KEKs, so the operator finds the right backup", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		token := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, northwind)
		k.stop()
		otherKEK := filepath.Join(GinkgoT().TempDir(), "keyring.kek")
		writeKEK(otherKEK)

		// The other keyring opens its own KEK and signs with its own keys, so
		// only the KEK of the stored keys can make its signature fail.
		k = startKeyring(ctx, configOf(otherKEK, keyFile))
		own := firstStart(ctx, k)
		signToken(ctx, k, own.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, northwind), northwind)

		_, err := k.client.Unlock(ctx, &keyringv1.UnlockRequest{Keys: db.keys, AccountsExist: true})

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(err).To(MatchError(ContainSubstring(kekIDOf(kekFile))))
		Expect(err).To(MatchError(ContainSubstring(kekIDOf(otherKEK))))
		Expect(err).To(MatchError(namesOneOf(db.keyIDs())))
		signed, err := k.client.Sign(ctx, tokenRequest(token, northwind))
		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(signed.GetSignature()).To(BeEmpty())
	})

	It("refuses the stored keys when its KEK is missing, names the missing file, and creates no KEK that would never open them", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		k.stop()
		missingKEK := filepath.Join(GinkgoT().TempDir(), "konfidence", "keyring.kek")

		k = startKeyring(ctx, configOf(missingKEK, keyFile))
		_, err := k.client.Unlock(ctx, &keyringv1.UnlockRequest{Keys: db.keys, AccountsExist: true})

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(err).To(MatchError(ContainSubstring(missingKEK)))
		Expect(missingKEK).NotTo(BeAnExistingFile())
	})

	It("signs nothing with a key whose stored public key someone replaced, so a forged public key shows at once", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		northwindKey := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, northwind)
		contosoKey := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, contoso)

		forged := tokenRequest(northwindKey, northwind)
		forged.PublicKey = contosoKey.GetPublicKey()
		signed, err := k.client.Sign(ctx, forged)

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(signed.GetSignature()).To(BeEmpty())

		replaced := make([]*keyringv1.StoredKey, 0, len(db.keys))
		for _, key := range db.keys {
			if key == northwindKey {
				key = withPublicKey(key, contosoKey.GetPublicKey())
			}
			replaced = append(replaced, key)
		}
		_, err = k.client.Unlock(ctx, &keyringv1.UnlockRequest{Keys: replaced, AccountsExist: true})

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
	})

	It("starts and signs with a set KEK file when the process has no home folder, as in a container", func(ctx SpecContext) {
		withoutEnv("HOME")
		withoutEnv("XDG_CONFIG_HOME")
		k := startKeyring(ctx, configOf(kekFile, ""))

		db := firstStart(ctx, k)

		token := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, installation)
		Expect(verifyToken(publicKeyOf(token), signToken(ctx, k, token, installation))).To(Succeed())
	})

	DescribeTable("refuses to start with a doubtful KEK file, names it, and leaves it as it is",
		func(ctx SpecContext, spoil func(file string)) {
			k := startKeyring(ctx, configOf(kekFile, keyFile))
			firstStart(ctx, k)
			k.stop()
			kek := formsOfKEK(kekFile)
			spoil(kekFile)
			content, mode := contentOf(kekFile), modeOf(kekFile)

			_, err := newKeyring(ctx, runtimetest.NewCore(GinkgoTB()), configOf(kekFile, keyFile))

			Expect(err).To(MatchError(ContainSubstring(kekFile)))
			for _, form := range kek {
				Expect(err.Error()).NotTo(ContainSubstring(form))
			}
			Expect(contentOf(kekFile)).To(Equal(content))
			Expect(modeOf(kekFile)).To(Equal(mode))
		},
		Entry("when its content is broken", func(file string) {
			content := strings.TrimSpace(string(contentOf(file)))
			Expect(os.WriteFile(file, []byte(content[:len(content)-3]+"\n"), 0o600)).To(Succeed())
		}),
		Entry("when others can read it", func(file string) {
			Expect(os.Chmod(file, 0o644)).To(Succeed())
		}),
	)

	It("imports every key of an installation of version 0.2.0, so its tokens, passwords, and authenticators stay valid", func(ctx SpecContext) {
		legacy := legacyKeys()
		writeKeyFile(keyFile, legacy)
		content, mode := contentOf(keyFile), modeOf(keyFile)
		k := startKeyring(ctx, configOf(kekFile, keyFile))

		res, err := k.client.Unlock(ctx, &keyringv1.UnlockRequest{AccountsExist: true})

		Expect(err).NotTo(HaveOccurred())
		Expect(identitiesOf(res.GetImported())).To(ConsistOf(identitiesOfLegacy(legacy)))
		db := &database{keys: res.GetImported()}

		pepperKey := legacyOf(legacy, "pepper", installation)
		peppered := hmacWith(ctx, k, db, keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER, passwordHash)
		Expect(peppered.GetMac()).To(Equal(macOf(pepperKey.secret, passwordHash)))
		Expect(peppered.GetKeyId()).To(Equal(pepperKey.id))

		recoveryKey := legacyOf(legacy, "recovery-code", installation)
		hashed := hmacWith(ctx, k, db, keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE, recoveryCode)
		Expect(hashed.GetMac()).To(Equal(macOf(recoveryKey.secret, recoveryCode)))
		Expect(hashed.GetKeyId()).To(Equal(recoveryKey.id))

		tokenKey := legacyOf(legacy, "token", northwind)
		signed := signToken(ctx, k, db.find(keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, northwind), northwind)
		Expect(signed.GetKeyId()).To(Equal(tokenKey.id))
		Expect(verifyToken(publicKeyOfSeed(tokenKey.secret), signed)).To(Succeed())

		authenticatorKey := legacyOf(legacy, "authenticator", installation)
		sealed := sealLocally(authenticatorKey.secret, ada, authenticatorSecret)
		opened, err := k.client.Decrypt(ctx, &keyringv1.DecryptRequest{
			Purpose:    keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
			KeyId:      authenticatorKey.id,
			Context:    ada,
			Ciphertext: sealed,
			Key:        db.find(keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR, installation).GetKey(),
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(opened.GetPlaintext()).To(Equal(authenticatorSecret))

		Expect(contentOf(keyFile)).To(Equal(content))
		Expect(modeOf(keyFile)).To(Equal(mode))
	})

	It("refuses to create a new pepper while accounts exist and the key file is missing, so no stored password ends", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))

		_, err := k.client.Unlock(ctx, &keyringv1.UnlockRequest{AccountsExist: true})

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(kekFile).NotTo(BeAnExistingFile())
	})

	It("refuses an upgrade from a key file without a pepper, names the file, and creates no KEK", func(ctx SpecContext) {
		var withoutPepper []legacyKey
		for _, key := range legacyKeys() {
			if key.purpose != "pepper" {
				withoutPepper = append(withoutPepper, key)
			}
		}
		writeKeyFile(keyFile, withoutPepper)
		k := startKeyring(ctx, configOf(kekFile, keyFile))

		_, err := k.client.Unlock(ctx, &keyringv1.UnlockRequest{AccountsExist: true})

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(err).To(MatchError(ContainSubstring(keyFile)))
		Expect(kekFile).NotTo(BeAnExistingFile())
	})

	It("refuses an upgrade from a key file with two peppers, names the file, and creates no KEK", func(ctx SpecContext) {
		legacy := legacyKeys()
		secondPepper := legacyKeys()[0]
		Expect(secondPepper.purpose).To(Equal("pepper"))
		writeKeyFile(keyFile, append(legacy, secondPepper))
		k := startKeyring(ctx, configOf(kekFile, keyFile))

		_, err := k.client.Unlock(ctx, &keyringv1.UnlockRequest{AccountsExist: true})

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(err).To(MatchError(ContainSubstring(keyFile)))
		Expect(kekFile).NotTo(BeAnExistingFile())
	})

	It("decrypts the authenticator secret of one account for no other account", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		key := db.find(keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR, installation)
		sealed := encryptAuthenticatorSecret(ctx, k, db, ada, authenticatorSecret)

		opened, err := k.client.Decrypt(ctx, &keyringv1.DecryptRequest{
			Purpose:    keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
			KeyId:      sealed.GetKeyId(),
			Context:    grace,
			Ciphertext: sealed.GetCiphertext(),
			Key:        key.GetKey(),
		})

		expectInvalidRequest(err)
		Expect(opened.GetPlaintext()).To(BeEmpty())
	})

	It("signs a webhook with the secret of its endpoint without showing the secret", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		key := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET, northwind)
		sealed := encryptWebhookSecret(ctx, k, key, northwind, northwindEndpoint, webhookSecret)

		res, err := k.client.HmacWithSecret(ctx, &keyringv1.HmacWithSecretRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET,
			OrganisationId: northwind,
			Key:            key.GetKey(),
			Context:        northwindEndpoint,
			Ciphertext:     sealed,
			Data:           releaseEvent,
		})

		Expect(err).NotTo(HaveOccurred())
		Expect(res.GetMac()).To(Equal(macOf(webhookSecret, releaseEvent)))
	})

	DescribeTable("checks the signature of a webhook, and answers only whether it matches",
		func(ctx SpecContext, signature func() []byte, matches bool) {
			k := startKeyring(ctx, configOf(kekFile, keyFile))
			db := firstStart(ctx, k)
			key := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET, northwind)
			sealed := encryptWebhookSecret(ctx, k, key, northwind, northwindEndpoint, webhookSecret)

			res, err := k.client.VerifyWithSecret(ctx, &keyringv1.VerifyWithSecretRequest{
				Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET,
				OrganisationId: northwind,
				Key:            key.GetKey(),
				Context:        northwindEndpoint,
				Ciphertext:     sealed,
				Data:           releaseEvent,
				ExpectedMac:    signature(),
			})

			Expect(err).NotTo(HaveOccurred())
			Expect(res.GetMatches()).To(Equal(matches))
		},
		Entry("when the signature is right", func() []byte { return macOf(webhookSecret, releaseEvent) }, true),
		Entry("when the signature is wrong", func() []byte { return macOf([]byte("whsec_guessed_by_an_attacker"), releaseEvent) }, false),
	)

	It("signs no webhook for one organisation with the webhook secret of another", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET, northwind)
		contosoKey := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET, contoso)
		sealed := encryptWebhookSecret(ctx, k, contosoKey, contoso, contosoEndpoint, webhookSecret)

		res, err := k.client.HmacWithSecret(ctx, &keyringv1.HmacWithSecretRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET,
			OrganisationId: northwind,
			Key:            contosoKey.GetKey(),
			Context:        contosoEndpoint,
			Ciphertext:     sealed,
			Data:           releaseEvent,
		})

		Expect(connect.CodeOf(err)).To(Equal(connect.CodeFailedPrecondition))
		Expect(res.GetMac()).To(BeEmpty())
	})

	It("encrypts a Git credential as large as a GitHub App key needs, up to 8 KiB, and refuses a larger one", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		key := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL, northwind)
		largest := gitHubAppKeyOf(gitSecretLimit)

		sealed, err := k.client.Encrypt(ctx, gitSecretRequest(key, largest))

		Expect(err).NotTo(HaveOccurred())
		Expect(sealed.GetCiphertext()).To(HaveLen(12+gitSecretLimit+16), "nonce, encrypted secret, and tag")
		Expect(sealed.GetCiphertext()).NotTo(ContainSubstring(string(largest[:64])))

		refused, err := k.client.Encrypt(ctx, gitSecretRequest(key, gitHubAppKeyOf(gitSecretLimit+1)))

		expectInvalidRequest(err)
		Expect(refused.GetCiphertext()).To(BeEmpty())
	})

	It("never gives back the secret of a Git credential, even to a caller with the right key", func(ctx SpecContext) {
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		db := firstStart(ctx, k)
		key := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL, northwind)
		sealed, err := k.client.Encrypt(ctx, gitSecretRequest(key, gitToken))
		Expect(err).NotTo(HaveOccurred())
		Expect(sealed.GetCiphertext()).NotTo(ContainSubstring(string(gitToken)))

		// Every value is the one of the encryption, so no mismatch hides a secret
		// that the keyring would give back.
		opened, err := k.client.Decrypt(ctx, &keyringv1.DecryptRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL,
			KeyId:          sealed.GetKeyId(),
			Context:        northwindCredential,
			Ciphertext:     sealed.GetCiphertext(),
			OrganisationId: northwind,
			Key:            key.GetKey(),
		})

		expectInvalidRequest(err)
		Expect(opened.GetPlaintext()).To(BeEmpty())
	})

	It("writes no KEK, no key, no wrapped key, no webhook secret, no authenticator secret, and no Git secret into the log", func(ctx SpecContext) {
		legacy := legacyKeys()
		writeKeyFile(keyFile, legacy)
		k := startKeyring(ctx, configOf(kekFile, keyFile))
		res, err := k.client.Unlock(ctx, &keyringv1.UnlockRequest{AccountsExist: true})
		Expect(err).NotTo(HaveOccurred())
		db := &database{keys: res.GetImported()}
		unlockStored(ctx, k, db)

		statementKey := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT, northwind)
		signed, err := k.client.Sign(ctx, &keyringv1.SignRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT,
			OrganisationId: northwind,
			PayloadType:    statementType,
			Payload:        statement,
			Key:            statementKey.GetKey(),
			PublicKey:      statementKey.GetPublicKey(),
		})
		Expect(err).NotTo(HaveOccurred())
		Expect(signed.GetSignature()).NotTo(BeEmpty())
		signToken(ctx, k, db.find(keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, northwind), northwind)
		pepper(ctx, k, db)
		webhookKey := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET, northwind)
		sealed := encryptWebhookSecret(ctx, k, webhookKey, northwind, northwindEndpoint, webhookSecret)
		_, err = k.client.HmacWithSecret(ctx, &keyringv1.HmacWithSecretRequest{
			Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET,
			OrganisationId: northwind,
			Key:            webhookKey.GetKey(),
			Context:        northwindEndpoint,
			Ciphertext:     sealed,
			Data:           releaseEvent,
		})
		Expect(err).NotTo(HaveOccurred())
		encryptAuthenticatorSecret(ctx, k, db, ada, authenticatorSecret)
		gitKey := db.keyOf(ctx, k, keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL, northwind)
		_, err = k.client.Encrypt(ctx, gitSecretRequest(gitKey, gitToken))
		Expect(err).NotTo(HaveOccurred())

		lines := string(k.log.Contents())
		Expect(lines).To(ContainSubstring("keyring kek created"), "the test reads the log of the keyring")
		forbidden := formsOfKEK(kekFile)
		for _, key := range legacy {
			forbidden = append(forbidden, formsOf(key.secret)...)
		}
		for _, key := range db.keys {
			forbidden = append(forbidden, formsOf(key.GetKey().GetWrapped())...)
			forbidden = append(forbidden, formsOf(unwrapLocally(kekFile, key))...)
		}
		forbidden = append(forbidden, formsOf(webhookSecret)...)
		forbidden = append(forbidden, formsOf(authenticatorSecret)...)
		forbidden = append(forbidden, formsOf(gitToken)...)
		for _, form := range forbidden {
			Expect(lines).NotTo(ContainSubstring(form))
		}
	})
})

// keyringUnderTest is one running keyring, as one core replica has it.
type keyringUnderTest struct {
	client keyringv1connect.KeyringServiceClient
	log    *gbytes.Buffer
	stop   func()
}

// configOf reads the section keyring from a configuration file, as an
// operator writes it.
func configOf(kekFile, keyFile string) keyring.Config {
	GinkgoHelper()
	path := filepath.Join(GinkgoT().TempDir(), "konfidence.yaml")
	content := fmt.Sprintf("keyring:\n  kek:\n    file: %q\n  file: %q\n", kekFile, keyFile)
	Expect(os.WriteFile(path, []byte(content), 0o600)).To(Succeed())
	cfg, err := runtime.LoadSection(path, "keyring", keyring.Config{})
	Expect(err).NotTo(HaveOccurred())
	return cfg
}

// newKeyring builds a keyring as the start of a process does.
func newKeyring(ctx context.Context, fake *runtimetest.Core, cfg keyring.Config) (runtime.Service, error) {
	return keyring.New(ctx, fake.RequestPathEnv("keyring"), cfg)
}

// startKeyring runs a keyring until the test ends or stop runs, and keeps
// its log at every level.
func startKeyring(ctx context.Context, cfg keyring.Config) *keyringUnderTest {
	GinkgoHelper()
	log := gbytes.NewBuffer()
	fake := runtimetest.NewCore(GinkgoTB())
	env := fake.RequestPathEnv("keyring")
	env.Logger = slog.New(slog.NewTextHandler(log, &slog.HandlerOptions{Level: slog.LevelDebug}))
	svc, err := keyring.New(ctx, env, cfg)
	Expect(err).NotTo(HaveOccurred())
	return &keyringUnderTest{
		client: keyringv1connect.NewKeyringServiceClient(fake.Dial("keyring")),
		log:    log,
		stop:   fake.Start(svc),
	}
}

// database plays the table keyring.key of the core: it keeps the wrapped keys
// that the keyring returns, and passes them back.
type database struct{ keys []*keyringv1.StoredKey }

func (d *database) find(purpose keyringv1.KeyPurpose, organisationID string) *keyringv1.StoredKey {
	for _, k := range d.keys {
		if k.GetPurpose() == purpose && k.GetOrganisationId() == organisationID {
			return k
		}
	}
	return nil
}

// keyOf returns the stored key of a purpose and a scope, and creates it as
// the core does for a scope without a key (keyring spec §7.2).
func (d *database) keyOf(ctx context.Context, k *keyringUnderTest, purpose keyringv1.KeyPurpose, organisationID string) *keyringv1.StoredKey {
	GinkgoHelper()
	if key := d.find(purpose, organisationID); key != nil {
		return key
	}
	res, err := k.client.CreateKey(ctx, &keyringv1.CreateKeyRequest{Purpose: purpose, OrganisationId: organisationID})
	Expect(err).NotTo(HaveOccurred())
	d.keys = append(d.keys, res.GetKey())
	return res.GetKey()
}

func (d *database) keyIDs() []string {
	ids := make([]string, 0, len(d.keys))
	for _, k := range d.keys {
		ids = append(ids, k.GetKey().GetKeyId())
	}
	return ids
}

// firstStart runs the start steps of the core on an empty database
// (keyring spec §7.1).
func firstStart(ctx context.Context, k *keyringUnderTest) *database {
	GinkgoHelper()
	res, err := k.client.Unlock(ctx, &keyringv1.UnlockRequest{})
	Expect(err).NotTo(HaveOccurred())
	db := &database{keys: res.GetImported()}
	for _, purpose := range installationPurposes {
		db.keyOf(ctx, k, purpose, installation)
	}
	unlockStored(ctx, k, db)
	return db
}

// unlockStored runs the last start step of the core: Unlock with every
// stored key.
func unlockStored(ctx context.Context, k *keyringUnderTest, db *database) {
	GinkgoHelper()
	_, err := k.client.Unlock(ctx, &keyringv1.UnlockRequest{Keys: db.keys, AccountsExist: true})
	Expect(err).NotTo(HaveOccurred())
}

func tokenRequest(key *keyringv1.StoredKey, organisationID string) *keyringv1.SignRequest {
	return &keyringv1.SignRequest{
		Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN,
		OrganisationId: organisationID,
		PayloadType:    accessTokenType,
		Payload:        accessToken,
		Key:            key.GetKey(),
		PublicKey:      key.GetPublicKey(),
	}
}

func signToken(ctx context.Context, k *keyringUnderTest, key *keyringv1.StoredKey, organisationID string) *keyringv1.SignResponse {
	GinkgoHelper()
	signed, err := k.client.Sign(ctx, tokenRequest(key, organisationID))
	Expect(err).NotTo(HaveOccurred())
	Expect(signed.GetKeyId()).To(Equal(key.GetKey().GetKeyId()))
	return signed
}

func hmacWith(ctx context.Context, k *keyringUnderTest, db *database, purpose keyringv1.KeyPurpose, data []byte) *keyringv1.HmacResponse {
	GinkgoHelper()
	res, err := k.client.Hmac(ctx, &keyringv1.HmacRequest{
		Purpose: purpose,
		Data:    data,
		Key:     db.find(purpose, installation).GetKey(),
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(res.GetMac()).To(HaveLen(32))
	return res
}

func pepper(ctx context.Context, k *keyringUnderTest, db *database) *keyringv1.HmacResponse {
	GinkgoHelper()
	return hmacWith(ctx, k, db, keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER, passwordHash)
}

func encryptAuthenticatorSecret(ctx context.Context, k *keyringUnderTest, db *database, account string, plaintext []byte) *keyringv1.EncryptResponse {
	GinkgoHelper()
	sealed, err := k.client.Encrypt(ctx, &keyringv1.EncryptRequest{
		Purpose:   keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
		Context:   account,
		Plaintext: plaintext,
		Key:       db.find(keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR, installation).GetKey(),
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(sealed.GetCiphertext()).NotTo(ContainSubstring(string(plaintext)))
	return sealed
}

func encryptWebhookSecret(ctx context.Context, k *keyringUnderTest, key *keyringv1.StoredKey, organisationID, endpoint string, secret []byte) []byte {
	GinkgoHelper()
	sealed, err := k.client.Encrypt(ctx, &keyringv1.EncryptRequest{
		Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET,
		Context:        endpoint,
		Plaintext:      secret,
		OrganisationId: organisationID,
		Key:            key.GetKey(),
	})
	Expect(err).NotTo(HaveOccurred())
	Expect(sealed.GetCiphertext()).NotTo(ContainSubstring(string(secret)))
	return sealed.GetCiphertext()
}

// gitSecretRequest asks for the encryption of the secret of
// northwindCredential.
func gitSecretRequest(key *keyringv1.StoredKey, secret []byte) *keyringv1.EncryptRequest {
	return &keyringv1.EncryptRequest{
		Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL,
		Context:        northwindCredential,
		Plaintext:      secret,
		OrganisationId: northwind,
		Key:            key.GetKey(),
	}
}

// gitHubAppKeyOf returns a stand-in for the PEM file of a GitHub App key with
// exactly size bytes. The keyring checks the size, never the shape.
func gitHubAppKeyOf(size int) []byte {
	const header, footer = "-----BEGIN RSA PRIVATE KEY-----\n", "\n-----END RSA PRIVATE KEY-----\n"
	return []byte(header + strings.Repeat("k", size-len(header)-len(footer)) + footer)
}

// publicKeyOf reads the public key that the core stores beside a signing key.
func publicKeyOf(key *keyringv1.StoredKey) *mldsa.PublicKey {
	GinkgoHelper()
	pk, err := mldsa.NewPublicKey(mldsa.MLDSA65(), key.GetPublicKey())
	Expect(err).NotTo(HaveOccurred())
	return pk
}

func publicKeyOfSeed(seed []byte) *mldsa.PublicKey {
	GinkgoHelper()
	sk, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	Expect(err).NotTo(HaveOccurred())
	return sk.PublicKey()
}

// verifyToken checks a signature of accessToken over the pre-authentication
// encoding of DSSE, as a verifier outside Konfidence does.
func verifyToken(key *mldsa.PublicKey, signed *keyringv1.SignResponse) error {
	encoded := fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(accessTokenType), accessTokenType, len(accessToken), accessToken)
	return mldsa.Verify(key, encoded, signed.GetSignature(), nil)
}

func macOf(key, data []byte) []byte {
	mac := hmac.New(sha256.New, key)
	mac.Write(data)
	return mac.Sum(nil)
}

// sealLocally encrypts as version 0.2.0 did: AES-256-GCM, the context as
// additional data, and the nonce before the ciphertext.
func sealLocally(key []byte, aad string, plaintext []byte) []byte {
	GinkgoHelper()
	block, err := aes.NewCipher(key)
	Expect(err).NotTo(HaveOccurred())
	aead, err := cipher.NewGCM(block)
	Expect(err).NotTo(HaveOccurred())
	nonce := make([]byte, aead.NonceSize())
	_, err = rand.Read(nonce)
	Expect(err).NotTo(HaveOccurred())
	return aead.Seal(nonce, nonce, plaintext, []byte(aad))
}

// unwrapLocally opens a wrapped key with the KEK of a file, as keyring spec
// §5.3 wraps it, so a test knows the raw key that must never show.
func unwrapLocally(kekFile string, key *keyringv1.StoredKey) []byte {
	GinkgoHelper()
	block, err := aes.NewCipher(kekOf(kekFile))
	Expect(err).NotTo(HaveOccurred())
	aead, err := cipher.NewGCM(block)
	Expect(err).NotTo(HaveOccurred())
	wrapped := key.GetKey().GetWrapped()
	Expect(wrapped).To(HaveLen(60))
	aad := strings.Join([]string{
		"konfidence.keyring.wrap.v1",
		purposeTextOf(key.GetPurpose()),
		key.GetOrganisationId(),
		key.GetKey().GetKeyId(),
		key.GetKey().GetKekId(),
	}, "\n")
	raw, err := aead.Open(nil, wrapped[:12], wrapped[12:], []byte(aad))
	Expect(err).NotTo(HaveOccurred())
	Expect(raw).To(HaveLen(32))
	return raw
}

func purposeTextOf(purpose keyringv1.KeyPurpose) string {
	GinkgoHelper()
	for text, p := range purposeOf {
		if p == purpose {
			return text
		}
	}
	Fail(fmt.Sprintf("no text for the purpose %s", purpose))
	return ""
}

// withPublicKey returns a stored key whose public key someone replaced in
// the table.
func withPublicKey(key *keyringv1.StoredKey, publicKey []byte) *keyringv1.StoredKey {
	return &keyringv1.StoredKey{
		Key:            key.GetKey(),
		Purpose:        key.GetPurpose(),
		OrganisationId: key.GetOrganisationId(),
		Algorithm:      key.GetAlgorithm(),
		PublicKey:      publicKey,
		CreatedAt:      key.GetCreatedAt(),
	}
}

// withoutEnv removes an environment variable until the test ends.
func withoutEnv(name string) {
	GinkgoHelper()
	GinkgoT().Setenv(name, "")
	Expect(os.Unsetenv(name)).To(Succeed())
}

// writeKEK writes a KEK file as an operator restores it from a backup.
func writeKEK(path string) {
	GinkgoHelper()
	kek := make([]byte, 32)
	_, err := rand.Read(kek)
	Expect(err).NotTo(HaveOccurred())
	Expect(os.MkdirAll(filepath.Dir(path), 0o700)).To(Succeed())
	Expect(os.WriteFile(path, []byte(base64.StdEncoding.EncodeToString(kek)+"\n"), 0o600)).To(Succeed())
}

func kekOf(path string) []byte {
	GinkgoHelper()
	kek, err := base64.StdEncoding.DecodeString(strings.TrimSpace(string(contentOf(path))))
	Expect(err).NotTo(HaveOccurred())
	Expect(kek).To(HaveLen(32))
	return kek
}

// kekIDOf derives the KEK ID of a KEK file as keyring spec §5 states it.
func kekIDOf(path string) string {
	GinkgoHelper()
	sum := sha256.Sum256(append([]byte("konfidence.keyring.kek-id.v1"), kekOf(path)...))
	return "kek_" + hex.EncodeToString(sum[:8])
}

// formsOfKEK returns the forms in which a log or an error could show a KEK.
func formsOfKEK(path string) []string {
	GinkgoHelper()
	return append(formsOf(kekOf(path)), strings.TrimSpace(string(contentOf(path))))
}

// legacyKey is one key of the key file of version 0.2.0.
type legacyKey struct {
	id           string
	purpose      string
	organisation string
	algorithm    string
	createdAt    time.Time
	secret       []byte
}

// legacyKeys returns the keys that an installation of version 0.2.0 holds
// after northwind signed its first token.
func legacyKeys() []legacyKey {
	GinkgoHelper()
	created := time.Date(2026, 11, 2, 9, 15, 0, 0, time.UTC)
	key := func(purpose, organisation, algorithm string, age time.Duration) legacyKey {
		secret := make([]byte, 32)
		_, err := rand.Read(secret)
		Expect(err).NotTo(HaveOccurred())
		at := created.Add(age)
		return legacyKey{
			id: newKeyID(at), purpose: purpose, organisation: organisation,
			algorithm: algorithm, createdAt: at, secret: secret,
		}
	}
	return []legacyKey{
		key("pepper", installation, "HMAC-SHA-256", 0),
		key("login-address", installation, "HMAC-SHA-256", time.Minute),
		key("recovery-code", installation, "HMAC-SHA-256", 2*time.Minute),
		key("authenticator", installation, "AES-256-GCM", 3*time.Minute),
		key("token", installation, "ML-DSA-65", 4*time.Minute),
		key("token", northwind, "ML-DSA-65", 48*time.Hour),
	}
}

func legacyOf(keys []legacyKey, purpose, organisation string) legacyKey {
	GinkgoHelper()
	for _, k := range keys {
		if k.purpose == purpose && k.organisation == organisation {
			return k
		}
	}
	Fail(fmt.Sprintf("the key file holds no %s key of %q", purpose, organisation))
	return legacyKey{}
}

// writeKeyFile writes the key file as version 0.2.0 left it.
func writeKeyFile(path string, keys []legacyKey) {
	GinkgoHelper()
	type stored struct {
		ID           string `json:"id"`
		Purpose      string `json:"purpose"`
		Organisation string `json:"organisation_id,omitempty"`
		Algorithm    string `json:"algorithm"`
		CreatedAt    string `json:"created_at"`
		Secret       string `json:"secret"`
	}
	file := struct {
		Version int      `json:"version"`
		Keys    []stored `json:"keys"`
	}{Version: 1}
	for _, k := range keys {
		file.Keys = append(file.Keys, stored{
			ID: k.id, Purpose: k.purpose, Organisation: k.organisation, Algorithm: k.algorithm,
			CreatedAt: k.createdAt.Format(time.RFC3339), Secret: base64.StdEncoding.EncodeToString(k.secret),
		})
	}
	content, err := json.MarshalIndent(file, "", "  ")
	Expect(err).NotTo(HaveOccurred())
	Expect(os.MkdirAll(filepath.Dir(path), 0o700)).To(Succeed())
	Expect(os.WriteFile(path, content, 0o600)).To(Succeed())
}

// identity is what a key keeps through the upgrade: its ID, its purpose, its
// scope, and its creation time.
type identity struct {
	ID           string
	Purpose      keyringv1.KeyPurpose
	Organisation string
	CreatedAt    time.Time
}

var purposeOf = map[string]keyringv1.KeyPurpose{
	"token":          keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN,
	"statement":      keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT,
	"pepper":         keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER,
	"login-address":  keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS,
	"recovery-code":  keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE,
	"authenticator":  keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
	"webhook-secret": keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET,
	"git-credential": keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL,
}

func identitiesOf(keys []*keyringv1.StoredKey) []identity {
	out := make([]identity, 0, len(keys))
	for _, k := range keys {
		out = append(out, identity{
			ID: k.GetKey().GetKeyId(), Purpose: k.GetPurpose(), Organisation: k.GetOrganisationId(),
			CreatedAt: k.GetCreatedAt().AsTime().UTC(),
		})
	}
	return out
}

func identitiesOfLegacy(keys []legacyKey) []identity {
	out := make([]identity, 0, len(keys))
	for _, k := range keys {
		out = append(out, identity{ID: k.id, Purpose: purposeOf[k.purpose], Organisation: k.organisation, CreatedAt: k.createdAt})
	}
	return out
}

// newKeyID returns a key ID in the form of public API spec §6: key_ plus a
// UUIDv7 in 26 lowercase Crockford base32 characters.
func newKeyID(at time.Time) string {
	GinkgoHelper()
	var u [16]byte
	_, err := rand.Read(u[:])
	Expect(err).NotTo(HaveOccurred())
	var ms [8]byte
	binary.BigEndian.PutUint64(ms[:], uint64(at.UnixMilli()))
	copy(u[:6], ms[2:])
	u[6] = u[6]&0x0f | 0x70
	u[8] = u[8]&0x3f | 0x80

	const crockford = "0123456789abcdefghjkmnpqrstvwxyz"
	out := make([]byte, 26)
	var acc, bits uint
	pos := len(out) - 1
	for i := len(u) - 1; i >= 0; i-- {
		acc |= uint(u[i]) << bits
		bits += 8
		for bits >= 5 {
			out[pos] = crockford[acc&31]
			pos--
			acc >>= 5
			bits -= 5
		}
	}
	out[pos] = crockford[acc&31]
	return "key_" + string(out)
}

// namesOneOf matches an error text that names at least one of the key IDs.
func namesOneOf(keyIDs []string) types.GomegaMatcher {
	matchers := make([]types.GomegaMatcher, 0, len(keyIDs))
	for _, id := range keyIDs {
		matchers = append(matchers, ContainSubstring(id))
	}
	return SatisfyAny(matchers...)
}

// formsOf returns the forms in which a log could show raw bytes. base32 is
// the form in which a person types an authenticator key.
func formsOf(raw []byte) []string {
	return []string{
		string(raw),
		base64.StdEncoding.EncodeToString(raw),
		base64.RawStdEncoding.EncodeToString(raw),
		base64.RawURLEncoding.EncodeToString(raw),
		base32.StdEncoding.WithPadding(base32.NoPadding).EncodeToString(raw),
		hex.EncodeToString(raw),
		fmt.Sprintf("%d", raw),
	}
}

func logLines(log *gbytes.Buffer) []string {
	return strings.Split(string(log.Contents()), "\n")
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
