package core

import (
	"context"
	"embed"
	"fmt"
	"io/fs"

	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/internal/runtime"
)

//go:embed migrations/*.sql
var migrationFiles embed.FS

// migrations returns the embedded files at the root of the tree, as goose
// expects them.
func migrations() fs.FS {
	sub, err := fs.Sub(migrationFiles, "migrations")
	if err != nil {
		// The directory is embedded, so this cannot fail at run time.
		panic(err)
	}
	return sub
}

// MigrateSchema applies the migrations the database lacks. The core never
// does this on start (D-195).
func MigrateSchema(ctx context.Context, configPath string) error {
	cfg, err := runtime.LoadSection(configPath, "core", defaultConfig())
	if err != nil {
		return err
	}
	if err := db.Migrate(ctx, cfg.Database.URL, migrations()); err != nil {
		return fmt.Errorf("migrate schema: %w", err)
	}
	return nil
}
