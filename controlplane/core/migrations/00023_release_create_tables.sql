-- +goose Up
CREATE SCHEMA release;

CREATE TYPE release.state AS ENUM ('building', 'signing', 'released', 'failed');
CREATE TYPE release.trigger AS ENUM ('scan', 'person');
CREATE TYPE release.signature AS ENUM ('unchecked', 'unsigned', 'signed');

-- The counter never goes down, so a deleted release leaves its number unused (D-990).
CREATE TABLE release.counter (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    application_id uuid NOT NULL UNIQUE REFERENCES application.application (id) ON DELETE RESTRICT,
    last_number bigint NOT NULL CHECK (last_number >= 1)
);

-- Plan 12 holds the columns of the build start. M2a adds the rest of release spec §4.
-- created_at holds the build start (D-994).
CREATE TABLE release.release (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    organisation_id uuid NOT NULL REFERENCES organisation.organisation (id) ON DELETE RESTRICT,
    project_id uuid NOT NULL REFERENCES project.project (id) ON DELETE RESTRICT,
    application_id uuid NOT NULL REFERENCES application.application (id) ON DELETE RESTRICT,
    number bigint NOT NULL CHECK (number >= 1),
    state release.state NOT NULL,
    trigger release.trigger NOT NULL,
    started_by uuid,
    -- No foreign key, because the broker deletes old jobs.
    build_job_id uuid NOT NULL,
    UNIQUE (application_id, number),
    CHECK ((trigger = 'person') = (started_by IS NOT NULL))
);

-- Serves the lists of release spec §8 and the cleanup of §9.
CREATE INDEX release_application_state_number_idx ON release.release (application_id, state, number DESC);

-- Serve the foreign keys of release.release.
CREATE INDEX release_organisation_id_idx ON release.release (organisation_id);
CREATE INDEX release_project_id_idx ON release.release (project_id);

CREATE TABLE release.commit (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    release_id uuid NOT NULL REFERENCES release.release (id) ON DELETE CASCADE,
    repository_id uuid NOT NULL REFERENCES repository.repository (id) ON DELETE RESTRICT,
    ref text NOT NULL CHECK (ref <> ''),
    commit_sha text NOT NULL CHECK (commit_sha ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    signature release.signature NOT NULL DEFAULT 'unchecked',
    signed_by uuid,
    UNIQUE (release_id, repository_id, ref, commit_sha),
    CHECK ((signature = 'signed') = (signed_by IS NOT NULL))
);

-- Serves the foreign key of commit.repository_id.
CREATE INDEX commit_repository_id_idx ON release.commit (repository_id);

-- +goose Down
DROP SCHEMA release CASCADE;
