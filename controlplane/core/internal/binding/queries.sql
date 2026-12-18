-- No row means the account holds no membership in the organisation, or the project belongs to another organisation.
-- A binding on the same scope raises a unique violation.
-- name: CreateBinding :one
INSERT INTO binding.binding (account_id, organisation_id, project_id, role)
SELECT m.account_id, m.organisation_id, sqlc.narg(project_id)::uuid, @role
FROM account.membership AS m
WHERE m.account_id = @account_id
  AND m.organisation_id = @organisation_id
  AND (
      sqlc.narg(project_id)::uuid IS NULL
      OR EXISTS (
          SELECT 1 FROM project.project AS p
          WHERE p.id = sqlc.narg(project_id)::uuid AND p.organisation_id = @organisation_id
      )
  )
RETURNING id, account_id, organisation_id, project_id, role, version;

-- name: ProjectInOrganisation :one
SELECT EXISTS (
    SELECT 1 FROM project.project WHERE id = @project_id AND organisation_id = @organisation_id
);

-- name: FindBinding :one
SELECT id, account_id, organisation_id, project_id, role, version
FROM binding.binding
WHERE id = @id;

-- No row means the version is stale, or the binding is gone.
-- name: ChangeRole :one
UPDATE binding.binding
SET role = @role, updated_at = now(), version = version + 1
WHERE id = @id AND version = @version
RETURNING id, account_id, organisation_id, project_id, role, version;

-- Version 0 deletes whatever version is current.
-- name: DeleteBinding :execrows
DELETE FROM binding.binding
WHERE id = @id AND (@version::bigint = 0 OR version = @version);

-- name: DeleteBindingsForMember :execrows
DELETE FROM binding.binding
WHERE account_id = @account_id AND organisation_id = @organisation_id;

-- name: CountAdministrators :one
SELECT count(*)
FROM binding.binding
WHERE organisation_id = @organisation_id AND role = 'administrator';

-- name: ListBindingsOfAccount :many
SELECT id, account_id, organisation_id, project_id, role, version
FROM binding.binding
WHERE account_id = @account_id AND organisation_id = @organisation_id;

-- The People list of one project. With include_inherited, the bindings on the organisation join it.
-- Each pattern must match the name or the address. Each entry of roles must equal the role.
-- name: ListBindings :many
SELECT b.id, b.account_id, a.name, a.email, b.role, b.organisation_id, b.project_id, b.version,
       (b.project_id IS NULL)::boolean AS inherited
FROM binding.binding AS b
JOIN account.account AS a ON a.id = b.account_id
WHERE b.organisation_id = @organisation_id
  AND (b.project_id = @project_id OR (@include_inherited::boolean AND b.project_id IS NULL))
  AND NOT EXISTS (
      SELECT 1 FROM unnest(@text_patterns::text[]) AS t
      WHERE NOT (lower(a.name) LIKE lower(t) OR lower(a.email) LIKE lower(t))
  )
  AND b.role::text = ALL (@roles::text[])
  AND (a.name, b.id) > (@after_name::text, @after_id::uuid)
ORDER BY a.name, b.id
LIMIT @n;

-- name: CountBindings :one
SELECT count(*)
FROM binding.binding AS b
JOIN account.account AS a ON a.id = b.account_id
WHERE b.organisation_id = @organisation_id
  AND (b.project_id = @project_id OR (@include_inherited::boolean AND b.project_id IS NULL))
  AND NOT EXISTS (
      SELECT 1 FROM unnest(@text_patterns::text[]) AS t
      WHERE NOT (lower(a.name) LIKE lower(t) OR lower(a.email) LIKE lower(t))
  )
  AND b.role::text = ALL (@roles::text[]);
