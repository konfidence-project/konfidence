// Package keyfile reads the key file of version 0.2.0 (keyring spec §5.4). It
// never writes, locks, renames, or deletes the file.
package keyfile

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// Purposes and algorithms as the file spells them. The file never holds a
// webhook-secret key, so none is listed.
const (
	PurposeToken     = "token"
	PurposeStatement = "statement"
	PurposePepper    = "pepper"

	PurposeLoginAddress  = "login-address"
	PurposeRecoveryCode  = "recovery-code"
	PurposeAuthenticator = "authenticator"

	AlgorithmMLDSA65 = "ML-DSA-65"
	AlgorithmHMAC    = "HMAC-SHA-256"
	AlgorithmAESGCM  = "AES-256-GCM"

	secretSize  = 32
	fileVersion = 1
)

var algorithmOf = map[string]string{
	PurposeToken:     AlgorithmMLDSA65,
	PurposeStatement: AlgorithmMLDSA65,
	PurposePepper:    AlgorithmHMAC,

	PurposeLoginAddress:  AlgorithmHMAC,
	PurposeRecoveryCode:  AlgorithmHMAC,
	PurposeAuthenticator: AlgorithmAESGCM,
}

// Key is one key of the file. Its secret never leaves through String, an
// error, or a log.
type Key struct {
	ID           string
	Purpose      string
	Organisation string // empty for the installation
	Algorithm    string
	CreatedAt    time.Time
	secret       []byte
}

// Secret returns a copy of the 32 secret bytes.
func (k Key) Secret() []byte { return append([]byte(nil), k.secret...) }

// String names the key and nothing else.
func (k Key) String() string { return k.ID }

type storedFile struct {
	Version int         `json:"version"`
	Keys    []storedKey `json:"keys"`
}

type storedKey struct {
	ID           string    `json:"id"`
	Purpose      string    `json:"purpose"`
	Organisation string    `json:"organisation_id,omitempty"`
	Algorithm    string    `json:"algorithm"`
	CreatedAt    time.Time `json:"created_at"`
	Secret       string    `json:"secret"`
}

// Resolve returns the path of the key file for the setting keyring.file. It
// returns an empty path when the default folder cannot be resolved.
func Resolve(configured string) (string, error) {
	if configured != "" {
		if !filepath.IsAbs(configured) {
			return "", fmt.Errorf("keyring.file %q must be an absolute path or empty", configured)
		}
		return filepath.Clean(configured), nil
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" || !filepath.IsAbs(base) {
		home := os.Getenv("HOME")
		if home == "" {
			// No default folder means no key file; the caller treats "" as
			// missing so a keyring with a KEK file still starts (spec §5).
			return "", nil
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "konfidence", "keyring.json"), nil
}

// Read parses the key file at path and checks it against keyring spec §5.4.
// The error names the path and the reason, never the content.
func Read(path string) ([]Key, error) {
	fail := func(format string, args ...any) error {
		return fmt.Errorf("keyring file %s: %s", path, fmt.Sprintf(format, args...))
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, fail("read: %v", unwrapPath(err))
	}
	var stored storedFile
	if err := json.Unmarshal(raw, &stored); err != nil {
		return nil, fail("content is no valid JSON of the key file")
	}
	if stored.Version != fileVersion {
		return nil, fail("unsupported version %d", stored.Version)
	}
	seen := map[string]bool{}
	scopes := map[string]bool{}
	keys := make([]Key, 0, len(stored.Keys))
	hasPepper := false
	for i, s := range stored.Keys {
		k, reason := parseKey(s)
		if reason != "" {
			return nil, fail("key %d: %s", i, reason)
		}
		if seen[k.ID] {
			return nil, fail("key %d: duplicate id", i)
		}
		seen[k.ID] = true
		// A NUL cannot occur in either part, so the pair is unambiguous.
		scope := k.Purpose + "\x00" + k.Organisation
		if scopes[scope] {
			return nil, fail("key %d: a second key for the purpose %s and the same scope", i, k.Purpose)
		}
		scopes[scope] = true
		hasPepper = hasPepper || k.Purpose == PurposePepper
		keys = append(keys, k)
	}
	if !hasPepper {
		return nil, fail("no pepper key")
	}
	return keys, nil
}

// unwrapPath drops the path of a *PathError, because the caller names it.
func unwrapPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

func parseKey(s storedKey) (Key, string) {
	if !validID(keyPrefix, s.ID) {
		return Key{}, "invalid id"
	}
	want, ok := algorithmOf[s.Purpose]
	if !ok {
		return Key{}, "unknown purpose"
	}
	if s.Algorithm != want {
		return Key{}, "algorithm does not fit the purpose"
	}
	if s.Organisation != "" && !ValidOrganisationID(s.Organisation) {
		return Key{}, "invalid organisation_id"
	}
	if s.Purpose != PurposeToken && s.Purpose != PurposeStatement && s.Organisation != "" {
		return Key{}, "this purpose belongs to the installation"
	}
	secret, err := base64.StdEncoding.DecodeString(s.Secret)
	if err != nil || len(secret) != secretSize {
		return Key{}, "secret is not 32 bytes of standard base64"
	}
	return Key{
		ID: s.ID, Purpose: s.Purpose, Organisation: s.Organisation,
		Algorithm: s.Algorithm, CreatedAt: s.CreatedAt, secret: secret,
	}, ""
}
