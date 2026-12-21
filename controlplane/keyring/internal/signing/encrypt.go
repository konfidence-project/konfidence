package signing

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/hmac"
	"crypto/rand"

	connect "connectrpc.com/connect/v2"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
)

const (
	maxContext    = 256
	maxPlaintext  = 1 << 10
	maxGitSecret  = 8 << 10
	maxHmacSecret = 1 << 20
	nonceSize     = 12
	tagSize       = 16
	minCiphertext = nonceSize + 1 + tagSize
	maxCiphertext = 2 << 10
	macSize       = 32
)

func newGCM(secret []byte) (cipher.AEAD, error) {
	block, err := aes.NewCipher(secret)
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// validEncryptScope applies the rule of keyring spec §6: a webhook secret and a Git
// credential have an organisation, an authenticator secret has none.
func validEncryptScope(purpose keyringv1.KeyPurpose, organisationID string) bool {
	switch purpose {
	case keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR:
		return organisationID == ""
	case keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET, keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL,
		keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL:
		return organisationID != "" && validScope(organisationID)
	default:
		return false
	}
}

// plaintextLimit is 8 KiB for a Git credential or a registry credential, which can hold a GitHub App
// key, and 1 KiB for every other purpose.
func plaintextLimit(purpose keyringv1.KeyPurpose) int {
	if purpose == keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL || purpose == keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL {
		return maxGitSecret
	}
	return maxPlaintext
}

// Encrypt seals the plaintext with the key of the request. The context is
// additional data, so another context cannot open the result.
func (s *Service) Encrypt(_ context.Context, req *keyringv1.EncryptRequest) (*keyringv1.EncryptResponse, error) {
	if !validEncryptScope(req.GetPurpose(), req.GetOrganisationId()) ||
		len(req.GetContext()) < 1 || len(req.GetContext()) > maxContext ||
		len(req.GetPlaintext()) < 1 || len(req.GetPlaintext()) > plaintextLimit(req.GetPurpose()) {
		return nil, invalidRequest()
	}
	secret, err := s.unwrap(req.GetPurpose(), req.GetOrganisationId(), req.GetKey())
	if err != nil {
		return nil, err
	}
	gcm, err := newGCM(secret)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "load the key")
	}
	nonce := make([]byte, nonceSize, nonceSize+len(req.GetPlaintext())+tagSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, connect.NewError(connect.CodeInternal, "encrypt")
	}
	sealed := gcm.Seal(nonce, nonce, req.GetPlaintext(), []byte(req.GetContext()))
	return &keyringv1.EncryptResponse{Ciphertext: sealed, KeyId: req.GetKey().GetKeyId()}, nil
}

// Decrypt opens a ciphertext of Encrypt for the same key and context. Only an
// authenticator secret leaves the keyring (keyring spec §6).
func (s *Service) Decrypt(_ context.Context, req *keyringv1.DecryptRequest) (*keyringv1.DecryptResponse, error) {
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR ||
		req.GetOrganisationId() != "" ||
		(req.GetKeyId() != "" && req.GetKeyId() != req.GetKey().GetKeyId()) {
		return nil, invalidRequest()
	}
	if err := checkSealed(req.GetContext(), req.GetCiphertext(), maxCiphertext); err != nil {
		return nil, err
	}
	secret, err := s.unwrap(req.GetPurpose(), "", req.GetKey())
	if err != nil {
		return nil, err
	}
	plain, err := open(secret, req.GetContext(), req.GetCiphertext())
	if err != nil {
		return nil, err
	}
	return &keyringv1.DecryptResponse{Plaintext: plain}, nil
}

// HmacWithSecret computes a MAC with a secret that Encrypt sealed, and keeps
// the secret inside the keyring.
func (s *Service) HmacWithSecret(_ context.Context, req *keyringv1.HmacWithSecretRequest) (*keyringv1.HmacWithSecretResponse, error) {
	secret, err := s.openSecret(req.GetPurpose(), req.GetOrganisationId(), req.GetKey(), req.GetContext(), req.GetCiphertext(), req.GetData())
	if err != nil {
		return nil, err
	}
	return &keyringv1.HmacWithSecretResponse{Mac: mac(secret, req.GetData())}, nil
}

// VerifyWithSecret compares a MAC in constant time and returns only the
// verdict, so a caller cannot read the MAC of data it chose.
func (s *Service) VerifyWithSecret(_ context.Context, req *keyringv1.VerifyWithSecretRequest) (*keyringv1.VerifyWithSecretResponse, error) {
	if len(req.GetExpectedMac()) != macSize {
		return nil, invalidRequest()
	}
	secret, err := s.openSecret(req.GetPurpose(), req.GetOrganisationId(), req.GetKey(), req.GetContext(), req.GetCiphertext(), req.GetData())
	if err != nil {
		return nil, err
	}
	return &keyringv1.VerifyWithSecretResponse{Matches: hmac.Equal(mac(secret, req.GetData()), req.GetExpectedMac())}, nil
}

// openSecret checks a request of the webhook secret calls and decrypts the
// secret.
func (s *Service) openSecret(purpose keyringv1.KeyPurpose, organisationID string, wrapped *keyringv1.WrappedKey, context string, ciphertext, data []byte) ([]byte, error) {
	if purpose != keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET ||
		!validEncryptScope(purpose, organisationID) ||
		len(data) < 1 || len(data) > maxHmacSecret {
		return nil, invalidRequest()
	}
	if err := checkSealed(context, ciphertext, maxCiphertext); err != nil {
		return nil, err
	}
	key, err := s.unwrap(purpose, organisationID, wrapped)
	if err != nil {
		return nil, err
	}
	return open(key, context, ciphertext)
}

func checkSealed(context string, ciphertext []byte, maxLen int) error {
	if len(context) < 1 || len(context) > maxContext ||
		len(ciphertext) < minCiphertext || len(ciphertext) > maxLen {
		return invalidRequest()
	}
	return nil
}

func open(secret []byte, context string, ciphertext []byte) ([]byte, error) {
	gcm, err := newGCM(secret)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "load the key")
	}
	plain, err := gcm.Open(nil, ciphertext[:nonceSize], ciphertext[nonceSize:], []byte(context))
	if err != nil {
		return nil, invalidRequest()
	}
	return plain, nil
}
