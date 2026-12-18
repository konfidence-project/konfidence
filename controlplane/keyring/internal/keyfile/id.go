package keyfile

import (
	"crypto/rand"
	"encoding/binary"
	"fmt"
	"time"
)

// The ID form of public API spec §6: a prefix and the 128 bits of a UUIDv7 in
// 26 lowercase Crockford base32 characters. The core owns its own encoder, so
// the keyring has this one.
const (
	crockford = "0123456789abcdefghjkmnpqrstvwxyz"
	idChars   = 26

	keyPrefix          = "key_"
	organisationPrefix = "org_"
)

func newUUIDv7(now time.Time) ([16]byte, error) {
	var u [16]byte
	if _, err := rand.Read(u[:]); err != nil {
		return u, fmt.Errorf("read random: %w", err)
	}
	var ms [8]byte
	binary.BigEndian.PutUint64(ms[:], uint64(now.UnixMilli()))
	copy(u[:6], ms[2:])
	u[6] = u[6]&0x0f | 0x70
	u[8] = u[8]&0x3f | 0x80
	return u, nil
}

func encodeID(prefix string, u [16]byte) string {
	out := make([]byte, idChars)
	// 130 bits: two zero bits, then the 128 bits of the UUID.
	var acc, bits uint
	pos := idChars - 1
	for i := len(u) - 1; i >= 0; i-- {
		acc |= uint(u[i]) << bits
		bits += 8
		for bits >= 5 {
			out[pos] = crockford[acc&31]
			pos--
			acc >>= 5
			bits -= 5
		}
	}
	if bits > 0 {
		out[pos] = crockford[acc&31]
	}
	return prefix + string(out)
}

// NewKeyID returns a fresh key ID.
func NewKeyID(now time.Time) (string, error) {
	u, err := newUUIDv7(now)
	if err != nil {
		return "", err
	}
	return encodeID(keyPrefix, u), nil
}

func validID(prefix, id string) bool {
	if len(id) != len(prefix)+idChars || id[:len(prefix)] != prefix {
		return false
	}
	body := id[len(prefix):]
	// The first character holds only the top 3 bits of 128.
	if body[0] > '7' {
		return false
	}
	for i := 0; i < len(body); i++ {
		if !isCrockford(body[i]) {
			return false
		}
	}
	return true
}

func isCrockford(c byte) bool {
	for i := 0; i < len(crockford); i++ {
		if crockford[i] == c {
			return true
		}
	}
	return false
}

// ValidKeyID reports whether id has the form key_ plus 26 characters.
func ValidKeyID(id string) bool { return validID(keyPrefix, id) }

// ValidOrganisationID reports whether id has the form org_ plus 26 characters.
func ValidOrganisationID(id string) bool { return validID(organisationPrefix, id) }
