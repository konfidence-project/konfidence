-- name: CreateLink :one
INSERT INTO account.link (kind, token_hash, expires_at)
VALUES (@kind, @token_hash, now() + interval '24 hours')
RETURNING id, kind, expires_at;

-- name: FindLink :one
SELECT id, kind, expires_at
FROM account.link
WHERE token_hash = @token_hash
  AND kind = @kind
  AND ended_at IS NULL
  AND expires_at > now();

-- name: EndUsedLink :exec
UPDATE account.link
SET used_at = now(), ended_at = now(), updated_at = now(), version = version + 1
WHERE id = @id AND kind = @kind;

-- name: EndOtherLinks :exec
UPDATE account.link
SET ended_at = now(), updated_at = now(), version = version + 1
WHERE kind = @kind AND ended_at IS NULL AND id <> @used;

-- name: CreateChallenge :one
INSERT INTO account.passkey_challenge (link_id, user_handle, ceremony, name, email, expires_at)
VALUES (@link_id, @user_handle, @ceremony, @name, @email, now() + interval '5 minutes')
ON CONFLICT (link_id) DO UPDATE SET
    id = uuidv7(),
    created_at = now(),
    updated_at = now(),
    user_handle = EXCLUDED.user_handle,
    ceremony = EXCLUDED.ceremony,
    name = EXCLUDED.name,
    email = EXCLUDED.email,
    expires_at = EXCLUDED.expires_at
RETURNING id, link_id, user_handle, ceremony, name, email, expires_at;

-- name: FindChallenge :one
SELECT id, link_id, user_handle, ceremony, name, email, expires_at
FROM account.passkey_challenge
WHERE link_id = @link_id AND expires_at > now();

-- name: DeleteChallenges :exec
DELETE FROM account.passkey_challenge
WHERE link_id IN (SELECT id FROM account.link WHERE kind = @kind);

-- name: LockSetup :exec
SELECT pg_advisory_xact_lock(hashtextextended('konfidence.account.setup', 0));

-- name: SuperadminExists :one
SELECT EXISTS (SELECT 1 FROM account.account WHERE kind = 'superadmin');

-- name: CreateAccount :one
INSERT INTO account.account (kind, name, email, user_handle)
VALUES (@kind, @name, @email, @user_handle)
RETURNING id;

-- name: CreatePasskey :exec
INSERT INTO account.passkey (account_id, credential_id, public_key, sign_count, aaguid, transports, backup_eligible, backup_state)
VALUES (@account_id, @credential_id, @public_key, @sign_count, @aaguid, @transports, @backup_eligible, @backup_state);
