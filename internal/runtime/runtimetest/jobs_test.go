package runtimetest_test

import (
	. "github.com/onsi/ginkgo/v2"

	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/jobs/jobstest"
	"konfidence.cloud/internal/runtime"
	"konfidence.cloud/internal/runtime/runtimetest"
)

// The shared rows of jobs spec section 15 hold the fake job queue to the
// behaviour of the broker, so a component test cannot pass on a fake that lies.
var _ = Describe("The fake job queue", func() {
	jobstest.Run(newFakeDriver)
})

type fakeDriver struct {
	core *runtimetest.Core
}

// The fake expires each lease on its own, so it ignores cfg.Sweep.
func newFakeDriver(cfg jobstest.Config) jobstest.Driver {
	return fakeDriver{core: runtimetest.NewCore(GinkgoTB(),
		runtimetest.WithLeaseTime(cfg.LeaseTime),
		runtimetest.WithClaimWait(cfg.ClaimWait),
		runtimetest.WithBackoff(cfg.Backoff),
		runtimetest.WithQueues(cfg.Queues...),
	)}
}

func (d fakeDriver) Enqueue(draft jobs.Draft) string { return d.core.Jobs().Enqueue(draft) }

func (d fakeDriver) Get(id string) jobstest.Job {
	s := d.core.Jobs().Get(id)
	return jobstest.Job{State: string(s.State), Attempt: s.Attempt, Errors: s.Errors}
}

func (d fakeDriver) Retry(id string) { d.core.Jobs().Retry(id) }

func (d fakeDriver) Env(component string) runtime.Env { return d.core.Env(component) }

func (d fakeDriver) Start(svc runtime.Service) (stop func()) { return d.core.Start(svc) }
