// Package authenticator creates and checks one-time code secrets and the
// recovery codes (issuer spec §5.3, RFC 6238). It keeps no state.
package authenticator

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha1" //nolint:gosec // RFC 6238 names HMAC-SHA-1 (issuer spec §5).
	"crypto/subtle"
	"encoding/base32"
	"encoding/binary"
	"fmt"
	"math/big"
	"strings"
	"time"

	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
)

const (
	secretBytes   = 20
	stepSeconds   = 30
	digits        = 6
	recoveryCount = 10
	recoveryChars = 8
	// recoveryAlphabet leaves out 0, 1, i, l, and o, which look alike.
	recoveryAlphabet = "23456789abcdefghjkmnpqrstuvwxyz"
)

var base32NoPad = base32.StdEncoding.WithPadding(base32.NoPadding)

// Authenticators creates secrets and checks codes.
type Authenticators struct {
	keyring keyringv1connect.KeyringServiceClient
	now     func() time.Time
}

// New builds the service. now is the clock of the issuer.
func New(keyring keyringv1connect.KeyringServiceClient, now func() time.Time) *Authenticators {
	return &Authenticators{keyring: keyring, now: now}
}

// Create draws a secret and returns it encrypted, as the key for the person,
// and as the otpauth URI.
func (a *Authenticators) Create(ctx context.Context, accountID, email string) (secret *issuerv1.EncryptedSecret, key, uri string, err error) {
	raw := make([]byte, secretBytes)
	if _, err := rand.Read(raw); err != nil {
		return nil, "", "", fmt.Errorf("authenticator: draw secret: %w", err)
	}
	res, err := a.keyring.Encrypt(ctx, &keyringv1.EncryptRequest{
		Purpose:   keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
		Context:   accountID,
		Plaintext: raw,
	})
	if err != nil {
		return nil, "", "", fmt.Errorf("authenticator: encrypt secret: %w", err)
	}
	key = base32NoPad.EncodeToString(raw)
	uri = "otpauth://totp/Konfidence:" + percentEncode(email) + "?secret=" + key + "&issuer=Konfidence"
	return &issuerv1.EncryptedSecret{Ciphertext: res.GetCiphertext(), KeyId: res.GetKeyId()}, key, uri, nil
}

// Check decrypts the secret and compares the code with the step of now and
// the steps next to it. It returns the matching step, the latest one if
// several match.
func (a *Authenticators) Check(ctx context.Context, accountID string, secret *issuerv1.EncryptedSecret, code string) (step int64, ok bool, err error) {
	res, err := a.keyring.Decrypt(ctx, &keyringv1.DecryptRequest{
		Purpose:    keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR,
		KeyId:      secret.GetKeyId(),
		Context:    accountID,
		Ciphertext: secret.GetCiphertext(),
	})
	if err != nil {
		return 0, false, fmt.Errorf("authenticator: decrypt secret: %w", err)
	}
	if len(code) != digits {
		return 0, false, nil
	}
	current := a.now().Unix() / stepSeconds
	// All three steps are compared, so the time does not tell which matched.
	for _, s := range []int64{current - 1, current, current + 1} {
		if subtle.ConstantTimeCompare([]byte(totp(res.GetPlaintext(), s)), []byte(code)) == 1 {
			step, ok = s, true
		}
	}
	return step, ok, nil
}

func totp(secret []byte, step int64) string {
	var counter [8]byte
	binary.BigEndian.PutUint64(counter[:], uint64(step))
	mac := hmac.New(sha1.New, secret)
	mac.Write(counter[:])
	sum := mac.Sum(nil)
	offset := sum[len(sum)-1] & 0x0f
	value := binary.BigEndian.Uint32(sum[offset:offset+4]) & 0x7fffffff
	return fmt.Sprintf("%0*d", digits, value%1_000_000)
}

// NewRecoveryCodes draws 10 codes in the shown form xxxx-xxxx and their hashes.
func (a *Authenticators) NewRecoveryCodes(ctx context.Context, accountID string) (codes []string, hashes []*issuerv1.RecoveryCodeHash, err error) {
	for range recoveryCount {
		plain, err := drawRecoveryCode()
		if err != nil {
			return nil, nil, err
		}
		hash, err := a.HashRecoveryCode(ctx, accountID, plain)
		if err != nil {
			return nil, nil, err
		}
		codes = append(codes, plain[:4]+"-"+plain[4:])
		hashes = append(hashes, hash)
	}
	return codes, hashes, nil
}

func drawRecoveryCode() (string, error) {
	var b strings.Builder
	limit := big.NewInt(int64(len(recoveryAlphabet)))
	for range recoveryChars {
		n, err := rand.Int(rand.Reader, limit)
		if err != nil {
			return "", fmt.Errorf("authenticator: draw recovery code: %w", err)
		}
		b.WriteByte(recoveryAlphabet[n.Int64()])
	}
	return b.String(), nil
}

// HashRecoveryCode hashes a code as the person typed it. It ignores letter
// case, spaces, and hyphens.
func (a *Authenticators) HashRecoveryCode(ctx context.Context, accountID, code string) (*issuerv1.RecoveryCodeHash, error) {
	clean := strings.Map(func(r rune) rune {
		if r == ' ' || r == '-' {
			return -1
		}
		return r
	}, strings.ToLower(code))
	data := append([]byte(accountID), 0)
	data = append(data, clean...)
	res, err := a.keyring.Hmac(ctx, &keyringv1.HmacRequest{Purpose: keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE, Data: data})
	if err != nil {
		return nil, fmt.Errorf("authenticator: hash recovery code: %w", err)
	}
	return &issuerv1.RecoveryCodeHash{Hash: res.GetMac(), KeyId: res.GetKeyId()}, nil
}

// percentEncode escapes every byte except the unreserved characters of
// RFC 3986 (D-745). url.PathEscape keeps + and @, and some apps read + as a space.
func percentEncode(s string) string {
	const hex = "0123456789ABCDEF"
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case 'A' <= c && c <= 'Z', 'a' <= c && c <= 'z', '0' <= c && c <= '9', c == '-', c == '.', c == '_', c == '~':
			b.WriteByte(c)
		default:
			b.WriteByte('%')
			b.WriteByte(hex[c>>4])
			b.WriteByte(hex[c&0x0f])
		}
	}
	return b.String()
}
