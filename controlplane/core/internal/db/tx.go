package db

import (
	"context"
	"errors"
	"fmt"
	"math/rand/v2"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"konfidence.cloud/internal/runtime"
)

const maxRetries = 3

var errNested = errors.New("db: transaction opened inside a transaction")

type tx struct{ pgx.Tx }

func (tx) open() {}

// InTx runs fn in a transaction and commits when fn returns nil. A Serializable
// transaction runs again on a serialization failure or a deadlock.
func (p *Pool) InTx(ctx context.Context, opts TxOptions, fn func(ctx context.Context, tx Tx) error) error {
	if runtime.InTransaction(ctx) {
		return errNested
	}
	txOpts := pgx.TxOptions{IsoLevel: pgx.ReadCommitted}
	retries := 0
	if opts.Isolation == Serializable {
		txOpts.IsoLevel = pgx.Serializable
		retries = maxRetries
	}

	for attempt := 0; ; attempt++ {
		err := p.runTx(ctx, txOpts, func(ctx context.Context, t pgx.Tx) error {
			return fn(ctx, tx{t})
		})
		if err == nil || attempt >= retries || !retryable(err) {
			return err
		}
		// Jitter keeps two conflicting transactions from colliding again in lockstep (D-318).
		wait := time.Duration(rand.Int64N(int64(10*time.Millisecond)<<(attempt+1) + 1))
		select {
		case <-time.After(wait):
		case <-ctx.Done():
			return ctx.Err()
		}
	}
}

// InReadTx runs fn in a read-only Repeatable Read transaction (D-299).
func (p *Pool) InReadTx(ctx context.Context, fn func(ctx context.Context, r Reader) error) error {
	if runtime.InTransaction(ctx) {
		return errNested
	}
	opts := pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}
	return p.runTx(ctx, opts, func(ctx context.Context, t pgx.Tx) error {
		return fn(ctx, tx{t})
	})
}

func (p *Pool) runTx(ctx context.Context, opts pgx.TxOptions, fn func(ctx context.Context, t pgx.Tx) error) (err error) {
	t, err := p.pool.BeginTx(ctx, opts)
	if err != nil {
		return fmt.Errorf("db: begin: %w", err)
	}
	committed := false
	defer func() {
		if committed {
			return
		}
		// The request context may be cancelled already, so the rollback gets its own.
		rbCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
		defer cancel()
		_ = t.Rollback(rbCtx)
	}()

	if err := fn(runtime.MarkTransaction(ctx), t); err != nil {
		return err
	}
	if err := t.Commit(ctx); err != nil {
		return fmt.Errorf("db: commit: %w", err)
	}
	committed = true
	return nil
}

func retryable(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && (pgErr.Code == "40001" || pgErr.Code == "40P01")
}
