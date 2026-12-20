-- name: CreateApplication :one
INSERT INTO application.application (project_id, name, description)
VALUES (@project_id, @name, @description)
RETURNING id, project_id, name, description, created_at, version;

-- An application of another project matches no row (D-639).
-- name: FindApplication :one
SELECT id, project_id, name, description, created_at, version
FROM application.application
WHERE project_id = @project_id AND id = @id;

-- name: ProjectOfApplication :one
SELECT project_id
FROM application.application
WHERE id = @id;

-- name: ListApplications :many
SELECT id, project_id, name, description, created_at, version
FROM application.application
WHERE project_id = @project_id
  AND (name, id) > (@after_name::text, @after_id::uuid)
ORDER BY name, id
LIMIT @n;

-- name: CountApplications :one
SELECT count(*)
FROM application.application
WHERE project_id = @project_id;

-- A field outside the mask stays NULL in the arguments and keeps its value.
-- No row means the version is stale, or the application is gone.
-- name: UpdateApplication :one
UPDATE application.application
SET name = coalesce(sqlc.narg(name)::text, name),
    description = coalesce(sqlc.narg(description)::text, description),
    updated_at = now(),
    version = version + 1
WHERE project_id = @project_id AND id = @id AND version = @version
RETURNING id, project_id, name, description, created_at, version;

-- ReplaceSources and ReplaceGraph move the etag of the application.
-- No row means the version is stale, or the application is gone.
-- name: BumpApplication :one
UPDATE application.application
SET updated_at = now(),
    version = version + 1
WHERE project_id = @project_id AND id = @id AND version = @version
RETURNING id, project_id, name, description, created_at, version;

-- name: InsertSource :exec
INSERT INTO application.source (application_id, role, rank, kind, repository_id, ref_kind, ref, paths)
VALUES (@application_id, @role, @rank, @kind, sqlc.narg(repository_id), @ref_kind, @ref, @paths);

-- name: DeleteSources :exec
DELETE FROM application.source
WHERE application_id = @application_id;

-- name: ListSources :many
SELECT id, application_id, role, rank, kind, repository_id, ref_kind, ref, paths
FROM application.source
WHERE application_id = @application_id
ORDER BY rank;

-- A ring whose name stays keeps its ID, because its values hang on it (D-923).
-- name: UpsertRing :one
INSERT INTO application.ring (application_id, name)
VALUES (@application_id, @name)
ON CONFLICT (application_id, name) DO UPDATE SET name = EXCLUDED.name
RETURNING id;

-- Exactly one of the two IDs is set.
-- name: InsertRingMember :exec
INSERT INTO application.ring_member (ring_id, landscape_group_id, landscape_id)
VALUES (@ring_id, sqlc.narg(landscape_group_id), sqlc.narg(landscape_id));

-- No row means a ring name is not in the application, so nothing is written.
-- name: InsertEdge :execrows
INSERT INTO application.edge (from_ring_id, to_ring_id)
SELECT f.id, t.id
FROM application.ring AS f
JOIN application.ring AS t ON t.application_id = f.application_id
WHERE f.application_id = @application_id AND f.name = @from_ring AND t.name = @to_ring;

-- The members and edges go with their rings.
-- name: DeleteOtherRings :exec
DELETE FROM application.ring
WHERE application_id = @application_id AND name <> ALL (@names::text[]);

-- name: DeleteRingMembers :exec
DELETE FROM application.ring_member AS m
USING application.ring AS r
WHERE r.id = m.ring_id AND r.application_id = @application_id;

-- Both ends of an edge lie in one application.
-- name: DeleteEdges :exec
DELETE FROM application.edge AS e
USING application.ring AS r
WHERE r.id = e.from_ring_id AND r.application_id = @application_id;

-- name: ListRings :many
SELECT id, name
FROM application.ring
WHERE application_id = @application_id
ORDER BY id;

-- name: ListRingMembers :many
SELECT m.ring_id, m.landscape_group_id, m.landscape_id
FROM application.ring_member AS m
JOIN application.ring AS r ON r.id = m.ring_id
WHERE r.application_id = @application_id
ORDER BY m.ring_id, m.id;

-- name: ListEdges :many
SELECT f.name AS from_ring, t.name AS to_ring
FROM application.edge AS e
JOIN application.ring AS f ON f.id = e.from_ring_id
JOIN application.ring AS t ON t.id = e.to_ring_id
WHERE f.application_id = @application_id
ORDER BY e.id;

-- Two saves of one level and scope must not take the same number, so the caller locks first.
-- The key hashes a prefix and the scope, so no other lock shares it.
-- name: LockValues :exec
SELECT pg_advisory_xact_lock(hashtextextended(
    'values:' || sqlc.arg(project_id)::uuid::text || ':' || coalesce(sqlc.narg(application_id)::uuid::text, '') || ':' || sqlc.arg(level)::application.value_level::text || ':' || coalesce(sqlc.narg(scope_id)::uuid::text, ''), 0));

-- name: SaveValues :one
INSERT INTO application.values (project_id, application_id, level, scope_id, number, yaml, created_by)
SELECT @project_id::uuid, sqlc.narg(application_id)::uuid, @level::application.value_level, sqlc.narg(scope_id)::uuid,
       coalesce(max(v.number), 0) + 1, @yaml::text, @created_by::uuid
FROM (SELECT 1) AS one
LEFT JOIN application.values AS v
    ON v.project_id = @project_id
   AND v.application_id IS NOT DISTINCT FROM sqlc.narg(application_id)::uuid
   AND v.level = @level::application.value_level
   AND v.scope_id IS NOT DISTINCT FROM sqlc.narg(scope_id)::uuid
RETURNING id, project_id, application_id, level, scope_id, number, yaml, created_by, created_at;

-- The newest version of each level and scope, or every version with include_history.
-- A NULL application_id lists the whole project. The values of a removed ring stay out (D-923).
-- name: ListValues :many
SELECT v.id, v.project_id, v.application_id, v.level, v.scope_id, v.number, v.yaml, v.created_by, v.created_at
FROM application.values AS v
WHERE v.project_id = @project_id
  AND (sqlc.narg(application_id)::uuid IS NULL OR v.application_id = sqlc.narg(application_id)::uuid)
  AND (@include_history::boolean OR NOT EXISTS (
        SELECT 1
        FROM application.values AS n
        WHERE n.project_id = v.project_id
          AND n.application_id IS NOT DISTINCT FROM v.application_id
          AND n.level = v.level
          AND n.scope_id IS NOT DISTINCT FROM v.scope_id
          AND n.number > v.number))
  AND (v.level <> 'RING' OR EXISTS (SELECT 1 FROM application.ring AS r WHERE r.id = v.scope_id))
  AND v.id > @after_id::uuid
ORDER BY v.id
LIMIT @n;

-- name: CountValues :one
SELECT count(*)
FROM application.values AS v
WHERE v.project_id = @project_id
  AND (sqlc.narg(application_id)::uuid IS NULL OR v.application_id = sqlc.narg(application_id)::uuid)
  AND (@include_history::boolean OR NOT EXISTS (
        SELECT 1
        FROM application.values AS n
        WHERE n.project_id = v.project_id
          AND n.application_id IS NOT DISTINCT FROM v.application_id
          AND n.level = v.level
          AND n.scope_id IS NOT DISTINCT FROM v.scope_id
          AND n.number > v.number))
  AND (v.level <> 'RING' OR EXISTS (SELECT 1 FROM application.ring AS r WHERE r.id = v.scope_id));

-- name: UpsertDraft :one
INSERT INTO application.draft (project_id, account_id, step, body)
VALUES (@project_id, @account_id, @step, @body)
ON CONFLICT (project_id, account_id) DO UPDATE SET
    step = EXCLUDED.step,
    body = EXCLUDED.body,
    updated_at = now(),
    version = draft.version + 1
RETURNING step, body, updated_at;

-- A draft of another person matches no row (D-829).
-- name: FindDraft :one
SELECT step, body, updated_at
FROM application.draft
WHERE project_id = @project_id AND account_id = @account_id;

-- A missing draft deletes nothing and is no error.
-- name: DeleteDraft :exec
DELETE FROM application.draft
WHERE project_id = @project_id AND account_id = @account_id;
