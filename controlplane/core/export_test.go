package core

import (
	"context"
	"io/fs"
	"time"

	"connectrpc.com/connect/v2"

	. "github.com/onsi/ginkgo/v2"

	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/broker"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/db/dbtest"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/jobs/catalog"
	"konfidence.cloud/internal/runtime"
)

// NewTestComponent builds the core with public methods that only tests
// register, such as the chain test service of D-577, and with the UI files a
// test chooses. A nil ui keeps the embedded UI of the binary. Every statement
// the core sends passes the query tracer of db spec §12 (D-312).
func NewTestComponent(publicMethods []connect.Method, ui fs.FS) runtime.Component {
	return newComponent(options{
		publicMethods: publicMethods,
		ui:            ui,
		queryTracer:   dbtest.Tracer(GinkgoTB(), "."),
	})
}

// NewTestComponentWithClock is NewTestComponent with a clock for the login
// attempts. A clock that stands still keeps a wait from running out while a
// test runs.
func NewTestComponentWithClock(publicMethods []connect.Method, ui fs.FS, now func() time.Time) runtime.Component {
	return newComponent(options{
		publicMethods: publicMethods,
		ui:            ui,
		queryTracer:   dbtest.Tracer(GinkgoTB(), "."),
		now:           now,
	})
}

// TestJobs stores jobs in the database of a core that
// NewTestComponentWithJobs built, as a service of the core does.
type TestJobs struct {
	ready  chan struct{}
	broker *broker.Broker
	pool   *db.Pool
}

// NewTestComponentWithJobs builds the core with the given queues in place of
// the catalog, which holds none yet (D-855). The returned TestJobs reaches the
// broker of the core once the core has started.
func NewTestComponentWithJobs(queues ...jobs.Queue) (runtime.Component, *TestJobs) {
	j := &TestJobs{ready: make(chan struct{})}
	return newComponent(options{
		queryTracer: dbtest.Tracer(GinkgoTB(), "."),
		jobQueues:   queues,
		brokerCreated: func(b *broker.Broker, pool *db.Pool) {
			j.broker, j.pool = b, pool
			close(j.ready)
		},
	}), j
}

// NewTestComponentWithScans builds the core with the queues of the catalog and
// a sweep of the repositories every sweep, in place of the minute of the
// catalog, so a test that acts as the scanner waits no minute (plan 12). The
// returned TestJobs reaches the broker of the core once the core has started.
func NewTestComponentWithScans(sweep time.Duration) (runtime.Component, *TestJobs) {
	j := &TestJobs{ready: make(chan struct{})}
	return newComponent(options{
		queryTracer: dbtest.Tracer(GinkgoTB(), "."),
		jobQueues:   catalog.Queues(),
		jobSchedules: []jobs.Schedule{
			jobs.Every(sweep, catalog.SweepRepositories.Job(&jobsv1alpha1.SweepRepositories{})),
		},
		brokerCreated: func(b *broker.Broker, pool *db.Pool) {
			j.broker, j.pool = b, pool
			close(j.ready)
		},
	}), j
}

// Enqueue stores the drafts in one transaction, as the change that causes them
// does (jobs spec §6).
func (j *TestJobs) Enqueue(ctx context.Context, drafts ...jobs.Draft) error {
	select {
	case <-j.ready:
	case <-ctx.Done():
		return ctx.Err()
	}
	return j.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		_, err := j.broker.Enqueue(ctx, tx, drafts...)
		return err
	})
}

// InviteSuperadminTraced creates a setup link as InviteSuperadmin does, with
// every statement under the query tracer of db spec §12 (D-619).
func InviteSuperadminTraced(ctx context.Context, configPath string) (link string, expiresAt time.Time, err error) {
	return inviteSuperadmin(ctx, configPath, dbtest.Tracer(GinkgoTB(), "."))
}

// ResetSuperadminTraced creates a reset link as ResetSuperadmin does, with
// every statement under the query tracer of db spec §12 (D-619).
func ResetSuperadminTraced(ctx context.Context, configPath, email string) (link string, expiresAt time.Time, err error) {
	return resetSuperadmin(ctx, configPath, email, dbtest.Tracer(GinkgoTB(), "."))
}
