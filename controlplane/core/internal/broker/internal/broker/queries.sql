-- name: EnqueueJob :one
INSERT INTO broker.job (queue, kind, args, priority, max_attempts, timeout, run_at, organisation_id, project_id, application_id, required_right)
VALUES (
    @queue, @kind, @args, @priority, @max_attempts,
    make_interval(secs => @timeout_seconds::float8),
    COALESCE(sqlc.narg('run_at')::timestamptz, now()),
    sqlc.narg('organisation_id')::uuid, sqlc.narg('project_id')::uuid, sqlc.narg('application_id')::uuid,
    @required_right
)
RETURNING id;

-- name: NotifyJobs :exec
SELECT pg_notify('jobs', @queue::text);

-- name: GetJob :one
SELECT id, queue, kind, priority, state, attempt, max_attempts, timeout, run_at, lease_expires_at, deadline, errors,
       organisation_id, project_id, application_id, required_right, period_start, created_at, finished_at
FROM broker.job
WHERE id = @id;

-- name: GetLeasedJob :one
SELECT id, queue, kind, state, attempt, max_attempts, lease_token, lease_expires_at, deadline,
       organisation_id, project_id, application_id, required_right
FROM broker.job
WHERE id = @id;

-- Equal turns go first to the organisation served least recently (D-270, D-852).
-- name: ClaimCandidates :many
WITH turns AS (
    SELECT cand.id, cand.priority, cand.run_at,
           (SELECT tn.served_at FROM broker.turn AS tn
             WHERE tn.queue = cand.queue AND tn.priority = cand.priority
               AND tn.organisation = coalesce(cand.organisation_id, '00000000-0000-0000-0000-000000000000'::uuid)) AS served_at,
           row_number() OVER (PARTITION BY cand.priority, cand.organisation_id ORDER BY cand.run_at, cand.id) AS org_rank
    FROM broker.job AS cand
    WHERE cand.queue = sqlc.arg(queue)::text AND cand.kind = ANY(sqlc.arg(kinds)::text[]) AND cand.state = 'available' AND cand.run_at <= now()
)
SELECT job.id, job.kind
FROM broker.job AS job
JOIN turns USING (id)
ORDER BY turns.priority, turns.org_rank, turns.served_at NULLS FIRST, turns.run_at, turns.id
LIMIT @max_rows
FOR UPDATE OF job SKIP LOCKED;

-- name: LeaseJobs :many
UPDATE broker.job AS job
SET state = 'leased',
    attempt = job.attempt + 1,
    lease_token = leased.token,
    lease_expires_at = now() + make_interval(secs => @lease_seconds::float8),
    deadline = now() + job.timeout,
    updated_at = now(),
    version = job.version + 1
FROM (SELECT unnest(@ids::uuid[]) AS id, unnest(@tokens::uuid[]) AS token) AS leased
WHERE job.id = leased.id AND job.state = 'available'
RETURNING job.id, job.kind, job.args, job.attempt, job.lease_token, job.lease_expires_at, job.deadline,
          job.organisation_id, job.project_id, job.application_id, job.required_right;

-- Runs in the transaction of LeaseJobs. The order keeps two rounds from deadlocking.
-- name: RecordTurns :exec
INSERT INTO broker.turn (queue, priority, organisation, served_at)
SELECT DISTINCT job.queue, job.priority, coalesce(job.organisation_id, '00000000-0000-0000-0000-000000000000'::uuid), now()
FROM broker.job AS job
WHERE job.id = ANY(@ids::uuid[])
ORDER BY 1, 2, 3
ON CONFLICT (queue, priority, organisation) DO UPDATE
SET served_at = excluded.served_at, updated_at = now(), version = broker.turn.version + 1;

-- name: DeleteIdleTurns :execrows
DELETE FROM broker.turn AS turn
WHERE turn.served_at < now() - make_interval(secs => @idle_seconds::float8);

-- name: HeartbeatJob :one
UPDATE broker.job
SET lease_expires_at = now() + make_interval(secs => @lease_seconds::float8),
    updated_at = now(),
    version = version + 1
WHERE id = @id AND lease_token = @lease_token AND state = 'leased'
RETURNING lease_expires_at, deadline;

-- name: AckJob :execrows
UPDATE broker.job
SET state = 'completed', finished_at = now(), lease_expires_at = NULL, deadline = NULL,
    updated_at = now(), version = version + 1
WHERE id = @id AND lease_token = @lease_token AND state = 'leased';

-- name: FinishJob :execrows
UPDATE broker.job
SET state = 'completed', finished_at = now(), lease_expires_at = NULL, deadline = NULL,
    updated_at = now(), version = version + 1
WHERE id = @id AND lease_token = @lease_token AND state = 'leased';

-- A null lease token matches any lease, for the sweep.
-- name: FailJob :one
UPDATE broker.job
SET state = CASE WHEN attempt >= max_attempts THEN 'dead' ELSE 'available' END,
    run_at = CASE WHEN attempt >= max_attempts THEN run_at ELSE now() + make_interval(secs => @backoff_seconds::float8) END,
    finished_at = CASE WHEN attempt >= max_attempts THEN now() ELSE NULL END,
    lease_expires_at = NULL,
    deadline = NULL,
    errors = errors || jsonb_build_array(jsonb_build_object('attempt', attempt, 'time', now(), 'message', @message::text)),
    updated_at = now(),
    version = version + 1
WHERE id = @id AND state = 'leased' AND lease_token = COALESCE(sqlc.narg('lease_token')::uuid, lease_token)
RETURNING state, attempt;

-- name: GiveUpJob :execrows
UPDATE broker.job
SET state = 'dead', finished_at = now(), lease_expires_at = NULL, deadline = NULL,
    errors = errors || jsonb_build_array(jsonb_build_object('attempt', attempt, 'time', now(), 'message', @message::text)),
    updated_at = now(), version = version + 1
WHERE id = @id AND lease_token = @lease_token AND state = 'leased';

-- name: ReleaseJob :execrows
UPDATE broker.job
SET state = 'available', attempt = attempt - 1, lease_expires_at = NULL, deadline = NULL,
    updated_at = now(), version = version + 1
WHERE id = @id AND lease_token = @lease_token AND state = 'leased';

-- name: RetryDeadJob :execrows
UPDATE broker.job
SET state = 'available', attempt = 0, run_at = now(), finished_at = NULL,
    updated_at = now(), version = version + 1
WHERE id = @id AND state = 'dead';

-- name: LockExpiredJobs :many
SELECT id, queue, kind, attempt
FROM broker.job
WHERE state = 'leased' AND (lease_expires_at < now() OR deadline < now())
ORDER BY lease_expires_at, id
LIMIT @max_rows
FOR UPDATE SKIP LOCKED;

-- The period start aligns to the Unix epoch on the clock of the database (D-254).
-- The insert skips a period while the last job of the same kind waits or runs.
-- name: InsertScheduledJob :execrows
INSERT INTO broker.job (queue, kind, args, priority, max_attempts, timeout, organisation_id, project_id, application_id, required_right, period_start)
SELECT @queue, @kind, @args, @priority, @max_attempts,
       make_interval(secs => @timeout_seconds::float8),
       sqlc.narg('organisation_id')::uuid, sqlc.narg('project_id')::uuid, sqlc.narg('application_id')::uuid,
       @required_right,
       to_timestamp(floor(extract(epoch FROM now()) / @period_seconds::float8) * @period_seconds::float8)
WHERE NOT EXISTS (
    SELECT 1 FROM broker.job
    WHERE kind = @kind AND period_start IS NOT NULL AND state IN ('available', 'leased')
)
ON CONFLICT DO NOTHING;

-- A periodic job stays until its period has ended. A kind without a listed period has no schedule left.
-- name: DeleteFinishedJobs :execrows
DELETE FROM broker.job AS job
WHERE (
        (job.state = 'completed' AND job.finished_at < now() - make_interval(secs => @completed_seconds::float8))
     OR (job.state = 'dead' AND job.finished_at < now() - make_interval(secs => @dead_seconds::float8))
  )
  AND (
        job.period_start IS NULL
     OR NOT EXISTS (
            SELECT 1 FROM (SELECT unnest(@period_kinds::text[]) AS kind, unnest(@period_seconds::float8[]) AS seconds) AS period
            WHERE period.kind = job.kind AND job.period_start + make_interval(secs => period.seconds) > now()
        )
  );
