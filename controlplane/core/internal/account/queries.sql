-- name: CreateLink :one
INSERT INTO account.link (kind, token_hash, expires_at, account_id, organisation_id, email)
VALUES (@kind, @token_hash, now() + @lifetime::interval, sqlc.narg(account_id), sqlc.narg(organisation_id), sqlc.narg(email))
RETURNING id, kind, account_id, expires_at;

-- name: FindLink :one
SELECT id, kind, account_id, expires_at
FROM account.link
WHERE token_hash = @token_hash
  AND kind = @kind
  AND ended_at IS NULL
  AND expires_at > now();

-- name: FindLinkKind :one
SELECT kind
FROM account.link
WHERE token_hash = @token_hash;

-- name: EndUsedLink :exec
UPDATE account.link
SET used_at = now(), ended_at = now(), updated_at = now(), version = version + 1
WHERE id = @id AND kind = @kind;

-- name: EndOtherLinks :exec
UPDATE account.link
SET ended_at = now(), updated_at = now(), version = version + 1
WHERE kind = @kind AND ended_at IS NULL AND id <> @used;

-- name: UseLink :execrows
UPDATE account.link
SET used_at = now(), ended_at = now(), updated_at = now(), version = version + 1
WHERE id = @id AND ended_at IS NULL AND expires_at > now();

-- name: LockAccount :one
SELECT id
FROM account.account
WHERE id = @id AND kind = 'superadmin'
FOR UPDATE;

-- name: EndResetLinks :exec
UPDATE account.link
SET ended_at = now(), updated_at = now(), version = version + 1
WHERE kind = 'reset' AND account_id = @account_id AND ended_at IS NULL;

-- name: EndInvites :exec
UPDATE account.link
SET ended_at = now(), updated_at = now(), version = version + 1
WHERE kind = 'invite'
  AND organisation_id = @organisation_id
  AND lower(email) = lower(@email::text)
  AND ended_at IS NULL;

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

-- name: DeleteChallenge :exec
DELETE FROM account.passkey_challenge
WHERE link_id = @link_id;

-- name: CreateLoginChallenge :one
INSERT INTO account.login_challenge (ceremony, expires_at)
VALUES (@ceremony, now() + interval '5 minutes')
RETURNING id;

-- name: DeleteExpiredLoginChallenges :exec
DELETE FROM account.login_challenge
WHERE id IN (
    SELECT c.id
    FROM account.login_challenge AS c
    WHERE c.expires_at <= now()
    ORDER BY c.expires_at
    LIMIT 100
    FOR UPDATE SKIP LOCKED
);

-- name: TakeLoginChallenge :one
DELETE FROM account.login_challenge
WHERE id = @id AND expires_at > now()
RETURNING ceremony;

-- name: LockSetup :exec
SELECT pg_advisory_xact_lock(hashtextextended('konfidence.account.setup', 0));

-- name: SuperadminExists :one
SELECT EXISTS (SELECT 1 FROM account.account WHERE kind = 'superadmin');

-- name: CreateAccount :one
INSERT INTO account.account (kind, name, email, user_handle)
VALUES (@kind, @name, @email, @user_handle)
RETURNING id;

-- name: EmailTaken :one
SELECT EXISTS (
    SELECT 1 FROM account.account
    WHERE kind = 'superadmin' AND lower(email) = lower(@email::text)
);

-- name: FindSuperadmin :one
SELECT id, name, email, user_handle, created_at
FROM account.account
WHERE id = @id AND kind = 'superadmin';

-- name: FindSuperadminByEmail :one
SELECT id, name, email, user_handle, created_at
FROM account.account
WHERE kind = 'superadmin' AND lower(email) = lower(@email::text);

-- name: ListSuperadmins :many
SELECT id, name, email, user_handle, created_at
FROM account.account
WHERE kind = 'superadmin' AND id > @after
ORDER BY id
LIMIT @n;

-- name: CountSuperadmins :one
SELECT count(*) FROM account.account WHERE kind = 'superadmin';

-- name: CreatePasskey :exec
INSERT INTO account.passkey (account_id, credential_id, public_key, sign_count, aaguid, transports, backup_eligible, backup_state)
VALUES (@account_id, @credential_id, @public_key, @sign_count, @aaguid, @transports, @backup_eligible, @backup_state);

-- name: FindPasskey :one
SELECT p.credential_id, p.public_key, p.sign_count, p.aaguid, p.transports, p.backup_eligible, p.backup_state,
       a.id AS account_id, a.name, a.email, a.user_handle, a.created_at
FROM account.passkey AS p
JOIN account.account AS a ON a.id = p.account_id
WHERE p.credential_id = @credential_id AND a.kind = 'superadmin';

-- name: UsePasskey :execrows
UPDATE account.passkey
SET sign_count = @sign_count, backup_state = @backup_state, updated_at = now(), version = version + 1
WHERE credential_id = @credential_id;

-- name: CreateSession :one
INSERT INTO account.session (account_id, value_hash, expires_at)
VALUES (@account_id, @value_hash, now() + interval '12 hours')
RETURNING id, expires_at;

-- name: DeleteSession :exec
DELETE FROM account.session WHERE id = @id;

-- name: DeleteExpiredSessions :exec
DELETE FROM account.session
WHERE id IN (
    SELECT s.id
    FROM account.session AS s
    WHERE s.expires_at <= now()
    ORDER BY s.expires_at
    LIMIT 100
    FOR UPDATE SKIP LOCKED
);

-- name: FindSession :one
SELECT s.id, s.expires_at, a.id AS account_id, a.name, a.email, a.user_handle, a.created_at
FROM account.session AS s
JOIN account.account AS a ON a.id = s.account_id
WHERE s.value_hash = @value_hash AND s.expires_at > now() AND a.kind = 'superadmin';

-- name: FindSessionByID :one
SELECT s.id, s.expires_at, a.id AS account_id, a.name, a.email, a.user_handle, a.created_at
FROM account.session AS s
JOIN account.account AS a ON a.id = s.account_id
WHERE s.id = @id AND s.expires_at > now() AND a.kind = 'superadmin';
