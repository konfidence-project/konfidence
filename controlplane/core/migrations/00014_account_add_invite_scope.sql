-- +goose Up
ALTER TABLE account.link
    ADD COLUMN role text,
    ADD COLUMN project_id uuid REFERENCES project.project (id) ON DELETE RESTRICT,
    ADD COLUMN created_by uuid REFERENCES account.account (id) ON DELETE RESTRICT;

-- P3 and P4a invited Administrators only.
UPDATE account.link SET role = 'administrator' WHERE kind = 'invite';

ALTER TABLE account.link
    DROP CONSTRAINT link_kind_columns,
    ADD CONSTRAINT link_role_values CHECK (role IN ('administrator', 'project_owner', 'product_manager', 'developer', 'viewer')),
    ADD CONSTRAINT link_kind_columns CHECK (
        (kind IN ('reset', 'member_reset')) = (account_id IS NOT NULL)
        AND (kind = 'invite') = (organisation_id IS NOT NULL)
        AND (kind = 'invite') = (email IS NOT NULL)
        AND (kind = 'invite') = (role IS NOT NULL)
        AND (kind = 'invite' OR project_id IS NULL)
        AND (kind = 'invite' OR created_by IS NULL)
        AND (role IS DISTINCT FROM 'administrator' OR project_id IS NULL)
    );

-- Serve the end of the earlier invites of one scope, and the lookup of the name of a project.
CREATE INDEX link_project_id_idx ON account.link (project_id) WHERE project_id IS NOT NULL;

-- +goose Down
DROP INDEX account.link_project_id_idx;
ALTER TABLE account.link
    DROP CONSTRAINT link_kind_columns,
    DROP CONSTRAINT link_role_values,
    ADD CONSTRAINT link_kind_columns CHECK (
        (kind IN ('reset', 'member_reset')) = (account_id IS NOT NULL)
        AND (kind = 'invite') = (organisation_id IS NOT NULL)
        AND (kind = 'invite') = (email IS NOT NULL)
    ),
    DROP COLUMN created_by,
    DROP COLUMN project_id,
    DROP COLUMN role;
