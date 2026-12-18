-- name: ListKeys :many
SELECT id, key_id, purpose, organisation_id, algorithm, kek_id, wrapped_key, public_key, created_at, updated_at
FROM keyring.key
ORDER BY created_at, id;

-- name: GetKeyByScope :one
SELECT id, key_id, purpose, organisation_id, algorithm, kek_id, wrapped_key, public_key, created_at, updated_at
FROM keyring.key
WHERE purpose = @purpose AND organisation_id IS NOT DISTINCT FROM sqlc.narg('organisation_id')::uuid;

-- name: GetKeyByKeyID :one
SELECT id, key_id, purpose, organisation_id, algorithm, kek_id, wrapped_key, public_key, created_at, updated_at
FROM keyring.key
WHERE key_id = @key_id;

-- name: ListPublicKeys :many
SELECT key_id, purpose, algorithm, public_key
FROM keyring.key
WHERE organisation_id IS NOT DISTINCT FROM sqlc.narg('organisation_id')::uuid
  AND public_key IS NOT NULL
ORDER BY created_at, id;

-- name: InsertKey :execrows
INSERT INTO keyring.key (key_id, purpose, organisation_id, algorithm, kek_id, wrapped_key, public_key)
VALUES (@key_id, @purpose, sqlc.narg('organisation_id')::uuid, @algorithm, @kek_id, @wrapped_key, @public_key)
ON CONFLICT DO NOTHING;
