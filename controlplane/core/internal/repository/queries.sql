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
