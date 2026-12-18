// Package binding owns the role bindings of an installation. The rules are in
// SPEC.md.
package binding

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"konfidence.cloud/controlplane/core/internal/db"
)

// CreateAdministrator makes the account an administrator of the organisation.
// The caller creates the membership in the same transaction.
func CreateAdministrator(ctx context.Context, tx db.Tx, accountID, organisationID uuid.UUID) error {
	err := New(tx).CreateAdministrator(ctx, CreateAdministratorParams{AccountID: accountID, OrganisationID: organisationID})
	if err != nil {
		return fmt.Errorf("binding: create administrator: %w", err)
	}
	return nil
}

// IsAdministrator reports whether the account administrates the organisation.
func IsAdministrator(ctx context.Context, r db.Reader, accountID, organisationID uuid.UUID) (bool, error) {
	ok, err := New(r).IsAdministrator(ctx, IsAdministratorParams{AccountID: accountID, OrganisationID: organisationID})
	if err != nil {
		return false, fmt.Errorf("binding: is administrator: %w", err)
	}
	return ok, nil
}
