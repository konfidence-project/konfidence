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
	"github.com/jackc/pgx/v5/pgtype"

	"konfidence.cloud/controlplane/core/internal/db"
)

// LinkKind is the kind of a link.
type LinkKind string

// The kinds of link (D-603, D-647, D-605, D-568).
const (
	LinkSetup      LinkKind = "setup"
	LinkSuperadmin LinkKind = "superadmin"
	LinkReset      LinkKind = "reset"
	LinkInvite     LinkKind = "invite"
	// LinkMemberReset replaces the login data of a member (D-679).
	LinkMemberReset LinkKind = "member_reset"
)

const (
	shortLifetime = 24 * time.Hour
	inviteLife    = 7 * 24 * time.Hour
)

// Token is the secret of a link URL. It never reaches the database.
type Token string

// Link is a row that a single-use URL opens.
type Link struct {
	ID             uuid.UUID
	Kind           LinkKind
	AccountID      uuid.UUID // zero unless Kind is LinkReset or LinkMemberReset
	OrganisationID uuid.UUID // zero unless Kind is LinkInvite
	Email          string    // empty unless Kind is LinkInvite
	ExpiresAt      time.Time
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

func interval(d time.Duration) pgtype.Interval {
	return pgtype.Interval{Microseconds: d.Microseconds(), Valid: true}
}

func toLink(id uuid.UUID, kind AccountLinkKind, accountID, organisationID uuid.NullUUID, email pgtype.Text, expires pgtype.Timestamptz) Link {
	return Link{
		ID:             id,
		Kind:           LinkKind(kind),
		AccountID:      accountID.UUID,
		OrganisationID: organisationID.UUID,
		Email:          email.String,
		ExpiresAt:      expires.Time,
	}
}

// CreateLink stores the hash of a fresh token and returns the token. A setup or
// superadmin link expires 24 hours after now() of PostgreSQL. Use
// CreateResetLink and CreateInvite for the other kinds.
func CreateLink(ctx context.Context, tx db.Tx, kind LinkKind) (Token, Link, error) {
	if kind != LinkSetup && kind != LinkSuperadmin {
		return "", Link{}, fmt.Errorf("account: create link: kind %q needs its own function", kind)
	}
	return insertLink(ctx, tx, CreateLinkParams{Kind: AccountLinkKind(kind), Lifetime: interval(shortLifetime)})
}

func insertLink(ctx context.Context, tx db.Tx, p CreateLinkParams) (Token, Link, error) {
	raw := make([]byte, tokenBytes)
	if _, err := rand.Read(raw); err != nil {
		return "", Link{}, fmt.Errorf("account: draw token: %w", err)
	}
	p.TokenHash = hashToken(raw)
	row, err := New(tx).CreateLink(ctx, p)
	if err != nil {
		return "", Link{}, fmt.Errorf("account: create link: %w", err)
	}
	return Token(tokenEnc.EncodeToString(raw)), toLink(row.ID, row.Kind, row.AccountID, row.OrganisationID, row.Email, row.ExpiresAt), nil
}

// CreateResetLink locks the account, ends its earlier reset links, and creates
// a new one (D-648).
func CreateResetLink(ctx context.Context, tx db.Tx, accountID uuid.UUID) (Token, Link, error) {
	q := New(tx)
	if _, err := q.LockAccount(ctx, accountID); errors.Is(err, pgx.ErrNoRows) {
		return "", Link{}, ErrAccountNotFound
	} else if err != nil {
		return "", Link{}, fmt.Errorf("account: lock account: %w", err)
	}
	acc := uuid.NullUUID{UUID: accountID, Valid: true}
	if err := q.EndResetLinks(ctx, acc); err != nil {
		return "", Link{}, fmt.Errorf("account: end reset links: %w", err)
	}
	return insertLink(ctx, tx, CreateLinkParams{Kind: AccountLinkKind(LinkReset), Lifetime: interval(shortLifetime), AccountID: acc})
}

// CreateMemberResetLink locks the member, ends its earlier member_reset links,
// and creates a new one.
func CreateMemberResetLink(ctx context.Context, tx db.Tx, accountID uuid.UUID) (Token, Link, error) {
	q := New(tx)
	if _, err := q.LockMember(ctx, accountID); errors.Is(err, pgx.ErrNoRows) {
		return "", Link{}, ErrAccountNotFound
	} else if err != nil {
		return "", Link{}, fmt.Errorf("account: lock member: %w", err)
	}
	acc := uuid.NullUUID{UUID: accountID, Valid: true}
	if err := q.EndMemberResetLinks(ctx, acc); err != nil {
		return "", Link{}, fmt.Errorf("account: end member reset links: %w", err)
	}
	return insertLink(ctx, tx, CreateLinkParams{Kind: AccountLinkKind(LinkMemberReset), Lifetime: interval(shortLifetime), AccountID: acc})
}

// CreateInvite ends the earlier invites of the organisation and the address,
// and creates a new one. The caller holds the lock on the organisation row.
func CreateInvite(ctx context.Context, tx db.Tx, organisationID uuid.UUID, email string) (Token, Link, error) {
	org := uuid.NullUUID{UUID: organisationID, Valid: true}
	if err := New(tx).EndInvites(ctx, EndInvitesParams{OrganisationID: org, Email: email}); err != nil {
		return "", Link{}, fmt.Errorf("account: end invites: %w", err)
	}
	return insertLink(ctx, tx, CreateLinkParams{
		Kind:           AccountLinkKind(LinkInvite),
		Lifetime:       interval(inviteLife),
		OrganisationID: org,
		Email:          pgtype.Text{String: email, Valid: true},
	})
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
	return toLink(row.ID, row.Kind, row.AccountID, row.OrganisationID, row.Email, row.ExpiresAt), nil
}

// UseLink marks a live link used and ended. Of two calls at once, one succeeds.
func UseLink(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	n, err := New(tx).UseLink(ctx, id)
	if err != nil {
		return fmt.Errorf("account: use link: %w", err)
	}
	if n == 0 {
		return ErrLinkInvalid
	}
	return nil
}

// FindLinkKind answers the kind of every known link, live or not.
func FindLinkKind(ctx context.Context, r db.Reader, token Token) (LinkKind, error) {
	raw, err := tokenEnc.DecodeString(string(token))
	if err != nil || len(raw) != tokenBytes {
		return "", ErrLinkInvalid
	}
	kind, err := New(r).FindLinkKind(ctx, hashToken(raw))
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrLinkInvalid
	}
	if err != nil {
		return "", fmt.Errorf("account: find link kind: %w", err)
	}
	return LinkKind(kind), nil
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
