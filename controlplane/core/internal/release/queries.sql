-- One statement hands out the next number: insert 1, or add 1 on conflict (release spec §5).
-- name: NextReleaseNumber :one
INSERT INTO release.counter (application_id, last_number)
VALUES (@application_id, 1)
ON CONFLICT (application_id) DO UPDATE
SET last_number = release.counter.last_number + 1,
    updated_at = now(),
    version = release.counter.version + 1
RETURNING last_number;

-- build_job_id names the job that is enqueued right after the row, in the same transaction.
-- name: InsertRelease :one
INSERT INTO release.release (id, organisation_id, project_id, application_id, number, state, trigger, started_by, build_job_id)
VALUES (@id, @organisation_id, @project_id, @application_id, @number, 'building', @trigger, sqlc.narg(started_by), @build_job_id)
RETURNING id, number, created_at;

-- Equal commits collapse through the unique key. Plan 12 writes every mark as unchecked (D-990).
-- name: InsertCommits :exec
INSERT INTO release.commit (release_id, repository_id, ref, commit_sha)
SELECT @release_id, c.repository_id, c.ref, c.commit_sha
FROM (SELECT unnest(@repository_ids::uuid[]) AS repository_id, unnest(@refs::text[]) AS ref, unnest(@commit_shas::text[]) AS commit_sha) AS c
ON CONFLICT (release_id, repository_id, ref, commit_sha) DO NOTHING;
