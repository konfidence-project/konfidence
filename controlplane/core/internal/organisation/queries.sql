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

-- name: ListOrganisationsOfMember :many
SELECT o.id, o.name, o.slug, o.created_at
FROM organisation.organisation AS o
JOIN account.membership AS m ON m.organisation_id = o.id
WHERE m.account_id = @account_id
ORDER BY o.name, o.id;

-- name: ListActiveAdministrators :many
SELECT b.organisation_id, b.account_id, a.email
FROM binding.binding AS b
JOIN account.account AS a ON a.id = b.account_id
WHERE b.role = 'administrator'
  AND b.organisation_id = ANY(@organisation_ids::uuid[])
ORDER BY b.organisation_id, a.email, a.id;
