package core

import (
	"context"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"strconv"
	"sync"
	"time"

	"konfidence.cloud/controlplane/core/internal/db"
)

const (
	pingTimeout = time.Second
	// The runtime polls Ready every 250 ms, so the log repeats at this pace.
	missingLogEvery = 30 * time.Second
)

var versionPrefix = regexp.MustCompile(`^\d+`)

// embeddedVersions reads the version of each migration from the leading
// digits of its file name.
func embeddedVersions() ([]int64, error) {
	files, err := fs.Glob(migrations(), "*.sql")
	if err != nil {
		return nil, err
	}
	versions := make([]int64, 0, len(files))
	for _, f := range files {
		v, err := strconv.ParseInt(versionPrefix.FindString(f), 10, 64)
		if err != nil {
			return nil, fmt.Errorf("migration %q has no version: %w", f, err)
		}
		versions = append(versions, v)
	}
	return versions, nil
}

// readiness decides Ready of the core (core spec §8).
type readiness struct {
	pool   *db.Pool
	log    *slog.Logger
	wanted []int64

	mu         sync.Mutex
	lastLogged time.Time
	lastMiss   int64
}

func (r *readiness) Ready() error {
	ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
	defer cancel()

	var one int
	if err := r.pool.QueryRow(ctx, "SELECT 1").Scan(&one); err != nil {
		return fmt.Errorf("database: %w", err)
	}
	applied, err := r.applied(ctx)
	if err != nil {
		return err
	}
	for _, v := range r.wanted {
		if !applied[v] {
			r.logMissing(v)
			return fmt.Errorf("migration %d is missing", v)
		}
	}
	return nil
}

// applied returns the applied versions. A database that never ran goose has no
// version table, and that counts as nothing applied, not as a failure.
func (r *readiness) applied(ctx context.Context) (map[int64]bool, error) {
	var exists bool
	if err := r.pool.QueryRow(ctx, "SELECT to_regclass('public.goose_db_version') IS NOT NULL").Scan(&exists); err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	applied := map[int64]bool{}
	if !exists {
		return applied, nil
	}
	rows, err := r.pool.Query(ctx, "SELECT version_id FROM public.goose_db_version WHERE is_applied")
	if err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	defer rows.Close()
	for rows.Next() {
		var v int64
		if err := rows.Scan(&v); err != nil {
			return nil, fmt.Errorf("database: %w", err)
		}
		applied[v] = true
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("database: %w", err)
	}
	return applied, nil
}

func (r *readiness) logMissing(version int64) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.lastMiss == version && time.Since(r.lastLogged) < missingLogEvery {
		return
	}
	r.lastMiss, r.lastLogged = version, time.Now()
	r.log.Warn(fmt.Sprintf("database lacks migration %d, run konfidence schema migrate", version), "version", version)
}
