// Package keyfile owns the key file of the keyring: its lock, its content, and
// every write (keyring spec §4 and §5).
package keyfile

import (
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"
)

// Purposes and algorithms as the file spells them.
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

// installationPurposes have one key per installation, created at the start.
// The order is the order in a new file.
var installationPurposes = []string{
	PurposePepper, PurposeLoginAddress, PurposeRecoveryCode, PurposeAuthenticator,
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

// File is an open and locked key file.
type File struct {
	path string
	lock *os.File
	now  func() time.Time

	mu   sync.Mutex
	keys []Key
}

// Resolve returns the path of the key file for the setting keyring.file.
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
			return "", errors.New("keyring.file is empty, and neither XDG_CONFIG_HOME nor HOME is set")
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "konfidence", "keyring.json"), nil
}

// Open locks the file and reads it. Without a file it creates one with a new
// pepper. A failed Open releases the lock and leaves the file as it was.
func Open(path string, log *slog.Logger) (*File, error) {
	if log == nil {
		log = slog.New(slog.DiscardHandler)
	}
	f := &File{path: path, now: time.Now}
	if err := f.open(log); err != nil {
		if f.lock != nil {
			_ = f.lock.Close()
		}
		return nil, err
	}
	return f, nil
}

func (f *File) open(log *slog.Logger) error {
	dir := filepath.Dir(f.path)
	if info, err := os.Stat(dir); err == nil {
		if !info.IsDir() {
			return f.fail("%s is no folder", dir)
		}
		if info.Mode().Perm()&0o002 != 0 {
			return f.fail("folder %s is writable by others (mode %04o)", dir, info.Mode().Perm())
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return f.fail("stat folder: %v", unwrapPath(err))
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return f.fail("create folder: %v", unwrapPath(err))
	}

	lock, err := os.OpenFile(f.path+".lock", os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return f.fail("open lock file: %v", unwrapPath(err))
	}
	f.lock = lock
	if err := syscall.Flock(int(lock.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return f.fail("another keyring holds the lock %s.lock", f.path)
	}

	f.removeLeftovers()

	info, err := os.Stat(f.path)
	switch {
	case errors.Is(err, fs.ErrNotExist):
		return f.create(log)
	case err != nil:
		return f.fail("stat: %v", unwrapPath(err))
	case info.Mode().Perm()&0o007 != 0:
		return f.fail("file is accessible by others (mode %04o)", info.Mode().Perm())
	}
	if err := f.read(); err != nil {
		return err
	}
	if err := f.addMissing(log); err != nil {
		return err
	}
	log.Info("keyring file opened", "path", f.path)
	return nil
}

// addMissing stores the installation keys that a file of an older version
// lacks. A key that cannot be stored fails the start.
func (f *File) addMissing(log *slog.Logger) error {
	next := append([]Key(nil), f.keys...)
	var added []Key
	for _, purpose := range installationPurposes {
		if _, ok := f.lookup(purpose, ""); ok {
			continue
		}
		k, err := f.newKey(purpose, "")
		if err != nil {
			return err
		}
		next = append(next, k)
		added = append(added, k)
	}
	if len(added) == 0 {
		return nil
	}
	err := f.write(next)
	if err != nil && !errors.Is(err, errFolderNotSynced) {
		return err
	}
	// The file on disk holds the new keys once the rename is done, even when the
	// folder sync fails after it. The backup is out of date either way.
	for _, k := range added {
		log.Warn("keyring key created", "purpose", k.Purpose, "key_id", k.ID)
	}
	if err != nil {
		return err
	}
	f.keys = next
	return nil
}

func (f *File) create(log *slog.Logger) error {
	var keys []Key
	for _, purpose := range installationPurposes {
		k, err := f.newKey(purpose, "")
		if err != nil {
			return err
		}
		keys = append(keys, k)
	}
	if err := f.write(keys); err != nil {
		return err
	}
	f.keys = keys
	log.Warn("keyring file created", "path", f.path)
	return nil
}

// fail names the path and the reason, and no content of the file.
func (f *File) fail(format string, args ...any) error {
	return fmt.Errorf("keyring file %s: %s", f.path, fmt.Sprintf(format, args...))
}

// unwrapPath drops the path of a *PathError, because fail names it already.
func unwrapPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

func (f *File) read() error {
	raw, err := os.ReadFile(f.path)
	if err != nil {
		return f.fail("read: %v", unwrapPath(err))
	}
	var stored storedFile
	if err := json.Unmarshal(raw, &stored); err != nil {
		return f.fail("content is no valid JSON of the key file")
	}
	if stored.Version != fileVersion {
		return f.fail("unsupported version %d", stored.Version)
	}
	seen := map[string]bool{}
	var keys []Key
	hasPepper := false
	for i, s := range stored.Keys {
		k, reason := parseKey(s)
		if reason != "" {
			return f.fail("key %d: %s", i, reason)
		}
		if seen[k.ID] {
			return f.fail("key %d: duplicate id", i)
		}
		seen[k.ID] = true
		hasPepper = hasPepper || k.Purpose == PurposePepper
		keys = append(keys, k)
	}
	if !hasPepper {
		return f.fail("no pepper key")
	}
	f.keys = keys
	return nil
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

func (f *File) newKey(purpose, organisation string) (Key, error) {
	now := f.now().UTC().Truncate(time.Second)
	id, err := NewKeyID(now)
	if err != nil {
		return Key{}, f.fail("create key: %v", err)
	}
	secret := make([]byte, secretSize)
	if _, err := rand.Read(secret); err != nil {
		return Key{}, f.fail("create key: read random")
	}
	return Key{
		ID: id, Purpose: purpose, Organisation: organisation,
		Algorithm: algorithmOf[purpose], CreatedAt: now, secret: secret,
	}, nil
}

// Lookup returns the current key of a purpose and scope, if there is one.
func (f *File) Lookup(purpose, organisation string) (Key, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	return f.lookup(purpose, organisation)
}

func (f *File) lookup(purpose, organisation string) (Key, bool) {
	for i := len(f.keys) - 1; i >= 0; i-- {
		k := f.keys[i]
		if k.Purpose == purpose && k.Organisation == organisation {
			return k, true
		}
	}
	return Key{}, false
}

// Keys returns every key of a purpose and scope.
func (f *File) Keys(purpose, organisation string) []Key {
	f.mu.Lock()
	defer f.mu.Unlock()
	var out []Key
	for _, k := range f.keys {
		if k.Purpose == purpose && k.Organisation == organisation {
			out = append(out, k)
		}
	}
	return out
}

// ByID returns the key of a purpose with this ID.
func (f *File) ByID(purpose, id string) (Key, bool) {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, k := range f.keys {
		if k.Purpose == purpose && k.ID == id {
			return k, true
		}
	}
	return Key{}, false
}

// Ensure returns the key of a scope. It creates the key when there is none,
// and returns it only after the file holds it on disk.
func (f *File) Ensure(purpose, organisation string) (Key, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if k, ok := f.lookup(purpose, organisation); ok {
		return k, nil
	}
	k, err := f.newKey(purpose, organisation)
	if err != nil {
		return Key{}, err
	}
	next := append(append([]Key(nil), f.keys...), k)
	if err := f.write(next); err != nil {
		return Key{}, err
	}
	f.keys = next
	return k, nil
}

// write replaces the file through a new file in the same folder, so a failure
// leaves the old file as it was.
func (f *File) write(keys []Key) (err error) {
	stored := storedFile{Version: fileVersion, Keys: make([]storedKey, 0, len(keys))}
	for _, k := range keys {
		stored.Keys = append(stored.Keys, storedKey{
			ID: k.ID, Purpose: k.Purpose, Organisation: k.Organisation,
			Algorithm: k.Algorithm, CreatedAt: k.CreatedAt,
			Secret: base64.StdEncoding.EncodeToString(k.secret),
		})
	}
	content, err := json.MarshalIndent(stored, "", "  ")
	if err != nil {
		return f.fail("encode")
	}

	dir := filepath.Dir(f.path)
	// Opened before the rename, so a folder that cannot be synced fails the write
	// while the old file is still in place.
	d, err := os.Open(dir)
	if err != nil {
		return f.fail("open folder: %v", unwrapPath(err))
	}
	defer func() { _ = d.Close() }() // read-only handle, Sync below reports the failure
	// CreateTemp opens with 0600, so the secrets are never readable by others.
	tmp, err := os.CreateTemp(dir, filepath.Base(f.path)+tmpInfix+"*")
	if err != nil {
		return f.fail("write: %v", unwrapPath(err))
	}
	defer func() {
		if err != nil {
			_ = tmp.Close()
			_ = os.Remove(tmp.Name())
		}
	}()
	if _, err = tmp.Write(content); err != nil {
		return f.fail("write: %v", unwrapPath(err))
	}
	if err = tmp.Sync(); err != nil {
		return f.fail("sync: %v", unwrapPath(err))
	}
	if err = tmp.Close(); err != nil {
		return f.fail("close: %v", unwrapPath(err))
	}
	if err = os.Rename(tmp.Name(), f.path); err != nil {
		return f.fail("rename: %v", unwrapPath(err))
	}
	if err = d.Sync(); err != nil {
		return fmt.Errorf("%w: %w", errFolderNotSynced, f.fail("sync folder: %v", unwrapPath(err)))
	}
	return nil
}

// errFolderNotSynced marks a write whose rename is done but whose folder sync
// failed: the file holds the new keys, which a caller may have to report.
var errFolderNotSynced = errors.New("the new file is in place, the folder is not synced")

const tmpInfix = ".tmp-"

// removeLeftovers deletes the new files that a failed write left behind.
func (f *File) removeLeftovers() {
	matches, err := filepath.Glob(f.path + tmpInfix + "*")
	if err != nil {
		return
	}
	for _, m := range matches {
		if strings.HasSuffix(m, ".lock") {
			continue
		}
		_ = os.Remove(m)
	}
}

// Close releases the lock. It leaves the lock file in place, because two
// processes could otherwise lock two different files.
func (f *File) Close() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.lock == nil {
		return nil
	}
	err := f.lock.Close()
	f.lock = nil
	return err
}
