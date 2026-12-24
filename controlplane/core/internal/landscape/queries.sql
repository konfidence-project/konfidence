-- A new landscape waits for its bridge: the state is PENDING and no key is set (D-914).
-- name: CreateLandscape :one
INSERT INTO landscape.landscape (organisation_id, name, connection_mode, labels, enrolment_state)
VALUES (@organisation_id, @name, @connection_mode, @labels, 'PENDING')
RETURNING id, organisation_id, name, connection_mode, deploy_mode, labels, enrolment_state, key_fingerprint, key_confirmed_at, approved_at, created_at, version;

-- A landscape of another organisation matches no row.
-- name: FindLandscape :one
SELECT id, organisation_id, name, connection_mode, deploy_mode, labels, enrolment_state, key_fingerprint, key_confirmed_at, approved_at, created_at, version
FROM landscape.landscape
WHERE organisation_id = @organisation_id AND id = @id;

-- Serialise confirmation and approval with code reissuance and initial binding.
-- name: LockLandscapeEnrolment :one
SELECT enrolment_state, key_fingerprint, key_confirmed_at, approved_at
FROM landscape.landscape
WHERE organisation_id = @organisation_id AND id = @id
FOR UPDATE;

-- name: OrganisationOfLandscape :one
SELECT organisation_id
FROM landscape.landscape
WHERE id = @id;

-- name: ListLandscapes :many
SELECT id, organisation_id, name, connection_mode, deploy_mode, labels, enrolment_state, key_fingerprint, key_confirmed_at, approved_at, created_at, version
FROM landscape.landscape
WHERE organisation_id = @organisation_id
  AND (name, id) > (@after_name::text, @after_id::uuid)
ORDER BY name, id
LIMIT @n;

-- name: CountLandscapes :one
SELECT count(*)
FROM landscape.landscape
WHERE organisation_id = @organisation_id;

-- One atomic update serialises concurrent issuances. No code is ever read from the table.
-- name: IssueEnrolmentCode :one
UPDATE landscape.landscape
SET enrolment_code_hash = @code_hash,
    enrolment_code_expires_at = @expires_at,
    bridge_key = NULL,
    key_fingerprint = NULL,
    key_confirmed_at = NULL,
    updated_at = now(),
    version = version + 1
WHERE organisation_id = @organisation_id AND id = @id
  AND enrolment_state = 'PENDING' AND connection_mode = 'ONLINE'
RETURNING id;

-- Lock the landscape so reissuance and concurrent first-use calls cannot
-- replace or bind a code between the check and the write.
-- name: FindEnrolmentByCode :one
SELECT id, organisation_id, connection_mode, enrolment_state, bridge_key, enrolment_code_expires_at
FROM landscape.landscape
WHERE enrolment_code_hash = @code_hash
FOR UPDATE;

-- The caller holds the row lock from FindEnrolmentByCode.
-- name: BindBridgeKey :exec
UPDATE landscape.landscape
SET bridge_key = @bridge_key,
    key_fingerprint = @fingerprint,
    updated_at = now(),
    version = version + 1
WHERE id = @id AND enrolment_code_hash = @code_hash AND bridge_key IS NULL
  AND enrolment_state = 'PENDING';

-- A fingerprint can confirm only the key currently bound to this landscape.
-- An Administrator's confirmation also approves it. A prior approval remains.
-- name: ConfirmLandscapeKey :one
UPDATE landscape.landscape
SET key_confirmed_at = now(),
    approved_at = CASE WHEN @administrator::boolean THEN coalesce(approved_at, now()) ELSE approved_at END,
    enrolment_state = CASE WHEN @administrator::boolean OR approved_at IS NOT NULL THEN 'ENROLLED'::landscape.enrolment_state
                           ELSE enrolment_state END,
    updated_at = now(),
    version = version + 1
WHERE organisation_id = @organisation_id AND id = @id
  AND enrolment_state = 'PENDING' AND key_fingerprint = @fingerprint
RETURNING id;

-- Approval can precede both the key and its confirmation.
-- name: ApproveLandscape :one
UPDATE landscape.landscape
SET approved_at = coalesce(approved_at, now()),
    enrolment_state = CASE WHEN key_confirmed_at IS NOT NULL THEN 'ENROLLED'::landscape.enrolment_state
                           ELSE enrolment_state END,
    updated_at = now(),
    version = version + 1
WHERE organisation_id = @organisation_id AND id = @id AND enrolment_state = 'PENDING'
RETURNING id;

-- SetLabels replaces every label (Q-556). No row means the version is stale, or the landscape is gone.
-- name: SetLandscapeLabels :one
UPDATE landscape.landscape
SET labels = @labels,
    updated_at = now(),
    version = version + 1
WHERE organisation_id = @organisation_id AND id = @id AND version = @version
RETURNING id, organisation_id, name, connection_mode, deploy_mode, labels, enrolment_state, key_fingerprint, key_confirmed_at, approved_at, created_at, version;

-- name: CreateLandscapeGroup :one
INSERT INTO landscape.landscape_group (organisation_id, name, selector)
VALUES (@organisation_id, @name, @selector)
RETURNING id, organisation_id, name, selector, created_at, version;

-- name: FindLandscapeGroup :one
SELECT id, organisation_id, name, selector, created_at, version
FROM landscape.landscape_group
WHERE organisation_id = @organisation_id AND id = @id;

-- A field outside the mask stays NULL in the arguments and keeps its value.
-- No row means the version is stale, or the group is gone.
-- name: UpdateLandscapeGroup :one
UPDATE landscape.landscape_group
SET name = coalesce(sqlc.narg(name)::text, name),
    selector = coalesce(sqlc.narg(selector)::jsonb, selector),
    updated_at = now(),
    version = version + 1
WHERE organisation_id = @organisation_id AND id = @id AND version = @version
RETURNING id, organisation_id, name, selector, created_at, version;

-- The count follows the labels at read time (landscape spec §4).
-- name: ListLandscapeGroups :many
SELECT g.id, g.organisation_id, g.name, g.selector, g.created_at, g.version,
       (SELECT count(*)
        FROM landscape.landscape AS l
        WHERE l.organisation_id = g.organisation_id
          AND l.enrolment_state = 'ENROLLED'
          AND l.labels @> g.selector)::bigint AS enrolled_member_count
FROM landscape.landscape_group AS g
WHERE g.organisation_id = @organisation_id
  AND (g.name, g.id) > (@after_name::text, @after_id::uuid)
ORDER BY g.name, g.id
LIMIT @n;

-- name: CountLandscapeGroups :one
SELECT count(*)
FROM landscape.landscape_group
WHERE organisation_id = @organisation_id;

-- The enrolled landscapes of the organisation of the group that carry every pair of its selector.
-- name: ListGroupMembers :many
SELECT l.id
FROM landscape.landscape_group AS g
JOIN landscape.landscape AS l ON l.organisation_id = g.organisation_id
WHERE g.id = @group_id
  AND l.enrolment_state = 'ENROLLED'
  AND l.labels @> g.selector
ORDER BY l.id;

-- The group IDs of the list that exist in the organisation. The caller compares the count.
-- name: CountGroupsInOrganisation :one
SELECT count(*)
FROM landscape.landscape_group
WHERE organisation_id = @organisation_id AND id = ANY (@ids::uuid[]);

-- name: CountLandscapesInOrganisation :one
SELECT count(*)
FROM landscape.landscape
WHERE organisation_id = @organisation_id AND id = ANY (@ids::uuid[]);
