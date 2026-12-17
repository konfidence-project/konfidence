-- +goose Up
CREATE SCHEMA release;
CREATE TABLE release.release (
  id          uuid PRIMARY KEY DEFAULT uuidv7(),
  application text NOT NULL,
  tag         text NOT NULL,
  approvals   integer NOT NULL DEFAULT 0,
  created_at  timestamptz NOT NULL DEFAULT now(),
  updated_at  timestamptz NOT NULL DEFAULT now(),
  version     bigint NOT NULL DEFAULT 1
);

-- +goose Down
DROP SCHEMA release CASCADE;
