package broker

import (
	"context"
	brokerdb "konfidence.cloud/controlplane/core/internal/broker/internal/broker"
	"time"
)

// retentionLoop deletes finished jobs after their retention. A periodic job
// stays until its period has ended.
func (b *Broker) retentionLoop(ctx context.Context) {
	t := time.NewTicker(retentionInterval)
	defer t.Stop()
	for {
		b.cleanup(ctx)
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

func (b *Broker) cleanup(ctx context.Context) {
	kinds := make([]string, 0, len(b.schedules))
	seconds := make([]float64, 0, len(b.schedules))
	for _, s := range b.schedules {
		kinds = append(kinds, s.rec.Kind)
		seconds = append(seconds, s.period.Seconds())
	}
	cctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	n, err := queries(b.pool).DeleteFinishedJobs(cctx, brokerdb.DeleteFinishedJobsParams{
		CompletedSeconds: b.cfg.Retention.Completed.Seconds(),
		DeadSeconds:      b.cfg.Retention.Dead.Seconds(),
		PeriodKinds:      kinds,
		PeriodSeconds:    seconds,
	})
	if err != nil {
		if ctx.Err() == nil {
			b.log.Warn("retention failed", "error", err)
		}
		return
	}
	// A turn idle for as long as a dead job is kept holds no information any more.
	if _, err := queries(b.pool).DeleteIdleTurns(cctx, b.cfg.Retention.Dead.Seconds()); err != nil && ctx.Err() == nil {
		b.log.Warn("turn retention failed", "error", err)
	}
	if n > 0 {
		b.log.Info("deleted finished jobs", "count", n)
	}
}
