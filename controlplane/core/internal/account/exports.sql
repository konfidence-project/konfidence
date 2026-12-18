GRANT SELECT (id, kind, organisation_id, email, role, project_id, expires_at, ended_at) ON account.link TO core_reader;
GRANT SELECT (id, name, email) ON account.account TO core_reader;
GRANT SELECT (account_id, organisation_id) ON account.membership TO core_reader;
