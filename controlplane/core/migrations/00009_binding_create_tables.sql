-- +goose Up
CREATE SCHEMA binding;

CREATE TYPE binding.role AS ENUM ('administrator');

CREATE TABLE binding.binding (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    account_id uuid NOT NULL REFERENCES account.account (id) ON DELETE RESTRICT,
    organisation_id uuid NOT NULL REFERENCES organisation.organisation (id) ON DELETE RESTRICT,
    role binding.role NOT NULL,
    UNIQUE (account_id, organisation_id, role)
);

CREATE INDEX binding_organisation_id_idx ON binding.binding (organisation_id);

-- +goose Down
DROP SCHEMA binding CASCADE;
