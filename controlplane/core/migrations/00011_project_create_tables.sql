-- +goose Up
CREATE SCHEMA project;

CREATE TABLE project.project (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    organisation_id uuid NOT NULL REFERENCES organisation.organisation (id) ON DELETE RESTRICT,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 100 AND btrim(name) <> ''),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) BETWEEN 0 AND 500)
);

CREATE INDEX project_organisation_id_idx ON project.project (organisation_id);

-- The organisation of project_id equals organisation_id. No foreign key can say so, so the writer checks it.
CREATE TABLE project.last_project (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    account_id uuid NOT NULL REFERENCES account.account (id) ON DELETE RESTRICT,
    organisation_id uuid NOT NULL REFERENCES organisation.organisation (id) ON DELETE RESTRICT,
    project_id uuid NOT NULL REFERENCES project.project (id) ON DELETE RESTRICT,
    UNIQUE (account_id, organisation_id)
);

-- +goose Down
DROP SCHEMA project CASCADE;
