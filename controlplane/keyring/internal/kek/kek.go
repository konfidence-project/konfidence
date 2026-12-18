// Package kek holds the key encryption key of the keyring: the file that
// stores it, its ID, and the wrapping of the other keys (keyring spec §5).
package kek

import (
	"container/list"
	"crypto/aes"
	"crypto/cipher"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

const (
	keySize       = 32
	nonceSize     = 12
	tagSize       = 16
	wrapVersion   = "konfidence.keyring.wrap.v1"
	idDomain      = "konfidence.keyring.kek-id.v1"
	maxCached     = 1024
	settingKey    = "keyring.kek.file"
	WrappedLength = nonceSize + keySize + tagSize
)

// ErrNotExist reports that the KEK file does not exist. The keyring starts
// without a KEK then.
var ErrNotExist = errors.New("kek file does not exist")

// Resolve returns the path of the KEK file for the setting keyring.kek.file.
func Resolve(configured string) (string, error) {
	if configured != "" {
		if !filepath.IsAbs(configured) {
			return "", fmt.Errorf("%s %q must be an absolute path or empty", settingKey, configured)
		}
		return filepath.Clean(configured), nil
	}
	base := os.Getenv("XDG_CONFIG_HOME")
	if base == "" || !filepath.IsAbs(base) {
		home := os.Getenv("HOME")
		if home == "" {
			return "", fmt.Errorf("%s is empty, and neither XDG_CONFIG_HOME nor HOME is set", settingKey)
		}
		base = filepath.Join(home, ".config")
	}
	return filepath.Join(base, "konfidence", "keyring.kek"), nil
}

// KEK wraps and unwraps keys. It is safe for concurrent use.
type KEK struct {
	key  []byte
	aead cipher.AEAD
	id   string

	mu    sync.Mutex
	order *list.List // front is the most recently used entry
	cache map[string]*list.Element
}

type entry struct {
	request string
	key     []byte
}

func newKEK(raw []byte) (*KEK, error) {
	block, err := aes.NewCipher(raw)
	if err != nil {
		return nil, errors.New("invalid key")
	}
	aead, err := cipher.NewGCM(block)
	if err != nil {
		return nil, errors.New("invalid key")
	}
	h := sha256.New()
	h.Write([]byte(idDomain))
	h.Write(raw)
	return &KEK{
		key:   raw,
		aead:  aead,
		id:    "kek_" + hex.EncodeToString(h.Sum(nil)[:8]),
		order: list.New(),
		cache: make(map[string]*list.Element),
	}, nil
}

// ID returns the KEK ID.
func (k *KEK) ID() string { return k.id }

// Load reads and checks the KEK file. A missing file returns ErrNotExist.
// Errors name the path and the reason, never the content.
func Load(path string) (*KEK, error) {
	info, err := os.Stat(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("kek file %s: %w", path, ErrNotExist)
		}
		return nil, fmt.Errorf("kek file %s: cannot read: %w", path, unwrapPath(err))
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("kek file %s: not a regular file", path)
	}
	if perm := info.Mode().Perm(); perm&0o007 != 0 {
		return nil, fmt.Errorf("kek file %s: accessible by others (mode %04o)", path, perm)
	}
	content, err := os.ReadFile(path)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, fmt.Errorf("kek file %s: %w", path, ErrNotExist)
		}
		return nil, fmt.Errorf("kek file %s: cannot read: %w", path, unwrapPath(err))
	}
	raw, err := decode(content)
	if err != nil {
		return nil, fmt.Errorf("kek file %s: %w", path, err)
	}
	k, err := newKEK(raw)
	if err != nil {
		return nil, fmt.Errorf("kek file %s: %w", path, err)
	}
	return k, nil
}

func decode(content []byte) ([]byte, error) {
	text := strings.TrimSuffix(string(content), "\n")
	raw, err := base64.StdEncoding.Strict().DecodeString(text)
	if err != nil || len(raw) != keySize {
		return nil, errors.New("does not hold 32 bytes in standard base64 on one line")
	}
	return raw, nil
}

// Create writes a new random KEK to path without replacing a file. When
// another process created the file first, it reads that file and reports
// created as false. A failed write leaves no file behind.
func Create(path string) (k *KEK, created bool, err error) {
	raw := make([]byte, keySize)
	if _, err = rand.Read(raw); err != nil {
		return nil, false, fmt.Errorf("kek file %s: random: %w", path, err)
	}
	dir := filepath.Dir(path)
	if err = os.MkdirAll(dir, 0o700); err != nil {
		return nil, false, fmt.Errorf("kek file %s: create folder: %w", path, unwrapPath(err))
	}
	// CreateTemp opens with 0600, so the KEK is never readable by others.
	tmp, err := os.CreateTemp(dir, filepath.Base(path)+".tmp-*")
	if err != nil {
		return nil, false, fmt.Errorf("kek file %s: write: %w", path, unwrapPath(err))
	}
	defer func() {
		_ = tmp.Close() // already closed on the success path
		_ = os.Remove(tmp.Name())
	}()
	if _, err = tmp.WriteString(base64.StdEncoding.EncodeToString(raw) + "\n"); err != nil {
		return nil, false, fmt.Errorf("kek file %s: write: %w", path, unwrapPath(err))
	}
	if err = tmp.Sync(); err != nil {
		return nil, false, fmt.Errorf("kek file %s: sync: %w", path, unwrapPath(err))
	}
	if err = tmp.Close(); err != nil {
		return nil, false, fmt.Errorf("kek file %s: close: %w", path, unwrapPath(err))
	}
	// A link fails when the name exists, so a file of another process stays.
	if err = os.Link(tmp.Name(), path); err != nil {
		if errors.Is(err, fs.ErrExist) {
			k, err = Load(path)
			return k, false, err
		}
		return nil, false, fmt.Errorf("kek file %s: link: %w", path, unwrapPath(err))
	}
	if err = syncDir(dir); err != nil {
		// Without a durable name, a crash could drop the file after the
		// caller stored keys wrapped by it. This call created the name, so it
		// removes only that.
		_ = os.Remove(path)
		return nil, false, fmt.Errorf("kek file %s: sync folder: %w", path, unwrapPath(err))
	}
	k, err = newKEK(raw)
	if err != nil {
		return nil, false, fmt.Errorf("kek file %s: %w", path, err)
	}
	return k, true, nil
}

// RemoveLeftovers deletes the temporary files that an earlier Create left in
// the folder of the KEK file after a crash.
func RemoveLeftovers(path string) error {
	matches, err := filepath.Glob(filepath.Join(filepath.Dir(path), globEscape(filepath.Base(path))+".tmp-*"))
	if err != nil {
		return fmt.Errorf("kek file %s: find leftover files: %w", path, err)
	}
	for _, m := range matches {
		if err := os.Remove(m); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("kek file %s: remove leftover file: %w", path, unwrapPath(err))
		}
	}
	return nil
}

func globEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, "*", `\*`, "?", `\?`, "[", `\[`).Replace(s)
}

// ValidID reports whether id has the form kek_ plus 16 lowercase hex digits.
func ValidID(id string) bool {
	hexPart, ok := strings.CutPrefix(id, "kek_")
	if !ok || len(hexPart) != 16 {
		return false
	}
	for i := 0; i < len(hexPart); i++ {
		c := hexPart[i]
		if (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

func syncDir(dir string) error {
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	defer func() { _ = d.Close() }() // read-only handle, Sync reports the failure
	return d.Sync()
}

// unwrapPath drops the path of a *PathError, so the message names it once.
func unwrapPath(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

// aad builds the additional data of keyring spec §5.3.
func (k *KEK) aad(purpose, organisation, keyID string) []byte {
	return []byte(strings.Join([]string{wrapVersion, purpose, organisation, keyID, k.id}, "\n"))
}

// Wrap seals a 32 byte key for one purpose, one scope, and one key ID. The
// scope is the organisation ID, or empty for the installation.
func (k *KEK) Wrap(purpose, organisation, keyID string, key []byte) ([]byte, error) {
	if len(key) != keySize {
		return nil, errors.New("wrap: key must hold 32 bytes")
	}
	nonce := make([]byte, nonceSize, WrappedLength)
	if _, err := rand.Read(nonce); err != nil {
		return nil, fmt.Errorf("wrap: random: %w", err)
	}
	return k.aead.Seal(nonce, nonce, key, k.aad(purpose, organisation, keyID)), nil
}

// Unwrap opens a wrapped key. It fails for any other purpose, scope, or key
// ID than the ones of the wrapping. The returned slice belongs to the caller.
func (k *KEK) Unwrap(purpose, organisation, keyID string, wrapped []byte) ([]byte, error) {
	if len(wrapped) != WrappedLength {
		return nil, errors.New("unwrap: wrapped key has the wrong length")
	}
	// Length prefixes keep two different requests from sharing one string.
	request := fmt.Sprintf("%d:%s|%d:%s|%d:%s|%s|%s",
		len(purpose), purpose, len(organisation), organisation, len(keyID), keyID, k.id, wrapped)

	k.mu.Lock()
	if el, ok := k.cache[request]; ok {
		k.order.MoveToFront(el)
		out := append([]byte(nil), el.Value.(*entry).key...)
		k.mu.Unlock()
		return out, nil
	}
	k.mu.Unlock()

	key, err := k.aead.Open(nil, wrapped[:nonceSize], wrapped[nonceSize:], k.aad(purpose, organisation, keyID))
	if err != nil {
		return nil, errors.New("unwrap: the key does not belong to this KEK, purpose, scope, and key ID")
	}

	k.mu.Lock()
	defer k.mu.Unlock()
	if _, ok := k.cache[request]; !ok {
		k.cache[request] = k.order.PushFront(&entry{request: request, key: append([]byte(nil), key...)})
		for k.order.Len() > maxCached {
			last := k.order.Back()
			e := last.Value.(*entry)
			clear(e.key)
			delete(k.cache, e.request)
			k.order.Remove(last)
		}
	}
	return key, nil
}
