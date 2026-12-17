package core

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/controlplane/core/internal/superadmin"
)

// ErrNoSuperadmin reports that no superadmin has the address, so no link exists.
var ErrNoSuperadmin = errors.New("no superadmin has this address")

// ResetSuperadmin creates a reset link for the superadmin with the address,
// without starting the core.
func ResetSuperadmin(ctx context.Context, configPath, email string) (link string, expiresAt time.Time, err error) {
	return resetSuperadmin(ctx, configPath, email, nil)
}

// resetSuperadmin takes the tracer so tests can watch the statements.
func resetSuperadmin(ctx context.Context, configPath, email string, tracer pgx.QueryTracer) (link string, expiresAt time.Time, err error) {
	pool, publicURL, err := openForCommand(ctx, configPath, tracer)
	if err != nil {
		return "", time.Time{}, err
	}
	defer pool.Close()

	var accountID uuid.UUID
	err = pool.InTx(ctx, db.TxOptions{Isolation: db.Serializable}, func(ctx context.Context, tx db.Tx) error {
		var err error
		accountID, link, expiresAt, err = superadmin.CreateResetLinkByEmail(ctx, tx, publicURL, email)
		return err
	})
	if errors.Is(err, superadmin.ErrNotFound) {
		return "", time.Time{}, ErrNoSuperadmin
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("create reset link: %w", err)
	}
	// After the commit, so the line never names a link that does not exist.
	slog.InfoContext(ctx, "reset link created", "account_id", publicid.Format(publicid.Account, accountID))
	return link, expiresAt, nil
}
