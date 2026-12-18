GRANT SELECT (id, kind, organisation_id, email, expires_at, ended_at) ON account.link TO core_reader;
GRANT SELECT (id, email) ON account.account TO core_reader;
GRANT SELECT (account_id, organisation_id) ON account.membership TO core_reader;
