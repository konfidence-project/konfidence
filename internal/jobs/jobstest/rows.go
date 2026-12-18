package jobstest

import (
	"context"
	"errors"
	"fmt"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/onsi/ginkgo/v2"
	"github.com/onsi/gomega"
	"google.golang.org/protobuf/types/known/wrapperspb"

	jobsv1 "konfidence.cloud/api/konfidence/internalapi/jobs/v1"
	"konfidence.cloud/api/konfidence/internalapi/jobs/v1/jobsv1connect"
	"konfidence.cloud/internal/jobs"
)

// rowTimeout caps every row (jobstest spec §5).
const rowTimeout = 10 * time.Second

// Two organisations of one installation. Scopes are stored as UUIDs.
const (
	acme   = "0193f6a2-1c4e-7b10-8a3d-5e2f9c4b7a01"
	globex = "0193f6a2-1c4e-7b10-8a3d-5e2f9c4b7a02"
)

func declareRows(newDriver func() Driver) {
	declareLeaseRows(newDriver)
	declareOrderRows(newDriver)
	declareFailureRows(newDriver)
	declareOwnershipRows(newDriver)
}

func declareLeaseRows(newDriver func() Driver) {
	ginkgo.Context("when a builder crashes while it runs a build", func() {
		ginkgo.It("runs the build again as a second attempt once the lease expires, and shows that the lease expired", func(ctx ginkgo.SpecContext) {
			d := newDriver()
			builder := jobService(d, "builder")
			id := d.Enqueue(buildRelease.Job(wrapperspb.String("checkout-api 1.4.2")))

			first := claimUntilLeased(ctx, builder, builds, 1, buildRelease.Name())
			gomega.Expect(first[0].GetRef().GetJobId()).To(gomega.Equal(id))

			// The crashed builder sends no heartbeat and no outcome.
			second := claimUntilLeased(ctx, builder, builds, 1, buildRelease.Name())
			gomega.Expect(second[0].GetRef().GetJobId()).To(gomega.Equal(id))
			gomega.Expect(second[0].GetAttempt()).To(gomega.BeEquivalentTo(2))
			gomega.Expect(d.Get(id).Errors).To(gomega.Equal([]string{"the lease expired; see the log of builder"}))
		}, ginkgo.NodeTimeout(rowTimeout))
	})

	ginkgo.Context("when five builds wait for a builder with a capacity of 2", func() {
		ginkgo.It("leases at most two builds to it", func(ctx ginkgo.SpecContext) {
			d := newDriver()
			builder := jobService(d, "builder")
			ids := enqueueBuilds(d, 5)

			leases := claimUntilLeased(ctx, builder, builds, 2, buildRelease.Name())
			gomega.Expect(len(leases)).To(gomega.BeNumerically("<=", 2))

			leased := 0
			for _, id := range ids {
				if d.Get(id).State == "leased" {
					leased++
				}
			}
			gomega.Expect(leased).To(gomega.Equal(len(leases)))
		}, ginkgo.NodeTimeout(rowTimeout))
	})

	ginkgo.Context("when a worker deploy hands back a running build", func() {
		ginkgo.It("gives the build back its place first in line, without using an attempt", func(ctx ginkgo.SpecContext) {
			d := newDriver()
			builder := jobService(d, "builder")
			ids := enqueueBuilds(d, 2)

			leases := claimUntilLeased(ctx, builder, builds, 1, buildRelease.Name())
			gomega.Expect(leases[0].GetRef().GetJobId()).To(gomega.Equal(ids[0]))
			_, err := builder.Complete(ctx, &jobsv1.CompleteRequest{
				Lease:   leases[0].GetRef(),
				Outcome: &jobsv1.CompleteRequest_Release{Release: &jobsv1.Release{}},
			})
			gomega.Expect(err).NotTo(gomega.HaveOccurred())

			released := d.Get(ids[0])
			gomega.Expect(released.State).To(gomega.Equal("available"))
			gomega.Expect(released.Attempt).To(gomega.BeZero())

			again := claimUntilLeased(ctx, builder, builds, 1, buildRelease.Name())
			gomega.Expect(again[0].GetRef().GetJobId()).To(gomega.Equal(ids[0]))
			gomega.Expect(again[0].GetAttempt()).To(gomega.BeEquivalentTo(1))
		}, ginkgo.NodeTimeout(rowTimeout))
	})
}

func declareOrderRows(newDriver func() Driver) {
	ginkgo.Context("when a person starts a build while other builds wait", func() {
		ginkgo.It("leases the build of the person first", func(ctx ginkgo.SpecContext) {
			d := newDriver()
			builder := jobService(d, "builder")
			enqueueBuilds(d, 3)
			started := d.Enqueue(buildRelease.Job(wrapperspb.String("checkout-api 1.4.2")).Priority(jobs.PriorityInteractive))

			leases := claimUntilLeased(ctx, builder, builds, 1, buildRelease.Name())
			gomega.Expect(leases[0].GetRef().GetJobId()).To(gomega.Equal(started))
		}, ginkgo.NodeTimeout(rowTimeout))
	})

	ginkgo.Context("when one organisation has a backlog of 50 builds and another organisation starts one", func() {
		ginkgo.It("leases the build of the other organisation among two builds that a builder claims at once", func(ctx ginkgo.SpecContext) {
			d := newDriver()
			builder := jobService(d, "builder")
			for i := range 50 {
				d.Enqueue(buildRelease.Job(wrapperspb.String(fmt.Sprintf("checkout-api 1.4.%d", i))).
					Scope(jobs.Scope{Organisation: acme}))
			}
			other := d.Enqueue(buildRelease.Job(wrapperspb.String("billing-api 2.0.1")).
				Scope(jobs.Scope{Organisation: globex}))

			leases := claimUntilLeased(ctx, builder, builds, 2, buildRelease.Name())
			gomega.Expect(leases).To(gomega.HaveLen(2))
			gomega.Expect(leasedIDs(leases)).To(gomega.ContainElement(other))
		}, ginkgo.NodeTimeout(rowTimeout))
	})
}

func declareFailureRows(newDriver func() Driver) {
	ginkgo.Context("when a build fails on each of its 10 attempts", func() {
		ginkgo.It("shows the build among the dead jobs, and runs it again as attempt 1 after an operator retries it, keeping its 10 errors", func(ctx ginkgo.SpecContext) {
			d := newDriver()
			builder := jobService(d, "builder")
			id := d.Enqueue(buildRelease.Job(wrapperspb.String("checkout-api 1.4.2")))

			for range 10 {
				leases := claimUntilLeased(ctx, builder, builds, 1, buildRelease.Name())
				_, err := builder.Complete(ctx, &jobsv1.CompleteRequest{
					Lease:   leases[0].GetRef(),
					Outcome: &jobsv1.CompleteRequest_Fail{Fail: &jobsv1.Fail{Message: "the chart repository answered 503"}},
				})
				gomega.Expect(err).NotTo(gomega.HaveOccurred())
			}
			dead := d.Get(id)
			gomega.Expect(dead.State).To(gomega.Equal("dead"))
			gomega.Expect(dead.Errors).To(gomega.HaveLen(10))

			d.Retry(id)
			leases := claimUntilLeased(ctx, builder, builds, 1, buildRelease.Name())
			gomega.Expect(leases[0].GetRef().GetJobId()).To(gomega.Equal(id))
			gomega.Expect(leases[0].GetAttempt()).To(gomega.BeEquivalentTo(1))
			gomega.Expect(d.Get(id).Errors).To(gomega.Equal(dead.Errors))
		}, ginkgo.NodeTimeout(rowTimeout))
	})

	ginkgo.Context("when a builder hands back a build and then reports it as failed under the same lease", func() {
		ginkgo.It("refuses the failure with failed precondition, and the build keeps its place without an attempt or an error", func(ctx ginkgo.SpecContext) {
			d := newDriver()
			builder := jobService(d, "builder")
			id := d.Enqueue(buildRelease.Job(wrapperspb.String("checkout-api 1.4.2")))

			leases := claimUntilLeased(ctx, builder, builds, 1, buildRelease.Name())
			_, err := builder.Complete(ctx, &jobsv1.CompleteRequest{
				Lease:   leases[0].GetRef(),
				Outcome: &jobsv1.CompleteRequest_Release{Release: &jobsv1.Release{}},
			})
			gomega.Expect(err).NotTo(gomega.HaveOccurred())

			_, err = builder.Complete(ctx, &jobsv1.CompleteRequest{
				Lease:   leases[0].GetRef(),
				Outcome: &jobsv1.CompleteRequest_Fail{Fail: &jobsv1.Fail{Message: "the chart repository answered 503"}},
			})
			gomega.Expect(connect.CodeOf(err)).To(gomega.Equal(connect.CodeFailedPrecondition), "the answer was %v", err)
			handedBack := d.Get(id)
			gomega.Expect(handedBack.State).To(gomega.Equal("available"))
			gomega.Expect(handedBack.Attempt).To(gomega.BeZero())
			gomega.Expect(handedBack.Errors).To(gomega.BeEmpty())
		}, ginkgo.NodeTimeout(rowTimeout))
	})

	ginkgo.Context("when a build hangs past its deadline of 1 s and ignores its cancellation", func() {
		ginkgo.It("fails the attempt at the deadline with the deadline message, while the hung build still runs", func(ctx ginkgo.SpecContext) {
			d := newDriver()
			const deadlineMessage = "the handler ran past its deadline of 1s"
			var returned atomic.Bool
			hang := func(context.Context, jobs.Job[*wrapperspb.UInt64Value]) error {
				time.Sleep(2 * time.Second)
				returned.Store(true)
				return nil
			}
			startSubscriber(d, hungBuild.With(hang))
			id := d.Enqueue(hungBuild.Job(wrapperspb.UInt64(42)))

			gomega.Eventually(ctx, func() []string { return d.Get(id).Errors }).
				WithTimeout(5 * time.Second).Should(gomega.ContainElement(deadlineMessage))
			gomega.Expect(returned.Load()).To(gomega.BeFalse(), "the attempt failed only when the hung build returned")

			gomega.Eventually(ctx, func() Job { return d.Get(id) }).WithTimeout(6 * time.Second).Should(gomega.Equal(Job{
				State:   "dead",
				Attempt: 2,
				Errors:  []string{deadlineMessage, deadlineMessage},
			}))
		}, ginkgo.NodeTimeout(rowTimeout))
	})

	ginkgo.Context("when a build fails with an error that holds a password", func() {
		ginkgo.It("shows only the fixed text that points to the log of the builder", func(ctx ginkgo.SpecContext) {
			d := newDriver()
			leak := func(context.Context, jobs.Job[*wrapperspb.StringValue]) error {
				return errors.New("clone https://ci:hunter2@git.example.com/shop/checkout-api.git: authentication failed")
			}
			startSubscriber(d, buildRelease.With(leak))
			id := d.Enqueue(buildRelease.Job(wrapperspb.String("checkout-api 1.4.2")))

			fixed := fmt.Sprintf("the handler failed; see the log of builder, job %s", id)
			gomega.Eventually(ctx, func() []string { return d.Get(id).Errors }).
				WithTimeout(5 * time.Second).Should(gomega.And(gomega.Not(gomega.BeEmpty()), gomega.HaveEach(gomega.Equal(fixed))))
		}, ginkgo.NodeTimeout(rowTimeout))
	})
}

func declareOwnershipRows(newDriver func() Driver) {
	ginkgo.Context("when an old builder claims during a rolling deploy that adds a new kind of work", func() {
		ginkgo.It("leases the old builder only the work it knows, and the new work keeps waiting", func(ctx ginkgo.SpecContext) {
			d := newDriver()
			builder := jobService(d, "builder")
			newWork := d.Enqueue(packageRelease.Job(wrapperspb.Bytes([]byte("checkout-api 1.4.2"))))
			known := d.Enqueue(buildRelease.Job(wrapperspb.String("checkout-api 1.4.2")))

			leases := claimUntilLeased(ctx, builder, builds, 2, buildRelease.Name())
			gomega.Expect(leasedIDs(leases)).To(gomega.Equal([]string{known}))
			gomega.Expect(d.Get(newWork).State).To(gomega.Equal("available"))
		}, ginkgo.NodeTimeout(rowTimeout))
	})

	ginkgo.Context("when the builder claims the scans of the scanner", func() {
		ginkgo.It("refuses the claim with permission denied, and the scan keeps waiting for the scanner", func(ctx ginkgo.SpecContext) {
			d := newDriver()
			builder := jobService(d, "builder")
			scan := d.Enqueue(scanRepository.Job(wrapperspb.Int64(7)))

			_, err := builder.Claim(ctx, &jobsv1.ClaimRequest{
				Queue:    scans.Name,
				Kinds:    []string{scanRepository.Name()},
				Capacity: 1,
			})
			gomega.Expect(connect.CodeOf(err)).To(gomega.Equal(connect.CodePermissionDenied), "the answer was %v", err)
			gomega.Expect(d.Get(scan).State).To(gomega.Equal("available"))
		}, ginkgo.NodeTimeout(rowTimeout))
	})
}

func jobService(d Driver, component string) jobsv1connect.JobServiceClient {
	return jobsv1connect.NewJobServiceClient(d.Env(component).Core)
}

// claimUntilLeased claims until the answer holds at least one lease, because an
// empty answer after the claim wait is a valid answer of a claim.
func claimUntilLeased(ctx context.Context, c jobsv1connect.JobServiceClient, q jobs.Queue, capacity uint32, kinds ...string) []*jobsv1.Lease {
	var leases []*jobsv1.Lease
	gomega.Eventually(ctx, func(g gomega.Gomega) {
		res, err := c.Claim(ctx, &jobsv1.ClaimRequest{Queue: q.Name, Kinds: kinds, Capacity: capacity})
		g.Expect(err).NotTo(gomega.HaveOccurred())
		leases = res.GetLeases()
		g.Expect(leases).NotTo(gomega.BeEmpty())
	}).WithTimeout(5 * time.Second).Should(gomega.Succeed())
	return leases
}

func enqueueBuilds(d Driver, n int) []string {
	ids := make([]string, 0, n)
	for i := range n {
		ids = append(ids, d.Enqueue(buildRelease.Job(wrapperspb.String(fmt.Sprintf("checkout-api 1.4.%d", i)))))
	}
	return ids
}

func leasedIDs(leases []*jobsv1.Lease) []string {
	ids := make([]string, 0, len(leases))
	for _, l := range leases {
		ids = append(ids, l.GetRef().GetJobId())
	}
	return ids
}

// startSubscriber runs the builder with a capacity of 1 and one handler until the row ends.
func startSubscriber(d Driver, h jobs.Handler) {
	svc, err := jobs.Subscribe(d.Env("builder")).Queue(builds, 1).Handle(h).Build()
	gomega.Expect(err).NotTo(gomega.HaveOccurred())
	ginkgo.DeferCleanup(d.Start(svc))
}
