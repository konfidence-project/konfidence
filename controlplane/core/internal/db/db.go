// Package db holds the pool, the transactions, and the migrations of the core.
// The rules are in SPEC.md.
package db

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

// ErrStale reports an update whose version no longer matches the row (D-320).
var ErrStale = errors.New("db: stale version")

// Reader matches the DBTX interface that sqlc generates for pgx/v5.
type Reader interface {
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	CopyFrom(ctx context.Context, table pgx.Identifier, cols []string, src pgx.CopyFromSource) (int64, error)
	SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults
}

// Tx is an open transaction. The unexported method keeps other packages from satisfying it.
type Tx interface {
	Reader
	open()
}

type Isolation int

const (
	ReadCommitted Isolation = iota // the default (D-298)
	Serializable
)

type Config struct {
	URL      string          // core.database.url
	MaxConns int32           // core.database.maxConns; 0 keeps the pgxpool default (D-317)
	Tracer   pgx.QueryTracer // nil in production
}

type TxOptions struct {
	Isolation Isolation
}

// Pool is the connection pool of one core replica. It satisfies Reader and,
// on purpose, not Tx.
type Pool struct {
	pool *pgxpool.Pool
}

// Open connects to PostgreSQL with the time limits of SPEC.md section 6 on
// every connection.
func Open(ctx context.Context, cfg Config) (*Pool, error) {
	pc, err := pgxpool.ParseConfig(cfg.URL)
	if err != nil {
		return nil, fmt.Errorf("db: parse url: %w", err)
	}
	if cfg.MaxConns > 0 {
		pc.MaxConns = cfg.MaxConns
	}
	if cfg.Tracer != nil {
		pc.ConnConfig.Tracer = cfg.Tracer
	}
	// An old server refuses the parameters below, so the version comes first.
	if err := checkVersion(ctx, pc.ConnConfig.Copy()); err != nil {
		return nil, err
	}
	// Runtime parameters travel in the startup message, so they hold for the
	// whole life of a connection.
	for k, v := range sessionSettings {
		pc.ConnConfig.RuntimeParams[k] = v
	}

	p, err := pgxpool.NewWithConfig(ctx, pc)
	if err != nil {
		return nil, fmt.Errorf("db: open pool: %w", err)
	}
	if err := p.Ping(ctx); err != nil {
		p.Close()
		return nil, fmt.Errorf("db: ping: %w", err)
	}
	return &Pool{pool: p}, nil
}

// minVersion is PostgreSQL 18, which brings uuidv7 (D-323).
const minVersion = 180000

func checkVersion(ctx context.Context, cfg *pgx.ConnConfig) error {
	conn, err := pgx.ConnectConfig(ctx, cfg)
	if err != nil {
		return fmt.Errorf("db: connect: %w", err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	var number int
	var name string
	if err := conn.QueryRow(ctx, sqlServerVersion).Scan(&number, &name); err != nil {
		return fmt.Errorf("db: read server version: %w", err)
	}
	if number < minVersion {
		return fmt.Errorf("db: the server runs PostgreSQL %s, and konfidence needs 18 or later", name)
	}
	return nil
}

// Close waits until every connection is back, then closes the pool.
func (p *Pool) Close() { p.pool.Close() }

func (p *Pool) Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error) {
	return p.pool.Exec(ctx, sql, args...)
}

func (p *Pool) Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error) {
	return p.pool.Query(ctx, sql, args...)
}

func (p *Pool) QueryRow(ctx context.Context, sql string, args ...any) pgx.Row {
	return p.pool.QueryRow(ctx, sql, args...)
}

func (p *Pool) CopyFrom(ctx context.Context, table pgx.Identifier, cols []string, src pgx.CopyFromSource) (int64, error) {
	return p.pool.CopyFrom(ctx, table, cols, src)
}

func (p *Pool) SendBatch(ctx context.Context, b *pgx.Batch) pgx.BatchResults {
	return p.pool.SendBatch(ctx, b)
}

const pingTimeout = time.Second

// Ping is the readiness probe: one round trip within a second.
func (p *Pool) Ping(ctx context.Context) error {
	ctx, cancel := context.WithTimeout(ctx, pingTimeout)
	defer cancel()
	var one int
	if err := p.pool.QueryRow(ctx, sqlPing).Scan(&one); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	return nil
}

// AppliedVersions returns the applied goose versions. A database that never ran
// goose has no version table, and that counts as nothing applied, not as a failure.
func (p *Pool) AppliedVersions(ctx context.Context) ([]int64, error) {
	var exists bool
	if err := p.pool.QueryRow(ctx, sqlHasVersions).Scan(&exists); err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	if !exists {
		return nil, nil
	}
	rows, err := p.pool.Query(ctx, sqlVersions)
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	defer rows.Close()
	var versions []int64
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("database: %w", err)
		}
		versions = append(versions, v)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	return versions, nil
}
