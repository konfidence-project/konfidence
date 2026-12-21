package signing

import (
	"bytes"
	"context"
	"crypto/mldsa"
	"crypto/rand"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"time"

	connect "connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/controlplane/keyring/internal/kek"
	"konfidence.cloud/controlplane/keyring/internal/keyfile"
)

const (
	maxUnlockKeys = 64
	secretSize    = 32
)

func isNotExist(err error) bool { return errors.Is(err, kek.ErrNotExist) }

// holdsKEK returns the KEK. Without one it looks for the KEK file again, and
// creates the file only when create is set and the file is still missing.
func (s *Service) holdsKEK(create bool) (*kek.KEK, error) {
	s.loadMu.Lock()
	defer s.loadMu.Unlock()
	if k := s.kek.Load(); k != nil {
		return k, nil
	}
	k, err := kek.Load(s.kekPath)
	if err != nil && !isNotExist(err) {
		return nil, failedPrecondition(err.Error())
	}
	if err == nil {
		s.kek.Store(k)
		s.log.Info("keyring kek opened", "path", s.kekPath, "kek_id", k.ID())
		return k, nil
	}
	if !create {
		return nil, failedPrecondition(err.Error())
	}
	k, created, err := kek.Create(s.kekPath)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, err.Error())
	}
	s.kek.Store(k)
	if created {
		s.log.Warn("keyring kek created", "path", s.kekPath, "kek_id", k.ID())
	} else {
		s.log.Info("keyring kek opened", "path", s.kekPath, "kek_id", k.ID())
	}
	return k, nil
}

// Unlock checks the KEK against the stored keys, or for a database without
// keys, creates the KEK and returns the keys of the key file (keyring spec
// §6.1).
func (s *Service) Unlock(_ context.Context, req *keyringv1.UnlockRequest) (*keyringv1.UnlockResponse, error) {
	if len(req.GetKeys()) > maxUnlockKeys {
		return nil, invalidRequest()
	}
	if len(req.GetKeys()) > 0 {
		return s.unlockStored(req.GetKeys())
	}
	legacy, err := s.readKeyFile()
	if err != nil {
		return nil, err
	}
	if legacy == nil && req.GetAccountsExist() {
		return nil, failedPrecondition(fmt.Sprintf(
			"the database holds accounts and no keys, and the key file %s does not exist: a new pepper would end every stored password", s.keyFilePath))
	}
	// The key file is checked above, so a failed check creates no KEK.
	k, err := s.holdsKEK(true)
	if err != nil {
		return nil, err
	}
	res := &keyringv1.UnlockResponse{KekId: k.ID()}
	for _, key := range legacy {
		stored, err := wrapKey(k, key)
		if err != nil {
			return nil, err
		}
		res.Imported = append(res.Imported, stored)
	}
	return res, nil
}

func (s *Service) unlockStored(keys []*keyringv1.StoredKey) (*keyringv1.UnlockResponse, error) {
	for _, key := range keys {
		if _, ok := purposeOf[key.GetPurpose()]; !ok || !keyfile.ValidKeyID(key.GetKey().GetKeyId()) || !kek.ValidID(key.GetKey().GetKekId()) || !validScope(key.GetOrganisationId()) {
			return nil, invalidRequest()
		}
	}
	k, err := s.holdsKEK(false)
	if err != nil {
		return nil, err
	}
	for _, key := range keys {
		w := key.GetKey()
		secretOf, err := k.Unwrap(purposeOf[key.GetPurpose()], key.GetOrganisationId(), w.GetKeyId(), w.GetWrapped())
		if err != nil {
			return nil, failedPrecondition(fmt.Sprintf(
				"key %s does not open: it was wrapped by KEK %s, and this keyring holds KEK %s", w.GetKeyId(), w.GetKekId(), k.ID()))
		}
		if key.GetAlgorithm() == keyfile.AlgorithmMLDSA65 {
			if err := checkPublicKey(key, secretOf); err != nil {
				return nil, err
			}
		}
	}
	return &keyringv1.UnlockResponse{KekId: k.ID()}, nil
}

// checkPublicKey refuses a stored key whose public key was swapped, because
// Verify would then trust a key the secret does not belong to.
func checkPublicKey(key *keyringv1.StoredKey, secret []byte) error {
	sk, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), secret)
	if err != nil {
		return connect.NewError(connect.CodeInternal, "load the key")
	}
	if !bytes.Equal(sk.PublicKey().Bytes(), key.GetPublicKey()) {
		return failedPrecondition(fmt.Sprintf("key %s: the stored public key is not the public key of the key", key.GetKey().GetKeyId()))
	}
	return nil
}

// readKeyFile returns the keys of the key file, or nil when the file does not
// exist.
func (s *Service) readKeyFile() ([]keyfile.Key, error) {
	if s.keyFilePath == "" {
		return nil, nil
	}
	if _, err := os.Stat(s.keyFilePath); errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	keys, err := keyfile.Read(s.keyFilePath)
	if err != nil {
		return nil, failedPrecondition(err.Error())
	}
	return keys, nil
}

// purposeEnum is the inverse of purposeOf.
func purposeEnum(text string) keyringv1.KeyPurpose {
	for p, t := range purposeOf {
		if t == text {
			return p
		}
	}
	return keyringv1.KeyPurpose_KEY_PURPOSE_UNSPECIFIED
}

func wrapKey(k *kek.KEK, key keyfile.Key) (*keyringv1.StoredKey, error) {
	secret := key.Secret()
	purpose := purposeEnum(key.Purpose)
	stored, err := storedKey(k, purpose, key.Organisation, key.ID, key.Algorithm, secret, key.CreatedAt)
	if err != nil {
		return nil, err
	}
	return stored, nil
}

func storedKey(k *kek.KEK, purpose keyringv1.KeyPurpose, organisationID, keyID, algorithm string, secret []byte, createdAt time.Time) (*keyringv1.StoredKey, error) {
	wrapped, err := k.Wrap(purposeOf[purpose], organisationID, keyID, secret)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "wrap the key")
	}
	stored := &keyringv1.StoredKey{
		Key:            &keyringv1.WrappedKey{KeyId: keyID, KekId: k.ID(), Wrapped: wrapped},
		Purpose:        purpose,
		OrganisationId: organisationID,
		Algorithm:      algorithm,
		CreatedAt:      timestamppb.New(createdAt),
	}
	if algorithm == keyfile.AlgorithmMLDSA65 {
		sk, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), secret)
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, "load the key")
		}
		stored.PublicKey = sk.PublicKey().Bytes()
	}
	return stored, nil
}

// CreateKey returns a new key wrapped for its scope. It stores nothing.
func (s *Service) CreateKey(_ context.Context, req *keyringv1.CreateKeyRequest) (*keyringv1.CreateKeyResponse, error) {
	algorithm, ok := algorithmOf[req.GetPurpose()]
	if !ok || !validCreateScope(req.GetPurpose(), req.GetOrganisationId()) {
		return nil, invalidRequest()
	}
	k := s.kek.Load()
	if k == nil {
		return nil, failedPrecondition("the keyring holds no KEK")
	}
	now := time.Now().UTC()
	keyID, err := keyfile.NewKeyID(now)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "create the key ID")
	}
	secret := make([]byte, secretSize)
	if _, err := rand.Read(secret); err != nil {
		return nil, connect.NewError(connect.CodeInternal, "create the key")
	}
	stored, err := storedKey(k, req.GetPurpose(), req.GetOrganisationId(), keyID, algorithm, secret, now)
	if err != nil {
		return nil, err
	}
	return &keyringv1.CreateKeyResponse{Key: stored}, nil
}

// validCreateScope follows keyring spec §4: only TOKEN, STATEMENT,
// WEBHOOK_SECRET, GIT_CREDENTIAL, and REGISTRY_CREDENTIAL belong to
// organisations, and the last three require it.
func validCreateScope(purpose keyringv1.KeyPurpose, organisationID string) bool {
	switch purpose {
	case keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT:
		return validScope(organisationID)
	case keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET, keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL,
		keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL:
		return organisationID != "" && validScope(organisationID)
	default:
		return organisationID == ""
	}
}
