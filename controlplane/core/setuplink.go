package core

import (
	"context"
	"errors"
	"time"

	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/setup"
)

const readyPoll = 250 * time.Millisecond

// logSetupLink waits until the core is ready, then logs one setup link for a
// developer (core spec §8, setup spec §9). A failure never stops the core.
func (s *service) logSetupLink(ctx context.Context) {
	for s.ready.Ready() != nil {
		select {
		case <-ctx.Done():
			return
		case <-time.After(readyPoll):
		}
	}

	var link string
	var expiresAt time.Time
	err := s.pool.InTx(ctx, db.TxOptions{Isolation: db.Serializable}, func(ctx context.Context, tx db.Tx) error {
		var err error
		link, expiresAt, err = setup.CreateLink(ctx, tx, s.publicURL)
		return err
	})
	switch {
	case errors.Is(err, setup.ErrClosed):
	case err != nil:
		s.log.Error("create setup link", "error", err)
	default:
		s.log.Info("setup link", "url", link, "expires_at", expiresAt)
	}
}
