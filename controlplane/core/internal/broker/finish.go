package broker

import (
	"context"
	"errors"
	brokerdb "konfidence.cloud/controlplane/core/internal/broker/internal/broker"

	connect "connectrpc.com/connect/v2"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/internal/runtime"
)

// Finish completes the job of the lease in ctx inside the transaction of a
// result (jobs spec section 7.1, D-846). The update locks the job, so a stale
// subscriber never overwrites a newer result. It answers aborted when the token
// no longer holds the lease, and succeeds again for a job that it completed.
func (b *Broker) Finish(ctx context.Context, tx db.Tx) error {
	jobID, token, ok := runtime.Lease(ctx)
	if !ok {
		return connect.NewError(connect.CodeFailedPrecondition, "the call carries no job lease")
	}
	id, tok, err := parseLease(jobID, token)
	if err != nil {
		return err
	}
	q := queries(tx)
	n, err := q.FinishJob(ctx, brokerdb.FinishJobParams{ID: id, LeaseToken: tok})
	if err != nil {
		return err
	}
	if n == 1 {
		return nil
	}
	job, err := q.GetLeasedJob(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return connect.NewError(connect.CodeAborted, "the lease no longer holds the job")
	}
	if err != nil {
		return err
	}
	if job.LeaseToken == tok && job.State == "completed" {
		return nil
	}
	return connect.NewError(connect.CodeAborted, "the lease no longer holds the job")
}
