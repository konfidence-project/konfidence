package db

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// closeTimeout bounds the goodbye to the server; a dead connection must not
// stall Close.
const closeTimeout = 5 * time.Second

// Listener holds one connection of the pool that listens on one channel (D-850).
type Listener struct {
	conn *pgx.Conn

	// stop ends a running Wait, so that Close never races with a read.
	stop      context.CancelFunc
	stopCtx   context.Context
	waitMu    sync.Mutex // held by Wait, so Close starts after Wait returned
	closeOnce sync.Once
}

// Listen takes one connection of the pool and runs LISTEN on channel. The
// connection leaves the pool for good at Close, because a connection that
// listened must not serve another caller (D-850).
func (p *Pool) Listen(ctx context.Context, channel string) (*Listener, error) {
	if !validChannel(channel) {
		return nil, fmt.Errorf("db: listen: channel %q is not one or more lowercase letters", channel)
	}
	pc, err := p.pool.Acquire(ctx)
	if err != nil {
		return nil, fmt.Errorf("db: listen: acquire connection: %w", err)
	}
	return p.startListener(ctx, pc, channel)
}

func (p *Pool) startListener(ctx context.Context, pc *pgxpool.Conn, channel string) (*Listener, error) {
	// Hijack takes the connection out of the pool: Close ends it instead of
	// returning a connection that still listens.
	conn := pc.Hijack()
	if _, err := conn.Exec(ctx, "LISTEN "+channel); err != nil {
		closeConn(conn)
		return nil, fmt.Errorf("db: listen on %s: %w", channel, err)
	}
	stopCtx, stop := context.WithCancel(context.Background())
	return &Listener{conn: conn, stop: stop, stopCtx: stopCtx}, nil
}

// Wait returns the payload of the next notification. It returns an error when
// ctx ends, the listener closes, or the connection breaks; the caller then
// closes the listener and calls Listen again.
func (l *Listener) Wait(ctx context.Context) (string, error) {
	l.waitMu.Lock()
	defer l.waitMu.Unlock()
	if l.stopCtx.Err() != nil {
		return "", errors.New("db: listener is closed")
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	stopped := context.AfterFunc(l.stopCtx, cancel)
	defer stopped()

	n, err := l.conn.WaitForNotification(ctx)
	if err != nil {
		return "", fmt.Errorf("db: wait for notification: %w", err)
	}
	return n.Payload, nil
}

// Close ends the connection. It is safe to call more than once and while a
// Wait runs.
func (l *Listener) Close() {
	l.closeOnce.Do(func() {
		l.stop()
		l.waitMu.Lock()
		defer l.waitMu.Unlock()
		closeConn(l.conn)
	})
}

func closeConn(conn *pgx.Conn) {
	ctx, cancel := context.WithTimeout(context.Background(), closeTimeout)
	defer cancel()
	_ = conn.Close(ctx)
}

func validChannel(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < 'a' || r > 'z' {
			return false
		}
	}
	return true
}
