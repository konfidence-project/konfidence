# Project specification

**Version:** 0.2.0 · **Status:** draft · **Decisions:** D-302, D-306, D-442, D-538, D-541, D-638. Also D-639, D-652, D-776, D-777, D-786, D-788, D-789, D-791, D-797, D-798, D-799. Also D-154, D-988, D-999
**Implementation plan:** `docs/plans/06-projects-and-roles.md`

The capability `project` owns the projects of an organisation, their image mode, and the last project of each person.
Engineers and AI agents read this spec before they change a project or refer to one.
The package `konfidence.cloud/controlplane/core/internal/project` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/project`.
"A client" means the UI, the Terraform provider, or any other caller of the public port.
"A caller" means another package of the core, such as `binding` or `member`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Project | A named group of applications inside one organisation. Its ID never changes. |
| Readable project | A project where the caller holds `project.read` (access spec §9). |
| Last project | The project that a person opened last in one organisation (D-789). |
| Landing project | The project where a login lands: the last project while it stays readable, else the first readable one by name. |
| Image mode | `copy` brings the images of a release into the bundle store. `source` pins them, and landscapes pull them from their source (D-154, D-988). |

## 3. A create passes the access check, then the request record, then the insert

```text
client ── CreateProject(organisation_id, project, request_id) ──► core chain
                                     authenticate, validate, access (project.create on organisation_id)
                                                          │
                                       handler, InTx      ▼
                                         request.Do(key, req, resp) ── a stored row? ─► fill resp, done
                                                          │ no row
                                                          ├─► project.project   INSERT
                                                          └─► request.request   INSERT resp
client ◄── project ───────────────────────────────────────┘ COMMIT
```

- `CreateProject` MUST run its insert inside `request.Do`, in the transaction of the handler (request spec, D-797).
- `project` MUST own the schema `project` with the tables `project` and `last_project`, and no other table.
- `project` MUST read bindings only through `binding.ForCaller` and the role table of `access`.
- `exports.sql` MUST grant the columns `id`, `organisation_id`, `name`, and `images` of `project.project`.
  `member` and `binding` read them for invites and bindings. A build reads `images`.
- `project.last_project` MUST NOT be exported.

## 4. Two tables hold the projects and the last project of each person

`project.project`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `organisation_id` | `uuid` | `NOT NULL`, references `organisation.organisation (id)` `ON DELETE RESTRICT`, with an index |
| `name` | `text` | `NOT NULL`, 1 to 100 characters, not only spaces |
| `description` | `text` | `NOT NULL DEFAULT ''`, 0 to 500 characters (D-776) |
| `images` | `project.image_mode` | `NOT NULL DEFAULT 'COPY'`, `COPY` or `SOURCE` (D-988) |

- Two projects of one organisation MAY share a name (D-638). No constraint makes names unique.

`project.last_project`, with the common columns of db spec §7:

| Column | Type | Constraint |
| --- | --- | --- |
| `account_id` | `uuid` | `NOT NULL`, references `account.account (id)` `ON DELETE RESTRICT` |
| `organisation_id` | `uuid` | `NOT NULL`, references `organisation.organisation (id)` `ON DELETE RESTRICT` |
| `project_id` | `uuid` | `NOT NULL`, references `project.project (id)` `ON DELETE RESTRICT` |

- `(account_id, organisation_id)` MUST be unique. A person keeps one last project per organisation (D-789, D-799).
- A write of the last project MUST replace the earlier row in one statement, with `ON CONFLICT … DO UPDATE`.
- The organisation of `project_id` MUST equal `organisation_id`. The writer checks it, because no foreign key can.

```go
type Project struct {
	ID             uuid.UUID
	OrganisationID uuid.UUID
	Name           string
	Description    string
	Images         ImageMode // ImageModeCopy or ImageModeSource
	CreatedAt      time.Time
	Version        int64
}

// Find returns the project, or ErrNotFound. A project of another organisation is ErrNotFound (D-639).
func Find(ctx context.Context, q db.Reader, organisationID, id uuid.UUID) (Project, error)

// ForgetMember deletes the last project of the account in the organisation.
// The removal of a member calls it in its transaction, so no row names a project of a lost membership.
func ForgetMember(ctx context.Context, tx db.Tx, accountID, organisationID uuid.UUID) error
```

- `project` MUST NOT open a transaction outside its own handlers. Its write functions take the `db.Tx` of their caller.

## 5. ProjectService serves the members of an organisation

```proto
package konfidence.project.v1alpha1;

// proto/konfidence/project/v1alpha1/project_service.proto
service ProjectService {
  rpc ListProjects(ListProjectsRequest) returns (ListProjectsResponse);                      // GET   /api/v1alpha1/organisations/{organisation_id}/projects
  rpc GetProject(GetProjectRequest) returns (GetProjectResponse);                            // GET   /api/v1alpha1/organisations/{organisation_id}/projects/{project_id}
  rpc CreateProject(CreateProjectRequest) returns (CreateProjectResponse);                   // POST  /api/v1alpha1/organisations/{organisation_id}/projects
  rpc UpdateProject(UpdateProjectRequest) returns (UpdateProjectResponse);                   // PATCH /api/v1alpha1/organisations/{project.organisation_id}/projects/{project.id}
  rpc GetLandingProject(GetLandingProjectRequest) returns (GetLandingProjectResponse);       // GET   /api/v1alpha1/organisations/{organisation_id}/projects:landing
  rpc MarkProjectVisited(MarkProjectVisitedRequest) returns (MarkProjectVisitedResponse);    // POST  /api/v1alpha1/organisations/{organisation_id}/projects/{project_id}:markVisited
}

message Project {
  string id = 1;                                // prj_…, output only
  string organisation_id = 2;                   // org_…, output only
  string name = 3;                              // 1 to 100 characters, not only spaces
  string description = 4;                       // 0 to 500 characters
  google.protobuf.Timestamp create_time = 5;    // output only
  string etag = 6;                              // from version
  ImageMode images = 7;                         // COPY when a create leaves it out (D-988)
}

enum ImageMode {
  IMAGE_MODE_UNSPECIFIED = 0;
  IMAGE_MODE_COPY = 1;                          // images travel through the bundle store
  IMAGE_MODE_SOURCE = 2;                        // images stay in their source registry
}

message ListProjectsRequest { string organisation_id = 1; int32 page_size = 2; string page_token = 3; string filter = 4; }
message ListProjectsResponse { repeated Project projects = 1; string next_page_token = 2; int32 total_size = 3; }
message GetProjectRequest { string organisation_id = 1; string project_id = 2; }
message GetProjectResponse { Project project = 1; }
message CreateProjectRequest { string organisation_id = 1; Project project = 2; string request_id = 3; }
message CreateProjectResponse { Project project = 1; }
message UpdateProjectRequest { Project project = 1; google.protobuf.FieldMask update_mask = 2; }
message UpdateProjectResponse { Project project = 1; }
message GetLandingProjectRequest { string organisation_id = 1; }
message GetLandingProjectResponse { Project project = 1; }    // empty without a readable project
message MarkProjectVisitedRequest { string organisation_id = 1; string project_id = 2; }
message MarkProjectVisitedResponse {}
```

Each method carries one access rule (access spec §4, design sheet §1.1):

| Method | Access rule | Extra rule |
| --- | --- | --- |
| `ListProjects` | `Member{organisation_id}` | lists only readable projects (access spec §9) |
| `GetProject` | `Permission{project.read, project_id}` | |
| `CreateProject` | `Permission{project.create, organisation_id}` | `request_id` (D-541) |
| `UpdateProject` | `Permission{project.edit, project.id}` | etag and mask (D-538) |
| `GetLandingProject` | `Member{organisation_id}` | |
| `MarkProjectVisited` | `Member{project_id}` | needs `project.read` on the project (design sheet §1.1) |

- A project ID of another organisation than `organisation_id` MUST answer `not_found` (D-639, access spec §8).
- `project` declares no reason of its own. Every failure uses a reason of `ApiErrorReason` (public API §10).
- The core MUST NOT log a name or a description. It logs IDs only (D-652):

| Line at INFO | Attributes |
| --- | --- |
| `project created` | `organisation_id`, `project_id`, `by_account_id` |
| `project updated` | `organisation_id`, `project_id`, `by_account_id` |

## 6. A list holds only the projects that the caller reads

- `ListProjects` MUST hold a project only when a binding of the caller grants `project.read` on it.
- A binding on the organisation with that permission MUST reach every project of the organisation (access spec §7).
- A binding on a project MUST reach that project only.
- An Administrator MUST see every project of the organisation (access spec §9).
- A member without a binding MUST get an empty list, not an error. The UI then shows the screen of D-791.
- The list MUST order by `name`, then by `id`. A page continues after both (public API §7).
- `total_size` MUST count only readable projects that match the filter.
- `filter` MUST follow the [listfilter spec](../listfilter/SPEC.md). Its one field is `text`, with the operator `:` only.
- `text : "pay"` MUST match a project whose name holds "pay" without regard to case. The description does not count.
- The project switcher pages with 50 and searches through `filter` (D-788). No page lists every project.

## 7. A create retries safely, and an update proves its version

- `CreateProject` MUST take a `request_id`. A retry with the same ID MUST return the first project (D-541).
- A retry MUST NOT create a second project, also when two retries arrive at once (request spec).
- `CreateProject` MUST ignore the output-only fields of `project`.
- `UpdateProject` MUST accept only `name`, `description`, and `images` in `update_mask`. Another path answers `INVALID_REQUEST`.
- An empty `update_mask` MUST answer `INVALID_REQUEST` (public API §8).
- `UpdateProject` MUST filter its update on the version of the etag. A stale etag answers `aborted` with `STALE_ETAG`.
- A field outside the mask MUST stay unchanged. The schema rules MUST NOT ask for a value in it.
- A switch of `images` MUST count from the next build on. A release keeps the image mode of its build (D-988).
- The page Project settings › Registries changes `images`, and General does not (D-999).

| Field | Rule |
| --- | --- |
| `name` | 1 to 100 characters, not only spaces |
| `description` | 0 to 500 characters |
| `images` | `IMAGE_MODE_COPY` or `IMAGE_MODE_SOURCE`. A create without it stores `COPY` |
| `request_id` | a UUID |
| `page_size` | 0 to 1000 after the shrink of public API §7 |

## 8. A rename keeps the ID, so an old link still opens the project

- A rename MUST change only `name`, `updated_at`, and `version`. The ID stays (D-638, D-777).
- A URL of the UI holds the name as a slug and the ID. Only the ID finds the project (design sheet §10).
- The UI MUST call `GetProject` before it redirects an old name to the current one (D-639).
- A caller without `project.read` MUST get `not_found`, so the redirect never reveals the current name.
- P4b deletes no project (D-777). No function of the implementation deletes a row of `project.project`.

## 9. A login lands on the last project while the person still reads it

```text
GetLandingProject(organisation_id)
  ├─ last_project row exists and caller reads that project ──► that project
  ├─ otherwise, first readable project by name, then ID ─────► that project
  └─ no readable project ────────────────────────────────────► empty response
```

- `GetLandingProject` MUST return the last project while the caller reads it (D-789).
- Otherwise it MUST return the first readable project by name, then by ID.
- Without a readable project, it MUST answer with an empty `project`, not with `not_found` (D-791).
- `GetLandingProject` MUST NOT write. An unreadable last project stays in the table until the next visit.
- `MarkProjectVisited` MUST write the project as the last project of the caller in that organisation.
- The UI calls `MarkProjectVisited` when it opens a project other than the stored one.

| Failure | Code | Reason |
| --- | --- | --- |
| a field breaks its rule, or an ID has the wrong prefix | `invalid_argument` | `INVALID_REQUEST` |
| the project does not exist, belongs to another organisation, or is unreadable | `not_found` | `NOT_FOUND` |
| the caller reads the scope but lacks the permission | `permission_denied` | `PERMISSION_DENIED` |
| the etag is stale | `aborted` | `STALE_ETAG` |
| the request ID came before with another request | `failed_precondition` | `REQUEST_ID_REUSED` |

## 10. Conformance is tested through the public API

| Outcome | Test |
| --- | --- |
| an Administrator creates a project | create it, expect it in the list with its name and description |
| a retried create makes one project | create twice with one `request_id`, expect the same project twice and one row |
| a changed retry is refused | create again with that `request_id` and another name, expect `REQUEST_ID_REUSED` and one project |
| a Developer sees only their project | bind a Developer on project A of A and B, list, expect only A with a total of 1 |
| a member without a role sees nothing | list as a member without a binding, expect an empty list |
| a project of another organisation stays hidden | get it through the ID of the first organisation, expect `not_found` |
| a Viewer cannot rename a project | update as a Viewer of the project, expect `permission_denied` |
| two edits from one etag keep the first | update twice from the same etag, expect `STALE_ETAG` for the second and the first name |
| a rename keeps old links working | rename, then get the project by its ID, expect the new name |
| a new project copies its images until an owner switches it | create a project, expect `COPY`. Update `images` to `SOURCE` as a Project owner, expect `SOURCE` |
| the switcher finds a project by part of its name | list with `text : "PAY"`, expect "Payments" and not "Billing" |
| a person returns to their last project | mark B as visited, expect B as the landing project |
| a person who lost their last project lands elsewhere | mark B, remove the binding on B, expect the first readable project by name |
| a person without projects lands nowhere | ask for the landing project without a binding, expect an empty response |
| the log names no project | create and rename a project, expect no name or description in the log |

## 11. A project changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a field to `Project` | yes | Old clients ignore it. |
| Add a field to the filter | yes | Add it to the list of section 6 and the query. |
| Loosen a rule of a field | yes | Old rows still pass. |
| Tighten a rule of a field | no | Accept old values on read, refuse them on write, and announce the change first. |
| Export another column | yes | Add it to `exports.sql`. |

## 12. Version 0.2.0 does not cover these cases

- Deleting a project, and what goes with it (D-777).
- Applications and their pages. P4b shows "No applications" with a disabled button (D-786).
- Repositories, credentials, values, the bundle store, and workload identity of a project (D-777).
  The registry entry spec holds the registry entries.
- Whether a switch of `images` gives a new release for unchanged content. The builder spec decides it.
- Unique project names. Names stay free (D-638).
