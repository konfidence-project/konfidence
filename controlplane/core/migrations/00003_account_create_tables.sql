-- +goose Up
CREATE SCHEMA account;

CREATE TYPE account.account_kind AS ENUM ('superadmin');
CREATE TYPE account.link_kind AS ENUM ('setup');

CREATE TABLE account.account (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    kind account.account_kind NOT NULL,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100),
    email text NOT NULL CHECK (char_length(email) BETWEEN 3 AND 254),
    user_handle bytea NOT NULL UNIQUE CHECK (octet_length(user_handle) = 32)
);

CREATE UNIQUE INDEX account_superadmin_email_key
    ON account.account (lower(email)) WHERE kind = 'superadmin';

CREATE TABLE account.passkey (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    account_id uuid NOT NULL REFERENCES account.account (id) ON DELETE RESTRICT,
    credential_id bytea NOT NULL UNIQUE CHECK (octet_length(credential_id) BETWEEN 1 AND 1023),
    public_key bytea NOT NULL,
    sign_count bigint NOT NULL CHECK (sign_count BETWEEN 0 AND 4294967295),
    aaguid bytea NOT NULL CHECK (octet_length(aaguid) = 16),
    transports text[] NOT NULL DEFAULT '{}',
    backup_eligible boolean NOT NULL,
    backup_state boolean NOT NULL
);

CREATE INDEX passkey_account_id_idx ON account.passkey (account_id);

CREATE TABLE account.link (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    kind account.link_kind NOT NULL,
    token_hash bytea NOT NULL UNIQUE CHECK (octet_length(token_hash) = 32),
    expires_at timestamptz NOT NULL,
    used_at timestamptz,
    ended_at timestamptz,
    CONSTRAINT link_used_is_ended CHECK (used_at IS NULL OR ended_at IS NOT NULL)
);

CREATE TABLE account.passkey_challenge (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    link_id uuid NOT NULL REFERENCES account.link (id) ON DELETE RESTRICT,
    user_handle bytea NOT NULL CHECK (octet_length(user_handle) = 32),
    ceremony bytea NOT NULL,
    name text NOT NULL,
    email text NOT NULL,
    expires_at timestamptz NOT NULL
);

CREATE INDEX passkey_challenge_link_id_idx ON account.passkey_challenge (link_id);

-- +goose Down
DROP SCHEMA account CASCADE;
