# Jobs specification

**Version:** 0.2.1 · **Status:** draft · **Decisions:** D-041, D-058, D-104, D-117, D-209, D-211, D-218, D-238 to D-254
**Implementation plan:** `docs/design/build-plan.md`: phases 5 and 6

A job is work that the core hands to one component, such as building a release.
Engineers and AI agents read this spec before they add a job kind, a queue, or a handler.
It covers the catalog, the client library, the three calls, and the broker in the core (D-239).

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The broker" means the package of the core that stores and hands out jobs.
"A worker" means a component that handles jobs, such as the builder.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Queue | A named line of jobs. Exactly one component owns it (D-238). |
| Kind | A type of job. Its name is the full name of its Protobuf argument message. |
| Job | One row of the job table: a kind, its arguments, and its state. |
| Draft | A job that the core has not stored yet. |
| Slot | Room for one running job in a worker. |
| Claim | The call that asks the core for jobs, one per free slot. |
| Lease | The right of one worker to run one attempt of a job, until a fixed time. |
| Lease token | The random value that proves a lease. |
| Attempt | One run of a job. A release does not count as one (D-240). |
| Outcome | The end of an attempt: ack, fail, give up, or release (D-240). |
| Dead job | A job that gave up or used its last attempt (D-243). |
| Scope | The organisation, project, and application of a job. An empty scope means the whole installation (D-252). |
| Right | The right that starts the work of a kind. Seeing and retrying its jobs needs it too (D-252). |
| Schedule | A draft that the core enqueues once per period (D-254). |

## 3. A job travels from a transaction to a lease and back

```text
 core replica A          Postgres                      builder, 2 free slots
 ──────────────          ────────                      ─────────────────────
 Enqueue(tx) ──────────► job: available
 pg_notify("jobs") ────► LISTEN in every replica
                                     Claim(builds, 2) ◄── any replica, waits up to 20 s
 replica B ── SKIP LOCKED ─► job: leased, token, expiry ──► Lease
                                                            handler runs
                         lease extended ◄── Heartbeat ───── every third of the lease
 ReleaseService ◄─────────────────────────────────────────── store the result
                         job: completed ◄── Complete(ack) ─ any replica (D-248)
```

No call binds a worker to one replica (D-249).
A core deploy therefore never restarts a running job.

## 4. Three packages implement the hand-off

| Package | Holds | Imported by |
| --- | --- | --- |
| `konfidence.cloud/internal/jobs` | queues, kinds, drafts, priorities, and the client library | the catalog, the broker, and workers |
| `konfidence.cloud/internal/jobs/catalog` | every queue and kind, as package variables | the broker and workers |
| `konfidence.cloud/controlplane/core/internal/broker` | the job table, the three calls, the sweep, and the API for background jobs | the core only |

- `internal/jobs` and its catalog MUST NOT import a database driver. Only the broker writes SQL (D-058).
- A worker MUST reach jobs only through `internal/jobs`, never through the job table (D-117).
- The Protobuf messages live under `proto/konfidence/jobs/v1/`. Phase 5 of the build plan confirms the package.

## 5. The catalog declares every queue and kind once

```go
package jobs

type Queue struct {
	Name  string // lowercase words joined by "-", unique
	Owner string // the component that handles every kind of the queue
}

type Priority int16

const (
	PriorityInteractive Priority = 1 // a person waits for the result
	PriorityRollout     Priority = 2 // a promotion in flight waits for it
	PriorityNormal      Priority = 3 // everything else
	PriorityBackground  Priority = 4 // expiry, sweeps, and cleanup
)

type Kind[T proto.Message] struct{ /* unexported, immutable */ }

func NewKind[T proto.Message](q Queue) Kind[T]
func (k Kind[T]) Timeout(d time.Duration) Kind[T]
func (k Kind[T]) Attempts(n int) Kind[T]
func (k Kind[T]) Priority(p Priority) Kind[T]
func (k Kind[T]) Right(name string) Kind[T]
func (k Kind[T]) Name() string // such as "konfidence.jobs.v1.BuildRelease"
func (k Kind[T]) Queue() Queue
```

```go
// internal/jobs/catalog/builder.go
package catalog

// Builds holds release builds. The builder handles them.
var Builds = jobs.Queue{Name: "builds", Owner: "builder"}

// BuildRelease builds one release from its source.
var BuildRelease = jobs.NewKind[*jobsv1.BuildRelease](Builds).
	Timeout(15 * time.Minute).
	Attempts(10).
	Priority(jobs.PriorityNormal).
	Right("release.build")
```

- The catalog MUST hold one file per owning component, named after the component.
- Each builder method MUST return a copy. A `Kind` never changes after its declaration.
- `Timeout`, `Attempts`, and `Priority` MUST panic on a value of zero or less, or a priority outside 1 to 4.
- `Right` MUST panic on an empty name.
- A panic fires at program start, so `task test` of the catalog catches every bad declaration.
- Every kind MUST declare `Timeout`, `Attempts`, `Priority`, and `Right`. No library default exists (D-242, D-246, D-252).
- `catalog.Queues()` MUST return every queue of the catalog. The broker reads it at start.
- An argument message MUST carry only IDs (D-241). Review checks this rule.
- D-251 names the four priorities.

## 6. The core enqueues in the transaction that causes the job

```go
func (k Kind[T]) Job(args T) Draft

type Draft struct{ /* unexported, immutable */ }

func (d Draft) Priority(p Priority) Draft
func (d Draft) After(delay time.Duration) Draft
func (d Draft) At(t time.Time) Draft
func (d Draft) Scope(s Scope) Draft
func (d Draft) Record() (Record, error) // for the broker only

type Scope struct {
	Organisation string // all three empty: the whole installation
	Project      string
	Application  string
}

type Record struct {
	Queue       string
	Kind        string
	Args        []byte // Protobuf binary (D-241)
	Priority    Priority
	MaxAttempts int
	Timeout     time.Duration
	RunAt       time.Time // zero means now
	Scope       Scope
	Right       string
}
```

```go
// package broker, in controlplane/core
func (b *Broker) Enqueue(ctx context.Context, tx pgx.Tx, drafts ...jobs.Draft) error
```

- The core MUST call `Enqueue` inside the transaction that causes the job (D-041).
- A rolled-back transaction MUST leave no job behind.
- `Enqueue` MUST reject a draft whose queue is missing from `catalog.Queues()`.
- `Enqueue` MUST call `pg_notify('jobs', <queue>)` in the same transaction. Postgres delivers it on commit.
- A draft MAY override the priority of its kind. `After` and `At` MAY delay its start.
- No kind merges duplicate jobs (D-245). A handler reads the latest state, so a duplicate does no harm.
- A draft for the work of one application MUST set the scope down to that application (D-244, D-252).
- `Enqueue` MUST reject a scope with a project but no organisation, or an application but no project.

### 6.1 The core enqueues periodic jobs without a leader

```go
func Every(period time.Duration, d Draft) Schedule

// internal/jobs/catalog/issuer.go
func issuerSchedules() []jobs.Schedule {
	return []jobs.Schedule{
		jobs.Every(5*time.Minute, ExpireSessions.Job(&jobsv1.ExpireSessions{})),
	}
}
```

The owning component only declares a schedule and handles its jobs. The broker in the core enqueues them.

- `catalog.Schedules()` MUST return every schedule of the catalog.
- `Every` MUST panic on a period below 1 min.
- Every core replica MUST try to enqueue each schedule once per claim recheck.
- The start of a period MUST come from `now()` of the database, aligned to the Unix epoch.
- A unique index on the kind and the start of the period MUST admit one job per period (D-254).
- A schedule MUST skip a period while a job of its kind waits or runs.
- A schedule MUST NOT enqueue missed periods after the core was down.
- The cleanup MUST keep a periodic job until its period has ended.

## 7. A worker subscribes to its queues and handles kinds

```go
type Job[T proto.Message] struct {
	ID          string
	Args        T
	Attempt     int       // 1 on the first run
	MaxAttempts int
	Deadline    time.Time // the handler context ends here
}

type Handler struct{ /* unexported */ }

func (k Kind[T]) With(fn func(context.Context, Job[T]) error) Handler

// GiveUp marks an error that no retry can fix.
func GiveUp(err error) error

type Subscription struct{ /* unexported, immutable */ }

func Subscribe(env runtime.Env) Subscription
func (s Subscription) Queue(q Queue, slots int) Subscription
func (s Subscription) Handle(h Handler) Subscription
func (s Subscription) Build() (runtime.Service, error)
```

`With` belongs to `Kind[T]`, because a Go method cannot take its own type parameter.
A handler whose argument type differs from its kind therefore fails to compile.

- `Build` MUST fail when a queue belongs to another component than `env.Name` (D-218).
- `Build` MUST fail on zero queues, on fewer than 1 slot, and on a queue named twice.
- `Build` MUST fail on a handler whose kind belongs to no subscribed queue, and on two handlers for one kind.
- The service MUST name its handled kinds in every claim. An old binary never receives a kind it lacks.
- The service MUST claim only while it has free slots, and MUST hold at most one claim per queue.
- The handler MUST store its result through the API of the core before it returns nil (D-240).
- Storing a result MUST accept the same result twice, because a job MAY run twice (D-209).

| The handler | Outcome | The job then |
| --- | --- | --- |
| returns nil | ack | completed |
| returns an error from `GiveUp` | give up | dead |
| returns another error, with attempts left | fail | available after the backoff |
| returns another error on its last attempt | fail | dead |
| panics | fail, with the stack in the log | as for another error |
| runs past its deadline | fail, with `context.DeadlineExceeded` | as for another error |
| returns after the drain cancelled it | release | available, in its old place |

## 8. Three unary calls carry the hand-off

```proto
// proto/konfidence/jobs/v1/job_service.proto
service JobService {
  // Claim returns up to `slots` leases. It waits up to the claim wait for the first job.
  rpc Claim(ClaimRequest) returns (ClaimResponse);
  // Heartbeat extends every lease of the caller and names the lost ones.
  rpc Heartbeat(HeartbeatRequest) returns (HeartbeatResponse);
  // Complete reports the outcome of one attempt.
  rpc Complete(CompleteRequest) returns (CompleteResponse);
}

message ClaimRequest {
  string queue = 1;
  repeated string kinds = 2; // full names the caller handles
  uint32 slots = 3;          // free slots, at least 1
}
message ClaimResponse { repeated Lease leases = 1; } // empty after the claim wait

message Lease {
  LeaseRef ref = 1;
  google.protobuf.Any args = 2; // the type URL names the kind
  uint32 attempt = 3;
  uint32 max_attempts = 4;
  google.protobuf.Timestamp deadline = 5;
  google.protobuf.Timestamp expires_at = 6;
}
message LeaseRef {
  string job_id = 1;
  string token = 2;
}

message HeartbeatRequest { repeated LeaseRef leases = 1; }
message HeartbeatResponse {
  repeated LeaseRef lost = 1;               // stop these handlers
  google.protobuf.Timestamp expires_at = 2; // the new expiry of every other lease
}

message CompleteRequest {
  LeaseRef lease = 1;
  oneof outcome {
    Ack ack = 2;
    Fail fail = 3;
    GiveUp give_up = 4;
    Release release = 5;
  }
}
message Ack {}
message Fail { string message = 1; }
message GiveUp { string message = 1; }
message Release {}
message CompleteResponse {}
```

- The core MUST serve `JobService` on its internal port only.
- `Claim` MUST answer at once when a job waits, and MUST answer empty after the claim wait.
- `Claim` MUST return only kinds that the request names, and at most `slots` leases.
- A worker MUST send one `Heartbeat` for all its leases each time a third of the lease time passes.
- `Heartbeat` MUST NOT extend a lease past its deadline.
- `Heartbeat` MUST name a lease as lost when its token no longer matches or its deadline has passed.
- The library MUST cancel the context of a handler whose lease the core names as lost.
- `Complete` MUST accept a token through any core replica (D-248).
- `Complete` MUST succeed again for the same token and outcome, so a worker MAY retry it.
- A worker MUST retry `Complete` on `unavailable` until the lease expires.
- A fail or give-up message MUST NOT hold a secret.
- The core MUST cut a message at the error length limit.

## 9. The broker leases jobs with SKIP LOCKED

| Column | Type | Meaning |
| --- | --- | --- |
| `id` | `uuid` | `uuidv7()` of PostgreSQL 18 (D-167) |
| `queue` | `text` | name of the queue |
| `kind` | `text` | full name of the argument message |
| `args` | `bytea` | Protobuf binary of the arguments |
| `priority` | `smallint` | 1 to 4, where 1 runs first |
| `state` | `text` | `available`, `leased`, `completed`, or `dead` |
| `attempt` | `integer` | attempts started and counted |
| `max_attempts` | `integer` | from the kind or the draft |
| `timeout` | `interval` | run time of one attempt |
| `run_at` | `timestamptz` | earliest start, and the place in line |
| `lease_token` | `uuid` | token of the current or the last lease |
| `lease_expires_at` | `timestamptz` | end of the current lease |
| `deadline` | `timestamptz` | end of the current attempt |
| `errors` | `jsonb` | one entry per failed attempt: attempt, time, and message |
| `organisation_id`, `project_id`, `application_id` | `uuid` | the scope, or null for the whole installation |
| `required_right` | `text` | the right of the kind when the core enqueued the job |
| `period_start` | `timestamptz` | the period of a scheduled job, or null |
| `created_at`, `finished_at` | `timestamptz` | when the job entered and left the queue |

```sql
UPDATE job SET state = 'leased', attempt = attempt + 1,
       lease_token = gen_random_uuid(),
       lease_expires_at = now() + $lease_ttl,
       deadline = now() + timeout
WHERE id IN (SELECT id FROM job
             WHERE queue = $1 AND kind = ANY($2)
               AND state = 'available' AND run_at <= now()
             ORDER BY priority, run_at, id
             LIMIT $3
             FOR UPDATE SKIP LOCKED)
RETURNING id, lease_token, kind, args, attempt, max_attempts, deadline, lease_expires_at;
```

- `konfidence schema migrate` MUST create the job table with the schema of the core (D-234).
- The broker MUST pick jobs by priority, then by `run_at`, then by `id`.
- Each core replica MUST hold one `LISTEN jobs` connection.
- A replica MUST run at most one claim query per queue at a time.
- A replica MUST serve waiting claims in arrival order.
- A replica with waiting claims MUST query again on each notification, and once per claim recheck.

## 10. Each outcome moves a job to a fixed state

| From | Event | To | Attempt | `run_at` |
| --- | --- | --- | --- | --- |
| available | claim | leased | plus 1 | kept |
| leased | ack | completed | kept | kept |
| leased | fail, with attempts left | available | kept | now plus backoff |
| leased | fail on the last attempt | dead | kept | kept |
| leased | give up | dead | kept | kept |
| leased | release | available | minus 1 | kept |
| leased | lease expiry or deadline | as for fail | kept | as for fail |
| dead | retry through the API | available | reset to 0 | now |
| completed or dead | retention ends | deleted | none | none |

- The backoff MUST be attempt⁴ seconds with 10 % jitter either way (D-247).
- A release MUST keep `run_at`, so the job keeps its place in line.
- Every fail MUST append its message to `errors`. A lease expiry counts, because a job MAY crash its worker.
- Every replica MUST run the sweep. `SKIP LOCKED` keeps two sweeps apart.
- The sweep MUST fail every leased job whose lease or deadline has passed.

## 11. The defaults hold until a load test changes them

| Setting | Default | Reason |
| --- | --- | --- |
| lease time | 30 s | A crashed worker frees its jobs within 30 s. |
| heartbeat | a third of the lease time | Two lost heartbeats still keep a lease. |
| claim wait | 20 s | It stays below the idle timeout of 60 s of common load balancers. |
| claim recheck | 1 s | It finds jobs whose `run_at` arrived. |
| sweep | 5 s | It finds expired leases. |
| retention of completed jobs | 24 h | The UI shows the jobs of the last day. |
| retention of dead jobs | 14 d | Operators have two weeks to retry. |
| drain grace of a worker | 20 s | It leaves 10 s of the drain for releases (D-211). |
| error length limit | 2 KiB | One message fits the UI. |

D-253 fixes these values.

- The core section of the configuration file MUST hold every setting of this table under `jobs`.
- A worker MUST NOT hold a job setting. It reads the lease time from `expires_at`.

## 12. The API for background jobs shows and retries jobs

```proto
// proto/konfidence/jobs/v1/background_job_service.proto
service BackgroundJobService {
  rpc ListJobs(ListJobsRequest) returns (ListJobsResponse);
  rpc GetJob(GetJobRequest) returns (GetJobResponse);
  rpc RetryJob(RetryJobRequest) returns (RetryJobResponse);
}
```

- The core MUST serve `BackgroundJobService` on its public port, for the UI (D-243, D-244).
- `ListJobs` MUST filter by organisation, project, application, queue, kind, and state.
- `ListJobs` MUST page its results.
- Every call MUST show only jobs whose `required_right` the caller holds on the scope of the job (D-252).
- A job with an empty scope MUST need the right on the whole installation.
- A call on a job that the caller may not see MUST answer `not_found`, so its existence stays hidden.
- `GetJob` MUST return every field of section 9 except `args` and `lease_token`, plus the decoded arguments.
- `RetryJob` MUST accept only a dead job, and MUST answer `failed_precondition` for any other.
- A retry MUST keep the `errors` of earlier attempts.
- The core MUST count each dead job in a metric with the labels queue and kind (D-243).
- The core MUST export the age of the oldest available job per queue and kind.
- An old age with no worker for a kind shows a missing handler.

## 13. Both sides drain without losing a job

| Side | Step |
| --- | --- |
| worker | When its context ends, the service stops claiming. |
| worker | Handlers get the drain grace to finish and report their outcome. |
| worker | The service then cancels the rest and releases each of them (D-240). |
| core replica | Waiting claims answer empty at once, so workers claim elsewhere. |
| core replica | Leases stay valid. The outcome arrives through another replica (D-248). |

## 14. Each failed call has one code

| Call | Condition | Code |
| --- | --- | --- |
| `Claim` | unknown queue, no kinds, or zero slots | `invalid_argument` |
| `Claim` | the caller does not own the queue | `permission_denied` |
| `Complete` | the token does not match, or the job holds another outcome | `aborted` |
| `RetryJob` | the job is not dead | `failed_precondition` |
| `GetJob`, `RetryJob` | unknown job, or a job that the caller may not see | `not_found` |

The library logs `aborted` on `Complete` at level WARN and drops the attempt.
Another worker already holds the job, or the sweep already failed it.

## 15. Conformance is tested on a real database

- Broker tests MUST run against the Postgres of `task postgres:start`.
- Worker tests MUST run against the fake core of `internal/runtime/runtimetest` (D-228).
- The fake core MUST follow sections 8 and 10.

Each row guards an outcome that a person or an operator would notice (TC-39).

| Outcome | Test |
| --- | --- |
| a core deploy does not restart a running build | lease a job, stop the replica, complete through another, expect one attempt |
| a build on a crashed builder runs again within 30 s | lease a job, stop the heartbeats, expect a second attempt |
| a builder never runs more builds than its slots | 2 slots, enqueue 5, expect at most 2 leased |
| a build that a person starts runs before queued background work | enqueue normal jobs, then an interactive one, expect it first |
| a worker deploy hands back its build without using an attempt | release a job, expect it first and attempt 0 |
| a build that fails 10 times shows among dead jobs, and a retry runs it again | fail it 10 times, list dead jobs, retry, expect a lease |
| a rolling deploy never hands a new kind of work to an old builder | claim without the kind, expect no lease of it |
| a hung build fails its attempt at its deadline | timeout 1 s, sleep 2 s, expect a fail with the deadline message |
| a failed release creation starts no build | enqueue, roll back, expect an empty queue |
| three core replicas expire sessions once per period | run three brokers for one period, expect one job |
| a stopped issuer does not pile up expiry jobs | no worker for three periods, expect one waiting job |
| a developer of another project sees none of its jobs | list as that user, expect an empty list |
| a developer without the build right cannot retry a dead build | retry as that user, expect `not_found` |

## 16. Kinds and queues change safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a kind | yes | Add the message and the catalog entry. Its jobs wait until a worker names the kind. |
| Add a field to an argument message | yes | `buf breaking` guards the rest. Old workers ignore the field. |
| Change the timeout, the attempts, or the priority of a kind | yes | New jobs take the new values. Stored jobs keep theirs. |
| Add a queue | yes | Add it to the catalog, to `Queues()`, and to the subscription of its owner. |
| Add or drop a schedule | yes | Change `Schedules()`. Replicas with the old catalog keep enqueuing until they stop. |
| Change the right of a kind | yes | New jobs take the new right. Stored jobs keep the old one. |
| Remove or rename a kind | no | Stop enqueuing it, wait for an empty queue, then remove the handler and the message. |
| Move a kind to another queue | no | Add a new kind on the new queue, then remove the old one as above. |
| Give a queue another owner | no | Add a new queue for the new owner, then move its kinds. |

## 17. Version 0.2.1 does not cover these cases

- The names of the rights, and which role holds which right. The rights model of D-104 decides them.
- Which role holds rights on the whole installation.
- How the core learns the component of a caller. It needs certificates that name components (runtime section 18).
- Cancelling a queued or a running job through the API.
- Metric names. The telemetry spec decides them.
- The final Protobuf packages. Phase 5 of the build plan fixes them.

## Appendix A. Example: the builder and the issuer

The repository has no component code yet. The example shows the intended code, not real code.

```go
// controlplane/builder/builder.go
func New(ctx context.Context, env runtime.Env, cfg Config) (runtime.Service, error) {
	b := build.New(releasev1connect.NewReleaseServiceClient(env.Core), render.New(), pull.New(cfg.CacheDir))
	return jobs.Subscribe(env).
		Queue(catalog.Builds, cfg.Concurrency).
		Handle(catalog.BuildRelease.With(b.BuildRelease)).
		Build()
}

// controlplane/builder/internal/build/release.go
func (b *Builder) BuildRelease(ctx context.Context, job jobs.Job[*jobsv1.BuildRelease]) error {
	rel, err := b.releases.GetRelease(ctx, &releasev1.GetReleaseRequest{Id: job.Args.GetReleaseId()})
	if err != nil {
		return fmt.Errorf("read release %s: %w", job.Args.GetReleaseId(), err)
	}
	if rel.GetSource() == nil {
		return jobs.GiveUp(fmt.Errorf("release %s has no source", rel.GetId()))
	}
	// Render, pull, and store the result through the core. Storing accepts the same result twice.
	return nil
}
```

```go
// internal/jobs/catalog/issuer.go
var SessionExpiry = jobs.Queue{Name: "session-expiry", Owner: "issuer"}
var KeyRotation = jobs.Queue{Name: "key-rotation", Owner: "issuer"}

var ExpireSessions = jobs.NewKind[*jobsv1.ExpireSessions](SessionExpiry).
	Timeout(30 * time.Second).
	Attempts(3).
	Priority(jobs.PriorityBackground).
	Right("installation.operate")
```

```go
// controlplane/issuer/issuer.go: one component, two queues (D-238)
return jobs.Subscribe(env.Env).
	Queue(catalog.SessionExpiry, 1).
	Queue(catalog.KeyRotation, 1).
	Handle(catalog.ExpireSessions.With(s.ExpireSessions)).
	Handle(catalog.RotateKeys.With(k.RotateKeys)).
	Build()
```

```go
// controlplane/core/internal/release/create.go
job := catalog.BuildRelease.Job(&jobsv1.BuildRelease{ReleaseId: rel.ID}).
	Priority(jobs.PriorityInteractive) // a person just started the build
if err := broker.Enqueue(ctx, tx, job); err != nil {
	return fmt.Errorf("enqueue build of release %s: %w", rel.ID, err)
}
```
