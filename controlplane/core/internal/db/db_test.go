package db_test

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/jackc/pgx/v5/pgconn"
	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/controlplane/core/internal/db"
)

var _ = Describe("The database of the core", func() {
	Context("when a query runs too long", func() {
		It("fails the request within 5 s and frees its connection", func(ctx SpecContext) {
			pool := openPool(ctx, emptyDatabase(ctx), 1)

			start := time.Now()
			_, err := pool.Exec(ctx, `SELECT pg_sleep(6)`)
			elapsed := time.Since(start)

			var pgErr *pgconn.PgError
			Expect(errors.As(err, &pgErr)).To(BeTrue(), "the slow query fails with a PostgreSQL error, got %v", err)
			Expect(pgErr.Code).To(Equal("57014"), "PostgreSQL cancels the statement")
			Expect(elapsed).To(BeNumerically("~", 5*time.Second, 500*time.Millisecond))

			By("serving the next request on the only connection of the pool")
			quick, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			_, err = pool.Exec(quick, `SELECT 1`)
			Expect(err).ToNot(HaveOccurred())
		}, SpecTimeout(15*time.Second))
	})

	Context("when a request hangs inside a transaction", func() {
		It("frees its connection within 10 s and stores none of its writes", func(ctx SpecContext) {
			url := migratedDatabase(ctx)
			pool := openPool(ctx, url, 1)
			observer := openPool(ctx, url, 1)

			inside := make(chan struct{})
			release := make(chan struct{})
			done := make(chan error, 1)
			go func() {
				defer GinkgoRecover()
				done <- pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
					if _, err := tx.Exec(ctx,
						`INSERT INTO release.release (application, tag) VALUES ('checkout-api', '1.4.2')`,
					); err != nil {
						return err
					}
					close(inside)
					<-release
					return nil
				})
			}()

			Eventually(inside).WithTimeout(time.Second).Should(BeClosed())
			Eventually(func(g Gomega) int {
				return sessionsIdleInTransaction(ctx, g, observer)
			}).WithTimeout(time.Second).Should(Equal(1), "the hanging request holds a transaction open")
			Eventually(func(g Gomega) int {
				return sessionsIdleInTransaction(ctx, g, observer)
			}).WithTimeout(11*time.Second).WithPolling(100*time.Millisecond).
				Should(BeZero(), "PostgreSQL ends the hanging transaction")

			close(release)
			Eventually(done).WithTimeout(time.Second).Should(Receive(HaveOccurred()),
				"the request learns that its transaction ended")

			By("serving the next request on the only connection of the pool")
			quick, cancel := context.WithTimeout(ctx, time.Second)
			defer cancel()
			Expect(releasesOf(quick, pool, "checkout-api", "1.4.2")).To(BeZero())
		}, SpecTimeout(20*time.Second))
	})

	Context("when two operators change the same thing at once", func() {
		It("commits both changes", func(ctx SpecContext) {
			pool := openPool(ctx, migratedDatabase(ctx), 0)

			// Each operator reads the approvals before either writes, so the
			// two transactions conflict on their first attempt.
			var readA, readB sync.Once
			aRead := make(chan struct{})
			bRead := make(chan struct{})
			approve := func(ownRead *sync.Once, own chan struct{}, other <-chan struct{}) func(context.Context, db.Tx) error {
				return func(ctx context.Context, tx db.Tx) error {
					var approvals int
					if err := tx.QueryRow(ctx,
						`SELECT approvals FROM release.release WHERE application = 'checkout-api' AND tag = '1.4.1'`,
					).Scan(&approvals); err != nil {
						return err
					}
					ownRead.Do(func() { close(own) })
					select {
					case <-other:
					case <-ctx.Done():
						return ctx.Err()
					}
					_, err := tx.Exec(ctx,
						`UPDATE release.release SET approvals = $1, updated_at = now(), version = version + 1
						 WHERE application = 'checkout-api' AND tag = '1.4.1'`,
						approvals+1,
					)
					return err
				}
			}

			serializable := db.TxOptions{Isolation: db.Serializable}
			var wg sync.WaitGroup
			results := make([]error, 2)
			wg.Go(func() { results[0] = pool.InTx(ctx, serializable, approve(&readA, aRead, bRead)) })
			wg.Go(func() { results[1] = pool.InTx(ctx, serializable, approve(&readB, bRead, aRead)) })
			wg.Wait()

			Expect(results[0]).ToNot(HaveOccurred(), "the first operator's approval succeeds")
			Expect(results[1]).ToNot(HaveOccurred(), "the second operator's approval succeeds")

			var approvals int
			Expect(pool.QueryRow(ctx,
				`SELECT approvals FROM release.release WHERE application = 'checkout-api' AND tag = '1.4.1'`,
			).Scan(&approvals)).To(Succeed())
			Expect(approvals).To(Equal(2), "both approvals are stored")
		}, SpecTimeout(15*time.Second))
	})

	Context("when a request fails after it wrote", func() {
		It("leaves no half-written change", func(ctx SpecContext) {
			pool := openPool(ctx, migratedDatabase(ctx), 0)
			failure := errors.New("the scan of checkout-api 1.4.2 found a critical finding")

			err := pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
				for _, tag := range []string{"1.4.2", "1.4.3"} {
					if _, err := tx.Exec(ctx,
						`INSERT INTO release.release (application, tag) VALUES ('checkout-api', $1)`, tag,
					); err != nil {
						return err
					}
				}
				return failure
			})

			Expect(err).To(MatchError(failure), "the request reports its own failure")
			Expect(releasesOf(ctx, pool, "checkout-api", "1.4.2")).To(BeZero())
			Expect(releasesOf(ctx, pool, "checkout-api", "1.4.3")).To(BeZero())
		}, SpecTimeout(15*time.Second))
	})

	Context("when an operator repeats an upgrade", func() {
		It("succeeds and changes nothing the second time", func(ctx SpecContext) {
			url := emptyDatabase(ctx)

			Expect(db.Migrate(ctx, url, migrations())).To(Succeed(), "the first upgrade")
			Expect(db.Migrate(ctx, url, migrations())).To(Succeed(), "the repeated upgrade")

			pool := openPool(ctx, url, 0)
			Expect(releasesOf(ctx, pool, "checkout-api", "1.4.1")).To(Equal(1),
				"each migration ran once")
		}, SpecTimeout(30*time.Second))
	})

	Context("when two upgrades start at once", func() {
		It("lets both succeed and applies each migration once", func(ctx SpecContext) {
			url := emptyDatabase(ctx)

			var wg sync.WaitGroup
			results := make([]error, 2)
			wg.Go(func() { results[0] = db.Migrate(ctx, url, migrations()) })
			wg.Go(func() { results[1] = db.Migrate(ctx, url, migrations()) })
			wg.Wait()

			Expect(results[0]).ToNot(HaveOccurred(), "the first upgrade")
			Expect(results[1]).ToNot(HaveOccurred(), "the second upgrade")

			pool := openPool(ctx, url, 0)
			Expect(releasesOf(ctx, pool, "checkout-api", "1.4.1")).To(Equal(1),
				"each migration ran once")
		}, SpecTimeout(30*time.Second))
	})
})

// sessionsIdleInTransaction counts the other sessions of the database that hold
// a transaction open while they wait on the core.
func sessionsIdleInTransaction(ctx context.Context, g Gomega, r db.Reader) int {
	var n int
	err := r.QueryRow(ctx,
		`SELECT count(*) FROM pg_stat_activity
		 WHERE datname = current_database() AND pid <> pg_backend_pid() AND state = 'idle in transaction'`,
	).Scan(&n)
	g.Expect(err).ToNot(HaveOccurred())
	return n
}
