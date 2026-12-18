package broker

import (
	"context"
	"errors"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

// Retry moves a dead job to available, resets its attempt, and keeps its errors
// (jobs spec section 10). It answers failed_precondition for a job in any other
// state and ErrNotFound for an unknown ID.
func (b *Broker) Retry(ctx context.Context, tx db.Tx, id uuid.UUID) error {
	q := queries(tx)
	n, err := q.RetryDeadJob(ctx, id)
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}
	if _, err := q.GetJob(ctx, id); errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	return connect.NewError(connect.CodeFailedPrecondition, "only a dead job can run again")
}
