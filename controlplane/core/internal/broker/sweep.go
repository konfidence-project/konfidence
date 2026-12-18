package broker

import (
	"context"
	"errors"
	brokerdb "konfidence.cloud/controlplane/core/internal/broker/internal/broker"
	"time"

	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

const sweepBatch = 100

// sweepLoop fails expired leases. A replica sweeps only after it held database
// access for one full lease time, so an outage never fails running jobs, whose
// subscribers cannot heartbeat meanwhile (D-271).
func (b *Broker) sweepLoop(ctx context.Context) {
	t := time.NewTicker(b.cfg.Sweep)
	defer t.Stop()
	var healthySince time.Time
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		if err := b.pool.Ping(ctx); err != nil {
			if ctx.Err() == nil {
				b.log.Warn("sweep paused, the database is unreachable", "error", err)
			}
			healthySince = time.Time{}
			continue
		}
		if healthySince.IsZero() {
			healthySince = time.Now()
		}
		if time.Since(healthySince) < b.cfg.LeaseTime {
			continue
		}
		if err := b.sweep(ctx); err != nil {
			if ctx.Err() == nil {
				b.log.Warn("sweep failed", "error", err)
			}
			healthySince = time.Time{}
		}
	}
}

// sweep fails every leased job whose lease or deadline has passed, as a fail
// does (jobs spec section 10). SKIP LOCKED keeps two sweeps apart.
func (b *Broker) sweep(ctx context.Context) error {
	for {
		var n int
		err := b.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
			q := queries(tx)
			rows, err := q.LockExpiredJobs(ctx, sweepBatch)
			if err != nil {
				return err
			}
			n = len(rows)
			for _, row := range rows {
				owner := b.queues[row.Queue].Owner
				_, err := q.FailJob(ctx, brokerdb.FailJobParams{
					BackoffSeconds: b.backoff(int(row.Attempt)).Seconds(),
					Message:        truncate("the lease expired; see the log of "+owner, b.cfg.ErrorLength),
					ID:             row.ID,
				})
				if err != nil && !errors.Is(err, pgx.ErrNoRows) {
					return err
				}
			}
			return nil
		})
		if err != nil {
			return err
		}
		if n < sweepBatch {
			return nil
		}
	}
}
