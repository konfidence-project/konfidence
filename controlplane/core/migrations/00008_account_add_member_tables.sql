-- +goose Up
CREATE UNIQUE INDEX account_member_email_key
    ON account.account (lower(email)) WHERE kind = 'member';

ALTER TABLE account.link
    DROP CONSTRAINT link_kind_columns,
    ADD CONSTRAINT link_kind_columns CHECK (
        (kind IN ('reset', 'member_reset')) = (account_id IS NOT NULL)
        AND (kind = 'invite') = (organisation_id IS NOT NULL)
        AND (kind = 'invite') = (email IS NOT NULL)
    );

CREATE TABLE account.membership (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    account_id uuid NOT NULL REFERENCES account.account (id) ON DELETE RESTRICT,
    organisation_id uuid NOT NULL REFERENCES organisation.organisation (id) ON DELETE RESTRICT,
    UNIQUE (account_id, organisation_id)
);

CREATE TABLE account.password (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    account_id uuid NOT NULL UNIQUE REFERENCES account.account (id) ON DELETE RESTRICT,
    password_hash text NOT NULL
);

CREATE TABLE account.authenticator (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    account_id uuid NOT NULL UNIQUE REFERENCES account.account (id) ON DELETE RESTRICT,
    secret bytea NOT NULL,
    key_id text NOT NULL,
    last_step bigint NOT NULL
);

CREATE TABLE account.recovery_code (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    account_id uuid NOT NULL REFERENCES account.account (id) ON DELETE RESTRICT,
    code_hash bytea NOT NULL CHECK (octet_length(code_hash) = 32),
    key_id text NOT NULL,
    UNIQUE (account_id, code_hash)
);

-- The account of an invite does not exist yet, so account_id has no foreign key.
CREATE TABLE account.password_setup (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    link_id uuid NOT NULL UNIQUE REFERENCES account.link (id) ON DELETE RESTRICT,
    account_id uuid NOT NULL,
    name text NOT NULL CHECK (char_length(name) BETWEEN 0 AND 100),
    password_hash text NOT NULL,
    secret bytea NOT NULL,
    key_id text NOT NULL,
    expires_at timestamptz NOT NULL
);

CREATE INDEX password_setup_expires_at_idx ON account.password_setup (expires_at);

CREATE TABLE account.password_login (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    account_id uuid NOT NULL REFERENCES account.account (id) ON DELETE RESTRICT,
    address_hash bytea NOT NULL CHECK (octet_length(address_hash) = 32),
    new_secret bytea,
    new_key_id text,
    expires_at timestamptz NOT NULL,
    CONSTRAINT password_login_new_secret CHECK ((new_secret IS NULL) = (new_key_id IS NULL))
);

CREATE INDEX password_login_account_id_idx ON account.password_login (account_id);
CREATE INDEX password_login_expires_at_idx ON account.password_login (expires_at);

CREATE TABLE account.login_attempt (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    address_hash bytea NOT NULL UNIQUE CHECK (octet_length(address_hash) = 32),
    attempts integer NOT NULL CHECK (attempts >= 0),
    last_attempt_id uuid NOT NULL,
    wait_until timestamptz NOT NULL,
    expires_at timestamptz NOT NULL
);

CREATE INDEX login_attempt_expires_at_idx ON account.login_attempt (expires_at);

-- +goose Down
DROP TABLE account.login_attempt;
DROP TABLE account.password_login;
DROP TABLE account.password_setup;
DROP TABLE account.recovery_code;
DROP TABLE account.authenticator;
DROP TABLE account.password;
DROP TABLE account.membership;
ALTER TABLE account.link
    DROP CONSTRAINT link_kind_columns,
    ADD CONSTRAINT link_kind_columns CHECK (
        (kind = 'reset') = (account_id IS NOT NULL)
        AND (kind = 'invite') = (organisation_id IS NOT NULL)
        AND (kind = 'invite') = (email IS NOT NULL)
    );
DROP INDEX account.account_member_email_key;
