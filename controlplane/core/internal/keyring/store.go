package keyring

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/protobuf/types/known/timestamppb"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// Store is the database as the package needs it: reads anywhere, and a
// transaction for the one insert of a key.
type Store interface {
	db.Reader
	InTx(ctx context.Context, opts db.TxOptions, fn func(ctx context.Context, tx db.Tx) error) error
}

// purposeTexts holds the text of each purpose in the column purpose (keyring
// spec §5.4).
var purposeTexts = map[keyringv1.KeyPurpose]string{
	keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN:          "token",
	keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT:      "statement",
	keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER:         "pepper",
	keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS:  "login-address",
	keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE:  "recovery-code",
	keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR:  "authenticator",
	keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET: "webhook-secret",
	keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL: "git-credential",
}

func purposeText(p keyringv1.KeyPurpose) (string, bool) {
	t, ok := purposeTexts[p]
	return t, ok
}

func purposeOf(text string) keyringv1.KeyPurpose {
	for p, t := range purposeTexts {
		if t == text {
			return p
		}
	}
	return keyringv1.KeyPurpose_KEY_PURPOSE_UNSPECIFIED
}

func nullUUID(id *uuid.UUID) uuid.NullUUID {
	if id == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *id, Valid: true}
}

// parseOrganisation turns an organisation_id of a request into a scope. An
// empty text is the installation.
func parseOrganisation(text string) (uuid.NullUUID, error) {
	if text == "" {
		return uuid.NullUUID{}, nil
	}
	id, err := publicid.Parse(publicid.Organisation, text)
	if err != nil {
		return uuid.NullUUID{}, err
	}
	return uuid.NullUUID{UUID: id, Valid: true}, nil
}

func organisationText(id uuid.NullUUID) string {
	if !id.Valid {
		return ""
	}
	return publicid.Format(publicid.Organisation, id.UUID)
}

func wrappedOf(k KeyringKey) *keyringv1.WrappedKey {
	return &keyringv1.WrappedKey{KeyId: k.KeyID, KekId: k.KekID, Wrapped: k.WrappedKey}
}

func storedOf(k KeyringKey) *keyringv1.StoredKey {
	s := &keyringv1.StoredKey{
		Key:            wrappedOf(k),
		Purpose:        purposeOf(k.Purpose),
		OrganisationId: organisationText(k.OrganisationID),
		Algorithm:      k.Algorithm,
		PublicKey:      k.PublicKey,
	}
	if k.CreatedAt.Valid {
		s.CreatedAt = timestamppb.New(k.CreatedAt.Time)
	}
	return s
}

// readKeys returns the keys of the installation. Keys of organisations stay
// out: Unlock refuses more than 64 keys (keyring spec §7.1, D-765).
func readKeys(ctx context.Context, r db.Reader) ([]KeyringKey, error) {
	keys, err := New(r).ListInstallationKeys(ctx)
	if err != nil {
		return nil, fmt.Errorf("keyring: list keys: %w", err)
	}
	return keys, nil
}

// findByScope returns the key of a purpose and a scope, or false.
func findByScope(ctx context.Context, r db.Reader, purpose string, org uuid.NullUUID) (KeyringKey, bool, error) {
	k, err := New(r).GetKeyByScope(ctx, GetKeyByScopeParams{Purpose: purpose, OrganisationID: org})
	if errors.Is(err, pgx.ErrNoRows) {
		return KeyringKey{}, false, nil
	}
	if err != nil {
		return KeyringKey{}, false, fmt.Errorf("keyring: get key of scope: %w", err)
	}
	return k, true, nil
}

// findByKeyID returns the key with the ID, or false.
func findByKeyID(ctx context.Context, r db.Reader, keyID string) (KeyringKey, bool, error) {
	k, err := New(r).GetKeyByKeyID(ctx, keyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return KeyringKey{}, false, nil
	}
	if err != nil {
		return KeyringKey{}, false, fmt.Errorf("keyring: get key by ID: %w", err)
	}
	return k, true, nil
}

// storeKey stores a key and reports whether the table took it. The table
// refuses a key whose ID, or whose purpose and scope, exist (keyring spec
// §7.2).
func storeKey(ctx context.Context, tx db.Tx, s *keyringv1.StoredKey) (bool, error) {
	purpose, ok := purposeText(s.GetPurpose())
	if !ok {
		return false, fmt.Errorf("keyring: key %s has purpose %s", s.GetKey().GetKeyId(), s.GetPurpose())
	}
	org, err := parseOrganisation(s.GetOrganisationId())
	if err != nil {
		return false, fmt.Errorf("keyring: key %s has an organisation that is no public ID", s.GetKey().GetKeyId())
	}
	var createdAt pgtype.Timestamptz
	if s.GetCreatedAt() != nil {
		createdAt = pgtype.Timestamptz{Time: s.GetCreatedAt().AsTime(), Valid: true}
	}
	n, err := New(tx).InsertKey(ctx, InsertKeyParams{
		KeyID:          s.GetKey().GetKeyId(),
		Purpose:        purpose,
		OrganisationID: org,
		Algorithm:      s.GetAlgorithm(),
		KekID:          s.GetKey().GetKekId(),
		WrappedKey:     s.GetKey().GetWrapped(),
		PublicKey:      s.GetPublicKey(),
		CreatedAt:      createdAt,
	})
	if err != nil {
		return false, fmt.Errorf("keyring: insert key %s: %w", s.GetKey().GetKeyId(), err)
	}
	return n == 1, nil
}

// PublicKey is a public key of the table.
type PublicKey struct {
	KeyID     string
	Purpose   keyringv1.KeyPurpose
	Algorithm string
	Key       []byte
}

// PublicKeys returns the public keys of a scope, oldest first. A scope
// without a key gives an empty list (keyring spec §7). The core reads them
// itself and never asks the keyring (D-768).
func PublicKeys(ctx context.Context, r db.Reader, organisationID uuid.NullUUID) ([]PublicKey, error) {
	rows, err := New(r).ListPublicKeys(ctx, organisationID)
	if err != nil {
		return nil, fmt.Errorf("keyring: list public keys: %w", err)
	}
	keys := make([]PublicKey, 0, len(rows))
	for _, row := range rows {
		keys = append(keys, PublicKey{KeyID: row.KeyID, Purpose: purposeOf(row.Purpose), Algorithm: row.Algorithm, Key: row.PublicKey})
	}
	return keys, nil
}
