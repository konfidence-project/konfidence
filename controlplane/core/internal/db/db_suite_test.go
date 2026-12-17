package db_test

import (
	"context"
	"io/fs"
	"os"
	"testing"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/db/dbtest"
)

func TestDB(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "core database")
}

// migrations hold the release table that the suite writes to, and a seed row
// whose count shows how often a migration ran.
func migrations() fs.FS {
	return os.DirFS("testdata/migrations")
}

// migratedDatabase returns the URL of a fresh database that holds every
// migration of testdata. The database is dropped after the spec.
func migratedDatabase(ctx context.Context) string {
	url, cleanup, err := dbtest.Clone(ctx, migrations())
	Expect(err).ToNot(HaveOccurred())
	DeferCleanup(cleanup)
	return url
}

// emptyDatabase returns the URL of a fresh database without any migration.
// The database is dropped after the spec.
func emptyDatabase(ctx context.Context) string {
	url, cleanup, err := dbtest.Empty(ctx)
	Expect(err).ToNot(HaveOccurred())
	DeferCleanup(cleanup)
	return url
}

// openPool opens a pool the way the core does. The suite runs its own SQL, so
// the pool carries no query tracer (D-584).
func openPool(ctx context.Context, url string, maxConns int32) *db.Pool {
	pool, err := db.Open(ctx, db.Config{URL: url, MaxConns: maxConns})
	Expect(err).ToNot(HaveOccurred())
	DeferCleanup(pool.Close)
	return pool
}

// releasesOf counts the stored releases of an application at a tag.
func releasesOf(ctx context.Context, r db.Reader, application, tag string) int {
	var n int
	err := r.QueryRow(ctx,
		`SELECT count(*) FROM release.release WHERE application = $1 AND tag = $2`,
		application, tag,
	).Scan(&n)
	Expect(err).ToNot(HaveOccurred())
	return n
}
