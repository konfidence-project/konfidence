package broker_test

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

func TestBroker(t *testing.T) {
	RegisterFailHandler(Fail)
	RunSpecs(t, "core job broker")
}

// migrations is the tree that the core binary embeds, so the job table has the
// shape that `konfidence schema migrate` gives it in production.
func migrations() fs.FS {
	return os.DirFS("../../migrations")
}

// migratedDatabase returns the URL of a fresh clone of the template database.
// Each driver and each row gets its own clone, so no row sees jobs of another.
func migratedDatabase() string {
	url, cleanup, err := dbtest.Clone(context.Background(), migrations())
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(cleanup)
	return url
}

// openPool opens a pool the way the core does, with the query tracer that
// admits only the generated queries of the broker (db spec §12).
func openPool(url string) *db.Pool {
	pool, err := db.Open(context.Background(), db.Config{URL: url, Tracer: dbtest.Tracer(GinkgoTB(), ".")})
	Expect(err).NotTo(HaveOccurred())
	DeferCleanup(pool.Close)
	return pool
}
