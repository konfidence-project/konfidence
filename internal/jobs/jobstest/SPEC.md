# Job conformance suite specification

**Version:** 0.2.1 · **Status:** draft · **Decisions:** D-274, D-855, D-859, D-862, D-865, D-873
**Implementation plan:** `docs/plans/09-jobs-broker.md`

The package `konfidence.cloud/internal/jobs/jobstest` runs one outcome table against every implementation of the job queue.
Section 15 of [`../SPEC.md`](../SPEC.md) holds the table, because one spec covers the whole hand-off (D-239).
Engineers read this spec before they change the broker, the fake job queue, or the suite.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The suite" means `konfidence.cloud/internal/jobs/jobstest`. "An implementation" means the broker or the fake job queue.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Driver | The interface through which the suite drives one implementation (D-865). |
| Test kind | A kind that only the suite declares. Its argument is a well-known wrapper message (D-855). |
| Shared row | A row of jobs spec section 15 that runs on both implementations. |
| Broker row | A row of jobs spec section 15 that runs only on the broker. |

## 3. The suite drives every implementation through one driver

```text
 broker test ──► jobstest.Run(newBrokerDriver) ─┐
                                                 ├─► shared rows ─► Driver ─► Env.Core ─► JobService
 runtimetest test ──► jobstest.Run(newFake) ─────┘                    │
                                                                      └─► Enqueue, Get, Retry
```

## 4. The driver hides the implementation

```go
package jobstest

type Config struct {
	LeaseTime time.Duration // 2 s unless a row sets it
	ClaimWait time.Duration // 100 ms unless a row sets it
	Backoff   func(attempt int) time.Duration // no delay unless a row sets it
	Sweep     time.Duration // 200 ms unless a row sets it
	Queues    []jobs.Queue  // Queues() of this package
}

type Job struct {
	State   string   // "available", "leased", "completed", or "dead"
	Attempt int
	Errors  []string // one public message per failed attempt
}

type Driver interface {
	Enqueue(d jobs.Draft) string // stores one draft and returns the ID of its job
	Get(id string) Job
	Retry(id string)              // as RetryJob does for a dead job
	Env(component string) runtime.Env
	Start(svc runtime.Service) (stop func())
}

func Queues() []jobs.Queue

// Run declares a Ginkgo container with every shared row.
func Run(newDriver func(Config) Driver)
```

- The suite MUST declare its test kinds in this package. The catalog MUST NOT hold them (D-855).
- `Run` MUST fill every field of `Config` before it calls `newDriver`. A driver passes each value on as it is.
- The fake job queue MAY ignore `Sweep`. It expires each lease on its own.
- `Queues()` MUST return the queue `builds` of the component `builder`, and `scans` and `scan-sweeps` of `scanner`.
- A broker refuses a schedule that names an unknown queue. The schedule of the catalog names `scan-sweeps`.
- A test kind MUST use a distinct wrapper message, such as `google.protobuf.StringValue`.
- `Env` MUST return an environment whose `Core` reaches the `JobService` of the implementation as `component`.
- Every row MUST call `JobService` through `Env.Core`, either raw or through `jobs.Subscribe`.
- Every row MUST create its own driver, so no row sees jobs of another.
- `Get`, `Retry`, and `Enqueue` MUST fail the test on an error. A row then reads outcomes only.
- Each implementation MUST hand its queues and schedules over from `Config` (D-862).

## 5. Each row lives in exactly one place

| Rows of jobs spec section 15 | Live in |
| --- | --- |
| every shared row | `Run` of this package |
| broker rows on replicas, the database, transactions, schedules, and leases | the tests of `controlplane/core/internal/broker` |
| broker rows on rights | the tests of `controlplane/core` through the public port |

- The tests of the broker MUST call `Run` with the Postgres of `task postgres:start`.
- The tests of runtimetest MUST call `Run` with the fake job queue (runtimetest spec section 8).
- No row MUST appear twice. No test MUST exist that the table does not list (TC-39).
- A row MUST NOT wait longer than 10 s. The timings of D-859 keep it short.

## 6. Conformance is tested by the suite itself

A shared row that passes on the fake and fails on the broker shows a fake that lies.
The suite has no tests of its own.

## 7. The suite changes safely in these steps

| Change | Safe in one change | How |
| --- | --- | --- |
| Add a row | yes | Add it to jobs spec section 15 first, then here. |
| Add a method to `Driver` | yes | Implement it in the broker and the fake in the same change. |
| Drop a row | no | Drop it from jobs spec section 15 first, as a spec change. |

## 8. Version 0.2.0 does not cover these cases

- The row on the scope of a lease. The first component service adds it (D-858).
