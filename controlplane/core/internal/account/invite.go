package account

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konfidence.cloud/controlplane/core/internal/db"
)

// Invite is the input of CreateInvite, and one row of FindInvite and
// ListInvites. CreateInvite reads only OrganisationID, Email, Role, ProjectID,
// and CreatedBy.
type Invite struct {
	ID             uuid.UUID
	OrganisationID uuid.UUID
	Email          string
	Role           string    // a value of binding.role
	ProjectID      uuid.UUID // zero for the organisation
	ProjectName    string    // empty for the organisation
	CreatedBy      uuid.UUID // zero for the first invite of a superadmin
	InviterName    string    // empty when CreatedBy is zero
	ExpiresAt      time.Time
	Expired        bool // by the clock of PostgreSQL
}

// InviteFilter holds the terms of a listfilter.Filter. Every entry MUST hold.
type InviteFilter struct {
	EmailPatterns []string    // LIKE patterns
	ProjectIDs    []uuid.UUID // exact projects
}

// InviteCursor is the last invite of the previous page.
type InviteCursor struct {
	Email string
	ID    uuid.UUID
}

func nullUUID(id uuid.UUID) uuid.NullUUID {
	return uuid.NullUUID{UUID: id, Valid: id != uuid.Nil}
}

// CreateInvite ends the earlier invites of the organisation, the address, and
// the scope, and creates a new one. It checks no permission. The caller holds
// the lock on the organisation row.
func CreateInvite(ctx context.Context, tx db.Tx, i Invite) (Token, Link, error) {
	org := uuid.NullUUID{UUID: i.OrganisationID, Valid: true}
	err := New(tx).EndInvites(ctx, EndInvitesParams{OrganisationID: org, Email: i.Email, ProjectID: nullUUID(i.ProjectID)})
	if err != nil {
		return "", Link{}, fmt.Errorf("account: end invites: %w", err)
	}
	return insertLink(ctx, tx, CreateLinkParams{
		Kind:           AccountLinkKind(LinkInvite),
		Lifetime:       interval(inviteLife),
		OrganisationID: org,
		Email:          pgtype.Text{String: i.Email, Valid: true},
		Role:           pgtype.Text{String: i.Role, Valid: i.Role != ""},
		ProjectID:      nullUUID(i.ProjectID),
		CreatedBy:      nullUUID(i.CreatedBy),
	})
}

// FindInvite returns an invite that nobody used or ended, live or expired, or
// ErrLinkInvalid.
func FindInvite(ctx context.Context, r db.Reader, id uuid.UUID) (Invite, error) {
	row, err := New(r).FindInvite(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Invite{}, ErrLinkInvalid
	}
	if err != nil {
		return Invite{}, fmt.Errorf("account: find invite: %w", err)
	}
	return toInvite(ListInvitesRow(row)), nil
}

func toInvite(row ListInvitesRow) Invite {
	return Invite{
		ID:             row.ID,
		OrganisationID: row.OrganisationID.UUID,
		Email:          row.Email,
		Role:           row.Role,
		ProjectID:      row.ProjectID.UUID,
		ProjectName:    row.ProjectName,
		CreatedBy:      row.CreatedBy.UUID,
		InviterName:    row.InviterName,
		ExpiresAt:      row.ExpiresAt.Time,
		Expired:        row.Expired,
	}
}

// ListInvites returns up to limit invites of the organisation that nobody used
// or ended, ordered by lower(email), then ID, after the cursor, and the number
// of all matches.
func ListInvites(ctx context.Context, r db.Reader, organisationID uuid.UUID, f InviteFilter, after InviteCursor, limit int) ([]Invite, int, error) {
	q := New(r)
	org := uuid.NullUUID{UUID: organisationID, Valid: true}
	// "= ALL (NULL)" matches nothing, so an empty filter is an empty array.
	patterns, projects := nonNil(f.EmailPatterns), nonNil(f.ProjectIDs)
	rows, err := q.ListInvites(ctx, ListInvitesParams{
		OrganisationID: org,
		EmailPatterns:  patterns,
		ProjectIds:     projects,
		AfterEmail:     after.Email,
		AfterID:        after.ID,
		N:              int32(limit), //nolint:gosec // callers bound the page size
	})
	if err != nil {
		return nil, 0, fmt.Errorf("account: list invites: %w", err)
	}
	total, err := q.CountInvites(ctx, CountInvitesParams{OrganisationID: org, EmailPatterns: patterns, ProjectIds: projects})
	if err != nil {
		return nil, 0, fmt.Errorf("account: count invites: %w", err)
	}
	page := make([]Invite, len(rows))
	for i, row := range rows {
		page[i] = toInvite(row)
	}
	return page, int(total), nil
}

// EndInvite ends an invite that nobody used or ended, expired or not. It
// returns ErrLinkInvalid for an ended invite and for a link of another kind.
func EndInvite(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	n, err := New(tx).EndInvite(ctx, id)
	if err != nil {
		return fmt.Errorf("account: end invite: %w", err)
	}
	if n == 0 {
		return ErrLinkInvalid
	}
	return nil
}
