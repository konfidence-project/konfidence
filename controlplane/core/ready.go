package core

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"sync/atomic"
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
	// started turns true once the start steps of the keyring have passed.
	started atomic.Bool

	mu         sync.Mutex
	lastLogged time.Time
	lastMiss   int64
}

func (r *readiness) Ready() error {
	if err := r.migrated(); err != nil {
		return err
	}
	if !r.started.Load() {
		return errors.New("keyring not started")
	}
	return nil
}

// migrated checks the database alone, without the keyring.
func (r *readiness) migrated() error {
	ctx, cancel := context.WithTimeout(context.Background(), pingTimeout)
	defer cancel()

	if err := r.pool.Ping(ctx); err != nil {
		return err
	}
	versions, err := r.pool.AppliedVersions(ctx)
	if err != nil {
		return err
	}
	for _, v := range r.wanted {
		if !slices.Contains(versions, v) {
			r.logMissing(v)
			return fmt.Errorf("migration %d is missing", v)
		}
	}
	return nil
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
