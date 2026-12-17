// Package dbtest hands out PostgreSQL databases to tests.
package dbtest

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"io/fs"
	"net/url"
	"os"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

const envURL = "KONFIDENCE_TEST_DATABASE_URL"

var (
	// cloneMu serialises clones: CREATE DATABASE ... TEMPLATE fails while
	// another session uses the template.
	cloneMu      sync.Mutex
	templateName string
	templateErr  error
	templateDone bool
)

// Clone returns the URL of a new database that holds every migration. The
// template is built once per process from the first migrations given.
func Clone(ctx context.Context, migrations fs.FS) (string, func(), error) {
	adminURL, err := adminURL()
	if err != nil {
		return "", nil, err
	}
	cloneMu.Lock()
	defer cloneMu.Unlock()

	if !templateDone {
		templateDone = true
		templateName, templateErr = buildTemplate(ctx, adminURL, migrations)
	}
	if templateErr != nil {
		return "", nil, templateErr
	}
	return create(ctx, adminURL, templateName)
}

// Empty returns the URL of a new database without any migration.
func Empty(ctx context.Context) (string, func(), error) {
	adminURL, err := adminURL()
	if err != nil {
		return "", nil, err
	}
	return create(ctx, adminURL, "")
}

func adminURL() (string, error) {
	u := os.Getenv(envURL)
	if u == "" {
		return "", fmt.Errorf("dbtest: %s is not set", envURL)
	}
	return u, nil
}

// buildTemplate leaves the template behind when the process ends: a test
// binary has no exit hook. The pid in the name keeps processes apart.
func buildTemplate(ctx context.Context, adminURL string, migrations fs.FS) (string, error) {
	name, err := uniqueName("kf_tpl")
	if err != nil {
		return "", err
	}
	if err := exec(ctx, adminURL, "CREATE DATABASE "+name); err != nil {
		return "", err
	}
	tplURL, err := withDatabase(adminURL, name)
	if err == nil {
		err = db.Migrate(ctx, tplURL, migrations)
	}
	if err != nil {
		_ = drop(context.WithoutCancel(ctx), adminURL, name)
		return "", fmt.Errorf("dbtest: build template: %w", err)
	}
	return name, nil
}

func create(ctx context.Context, adminURL, template string) (string, func(), error) {
	name, err := uniqueName("kf_test")
	if err != nil {
		return "", nil, err
	}
	stmt := "CREATE DATABASE " + name
	if template != "" {
		stmt += " TEMPLATE " + template
	}
	if err := exec(ctx, adminURL, stmt); err != nil {
		return "", nil, err
	}
	u, err := withDatabase(adminURL, name)
	if err != nil {
		_ = drop(context.WithoutCancel(ctx), adminURL, name)
		return "", nil, err
	}
	cleanup := func() {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		_ = drop(ctx, adminURL, name)
	}
	return u, cleanup, nil
}

func drop(ctx context.Context, adminURL, name string) error {
	return exec(ctx, adminURL, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE)")
}

func exec(ctx context.Context, adminURL, stmt string) error {
	conn, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		return fmt.Errorf("dbtest: connect: %w", err)
	}
	defer func() { _ = conn.Close(context.WithoutCancel(ctx)) }()
	if _, err := conn.Exec(ctx, stmt); err != nil {
		return fmt.Errorf("dbtest: %s: %w", stmt, err)
	}
	return nil
}

func withDatabase(rawURL, name string) (string, error) {
	u, err := url.Parse(rawURL)
	if err != nil {
		return "", fmt.Errorf("dbtest: parse %s: %w", envURL, err)
	}
	if u.Scheme == "" {
		return "", errors.New("dbtest: " + envURL + " must be a URL")
	}
	u.Path = "/" + name
	return u.String(), nil
}

func uniqueName(prefix string) (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", fmt.Errorf("dbtest: random name: %w", err)
	}
	return fmt.Sprintf("%s_%d_%s", prefix, os.Getpid(), hex.EncodeToString(b)), nil
}
