# Plan 09: the core hands out jobs, and a core deploy never restarts one

**Slice:** jobs-broker (P5b) · **Branch:** `nirnanaaa/job-broker-setup` · **Status:** built
**Specs:** the six of the table below. **Decisions:** D-238 to D-274, D-555, D-725, D-855 to D-879

Status values: draft, approved, built, merged.

## The slice ends when the exit check passes

- Outcome: a job survives a core deploy, a crashed subscriber, and a database outage.
- A person reads only the jobs of their own scope.
- Exit check A: test case T-1, run by `mise exec -C <CHECKOUT> -- task lint test`. It leases a job at one broker, stops it, and completes the job through another.
- Exit check B: test case T-17, run by the same command, after part B.

## The build runs in two parts

- Part A builds everything except `BackgroundJobService`. It starts now.
- Part B builds `BackgroundJobService` and its rows on rights, on the permission check of P4b (D-869).
- Part B starts once the orchestrator rebases this branch onto a `v2` that holds P4b. Without P4b, the slice stops for the operator.
- The owner check of `Claim` reads `runtime.CallerComponents`. P5a changes where that value comes from, not its signature.
- Before gate B, the orchestrator rebases the branch onto a `v2` that holds P5a, and runs `task lint test` again.

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `internal/jobs/SPEC.md` | 0.6.0 | §4 to §16, without the cases of §17 |
| `internal/jobs/jobstest/SPEC.md` | 0.2.0 | all |
| `internal/runtime/runtimetest/SPEC.md` | 0.6.0 | §4 to §6, §8 |
| `internal/runtime/SPEC.md` | 0.13.0 | §4: `WithLease` and `Lease`. §9: the header `Konfidence-Lease` |
| `docs/specs/internal-api/SPEC.md` | 0.6.0 | §5: `JobService` for the five workers. §6: `JobService.Complete` |
| `controlplane/core/internal/access/SPEC.md` | 0.7.0 | §4: the handler check of `BackgroundJobService` (D-872), part B |
| `controlplane/core/internal/db/SPEC.md` | 0.6.0 | §4: `Pool.Listen`. §7, §9, §10 for the tables `broker.job` and `broker.turn` |
| `controlplane/core/SPEC.md` | 0.9.0 | §7: `core.jobs`. §9: the package `broker` |

## The slice leaves these cases out

- The metrics of dead jobs and of the oldest available job, which M1 covers (D-857).
- The row "a builder cannot read a release of another organisation", which the first component service covers (D-858).
- Jobs of an application, until the core stores applications (D-866).
- The job screens, which M1 covers (D-870).
- Every real queue, kind, and schedule. The catalog ships empty (D-855).

## These test cases prove the slice

Each case is one row of jobs spec §15, in the order of the spec.

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| T-1 | a core deploy does not restart a running build | jobs §15 | G-broker |
| T-2 | database maintenance longer than a lease does not restart running builds | jobs §15 | G-broker |
| T-3 | a build on a crashed builder runs again within about 40 s | jobs §15 | G-suite |
| T-4 | a builder never runs more builds than its capacity | jobs §15 | G-suite |
| T-5 | a build that a person starts runs before queued background work | jobs §15 | G-suite |
| T-6 | one organisation's backlog does not starve another organisation | jobs §15 | G-suite |
| T-7 | a worker deploy hands back its build without using an attempt | jobs §15 | G-suite |
| T-8 | a build that fails 10 times shows among dead jobs, and a retry runs it again | jobs §15 | G-suite |
| T-9 | a rolling deploy never hands a new kind of work to an old builder | jobs §15 | G-suite |
| T-10 | a builder cannot take the scans of the scanner | jobs §15 | G-suite |
| T-11 | a hung build fails its attempt at its deadline | jobs §15 | G-suite |
| T-12 | a failed release creation starts no build | jobs §15 | G-broker |
| T-13 | three core replicas start one sweep per period | jobs §15 | G-broker |
| T-14 | a stopped scanner does not pile up sweeps | jobs §15 | G-broker |
| T-15 | a cut-off builder cannot overwrite a newer result | jobs §15 | G-broker |
| T-16 | a failure shows no secret in the UI | jobs §15 | G-suite |
| T-17 | a developer of another project sees none of its jobs | jobs §15 | G-rights, part B |
| T-18 | a viewer cannot retry a dead build | jobs §15 | G-rights, part B |
| T-19 | a builder cannot change the reported outcome of a build | jobs §15, D-878 | G-suite, after gate B |

- G-suite writes the rows of both implementations into `jobstest.Run`, with the test kinds and queues of jobstest §4.
- G-fake runs `jobstest.Run` against the fake job queue. It adds no row (runtimetest §8).
- G-broker runs `jobstest.Run` against the broker, then T-1, T-2, and T-12 to T-15 against the broker only.
- The driver of G-broker serves `JobService` on a Connect server with `access.Internal` and the lease interceptor of the broker.
  Its `Env.Core` is an in-process client with `runtime.CallAs(component)`, as the runtime builds it.
- T-2 puts a TCP proxy between the broker and the Postgres of `task postgres:start`.
  It cuts the proxy for longer than one lease of 2 s.
- T-13 and T-14 use a schedule of a test kind with a period of 1 s (D-864).
- T-15 completes with the token of a lease that expired, after another claim leased the job again. It expects `aborted`.
- G-rights calls the public port of the core, with members and bindings as the tests of P4b create them.

## The tasks run in waves of their dependencies

Two tasks never share a file. K-1 owns the protobuf files of part A and runs `task generate`. K-7 runs it again for sqlc.

| ID | Files | Depends on | Spec rules |
| --- | --- | --- | --- |
| K-1 | `proto/konfidence/internal/jobs/v1/job_service.proto`, `api/konfidence/internalapi/jobs/v1/**`, `internal/go.mod`, `internal/go.sum` | none | jobs §4, §8 |
| K-2 | `internal/jobs/kind.go`, `internal/jobs/draft.go`, `internal/jobs/schedule.go`, `internal/jobs/errors.go` | none | jobs §5, §6, §6.1, §7 (`GiveUp`, `Public`) |
| K-3 | `internal/runtime/lease.go`, `internal/runtime/run.go`, `internal/runtime/drain.go` | none | runtime §4, §9 (D-861, D-876) |
| K-10 | `controlplane/core/internal/db/listen.go`, `controlplane/core/internal/db/dbtest/tracer.go` | none | database §4, §12 (D-875) |
| K-4 | `internal/jobs/catalog/catalog.go` | K-2 | jobs §5, §6.1 (D-855, D-864) |
| K-5 | `internal/jobs/subscribe.go`, `internal/jobs/service.go`, `internal/jobs/lease.go` | K-1, K-2, K-3 | jobs §7, §7.1, §7.2, §8, §13, §14 |
| K-6 | `internal/runtime/runtimetest/runtimetest.go`, `internal/runtime/runtimetest/jobs.go` | K-1, K-2, K-3, K-4 | runtimetest §4 to §6. jobs §8, §10 |
| K-7 | `controlplane/core/migrations/00018_broker_create_tables.sql`, `controlplane/core/sqlc.yaml`, `controlplane/core/internal/broker/internal/broker/queries.sql`, `queries.sql.go`, `queries_db.go`, `queries_models.go` of that package | K-1 | jobs §9. Database spec §7, §9, §10 |
| K-8 | `controlplane/core/internal/broker/broker.go`, `enqueue.go`, `claim.go`, `service.go`, `sweep.go`, `schedule.go`, `retention.go`, `lease.go`, `finish.go`, `retry.go`, `config.go` of that package | K-1, K-2, K-4, K-7, K-10 | jobs §6, §6.1, §7.1, §8 to §11, §13, §14 (D-871) |
| K-9 | `controlplane/core/core.go`, `controlplane/core/config.go`, `controlplane/core/internal/access/internal.go` | K-8 | jobs §8, §11, §13. internal-api §5 |

- K-1 writes `JobService` as jobs §8 shows, and lets `internal/go.mod` require `konfidence.cloud/api`.
- K-2 builds the immutable builders, their panics, `Record()` with its checks, `Every` with its floor of 1 s, `GiveUp`, and `Public`.
- K-3 adds `WithLease` and `Lease`, and a client interceptor on `Env.Core` that sets or removes `Konfidence-Lease`.
  It adds `WithDrain`, which runtimetest uses on `stop` (D-876).
- K-10 adds `Pool.Listen` and `Listener`, and lets the tracer allow `LISTEN` of a lowercase channel (D-875).
- K-4 returns no queue and no schedule. `Schedules()` panics on a shared kind and on a period below 1 min.
- K-5 builds `Subscribe` with the checks of §7, and claims per queue with the backoff of §7.
  It heartbeats, and sets the deadlines of §7.1.
  It maps each handler result to an outcome as §7.2 states, with the messages of D-863.
  It drains as §13 states.
- K-6 adds `WithLeaseTime`, `WithClaimWait`, `WithBackoff`, `WithDrainTimeout`, `WithQueues`, `Jobs`, and the fake `JobService`.
  The fake hands out jobs in the order of the broker, and refuses a queue the caller does not own.
  `Env.Core` sends the lease of its context.
- K-7 creates the schema `broker` and the table `broker.job` with the columns and indexes of jobs §9.
  It adds `updated_at` and `version`, and names the schema in every query (database spec §7).
  Its queries cover enqueue, the claim round, heartbeat, the outcomes, finish, retry, the sweep, the schedule insert, and retention.
- K-8 builds `broker.New(db, logger, cfg, opts...)` with the options for queues, schedules, and backoff (D-862).
  It holds one `LISTEN jobs` connection, runs the claim rounds, the sweep with the wait of D-271, the schedules, and retention.
  The lease interceptor checks `Konfidence-Lease` and puts the scope of the job into the context.
  `Complete` answers as jobs §8 and §14 state, with D-860.
  `Finish` completes the job of the lease in the transaction of a result (D-871).
  `Retry` moves a dead job to available, resets its attempt, and keeps `errors` (jobs §10). The driver of G-broker and part B call it.
  A claim answers empty from the start of the drain, and a waiting claim answers at its next recheck (D-867).
- K-9 adds the section `jobs` with the keys of D-868 to the configuration, and creates the broker.
  It serves `JobService` on the internal port.
  It adds `JobService` to the access table for `builder`, `scanner`, `promoter`, `signer`, and `notifier` (internal-api §5).

## The broker and the runtime offer this API

The test questions of the first run fixed it, with D-873 and D-874.

```go
func New(pool *db.Pool, logger *slog.Logger, cfg Config, opts ...Option) (*Broker, error)
type Config struct {
    LeaseTime    time.Duration `yaml:"leaseTime"`
    ClaimWait    time.Duration `yaml:"claimWait"`
    ClaimRecheck time.Duration `yaml:"claimRecheck"`
    Sweep        time.Duration `yaml:"sweep"`
    Retention    Retention     `yaml:"retention"`
    ErrorLength  int           `yaml:"errorLength"`
}
type Retention struct {
    Completed time.Duration `yaml:"completed"`
    Dead      time.Duration `yaml:"dead"`
}
func DefaultConfig() Config // the defaults of D-253
func WithQueues(qs ...jobs.Queue) Option
func WithSchedules(ss ...jobs.Schedule) Option
func WithBackoff(fn func(attempt int) time.Duration) Option
func (b *Broker) Run(ctx context.Context) error // LISTEN, claim rechecks, sweep, schedules, retention, until ctx ends; a drain is read with runtime.DrainDeadline(ctx)
func (b *Broker) Handler() jobsv1connect.JobServiceHandler
func (b *Broker) Lease(next connect.ServerFunc) connect.ServerFunc // the lease interceptor of jobs §7.1
func (b *Broker) Retry(ctx context.Context, tx db.Tx, id uuid.UUID) error
func (b *Broker) Finish(ctx context.Context, tx db.Tx) error
func (b *Broker) Enqueue(ctx context.Context, tx db.Tx, drafts ...jobs.Draft) ([]uuid.UUID, error)
func (b *Broker) Get(ctx context.Context, r db.Reader, id uuid.UUID) (Job, error) // ErrNotFound for an unknown ID

// package runtime: the client interceptor of D-861, beside CallAs
func SendLease(next connect.ClientFunc) connect.ClientFunc
```

- `broker.Job` carries every field of jobs §9 except `args` and `lease_token`.
- A test serves `JobService` as `core.go` serves internal methods, with `access.Internal(b.Lease(m.Handler))`.
- Its `Env.Core` is `connect.NewClient(connectinprocess.New(server), runtime.CallAs(component), runtime.SendLease)`.

## The second part builds on P4b

| ID | Files | Depends on | Spec rules |
| --- | --- | --- | --- |
| K-B1 | `proto/konfidence/jobs/v1alpha1/background_job_service.proto`, `api/konfidence/jobs/v1alpha1/**` | none | jobs §12 (D-856) |
| K-B2 | `controlplane/core/internal/broker/background.go`, `controlplane/core/internal/broker/internal/broker/queries.sql`, `queries.sql.go`, `queries_models.go` of that package | K-B1 | jobs §12, §14 (D-856, D-872) |
| K-B3 | `controlplane/core/core.go` | K-B2 | jobs §12. access §4 of 0.7.0 |

- Before part B, the orchestrator commits access spec 0.7.0 on its own, from D-872.
  It allows a handler check beside `OPEN_AUTHENTICATED` for `ListJobs`, `GetJob`, and `RetryJob`.
  It lets `ListJobs` name no scope, and lets a hidden job answer `not_found`.
- K-B1 writes the service with `OPEN_AUTHENTICATED` on each method, the filters of `ListJobs`, and its pages, as the listfilter spec states.
- K-B2 shows a member only jobs whose stored right `access.Allowed` grants on the scope of the job.
  It shows a superadmin only jobs with an empty scope.
  An unknown job and a hidden job both answer `not_found`. `RetryJob` keeps `errors` and answers `failed_precondition` for a job that is not dead.
- K-B3 registers the service on the public port.
- G-rights writes T-17 and T-18 in `controlplane/core/jobs_test.go`, through the public port.
- Part B runs the workflow with its own input: test group G-rights, and tasks K-B1 to K-B3.

## Workflow input

Step 4 passes this JSON to the workflow verbatim, for part A.

```json
{
  "slice": "jobs-broker",
  "checkout": "/Users/fkasper/orca/workspaces/konfidence-v2/job-broker-setup",
  "plan": "/Users/fkasper/orca/workspaces/konfidence-v2/job-broker-setup/docs/plans/09-jobs-broker.md",
  "scope": "jobs",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-suite",
      "cases": ["T-3", "T-4", "T-5", "T-6", "T-7", "T-8", "T-9", "T-10", "T-11", "T-16"],
      "files": ["internal/jobs/jobstest/jobstest.go", "internal/jobs/jobstest/rows.go"],
      "specs": ["internal/jobs/SPEC.md", "internal/jobs/jobstest/SPEC.md", "docs/specs/toolchain/SPEC.md"]
    },
    {
      "id": "G-fake",
      "cases": ["T-3", "T-4", "T-5", "T-6", "T-7", "T-8", "T-9", "T-10", "T-11", "T-16"],
      "files": ["internal/runtime/runtimetest/runtimetest_suite_test.go", "internal/runtime/runtimetest/jobs_test.go"],
      "specs": ["internal/runtime/runtimetest/SPEC.md", "internal/jobs/jobstest/SPEC.md"]
    },
    {
      "id": "G-broker",
      "cases": ["T-1", "T-2", "T-12", "T-13", "T-14", "T-15"],
      "files": ["controlplane/core/internal/broker/broker_suite_test.go", "controlplane/core/internal/broker/broker_test.go"],
      "specs": ["internal/jobs/SPEC.md", "internal/jobs/jobstest/SPEC.md", "controlplane/core/internal/db/SPEC.md", "docs/specs/toolchain/SPEC.md"]
    }
  ],
  "tasks": [
    {
      "id": "K-1",
      "files": ["proto/konfidence/internal/jobs/v1/job_service.proto", "api/konfidence/internalapi/jobs/v1/**", "internal/go.mod", "internal/go.sum"],
      "dependsOn": [],
      "specs": ["internal/jobs/SPEC.md", "docs/specs/internal-api/SPEC.md"],
      "rules": "Jobs spec §8: write JobService with Claim, Heartbeat, and Complete, and every message with the field numbers of the spec, in package konfidence.internal.jobs.v1. Internal API spec §4 fixes the Go import path. Let internal/go.mod require konfidence.cloud/api. Run `mise exec -- task generate`."
    },
    {
      "id": "K-2",
      "files": ["internal/jobs/kind.go", "internal/jobs/draft.go", "internal/jobs/schedule.go", "internal/jobs/errors.go"],
      "dependsOn": [],
      "specs": ["internal/jobs/SPEC.md"],
      "rules": "Jobs spec §5, §6, §6.1, and §7: Queue, Priority, Kind with its immutable builders and panics, Draft, Scope, Record with the scope checks of §6 and D-866, Schedule and Every with a floor of 1 s (D-864), GiveUp, and Public. No database driver."
    },
    {
      "id": "K-3",
      "files": ["internal/runtime/lease.go", "internal/runtime/run.go", "internal/runtime/drain.go"],
      "dependsOn": [],
      "specs": ["internal/runtime/SPEC.md"],
      "rules": "Runtime spec §4 and §9 (D-861, D-876): WithDrain, which returns a context and a function that starts its drain with a deadline, so DrainDeadline of that context returns it. WithLease and Lease, and a client interceptor on every Env.Core that sets Konfidence-Lease to `<job ID>:<token>` from the context, replaces a header that the caller set, and sends none without a lease. Export the interceptor so runtimetest applies the same one."
    },
    {
      "id": "K-10",
      "files": ["controlplane/core/internal/db/listen.go", "controlplane/core/internal/db/dbtest/tracer.go"],
      "dependsOn": [],
      "specs": ["controlplane/core/internal/db/SPEC.md"],
      "rules": "Database spec §4 and §12 (D-875): Pool.Listen(ctx, channel) holds one pooled connection until Close and runs LISTEN <channel> on it, refusing a channel that is not one or more lowercase letters. Listener.Wait(ctx) returns the payload of the next notification or an error when the connection breaks. The tracer of dbtest allows LISTEN of a channel of lowercase letters."
    },
    {
      "id": "K-4",
      "files": ["internal/jobs/catalog/catalog.go"],
      "dependsOn": ["K-2"],
      "specs": ["internal/jobs/SPEC.md", "internal/jobs/catalog/SPEC.md"],
      "rules": "Jobs spec §5 and §6.1 (D-855, D-864): Queues() and Schedules() return nothing in this slice. Schedules() panics when two schedules share a kind and on a period below 1 min."
    },
    {
      "id": "K-5",
      "files": ["internal/jobs/subscribe.go", "internal/jobs/service.go", "internal/jobs/lease.go"],
      "dependsOn": ["K-1", "K-2", "K-3"],
      "specs": ["internal/jobs/SPEC.md", "internal/runtime/SPEC.md"],
      "rules": "Jobs spec §7, §7.1, §7.2, §8, §13, and §14: Subscribe, Queue, Handle, Build with every check of §7, With and Job. The service claims per queue only with free capacity, backs off from 100 ms to 10 s with jitter, heartbeats every third of the lease time, cancels handlers whose lease the core names lost, puts the lease into the handler context with runtime.WithLease, and sets the handler deadline from time_left on the monotonic clock. Map each handler result to an outcome as the table of §7.2 states, with the texts of §7.2 and D-863. Retry Complete on unavailable. Log aborted at WARN. Drain as §13 states, with runtime.DrainDeadline."
    },
    {
      "id": "K-6",
      "files": ["internal/runtime/runtimetest/runtimetest.go", "internal/runtime/runtimetest/jobs.go"],
      "dependsOn": ["K-1", "K-2", "K-3", "K-4"],
      "specs": ["internal/runtime/runtimetest/SPEC.md", "internal/jobs/SPEC.md"],
      "rules": "Runtimetest spec §4 to §6 and D-876: Start gives each service a context of runtime.WithDrain, and stop starts its drain. the options of §5 with their defaults and WithQueues, Jobs with Enqueue, Get, and Retry, and the fake JobService on Server(). The fake follows jobs §8 and §10 in memory, in the order of the broker, refuses a queue that the caller does not own and an unknown queue, runs no schedule, checks no scope or right, and uses real time. Env.Core applies the lease interceptor of the runtime. stop sets the drain deadline."
    },
    {
      "id": "K-7",
      "files": ["controlplane/core/migrations/00018_broker_create_tables.sql", "controlplane/core/sqlc.yaml", "controlplane/core/internal/broker/internal/broker/queries.sql", "controlplane/core/internal/broker/internal/broker/queries.sql.go", "controlplane/core/internal/broker/internal/broker/queries_db.go", "controlplane/core/internal/broker/internal/broker/queries_models.go"],
      "dependsOn": ["K-1"],
      "specs": ["internal/jobs/SPEC.md", "controlplane/core/internal/db/SPEC.md"],
      "rules": "Jobs spec §9 and database spec §7, §9, §10: create the schema broker and the table broker.job with the columns and the five indexes of §9, including updated_at and version, in migration 00018. Name the schema in every query, and set updated_at and version in every update. Write the queries for enqueue, the claim round of §9 with SKIP LOCKED, heartbeat, ack, fail, give up, release, finish, retry of a dead job, pg_notify('jobs', queue) as a query, the sweep of §10, the schedule insert with ON CONFLICT DO NOTHING and the skip rule of §6.1, and retention. Add the package to sqlc.yaml and run `mise exec -- task generate`."
    },
    {
      "id": "K-8",
      "files": ["controlplane/core/internal/broker/broker.go", "controlplane/core/internal/broker/enqueue.go", "controlplane/core/internal/broker/claim.go", "controlplane/core/internal/broker/service.go", "controlplane/core/internal/broker/sweep.go", "controlplane/core/internal/broker/schedule.go", "controlplane/core/internal/broker/retention.go", "controlplane/core/internal/broker/lease.go", "controlplane/core/internal/broker/finish.go", "controlplane/core/internal/broker/retry.go", "controlplane/core/internal/broker/config.go"],
      "dependsOn": ["K-1", "K-2", "K-4", "K-7", "K-10"],
      "specs": ["internal/jobs/SPEC.md", "controlplane/core/internal/db/SPEC.md", "internal/runtime/SPEC.md"],
      "rules": "Jobs spec §6, §6.1, §7.1, §8 to §11, §13, and §14: New with options for queues, schedules, and backoff (D-862), defaulting to the catalog and to attempt⁴ s with 10 % jitter. Enqueue in the caller's transaction, with pg_notify only for Interactive. One LISTEN jobs connection through db.Pool.Listen (D-875), claim rounds per queue as §9 states, the owner check through runtime.CallerComponents, the sweep with the wait of D-271 and the message of D-863, schedules from the clock of the database, and retention. A lease interceptor that checks Konfidence-Lease, answers aborted for a stale token, and puts the scope of the job into the context. Complete as §8 and §14 state, with D-860. Finish(ctx, tx) for finishing methods as §7.1 states (D-871). Retry(ctx, tx, id) for a dead job as §10 states, keeping errors, failed_precondition for any other state. Claims answer empty during a drain (D-867). Config holds the settings of §11 with the defaults of D-253."
    },
    {
      "id": "K-9",
      "files": ["controlplane/core/core.go", "controlplane/core/config.go", "controlplane/core/internal/access/internal.go"],
      "dependsOn": ["K-8"],
      "specs": ["internal/jobs/SPEC.md", "docs/specs/internal-api/SPEC.md", "controlplane/core/SPEC.md"],
      "rules": "Jobs spec §11 (D-868): add the section jobs with leaseTime, claimWait, claimRecheck, sweep, retention.completed, retention.dead, and errorLength, each optional, and stop at start on a value of zero or less. Create the broker in newCore, run it with the core, and serve JobService with the lease interceptor on the internal port only. Internal API spec §5: let builder, scanner, promoter, signer, and notifier call JobService."
    }
  ]
}
```

## Open questions

None. The spec gate answered every point in D-855 to D-870.
