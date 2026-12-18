-- name: CreateLink :one
INSERT INTO account.link (kind, token_hash, expires_at, account_id, organisation_id, email, role, project_id, created_by)
VALUES (@kind, @token_hash, now() + @lifetime::interval, sqlc.narg(account_id), sqlc.narg(organisation_id), sqlc.narg(email),
        sqlc.narg(role), sqlc.narg(project_id), sqlc.narg(created_by))
RETURNING id, kind, account_id, organisation_id, email, role, project_id, created_by, expires_at;

-- name: FindLink :one
SELECT id, kind, account_id, organisation_id, email, role, project_id, created_by, expires_at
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

-- name: LockMember :one
SELECT id
FROM account.account
WHERE id = @id AND kind = 'member'
FOR UPDATE;

-- name: EndMemberResetLinks :exec
UPDATE account.link
SET ended_at = now(), updated_at = now(), version = version + 1
WHERE kind = 'member_reset' AND account_id = @account_id AND ended_at IS NULL;

-- An invite to another project of the same address stays live (account spec §7).
-- name: EndInvites :exec
UPDATE account.link
SET ended_at = now(), updated_at = now(), version = version + 1
WHERE kind = 'invite'
  AND organisation_id = @organisation_id
  AND lower(email) = lower(@email::text)
  AND project_id IS NOT DISTINCT FROM sqlc.narg(project_id)::uuid
  AND ended_at IS NULL;

-- name: FindInvite :one
SELECT l.id, l.organisation_id, coalesce(l.email, '')::text AS email, coalesce(l.role, '')::text AS role,
       l.project_id, coalesce(p.name, '')::text AS project_name,
       l.created_by, coalesce(i.name, '')::text AS inviter_name,
       l.expires_at, (l.expires_at <= now())::boolean AS expired
FROM account.link AS l
LEFT JOIN project.project AS p ON p.id = l.project_id
LEFT JOIN account.account AS i ON i.id = l.created_by
WHERE l.id = @id AND l.kind = 'invite' AND l.ended_at IS NULL;

-- Each term of email_patterns must match the address. Each entry of project_ids must equal the project.
-- name: ListInvites :many
SELECT l.id, l.organisation_id, coalesce(l.email, '')::text AS email, coalesce(l.role, '')::text AS role,
       l.project_id, coalesce(p.name, '')::text AS project_name,
       l.created_by, coalesce(i.name, '')::text AS inviter_name,
       l.expires_at, (l.expires_at <= now())::boolean AS expired
FROM account.link AS l
LEFT JOIN project.project AS p ON p.id = l.project_id
LEFT JOIN account.account AS i ON i.id = l.created_by
WHERE l.kind = 'invite'
  AND l.ended_at IS NULL
  AND l.organisation_id = @organisation_id
  AND lower(l.email) LIKE ALL (SELECT lower(t) FROM unnest(@email_patterns::text[]) AS t)
  AND l.project_id = ALL (@project_ids::uuid[])
  AND (lower(l.email), l.id) > (lower(@after_email::text), @after_id::uuid)
ORDER BY lower(l.email), l.id
LIMIT @n;

-- name: CountInvites :one
SELECT count(*)
FROM account.link AS l
WHERE l.kind = 'invite'
  AND l.ended_at IS NULL
  AND l.organisation_id = @organisation_id
  AND lower(l.email) LIKE ALL (SELECT lower(t) FROM unnest(@email_patterns::text[]) AS t)
  AND l.project_id = ALL (@project_ids::uuid[]);

-- name: EndInvite :execrows
UPDATE account.link
SET ended_at = now(), updated_at = now(), version = version + 1
WHERE id = @id AND kind = 'invite' AND ended_at IS NULL;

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

-- name: AccountExists :one
SELECT EXISTS (SELECT 1 FROM account.account);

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
       a.id AS account_id, a.kind, a.name, a.email, a.user_handle, a.created_at
FROM account.passkey AS p
JOIN account.account AS a ON a.id = p.account_id
WHERE p.credential_id = @credential_id;

-- name: UsePasskey :execrows
UPDATE account.passkey
SET sign_count = @sign_count, backup_state = @backup_state, updated_at = now(), version = version + 1
WHERE credential_id = @credential_id;

-- A login is a second factor, so the session starts in sudo mode (account spec §8b).
-- name: CreateSession :one
INSERT INTO account.session (account_id, value_hash, expires_at, sudo_until, user_agent, ip_address)
VALUES (@account_id, @value_hash, now() + interval '12 hours', now() + @sudo_length::interval, @user_agent, sqlc.narg(ip_address))
RETURNING id, expires_at, sudo_until, user_agent, ip_address, created_at, last_active_at;

-- name: SetLastLogin :exec
UPDATE account.account
SET last_login_at = now(), updated_at = now(), version = version + 1
WHERE id = @id AND kind = 'member';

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
SELECT s.id, s.expires_at, (CASE WHEN s.sudo_until > now() THEN s.sudo_until END)::timestamptz AS sudo_until, s.user_agent, s.ip_address, s.created_at AS login_at, s.last_active_at,
       a.id AS account_id, a.kind, a.name, a.email, a.user_handle, a.created_at
FROM account.session AS s
JOIN account.account AS a ON a.id = s.account_id
WHERE s.value_hash = @value_hash AND s.expires_at > now();

-- name: FindSessionByID :one
SELECT s.id, s.expires_at, (CASE WHEN s.sudo_until > now() THEN s.sudo_until END)::timestamptz AS sudo_until, s.user_agent, s.ip_address, s.created_at AS login_at, s.last_active_at,
       a.id AS account_id, a.kind, a.name, a.email, a.user_handle, a.created_at
FROM account.session AS s
JOIN account.account AS a ON a.id = s.account_id
WHERE s.id = @id AND s.expires_at > now();

-- name: DeleteAccountSessions :execrows
DELETE FROM account.session WHERE account_id = @account_id;

-- A session in use writes at most once a minute (D-753, D-795).
-- name: TouchSession :exec
UPDATE account.session
SET last_active_at = now(), updated_at = now(), version = version + 1
WHERE id = @id AND last_active_at < now() - interval '1 minute';

-- Every entry into sudo mode draws a new session value, so the old cookie stops working at the commit.
-- name: RenewSudo :one
WITH s AS (
    UPDATE account.session AS u
    SET value_hash = @value_hash, sudo_until = now() + @length::interval, updated_at = now(), version = u.version + 1
    WHERE u.id = @id AND u.expires_at > now()
    RETURNING u.id, u.expires_at, u.sudo_until, u.user_agent, u.ip_address, u.created_at, u.last_active_at, u.account_id
)
SELECT s.id, s.expires_at, (CASE WHEN s.sudo_until > now() THEN s.sudo_until END)::timestamptz AS sudo_until, s.user_agent, s.ip_address, s.created_at AS login_at, s.last_active_at,
       a.id AS account_id, a.kind, a.name, a.email, a.user_handle, a.created_at
FROM s
JOIN account.account AS a ON a.id = s.account_id;

-- name: EndSudo :exec
UPDATE account.session
SET sudo_until = NULL, updated_at = now(), version = version + 1
WHERE id = @id;

-- name: ListSessions :many
SELECT s.id, s.expires_at, (CASE WHEN s.sudo_until > now() THEN s.sudo_until END)::timestamptz AS sudo_until, s.user_agent, s.ip_address, s.created_at AS login_at, s.last_active_at,
       a.id AS account_id, a.kind, a.name, a.email, a.user_handle, a.created_at
FROM account.session AS s
JOIN account.account AS a ON a.id = s.account_id
WHERE s.account_id = @account_id AND s.expires_at > now()
ORDER BY s.last_active_at DESC, s.id;

-- name: FindMember :one
SELECT id, name, email, user_handle, created_at
FROM account.account
WHERE id = @id AND kind = 'member';

-- name: FindMemberByEmail :one
SELECT id, name, email, user_handle, created_at
FROM account.account
WHERE kind = 'member' AND lower(email) = lower(@email::text);

-- name: CreateMemberAccount :exec
INSERT INTO account.account (id, kind, name, email, user_handle)
VALUES (@id, 'member', @name, @email, @user_handle);

-- A superadmin matches no row, so the caller sees zero rows. An existing
-- membership also gives zero rows and writes nothing, so MemberExists tells the two apart.
-- name: CreateMembership :execrows
INSERT INTO account.membership (account_id, organisation_id)
SELECT a.id, @organisation_id
FROM account.account AS a
WHERE a.id = @account_id AND a.kind = 'member'
ON CONFLICT (account_id, organisation_id) DO NOTHING;

-- name: DeleteMembership :execrows
DELETE FROM account.membership
WHERE account_id = @account_id AND organisation_id = @organisation_id;

-- name: CountMemberships :one
SELECT count(*) FROM account.membership WHERE account_id = @account_id;

-- The organisation role is the binding without a project. ProjectCount counts the distinct projects of the bindings of the member.
-- name: FindMembership :one
SELECT a.id, a.name, a.email, a.last_login_at,
       coalesce((
           SELECT b.role::text FROM binding.binding AS b
           WHERE b.account_id = a.id AND b.organisation_id = m.organisation_id AND b.project_id IS NULL
       ), '')::text AS organisation_role,
       (
           SELECT count(DISTINCT b.project_id) FROM binding.binding AS b
           WHERE b.account_id = a.id AND b.organisation_id = m.organisation_id AND b.project_id IS NOT NULL
       )::int AS project_count
FROM account.membership AS m
JOIN account.account AS a ON a.id = m.account_id
WHERE m.account_id = @account_id AND m.organisation_id = @organisation_id;

-- Each pattern must match the name or the address. A role of "none" matches a member without an organisation role.
-- name: ListMembers :many
SELECT a.id, a.name, a.email, a.last_login_at,
       coalesce(ob.role::text, '')::text AS organisation_role,
       (
           SELECT count(DISTINCT b.project_id) FROM binding.binding AS b
           WHERE b.account_id = a.id AND b.organisation_id = m.organisation_id AND b.project_id IS NOT NULL
       )::int AS project_count
FROM account.membership AS m
JOIN account.account AS a ON a.id = m.account_id
LEFT JOIN binding.binding AS ob
    ON ob.account_id = a.id AND ob.organisation_id = m.organisation_id AND ob.project_id IS NULL
WHERE m.organisation_id = @organisation_id
  AND NOT EXISTS (
      SELECT 1 FROM unnest(@text_patterns::text[]) AS t
      WHERE NOT (lower(a.name) LIKE lower(t) OR lower(a.email) LIKE lower(t))
  )
  AND coalesce(ob.role::text, 'none') = ALL (@roles::text[])
  AND (a.name, a.id) > (@after_name::text, @after_id::uuid)
ORDER BY a.name, a.id
LIMIT @n;

-- name: CountMembers :one
SELECT count(*)
FROM account.membership AS m
JOIN account.account AS a ON a.id = m.account_id
LEFT JOIN binding.binding AS ob
    ON ob.account_id = a.id AND ob.organisation_id = m.organisation_id AND ob.project_id IS NULL
WHERE m.organisation_id = @organisation_id
  AND NOT EXISTS (
      SELECT 1 FROM unnest(@text_patterns::text[]) AS t
      WHERE NOT (lower(a.name) LIKE lower(t) OR lower(a.email) LIKE lower(t))
  )
  AND coalesce(ob.role::text, 'none') = ALL (@roles::text[]);

-- name: MemberExists :one
SELECT EXISTS (SELECT 1 FROM account.account WHERE id = @id AND kind = 'member');

-- name: CreatePassword :exec
INSERT INTO account.password (account_id, password_hash)
VALUES (@account_id, @password_hash);

-- name: CreateAuthenticator :exec
INSERT INTO account.authenticator (account_id, secret, key_id, last_step)
VALUES (@account_id, @secret, @key_id, @last_step);

-- name: CreateRecoveryCodes :exec
INSERT INTO account.recovery_code (account_id, code_hash, key_id)
SELECT @account_id::uuid, (@code_hashes::bytea[])[i], (@key_ids::text[])[i]
FROM generate_series(1, cardinality(@code_hashes::bytea[])) AS i;

-- name: DeletePassword :exec
DELETE FROM account.password WHERE account_id = @account_id;

-- name: DeletePasskeys :exec
DELETE FROM account.passkey WHERE account_id = @account_id;

-- name: DeleteAuthenticator :exec
DELETE FROM account.authenticator WHERE account_id = @account_id;

-- name: DeleteRecoveryCodes :exec
DELETE FROM account.recovery_code WHERE account_id = @account_id;

-- name: DeletePasswordLogins :exec
DELETE FROM account.password_login WHERE account_id = @account_id;

-- name: CreatePasswordSetup :one
INSERT INTO account.password_setup (link_id, account_id, name, password_hash, secret, key_id, expires_at)
VALUES (@link_id, @account_id, @name, @password_hash, @secret, @key_id, now() + interval '1 hour')
ON CONFLICT (link_id) DO UPDATE SET
    id = uuidv7(),
    created_at = now(),
    updated_at = now(),
    account_id = EXCLUDED.account_id,
    name = EXCLUDED.name,
    password_hash = EXCLUDED.password_hash,
    secret = EXCLUDED.secret,
    key_id = EXCLUDED.key_id,
    expires_at = EXCLUDED.expires_at
RETURNING id;

-- name: DeleteExpiredPasswordSetups :exec
DELETE FROM account.password_setup
WHERE id IN (
    SELECT s.id
    FROM account.password_setup AS s
    WHERE s.expires_at <= now()
    ORDER BY s.expires_at
    LIMIT 100
    FOR UPDATE SKIP LOCKED
);

-- name: FindPasswordSetup :one
SELECT id, link_id, account_id, name, password_hash, secret, key_id
FROM account.password_setup
WHERE link_id = @link_id AND expires_at > now();

-- name: DeletePasswordSetup :exec
DELETE FROM account.password_setup WHERE link_id = @link_id;

-- now is NULL in production, so the database clock stays the only clock across replicas; tests pass a fixed time.
-- The row of an address without attempts is created here, so the next call has a row to lock.
-- An expired row counts as no row. A row that waits changes nothing and returns no row.
-- name: AddAttempt :one
INSERT INTO account.login_attempt (address_hash, attempts, last_attempt_id, wait_until, expires_at)
VALUES (@address_hash, 1, @attempt_id, coalesce(sqlc.narg(now)::timestamptz, now()), coalesce(sqlc.narg(now)::timestamptz, now()) + interval '24 hours')
ON CONFLICT (address_hash) DO UPDATE SET
    attempts = CASE WHEN login_attempt.expires_at <= coalesce(sqlc.narg(now)::timestamptz, now()) THEN 1 ELSE login_attempt.attempts + 1 END,
    last_attempt_id = EXCLUDED.last_attempt_id,
    wait_until = coalesce(sqlc.narg(now)::timestamptz, now()) + CASE
        WHEN (CASE WHEN login_attempt.expires_at <= coalesce(sqlc.narg(now)::timestamptz, now()) THEN 1 ELSE login_attempt.attempts + 1 END) < 5
            THEN interval '0'
        ELSE make_interval(secs => least(
            300,
            power(2, least(
                (CASE WHEN login_attempt.expires_at <= coalesce(sqlc.narg(now)::timestamptz, now()) THEN 1 ELSE login_attempt.attempts + 1 END) - 5,
                20
            ))
        ))
    END,
    expires_at = coalesce(sqlc.narg(now)::timestamptz, now()) + interval '24 hours',
    updated_at = coalesce(sqlc.narg(now)::timestamptz, now()),
    version = login_attempt.version + 1
WHERE login_attempt.expires_at <= coalesce(sqlc.narg(now)::timestamptz, now()) OR login_attempt.wait_until <= coalesce(sqlc.narg(now)::timestamptz, now())
RETURNING last_attempt_id, attempts;

-- name: FindAttemptWait :one
SELECT EXTRACT(EPOCH FROM wait_until - coalesce(sqlc.narg(now)::timestamptz, now()))::float8 AS remaining
FROM account.login_attempt
WHERE address_hash = @address_hash AND expires_at > coalesce(sqlc.narg(now)::timestamptz, now());

-- name: DeleteExpiredAttempts :exec
DELETE FROM account.login_attempt
WHERE id IN (
    SELECT t.id
    FROM account.login_attempt AS t
    WHERE t.expires_at <= coalesce(sqlc.narg(now)::timestamptz, now())
    ORDER BY t.expires_at
    LIMIT 100
    FOR UPDATE SKIP LOCKED
);

-- name: TakeBackAttempt :exec
UPDATE account.login_attempt
SET attempts = greatest(attempts - 1, 0),
    wait_until = CASE WHEN last_attempt_id = @attempt_id THEN coalesce(sqlc.narg(now)::timestamptz, now()) ELSE wait_until END,
    updated_at = coalesce(sqlc.narg(now)::timestamptz, now()),
    version = version + 1
WHERE address_hash = @address_hash;

-- name: ResetAttempts :exec
DELETE FROM account.login_attempt WHERE address_hash = @address_hash;

-- name: FindPasswordHash :one
SELECT a.id, p.password_hash, p.id AS password_id, p.version AS password_version
FROM account.account AS a
JOIN account.password AS p ON p.account_id = a.id
WHERE a.kind = 'member' AND lower(a.email) = lower(@email::text);

-- A share lock keeps a reset from changing the row until the transaction of the login ends (D-744).
-- name: LockPassword :one
SELECT p.id
FROM account.password AS p
JOIN account.account AS a ON a.id = p.account_id
WHERE a.kind = 'member' AND lower(a.email) = lower(@email::text) AND a.id = @account_id
  AND p.id = @password_id AND p.version = @password_version
FOR SHARE OF p;

-- name: CreatePasswordLogin :one
INSERT INTO account.password_login (account_id, address_hash, expires_at)
VALUES (@account_id, @address_hash, now() + interval '5 minutes')
RETURNING id;

-- name: DeleteExpiredPasswordLogins :exec
DELETE FROM account.password_login
WHERE id IN (
    SELECT l.id
    FROM account.password_login AS l
    WHERE l.expires_at <= now()
    ORDER BY l.expires_at
    LIMIT 100
    FOR UPDATE SKIP LOCKED
);

-- name: FindPasswordLogin :one
SELECT l.id, l.address_hash, l.new_secret, l.new_key_id,
       a.id AS account_id, a.kind, a.name, a.email, a.user_handle, a.created_at,
       u.secret, u.key_id, u.id AS authenticator_id, u.version AS authenticator_version
FROM account.password_login AS l
JOIN account.account AS a ON a.id = l.account_id
JOIN account.authenticator AS u ON u.account_id = l.account_id
WHERE l.id = @id AND l.expires_at > now();

-- A delete before every other write, so of two calls with one login exactly one gets the row.
-- name: TakePasswordLoginWithCode :one
DELETE FROM account.password_login
WHERE id = @id AND expires_at > now() AND new_secret IS NULL
RETURNING account_id, address_hash;

-- name: TakePasswordLoginWithNewSecret :one
DELETE FROM account.password_login
WHERE id = @id AND expires_at > now() AND new_secret IS NOT NULL
RETURNING account_id, address_hash, new_secret, new_key_id;

-- name: AdvanceAuthenticatorStep :execrows
UPDATE account.authenticator
SET last_step = @step, updated_at = now(), version = version + 1
WHERE account_id = @account_id AND id = @authenticator_id AND version = @authenticator_version AND last_step < @step;

-- name: ReplaceAuthenticator :execrows
UPDATE account.authenticator
SET secret = @secret, key_id = @key_id, last_step = @step, updated_at = now(), version = version + 1
WHERE account_id = @account_id AND last_step < @step;

-- name: DeleteRecoveryCode :execrows
DELETE FROM account.recovery_code
WHERE account_id = @account_id AND code_hash = @code_hash;

-- name: StoreNewSecret :execrows
UPDATE account.password_login
SET new_secret = @new_secret, new_key_id = @new_key_id, expires_at = now() + interval '1 hour',
    updated_at = now(), version = version + 1
WHERE id = @id AND expires_at > now() AND new_secret IS NULL;

-- name: ListPasskeyIDs :many
SELECT credential_id FROM account.passkey
WHERE account_id = @account_id
ORDER BY created_at, id;

-- name: FindAuthenticator :one
SELECT id, version, secret, key_id, last_step FROM account.authenticator
WHERE account_id = @account_id;
