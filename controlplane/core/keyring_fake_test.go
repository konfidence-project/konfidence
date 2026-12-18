package core_test

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"fmt"
	"regexp"
	"strings"

	"connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/internal/runtime"
)

// The layout spec forbids a test of the core to import the keyring, so the
// suite runs its own keyring under the same name. It answers as keyring spec §6
// states: it holds one KEK, wraps every key it creates, and takes the key of
// each call from the request. Like the real keyring it keeps no key between
// calls, so the core has to store what CreateKey returns.
//
// It differs on purpose from controlplane/keyring in two ways. The KEK is the
// same in every process of the suite, as if every replica read one KEK file. The
// symmetric keys of the installation hold fixed bytes, so a test computes the
// MAC that the core must store, such as the hash of a login address. The tests
// of the keyring prove that real keys come from crypto/rand.
//
// The suite has no key file of version 0.2.0, so an Unlock without keys finds
// none (keyring spec §6.1).

type testKeyringConfig struct{}

// keyringRecord stays for the helpers of the suite, which pass one to each
// process. The test keyring keeps no state, as CreateKey keeps none.
type keyringRecord struct{}

const (
	maxUnlockKeys     = 64
	maxSignPayload    = 64 << 10
	maxHmacData       = 1 << 10
	maxWebhookData    = 1 << 20
	maxContext        = 256
	maxPlaintext      = 1 << 10
	minCiphertext     = 12 + 1 + 16 // nonce, one byte, tag
	maxCiphertext     = 2 << 10
	gcmNonceSize      = 12
	wrappedKeyBytes   = 12 + 32 + 16 // keyring spec §5.3
	symmetricKeyBytes = 32
	webhookMACBytes   = sha256.Size

	algorithmMLDSA65 = "ML-DSA-65"
	algorithmHMAC    = "HMAC-SHA-256"
	algorithmAESGCM  = "AES-256-GCM"

	// noKeyFileReason is what the test keyring answers when the core would
	// replace the pepper of an installation that holds accounts.
	noKeyFileReason = "the database holds accounts and no keys, and no key file exists"
)

// testKEK is the KEK of every test keyring of the suite.
func testKEK() []byte { return bytes.Repeat([]byte{13}, symmetricKeyBytes) }

// testKEKID is the KEK ID of keyring spec §5.
func testKEKID() string {
	sum := sha256.Sum256(append([]byte("konfidence.keyring.kek-id.v1"), testKEK()...))
	return "kek_" + hex.EncodeToString(sum[:8])
}

// testLoginAddressKey is the fixed key of the login-address MAC, so a test
// computes the hash that the core must store.
func testLoginAddressKey() []byte { return bytes.Repeat([]byte{10}, symmetricKeyBytes) }

// fixedInstallationKeys are the bytes of the symmetric keys of the installation.
func fixedInstallationKeys() map[keyringv1.KeyPurpose][]byte {
	return map[keyringv1.KeyPurpose][]byte{
		keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER:        bytes.Repeat([]byte{9}, symmetricKeyBytes),
		keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS: testLoginAddressKey(),
		keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE: bytes.Repeat([]byte{12}, symmetricKeyBytes),
		keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR: bytes.Repeat([]byte{11}, symmetricKeyBytes),
	}
}

// purposeText is the form of a purpose in keyring spec §5.4.
func purposeText(purpose keyringv1.KeyPurpose) string {
	switch purpose {
	case keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN:
		return "token"
	case keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT:
		return "statement"
	case keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER:
		return "pepper"
	case keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS:
		return "login-address"
	case keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE:
		return "recovery-code"
	case keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR:
		return "authenticator"
	case keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET:
		return "webhook-secret"
	}
	return ""
}

// algorithmOf is the algorithm of a purpose in keyring spec §4.
func algorithmOf(purpose keyringv1.KeyPurpose) string {
	switch purpose {
	case keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT:
		return algorithmMLDSA65
	case keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER, keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS,
		keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE:
		return algorithmHMAC
	case keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR, keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET:
		return algorithmAESGCM
	}
	return ""
}

// organisationScoped tells whether section 4 gives the purpose to organisations.
func organisationScoped(purpose keyringv1.KeyPurpose) bool {
	switch purpose {
	case keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT,
		keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET:
		return true
	}
	return false
}

// payloadTypeOf returns the payload type that a purpose signs, or an empty
// string for a purpose that signs nothing.
func payloadTypeOf(purpose keyringv1.KeyPurpose) string {
	switch purpose {
	case keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN:
		return "application/vnd.konfidence.access-token.v1+protobuf"
	case keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT:
		return "application/vnd.konfidence.statement.v1+protobuf"
	}
	return ""
}

// dssePAE is the pre-authentication encoding of DSSE that Sign covers.
func dssePAE(payloadType string, payload []byte) []byte {
	return fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(payloadType), payloadType, len(payload), payload)
}

var organisationIDForm = regexp.MustCompile(`^org_[0-7][0-9a-hjkmnp-tv-z]{25}$`)

// isKeyScope tells whether id names the installation or has the form of an
// organisation ID (public API spec §6).
func isKeyScope(id string) bool {
	return id == "" || organisationIDForm.MatchString(id)
}

func testKeyring(_ *keyringRecord) runtime.Component {
	return runtime.DefineRequestPath("keyring", testKeyringConfig{},
		func(_ context.Context, env runtime.RequestPathEnv, _ testKeyringConfig) (runtime.Service, error) {
			block, err := aes.NewCipher(testKEK())
			if err != nil {
				return nil, err
			}
			kek, err := cipher.NewGCM(block)
			if err != nil {
				return nil, err
			}
			keyringv1connect.RegisterKeyringServiceHandler(env.Internal, &testKeys{kek: kek, kekID: testKEKID()})
			return runtime.HandlersOnly(), nil
		})
}

type testKeys struct {
	kek   cipher.AEAD
	kekID string
}

// wrapData is the additional data of keyring spec §5.3.
func (k *testKeys) wrapData(purpose keyringv1.KeyPurpose, organisationID, keyID, kekID string) []byte {
	return []byte(strings.Join([]string{"konfidence.keyring.wrap.v1", purposeText(purpose), organisationID, keyID, kekID}, "\n"))
}

func (k *testKeys) wrap(purpose keyringv1.KeyPurpose, organisationID, keyID string, secret []byte) (*keyringv1.WrappedKey, error) {
	nonce := make([]byte, gcmNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	sealed := k.kek.Seal(nonce, nonce, secret, k.wrapData(purpose, organisationID, keyID, k.kekID))
	return &keyringv1.WrappedKey{KeyId: keyID, KekId: k.kekID, Wrapped: sealed}, nil
}

// unwrap returns the 32 bytes of key for the purpose and the scope of the
// request, or failed_precondition.
func (k *testKeys) unwrap(purpose keyringv1.KeyPurpose, organisationID string, key *keyringv1.WrappedKey) ([]byte, error) {
	if key.GetKekId() != k.kekID {
		return nil, unusableKey(fmt.Sprintf("key %s is wrapped by %s, and the keyring holds %s", key.GetKeyId(), key.GetKekId(), k.kekID))
	}
	wrapped := key.GetWrapped()
	if len(wrapped) != wrappedKeyBytes {
		return nil, unusableKey(fmt.Sprintf("key %s does not unwrap", key.GetKeyId()))
	}
	secret, err := k.kek.Open(nil, wrapped[:gcmNonceSize], wrapped[gcmNonceSize:],
		k.wrapData(purpose, organisationID, key.GetKeyId(), key.GetKekId()))
	if err != nil {
		return nil, unusableKey(fmt.Sprintf("key %s does not unwrap for this purpose and scope", key.GetKeyId()))
	}
	return secret, nil
}

func (k *testKeys) Unlock(_ context.Context, req *keyringv1.UnlockRequest) (*keyringv1.UnlockResponse, error) {
	if len(req.GetKeys()) > maxUnlockKeys {
		return nil, invalidKeyringCall()
	}
	for _, stored := range req.GetKeys() {
		if !isKeyScope(stored.GetOrganisationId()) || purposeText(stored.GetPurpose()) == "" {
			return nil, invalidKeyringCall()
		}
		if _, err := k.unwrap(stored.GetPurpose(), stored.GetOrganisationId(), stored.GetKey()); err != nil {
			return nil, err
		}
	}
	if len(req.GetKeys()) == 0 && req.GetAccountsExist() {
		return nil, unusableKey(noKeyFileReason)
	}
	return &keyringv1.UnlockResponse{KekId: k.kekID}, nil
}

func (k *testKeys) CreateKey(_ context.Context, req *keyringv1.CreateKeyRequest) (*keyringv1.CreateKeyResponse, error) {
	purpose, organisationID := req.GetPurpose(), req.GetOrganisationId()
	if algorithmOf(purpose) == "" || !isKeyScope(organisationID) ||
		(organisationID != "" && !organisationScoped(purpose)) ||
		(organisationID == "" && purpose == keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET) {
		return nil, invalidKeyringCall()
	}
	id, err := uuid.NewV7()
	if err != nil {
		return nil, err
	}
	keyID := publicid.Format(publicid.Kind("key"), id)

	secret, fixed := fixedInstallationKeys()[purpose]
	if !fixed {
		secret = make([]byte, symmetricKeyBytes)
		if _, err := rand.Read(secret); err != nil {
			return nil, err
		}
	}
	var publicKey []byte
	if algorithmOf(purpose) == algorithmMLDSA65 {
		signer, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), secret)
		if err != nil {
			return nil, err
		}
		publicKey = signer.PublicKey().Bytes()
	}
	wrapped, err := k.wrap(purpose, organisationID, keyID, secret)
	if err != nil {
		return nil, err
	}
	return &keyringv1.CreateKeyResponse{Key: &keyringv1.StoredKey{
		Key:            wrapped,
		Purpose:        purpose,
		OrganisationId: organisationID,
		Algorithm:      algorithmOf(purpose),
		PublicKey:      publicKey,
		CreatedAt:      timestamppb.Now(),
	}}, nil
}

func (k *testKeys) Sign(_ context.Context, req *keyringv1.SignRequest) (*keyringv1.SignResponse, error) {
	payloadType, size := payloadTypeOf(req.GetPurpose()), len(req.GetPayload())
	if payloadType == "" || req.GetPayloadType() != payloadType || !isKeyScope(req.GetOrganisationId()) ||
		!sizeWithin(size, 1, maxSignPayload) || req.GetKey() == nil {
		return nil, invalidKeyringCall()
	}
	seed, err := k.unwrap(req.GetPurpose(), req.GetOrganisationId(), req.GetKey())
	if err != nil {
		return nil, err
	}
	signer, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		return nil, err
	}
	signature, err := signer.Sign(rand.Reader, dssePAE(payloadType, req.GetPayload()), &mldsa.Options{})
	if err != nil {
		return nil, err
	}
	return &keyringv1.SignResponse{Signature: signature, KeyId: req.GetKey().GetKeyId()}, nil
}

func (k *testKeys) Hmac(_ context.Context, req *keyringv1.HmacRequest) (*keyringv1.HmacResponse, error) {
	if algorithmOf(req.GetPurpose()) != algorithmHMAC || !sizeWithin(len(req.GetData()), 1, maxHmacData) ||
		req.GetKey() == nil || differentKeyID(req.GetKeyId(), req.GetKey()) {
		return nil, invalidKeyringCall()
	}
	secret, err := k.unwrap(req.GetPurpose(), "", req.GetKey())
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(req.GetData())
	return &keyringv1.HmacResponse{Mac: mac.Sum(nil), KeyId: req.GetKey().GetKeyId()}, nil
}

// Encrypt seals with AES-256-GCM and the context as additional data. The
// ciphertext is the nonce, the sealed bytes, and the tag (keyring spec §6).
func (k *testKeys) Encrypt(_ context.Context, req *keyringv1.EncryptRequest) (*keyringv1.EncryptResponse, error) {
	if !encryptScope(req.GetPurpose(), req.GetOrganisationId()) || req.GetKey() == nil ||
		!sizeWithin(len(req.GetContext()), 1, maxContext) || !sizeWithin(len(req.GetPlaintext()), 1, maxPlaintext) {
		return nil, invalidKeyringCall()
	}
	aead, err := k.sealer(req.GetPurpose(), req.GetOrganisationId(), req.GetKey())
	if err != nil {
		return nil, err
	}
	nonce := make([]byte, gcmNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	sealed := aead.Seal(nonce, nonce, req.GetPlaintext(), []byte(req.GetContext()))
	return &keyringv1.EncryptResponse{Ciphertext: sealed, KeyId: req.GetKey().GetKeyId()}, nil
}

func (k *testKeys) Decrypt(_ context.Context, req *keyringv1.DecryptRequest) (*keyringv1.DecryptResponse, error) {
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR || req.GetOrganisationId() != "" ||
		req.GetKey() == nil || differentKeyID(req.GetKeyId(), req.GetKey()) ||
		!sizeWithin(len(req.GetContext()), 1, maxContext) || !sizeWithin(len(req.GetCiphertext()), minCiphertext, maxCiphertext) {
		return nil, invalidKeyringCall()
	}
	plaintext, err := k.open(req.GetPurpose(), "", req.GetKey(), req.GetContext(), req.GetCiphertext())
	if err != nil {
		return nil, err
	}
	return &keyringv1.DecryptResponse{Plaintext: plaintext}, nil
}

func (k *testKeys) HmacWithSecret(_ context.Context, req *keyringv1.HmacWithSecretRequest) (*keyringv1.HmacWithSecretResponse, error) {
	expected := req.GetExpectedMac()
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET || req.GetOrganisationId() == "" ||
		!isKeyScope(req.GetOrganisationId()) || req.GetKey() == nil ||
		!sizeWithin(len(req.GetContext()), 1, maxContext) || !sizeWithin(len(req.GetCiphertext()), minCiphertext, maxCiphertext) ||
		!sizeWithin(len(req.GetData()), 1, maxWebhookData) || (len(expected) != 0 && len(expected) != webhookMACBytes) {
		return nil, invalidKeyringCall()
	}
	secret, err := k.open(req.GetPurpose(), req.GetOrganisationId(), req.GetKey(), req.GetContext(), req.GetCiphertext())
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(req.GetData())
	sum := mac.Sum(nil)
	if len(expected) == 0 {
		return &keyringv1.HmacWithSecretResponse{Mac: sum}, nil
	}
	return &keyringv1.HmacWithSecretResponse{Matches: subtle.ConstantTimeCompare(sum, expected) == 1}, nil
}

// encryptScope tells whether Encrypt serves the purpose for the scope.
func encryptScope(purpose keyringv1.KeyPurpose, organisationID string) bool {
	switch purpose {
	case keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR:
		return organisationID == ""
	case keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET:
		return organisationID != "" && isKeyScope(organisationID)
	}
	return false
}

func (k *testKeys) sealer(purpose keyringv1.KeyPurpose, organisationID string, key *keyringv1.WrappedKey) (cipher.AEAD, error) {
	secret, err := k.unwrap(purpose, organisationID, key)
	if err != nil {
		return nil, err
	}
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// open decrypts a ciphertext of Encrypt. A ciphertext of another key or
// another context is an invalid argument (keyring spec §6.4).
func (k *testKeys) open(purpose keyringv1.KeyPurpose, organisationID string, key *keyringv1.WrappedKey, context string, ciphertext []byte) ([]byte, error) {
	aead, err := k.sealer(purpose, organisationID, key)
	if err != nil {
		return nil, err
	}
	plaintext, err := aead.Open(nil, ciphertext[:gcmNonceSize], ciphertext[gcmNonceSize:], []byte(context))
	if err != nil {
		return nil, invalidKeyringCall()
	}
	return plaintext, nil
}

// differentKeyID tells whether a key ID is set and names another key than key.
func differentKeyID(keyID string, key *keyringv1.WrappedKey) bool {
	return keyID != "" && keyID != key.GetKeyId()
}

func sizeWithin(size, minimum, maximum int) bool {
	return size >= minimum && size <= maximum
}

func invalidKeyringCall() error {
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "the keyring refused the request")
}

// unusableKey is failed_precondition without a reason (keyring spec §6.4).
func unusableKey(message string) error {
	return connect.NewError(connect.CodeFailedPrecondition, message)
}
