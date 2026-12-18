-- +goose Up
ALTER TABLE organisation.organisation
    ADD COLUMN project_owners_invite boolean NOT NULL DEFAULT false;

-- +goose Down
ALTER TABLE organisation.organisation
    DROP COLUMN project_owners_invite;
