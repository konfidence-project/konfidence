-- +goose Up
CREATE TYPE repository.scan_error AS ENUM (
    'CREDENTIAL_REFUSED', 'REPOSITORY_NOT_FOUND', 'NO_MATCHING_REF', 'LIMIT_EXCEEDED', 'UNSUPPORTED_PATH', 'INTERNAL'
);

-- A new repository is due at once. Only the scan columns of this table belong to the scan state (D-1019).
ALTER TABLE repository.repository
    ADD COLUMN next_scan_at timestamptz NOT NULL DEFAULT now(),
    ADD COLUMN scan_started_at timestamptz,
    ADD COLUMN scanned_at timestamptz,
    ADD COLUMN failures integer NOT NULL DEFAULT 0 CHECK (failures >= 0),
    ADD COLUMN last_error repository.scan_error,
    ADD COLUMN last_error_param text CHECK (octet_length(last_error_param) <= 1024),
    ADD COLUMN failure_notified boolean NOT NULL DEFAULT false,
    -- No foreign key, because the broker deletes old jobs.
    ADD COLUMN scan_job_id uuid;

-- Serves the due selection of the sweep.
CREATE INDEX repository_next_scan_at_idx ON repository.repository (next_scan_at);

CREATE TABLE repository.ref_tip (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    repository_id uuid NOT NULL REFERENCES repository.repository (id) ON DELETE CASCADE,
    ref text NOT NULL CHECK (ref <> ''),
    matched_ref text NOT NULL CHECK (matched_ref <> ''),
    commit_sha text NOT NULL CHECK (commit_sha ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    UNIQUE (repository_id, ref)
);

-- A state belongs to one application, even on a path that another application reads (D-1025).
CREATE TABLE repository.path_state (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    -- A foreign key across owners never cascades (D-1257).
    application_id uuid NOT NULL REFERENCES application.application (id) ON DELETE RESTRICT,
    repository_id uuid NOT NULL REFERENCES repository.repository (id) ON DELETE CASCADE,
    ref text NOT NULL CHECK (ref <> ''),
    path text NOT NULL CHECK (path <> ''),
    -- NULL means the path is missing.
    object_id text,
    commit_sha text NOT NULL CHECK (commit_sha ~ '^([0-9a-f]{40}|[0-9a-f]{64})$'),
    UNIQUE (application_id, repository_id, ref, path)
);

-- Serves the foreign key of path_state.repository_id.
CREATE INDEX path_state_repository_id_idx ON repository.path_state (repository_id);

-- +goose Down
DROP TABLE repository.path_state;
DROP TABLE repository.ref_tip;
DROP INDEX repository.repository_next_scan_at_idx;
ALTER TABLE repository.repository
    DROP COLUMN next_scan_at,
    DROP COLUMN scan_started_at,
    DROP COLUMN scanned_at,
    DROP COLUMN failures,
    DROP COLUMN last_error,
    DROP COLUMN last_error_param,
    DROP COLUMN failure_notified,
    DROP COLUMN scan_job_id;
DROP TYPE repository.scan_error;
