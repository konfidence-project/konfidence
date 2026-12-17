-- +goose Up
ALTER TABLE account.link
    ADD COLUMN account_id uuid REFERENCES account.account (id) ON DELETE RESTRICT,
    ADD COLUMN organisation_id uuid REFERENCES organisation.organisation (id) ON DELETE RESTRICT,
    ADD COLUMN email text CHECK (char_length(email) BETWEEN 3 AND 254),
    ADD CONSTRAINT link_kind_columns CHECK (
        (kind = 'reset') = (account_id IS NOT NULL)
        AND (kind = 'invite') = (organisation_id IS NOT NULL)
        AND (kind = 'invite') = (email IS NOT NULL)
    );

-- Serve the end of the earlier reset links and invites of one account or organisation.
CREATE INDEX link_account_id_idx ON account.link (account_id) WHERE account_id IS NOT NULL;
CREATE INDEX link_organisation_id_idx ON account.link (organisation_id) WHERE organisation_id IS NOT NULL;

CREATE TABLE account.login_challenge (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    ceremony bytea NOT NULL,
    expires_at timestamptz NOT NULL
);

CREATE INDEX login_challenge_expires_at_idx ON account.login_challenge (expires_at);

CREATE TABLE account.session (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    account_id uuid NOT NULL REFERENCES account.account (id) ON DELETE RESTRICT,
    value_hash bytea NOT NULL UNIQUE CHECK (octet_length(value_hash) = 32),
    expires_at timestamptz NOT NULL
);

CREATE INDEX session_account_id_idx ON account.session (account_id);
CREATE INDEX session_expires_at_idx ON account.session (expires_at);

-- +goose Down
DROP TABLE account.session;
DROP TABLE account.login_challenge;
DROP INDEX account.link_organisation_id_idx;
DROP INDEX account.link_account_id_idx;
ALTER TABLE account.link
    DROP CONSTRAINT link_kind_columns,
    DROP COLUMN email,
    DROP COLUMN organisation_id,
    DROP COLUMN account_id;
