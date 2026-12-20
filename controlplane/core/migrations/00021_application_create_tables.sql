-- +goose Up
CREATE SCHEMA application;

CREATE TYPE application.source_role AS ENUM ('CHART', 'VALUES');
CREATE TYPE application.source_kind AS ENUM ('GIT', 'OCI', 'HTTP');
CREATE TYPE application.ref_kind AS ENUM ('BRANCH', 'TAG_PATTERN');
CREATE TYPE application.value_level AS ENUM ('PROJECT', 'APPLICATION', 'RING', 'LANDSCAPE_GROUP', 'LANDSCAPE');

-- The unique key (project_id, name) also serves every lookup by project.
CREATE TABLE application.application (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    project_id uuid NOT NULL REFERENCES project.project (id) ON DELETE RESTRICT,
    name text NOT NULL CHECK (name ~ '^[a-z][a-z0-9-]{0,62}$'),
    description text NOT NULL DEFAULT '' CHECK (char_length(description) BETWEEN 0 AND 500),
    UNIQUE (project_id, name)
);

-- A change of sources deletes and inserts the rows, so the table has no version.
CREATE TABLE application.source (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    application_id uuid NOT NULL REFERENCES application.application (id) ON DELETE CASCADE,
    role application.source_role NOT NULL,
    rank integer NOT NULL CHECK (rank >= 0),
    kind application.source_kind NOT NULL,
    repository_id uuid REFERENCES repository.repository (id) ON DELETE RESTRICT,
    ref_kind application.ref_kind NOT NULL,
    ref text NOT NULL CHECK (ref <> ''),
    paths text[] NOT NULL CHECK (cardinality(paths) BETWEEN 1 AND 20),
    UNIQUE (application_id, rank),
    CHECK ((role = 'CHART') = (rank = 0)),
    CHECK (role <> 'CHART' OR cardinality(paths) = 1),
    CHECK (kind <> 'GIT' OR repository_id IS NOT NULL)
);

-- Exactly one chart source per application.
CREATE UNIQUE INDEX source_chart_idx ON application.source (application_id) WHERE role = 'CHART';

-- Serves the foreign key of source.repository_id.
CREATE INDEX source_repository_id_idx ON application.source (repository_id);

CREATE TABLE application.ring (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    application_id uuid NOT NULL REFERENCES application.application (id) ON DELETE CASCADE,
    name text NOT NULL CHECK (name ~ '^[a-z0-9-]{1,63}$'),
    UNIQUE (application_id, name)
);

-- The writer checks that a group or a landscape appears in one ring of an application only (D-843).
CREATE TABLE application.ring_member (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    ring_id uuid NOT NULL REFERENCES application.ring (id) ON DELETE CASCADE,
    landscape_group_id uuid REFERENCES landscape.landscape_group (id) ON DELETE RESTRICT,
    landscape_id uuid REFERENCES landscape.landscape (id) ON DELETE RESTRICT,
    CHECK ((landscape_group_id IS NULL) <> (landscape_id IS NULL))
);

CREATE INDEX ring_member_ring_id_idx ON application.ring_member (ring_id);
CREATE INDEX ring_member_landscape_group_id_idx ON application.ring_member (landscape_group_id);
CREATE INDEX ring_member_landscape_id_idx ON application.ring_member (landscape_id);

-- The writer checks that both rings belong to one application and that the edges form no cycle.
CREATE TABLE application.edge (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    from_ring_id uuid NOT NULL REFERENCES application.ring (id) ON DELETE CASCADE,
    to_ring_id uuid NOT NULL REFERENCES application.ring (id) ON DELETE CASCADE,
    UNIQUE (from_ring_id, to_ring_id),
    CHECK (from_ring_id <> to_ring_id)
);

CREATE INDEX edge_to_ring_id_idx ON application.edge (to_ring_id);

-- A version never changes after its insert (D-840), so the table has no version column.
-- NULLS NOT DISTINCT makes the project level and the application level unique too.
CREATE TABLE application.values (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    project_id uuid NOT NULL REFERENCES project.project (id) ON DELETE RESTRICT,
    application_id uuid REFERENCES application.application (id) ON DELETE RESTRICT,
    level application.value_level NOT NULL,
    scope_id uuid,
    number bigint NOT NULL CHECK (number >= 1),
    yaml text NOT NULL,
    created_by uuid NOT NULL,
    UNIQUE NULLS NOT DISTINCT (project_id, application_id, level, scope_id, number),
    CHECK (
        (level = 'PROJECT' AND application_id IS NULL AND scope_id IS NULL)
        OR (level = 'APPLICATION' AND application_id IS NOT NULL AND scope_id IS NULL)
        OR (level IN ('RING', 'LANDSCAPE_GROUP', 'LANDSCAPE') AND application_id IS NOT NULL AND scope_id IS NOT NULL)
    )
);

CREATE INDEX values_application_id_idx ON application.values (application_id);

CREATE TABLE application.draft (
    id uuid PRIMARY KEY DEFAULT uuidv7(),
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version bigint NOT NULL DEFAULT 1,
    project_id uuid NOT NULL REFERENCES project.project (id) ON DELETE RESTRICT,
    account_id uuid NOT NULL REFERENCES account.account (id) ON DELETE RESTRICT,
    step integer NOT NULL CHECK (step BETWEEN 1 AND 5),
    body jsonb NOT NULL CHECK (octet_length(body::text) <= 262144),
    UNIQUE (project_id, account_id)
);

-- +goose Down
DROP SCHEMA application CASCADE;
