GRANT SELECT (id, organisation_id, name, deploy_mode, labels, enrolment_state, bridge_key, key_fingerprint) ON landscape.landscape TO core_reader;
GRANT SELECT (id, organisation_id, name, selector) ON landscape.landscape_group TO core_reader;
