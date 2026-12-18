-- +goose Up
CREATE SCHEMA keyring;

CREATE TABLE keyring.key (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    key_id          text NOT NULL UNIQUE,
    purpose         text NOT NULL,
    organisation_id uuid REFERENCES organisation.organisation (id),
    algorithm       text NOT NULL,
    kek_id          text NOT NULL,
    wrapped_key     bytea NOT NULL,
    public_key      bytea,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (purpose, organisation_id)
);

-- +goose Down
DROP SCHEMA keyring CASCADE;
