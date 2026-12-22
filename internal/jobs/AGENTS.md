# internal/jobs

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Declare each queue and kind once in `catalog/`, one file per owning component. Every kind sets timeout, attempts, priority, and right.
- The full name of its Protobuf argument message names a kind. Arguments carry only IDs.
- The core enqueues with `broker.Enqueue` inside the transaction that causes the job.
- A draft for one application sets its scope down to that application. Seeing and retrying a job needs the right of its kind on that scope.
- The catalog holds `scan-sweeps`, `scans`, and `builds` with their kinds. `builds` waits for a subscriber until M2c.
- `broker.Raise` moves a waiting job to an earlier priority, such as "Scan now" on a waiting scan.
- Periodic work goes into `catalog.Schedules()` with `jobs.Every`. Every core replica enqueues it, and a unique index admits one job per period.
- A subscriber builds its service with `jobs.Subscribe(env).Queue(q, capacity).Handle(kind.With(fn)).Build()`.
- A handler stores its result through the finishing method of its component service, then returns nil. That method completes the job. `jobs.GiveUp(err)` skips the retries.
- Pass the handler's `ctx` to every core call. It carries the lease in the header `Konfidence-Lease`, and the core checks scope and token with it.
- Only `jobs.Public(text, err)` reaches the UI. Never put a secret or another system's error text into it.
- Storing a result accepts the same result twice, because a job may run twice.
- Subscribers claim through any core replica and report outcomes with the lease token through any replica.
- The broker shares each priority round-robin across organisations. Only Interactive jobs send a notification.
- The owner of a kind MAY register one `broker.WithHook`. It runs in the transaction of each death and of `RetryJob`. A refused retry answers `failed_precondition`.
- Only the broker in `controlplane/core` touches the job table. It takes its queues and schedules at construction, by default from the catalog.
- A job with an empty scope is visible only to a superadmin. A job of an application counts the chain of the application, its project, and the organisation.
- A lease works only for the component that owns its queue, and only until its deadline. The broker refuses another outcome under the same token.
- The public API names a job `job_…` and shows a job of an application to holders of its right.
- `RetryJob` keeps `attempt` and adds the attempts of the kind. An attempt number never repeats within a job. `retries` records who retried and when.
- `jobstest` runs one outcome table against the broker and the fake job queue. Add no tests beside it.
