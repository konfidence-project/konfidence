-- +goose Up
CREATE SCHEMA broker;

CREATE TABLE broker.job (
    id               uuid PRIMARY KEY DEFAULT uuidv7(),
    queue            text NOT NULL,
    kind             text NOT NULL,
    args             bytea NOT NULL,
    priority         smallint NOT NULL CHECK (priority BETWEEN 1 AND 4),
    state            text NOT NULL DEFAULT 'available' CHECK (state IN ('available', 'leased', 'completed', 'dead')),
    attempt          integer NOT NULL DEFAULT 0,
    max_attempts     integer NOT NULL CHECK (max_attempts >= 1),
    timeout          interval NOT NULL,
    run_at           timestamptz NOT NULL DEFAULT now(),
    lease_token      uuid,
    lease_expires_at timestamptz,
    -- The outcome that the holder of lease_token reported, so a repeat of it succeeds and another fails (D-853).
    outcome          text CHECK (outcome IN ('ack', 'fail', 'giveup', 'release')),
    deadline         timestamptz,
    errors           jsonb NOT NULL DEFAULT '[]',
    organisation_id  uuid,
    project_id       uuid,
    application_id   uuid,
    required_right   text NOT NULL,
    period_start     timestamptz,
    created_at       timestamptz NOT NULL DEFAULT now(),
    finished_at      timestamptz,
    updated_at       timestamptz NOT NULL DEFAULT now(),
    version          bigint NOT NULL DEFAULT 1
);

-- Serves the claim round of the broker and the fairness across organisations (D-270).
CREATE INDEX job_claim_idx ON broker.job (queue, priority, organisation_id, run_at, id)
    WHERE state = 'available';

-- Serves the sweep of expired leases.
CREATE INDEX job_sweep_idx ON broker.job (lease_expires_at)
    WHERE state = 'leased';

-- Serves the retention of finished jobs.
CREATE INDEX job_cleanup_idx ON broker.job (finished_at)
    WHERE state IN ('completed', 'dead');

-- Admits one job per kind and period (D-254).
CREATE UNIQUE INDEX job_schedule_idx ON broker.job (kind, period_start)
    WHERE period_start IS NOT NULL;

-- Serves ListJobs.
CREATE INDEX job_listing_idx ON broker.job (organisation_id, project_id, application_id, created_at);

-- Records when each organisation was last served in a queue and priority, so equal
-- turns go round-robin across claim rounds and replicas (D-270, D-852). A null
-- organisation uses the zero UUID, so it counts as one organisation.
CREATE TABLE broker.turn (
    id           uuid PRIMARY KEY DEFAULT uuidv7(),
    queue        text NOT NULL,
    priority     smallint NOT NULL,
    organisation uuid NOT NULL,
    served_at    timestamptz NOT NULL,
    created_at   timestamptz NOT NULL DEFAULT now(),
    updated_at   timestamptz NOT NULL DEFAULT now(),
    version      bigint NOT NULL DEFAULT 1,
    UNIQUE (queue, priority, organisation)
);

-- +goose Down
DROP SCHEMA broker CASCADE;
