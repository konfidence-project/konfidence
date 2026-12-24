-- +goose Up
ALTER TABLE landscape.landscape
    ADD COLUMN bridge_key bytea,
    ADD COLUMN key_confirmed_at timestamptz,
    ADD COLUMN approved_at timestamptz,
    ADD COLUMN enrolment_code_hash bytea,
    ADD COLUMN enrolment_code_expires_at timestamptz;

-- +goose Down
ALTER TABLE landscape.landscape
    DROP COLUMN enrolment_code_expires_at,
    DROP COLUMN enrolment_code_hash,
    DROP COLUMN approved_at,
    DROP COLUMN key_confirmed_at,
    DROP COLUMN bridge_key;
