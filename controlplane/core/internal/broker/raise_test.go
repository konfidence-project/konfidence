package broker_test

import (
	"context"
	"time"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/wrapperspb"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	"konfidence.cloud/controlplane/core/internal/broker"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/internal/jobs"
)

var _ = Describe("A scan that a person asks for", func() {
	It("runs before the other waiting scans when its scan already waits", func() {
		pool := openPool(migratedDatabase())
		replica := startReplica(pool)
		enqueue(pool, replica.broker, scanRepository.Job(wrapperspb.String("repo-checkout-api")))
		enqueue(pool, replica.broker, scanRepository.Job(wrapperspb.String("repo-billing-api")))
		asked := enqueue(pool, replica.broker, scanRepository.Job(wrapperspb.String("repo-payments-api")))

		// A Developer presses "Scan now" on a repository whose scan already
		// waits, so the core raises that scan instead of enqueueing a second one.
		raised := raise(pool, replica.broker, asked, jobs.PriorityInteractive)

		Expect(raised).To(BeTrue())
		lease := claimOne(replica.jobs("scanner"), scanRepository.Queue(), scanRepository.Name())
		Expect(lease.GetRef().GetJobId()).To(Equal(asked.String()))
	})
})

// scanRepository is a kind of the scanner that waits at Normal, as the scans
// that the sweep starts do.
var scanRepository = jobs.NewKind[*wrapperspb.StringValue](queueOf("scanner")).
	Timeout(time.Minute).
	Attempts(3).
	Priority(jobs.PriorityNormal).
	Right("installation.operate")

func raise(pool *db.Pool, b *broker.Broker, id uuid.UUID, p jobs.Priority) bool {
	var raised bool
	err := pool.InTx(context.Background(), db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		var err error
		raised, err = b.Raise(ctx, tx, id, p)
		return err
	})
	Expect(err).NotTo(HaveOccurred())
	return raised
}
