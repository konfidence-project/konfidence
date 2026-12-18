package signing

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"

	connect "connectrpc.com/connect/v2"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/controlplane/keyring/internal/keyfile"
)

const (
	maxContext    = 256
	maxPlaintext  = 1 << 10
	nonceSize     = 12
	tagSize       = 16
	minCiphertext = nonceSize + 1 + tagSize
	maxCiphertext = 2 << 10
)

func newGCM(key keyfile.Key) (cipher.AEAD, error) {
	block, err := aes.NewCipher(key.Secret())
	if err != nil {
		return nil, err
	}
	return cipher.NewGCM(block)
}

// Encrypt seals the plaintext with the authenticator key. The context is
// additional data, so another context cannot open the result.
func (s *Service) Encrypt(_ context.Context, req *keyringv1.EncryptRequest) (*keyringv1.EncryptResponse, error) {
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR ||
		len(req.GetContext()) < 1 || len(req.GetContext()) > maxContext ||
		len(req.GetPlaintext()) < 1 || len(req.GetPlaintext()) > maxPlaintext {
		return nil, invalidRequest()
	}
	key, ok := s.file.Lookup(keyfile.PurposeAuthenticator, "")
	if !ok {
		return nil, notFound()
	}
	gcm, err := newGCM(key)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "load the key")
	}
	nonce := make([]byte, nonceSize, nonceSize+len(req.GetPlaintext())+tagSize)
	if _, err := rand.Read(nonce); err != nil {
		return nil, connect.NewError(connect.CodeInternal, "encrypt")
	}
	sealed := gcm.Seal(nonce, nonce, req.GetPlaintext(), []byte(req.GetContext()))
	return &keyringv1.EncryptResponse{Ciphertext: sealed, KeyId: key.ID}, nil
}

// Decrypt opens a ciphertext of Encrypt for the same key and context.
func (s *Service) Decrypt(_ context.Context, req *keyringv1.DecryptRequest) (*keyringv1.DecryptResponse, error) {
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR ||
		req.GetKeyId() == "" ||
		len(req.GetContext()) < 1 || len(req.GetContext()) > maxContext ||
		len(req.GetCiphertext()) < minCiphertext || len(req.GetCiphertext()) > maxCiphertext {
		return nil, invalidRequest()
	}
	key, ok := s.file.ByID(keyfile.PurposeAuthenticator, req.GetKeyId())
	if !ok {
		return nil, notFound()
	}
	gcm, err := newGCM(key)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "load the key")
	}
	ct := req.GetCiphertext()
	plain, err := gcm.Open(nil, ct[:nonceSize], ct[nonceSize:], []byte(req.GetContext()))
	if err != nil {
		return nil, invalidRequest()
	}
	return &keyringv1.DecryptResponse{Plaintext: plain}, nil
}
