package organisation

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

// ErrNotFound reports that no organisation has the ID.
var ErrNotFound = errors.New("organisation: not found")

// Organisation is the part of an organisation that other capabilities read.
type Organisation struct {
	ID   uuid.UUID
	Name string
	Slug string
}

// Find returns the organisation, or ErrNotFound.
func Find(ctx context.Context, q db.Reader, id uuid.UUID) (Organisation, error) {
	row, err := New(q).FindOrganisation(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Organisation{}, ErrNotFound
	}
	if err != nil {
		return Organisation{}, fmt.Errorf("organisation: find: %w", err)
	}
	return Organisation{ID: row.ID, Name: row.Name, Slug: row.Slug}, nil
}

// ListOfMember returns the organisations of one account, ordered by name.
func ListOfMember(ctx context.Context, q db.Reader, accountID uuid.UUID) ([]Organisation, error) {
	rows, err := New(q).ListOrganisationsOfMember(ctx, accountID)
	if err != nil {
		return nil, fmt.Errorf("organisation: list of member: %w", err)
	}
	out := make([]Organisation, len(rows))
	for i, row := range rows {
		out[i] = Organisation{ID: row.ID, Name: row.Name, Slug: row.Slug}
	}
	return out, nil
}

// Lock locks the row until the transaction ends. Each call that uses or
// replaces an invite takes it first.
func Lock(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	if _, err := New(tx).LockOrganisation(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return fmt.Errorf("organisation: lock: %w", err)
	}
	return nil
}

// Settings are the values of one organisation that an Administrator changes.
type Settings struct {
	OrganisationID      uuid.UUID
	ProjectOwnersInvite bool
	Version             int64
}

// FindSettings returns the settings, or ErrNotFound. member and access read
// the invite switch through it.
func FindSettings(ctx context.Context, q db.Reader, id uuid.UUID) (Settings, error) {
	row, err := New(q).FindOrganisationSettings(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Settings{}, ErrNotFound
	}
	if err != nil {
		return Settings{}, fmt.Errorf("organisation: find settings: %w", err)
	}
	return Settings{OrganisationID: row.ID, ProjectOwnersInvite: row.ProjectOwnersInvite, Version: row.Version}, nil
}
