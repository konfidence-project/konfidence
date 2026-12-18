-- +goose Up
ALTER TABLE account.session
    ADD COLUMN version bigint NOT NULL DEFAULT 1,
    ADD COLUMN sudo_until timestamptz,
    ADD COLUMN user_agent text NOT NULL DEFAULT '' CHECK (octet_length(user_agent) <= 512),
    ADD COLUMN ip_address inet,
    ADD COLUMN last_active_at timestamptz NOT NULL DEFAULT now();

ALTER TABLE account.account
    ADD COLUMN last_login_at timestamptz;

-- +goose Down
ALTER TABLE account.account
    DROP COLUMN last_login_at;
ALTER TABLE account.session
    DROP COLUMN last_active_at,
    DROP COLUMN ip_address,
    DROP COLUMN user_agent,
    DROP COLUMN sudo_until,
    DROP COLUMN version;
