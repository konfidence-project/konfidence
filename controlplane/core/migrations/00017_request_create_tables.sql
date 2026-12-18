-- +goose Up
CREATE SCHEMA request;

-- caller_id has no foreign key: a record ends within 24 hours, so no delete of an account waits for it.
CREATE TABLE request.request (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    caller_id uuid NOT NULL,
    method text NOT NULL,
    request_id uuid NOT NULL,
    request_hash bytea NOT NULL CHECK (octet_length(request_hash) = 32),
    response bytea NOT NULL,
    expires_at timestamptz NOT NULL,
    UNIQUE (caller_id, method, request_id)
);

-- Serves the delete of expired records in request.Do.
CREATE INDEX request_expires_at_idx ON request.request (expires_at);

-- +goose Down
DROP SCHEMA request CASCADE;
