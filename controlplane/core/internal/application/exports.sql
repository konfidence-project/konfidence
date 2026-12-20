GRANT SELECT (id, project_id, name) ON application.application TO core_reader;
GRANT SELECT (id, application_id, role, rank, kind, repository_id, ref_kind, ref, paths, created_at, updated_at) ON application.source TO core_reader;
GRANT SELECT (id, application_id, name, created_at, updated_at) ON application.ring TO core_reader;
GRANT SELECT (id, ring_id, landscape_group_id, landscape_id, created_at, updated_at) ON application.ring_member TO core_reader;
GRANT SELECT (id, from_ring_id, to_ring_id, created_at, updated_at) ON application.edge TO core_reader;
