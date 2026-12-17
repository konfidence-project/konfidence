-- The pause keeps a migration running long enough that two upgrades started
-- at once overlap, and the insert shows how often the migration ran.
-- +goose Up
SELECT pg_sleep(1);
INSERT INTO release.release (application, tag) VALUES ('checkout-api', '1.4.1');

-- +goose Down
DELETE FROM release.release WHERE application = 'checkout-api' AND tag = '1.4.1';
