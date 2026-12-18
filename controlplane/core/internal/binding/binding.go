// Package binding owns the role bindings of an installation. The rules are in
// SPEC.md.
package binding

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/db"
)

// Role is the name of a built-in role, as the database stores it.
type Role = access.Role

// Binding is one row of binding.binding.
type Binding struct {
	ID             uuid.UUID
	AccountID      uuid.UUID
	OrganisationID uuid.UUID
	ProjectID      uuid.NullUUID // null on the organisation
	Role           Role
	Version        int64
}

var (
	// ErrNotAMember reports an account without a membership in the organisation.
	ErrNotAMember = errors.New("binding: account is no member of the organisation")
	// ErrExists reports that the account holds a binding on that scope.
	ErrExists = errors.New("binding: account holds a binding on the scope")
	// ErrAdministratorOnProject reports the role administrator on a project (D-779).
	ErrAdministratorOnProject = errors.New("binding: administrator exists only on the organisation")
	// ErrLastAdministrator reports a write that leaves the organisation without an Administrator.
	ErrLastAdministrator = errors.New("binding: write leaves the organisation without an administrator")
)

// uniqueViolation is the SQLSTATE of a second binding on one scope.
const uniqueViolation = "23505"

func validRole(r Role) error {
	if !slices.Contains(access.Roles(), r) {
		return fmt.Errorf("binding: unknown role %q", r)
	}
	return nil
}

// Create binds the account to the role on the scope. The caller holds
// organisation.Lock, so the check for an existing binding cannot race.
func Create(ctx context.Context, tx db.Tx, b Binding) (Binding, error) {
	if err := validRole(b.Role); err != nil {
		return Binding{}, err
	}
	if b.Role == access.Administrator && b.ProjectID.Valid {
		return Binding{}, ErrAdministratorOnProject
	}
	q := New(tx)
	// A failed insert aborts the transaction of the caller, so an existing
	// binding is found first, and the caller may go on after ErrExists.
	held, err := q.ListBindingsOfAccount(ctx, ListBindingsOfAccountParams{AccountID: b.AccountID, OrganisationID: b.OrganisationID})
	if err != nil {
		return Binding{}, fmt.Errorf("binding: list of account: %w", err)
	}
	for _, h := range held {
		if h.ProjectID == b.ProjectID {
			return Binding{}, ErrExists
		}
	}
	row, err := q.CreateBinding(ctx, CreateBindingParams{
		ProjectID:      b.ProjectID,
		Role:           BindingRole(b.Role),
		AccountID:      b.AccountID,
		OrganisationID: b.OrganisationID,
	})
	var pgErr *pgconn.PgError
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return Binding{}, ErrNotAMember
	case errors.As(err, &pgErr) && pgErr.Code == uniqueViolation:
		return Binding{}, ErrExists
	case err != nil:
		return Binding{}, fmt.Errorf("binding: create: %w", err)
	}
	return toBinding(row.ID, row.AccountID, row.OrganisationID, row.ProjectID, row.Role, row.Version), nil
}

// ChangeRole replaces the role of one binding, read at the given version.
func ChangeRole(ctx context.Context, tx db.Tx, id uuid.UUID, version int64, role Role) (Binding, error) {
	if err := validRole(role); err != nil {
		return Binding{}, err
	}
	q := New(tx)
	old, err := q.FindBinding(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Binding{}, db.ErrStale
	}
	if err != nil {
		return Binding{}, fmt.Errorf("binding: find: %w", err)
	}
	if role == access.Administrator && old.ProjectID.Valid {
		return Binding{}, ErrAdministratorOnProject
	}
	row, err := q.ChangeRole(ctx, ChangeRoleParams{Role: BindingRole(role), ID: id, Version: version})
	if errors.Is(err, pgx.ErrNoRows) {
		return Binding{}, db.ErrStale
	}
	if err != nil {
		return Binding{}, fmt.Errorf("binding: change role: %w", err)
	}
	if Role(old.Role) == access.Administrator {
		if err := requireAdministrator(ctx, q, old.OrganisationID); err != nil {
			return Binding{}, err
		}
	}
	return toBinding(row.ID, row.AccountID, row.OrganisationID, row.ProjectID, row.Role, row.Version), nil
}

// Delete removes one binding. Version 0 deletes whatever version is current.
func Delete(ctx context.Context, tx db.Tx, id uuid.UUID, version int64) error {
	q := New(tx)
	old, err := q.FindBinding(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return goneOrStale(version)
	}
	if err != nil {
		return fmt.Errorf("binding: find: %w", err)
	}
	n, err := q.DeleteBinding(ctx, DeleteBindingParams{ID: id, Version: version})
	if err != nil {
		return fmt.Errorf("binding: delete: %w", err)
	}
	if n == 0 {
		return goneOrStale(version)
	}
	if Role(old.Role) == access.Administrator {
		return requireAdministrator(ctx, q, old.OrganisationID)
	}
	return nil
}

// goneOrStale answers for a binding that is not there: a delete of the
// current version has nothing left to do, a delete of a read version is stale.
func goneOrStale(version int64) error {
	if version == 0 {
		return nil
	}
	return db.ErrStale
}

// DeleteForMember removes every binding of the account in the organisation.
func DeleteForMember(ctx context.Context, tx db.Tx, accountID, organisationID uuid.UUID) error {
	q := New(tx)
	held, err := q.ListBindingsOfAccount(ctx, ListBindingsOfAccountParams{AccountID: accountID, OrganisationID: organisationID})
	if err != nil {
		return fmt.Errorf("binding: list of account: %w", err)
	}
	if _, err := q.DeleteBindingsForMember(ctx, DeleteBindingsForMemberParams{AccountID: accountID, OrganisationID: organisationID}); err != nil {
		return fmt.Errorf("binding: delete for member: %w", err)
	}
	if slices.ContainsFunc(held, func(h ListBindingsOfAccountRow) bool { return Role(h.Role) == access.Administrator }) {
		return requireAdministrator(ctx, q, organisationID)
	}
	return nil
}

// requireAdministrator counts after the write, inside the lock of the caller.
func requireAdministrator(ctx context.Context, q *Queries, organisationID uuid.UUID) error {
	n, err := q.CountAdministrators(ctx, organisationID)
	if err != nil {
		return fmt.Errorf("binding: count administrators: %w", err)
	}
	if n == 0 {
		return ErrLastAdministrator
	}
	return nil
}

// CountAdministrators counts the Administrator bindings of the organisation.
func CountAdministrators(ctx context.Context, r db.Reader, organisationID uuid.UUID) (int, error) {
	n, err := New(r).CountAdministrators(ctx, organisationID)
	if err != nil {
		return 0, fmt.Errorf("binding: count administrators: %w", err)
	}
	return int(n), nil
}

// ForCaller returns every binding of the account in the organisation. It reads
// on every call, because access calls it on every request (D-439).
func ForCaller(ctx context.Context, r db.Reader, accountID, organisationID uuid.UUID) ([]Binding, error) {
	rows, err := New(r).ListBindingsOfAccount(ctx, ListBindingsOfAccountParams{AccountID: accountID, OrganisationID: organisationID})
	if err != nil {
		return nil, fmt.Errorf("binding: list of account: %w", err)
	}
	out := make([]Binding, len(rows))
	for i, row := range rows {
		out[i] = toBinding(row.ID, row.AccountID, row.OrganisationID, row.ProjectID, row.Role, row.Version)
	}
	return out, nil
}

func toBinding(id, accountID, organisationID uuid.UUID, projectID uuid.NullUUID, role BindingRole, version int64) Binding {
	return Binding{ID: id, AccountID: accountID, OrganisationID: organisationID, ProjectID: projectID, Role: Role(role), Version: version}
}
