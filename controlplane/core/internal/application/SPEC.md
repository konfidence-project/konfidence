# Application specification

**Version:** 0.4.1 · **Status:** draft · **Decisions:** D-019, D-032, D-077, D-097, D-118, D-124, D-144, D-418, D-501, D-502, D-506. Also D-511, D-523, D-541, D-638, D-821 to D-826, D-829, D-830, D-835 to D-837, D-839 to D-841, D-843, D-915, D-916, D-921, D-923, D-924, D-929 to D-932, D-936, D-939. Also D-1019
**Implementation plan:** `docs/plans/11-application-wizard.md`

The capability `application` owns the applications of a project with their sources and their rollout graph.
It also owns the values of every level and the drafts of the wizard.
Engineers and AI agents read this spec before they change an application or refer to one.
The package `konfidence.cloud/controlplane/core/internal/application` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/application`.
"A client" means the UI, the Terraform provider, or any other caller of the public port.
"A caller" means another package of the core. The scan handler and the promoter are callers.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Application | A unit of software that Konfidence deploys. Its configuration lives in Konfidence (D-019). |
| Source | One repository, one branch or tag pattern, and the configured paths of one application (D-501). |
| Chart source | The one source that holds the Helm chart of an application (D-506, D-824). |
| Values source | A source that holds values files. A later one wins over an earlier one (D-077). |
| Configured path | A file or a folder that an application reads: its chart, or a values file (scanner spec §2). |
| Ring | A vertex of the rollout graph. It holds landscape groups, single landscapes, or both (D-099, D-118). |
| Edge | "Deploy after": the target ring starts once the source ring completed (D-097). |
| Value level | Project, application, ring, landscape group, or landscape. A later level wins (D-124). |
| Values version | One saved YAML document of one level and scope. No save changes an earlier one (D-840). |
| Draft | The unfinished input of the wizard of one person in one project (D-829). |

## 3. The wizard saves a draft, and the create writes the whole application at once

```text
UI wizard ── SaveDraft(project, body) ──► application.draft   (every step, D-829)
          ── CreateCredential ──────────► repository + keyring (secret leaves at once, D-837)
          ── CreateRepository ──────────► repository           (URL to repository ID)
          ── CreateApplication(project, body, request_id) ──► core chain
                                 authenticate, validate, access (application.edit on project)
                                 handler, InTx
                                   request.Do ── stored row? ─► same application
                                   application.application INSERT
                                   application.source        INSERT × n
                                   application.ring, ring_member, edge INSERT
                                   application.draft         DELETE
UI ◄── application ─────────────── COMMIT ──► next scan finds no recorded state, so @1 builds (scanner spec §7)
```

- `CreateApplication` MUST write the application, its sources, its rings, and its edges in one transaction (D-836).
- `CreateApplication` MUST run its inserts inside `request.Do`, in the transaction of the handler (D-541, request spec).
- `CreateApplication` MUST delete the draft of the caller in that project in the same transaction.
- `application` MUST own the schema `application` and no table outside it.
- `application` MUST read repositories only through the exports of `repository` (repository spec).
- `application` MUST read landscapes and groups only through the exports of `landscape` (landscape spec).

## 4. Seven tables hold applications, sources, the graph, values, and drafts

Every table carries the common columns of db spec §7. Every table whose rows change carries `version`.

`application.application`:

| Column | Type | Constraint |
| --- | --- | --- |
| `project_id` | `uuid` | `NOT NULL`, references `project.project (id)` `ON DELETE RESTRICT`, with an index |
| `name` | `text` | `NOT NULL`, 1 to 63 characters of `a-z`, `0-9`, and `-`, starting with a letter |
| `description` | `text` | `NOT NULL DEFAULT ''`, 0 to 500 characters |

- `(project_id, name)` MUST be unique (D-841). `kden` names an application by its name.

`application.source`:

| Column | Type | Constraint |
| --- | --- | --- |
| `application_id` | `uuid` | `NOT NULL`, references `application.application (id)` |
| `role` | `application.source_role` | `NOT NULL`, `CHART` or `VALUES` |
| `rank` | `integer` | `NOT NULL`, 0 for the chart source, 1 and up for values sources |
| `kind` | `application.source_kind` | `NOT NULL`, `GIT`, `OCI`, or `HTTP` |
| `repository_id` | `uuid` | `NOT NULL` for `GIT`, references `repository.repository (id)` `ON DELETE RESTRICT` |
| `ref_kind` | `application.ref_kind` | `NOT NULL`, `BRANCH` or `TAG_PATTERN` (D-501) |
| `ref` | `text` | `NOT NULL`, a branch name or a tag pattern |
| `paths` | `text[]` | `NOT NULL`, 1 to 20 configured paths, each relative to the repository root |

- `(application_id, rank)` MUST be unique. Exactly one row MUST have the role `CHART` and the rank 0 (D-506).
- A chart source MUST hold exactly one path: the folder of the chart.
- A values source MUST hold one or more paths of YAML files. Each path MUST end in `.yaml` or `.yml` (D-924).

`application.ring`, `application.ring_member`, and `application.edge`:

| Table | Column | Constraint |
| --- | --- | --- |
| `ring` | `application_id` | `NOT NULL`, references `application.application (id)` |
| `ring` | `name` | `NOT NULL`, 1 to 63 characters of `a-z`, `0-9`, and `-`. Unique per application |
| `ring_member` | `ring_id` | `NOT NULL`, references `application.ring (id)` |
| `ring_member` | `landscape_group_id` | references `landscape.landscape_group (id)`. Exactly one of the two IDs is set |
| `ring_member` | `landscape_id` | references `landscape.landscape (id)` |
| `edge` | `from_ring_id`, `to_ring_id` | `NOT NULL`, both rings of one application, unique as a pair |

`application.values`:

| Column | Type | Constraint |
| --- | --- | --- |
| `project_id` | `uuid` | `NOT NULL`, references `project.project (id)` |
| `application_id` | `uuid` | `NULL` only on the level `PROJECT` |
| `level` | `application.value_level` | `NOT NULL`, `PROJECT`, `APPLICATION`, `RING`, `LANDSCAPE_GROUP`, or `LANDSCAPE` |
| `scope_id` | `uuid` | the ring, group, or landscape. `NULL` on `PROJECT` and `APPLICATION` |
| `number` | `bigint` | `NOT NULL`, 1 and up per level and scope |
| `yaml` | `text` | `NOT NULL`, a YAML mapping of plain Helm values (D-144) |
| `created_by` | `uuid` | `NOT NULL`, the account or service account |

- `(project_id, application_id, level, scope_id, number)` MUST be unique. A row MUST NOT change after its insert (D-840).

`application.draft`:

| Column | Type | Constraint |
| --- | --- | --- |
| `project_id` | `uuid` | `NOT NULL`, references `project.project (id)` |
| `account_id` | `uuid` | `NOT NULL`, references `account.account (id)` |
| `step` | `integer` | `NOT NULL`, 1 to 5, the step the person reached |
| `body` | `jsonb` | `NOT NULL`, at most 256 KiB |

- `(project_id, account_id)` MUST be unique. A person keeps one draft per project (D-836).

```go
type Application struct {
	ID          uuid.UUID
	ProjectID   uuid.UUID
	Name        string
	Description string
	Version     int64
}

// Find returns the application, or ErrNotFound. An application of another project is ErrNotFound (D-639).
func Find(ctx context.Context, q db.Reader, projectID, id uuid.UUID) (Application, error)

// Sources returns the sources of an application, ordered by rank. GetApplication calls it.
// repository reads the exported columns of application.source in its own SQL instead (D-1025).
func Sources(ctx context.Context, q db.Reader, applicationID uuid.UUID) ([]Source, error)

// Graph returns the rings, their members, and the edges. The promoter calls it and writes nothing.
func Graph(ctx context.Context, q db.Reader, applicationID uuid.UUID) (Graph, error)
```

- `application` MUST NOT open a transaction outside its own handlers. Its write functions take the `db.Tx` of their caller.
- `exports.sql` MUST grant `id`, `project_id`, and `name` of `application.application`, every column of `application.source`, and every column of the graph tables.
- `application.draft` and `application.values` MUST NOT be exported. Values reach the promoter through a read function.

## 5. ApplicationService serves the members of a project

```proto
package konfidence.application.v1alpha1;

// proto/konfidence/application/v1alpha1/application_service.proto
service ApplicationService {
  rpc ListApplications(ListApplicationsRequest) returns (ListApplicationsResponse);    // GET    …/projects/{project_id}/applications
  rpc GetApplication(GetApplicationRequest) returns (GetApplicationResponse);          // GET    …/projects/{project_id}/applications/{application_id}
  rpc CreateApplication(CreateApplicationRequest) returns (CreateApplicationResponse); // POST   …/projects/{project_id}/applications
  rpc UpdateApplication(UpdateApplicationRequest) returns (UpdateApplicationResponse); // PATCH  …/projects/{project_id}/applications/{application.id}
  rpc ReplaceSources(ReplaceSourcesRequest) returns (ReplaceSourcesResponse);          // POST   …/applications/{application_id}:replaceSources
  rpc ReplaceGraph(ReplaceGraphRequest) returns (ReplaceGraphResponse);                // POST   …/applications/{application_id}:replaceGraph
  rpc ListValues(ListValuesRequest) returns (ListValuesResponse);                      // GET    …/projects/{project_id}/values
  rpc SaveValues(SaveValuesRequest) returns (SaveValuesResponse);                      // POST   …/projects/{project_id}/values
  rpc GetDraft(GetDraftRequest) returns (GetDraftResponse);                            // GET    …/projects/{project_id}/applicationDraft
  rpc SaveDraft(SaveDraftRequest) returns (SaveDraftResponse);                         // PUT    …/projects/{project_id}/applicationDraft
  rpc DiscardDraft(DiscardDraftRequest) returns (DiscardDraftResponse);                // DELETE …/projects/{project_id}/applicationDraft
}

message Application {
  string id = 1;                                // app_…, output only
  string project_id = 2;                        // prj_…, output only
  string name = 3;
  string description = 4;
  repeated Source sources = 5;                  // ordered by rank, chart source first
  Graph graph = 6;
  google.protobuf.Timestamp create_time = 7;    // output only
  string etag = 8;                              // from version
}

message Source {
  SourceRole role = 1;                          // CHART or VALUES
  SourceKind kind = 2;                          // GIT only in 0.1.0 (D-823)
  string repository_id = 3;                     // rep_…
  oneof ref { string branch = 4; string tag_pattern = 5; }
  repeated string paths = 6;
  konfidence.repository.v1alpha1.ScanState scan_state = 7; // output only, GetApplication only (D-1019)
}

message Graph { repeated Ring rings = 1; repeated Edge edges = 2; }
message Ring { string name = 1; repeated string landscape_group_ids = 2; repeated string landscape_ids = 3; }
message Edge { string from_ring = 1; string to_ring = 2; }    // ring names
```

| Method | Access rule | Extra rule |
| --- | --- | --- |
| `ListApplications` | `Permission{application.read, project_id}` | |
| `GetApplication` | `Permission{application.read, application_id}` | fills `scan_state` through `repository.ScanStates` |
| `CreateApplication` | `Permission{application.edit, project_id}` | `request_id` (D-541) |
| `UpdateApplication` | `Permission{application.edit, application.id}` | etag and mask `name` or `description` |
| `ReplaceSources` | `Permission{application.edit, application_id}` | etag |
| `ReplaceGraph` | `Permission{rollout.edit, application_id}` | etag (D-921) |
| `ListValues` | `Permission{application.read, project_id}` | |
| `SaveValues` | `Member{project_id}`, then `values.edit` in the handler on `application_id`, or on `project_id` for the level `PROJECT` (D-916) | `request_id` (D-523) |
| `GetDraft`, `SaveDraft`, `DiscardDraft` | `Permission{application.edit, project_id}` | the caller's own draft only |

- An application ID of another project than `project_id` MUST answer `not_found` (D-639).
- The schema MUST hold the input rules of sections 6 to 8 (D-930). Public API spec §11 lists the exemptions.
- The core MUST NOT log a name, a description, a path, a ref, or a value. It logs IDs only (D-652).

## 6. A source names a repository of its project and follows one ref

- An application MUST have exactly one chart source and zero or more values sources (D-506, D-824).
- `kind` MUST be `GIT` in version 0.1.0. `OCI` and `HTTP` MUST answer `INVALID_REQUEST` until a spec enables them (D-823).
- `repository_id` MUST name a repository of the same project. Another one MUST answer `not_found`.
- A source MUST follow either one branch or one tag pattern (D-501).
- A path MUST be relative, MUST NOT hold `..`, and MUST NOT start with `/`.
- `ReplaceSources` MUST replace every source of the application in one transaction.
- A changed source MUST NOT start a build itself. The next scan compares the path states and decides (D-502, scanner spec §7).

## 7. The rollout graph holds every ring of an application and never loops

- A graph MUST hold 1 to 50 rings. Each ring MUST hold one or more members (D-118).
- A member MUST name a landscape group or a landscape of the organisation of the project.
- A member MAY name a landscape in grant mode without a grant. The first deploy there requests it (D-831, D-845).
- One landscape group or landscape MUST NOT appear in two rings of one application (D-843).
- `ReplaceGraph` MUST match rings by name. A ring whose name stays MUST keep its ID and its values (D-923).
- A ring that leaves the graph MUST be deleted. A new name MUST be a new ring.
- An edge MUST connect two rings of the same graph. The edges MUST NOT form a cycle.
- A graph MUST hold at most 1225 edges. 50 rings without a cycle allow no more.
- `CreateApplication` and `ReplaceGraph` MUST refuse a graph that breaks a rule with `INVALID_REQUEST`, and name the rule in the details.
- The wizard MUST NOT offer the create while its draft holds a landscape that no ring holds (D-839).
- A new ring has no rollout yet. The overview shows it as "never used" (D-826).

## 8. Values grow by versions and never change in place

- `SaveValues` MUST insert a new values version with the next `number` of its level and scope (D-840).
- `yaml` MUST hold exactly one YAML document, and that document MUST be a mapping. Anything else MUST answer `INVALID_REQUEST`.
- `SaveValues` MUST take a `request_id`. A retry MUST return the first version.
- `ListValues` MUST return the newest version of each level and scope, and older ones on request.
- `ListValues` MUST leave out the values of a removed ring. Their rows stay (D-840, D-923).
- A save MUST NOT change a release. The promoter starts a values rollout from it (D-511, D-513).
- The wizard has no values step in version 0.1.0 (D-830). The settings save values after the create.

## 9. A draft belongs to one person and holds no secret

- `SaveDraft` MUST replace the draft of the caller in that project, with `ON CONFLICT … DO UPDATE`.
- `GetDraft` and `ListApplications` MUST show a draft to its author only (D-829).
- `SaveDraft` MUST check only the step, the size of `body`, and the NUL rule of public API spec §11 (D-931).
- A draft MAY hold input that a create would refuse. Web spec §9l.1 holds its shape (D-929).
- A client MUST NOT put a secret into `body`. The wizard keeps only the ID of a credential (D-837).
- `DiscardDraft` MUST delete the draft. A missing draft MUST answer success.
- `GetDraft` without a draft MUST answer success with no draft.

| Failure | Code | Reason |
| --- | --- | --- |
| a field breaks its rule, a graph loops, or a source kind is not enabled | `invalid_argument` | `INVALID_REQUEST` |
| the name is taken in the project | `already_exists` | `APPLICATION_NAME_TAKEN`, declared by `application` |
| the application, repository, or landscape does not exist or is unreadable | `not_found` | `NOT_FOUND` |
| the caller reads the scope but lacks the permission | `permission_denied` | `PERMISSION_DENIED` |
| the etag is stale | `aborted` | `STALE_ETAG` |
| the request ID came before with another request | `failed_precondition` | `REQUEST_ID_REUSED` |
| the draft exceeds 256 KiB or holds a NUL character | `invalid_argument` | `INVALID_REQUEST` |

## 10. Conformance is tested through the public API

| Outcome | Test |
| --- | --- |
| each source shows the scan state of its repository | read an application after a scan, expect `SCANNED` and the scan time on every source |
| a Developer creates an application from the wizard | save a draft, create, expect the application with its sources and graph, and no draft |
| a Developer sets up an application over REST | save a draft, then create a credential, a repository, and an application with two rings on landscapes of two groups. Retry with the same `request_id`. Expect the same application and no draft |
| a retried create makes one application | create twice with one `request_id`, expect the same application |
| a half-valid create leaves nothing behind | create with a looping graph, expect `INVALID_REQUEST`, no application, and the draft kept |
| an application without a chart is refused | create with values sources only, expect `INVALID_REQUEST` |
| OCI is not enabled yet | create with a chart source of kind `OCI`, expect `INVALID_REQUEST` |
| a repository of another project stays hidden | create and replace sources with its ID, expect `not_found`, unchanged sources, and the draft kept |
| a landscape of another organisation stays hidden | create with its ID in a ring, expect `not_found` |
| a values source reads YAML files only | create with the path `README.md`, expect `INVALID_REQUEST` |
| a person returns to their draft | save step 2, then step 3 with another body. Get the draft, expect step 3 and its body |
| a draft stays private | save a draft as A, get it as B of the same project, expect none |
| an edit of values keeps history | save values twice, expect versions 1 and 2, and version 1 unchanged |
| a retried save makes one version | save values twice with one `request_id`, expect version 1 only |
| a ring keeps its values when the graph changes | save values of a ring, add another ring, expect the values at the ring and version 2 for the next save |
| the values of a removed ring leave the list | save values of a ring, remove the ring, expect no values of it |
| values hold one document | save two YAML documents, expect `INVALID_REQUEST` |
| a Viewer cannot edit values | save values as a Viewer, expect `permission_denied` |
| two edits from one etag keep the first | replace the graph twice from one etag, expect `STALE_ETAG` for the second |
| the log names no path or value | create an application and save values, expect no path, ref, or YAML in the log |

## 11. An application changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Enable the kind `OCI` or `HTTP` | yes | Add its rules to section 6 and its scan to the scanner spec first. |
| Add a field to `Application` | yes | Old clients ignore it. |
| Change the draft body of the UI | yes | The core does not read it. The UI reads old drafts or offers to discard them. |
| Tighten a rule of a name or a path | no | Accept old values on read, refuse them on write, and announce the change first. |

## 12. Version 0.4.0 does not cover these cases

- Deleting an application, and what happens to its slots and releases.
- Dependencies between applications (D-418, D-426).
- Gates, soak times, approvals, and rollout rules of a ring or an edge (D-050, D-096, D-137).
- Sources of kind `OCI` and `HTTP`, and OCM descriptors (D-491, D-498).
- A size limit for a values version.
- Several drafts of one person in one project.
