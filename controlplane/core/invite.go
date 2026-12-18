package core

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/setup"
	"konfidence.cloud/internal/runtime"
)

// ErrSetupClosed reports that a superadmin exists, so no setup link is possible.
var ErrSetupClosed = errors.New("a superadmin exists")

// InviteSuperadmin creates a setup link without starting the core.
func InviteSuperadmin(ctx context.Context, configPath string) (link string, expiresAt time.Time, err error) {
	return inviteSuperadmin(ctx, configPath, nil)
}

// inviteSuperadmin takes the tracer so tests can watch the statements.
func inviteSuperadmin(ctx context.Context, configPath string, tracer pgx.QueryTracer) (link string, expiresAt time.Time, err error) {
	pool, publicURL, err := openForCommand(ctx, configPath, tracer)
	if err != nil {
		return "", time.Time{}, err
	}
	defer pool.Close()

	err = pool.InTx(ctx, db.TxOptions{Isolation: db.Serializable}, func(ctx context.Context, tx db.Tx) error {
		var err error
		link, expiresAt, err = setup.CreateLink(ctx, tx, publicURL)
		return err
	})
	if errors.Is(err, setup.ErrClosed) {
		return "", time.Time{}, ErrSetupClosed
	}
	if err != nil {
		return "", time.Time{}, fmt.Errorf("create setup link: %w", err)
	}
	return link, expiresAt, nil
}

// openForCommand loads the configuration and opens the database for a command
// that starts no process, such as invite and reset.
func openForCommand(ctx context.Context, configPath string, tracer pgx.QueryTracer) (*db.Pool, *url.URL, error) {
	cfg, err := runtime.LoadSection(configPath, "core", defaultConfig())
	if err != nil {
		return nil, nil, err
	}
	publicURL, err := runtime.LoadPublicURL(configPath)
	if err != nil {
		return nil, nil, err
	}
	if publicURL == nil {
		return nil, nil, errors.New("publicURL must be set")
	}
	pool, err := db.Open(ctx, db.Config{URL: cfg.Database.URL, MaxConns: cfg.Database.MaxConns, Tracer: tracer})
	if err != nil {
		return nil, nil, fmt.Errorf("open database: %w", err)
	}
	return pool, publicURL, nil
}
