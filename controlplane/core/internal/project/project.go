// Package project owns the projects of an organisation and the last project of
// each person in it. The rules are in SPEC.md.
package project

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/binding"
	"konfidence.cloud/controlplane/core/internal/db"
)

// ErrNotFound reports a project that does not exist, or one of another organisation.
var ErrNotFound = errors.New("project: not found")

// Project is one row of project.project.
type Project struct {
	ID             uuid.UUID
	OrganisationID uuid.UUID
	Name           string
	Description    string
	CreatedAt      time.Time
	Version        int64
}

// Find returns the project, or ErrNotFound. A project of another organisation is ErrNotFound (D-639).
func Find(ctx context.Context, q db.Reader, organisationID, id uuid.UUID) (Project, error) {
	row, err := New(q).FindProject(ctx, FindProjectParams{OrganisationID: organisationID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Project{}, ErrNotFound
	}
	if err != nil {
		return Project{}, fmt.Errorf("project: find: %w", err)
	}
	return Project{ID: row.ID, OrganisationID: row.OrganisationID, Name: row.Name, Description: row.Description, CreatedAt: row.CreatedAt.Time, Version: row.Version}, nil
}

// OrganisationOf returns the organisation of the project, or ErrNotFound.
func OrganisationOf(ctx context.Context, r db.Reader, id uuid.UUID) (uuid.UUID, error) {
	org, err := New(r).OrganisationOfProject(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("project: organisation of: %w", err)
	}
	return org, nil
}

// ForgetMember deletes the last project of the account in the organisation.
// The removal of a member calls it in its transaction, so no row names a project of a lost membership.
func ForgetMember(ctx context.Context, tx db.Tx, accountID, organisationID uuid.UUID) error {
	if err := New(tx).DeleteLastProject(ctx, DeleteLastProjectParams{AccountID: accountID, OrganisationID: organisationID}); err != nil {
		return fmt.Errorf("project: forget member: %w", err)
	}
	return nil
}

// readable is what a caller reads in one organisation: every project, or the listed ones.
type readable struct {
	all bool
	ids []uuid.UUID
}

// has reports whether the caller reads the project.
func (r readable) has(id uuid.UUID) bool {
	if r.all {
		return true
	}
	for _, p := range r.ids {
		if p == id {
			return true
		}
	}
	return false
}

// readableBy derives the projects with project.read from the bindings of the caller (access §6, §7, §9).
// A role on the organisation reaches every project. A role on a project reaches that project only.
func readableBy(ctx context.Context, r db.Reader, accountID, organisationID uuid.UUID) (readable, error) {
	bindings, err := binding.ForCaller(ctx, r, accountID, organisationID)
	if err != nil {
		return readable{}, fmt.Errorf("project: read bindings: %w", err)
	}
	// An empty array matches no id; a nil one is NULL, so the slice is never nil.
	out := readable{ids: []uuid.UUID{}}
	for _, b := range bindings {
		if !grantsRead(b.Role) {
			continue
		}
		if !b.ProjectID.Valid {
			out.all = true
			continue
		}
		out.ids = append(out.ids, b.ProjectID.UUID)
	}
	return out, nil
}

func grantsRead(role access.Role) bool {
	for _, p := range access.Permissions(role) {
		if p == "project.read" {
			return true
		}
	}
	return false
}
