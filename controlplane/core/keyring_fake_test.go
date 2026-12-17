package core_test

import (
	"bytes"
	"context"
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
// scopes and purposes share no key.

type testKeyringConfig struct{}

const (
	testSigningKeyID = "key_01kcnq8h00e4vtx2m9c7r5b3wd"
	testPepperKeyID  = "key_01kcnq8h00f6ysz4p1d8t7a2xe"

	maxSignPayload = 64 << 10
	maxHmacData    = 1 << 10
)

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
			keyringv1connect.RegisterKeyringServiceHandler(env.Internal, &testKeys{
				record: record,
				key:    key,
				pepper: bytes.Repeat([]byte{9}, 32),
			})
			return runtime.HandlersOnly(), nil
		})
}

type testKeys struct {
	record *keyringRecord
	key    *mldsa.PrivateKey
	pepper []byte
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
	size := len(req.GetData())
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER || size < 1 || size > maxHmacData {
		return nil, invalidKeyringCall()
	}
	if id := req.GetKeyId(); id != "" && id != testPepperKeyID {
		return nil, apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "no such key")
	}
	mac := hmac.New(sha256.New, k.pepper)
	mac.Write(req.GetData())
	return &keyringv1.HmacResponse{Mac: mac.Sum(nil), KeyId: testPepperKeyID}, nil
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
