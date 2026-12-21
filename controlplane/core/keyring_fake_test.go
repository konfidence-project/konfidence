package core_test

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/hpke"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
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
// none (keyring spec §6.1). Like the real keyring it serves no key until an
// Unlock succeeded.

type testKeyringConfig struct{}

// keyringRecord belongs to one process. A test holds Unlock through it, as a
// slow keyring does, to see what the core answers before its start passed. It
// also keeps the Git secrets that the core sent, to see which of them reached
// the keyring. It plays GitHub for the Apps that a test installs, and fails
// the seals of a credential that a test chooses.
type keyringRecord struct {
	mu           sync.Mutex
	gitSecrets   []string
	gitOpeners   []func(context string, ciphertext []byte) ([]byte, error)
	release      chan struct{}             // nil while Unlock is not held
	waiting      chan struct{}             // closed once an Unlock waits for release
	installed    map[string]testGitHubApp // by credential ID
	sealFailures map[string]error         // by credential ID
}

// testGitHubApp is what GitHub knows of an App credential: its App, its
// installation, and the one repository the installation covers, by name.
type testGitHubApp struct {
	appID          int64
	installationID int64
	repository     string
}

// installApp lets GitHub hand out installation tokens for the App credential,
// for the one repository only. GitHub refuses every App that no test installs.
func (r *keyringRecord) installApp(credentialID string, app testGitHubApp) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.installed == nil {
		r.installed = map[string]testGitHubApp{}
	}
	r.installed[credentialID] = app
}

// failSeals makes every seal of the credential fail with err, as a keyring
// that GitHub refuses or that cannot reach GitHub answers.
func (r *keyringRecord) failSeals(credentialID string, err error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.sealFailures == nil {
		r.sealFailures = map[string]error{}
	}
	r.sealFailures[credentialID] = err
}

func (r *keyringRecord) sealFailure(credentialID string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.sealFailures[credentialID]
}

// gitHubGrants tells whether GitHub hands out a token as the request asks:
// for an installed App and installation, for exactly the repository of the
// installation by its name, and only to read contents.
func (r *keyringRecord) gitHubGrants(req *keyringv1.SealGitHubAppTokenRequest) bool {
	r.mu.Lock()
	defer r.mu.Unlock()
	app, ok := r.installed[req.GetContext()]
	return ok && app.appID == req.GetAppId() && app.installationID == req.GetInstallationId() &&
		len(req.GetRepositories()) == 1 && req.GetRepositories()[0] == app.repository &&
		req.GetPermission() == keyringv1.GitHubPermission_GIT_HUB_PERMISSION_CONTENTS_READ
}

// holdUnlock keeps every Unlock of the process waiting until release runs.
// waiting closes once the core called Unlock.
func (r *keyringRecord) holdUnlock() (waiting <-chan struct{}, release func()) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.release, r.waiting = make(chan struct{}), make(chan struct{})
	held := r.release
	release = func() {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.release == held {
			close(held)
			r.release = nil
		}
	}
	return r.waiting, release
}

// keepGitSecret keeps the secret of a Git credential that the core sent, and
// the way to open a ciphertext with the key of that call.
func (r *keyringRecord) keepGitSecret(secret []byte, open func(context string, ciphertext []byte) ([]byte, error)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.gitSecrets = append(r.gitSecrets, string(secret))
	r.gitOpeners = append(r.gitOpeners, open)
}

// openGitSecret opens a stored ciphertext for the credential, with the key of
// the last encryption. Only a test can do this: Decrypt refuses the purpose.
func (r *keyringRecord) openGitSecret(credentialID string, ciphertext []byte) ([]byte, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.gitOpeners) == 0 {
		return nil, errors.New("the core encrypted no Git secret")
	}
	return r.gitOpeners[len(r.gitOpeners)-1](credentialID, ciphertext)
}

// sentGitSecrets returns the secrets of Git credentials that the core sent to
// the keyring, in their order.
func (r *keyringRecord) sentGitSecrets() []string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]string{}, r.gitSecrets...)
}

// waitForRelease returns once the test released a held Unlock, or the call
// ends.
func (r *keyringRecord) waitForRelease(ctx context.Context) error {
	r.mu.Lock()
	held, waiting := r.release, r.waiting
	r.mu.Unlock()
	if held == nil {
		return nil
	}
	select {
	case <-waiting:
	default:
		close(waiting)
	}
	select {
	case <-held:
		return nil
	case <-ctx.Done():
		return connect.NewError(connect.CodeDeadlineExceeded, "the held unlock ended: "+ctx.Err().Error())
	}
}

const (
	maxUnlockKeys      = 64
	maxSignPayload     = 64 << 10
	maxHmacData        = 1 << 10
	maxWebhookData     = 1 << 20
	maxContext         = 256
	maxPlaintext       = 1 << 10
	maxGitSecret       = 8 << 10
	maxSealInfo        = 256
	maxAppRepositories = 500
	minCiphertext      = 12 + 1 + 16 // nonce, one byte, tag
	maxCiphertext      = 2 << 10
	gcmNonceSize       = 12
	wrappedKeyBytes    = 12 + 32 + 16 // keyring spec §5.3
	symmetricKeyBytes  = 32
	webhookMACBytes    = sha256.Size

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
	case keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL:
		return "git-credential"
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
	case keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR, keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET,
		keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL:
		return algorithmAESGCM
	}
	return ""
}

// organisationScoped tells whether section 4 gives the purpose to organisations.
func organisationScoped(purpose keyringv1.KeyPurpose) bool {
	switch purpose {
	case keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT,
		keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET, keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL:
		return true
	}
	return false
}

// organisationRequired tells whether a key of the purpose always belongs to an
// organisation, never to the installation (keyring spec §6.2).
func organisationRequired(purpose keyringv1.KeyPurpose) bool {
	return purpose == keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET ||
		purpose == keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL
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

func testKeyring(record *keyringRecord) runtime.Component {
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
			keyringv1connect.RegisterKeyringServiceHandler(env.Internal, &testKeys{kek: kek, kekID: testKEKID(), record: record})
			return runtime.HandlersOnly(), nil
		})
}

type testKeys struct {
	kek    cipher.AEAD
	kekID  string
	record *keyringRecord
	// unlocked stands for a keyring that holds its KEK. Every call but Unlock
	// and CreateKey fails before (keyring spec §6).
	unlocked atomic.Bool
}

// beforeUnlock is the answer to a call that needs the KEK before an Unlock
// succeeded (keyring spec §6.4).
func (k *testKeys) beforeUnlock() error {
	if k.unlocked.Load() {
		return nil
	}
	return unusableKey("the keyring holds no KEK, unlock it first")
}

// publicKeyOf returns the public key of an ML-DSA-65 seed.
func publicKeyOf(seed []byte) ([]byte, error) {
	signer, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		return nil, err
	}
	return signer.PublicKey().Bytes(), nil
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

// Unlock follows the table of keyring spec §6.1 for a keyring whose KEK file
// exists and that has no key file.
func (k *testKeys) Unlock(ctx context.Context, req *keyringv1.UnlockRequest) (*keyringv1.UnlockResponse, error) {
	if err := k.record.waitForRelease(ctx); err != nil {
		return nil, err
	}
	if len(req.GetKeys()) > maxUnlockKeys {
		return nil, invalidKeyringCall()
	}
	for _, stored := range req.GetKeys() {
		if !isKeyScope(stored.GetOrganisationId()) || purposeText(stored.GetPurpose()) == "" || stored.GetKey() == nil {
			return nil, invalidKeyringCall()
		}
		secret, err := k.unwrap(stored.GetPurpose(), stored.GetOrganisationId(), stored.GetKey())
		if err != nil {
			return nil, err
		}
		if algorithmOf(stored.GetPurpose()) != algorithmMLDSA65 {
			continue
		}
		publicKey, err := publicKeyOf(secret)
		if err != nil {
			return nil, err
		}
		if !bytes.Equal(publicKey, stored.GetPublicKey()) {
			return nil, unusableKey(fmt.Sprintf("the stored public key of key %s is not its own", stored.GetKey().GetKeyId()))
		}
	}
	if len(req.GetKeys()) == 0 && req.GetAccountsExist() {
		return nil, unusableKey(noKeyFileReason)
	}
	k.unlocked.Store(true)
	return &keyringv1.UnlockResponse{KekId: k.kekID}, nil
}

func (k *testKeys) CreateKey(_ context.Context, req *keyringv1.CreateKeyRequest) (*keyringv1.CreateKeyResponse, error) {
	purpose, organisationID := req.GetPurpose(), req.GetOrganisationId()
	if algorithmOf(purpose) == "" || !isKeyScope(organisationID) ||
		(organisationID != "" && !organisationScoped(purpose)) ||
		(organisationID == "" && organisationRequired(purpose)) {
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
		if publicKey, err = publicKeyOf(secret); err != nil {
			return nil, err
		}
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
	if err := k.beforeUnlock(); err != nil {
		return nil, err
	}
	seed, err := k.unwrap(req.GetPurpose(), req.GetOrganisationId(), req.GetKey())
	if err != nil {
		return nil, err
	}
	// A public key that someone replaced in the table shows at the next
	// signature (keyring spec §6).
	publicKey, err := publicKeyOf(seed)
	if err != nil {
		return nil, err
	}
	if !bytes.Equal(publicKey, req.GetPublicKey()) {
		return nil, unusableKey(fmt.Sprintf("the public key of the request is not the one of key %s", req.GetKey().GetKeyId()))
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
	if err := k.beforeUnlock(); err != nil {
		return nil, err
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
		!sizeWithin(len(req.GetContext()), 1, maxContext) || !sizeWithin(len(req.GetPlaintext()), 1, maxPlaintextOf(req.GetPurpose())) {
		return nil, invalidKeyringCall()
	}
	if err := k.beforeUnlock(); err != nil {
		return nil, err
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
	if req.GetPurpose() == keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL {
		k.record.keepGitSecret(req.GetPlaintext(), func(context string, ciphertext []byte) ([]byte, error) {
			return k.open(req.GetPurpose(), req.GetOrganisationId(), req.GetKey(), context, ciphertext)
		})
	}
	return &keyringv1.EncryptResponse{Ciphertext: sealed, KeyId: req.GetKey().GetKeyId()}, nil
}

func (k *testKeys) Decrypt(_ context.Context, req *keyringv1.DecryptRequest) (*keyringv1.DecryptResponse, error) {
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR || req.GetOrganisationId() != "" ||
		req.GetKey() == nil || differentKeyID(req.GetKeyId(), req.GetKey()) ||
		!sizeWithin(len(req.GetContext()), 1, maxContext) || !sizeWithin(len(req.GetCiphertext()), minCiphertext, maxCiphertext) {
		return nil, invalidKeyringCall()
	}
	if err := k.beforeUnlock(); err != nil {
		return nil, err
	}
	plaintext, err := k.open(req.GetPurpose(), "", req.GetKey(), req.GetContext(), req.GetCiphertext())
	if err != nil {
		return nil, err
	}
	return &keyringv1.DecryptResponse{Plaintext: plaintext}, nil
}

// HmacWithSecret only computes the MAC. Checking one is VerifyWithSecret
// (keyring spec §6.3).
func (k *testKeys) HmacWithSecret(_ context.Context, req *keyringv1.HmacWithSecretRequest) (*keyringv1.HmacWithSecretResponse, error) {
	mac, err := k.webhookMAC(req.GetPurpose(), req.GetOrganisationId(), req.GetKey(), req.GetContext(), req.GetCiphertext(), req.GetData())
	if err != nil {
		return nil, err
	}
	return &keyringv1.HmacWithSecretResponse{Mac: mac}, nil
}

// VerifyWithSecret answers only whether the MAC matches, so a caller that
// checks a signature never gets a MAC.
func (k *testKeys) VerifyWithSecret(_ context.Context, req *keyringv1.VerifyWithSecretRequest) (*keyringv1.VerifyWithSecretResponse, error) {
	if len(req.GetExpectedMac()) != webhookMACBytes {
		return nil, invalidKeyringCall()
	}
	mac, err := k.webhookMAC(req.GetPurpose(), req.GetOrganisationId(), req.GetKey(), req.GetContext(), req.GetCiphertext(), req.GetData())
	if err != nil {
		return nil, err
	}
	return &keyringv1.VerifyWithSecretResponse{Matches: subtle.ConstantTimeCompare(mac, req.GetExpectedMac()) == 1}, nil
}

// webhookMAC decrypts the secret of a webhook as Decrypt does and computes
// HMAC-SHA-256 over data with it.
func (k *testKeys) webhookMAC(purpose keyringv1.KeyPurpose, organisationID string, key *keyringv1.WrappedKey,
	secretContext string, ciphertext, data []byte) ([]byte, error) {
	if purpose != keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET || organisationID == "" ||
		!isKeyScope(organisationID) || key == nil ||
		!sizeWithin(len(secretContext), 1, maxContext) || !sizeWithin(len(ciphertext), minCiphertext, maxCiphertext) ||
		!sizeWithin(len(data), 1, maxWebhookData) {
		return nil, invalidKeyringCall()
	}
	if err := k.beforeUnlock(); err != nil {
		return nil, err
	}
	secret, err := k.open(purpose, organisationID, key, secretContext, ciphertext)
	if err != nil {
		return nil, err
	}
	mac := hmac.New(sha256.New, secret)
	mac.Write(data)
	return mac.Sum(nil), nil
}

// encryptScope tells whether Encrypt serves the purpose for the scope.
func encryptScope(purpose keyringv1.KeyPurpose, organisationID string) bool {
	switch purpose {
	case keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR:
		return organisationID == ""
	case keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET, keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL:
		return organisationID != "" && isKeyScope(organisationID)
	}
	return false
}

// maxPlaintextOf is the most that Encrypt takes for the purpose. A GitHub App
// key needs more than the other secrets (keyring spec §6).
func maxPlaintextOf(purpose keyringv1.KeyPurpose) int {
	if purpose == keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL {
		return maxGitSecret
	}
	return maxPlaintext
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

// SealForWorker decrypts a Git secret as Decrypt does and seals it to the job
// key of a worker with the suite of keyring spec §6.5. The secret never
// leaves the keyring unsealed.
func (k *testKeys) SealForWorker(_ context.Context, req *keyringv1.SealForWorkerRequest) (*keyringv1.SealForWorkerResponse, error) {
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL ||
		!validSecretCall(req.GetOrganisationId(), req.GetKey(), req.GetContext(), req.GetCiphertext(), req.GetInfo()) {
		return nil, invalidKeyringCall()
	}
	recipient, err := hpke.MLKEM768X25519().NewPublicKey(req.GetRecipientKey())
	if err != nil {
		return nil, invalidKeyringCall()
	}
	if err := k.beforeUnlock(); err != nil {
		return nil, err
	}
	secret, err := k.open(req.GetPurpose(), req.GetOrganisationId(), req.GetKey(), req.GetContext(), req.GetCiphertext())
	if err != nil {
		return nil, err
	}
	if err := k.record.sealFailure(req.GetContext()); err != nil {
		return nil, err
	}
	sealed, err := sealForJob(recipient, req.GetInfo(), secret)
	if err != nil {
		return nil, err
	}
	return &keyringv1.SealForWorkerResponse{Sealed: sealed}, nil
}

// SealGitHubAppToken opens the key of the App as Decrypt does, and seals an
// installation token to the job key (keyring spec §6.6). The suite reaches no
// GitHub, so the token is the one testInstallationToken names, and GitHub
// refuses what installApp did not allow.
func (k *testKeys) SealGitHubAppToken(_ context.Context, req *keyringv1.SealGitHubAppTokenRequest) (*keyringv1.SealGitHubAppTokenResponse, error) {
	permission := req.GetPermission()
	if !validSecretCall(req.GetOrganisationId(), req.GetKey(), req.GetContext(), req.GetCiphertext(), req.GetInfo()) ||
		req.GetAppId() < 1 || req.GetInstallationId() < 1 ||
		!sizeWithin(len(req.GetRepositories()), 1, maxAppRepositories) ||
		(permission != keyringv1.GitHubPermission_GIT_HUB_PERMISSION_CONTENTS_READ &&
			permission != keyringv1.GitHubPermission_GIT_HUB_PERMISSION_PACKAGES_READ) {
		return nil, invalidKeyringCall()
	}
	recipient, err := hpke.MLKEM768X25519().NewPublicKey(req.GetRecipientKey())
	if err != nil {
		return nil, invalidKeyringCall()
	}
	if err := k.beforeUnlock(); err != nil {
		return nil, err
	}
	if _, err := k.open(keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL, req.GetOrganisationId(), req.GetKey(),
		req.GetContext(), req.GetCiphertext()); err != nil {
		return nil, err
	}
	if err := k.record.sealFailure(req.GetContext()); err != nil {
		return nil, err
	}
	if !k.record.gitHubGrants(req) {
		return nil, gitHubRefused()
	}
	token := testInstallationToken(req.GetAppId(), req.GetInstallationId())
	sealed, err := sealForJob(recipient, req.GetInfo(), []byte(token))
	if err != nil {
		return nil, err
	}
	return &keyringv1.SealGitHubAppTokenResponse{
		Sealed:    sealed,
		ExpiresAt: timestamppb.New(time.Now().Add(time.Hour)),
	}, nil
}

// testInstallationToken is the installation token that the test keyring
// seals for an App and an installation, in the form that GitHub gives.
func testInstallationToken(appID, installationID int64) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "%d/%d", appID, installationID))
	return "ghs_" + hex.EncodeToString(sum[:18])
}

// validSecretCall checks the fields that both seal calls share: an
// organisation, its key, the context and the ciphertext of Encrypt, and the
// info that binds the seal to its job.
func validSecretCall(organisationID string, key *keyringv1.WrappedKey, secretContext string, ciphertext, info []byte) bool {
	return organisationID != "" && isKeyScope(organisationID) && key != nil &&
		sizeWithin(len(secretContext), 1, maxContext) &&
		sizeWithin(len(ciphertext), minCiphertext, gcmNonceSize+maxGitSecret+16) &&
		sizeWithin(len(info), 1, maxSealInfo)
}

// sealForJob seals in the base mode of HPKE with the suite of D-1007. The
// answer is the encapsulated key, then the ciphertext.
func sealForJob(recipient hpke.PublicKey, info, secret []byte) ([]byte, error) {
	return hpke.Seal(recipient, hpke.HKDFSHA256(), hpke.AES256GCM(), info, secret)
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

// gitHubRefused is the answer of keyring spec §6.4 when GitHub refuses the
// App, the installation, or a repository. No proto enum holds the reason yet.
func gitHubRefused() error {
	err := connect.NewError(connect.CodeFailedPrecondition, "github refused the App, the installation, or a repository")
	detail, packErr := connectproto.NewErrorDetail(&errdetails.ErrorInfo{Domain: "konfidence.cloud", Reason: "GITHUB_REFUSED"})
	if packErr != nil {
		return err
	}
	return err.WithDetail(detail)
}

// keyringUnavailable is the answer of a keyring that cannot seal right now,
// such as one that GitHub does not answer in time (keyring spec §6.4).
func keyringUnavailable() error {
	return connect.NewError(connect.CodeUnavailable, "the keyring cannot seal right now")
}

// unusableKey is failed_precondition without a reason (keyring spec §6.4).
func unusableKey(message string) error {
	return connect.NewError(connect.CodeFailedPrecondition, message)
}
