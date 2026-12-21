# controlplane/core/internal/application

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `application` owns applications, sources, rings, ring members, edges, values, and drafts, all in the schema `application`.
- `CreateApplication` writes the application, its sources, and its graph in one transaction inside `request.Do`. It deletes the draft of the caller.
- An application has exactly one chart source and ranked values sources. Version 0.1.0 enables only the kind `GIT` (D-823).
- A source names a repository of its own project by ID. Read repositories only through the exports of `repository`.
- The graph holds 1 to 50 rings without a cycle. A landscape or group sits in one ring only.
- A values version never changes. `SaveValues` adds the next number of its level and scope.
- `ReplaceGraph` matches rings by name, so a ring keeps its ID and its values. `ListValues` leaves out removed rings (D-923).
- `SaveValues` carries `Member{project_id}` and checks `values.edit` in its handler, on the application or the project (D-916).
- A draft belongs to one person and holds no secret. Only its author reads it.
- The schema checks the input rules through CEL. The cycle check, the one-ring rule of a target, and the YAML parse stay in Go (D-930).
- The promoter reads the graph through `Graph` and writes nothing.
- Log IDs only. Never log a name, a path, a ref, or a value.
- `GetApplication` fills the scan state of each source through `repository.ScanStates`.
- Test outcomes through the public API, as section 10 lists.
- `CreateApplication` needs `application.edit` and writes the first graph. `ReplaceGraph` needs `rollout.edit` (D-921).
