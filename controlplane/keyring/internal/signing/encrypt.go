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

// validEncryptScope applies the rule of keyring spec §6: a webhook secret has
// an organisation, an authenticator secret has none.
func validEncryptScope(purpose keyringv1.KeyPurpose, organisationID string) bool {
	switch purpose {
	case keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR:
		return organisationID == ""
	case keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET:
		return organisationID != "" && validScope(organisationID)
	default:
		return false
	}
}

// Encrypt seals the plaintext with the key of the request. The context is
// additional data, so another context cannot open the result.
func (s *Service) Encrypt(_ context.Context, req *keyringv1.EncryptRequest) (*keyringv1.EncryptResponse, error) {
	if !validEncryptScope(req.GetPurpose(), req.GetOrganisationId()) ||
		len(req.GetContext()) < 1 || len(req.GetContext()) > maxContext ||
		len(req.GetPlaintext()) < 1 || len(req.GetPlaintext()) > maxPlaintext {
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
	if err := checkSealed(req.GetContext(), req.GetCiphertext()); err != nil {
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
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET ||
		!validEncryptScope(req.GetPurpose(), req.GetOrganisationId()) ||
		len(req.GetData()) < 1 || len(req.GetData()) > maxHmacSecret ||
		(len(req.GetExpectedMac()) != 0 && len(req.GetExpectedMac()) != macSize) {
		return nil, invalidRequest()
	}
	if err := checkSealed(req.GetContext(), req.GetCiphertext()); err != nil {
		return nil, err
	}
	key, err := s.unwrap(req.GetPurpose(), req.GetOrganisationId(), req.GetKey())
	if err != nil {
		return nil, err
	}
	secret, err := open(key, req.GetContext(), req.GetCiphertext())
	if err != nil {
		return nil, err
	}
	sum := mac(secret, req.GetData())
	if len(req.GetExpectedMac()) == 0 {
		return &keyringv1.HmacWithSecretResponse{Mac: sum}, nil
	}
	return &keyringv1.HmacWithSecretResponse{Matches: hmac.Equal(sum, req.GetExpectedMac())}, nil
}

func checkSealed(context string, ciphertext []byte) error {
	if len(context) < 1 || len(context) > maxContext ||
		len(ciphertext) < minCiphertext || len(ciphertext) > maxCiphertext {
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
