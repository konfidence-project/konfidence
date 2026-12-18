package broker

import (
	"context"
	"fmt"
	brokerdb "konfidence.cloud/controlplane/core/internal/broker/internal/broker"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/internal/jobs"
)

// Enqueue stores drafts in the transaction of the caller and returns their IDs
// in the order of the drafts. A rolled-back transaction leaves no job (D-041).
// Only a draft of priority Interactive sends a notification (D-264).
func (b *Broker) Enqueue(ctx context.Context, tx db.Tx, drafts ...jobs.Draft) ([]uuid.UUID, error) {
	q := queries(tx)
	ids := make([]uuid.UUID, 0, len(drafts))
	notify := map[string]struct{}{}
	for _, d := range drafts {
		rec, err := d.Record()
		if err != nil {
			return nil, fmt.Errorf("broker: enqueue: %w", err)
		}
		if _, ok := b.queues[rec.Queue]; !ok {
			return nil, fmt.Errorf("broker: enqueue %s: queue %q is not one of the queues of the broker", rec.Kind, rec.Queue)
		}
		org, proj, app, err := scopeIDs(rec.Scope)
		if err != nil {
			return nil, fmt.Errorf("broker: enqueue %s: %w", rec.Kind, err)
		}
		runAt := pgtype.Timestamptz{}
		if !rec.RunAt.IsZero() {
			runAt = pgtype.Timestamptz{Time: rec.RunAt, Valid: true}
		}
		id, err := q.EnqueueJob(ctx, brokerdb.EnqueueJobParams{
			Queue:          rec.Queue,
			Kind:           rec.Kind,
			Args:           rec.Args,
			Priority:       int16(rec.Priority),
			MaxAttempts:    int32(rec.MaxAttempts),
			TimeoutSeconds: rec.Timeout.Seconds(),
			RunAt:          runAt,
			OrganisationID: org,
			ProjectID:      proj,
			ApplicationID:  app,
			RequiredRight:  rec.Right,
		})
		if err != nil {
			return nil, fmt.Errorf("broker: enqueue %s: %w", rec.Kind, err)
		}
		ids = append(ids, id)
		if rec.Priority == jobs.PriorityInteractive {
			notify[rec.Queue] = struct{}{}
		}
	}
	for queue := range notify {
		if err := q.NotifyJobs(ctx, queue); err != nil {
			return nil, fmt.Errorf("broker: notify queue %s: %w", queue, err)
		}
	}
	return ids, nil
}

// scopeIDs parses the scope of a record into the nullable columns.
func scopeIDs(s jobs.Scope) (org, proj, app uuid.NullUUID, err error) {
	parse := func(name, v string) (uuid.NullUUID, error) {
		if v == "" {
			return uuid.NullUUID{}, nil
		}
		id, err := uuid.Parse(v)
		if err != nil {
			return uuid.NullUUID{}, fmt.Errorf("the %s of the scope is no UUID: %w", name, err)
		}
		return uuid.NullUUID{UUID: id, Valid: true}, nil
	}
	if org, err = parse("organisation", s.Organisation); err != nil {
		return
	}
	if proj, err = parse("project", s.Project); err != nil {
		return
	}
	app, err = parse("application", s.Application)
	return
}
