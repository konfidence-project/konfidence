package broker

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	brokerdb "konfidence.cloud/controlplane/core/internal/broker/internal/broker"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/internal/jobs"
)

// Raise moves an available job to the earlier priority p and reports whether it
// did (jobs spec section 6). A leased, finished, or dead job, an unknown job,
// and a job that already runs as early stay as they are and give false.
func (b *Broker) Raise(ctx context.Context, tx db.Tx, id uuid.UUID, p jobs.Priority) (bool, error) {
	if p < jobs.PriorityInteractive || p > jobs.PriorityBackground {
		return false, fmt.Errorf("broker: raise job %s: invalid priority %d", id, p)
	}
	q := queries(tx)
	queue, err := q.RaiseJob(ctx, brokerdb.RaiseJobParams{Priority: int16(p), ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("broker: raise job %s: %w", id, err)
	}
	if p == jobs.PriorityInteractive {
		if err := q.NotifyJobs(ctx, queue); err != nil {
			return false, fmt.Errorf("broker: notify queue %s: %w", queue, err)
		}
	}
	return true, nil
}
