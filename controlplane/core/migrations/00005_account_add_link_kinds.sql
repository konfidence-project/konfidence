-- PostgreSQL refuses to use a new enum value in the transaction that adds it,
-- so this migration only adds the values. 00006 uses them.
-- +goose Up
ALTER TYPE account.link_kind ADD VALUE 'superadmin';
ALTER TYPE account.link_kind ADD VALUE 'reset';
ALTER TYPE account.link_kind ADD VALUE 'invite';

-- +goose Down
-- PostgreSQL cannot drop an enum value.
SELECT 1;
