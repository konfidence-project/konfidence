package organisation

import (
	"context"
	"fmt"

	"github.com/google/uuid"

	"konfidence.cloud/controlplane/core/internal/db"
)

// Exists reports whether the organisation exists. The forwarder of the keyring
// asks it (keyring spec §7).
func Exists(ctx context.Context, q db.Reader, id uuid.UUID) (bool, error) {
	exists, err := New(q).OrganisationExists(ctx, id)
	if err != nil {
		return false, fmt.Errorf("organisation: check existence: %w", err)
	}
	return exists, nil
}
