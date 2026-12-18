-- name: CreateProject :one
INSERT INTO project.project (organisation_id, name, description)
VALUES (@organisation_id, @name, @description)
RETURNING id, organisation_id, name, description, created_at, version;

-- A project of another organisation matches no row (D-639).
-- name: FindProject :one
SELECT id, organisation_id, name, description, created_at, version
FROM project.project
WHERE organisation_id = @organisation_id AND id = @id;

-- name: OrganisationOfProject :one
SELECT organisation_id
FROM project.project
WHERE id = @id;

-- A field outside the mask stays NULL in the arguments and keeps its value.
-- No row means the version is stale, or the project is gone.
-- name: UpdateProject :one
UPDATE project.project
SET name = coalesce(sqlc.narg(name)::text, name),
    description = coalesce(sqlc.narg(description)::text, description),
    updated_at = now(),
    version = version + 1
WHERE organisation_id = @organisation_id AND id = @id AND version = @version
RETURNING id, organisation_id, name, description, created_at, version;

-- The caller reads every project of the organisation, or only the listed projects.
-- Each pattern must match the name.
-- name: ListProjects :many
SELECT id, organisation_id, name, description, created_at, version
FROM project.project
WHERE organisation_id = @organisation_id
  AND (@all_projects::boolean OR id = ANY (@project_ids::uuid[]))
  AND lower(name) LIKE ALL (SELECT lower(t) FROM unnest(@text_patterns::text[]) AS t)
  AND (name, id) > (@after_name::text, @after_id::uuid)
ORDER BY name, id
LIMIT @n;

-- name: CountProjects :one
SELECT count(*)
FROM project.project
WHERE organisation_id = @organisation_id
  AND (@all_projects::boolean OR id = ANY (@project_ids::uuid[]))
  AND lower(name) LIKE ALL (SELECT lower(t) FROM unnest(@text_patterns::text[]) AS t);

-- The caller checks that the person still reads the project.
-- name: FindLastProject :one
SELECT p.id, p.organisation_id, p.name, p.description, p.created_at, p.version
FROM project.last_project AS l
JOIN project.project AS p ON p.id = l.project_id
WHERE l.account_id = @account_id AND l.organisation_id = @organisation_id
  AND p.organisation_id = l.organisation_id;

-- No row means the project belongs to another organisation, so nothing is written.
-- name: MarkProjectVisited :execrows
INSERT INTO project.last_project (account_id, organisation_id, project_id)
SELECT @account_id, p.organisation_id, p.id
FROM project.project AS p
WHERE p.id = @project_id AND p.organisation_id = @organisation_id
ON CONFLICT (account_id, organisation_id) DO UPDATE SET
    project_id = EXCLUDED.project_id,
    updated_at = now(),
    version = last_project.version + 1;

-- name: DeleteLastProject :exec
DELETE FROM project.last_project
WHERE account_id = @account_id AND organisation_id = @organisation_id;
