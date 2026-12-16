# internal/jobs

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Declare each queue and kind once in `catalog/`, one file per owning component. Every kind sets timeout, attempts, and priority.
- The full name of its Protobuf argument message names a kind. Arguments carry only IDs.
- The core enqueues with `broker.Enqueue` inside the transaction that causes the job.
- A worker builds its service with `jobs.Subscribe(env).Queue(...).Handle(kind.With(fn)).Build()`.
- A handler stores its result through the core API, then returns nil. `jobs.GiveUp(err)` skips the retries.
- Storing a result accepts the same result twice, because a job may run twice.
- Workers claim through any core replica and report outcomes with the lease token through any replica.
- Only the broker in `controlplane/core` touches the job table.
- Test the broker on the Postgres of `task postgres:start`, and workers against `runtimetest`.
