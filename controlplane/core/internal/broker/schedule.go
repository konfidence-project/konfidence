package broker

import (
	"context"
	brokerdb "konfidence.cloud/controlplane/core/internal/broker/internal/broker"
	"time"

	"github.com/google/uuid"

	"konfidence.cloud/internal/jobs"
)

// schedule is a validated schedule of the broker.
type schedule struct {
	rec            jobs.Record
	period         time.Duration
	org, proj, app uuid.NullUUID
}

// scheduleLoop makes every replica try each schedule once per claim recheck,
// without a leader. The unique index admits one job per period (D-254).
func (b *Broker) scheduleLoop(ctx context.Context) {
	if len(b.schedules) == 0 {
		return
	}
	t := time.NewTicker(b.cfg.ClaimRecheck)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		b.enqueueSchedules(ctx)
	}
}

// enqueueSchedules inserts the job of each schedule for the current period.
// The statement takes the period from now() of the database, skips a period
// while the last job of the kind waits or runs, and never makes up missed ones.
func (b *Broker) enqueueSchedules(ctx context.Context) {
	q := queries(b.pool)
	for _, s := range b.schedules {
		cctx, cancel := context.WithTimeout(ctx, 5*time.Second)
		_, err := q.InsertScheduledJob(cctx, brokerdb.InsertScheduledJobParams{
			Queue:          s.rec.Queue,
			Kind:           s.rec.Kind,
			Args:           s.rec.Args,
			Priority:       int16(s.rec.Priority),
			MaxAttempts:    int32(s.rec.MaxAttempts),
			TimeoutSeconds: s.rec.Timeout.Seconds(),
			OrganisationID: s.org,
			ProjectID:      s.proj,
			ApplicationID:  s.app,
			RequiredRight:  s.rec.Right,
			PeriodSeconds:  s.period.Seconds(),
		})
		cancel()
		if err != nil && ctx.Err() == nil {
			b.log.Warn("enqueue of a schedule failed", "kind", s.rec.Kind, "error", err)
		}
	}
}
