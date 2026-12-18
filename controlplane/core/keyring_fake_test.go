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
	"fmt"
	"regexp"
	"slices"
	"sync"

	"connectrpc.com/connect/v2"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/internal/runtime"
)

// The layout spec forbids a test of the core to import the keyring, so the
// suite runs its own keyring under the same name. It answers as keyring spec §6
// states.
//
// It differs on purpose from controlplane/keyring in one way: one fixed key in
// memory signs for every scope and purpose. The tests of the keyring prove that
// scopes and purposes share no key. The symmetric purposes keep one fixed key
// each, so a MAC of one purpose never matches one of another.

type testKeyringConfig struct{}

const (
	testSigningKeyID       = "key_01kcnq8h00e4vtx2m9c7r5b3wd"
	testPepperKeyID        = "key_01kcnq8h00f6ysz4p1d8t7a2xe"
	testLoginAddressKeyID  = "key_01kcnq8h00g8zt05q2e9v8b3yf"
	testRecoveryCodeKeyID  = "key_01kcnq8h00h9a016r3f0w9c4zg"
	testAuthenticatorKeyID = "key_01kcnq8h00j0b127s4g1x0d50h"

	maxSignPayload    = 64 << 10
	maxHmacData       = 1 << 10
	maxContext        = 256
	maxPlaintext      = 1 << 10
	minCiphertext     = 12 + 1 + 16 // nonce, one byte, tag
	maxCiphertext     = 2 << 10
	gcmNonceSize      = 12
	symmetricKeyBytes = 32
)

// testLoginAddressKey is the fixed key of the login-address MAC, so a test
// computes the hash that the core must store.
func testLoginAddressKey() []byte { return bytes.Repeat([]byte{10}, symmetricKeyBytes) }

// testMACKey is the fixed key and its ID of one purpose of Hmac.
type testMACKey struct {
	id     string
	secret []byte
}

// keyringScope is the owner and the purpose of a signing key.
type keyringScope struct {
	purpose        keyringv1.KeyPurpose
	organisationID string
}

// keyringRecord holds which signatures the core asked the test keyring for.
type keyringRecord struct {
	mu     sync.Mutex
	asked  []string
	scopes map[keyringScope]bool // the scopes that have a key
}

func (r *keyringRecord) ask(organisationID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.asked = append(r.asked, organisationID)
}

func (r *keyringRecord) createKey(s keyringScope) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.scopes == nil {
		r.scopes = map[keyringScope]bool{}
	}
	r.scopes[s] = true
}

func (r *keyringRecord) hasKey(s keyringScope) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.scopes[s]
}

// signedFor returns the organisation IDs of every Sign that reached the test
// keyring. The ID is empty for the installation.
func (p *process) signedFor() []string {
	p.keyring.mu.Lock()
	defer p.keyring.mu.Unlock()
	return slices.Clone(p.keyring.asked)
}

func testKeyring(record *keyringRecord) runtime.Component {
	return runtime.DefineRequestPath("keyring", testKeyringConfig{},
		func(_ context.Context, env runtime.RequestPathEnv, _ testKeyringConfig) (runtime.Service, error) {
			key, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), bytes.Repeat([]byte{7}, mldsa.PrivateKeySize))
			if err != nil {
				return nil, err
			}
			sealer, err := aes.NewCipher(bytes.Repeat([]byte{11}, symmetricKeyBytes))
			if err != nil {
				return nil, err
			}
			gcm, err := cipher.NewGCM(sealer)
			if err != nil {
				return nil, err
			}
			keyringv1connect.RegisterKeyringServiceHandler(env.Internal, &testKeys{
				record: record,
				key:    key,
				macKeys: map[keyringv1.KeyPurpose]testMACKey{
					keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER:        {testPepperKeyID, bytes.Repeat([]byte{9}, symmetricKeyBytes)},
					keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS: {testLoginAddressKeyID, testLoginAddressKey()},
					keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE: {testRecoveryCodeKeyID, bytes.Repeat([]byte{12}, symmetricKeyBytes)},
				},
				authenticator: gcm,
			})
			return runtime.HandlersOnly(), nil
		})
}

type testKeys struct {
	record        *keyringRecord
	key           *mldsa.PrivateKey
	macKeys       map[keyringv1.KeyPurpose]testMACKey
	authenticator cipher.AEAD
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

// isKeyScope tells whether id names the installation or has the form of an
// organisation ID (public API spec §6).
func isKeyScope(id string) bool {
	return id == "" || regexp.MustCompile(`^org_[0-7][0-9a-hjkmnp-tv-z]{25}$`).MatchString(id)
}

func (k *testKeys) Sign(_ context.Context, req *keyringv1.SignRequest) (*keyringv1.SignResponse, error) {
	k.record.ask(req.GetOrganisationId())
	payloadType, size := payloadTypeOf(req.GetPurpose()), len(req.GetPayload())
	if payloadType == "" || req.GetPayloadType() != payloadType || !isKeyScope(req.GetOrganisationId()) ||
		size < 1 || size > maxSignPayload {
		return nil, invalidKeyringCall()
	}
	// The pre-authentication encoding of DSSE (bridge protocol spec).
	message := fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(payloadType), payloadType, size, req.GetPayload())
	signature, err := k.key.Sign(rand.Reader, message, &mldsa.Options{})
	if err != nil {
		return nil, err
	}
	k.record.createKey(keyringScope{req.GetPurpose(), req.GetOrganisationId()})
	return &keyringv1.SignResponse{Signature: signature, KeyId: testSigningKeyID}, nil
}

func (k *testKeys) Hmac(_ context.Context, req *keyringv1.HmacRequest) (*keyringv1.HmacResponse, error) {
	key, served := k.macKeys[req.GetPurpose()]
	size := len(req.GetData())
	if !served || size < 1 || size > maxHmacData {
		return nil, invalidKeyringCall()
	}
	if id := req.GetKeyId(); id != "" && id != key.id {
		return nil, unknownKeyringKey()
	}
	mac := hmac.New(sha256.New, key.secret)
	mac.Write(req.GetData())
	return &keyringv1.HmacResponse{Mac: mac.Sum(nil), KeyId: key.id}, nil
}

// Encrypt seals with AES-256-GCM and the context as additional data. The
// ciphertext is the nonce, the sealed bytes, and the tag (keyring spec §6).
func (k *testKeys) Encrypt(_ context.Context, req *keyringv1.EncryptRequest) (*keyringv1.EncryptResponse, error) {
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR ||
		!sizeWithin(len(req.GetContext()), 1, maxContext) || !sizeWithin(len(req.GetPlaintext()), 1, maxPlaintext) {
		return nil, invalidKeyringCall()
	}
	nonce := make([]byte, gcmNonceSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	sealed := k.authenticator.Seal(nonce, nonce, req.GetPlaintext(), []byte(req.GetContext()))
	return &keyringv1.EncryptResponse{Ciphertext: sealed, KeyId: testAuthenticatorKeyID}, nil
}

func (k *testKeys) Decrypt(_ context.Context, req *keyringv1.DecryptRequest) (*keyringv1.DecryptResponse, error) {
	ciphertext := req.GetCiphertext()
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR || req.GetKeyId() == "" ||
		!sizeWithin(len(req.GetContext()), 1, maxContext) || !sizeWithin(len(ciphertext), minCiphertext, maxCiphertext) {
		return nil, invalidKeyringCall()
	}
	if req.GetKeyId() != testAuthenticatorKeyID {
		return nil, unknownKeyringKey()
	}
	plaintext, err := k.authenticator.Open(nil, ciphertext[:gcmNonceSize], ciphertext[gcmNonceSize:], []byte(req.GetContext()))
	if err != nil {
		return nil, invalidKeyringCall()
	}
	return &keyringv1.DecryptResponse{Plaintext: plaintext}, nil
}

func sizeWithin(size, minimum, maximum int) bool {
	return size >= minimum && size <= maximum
}

func unknownKeyringKey() error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "no such key")
}

func (k *testKeys) PublicKeys(_ context.Context, req *keyringv1.PublicKeysRequest) (*keyringv1.PublicKeysResponse, error) {
	if payloadTypeOf(req.GetPurpose()) == "" || !isKeyScope(req.GetOrganisationId()) {
		return nil, invalidKeyringCall()
	}
	if !k.record.hasKey(keyringScope{req.GetPurpose(), req.GetOrganisationId()}) {
		return &keyringv1.PublicKeysResponse{}, nil
	}
	return &keyringv1.PublicKeysResponse{Keys: []*keyringv1.PublicKey{
		{KeyId: testSigningKeyID, Algorithm: "ML-DSA-65", Key: k.key.PublicKey().Bytes()},
	}}, nil
}

func invalidKeyringCall() error {
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "the keyring refused the request")
}
