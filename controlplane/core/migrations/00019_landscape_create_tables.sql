-- +goose Up
CREATE SCHEMA landscape;

CREATE TYPE landscape.connection_mode AS ENUM ('ONLINE', 'AIRGAPPED', 'OFFLINE');
CREATE TYPE landscape.deploy_mode AS ENUM ('OPEN_DEPLOY', 'GRANT');
CREATE TYPE landscape.enrolment_state AS ENUM ('PENDING', 'ENROLLED', 'REMOVED');
CREATE TYPE landscape.enrolment_rule_kind AS ENUM ('APPROVED', 'OPEN');

-- The writer checks the number of labels (at most 32) and their Kubernetes syntax, because a CHECK cannot count keys.
CREATE TABLE landscape.landscape (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    organisation_id uuid NOT NULL REFERENCES organisation.organisation (id) ON DELETE RESTRICT,
    name text NOT NULL CHECK (name ~ '^[a-z0-9-]{1,63}$'),
    connection_mode landscape.connection_mode NOT NULL,
    deploy_mode landscape.deploy_mode NOT NULL DEFAULT 'OPEN_DEPLOY',
    labels jsonb NOT NULL DEFAULT '{}' CHECK (jsonb_typeof(labels) = 'object'),
    enrolment_state landscape.enrolment_state NOT NULL,
    key_fingerprint text,
    UNIQUE (organisation_id, name)
);

-- The writer checks 1 to 16 pairs, because a CHECK cannot count keys.
CREATE TABLE landscape.landscape_group (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    organisation_id uuid NOT NULL REFERENCES organisation.organisation (id) ON DELETE RESTRICT,
    name text NOT NULL CHECK (name ~ '^[a-z0-9-]{1,63}$'),
    selector jsonb NOT NULL CHECK (jsonb_typeof(selector) = 'object' AND selector <> '{}'),
    UNIQUE (organisation_id, name)
);

CREATE TABLE landscape.enrolment_rule (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    organisation_id uuid NOT NULL UNIQUE REFERENCES organisation.organisation (id) ON DELETE RESTRICT,
    rule landscape.enrolment_rule_kind NOT NULL DEFAULT 'APPROVED'
);

-- +goose Down
DROP SCHEMA landscape CASCADE;
