# Jobs specification

**Version:** 0.11.0 · **Status:** draft · **Decisions:** D-041, D-058, D-104, D-117, D-209, D-211, D-218, D-238–D-274, D-277, D-296. Also D-495, D-508, D-552, D-555, D-855 to D-879, D-992, D-1010, D-1012, D-1027, D-1028, D-1030, D-1103, D-1200, D-1204, D-1206, D-1209
**Implementation plan:** `docs/plans/09-jobs-broker.md`. Plan 12 adds the first catalog entries and `Raise`.

A job is work that the core hands to one component, such as building a release.
Engineers and AI agents read this spec before they add a job kind, a queue, or a handler.
It covers the catalog, the client library, the three calls, and the broker in the core (D-239).

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The broker" means the package of the core that stores and hands out jobs.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Queue | A named line of jobs. Exactly one component owns it (D-238). |
| Kind | A type of job. Its name is the full name of its Protobuf argument message. |
| Job | One row of the job table: a kind, its arguments, and its state. |
| Draft | A job that the core has not stored yet. |
| Subscriber | A component that claims jobs. The builder and the scanner are subscribers. |
| Capacity | How many jobs of one queue a subscriber runs at once. |
| Claim | The call that asks the core for jobs, up to the free capacity. |
| Lease | The right of one subscriber to run one attempt of a job, for a limited time. |
| Lease token | The random value that proves a lease. |
| Attempt | One run of a job. A release does not count as one (D-240). |
| Outcome | The end of an attempt: ack, fail, give up, or release (D-240). |
| Dead job | A job that gave up or used its last attempt (D-243). |
| Scope | The organisation, project, and application of a job. An empty scope means the whole installation (D-252). |
| Right | The right that starts the work of a kind. Seeing and retrying its jobs needs it too (D-252). |
| Schedule | A draft that the core enqueues once per period (D-254). |
| Public message | The text of a failed attempt that the job API may show (D-267). |
| Hook | The function of the owner of a kind that runs when a job of that kind dies or comes back (D-992). |

## 3. A job travels from a transaction to a lease and back

```text
 core replica A          Postgres                      builder, capacity 2
 ──────────────          ────────                      ───────────────────
 Enqueue(tx) ──────────► job: available
 pg_notify, Interactive only ──► LISTEN in every replica
                                     Claim(builds, 2) ◄── any replica, waits up to 20 s
 replica B ── SKIP LOCKED ─► job: leased, token ───────► Lease: lease time, time left
                                                            handler runs
                         lease extended ◄── Heartbeat ───── every third of the lease time
 ReleaseService ◄──────────────────────── store the result, with the lease (D-258)
                         job: completed ◄── Complete(ack) ─ any replica (D-248)
```

No call binds a subscriber to one replica (D-249, D-265).
A core deploy therefore never restarts a running job.

## 4. Four packages implement the hand-off

| Package | Holds | Imported by |
| --- | --- | --- |
| `konfidence.cloud/internal/jobs` | queues, kinds, drafts, priorities, and the client library | the catalog, the broker, and subscribers |
| `konfidence.cloud/internal/jobs/catalog` | every queue, kind, and schedule, as package variables | the broker and subscribers |
| `konfidence.cloud/internal/jobs/jobstest` | the conformance suite of section 15 | tests of the broker and of runtimetest |
| `konfidence.cloud/controlplane/core/internal/broker` | the job table, the three calls, the sweep, and the API for background jobs | the core only |

- `internal/jobs` and its catalog MUST NOT import a database driver. Only the broker writes SQL (D-058).
- A subscriber MUST reach jobs only through `internal/jobs`, never through the job table (D-117).
- `JobService` MUST live in the stable internal package `konfidence.internal.jobs.v1` (D-552).
- The kinds and `BackgroundJobService` live under `proto/konfidence/jobs/v1alpha1/` until they turn stable (D-261).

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
func (k Kind[T]) Name() string // such as "konfidence.jobs.v1alpha1.BuildRelease"
func (k Kind[T]) Queue() Queue
```

```go
// internal/jobs/catalog/builder.go
package catalog

// Builds holds release builds. The builder handles them.
var Builds = jobs.Queue{Name: "builds", Owner: "builder"}

// BuildRelease runs one build, which makes a release from its sources (D-495).
var BuildRelease = jobs.NewKind[*jobsv1alpha1.BuildRelease](Builds).
	Timeout(15 * time.Minute).
	Attempts(10).
	Priority(jobs.PriorityNormal).
	Right("release.create")
```

- The catalog MUST hold one file per owning component, named after the component.
- Each builder method MUST return a copy. A `Kind` never changes after its declaration.
- `Timeout`, `Attempts`, and `Priority` MUST panic on a value of zero or less, or a priority outside 1 to 4.
- `Right` MUST panic on an empty name.
- A panic fires at program start, so `task test` of the catalog catches every bad declaration.
- Every kind MUST declare `Timeout`, `Attempts`, `Priority`, and `Right`. No library default exists (D-242, D-246, D-252).
- `catalog.Queues()` MUST return every queue of the catalog. The broker reads it at start.
- The catalog holds the entries of this table, and nothing else (D-1030, D-1200).

| Queue | Owner | Kind | Timeout | Attempts | Priority | Right |
| --- | --- | --- | --- | --- | --- | --- |
| `scan-sweeps` | `scanner` | `SweepRepositories` | 30 s | 3 | Background | `installation.operate` |
| `scans` | `scanner` | `ScanRepository` | 3 min | 3 | Normal | `application.edit` |
| `builds` | `builder` | `BuildRelease` | 15 min | 10 | Normal | `release.create` |
| `keysets` | `signer` | `CheckKeysets` | 5 min | 3 | Background | `installation.operate` |
| `keysets` | `signer` | `RotateKeyset` | 30 min | 10 | Background | `key.edit` |
| `sign-release` | `signer` | `SignRelease` | 5 min | 10 | Normal | `release.create` |

- `catalog.Schedules()` MUST hold two schedules.
  They are `jobs.Every(time.Minute, SweepRepositories)` (scanner spec §4) and `jobs.Every(24*time.Hour, CheckKeysets)`.
- `CheckKeysets` runs once per period, so at the first start of the core in a period too (signer spec §8, D-1206).
- The keyset kinds come from signer spec §8. The signer subscribes to `keysets` from M2b on (D-1200).
- `installation.operate` names no permission. It marks a kind whose jobs carry an empty scope (D-856, D-1030).
- No component subscribes to `builds` before M2c. A `BuildRelease` waits there and uses no attempt (D-990).
- M2a adds `SignRelease` with the values of signer spec §9. `FinishBuild` sets the priority of its build on the draft (D-910).
- No component subscribes to `sign-release` before M2f. A `SignRelease` waits there and uses no attempt (D-1209).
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
func (b *Broker) Enqueue(ctx context.Context, tx db.Tx, drafts ...jobs.Draft) ([]uuid.UUID, error)
func (b *Broker) Get(ctx context.Context, r db.Reader, id uuid.UUID) (Job, error)
func (b *Broker) Raise(ctx context.Context, tx db.Tx, id uuid.UUID, p jobs.Priority) (bool, error)
func (b *Broker) States(ctx context.Context, r db.Reader, ids []uuid.UUID) (map[uuid.UUID]State, error)

type State string // "available", "leased", "completed", or "dead" (section 9)
```

- The core MUST call `Enqueue` inside the transaction that causes the job (D-041).
- A rolled-back transaction MUST leave no job behind.
- `Enqueue` MUST return the IDs of its jobs in the order of the drafts (D-873).
- `Get` MUST return every field of section 9 except `args` and `lease_token`, and `broker.ErrNotFound` for an unknown ID.
- `Enqueue` MUST reject a draft whose queue is missing from the queues of the broker.
- The broker MUST take its queues and schedules at construction. Both default to the catalog (D-862).
- `Enqueue` MUST call `pg_notify('jobs', <queue>)` only for a draft of priority Interactive (D-264).
- A draft MAY override the priority of its kind. `After` and `At` MAY delay its start.
- No kind merges duplicate jobs (D-245). A handler reads the latest state, so a duplicate does no harm.
- A draft for the work of one application MUST set the scope down to that application (D-244, D-252).
- `Enqueue` MUST reject a scope with a project but no organisation, or an application but no project.
- `Enqueue` MUST accept a scope with an application (D-1010).
- `Raise` MUST set the priority of an `available` job to `p` when `p` runs earlier than its priority, and return true.
- `Raise` MUST leave a leased, finished, or dead job alone, and a job that already runs as early. It then returns false.
- `Raise` to Interactive MUST call `pg_notify('jobs', <queue>)`, as `Enqueue` does (D-1028).
- `States` MUST return the state of each job in one query. It MUST leave out a job that the cleanup deleted.
- `keyset` reads the rotation jobs of every organisation through `States` (keyset spec §11, D-1204).

### 6.1 The core enqueues periodic jobs without a leader

```go
func Every(period time.Duration, d Draft) Schedule

// internal/jobs/catalog/scanner.go
func scannerSchedules() []jobs.Schedule {
	return []jobs.Schedule{
		jobs.Every(time.Minute, SweepRepositories.Job(&jobsv1alpha1.SweepRepositories{})),
	}
}
```

The owning component only declares a schedule and handles its jobs. The broker in the core enqueues them.

- `catalog.Schedules()` MUST return every schedule, and MUST panic when two schedules share a kind (D-269).
- `catalog.Schedules()` MUST panic on a period below 1 min (D-864).
- `Every` MUST panic on a period below 1 s, so the suite of section 15 can use short periods.
- Every core replica MUST try to enqueue each schedule once per claim recheck, without a notification.
- The start of a period MUST come from `now()` of the database, aligned to the Unix epoch.
- A unique index on the kind and the start of the period MUST admit one job per period (D-254).
- A schedule MUST skip a period while its own last job waits or runs. A job without a period never counts.
- A schedule MUST NOT enqueue missed periods after the core was down.
- The cleanup MUST keep a periodic job until its period has ended.

## 7. A subscriber claims from its queues and handles kinds

```go
type Job[T proto.Message] struct {
	ID          string
	Args        T
	Attempt     int // 1 on the first run
	MaxAttempts int
}

type Handler struct{ /* unexported */ }

func (k Kind[T]) With(fn func(context.Context, Job[T]) error) Handler

// GiveUp marks an error that no retry can fix.
func GiveUp(err error) error

// Public marks text that the job API may show for this failure.
func Public(text string, err error) error

type Subscription struct{ /* unexported, immutable */ }

func Subscribe(env runtime.Env) Subscription
func (s Subscription) Queue(q Queue, capacity int) Subscription
func (s Subscription) Handle(h Handler) Subscription
func (s Subscription) Build() (runtime.Service, error)
```

`With` belongs to `Kind[T]`, because a Go method cannot take its own type parameter.
A handler whose argument type differs from its kind therefore fails to compile.

- `Build` MUST fail when a queue belongs to another component than `env.Name` (D-218).
- `Build` MUST fail on zero queues, on a capacity below 1, and on a queue named twice.
- `Build` MUST fail on a handler whose kind belongs to no subscribed queue, and on two handlers for one kind.
- The service MUST name its handled kinds in every claim. An old binary never receives a kind it lacks.
- The service MUST claim only while it has free capacity, and MUST hold at most one claim per queue.
- After a failed claim or an empty answer before the claim wait, the service MUST back off with jitter.
- The backoff MUST start at 100 ms and double each time, up to 10 s (D-265).
- A lease MUST reset the backoff.
- The handler MUST store its result through the API of the core before it returns nil (D-240).
- A job with a result MUST store it through the finishing method of its component service (D-555).
- The internal API spec names the finishing methods. Each one completes the job in the transaction of the result.
- Storing a result MUST accept the same result twice, because a job MAY run twice (D-209).

### 7.1 Every call of a handler carries its lease

- The context of a handler MUST carry the lease of its job.
- The client interceptor of the runtime MUST send that lease with every call to the core (D-258).
- The lease MUST travel in the header `Konfidence-Lease`, as `<job ID>:<token>` (D-861).
- An interceptor of the broker on the internal port MUST check that token before the handler runs.
- That interceptor MUST put the scope of the job into the context of the call.
- A call without the header MUST pass the interceptor unchanged.
- The core MUST answer `aborted` to a call whose lease token differs from the token of the job (D-878).
- The core MUST answer `aborted` to a call with a lease, other than `JobService`, once the deadline of the job has passed.
- A call with a lease from a component that does not own the queue of the job MUST get `permission_denied`.
- The core MUST answer `permission_denied` when the call reaches data outside the scope of the job.
- A job with an empty scope MAY reach data of the whole installation.
- A call that stores a result MUST check the token in the transaction that stores it.

```go
// package broker, in controlplane/core
// Finish completes the job of the lease in the context, inside the transaction of the result (D-871).
func (b *Broker) Finish(ctx context.Context, tx db.Tx) error
```

- A finishing method MUST call `Finish` in the transaction that stores its result.
- `Finish` MUST lock the job and answer `aborted` when the token differs from the token of the job.
- `Finish` MUST succeed without a change for a job that it already completed under that token.
- A stale subscriber therefore never overwrites a newer result.
- The handler deadline MUST come from the time left of the lease, counted on the monotonic clock (D-260).

### 7.2 Only public messages leave the subscriber

| The handler | Outcome | The job then |
| --- | --- | --- |
| returns nil | ack | completed |
| returns an error from `GiveUp` | give up | dead |
| returns another error, with attempts left | fail | available after the backoff |
| returns another error on its last attempt | fail | dead |
| panics | fail, with the stack in the log | as for another error |
| runs past its deadline | fail, with "the handler ran past its deadline of <timeout>" (D-863, D-874) | as for another error |
| returns after the drain cancelled it | release | available, in its old place |

- The library MUST report the fail at the deadline, also when the handler ignores its context (D-874).
- The slot of such a handler MUST stay taken until the handler returns.
- The message MUST write the timeout as Go formats a duration, such as `1s`.
- The library MUST send the text of `Public` as the message of a fail or a give-up (D-267).
- Without `Public`, the library MUST send the text "the handler failed; see the log of <component>, job <ID>".
- The library MUST log the full error at the subscriber.
- The text of `Public` MUST NOT hold a secret, a credential, or text from an error of another system.
- The core MUST store the message as the component sends it. It trusts the component to keep it public (D-879).

## 8. Three unary calls carry the hand-off

```proto
// proto/konfidence/internal/jobs/v1/job_service.proto
package konfidence.internal.jobs.v1;

service JobService {
  // Claim returns up to `capacity` leases. It waits up to the claim wait for the first job.
  rpc Claim(ClaimRequest) returns (ClaimResponse);
  // Heartbeat extends every lease of the caller and names the lost ones.
  rpc Heartbeat(HeartbeatRequest) returns (HeartbeatResponse);
  // Complete reports an outcome without a result. A finishing method reports the rest (D-555).
  rpc Complete(CompleteRequest) returns (CompleteResponse);
}

message ClaimRequest {
  string queue = 1;
  repeated string kinds = 2; // full names the caller handles
  uint32 capacity = 3;       // free capacity, at least 1
}
message ClaimResponse { repeated Lease leases = 1; } // empty after the claim wait

message Lease {
  LeaseRef ref = 1;
  google.protobuf.Any args = 2; // the type URL names the kind
  uint32 attempt = 3;
  uint32 max_attempts = 4;
  google.protobuf.Duration lease_time = 5; // until the lease expires
  google.protobuf.Duration time_left = 6;  // until the attempt deadline
}
message LeaseRef {
  string job_id = 1;
  string token = 2;
}

message HeartbeatRequest { repeated LeaseRef leases = 1; }
message HeartbeatResponse {
  repeated LeaseRef lost = 1;              // stop these handlers
  google.protobuf.Duration lease_time = 2; // the new lease time of every other lease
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
message Fail { string message = 1; }   // a public message (D-267)
message GiveUp { string message = 1; } // a public message (D-267)
message Release {}
message CompleteResponse {}
```

- The core MUST serve `JobService` on its internal port only.
- `Claim` MUST answer at once when a job waits, and MUST answer empty after the claim wait.
- `Claim` MUST return only kinds that the request names, and at most `capacity` leases.
- `Claim` MUST refuse a queue that the component of the caller does not own. The core reads that component from the identity of the call (D-277).
- A subscriber MUST send one `Heartbeat` for all its leases each time a third of the lease time passes.
- `Heartbeat` MUST NOT extend a lease past its deadline. A claim MUST NOT lease past it either.
- `Heartbeat` and `Complete` MUST answer `permission_denied` when the caller does not own the queue of the job (D-878).
- `Heartbeat` MUST extend a lease whose token matches and whose job is still leased, even after its expiry (D-271).
- `Heartbeat` MUST name a lease as lost when its token no longer matches or its deadline has passed.
- The library MUST cancel the context of a handler whose lease the core names as lost.
- The library MUST NOT cancel a handler only because heartbeats fail. Section 7.1 fences its result.
- `Complete` MUST accept a token through any core replica (D-248).
- `Complete` MUST succeed again for the same token and outcome, so a subscriber MAY retry it.
- `Complete` with `Ack` MUST succeed without a change when a finishing method already completed the job under that token.
- Any other outcome for such a job MUST fail with `failed_precondition` and change nothing.
- The broker MUST store the outcome of each token. Another outcome under that token then fails the same way (D-878).
- A subscriber MUST retry `Complete` on `unavailable` with the backoff of section 7.
- The core MUST cut a message at the error length limit.

## 9. The broker leases jobs fairly with SKIP LOCKED

The table `broker.job` lives in the schema of the broker, as the database spec states.

| Column | Type | Meaning |
| --- | --- | --- |
| `id` | `uuid` | `uuidv7()` of PostgreSQL 18 (D-263) |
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
| `errors` | `jsonb` | one entry per failed attempt: attempt, time, and public message |
| `retries` | `jsonb` | one entry per `RetryJob`: the last attempt before it, time, and account (D-1103) |
| `organisation_id`, `project_id`, `application_id` | `uuid` | the scope, or null for the whole installation |
| `required_right` | `text` | the right of the kind when the core enqueued the job |
| `period_start` | `timestamptz` | the period of a scheduled job, or null |
| `created_at`, `finished_at` | `timestamptz` | when the job entered and left the queue |
| `updated_at`, `version` | `timestamptz`, `bigint` | the last change of the row, as the database spec states |

| Index | Columns | Serves |
| --- | --- | --- |
| claim | `queue, priority, organisation_id, run_at, id` where `state = 'available'` | `Claim` and the fairness of D-270 |
| sweep | `lease_expires_at` where `state = 'leased'` | the sweep of section 10 |
| cleanup | `finished_at` where `state` is `completed` or `dead` | the retention of section 11 |
| schedule | unique `kind, period_start` where `period_start` is not null | one job per period (D-254) |
| listing | `organisation_id, project_id, application_id, created_at` | `ListJobs` |

The table `broker.turn` holds one row per queue, priority, and organisation, with `served_at` (D-877).
A null organisation uses the zero UUID there, so it counts as one organisation.

```sql
-- One transaction per claim round of a queue. Go assigns rows to waiting claims
-- before the UPDATE, so rows that no claim can take stay available.
WITH turns AS (
  SELECT j.id, j.priority, j.run_at, t.served_at,
         row_number() OVER (PARTITION BY j.priority, j.organisation_id ORDER BY j.run_at, j.id) AS turn
  FROM broker.job AS j
  LEFT JOIN broker.turn AS t
    ON t.queue = j.queue AND t.priority = j.priority
   AND t.organisation = coalesce(j.organisation_id, '00000000-0000-0000-0000-000000000000')
  WHERE j.queue = $1 AND j.kind = ANY($2) AND j.state = 'available' AND j.run_at <= now()
)
SELECT job.id, job.kind FROM broker.job AS job JOIN turns USING (id)
ORDER BY turns.priority, turns.turn, turns.served_at NULLS FIRST, turns.run_at, turns.id
LIMIT $3
FOR UPDATE OF job SKIP LOCKED;
```

- `konfidence schema migrate` MUST create the job table and its indexes with the schema of the core (D-234).
- Within one priority, the broker MUST hand out jobs round-robin across organisations (D-270).
- A null organisation MUST count as one organisation.
- Equal turns MUST go first to the organisation served least recently in that queue and priority (D-877).
- A claim round MUST record the time it served each organisation in `broker.turn`, in the transaction of its leases.
- The retention of section 11 MUST delete a row of `broker.turn` that has served nobody for the retention of dead jobs.
- Each core replica MUST hold one `LISTEN jobs` connection.
- A replica MUST run at most one claim round per queue at a time.
- A claim round MUST query the kinds of all waiting claims, up to the sum of their free capacity.
- A claim round MUST hand rows to waiting claims in arrival order.
- Each row MUST go to a claim that names its kind.
- A claim round MUST lease only the rows it handed out, then commit.
- A replica with waiting claims MUST start a round on each notification, and once per claim recheck.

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
| dead | retry through the API | available | kept | now |
| completed or dead | retention ends | deleted | none | none |

- The backoff MUST be attempt⁴ seconds with 10 % jitter either way (D-247).
- The broker MUST take another backoff as an option, for tests only (D-862).
- A release MUST keep `run_at`, so the job keeps its place in line.
- Every fail MUST append its public message to `errors`. A lease expiry counts, because a job MAY crash its subscriber.
- The sweep MUST append "the lease expired; see the log of <owner>", with the owner of the queue (D-863).
- Every replica MUST run the sweep. `SKIP LOCKED` keeps two sweeps apart.
- The sweep MUST fail every leased job whose lease or deadline has passed.
- A replica MUST NOT sweep until it has held database access for one full lease time (D-271).
- That wait MUST start again after every loss of database access, and at the start of the replica.

### 10.1 A hook lets the owner of a kind follow its deaths and retries

```go
// package broker, in controlplane/core
type Hook struct {
	// Dead runs in the transaction that moves a job of the kind to dead.
	Dead func(ctx context.Context, tx db.Tx, job HookJob) error
	// Revived runs in the transaction of RetryJob.
	Revived func(ctx context.Context, tx db.Tx, job HookJob) error
}

type HookJob struct {
	ID      uuid.UUID
	Kind    string
	Args    []byte // Protobuf binary of the argument message
	Scope   jobs.Scope
	Message string // the public message of the attempt that killed the job, empty for Revived
}

func WithHook(kind string, h Hook) Option
```

- The core MUST register a hook at the construction of the broker. A kind has at most one hook.
- `WithHook` MUST fail the construction for a kind that no queue of the broker holds.
- The broker MUST call `Dead` in the same transaction for every move to dead of the table in section 10.
- That covers a give-up, a fail on the last attempt, and a lease that expired on the last attempt.
- The broker MUST call `Revived` in the transaction of `RetryJob`, after the job turned `available`.
- An error of a hook MUST roll back its transaction. The job then keeps its earlier state.
- After a rolled-back `Dead`, the sweep fails the job again at its next run.
- After a failed `Revived`, `RetryJob` MUST answer `failed_precondition`, and the job stays dead (D-1012).
- A hook MUST change only tables of its own capability, through the functions of that capability.
- `BuildRelease` and `SignRelease` have hooks (release spec §7, D-1012). Other kinds have none in version 0.7.1.

## 11. The defaults hold until a load test changes them

| Setting | Default | Reason |
| --- | --- | --- |
| lease time | 30 s | A crashed subscriber frees its jobs within about 40 s, with sweep and recheck. |
| heartbeat | a third of the lease time | Two lost heartbeats still keep a lease. |
| claim wait | 20 s | It stays below the idle timeout of 60 s of common load balancers. |
| claim recheck | 1 s | It finds jobs without a notification, and jobs whose `run_at` arrived. |
| sweep | 5 s | It finds expired leases. |
| retention of completed jobs | 24 h | The UI shows the jobs of the last day. |
| retention of dead jobs | 14 d | Operators have two weeks to retry. |
| error length limit | 2 KiB | One message fits the UI. |

D-253 fixes these values.

- The core section of the configuration file MUST hold every setting of this table under `jobs` (D-868).
- The keys MUST be `leaseTime`, `claimWait`, `claimRecheck`, `sweep`, `retention.completed`, `retention.dead`, and `errorLength`.
- Every key MUST be optional, with the default of this table.
- A duration MUST be a Go duration such as `30s`. `errorLength` MUST count bytes.
- The core MUST stop at start on a value of zero or less.
- A subscriber MUST NOT hold a job setting. It reads the lease time from each lease.

## 12. The API for background jobs shows and retries jobs

```proto
// proto/konfidence/jobs/v1alpha1/background_job_service.proto
service BackgroundJobService {
  rpc ListJobs(ListJobsRequest) returns (ListJobsResponse);
  rpc GetJob(GetJobRequest) returns (GetJobResponse);
  rpc RetryJob(RetryJobRequest) returns (RetryJobResponse);
}
```

- The core MUST serve `BackgroundJobService` on its public port, for the UI (D-243, D-244).
- Each method MUST carry the access rule `OPEN_AUTHENTICATED`. Its handler checks each job (D-856).
- `ListJobs` MUST filter by organisation, project, application, queue, kind, and state.
- `ListJobs` MUST page its results.
- `ListJobs` MUST check rights only on the scopes of organisations that the caller belongs to (D-879).
- The public API MUST name a job by a public ID with the prefix `job`.
- Every call MUST show only jobs whose `required_right` the caller holds on the scope of the job (D-252, D-272).
- A job with an empty scope MUST need the right on the whole installation. Only a superadmin holds it (D-856).
- A superadmin MUST see only jobs with an empty scope. A member MUST never see one.
- A job with an application MUST count its scope chain: the application, its project, then the organisation (D-1010).
- A call on a job that the caller may not see MUST answer `not_found`, so its existence stays hidden.
- `GetJob` MUST return every field of section 9 except `args` and `lease_token`, plus the decoded arguments.
- `RetryJob` MUST accept only a dead job, and MUST answer `failed_precondition` for any other.
- A retry MUST keep the `errors` of earlier attempts.
- A retry MUST keep `attempt`, and MUST add the attempts of the kind to `max_attempts` (D-1103).
- An attempt number MUST therefore never repeat within one job. Each attempt keeps its own build log.
- A retry MUST append its entry to `retries`. `GetJob` returns it, so the UI groups attempts by run.

## 13. Both sides drain without losing a job

| Side | Step |
| --- | --- |
| subscriber | When its context ends, the service stops claiming. |
| subscriber | Handlers run until 5 s before the drain deadline of the runtime (D-262). |
| subscriber | The service then cancels the rest and releases each of them (D-240). |
| core replica | From the start of the drain, every new claim answers empty at once, also in-process. |
| core replica | A waiting claim answers empty at its next claim recheck (D-867). |
| core replica | Leases stay valid. The outcome arrives through another replica (D-248). |

- The service MUST read the drain deadline with `runtime.DrainDeadline(ctx)`.
- The broker MUST read `runtime.DrainDeadline` of its own context on every claim and every claim recheck.
- In single-binary mode the core drains last, so in-process releases still reach it (D-262).

## 14. Each failed call has one code

| Call | Condition | Code |
| --- | --- | --- |
| `Claim` | unknown queue, no kinds, or a capacity of 0 | `invalid_argument` |
| `Claim` | the caller does not own the queue | `permission_denied` |
| `Complete` | the token no longer matches the job | `aborted` |
| `Complete` | the job holds another outcome under that token | `failed_precondition` (D-860) |
| a call with a lease | the token differs from the token of the job | `aborted` (D-878) |
| a call with a lease, other than `JobService` | the deadline of the job has passed | `aborted` |
| `Heartbeat`, `Complete`, a call with a lease | the caller does not own the queue of the job | `permission_denied` |
| a call with a lease | the call reaches data outside the scope of the job | `permission_denied` |
| `RetryJob` | the job is not dead | `failed_precondition` |
| `GetJob`, `RetryJob` | unknown job, or a job that the caller may not see | `not_found` |

The library logs `aborted` at level WARN and drops the attempt.
Another subscriber already holds the job, or the sweep already failed it.

## 15. One suite tests the broker and the fake on the same outcomes

- `internal/jobs/jobstest` MUST run this table against the broker and the fake job queue of runtimetest (D-274).
- Broker runs MUST use the Postgres of `task postgres:start`.
- Rows on scope, rights, schedules, transactions, and the database run only against the broker.

Each row guards an outcome that a person or an operator would notice (TC-39).

| Outcome | Test | Runs on |
| --- | --- | --- |
| a core deploy does not restart a running build | lease a job, stop the replica, complete through another, expect one attempt | broker |
| database maintenance longer than a lease does not restart running builds | cut the database for longer than a lease of 2 s, heartbeat after, expect one attempt (D-859) | broker |
| a build on a crashed builder runs again within about 40 s | lease a job, stop the heartbeats, expect a second attempt | both |
| a builder never runs more builds than its capacity | capacity 2, enqueue 5, expect at most 2 leased | both |
| a build that a person starts runs before queued background work | enqueue normal jobs, then an interactive one, expect it first | both |
| a waiting scan that a person asks for runs before other waiting scans | enqueue normal jobs, raise the last to Interactive, expect it first | broker |
| one organisation's backlog does not starve another organisation | enqueue 50 jobs for one, then 1 for another, claim 2 at once, expect it among them | both |
| a worker deploy hands back its build without using an attempt | release a job, expect it first and attempt 0 | both |
| a build that fails 10 times shows among dead jobs, and a retry runs it again | fail it 10 times, list dead jobs, retry, expect a lease of attempt 11 that keeps the 10 errors and one entry of `retries` | both |
| a builder cannot change the reported outcome of a build | release a job, then fail it under the same token, expect `failed_precondition` | both |
| a rolling deploy never hands a new kind of work to an old builder | claim without the kind, expect no lease of it | both |
| a builder cannot take the scans of the scanner | claim the queue of the scanner as the builder, expect `permission_denied` | both |
| a hung build fails its attempt at its deadline | timeout 1 s, sleep 2 s, expect a fail with the deadline message | both |
| a failed release creation starts no build | enqueue, roll back, expect an empty queue | broker |
| three core replicas start one sweep per period | run three brokers, ack each sweep, expect one job per period of 1 s | broker |
| a stopped scanner does not pile up sweeps | no subscriber for three periods of 1 s, expect one waiting job | broker |
| a cut-off builder cannot overwrite a newer result | store with a lease that expired and moved on, expect `aborted` | broker |
| a failure shows no secret in the UI | fail with an error that holds a password, expect the fixed text | both |
| a developer of another project sees none of its jobs | list and read as that user, expect an empty list and `not_found` | broker |
| a viewer cannot retry a dead build | retry as a Viewer of its project, expect `not_found` (D-859) | broker |
| a build that dies shows as failed, and a retry shows it as running | kill a job with a hook through give-up, last fail, and sweep, then retry. Expect each hook call | broker |
| a retry that its hook refuses changes nothing | let `Revived` fail, expect `failed_precondition` and a dead job | broker |
| a failing hook loses no death | let `Dead` fail once, expect the job leased until the sweep, then dead with one hook call | broker |

## 16. Kinds and queues change safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a kind | yes | Add the message and the catalog entry. Its jobs wait until a subscriber names the kind. |
| Add a field to an argument message | yes | `buf breaking` guards the rest once the package is stable. Old subscribers ignore the field. |
| Change the timeout, the attempts, or the priority of a kind | yes | New jobs take the new values. Stored jobs keep theirs. |
| Add a queue | yes | Add it to the catalog, to `Queues()`, and to the subscription of its owner. |
| Add or drop a schedule | yes | Change `Schedules()`. Replicas with the old catalog keep enqueuing until they stop. |
| Change the right of a kind | yes | New jobs take the new right. Stored jobs keep the old one (D-272). |
| Remove or rename a kind | no | Stop enqueuing it, wait for an empty queue, then remove the handler and the message. |
| Move a kind to another queue | no | Add a new kind on the new queue, then remove the old one as above. |
| Give a queue another owner | no | Add a new queue for the new owner, then move its kinds. |

## 17. Version 0.11.0 does not cover these cases

- The names of the rights, and which role holds which right. The rights model of D-104 decides them.
- Which role holds rights on the whole installation.
- Server-side limits on `Claim`, on `ListJobs`, and on waiting jobs per organisation.
- A lost `Claim` answer, which costs the jobs an attempt.
- A job that every drain releases again. It never dies and never raises an alarm.
- Cancelling a queued or a running job through the API.
- A hook when the retention deletes a completed or a dead job.
- Metrics of dead jobs and of the oldest available job. They come with M1 and its alert (D-857).
- The test row "a builder cannot read a release of another organisation". The first component service adds it (D-858).
- The code of the `permission_denied` check on data outside the scope of a job. The first component service adds it with that row.
- Screens for jobs. They come with M1 (D-870).

## Appendix A. Example: the builder and the scanner

The repository has no component code yet. The example shows the intended code, not real code.

```go
// controlplane/builder/builder.go
func New(ctx context.Context, env runtime.Env, cfg Config) (runtime.Service, error) {
	b := build.New(builderv1connect.NewBuilderServiceClient(env.Core), render.New(), pull.New(cfg.CacheDir))
	return jobs.Subscribe(env).
		Queue(catalog.Builds, cfg.Concurrency).
		Handle(catalog.BuildRelease.With(b.BuildRelease)).
		Build()
}

// controlplane/builder/internal/build/release.go
func (b *Builder) BuildRelease(ctx context.Context, job jobs.Job[*jobsv1alpha1.BuildRelease]) error {
	// ctx carries the lease, so the core checks this read against the scope of the job.
	build, err := b.builds.GetBuild(ctx, &builderv1.GetBuildRequest{Id: job.Args.GetBuildId()})
	if err != nil {
		return fmt.Errorf("read build %s: %w", job.Args.GetBuildId(), err)
	}
	if len(build.GetSources()) == 0 {
		return jobs.GiveUp(jobs.Public("the application has no source", nil))
	}
	// Render, pull, and upload, then call FinishBuild. It completes the job and accepts the same result twice.
	return nil
}
```

```go
// internal/jobs/catalog/scanner.go
var ScanSweeps = jobs.Queue{Name: "scan-sweeps", Owner: "scanner"}
var Scans = jobs.Queue{Name: "scans", Owner: "scanner"}

var SweepRepositories = jobs.NewKind[*jobsv1alpha1.SweepRepositories](ScanSweeps).
	Timeout(30 * time.Second).
	Attempts(3).
	Priority(jobs.PriorityBackground).
	Right("installation.operate")

var ScanRepository = jobs.NewKind[*jobsv1alpha1.ScanRepository](Scans).
	Timeout(3 * time.Minute).
	Attempts(3).
	Priority(jobs.PriorityNormal).
	Right("application.edit")
```

```go
// controlplane/scanner/scanner.go: one component, two queues (D-238)
return jobs.Subscribe(env).
	Queue(catalog.ScanSweeps, 1).
	Queue(catalog.Scans, cfg.Concurrency).
	Handle(catalog.SweepRepositories.With(s.SweepRepositories)).
	Handle(catalog.ScanRepository.With(s.ScanRepository)).
	Build()
```

```go
// controlplane/core/internal/release/create.go
job := catalog.BuildRelease.Job(&jobsv1alpha1.BuildRelease{BuildId: build.ID}).
	Priority(jobs.PriorityInteractive) // a person just started the build
if err := broker.Enqueue(ctx, tx, job); err != nil {
	return fmt.Errorf("enqueue build %s: %w", build.ID, err)
}
```
