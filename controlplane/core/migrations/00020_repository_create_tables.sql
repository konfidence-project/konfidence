-- +goose Up
CREATE SCHEMA repository;

CREATE TYPE repository.credential_kind AS ENUM ('GITHUB_APP', 'PERSONAL_ACCESS_TOKEN', 'SSH_KEY');

-- ciphertext is the secret as the keyring encrypted it. No query returns it except the one function that hands it to a scan job.
CREATE TABLE repository.credential (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    project_id uuid NOT NULL REFERENCES project.project (id) ON DELETE RESTRICT,
    name text NOT NULL CHECK (char_length(name) BETWEEN 1 AND 63),
    kind repository.credential_kind NOT NULL,
    github_app_id bigint,
    github_installation_id bigint,
    ciphertext bytea NOT NULL CHECK (octet_length(ciphertext) > 0),
    UNIQUE (project_id, name),
    CHECK (
        (kind = 'GITHUB_APP' AND github_app_id IS NOT NULL AND github_installation_id IS NOT NULL)
        OR (kind <> 'GITHUB_APP' AND github_app_id IS NULL AND github_installation_id IS NULL)
    )
);

CREATE TABLE repository.repository (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    project_id uuid NOT NULL REFERENCES project.project (id) ON DELETE RESTRICT,
    url text NOT NULL CHECK (url ~ '^github\.com/[^/]+/[^/]+$' AND url = lower(url)),
    credential_id uuid REFERENCES repository.credential (id) ON DELETE RESTRICT,
    UNIQUE (project_id, url)
);

-- Serves the foreign key of repository.credential_id and the check of a credential in use.
CREATE INDEX repository_credential_id_idx ON repository.repository (credential_id);

-- +goose Down
DROP SCHEMA repository CASCADE;
