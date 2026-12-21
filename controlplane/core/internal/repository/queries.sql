-- The caller passes the ID, because the keyring bound the ciphertext to it as context.
-- The row returns metadata only, never the ciphertext.
-- name: CreateCredential :one
INSERT INTO repository.credential (id, project_id, name, kind, github_app_id, github_installation_id, ciphertext)
VALUES (@id, @project_id, @name, @kind, sqlc.narg(github_app_id), sqlc.narg(github_installation_id), @ciphertext)
RETURNING id, project_id, name, kind, github_app_id, github_installation_id, created_at, version;

-- A credential of another project matches no row.
-- name: FindCredential :one
SELECT id, project_id, name, kind, github_app_id, github_installation_id, created_at, version
FROM repository.credential
WHERE project_id = @project_id AND id = @id;

-- name: ListCredentials :many
SELECT id, project_id, name, kind, github_app_id, github_installation_id, created_at, version
FROM repository.credential
WHERE project_id = @project_id
  AND (name, id) > (@after_name::text, @after_id::uuid)
ORDER BY name, id
LIMIT @n;

-- name: CountCredentials :one
SELECT count(*)
FROM repository.credential
WHERE project_id = @project_id;

-- No row means the canonical URL is known, and nothing changed.
-- name: CreateRepository :one
INSERT INTO repository.repository (project_id, url, credential_id)
VALUES (@project_id, @url, sqlc.narg(credential_id))
ON CONFLICT (project_id, url) DO NOTHING
RETURNING id, project_id, url, credential_id, created_at, version;

-- name: FindRepositoryByURL :one
SELECT id, project_id, url, credential_id, created_at, version
FROM repository.repository
WHERE project_id = @project_id AND url = @url;

-- A repository of another project matches no row (repository spec §6).
-- name: FindRepository :one
SELECT id, project_id, url, credential_id, created_at, version
FROM repository.repository
WHERE project_id = @project_id AND id = @id;

-- name: ListRepositories :many
SELECT id, project_id, url, credential_id, created_at, version
FROM repository.repository
WHERE project_id = @project_id
  AND (url, id) > (@after_url::text, @after_id::uuid)
ORDER BY url, id
LIMIT @n;

-- name: CountRepositories :one
SELECT count(*)
FROM repository.repository
WHERE project_id = @project_id;

-- The mask allows credential_id only, and NULL reads a public repository.
-- No row means the version is stale, or the repository is gone.
-- name: UpdateRepositoryCredential :one
UPDATE repository.repository
SET credential_id = sqlc.narg(credential_id),
    updated_at = now(),
    version = version + 1
WHERE project_id = @project_id AND id = @id AND version = @version
RETURNING id, project_id, url, credential_id, created_at, version;

-- The scan state of repositories, for the sources of GetApplication. A repository of any project matches by ID only.
-- name: ListScanStates :many
SELECT id, next_scan_at, scan_started_at, scanned_at, failures, last_error, last_error_param, failure_notified, scan_job_id
FROM repository.repository
WHERE id = ANY(@ids::uuid[]);

-- A repository is due when its time has come, or when a source names a path of it without a recorded path state (D-1035).
-- The sources come from the exported columns of application.source (D-1025). The row lock keeps two sweeps from enqueuing twice.
-- A failing repository is due only by next_scan_at: a failure records no path state (D-1258).
-- name: ListDueRepositories :many
SELECT r.id, r.project_id, p.organisation_id, r.scan_job_id
FROM repository.repository AS r
JOIN project.project AS p ON p.id = r.project_id
WHERE EXISTS (SELECT 1 FROM application.source AS s WHERE s.repository_id = r.id)
  AND (
        r.next_scan_at <= now()
     OR (r.last_error IS NULL AND EXISTS (
            SELECT 1
            FROM application.source AS s
            CROSS JOIN LATERAL unnest(s.paths) AS sp (path)
            WHERE s.repository_id = r.id
              AND NOT EXISTS (
                    SELECT 1 FROM repository.path_state AS ps
                    WHERE ps.application_id = s.application_id AND ps.repository_id = r.id
                      AND ps.ref = s.ref AND ps.path = sp.path
                )
        ))
  )
ORDER BY r.next_scan_at, r.id
LIMIT @max_rows
FOR UPDATE OF r SKIP LOCKED;

-- Interactive starts: ScanRepository and a new credential. next_scan_at stays as it is.
-- name: SetScanJob :exec
UPDATE repository.repository
SET scan_job_id = @scan_job_id,
    updated_at = now(),
    version = version + 1
WHERE id = @id;

-- The sweep moves next_scan_at forward with the enqueue, so the next sweep skips the repository.
-- name: SetScanJobAndDefer :exec
UPDATE repository.repository
SET scan_job_id = @scan_job_id,
    next_scan_at = now() + make_interval(secs => @defer_seconds::float8),
    updated_at = now(),
    version = version + 1
WHERE id = @id;

-- A repository of another project matches no row. The project is the scope of the job.
-- name: GetScanRepository :one
SELECT r.id, r.project_id, r.url, r.credential_id, r.scan_started_at
FROM repository.repository AS r
WHERE r.id = @id;

-- The one query that returns a ciphertext. Only the function that seals it for a scan job calls it.
-- name: GetScanCredential :one
SELECT c.id, c.kind, c.github_app_id, c.github_installation_id, c.ciphertext
FROM repository.credential AS c
WHERE c.id = @id;

-- The sources that name the repository, one row per source, from the exported columns of application.source (D-1025).
-- name: ListScanSources :many
SELECT s.application_id, s.role, s.rank, s.ref_kind, s.ref, s.paths
FROM application.source AS s
WHERE s.repository_id = @repository_id
ORDER BY s.application_id, s.rank;

-- The sources of the applications on every repository, from the exported columns of application.source (D-1025).
-- name: ListApplicationSources :many
SELECT s.application_id, s.repository_id, s.ref
FROM application.source AS s
WHERE s.application_id = ANY(@application_ids::uuid[]) AND s.repository_id IS NOT NULL
ORDER BY s.application_id, s.rank;

-- name: ListRefTipsOfRepositories :many
SELECT repository_id, ref, matched_ref, commit_sha
FROM repository.ref_tip
WHERE repository_id = ANY(@repository_ids::uuid[]);

-- name: ListRefTips :many
SELECT ref, matched_ref, commit_sha
FROM repository.ref_tip
WHERE repository_id = @repository_id
ORDER BY ref;

-- name: ListPathStates :many
SELECT application_id, ref, path, object_id, commit_sha
FROM repository.path_state
WHERE repository_id = @repository_id
ORDER BY application_id, ref, path;

-- No row means the result is not newer than the last recorded scan, and nothing changed (D-1036).
-- The end of the scan is the time of this call.
-- name: RecordScanSuccess :one
UPDATE repository.repository
SET scan_started_at = @started_at,
    scanned_at = now(),
    failures = 0,
    last_error = NULL,
    last_error_param = NULL,
    failure_notified = false,
    next_scan_at = now() + make_interval(secs => @interval_seconds::float8),
    updated_at = now(),
    version = version + 1
WHERE id = @id AND (scan_started_at IS NULL OR scan_started_at < @started_at)
RETURNING id;

-- The wait is 3 min × 2^max(0, failures − 2) after the new count, at most 1 h (D-521).
-- The third failure in a row sets failure_notified (D-1021).
-- name: RecordScanFailure :one
UPDATE repository.repository
SET scan_started_at = @started_at,
    failures = failures + 1,
    last_error = @last_error,
    last_error_param = sqlc.narg(last_error_param),
    failure_notified = failure_notified OR failures + 1 >= 3,
    next_scan_at = now() + make_interval(secs => LEAST(180 * power(2, GREATEST(0, failures + 1 - 2)), 3600)::float8),
    updated_at = now(),
    version = version + 1
WHERE id = @id AND (scan_started_at IS NULL OR scan_started_at < @started_at)
RETURNING failures, failure_notified;

-- name: UpsertRefTips :exec
INSERT INTO repository.ref_tip (repository_id, ref, matched_ref, commit_sha)
SELECT @repository_id, t.ref, t.matched_ref, t.commit_sha
FROM (SELECT unnest(@refs::text[]) AS ref, unnest(@matched_refs::text[]) AS matched_ref, unnest(@commit_shas::text[]) AS commit_sha) AS t
ON CONFLICT (repository_id, ref) DO UPDATE
SET matched_ref = excluded.matched_ref,
    commit_sha = excluded.commit_sha,
    updated_at = now(),
    version = repository.ref_tip.version + 1;

-- A path is missing when its flag is true, and its object ID is then ignored.
-- name: UpsertPathStates :exec
INSERT INTO repository.path_state (application_id, repository_id, ref, path, object_id, commit_sha)
SELECT t.application_id, @repository_id, t.ref, t.path, CASE WHEN t.missing THEN NULL ELSE t.object_id END, t.commit_sha
FROM (
    SELECT unnest(@application_ids::uuid[]) AS application_id, unnest(@refs::text[]) AS ref, unnest(@paths::text[]) AS path,
           unnest(@object_ids::text[]) AS object_id, unnest(@missing::bool[]) AS missing, unnest(@commit_shas::text[]) AS commit_sha
) AS t
ON CONFLICT (application_id, repository_id, ref, path) DO UPDATE
SET object_id = excluded.object_id,
    commit_sha = excluded.commit_sha,
    updated_at = now(),
    version = repository.path_state.version + 1;

-- A source that changed its ref leaves a tip that nothing reads.
-- name: DeleteStaleRefTips :exec
DELETE FROM repository.ref_tip AS t
WHERE t.repository_id = @repository_id
  AND NOT EXISTS (SELECT 1 FROM application.source AS s WHERE s.repository_id = t.repository_id AND s.ref = t.ref);

-- A source that changed its ref or its paths leaves a state that nothing reads.
-- name: DeleteStalePathStates :exec
DELETE FROM repository.path_state AS ps
WHERE ps.repository_id = @repository_id
  AND NOT EXISTS (
        SELECT 1 FROM application.source AS s
        WHERE s.repository_id = ps.repository_id AND s.application_id = ps.application_id
          AND s.ref = ps.ref AND ps.path = ANY(s.paths)
    );
