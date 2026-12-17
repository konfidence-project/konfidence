// Package db holds the pool, the transactions, and the migrations of the core.
// The rules are in SPEC.md.
package db

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
)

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
	URL      string // core.database.url
	MaxConns int32  // core.database.maxConns; 0 keeps the pgxpool default (D-317)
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
	// An old server refuses the parameters below, so the version comes first.
	if err := checkVersion(ctx, pc.ConnConfig.Copy()); err != nil {
		return nil, err
	}
	// Runtime parameters travel in the startup message, so they hold for the
	// whole life of a connection.
	pc.ConnConfig.RuntimeParams["statement_timeout"] = "5000"
	pc.ConnConfig.RuntimeParams["idle_in_transaction_session_timeout"] = "10000"
	pc.ConnConfig.RuntimeParams["transaction_timeout"] = "30000"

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
	const query = "SELECT current_setting('server_version_num')::int, current_setting('server_version')"
	if err := conn.QueryRow(ctx, query).Scan(&number, &name); err != nil {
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
