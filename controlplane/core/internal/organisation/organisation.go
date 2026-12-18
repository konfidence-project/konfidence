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
