# Runtimetest specification

**Version:** 0.6.0 · **Status:** draft · **Decisions:** D-225, D-226, D-228, D-238–D-274, D-277, D-602, D-619, D-653, D-861, D-862, D-865, D-876
**Implementation plan:** `docs/plans/09-jobs-broker.md`

The package `konfidence.cloud/internal/runtime/runtimetest` runs one component against an in-process fake core.
Engineers and AI agents read this spec before they write the tests of a component.
It follows the runtime spec and the jobs spec, and it never opens a port or a database.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"Runtimetest" means `konfidence.cloud/internal/runtime/runtimetest`. "A test" means a Ginkgo spec of a component.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Fake core | The in-process stand-in for the core that a test creates with `NewCore`. |
| Component under test | The component whose `New` the test calls with an environment of the fake core. |
| Fake service | A handler that a test registers for a service of the core, such as `ReleaseService`. |
| Fake job queue | The in-memory `JobService` of the fake core. It follows the jobs spec. |

## 3. A test wires a component to the fake core in-process

```text
 Ginkgo spec
   │ NewCore(GinkgoTB())
   ▼
 fake core ─── connect.Server ─┬─ ReleaseService      fake service of the test
   │                           └─ JobService          fake job queue
   │ Env("builder"): Core = connectinprocess.New(server)
   ▼
 builder.New(ctx, env, cfg) ──► Service ──► Start ──► Claim, Heartbeat, Complete ──► fake core
```

The component code is the same as in production. Only the core behind `Env.Core` differs.

## 4. The fake core hands out environments and runs services

```go
package runtimetest

type Core struct{ /* unexported */ }

func NewCore(tb testing.TB, opts ...Option) *Core

// Server takes the fake services of the core that the component calls.
func (c *Core) Server() *connect.Server

func (c *Core) Env(name string) runtime.Env
func (c *Core) RequestPathEnv(name string) runtime.RequestPathEnv

// Dial returns the client that the core would use for a request-path component.
func (c *Core) Dial(name string) *connect.Client

// Start runs a service until the test ends. stop drains it earlier.
func (c *Core) Start(svc runtime.Service) (stop func())

func (c *Core) Jobs() *Jobs
```

- `NewCore` MUST register a cleanup on `tb` that drains every started service.
- `Server` MUST already serve the fake job queue. A test MUST NOT register its own `JobService`.
- A test MUST register fake services with the generated `Register<Service>Handler(c.Server(), svc)`.
- `Env` MUST set `Name`, and MUST build `Core` with `connectinprocess.New` on `Server`.
- Every call through `Env.Core` MUST carry `name` as the caller, as `runtime.CallerComponents` returns it (D-277, D-619, D-653).
- `Env.Core` MUST send the lease of its context, as the client of the runtime does (D-861).
- The in-process transport MUST keep its default `ProtoCopy`, as in the runtime (runtime section 9).
- `Env` MUST give a logger that writes to `tb.Output()` and carries the attribute `component`.
- `Env` MUST give a meter that drops every value.
- `Env` and `RequestPathEnv` MUST set `PublicURL` to `http://localhost`, or to the URL of `WithPublicURL` (D-602).
- `RequestPathEnv` MUST create one internal server per name, and `Dial` MUST return a client on it.
- `Dial` MUST fail the test for a name without a `RequestPathEnv`.
- `Start` MUST call `Run` in its own goroutine and wait until `Ready` returns nil.
- `Start` MUST fail the test when `Ready` stays false for 5 s.
- `Start` MUST fail the test when `Run` returns while its context still runs (runtime section 14).
- `stop` MUST cancel the context of the service and wait until `Run` returns.

## 5. Options shorten the waits of the jobs spec

```go
type Option func(*options)

func WithLeaseTime(d time.Duration) Option                    // default 2 s
func WithClaimWait(d time.Duration) Option                    // default 100 ms
func WithBackoff(fn func(attempt int) time.Duration) Option   // default: no delay
func WithDrainTimeout(d time.Duration) Option                 // default 100 ms
func WithPublicURL(u *url.URL) Option                          // default http://localhost
func WithQueues(qs ...jobs.Queue) Option                       // default catalog.Queues()
```

- The fake job queue MUST use real time. A handler sees a real deadline in its context.
- The defaults MUST keep a test below 5 s. D-253 holds in production only.
- A test of a retry MAY set a backoff, and a test of a crash MAY shorten the lease.
- `stop` MUST set the drain deadline that `runtime.DrainDeadline` returns to now plus the drain timeout (D-262).
- `Start` MUST give the service a context of `runtime.WithDrain`, and `stop` MUST start its drain (D-876).
- The fake job queue MUST know only the queues of `WithQueues` (D-862).

## 6. The fake job queue follows the jobs spec in memory

```go
type State string

const (
	Available State = "available"
	Leased    State = "leased"
	Completed State = "completed"
	Dead      State = "dead"
)

type JobState struct {
	ID      string
	Kind    string
	State   State
	Attempt int
	Errors  []string // one message per failed attempt
}

type Jobs struct{ /* unexported */ }

func (j *Jobs) Enqueue(d jobs.Draft) string // returns the ID of the job
func (j *Jobs) Get(id string) JobState
func (j *Jobs) Retry(id string)             // as RetryJob does for a dead job
```

- The fake job queue MUST follow sections 8 and 10 of the jobs spec: leases, heartbeats, outcomes, and states.
- It MUST hand out jobs in the order of the broker: priority, then organisations round-robin, then start time.
- `Enqueue` MUST read the draft through `Draft.Record()`, and MUST fail the test on an invalid draft.
- `Get` MUST fail the test for an unknown ID.
- `Retry` MUST fail the test for a job that is not dead.
- `Jobs` MUST allow calls from many goroutines. A test reads states with Gomega `Eventually`.
- The fake job queue MUST NOT run schedules. A test enqueues the draft of a schedule itself.
- The fake job queue MUST refuse a claim on a queue that the caller does not own.
- It MUST answer `invalid_argument` to a claim on an unknown queue, and `Enqueue` MUST fail the test for one.
- The fake job queue MUST NOT check scopes or rights. Broker tests cover them.

## 7. Tests reach runtimetest through GinkgoTB

- A test MUST pass `GinkgoTB()` to `NewCore`. Ginkgo v2.36.0 defines it in `ginkgo_t_dsl.go:123`.
- `GinkgoTBWrapper` implements `testing.TB`, including `Output` at `ginkgo_t_dsl.go:199`.
- A test MUST assert outcomes: the state of a job, or what a fake service stored (TC-33 to TC-38).
- A test MUST NOT count calls on a fake service.

## 8. Conformance comes from the suite of the jobs spec

A fake job queue that differs from the broker lets a component test pass on code that fails in production.

- The tests of runtimetest MUST run `internal/jobs/jobstest` against the fake job queue (D-274).
- They MUST pass a driver of the fake to `jobstest.Run` (D-865).
- They MUST run every row that section 15 of the jobs spec marks for both implementations.
- Runtimetest MUST NOT add tests of its own beyond that suite (TC-39).

## 9. Runtimetest changes safely in these steps

| Change | Safe in one change | How |
| --- | --- | --- |
| Add an option | yes | Give it a default that keeps every test below 5 s. |
| Add a method to `Core` or `Jobs` | yes | Add it, and keep the suite of section 8 green. |
| Change a default of section 5 | yes | Run every component test once. |
| Remove a method | no | Change the tests of every component first. |

## 10. Version 0.6.0 does not cover these cases

- Client interceptors of the runtime other than the lease and the caller.
- Tests of the configuration file. They start `konfidence run` or `runtime.Run`, as the runtime spec states.
- Metric assertions. The meter of runtimetest drops every value.
- Certificates. Runtime tests cover them through the binary.
- The access table of the core. Fake services of a test grant every call.
- `BackgroundJobService`, schedules, scopes, and rights. Broker tests in the core cover them.

## Appendix A. Example: a builder test

The repository has no component code yet. The example shows the intended code, not real code.

```go
var _ = Describe("Building a release", func() {
	It("gives up on a release without a source, so an operator sees it among dead jobs", func(ctx SpecContext) {
		core := runtimetest.NewCore(GinkgoTB())
		releasev1connect.RegisterReleaseServiceHandler(core.Server(), fakeReleases{"r1": {Id: "r1"}})

		svc, err := builder.New(ctx, core.Env("builder"), builder.Config{Concurrency: 1, CacheDir: GinkgoT().TempDir()})
		Expect(err).NotTo(HaveOccurred())
		core.Start(svc)

		id := core.Jobs().Enqueue(catalog.BuildRelease.Job(&jobsv1.BuildRelease{ReleaseId: "r1"}))

		Eventually(func() runtimetest.JobState { return core.Jobs().Get(id) }).
			Should(HaveField("State", runtimetest.Dead))
	})
})
```
