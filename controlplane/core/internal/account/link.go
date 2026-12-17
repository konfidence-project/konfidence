package account

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

// LinkKind is the kind of a link.
type LinkKind string

// LinkSetup is the link of the first superadmin (D-603).
const LinkSetup LinkKind = "setup"

// Token is the secret of a link URL. It never reaches the database.
type Token string

// Link is a row that a single-use URL opens.
type Link struct {
	ID        uuid.UUID
	Kind      LinkKind
	ExpiresAt time.Time
}

// ErrLinkInvalid covers every reason a token opens nothing, so a caller cannot
// tell them apart.
var ErrLinkInvalid = errors.New("account: link is unknown, ended, or expired")

const tokenBytes = 32

var tokenEnc = base64.RawURLEncoding.Strict()

func hashToken(raw []byte) []byte {
	h := sha256.Sum256(raw)
	return h[:]
}

// CreateLink stores the hash of a fresh token and returns the token. The link
// expires 24 hours after now() of PostgreSQL.
func CreateLink(ctx context.Context, tx db.Tx, kind LinkKind) (Token, Link, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", Link{}, fmt.Errorf("account: draw token: %w", err)
	}
	row, err := New(tx).CreateLink(ctx, CreateLinkParams{
		Kind:      AccountLinkKind(kind),
		TokenHash: hashToken(raw),
	})
	if err != nil {
		return "", Link{}, fmt.Errorf("account: create link: %w", err)
	}
	return Token(tokenEnc.EncodeToString(raw)), Link{
		ID:        row.ID,
		Kind:      LinkKind(row.Kind),
		ExpiresAt: row.ExpiresAt.Time,
	}, nil
}

// FindLink returns the live link of kind that token opens, or ErrLinkInvalid.
func FindLink(ctx context.Context, r db.Reader, kind LinkKind, token Token) (Link, error) {
	raw, err := tokenEnc.DecodeString(string(token))
	if err != nil || len(raw) != tokenBytes {
		return Link{}, ErrLinkInvalid
	}
	row, err := New(r).FindLink(ctx, FindLinkParams{
		TokenHash: hashToken(raw),
		Kind:      AccountLinkKind(kind),
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Link{}, ErrLinkInvalid
	}
	if err != nil {
		return Link{}, fmt.Errorf("account: find link: %w", err)
	}
	return Link{
		ID:        row.ID,
		Kind:      LinkKind(row.Kind),
		ExpiresAt: row.ExpiresAt.Time,
	}, nil
}

// EndLinks marks the link used as used and ended, and ends every other live
// link of kind (D-603).
func EndLinks(ctx context.Context, tx db.Tx, kind LinkKind, used uuid.UUID) error {
	q := New(tx)
	if err := q.EndUsedLink(ctx, EndUsedLinkParams{ID: used, Kind: AccountLinkKind(kind)}); err != nil {
		return fmt.Errorf("account: end used link: %w", err)
	}
	if err := q.EndOtherLinks(ctx, EndOtherLinksParams{Kind: AccountLinkKind(kind), Used: used}); err != nil {
		return fmt.Errorf("account: end other links: %w", err)
	}
	return nil
}
