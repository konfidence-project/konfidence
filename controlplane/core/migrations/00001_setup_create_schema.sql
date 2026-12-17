-- +goose Up
CREATE SCHEMA setup;

-- +goose Down
DROP SCHEMA setup;
