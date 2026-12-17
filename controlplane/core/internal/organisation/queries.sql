-- name: CreateOrganisation :one
INSERT INTO organisation.organisation (name, slug)
VALUES (@name, @slug)
RETURNING id, name, slug, created_at;

-- name: OrganisationExists :one
SELECT EXISTS (SELECT 1 FROM organisation.organisation WHERE id = @id);

-- name: LockOrganisation :one
SELECT id
FROM organisation.organisation
WHERE id = @id
FOR UPDATE;

-- name: FindOrganisation :one
SELECT id, name, slug, created_at
FROM organisation.organisation
WHERE id = @id;

-- name: FindOrganisationBySlug :one
SELECT id, name, slug, created_at
FROM organisation.organisation
WHERE slug = @slug;

-- name: ListOrganisations :many
SELECT id, name, slug, created_at
FROM organisation.organisation
WHERE id > @after
ORDER BY id
LIMIT @n;

-- name: CountOrganisations :one
SELECT count(*) FROM organisation.organisation;

-- name: ListInvites :many
SELECT l.organisation_id, l.email, l.expires_at, (l.expires_at <= now())::boolean AS expired
FROM account.link AS l
WHERE l.kind = 'invite'
  AND l.ended_at IS NULL
  AND l.organisation_id = ANY(@organisation_ids::uuid[]);

-- name: FindCurrentInvite :one
SELECT l.email, l.expires_at
FROM account.link AS l
WHERE l.kind = 'invite'
  AND l.ended_at IS NULL
  AND l.organisation_id = @organisation_id;
