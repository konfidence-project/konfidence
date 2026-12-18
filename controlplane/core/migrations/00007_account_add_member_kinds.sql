-- PostgreSQL refuses to use a new enum value in the transaction that adds it,
-- so this migration only adds the values. 00008 uses them.
-- +goose Up
ALTER TYPE account.account_kind ADD VALUE 'member';
ALTER TYPE account.link_kind ADD VALUE 'member_reset';

-- +goose Down
-- PostgreSQL cannot drop an enum value.
SELECT 1;
