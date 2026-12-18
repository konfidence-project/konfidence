-- PostgreSQL refuses to use a new enum value in the transaction that adds it,
-- so this migration only adds the values. 00013 uses none of them.
-- +goose Up
ALTER TYPE binding.role ADD VALUE 'project_owner';
ALTER TYPE binding.role ADD VALUE 'product_manager';
ALTER TYPE binding.role ADD VALUE 'developer';
ALTER TYPE binding.role ADD VALUE 'viewer';

-- +goose Down
-- PostgreSQL cannot drop an enum value.
SELECT 1;
