-- name: CreateAdministrator :exec
INSERT INTO binding.binding (account_id, organisation_id, role)
VALUES (@account_id, @organisation_id, 'administrator')
ON CONFLICT (account_id, organisation_id, role) DO NOTHING;

-- name: IsAdministrator :one
SELECT EXISTS (
    SELECT 1 FROM binding.binding
    WHERE account_id = @account_id AND organisation_id = @organisation_id AND role = 'administrator'
);
