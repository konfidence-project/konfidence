-- +goose Up
ALTER TABLE binding.binding
    ADD COLUMN version bigint NOT NULL DEFAULT 1,
    ADD COLUMN project_id uuid REFERENCES project.project (id) ON DELETE RESTRICT,
    DROP CONSTRAINT binding_account_id_organisation_id_role_key,
    ADD CONSTRAINT binding_scope_key UNIQUE NULLS NOT DISTINCT (account_id, organisation_id, project_id),
    ADD CONSTRAINT binding_administrator_scope CHECK (role <> 'administrator' OR project_id IS NULL);

CREATE INDEX binding_project_id_idx ON binding.binding (project_id);

-- +goose Down
DROP INDEX binding.binding_project_id_idx;
DELETE FROM binding.binding WHERE project_id IS NOT NULL OR role <> 'administrator';
ALTER TABLE binding.binding
    DROP CONSTRAINT binding_administrator_scope,
    DROP CONSTRAINT binding_scope_key,
    DROP COLUMN project_id,
    DROP COLUMN version,
    ADD CONSTRAINT binding_account_id_organisation_id_role_key UNIQUE (account_id, organisation_id, role);
