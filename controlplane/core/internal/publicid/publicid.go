// Package publicid formats and parses the IDs of the public API: a prefix and
// the UUIDv7 of the row in 26 lowercase Crockford base32 characters (public
// API spec §6).
package publicid

import (
	"errors"
	"fmt"
	"strings"

	"github.com/google/uuid"
)

// Kind is the type prefix of an ID, without its underscore.
type Kind string

const (
	Account      Kind = "acc"
	Organisation Kind = "org"
	Project      Kind = "prj"
	Binding      Kind = "bnd"
	Invite       Kind = "inv"
	Job          Kind = "job"

	Application    Kind = "app"
	Landscape      Kind = "lsc"
	LandscapeGroup Kind = "lsg"
	Repository     Kind = "rep"
	Credential     Kind = "crd"
)

const (
	alphabet = "0123456789abcdefghjkmnpqrstvwxyz"
	idLength = 26
)

// ErrInvalid reports an ID of the wrong prefix, length, or alphabet.
var ErrInvalid = errors.New("publicid: invalid id")

// Format returns the public ID of a row.
func Format(k Kind, id uuid.UUID) string {
	// 128 bits fill 26 groups of 5 bits with 2 spare bits at the top.
	out := make([]byte, idLength)
	var hi, lo uint64
	for i := 0; i < 8; i++ {
		hi = hi<<8 | uint64(id[i])
		lo = lo<<8 | uint64(id[8+i])
	}
	for i := idLength - 1; i >= 0; i-- {
		out[i] = alphabet[lo&31]
		lo = lo>>5 | hi<<59
		hi >>= 5
	}
	return string(k) + "_" + string(out)
}

// Parse returns the UUID of a public ID. It fails for a wrong prefix before
// any lookup can run.
func Parse(k Kind, s string) (uuid.UUID, error) {
	enc, ok := strings.CutPrefix(s, string(k)+"_")
	if !ok || len(enc) != idLength {
		return uuid.Nil, fmt.Errorf("%w: want prefix %s_ and %d characters", ErrInvalid, k, idLength)
	}
	var hi, lo uint64
	for i := 0; i < idLength; i++ {
		v := strings.IndexByte(alphabet, enc[i])
		if v < 0 {
			return uuid.Nil, fmt.Errorf("%w: character %d", ErrInvalid, i)
		}
		if i == 0 && v > 7 {
			return uuid.Nil, fmt.Errorf("%w: overflow", ErrInvalid)
		}
		hi = hi<<5 | lo>>59
		lo = lo<<5 | uint64(v)
	}
	var id uuid.UUID
	for i := 7; i >= 0; i-- {
		id[i] = byte(hi)
		id[8+i] = byte(lo)
		hi >>= 8
		lo >>= 8
	}
	return id, nil
}
