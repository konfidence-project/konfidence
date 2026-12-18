// Package password hashes and checks passwords (issuer spec §5.3). It keeps
// no state. The pepper is applied by the keyring, never here.
package password

import (
	"context"
	"crypto/rand"
	"crypto/subtle"
	"encoding/base64"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/crypto/argon2"
	"golang.org/x/text/unicode/norm"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
)

const (
	minLength = 15
	maxLength = 128

	memoryKiB = 64 * 1024
	passes    = 3
	lanes     = 4
	saltBytes = 16
	keyBytes  = 32

	// turnWait is how long a call waits for its turn (issuer spec §5.3). It
	// runs on the wall clock, so a test injects no clock.
	turnWait = 2 * time.Second
)

// ErrLength means the password has fewer than 15 or more than 128 code points.
var ErrLength = errors.New("password: wrong length")

// ErrBusy means no turn for hashing came free within 2 s.
var ErrBusy = errors.New("password: too many hashes at once")

// Hasher hashes and verifies passwords, at most maxParallel at a time.
type Hasher struct {
	keyring keyringv1connect.KeyringServiceClient
	turns   chan struct{}
	derived func()
}

// Option changes a hasher.
type Option func(*Hasher)

// WithDerivationHook makes the hasher call f after each Argon2id derivation,
// so a test proves how much work a login did.
func WithDerivationHook(f func()) Option {
	return func(h *Hasher) { h.derived = f }
}

// New builds a hasher. maxParallel must be at least 1.
func New(keyring keyringv1connect.KeyringServiceClient, maxParallel int, opts ...Option) *Hasher {
	h := &Hasher{keyring: keyring, turns: make(chan struct{}, max(maxParallel, 1))}
	for _, opt := range opts {
		opt(h)
	}
	return h
}

// derive is the one place that runs Argon2id.
func (h *Hasher) derive(password, salt []byte) []byte {
	sum := argon2.IDKey(password, salt, passes, memoryKiB, lanes, keyBytes)
	if h.derived != nil {
		h.derived()
	}
	return sum
}

// Turn waits up to 2 s for a turn. The caller holds the turn until it calls
// release, and Hash and Verify run only while the caller holds one.
func (h *Hasher) Turn(ctx context.Context) (release func(), err error) {
	// A free turn goes first, so a cancelled context never hides one.
	select {
	case h.turns <- struct{}{}:
		return h.release, nil
	default:
	}
	timer := time.NewTimer(turnWait)
	defer timer.Stop()
	select {
	case h.turns <- struct{}{}:
		return h.release, nil
	case <-timer.C:
		return nil, ErrBusy
	case <-ctx.Done():
		return nil, ctx.Err()
	}
}

func (h *Hasher) release() { <-h.turns }

// Hash returns the PHC string of a new password. The caller holds a turn.
func (h *Hasher) Hash(ctx context.Context, password string) (string, error) {
	normal := norm.NFC.String(password)
	if n := utf8.RuneCountInString(normal); n < minLength || n > maxLength {
		return "", ErrLength
	}
	salt := make([]byte, saltBytes)
	if _, err := rand.Read(salt); err != nil {
		return "", fmt.Errorf("password: draw salt: %w", err)
	}
	sum := h.derive([]byte(normal), salt)
	res, err := h.keyring.Hmac(ctx, &keyringv1.HmacRequest{Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER, Data: sum})
	if err != nil {
		return "", fmt.Errorf("password: apply pepper: %w", err)
	}
	return encode(salt, res.GetMac(), res.GetKeyId()), nil
}

// Verify checks a password against a stored PHC string. An empty or
// unreadable stored string does the same work against a dummy hash and
// answers false. The caller holds a turn.
func (h *Hasher) Verify(ctx context.Context, password, stored string) (bool, error) {
	normal := []byte(norm.NFC.String(password))
	salt, mac, keyID, ok := decode(stored)
	if !ok {
		// The dummy has a fixed salt and asks the keyring for the current key,
		// so an unknown address costs what a known one costs.
		salt, mac, keyID = make([]byte, saltBytes), make([]byte, keyBytes), ""
	}
	sum := h.derive(normal, salt)
	res, err := h.keyring.Hmac(ctx, &keyringv1.HmacRequest{Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER, KeyId: keyID, Data: sum})
	if err != nil {
		return false, fmt.Errorf("password: apply pepper: %w", err)
	}
	return subtle.ConstantTimeCompare(res.GetMac(), mac) == 1 && ok, nil
}

var b64 = base64.RawStdEncoding

func encode(salt, mac []byte, keyID string) string {
	return fmt.Sprintf("$argon2id$v=19$m=%d,t=%d,p=%d,keyid=%s$%s$%s",
		memoryKiB, passes, lanes, b64.EncodeToString([]byte(keyID)), b64.EncodeToString(salt), b64.EncodeToString(mac))
}

func decode(stored string) (salt, mac []byte, keyID string, ok bool) {
	parts := strings.Split(stored, "$")
	if len(parts) != 6 || parts[0] != "" || parts[1] != "argon2id" || parts[2] != "v=19" {
		return nil, nil, "", false
	}
	params := strings.Split(parts[3], ",")
	want := []string{"m=" + strconv.Itoa(memoryKiB), "t=" + strconv.Itoa(passes), "p=" + strconv.Itoa(lanes)}
	if len(params) != 4 || params[0] != want[0] || params[1] != want[1] || params[2] != want[2] || !strings.HasPrefix(params[3], "keyid=") {
		return nil, nil, "", false
	}
	id, err := b64.DecodeString(strings.TrimPrefix(params[3], "keyid="))
	if err != nil || len(id) == 0 {
		return nil, nil, "", false
	}
	salt, err = b64.DecodeString(parts[4])
	if err != nil || len(salt) != saltBytes {
		return nil, nil, "", false
	}
	mac, err = b64.DecodeString(parts[5])
	if err != nil || len(mac) == 0 {
		return nil, nil, "", false
	}
	return salt, mac, string(id), true
}
