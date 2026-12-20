# Plan 10: a client creates an application with its sources and rings over the public API

**Slice:** applications-api · **Branch:** `feat/applications-api` · **Status:** merged
**Specs:** the nine specs of the next section · **Decisions:** D-821 to D-848, D-913 to D-922

Status values: draft, approved, built, merged.

## The slice ends when the exit check passes

- Outcome: over REST, a Developer creates a credential, a repository, and an application.
  Its two rings target landscapes of two groups.
  A retry with the same request ID returns the same application, and the create deletes the draft of the Developer.
- Exit check: test case X-1, run by `mise exec -C <CHECKOUT> -- task lint test`.

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `controlplane/core/internal/application/SPEC.md` | 0.3.0 | §3 to §10, all of it |
| `controlplane/core/internal/repository/SPEC.md` | 0.2.2 | §3 to §8, without the rescan of §6 and §8 |
| `controlplane/core/internal/landscape/SPEC.md` | 0.2.3 | §3 the rule of D-914, §4 all tables and `Members`, §5 `ListLandscapes`, `CreateLandscape`, `SetLabels`, `ListLandscapeGroups`, `CreateLandscapeGroup`, `UpdateLandscapeGroup`, and the failures of §6 that they reach |
| `controlplane/core/internal/access/SPEC.md` | 0.9.1 | §3 and §7 the chains of D-915, §4 the exception of `SaveValues`, §9 the landscape rules |
| `controlplane/core/internal/request/SPEC.md` | 0.2.0 | §5.1 `Find`, §7 the new rows |
| `controlplane/keyring/SPEC.md` | 0.4.0 | §4, §5.4, §6, §6.2 for `GIT_CREDENTIAL`, §7.2 the creation at the first `Encrypt` |
| `docs/specs/public-api/SPEC.md` | 0.7.2 | §6 the kinds `app`, `lsc`, `lsg`, `rep`, `crd`, §5 the standard methods, §7 lists, §8 etags and masks, §9 request IDs, §10 the reason enums of three areas, §11 input rules |
| `controlplane/core/internal/db/SPEC.md` | current | §7 common columns, exports and cross-schema keys |
| `controlplane/core/SPEC.md` | current | §4, `/konfidence.` and `/api/` for the three new services |

## The slice leaves these cases out

- The rescan after a change of the credential of a repository (repository §6, §8), which plan 12 covers.
- Enrolment, `GetLandscape`, `ConfirmEnrolment`, `ApproveEnrolment`, `SetDeployMode`, and the bridge port, which M3 covers with a mock bridge binary (D-914).
- The test "a group follows its labels" (landscape §7). It needs an enrolled landscape, so M3 covers it (D-914).
- The grant spec and grant mode, which M3 covers. Every landscape is in open-deploy mode (D-919).
- The visibility of jobs with an application (D-879), which plan 12 covers.
- Every page. Plan 11 builds the wizard. No Figma frame applies (D-816).

## These test cases prove the slice

Each case comes from the test table of its spec. X-1 is the exit check.
A test description uses the terms of the glossary, never a field, method, or type name (TC-35).

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| X-1 | over REST, a Developer creates a credential, a repository, and an application with two rings on landscapes of two groups. A retry with the same request ID returns the same application, and the create deletes the draft of the Developer | application §10 | G-exit |
| AP-1 | a Developer creates an application from the wizard: save a draft, create, expect the application with its sources and graph, and no draft | application §10 | G-application |
| AP-2 | a retried create makes one application: create twice with one request ID, expect the same application | application §10 | G-application |
| AP-3 | a half-valid create leaves nothing behind: create with a looping graph, expect `INVALID_REQUEST`, no application, and the draft kept | application §10 | G-application |
| AP-4 | the core refuses an application without a chart: create with values sources only, expect `INVALID_REQUEST` | application §10 | G-application |
| AP-5 | OCI is not enabled yet: create with a chart source of kind OCI, expect `INVALID_REQUEST` | application §10 | G-application |
| AP-6 | a repository of another project stays hidden: create with its ID, expect `not_found` | application §10 | G-application |
| AP-7 | a person returns to their draft: save step 3, get the draft, expect step 3 with its body | application §10 | G-application |
| AP-8 | a draft stays private: save a draft as A, get it as B of the same project, expect none | application §10 | G-application |
| AP-9 | an edit of values keeps history: save values twice, expect versions 1 and 2, and version 1 unchanged | application §10 | G-values |
| AP-10 | a Viewer cannot edit values: save values as a Viewer, expect `permission_denied` | application §10 | G-values |
| AP-11 | two edits from one etag keep the first: a Product manager replaces the graph twice from one etag, expect `STALE_ETAG` for the second | application §10 | G-application |
| AP-12 | the log names no path or value: create an application and save values, expect no path, ref, or YAML in the log | application §10 | G-values |
| RP-1 | two applications share one repository: create the same URL in its HTTPS and SSH form, expect one repository | repository §8 | G-repository |
| RP-2 | the core refuses a host other than GitHub: create `gitlab.com/a/b`, expect `INVALID_REQUEST` | repository §8 | G-repository |
| RP-3 | a secret never comes back: create a credential, list credentials, expect neither the secret nor a ciphertext | repository §8 | G-repository |
| RP-4 | the database holds no plaintext: create a token credential, expect the token in no column of the database | repository §8 | G-repository |
| RP-5 | a retried create calls the keyring once: create twice with one request ID, expect one credential with one keyring call | repository §8, request §8 | G-repository |
| RP-6 | a Viewer cannot add a credential: expect `permission_denied` | repository §8 | G-repository |
| RP-7 | the log names no secret: create every kind, expect no secret, URL, or name in the log | repository §8 | G-repository |
| LS-1 | a landscape waits for its bridge: create a landscape, expect it pending and no one-time code | landscape §7 | G-landscape |
| LS-2 | the log names no landscape: create and label a landscape, expect neither a name nor a label in the log | landscape §7 | G-landscape |
| AC-1 | a Developer of project A edits an application of project A, then one of project B: the first edit passes, the second ends in `not_found` | access §16 | G-access |
| AC-2 | an Administrator of organisation X sets the labels of a landscape of organisation Y: `not_found`, and the labels stay | access §16 | G-access |
| AC-3 | a Developer of project A saves values of the project level of project B: `not_found`, and no values version exists | access §16 | G-access |
| KR-1 | a GitHub App key fits: encrypt 8 KiB for a Git credential, expect a ciphertext; 8 KiB and one byte, expect `invalid_argument` | keyring §8 | G-keyring |
| KR-2 | a Git secret never comes back: encrypt for a Git credential, decrypt the ciphertext, expect `invalid_argument` | keyring §8 | G-keyring |

## Contracts between the tasks

These Go signatures join the capabilities. A task implements its own and calls only these of the others.

```go
// publicid
const (Application Kind = "app"; Landscape Kind = "lsc"; LandscapeGroup Kind = "lsg"; Repository Kind = "rep"; Credential Kind = "crd")

// access (D-915)
type Scope struct{ OrganisationID, ProjectID, ApplicationID, LandscapeID uuid.UUID }
type Directory struct {
	// existing fields stay
	ApplicationProject    func(ctx context.Context, applicationID uuid.UUID) (uuid.UUID, error) // ErrScopeNotFound for none
	LandscapeOrganisation func(ctx context.Context, landscapeID uuid.UUID) (uuid.UUID, error)   // ErrScopeNotFound for none
}
// HoldsOnAnyProject reports whether the caller holds permission on the organisation or on any project of it (access §9, D-919).
func HoldsOnAnyProject(ctx context.Context, permission string, organisationID uuid.UUID) (bool, error)

// request (request §5.1)
func Find(ctx context.Context, q db.Reader, key Key, req, resp proto.Message) (bool, error)

// landscape
func Members(ctx context.Context, q db.Reader, groupID uuid.UUID) ([]uuid.UUID, error)
func OrganisationOf(ctx context.Context, q db.Reader, landscapeID uuid.UUID) (uuid.UUID, error) // ErrNotFound
// CheckTargets returns ErrNotFound unless every group and landscape exists in the organisation.
func CheckTargets(ctx context.Context, q db.Reader, organisationID uuid.UUID, groupIDs, landscapeIDs []uuid.UUID) error

// repository
// FindInProject returns the repository, or ErrNotFound for one of another project (repository §6).
func FindInProject(ctx context.Context, q db.Reader, projectID, repositoryID uuid.UUID) (Repository, error)

// application (application §4)
func Find(ctx context.Context, q db.Reader, projectID, id uuid.UUID) (Application, error)
func Sources(ctx context.Context, q db.Reader, applicationID uuid.UUID) ([]Source, error)
func Graph(ctx context.Context, q db.Reader, applicationID uuid.UUID) (Graph, error)
func ProjectOf(ctx context.Context, q db.Reader, applicationID uuid.UUID) (uuid.UUID, error) // ErrNotFound
```

The protobuf messages the spec leaves open take these fields:

- `Landscape`: `id`, `organisation_id`, `name`, `labels` (map), `deploy_mode`, `etag`, and the full state `connection_mode`, `enrolment_state`, `key_fingerprint`, `create_time`. The list clears the full state for a caller without `landscape.read` (access §9).
- `CreateLandscapeRequest`: `organisation_id`, `landscape` (name, connection mode, labels), `request_id`. The response holds the landscape only.
- `LandscapeGroup`: `id`, `organisation_id`, `name`, `selector` (map), `enrolled_member_count` (output only), `etag`.
- `ListApplicationsResponse`: `applications`, `next_page_token`, `total_size`, and `draft`, the draft of the caller in the project or none (application §9).
- `Draft`: `step`, `body` as `google.protobuf.Struct`, `update_time`.
- `Values`: `level`, `application_id`, `scope_id`, `number`, `yaml`, `create_time`, `created_by`. `ListValuesRequest` has `application_id` and `include_history`.
- Each list takes `page_size` and `page_token` and returns `total_size` (public API §7). No list takes a filter in this slice.
- Every request on a project carries `organisation_id` and `project_id` at its top level. Every request on the organisation carries `organisation_id`.
- A method on one application also carries `application_id`. `UpdateApplicationRequest` carries `application` and `update_mask` instead.
- `ReplaceSourcesRequest` adds `sources` and `etag`. `ReplaceGraphRequest` adds `graph` and `etag`. Both answer with `application`.
- `SaveDraftRequest` adds `draft`, and its PUT maps the body `*`. `GetDraftResponse` holds `draft`, and leaves it unset without a draft.
- `SaveValuesRequest` adds `values` and `request_id`, and `SaveValuesResponse` holds `values`. `SaveValues` checks the `application_id` inside `values`.
- `SetLabelsRequest` holds `organisation_id`, `landscape_id`, `labels`, and `etag`, and answers with `landscape`. It replaces every label (D-922).
- `UpdateRepositoryRequest` adds `repository` and `update_mask`. `UpdateLandscapeGroupRequest` adds `landscape_group` and `update_mask`.
- Each enum follows the buf prefix, such as `VALUE_LEVEL_PROJECT`, `SOURCE_KIND_GIT`, `CONNECTION_MODE_ONLINE`, and `ENROLMENT_STATE_PENDING`.
- Each create and change logs one INFO line with public IDs only, as `project created` does.
- The reason enums `ApplicationErrorReason`, `RepositoryErrorReason`, and `LandscapeErrorReason` hold the reasons of their spec tables.

## The database

| File | Content |
| --- | --- |
| `00019_landscape_create_tables.sql` | schema `landscape`, its enums, `landscape`, `landscape_group`, `enrolment_rule` of landscape §4 |
| `00020_repository_create_tables.sql` | schema `repository`, `credential_kind`, `credential`, `repository` of repository §4 |
| `00021_application_create_tables.sql` | schema `application`, its enums, the seven tables of application §4, with the unique and check constraints of the spec |

## The tasks run in waves of their dependencies

Two tasks never share a file. K-1 owns every protobuf file and runs `task generate`. K-2 owns the schema and every query, as in plans 04 to 09: `sqlc generate` writes every package in one run.

The orchestrator commits the rename of D-842 on the branch before the workflow.
`landscape.enrol` becomes `landscape.manage` in `controlplane/core/internal/access/roles.go`, `platforms/web/src/features/members/roles.tsx`, and the six web test fixtures. It changes a name and no behaviour.

| ID | Files | Depends on | What it builds |
| --- | --- | --- | --- |
| K-1 | `proto/konfidence/application/`, `proto/konfidence/repository/`, `proto/konfidence/landscape/`, `proto/konfidence/internal/keyring/v1/keyring_service.proto`, `api/konfidence/`, `platforms/kden-api/src/`, `controlplane/core/internal/apidoc/openapi.json` | none | Application §5, repository §5, and the six methods of landscape §5 in scope, with every message of "Contracts". Leave the other four landscape methods out. Write access rules of the specs (`SetLabels` scopes by `landscape_id` and also carries `organisation_id` for its path (D-920), `ReplaceGraph` needs `rollout.edit` (D-921), `SaveValues` carries `Member{project_id}`), HTTP annotations, validation rules of the field limits, and the three reason enums. Keyring §6: `KEY_PURPOSE_GIT_CREDENTIAL = 8`. Run `task generate`. Check `buf lint` and the generated packages only. |
| K-2 | `controlplane/core/migrations/00019_landscape_create_tables.sql`, `controlplane/core/migrations/00020_repository_create_tables.sql`, `controlplane/core/migrations/00021_application_create_tables.sql`, `controlplane/core/sqlc.yaml`, `controlplane/core/internal/landscape/queries.sql`, `controlplane/core/internal/landscape/queries.sql.go`, `controlplane/core/internal/landscape/queries_db.go`, `controlplane/core/internal/landscape/queries_models.go`, `controlplane/core/internal/landscape/exports.sql`, `controlplane/core/internal/repository/queries.sql`, `controlplane/core/internal/repository/queries.sql.go`, `controlplane/core/internal/repository/queries_db.go`, `controlplane/core/internal/repository/queries_models.go`, `controlplane/core/internal/repository/exports.sql`, `controlplane/core/internal/application/queries.sql`, `controlplane/core/internal/application/queries.sql.go`, `controlplane/core/internal/application/queries_db.go`, `controlplane/core/internal/application/queries_models.go`, `controlplane/core/internal/application/exports.sql`, `controlplane/core/internal/request/queries.sql`, `controlplane/core/internal/request/queries.sql.go`, `controlplane/core/internal/request/queries_db.go`, `controlplane/core/internal/request/queries_models.go`, `controlplane/core/internal/account/queries_models.go`, `controlplane/core/internal/organisation/queries_models.go`, `controlplane/core/internal/binding/queries_models.go`, `controlplane/core/internal/keyring/queries_models.go`, `controlplane/core/internal/project/queries_models.go`, `controlplane/core/internal/broker/internal/broker/queries_models.go` | K-1 | The three migrations of "The database". Three new entries in `sqlc.yaml` with the options of the others. One query per statement that landscape §4 to §5, repository §4 to §7, application §3 to §9, and request §5.1 need, also the reads of `Members`, `CheckTargets`, `FindInProject`, `ProjectOf`, the group count of enrolled members, and the ON CONFLICT upsert of a draft. Exports exactly as the three specs list them. Lists of IDs use `= ANY`. Run `task generate` after K-1. It rewrites the models of every other capability too. |
| K-3 | `controlplane/core/internal/publicid/publicid.go` | none | Public API §6: the five kinds of "Contracts". |
| K-4 | `controlplane/keyring/keyring.go`, `controlplane/keyring/internal/signing/`, `controlplane/keyring/internal/keyfile/keyfile.go` | K-1 | Keyring §4, §5.4, §6, §6.2 for `GIT_CREDENTIAL`: text `git-credential`, AES-256-GCM, organisation scope required by `CreateKey`, `Encrypt` up to 8 KiB for this purpose only, `Decrypt` refuses it, the key file never holds it. |
| K-5 | `controlplane/core/internal/keyring/client.go`, `controlplane/core/internal/keyring/keyring.go`, `controlplane/core/internal/keyring/store.go` | K-1 | Keyring §7.2: `Encrypt` with `GIT_CREDENTIAL` creates the key of the organisation at its first call, through `createKey`. The forwarder of §7.3 stays limited to `AUTHENTICATOR`. The purpose text `git-credential`. |
| K-6 | `controlplane/core/internal/request/request.go` | K-2 | Request §5.1: `Find` with the signature of "Contracts", answering exactly as `Do` for a live record, and `REQUEST_ID_REUSED` through `apierror`. |
| K-7 | `controlplane/core/internal/access/access.go`, `controlplane/core/internal/access/allowed.go` | K-1, K-3 | Access §3, §7 with D-915: `resolveScope` parses `app_` and `lsc_` IDs and follows the chains; an unknown application or landscape ends in `not_found`; a `project_id` beside an application of another project ends in `not_found` (D-639). A landscape of another organisation than the `organisation_id` of the request ends in `not_found` (D-920). `Scope`, `Directory`, and `HoldsOnAnyProject` of "Contracts". A binding on a project counts on its applications. |
| K-8 | `controlplane/core/internal/landscape/landscape.go`, `controlplane/core/internal/landscape/service.go`, `controlplane/core/internal/landscape/groups.go` | K-2, K-3, K-6, K-7 | Landscape §3 rule of D-914, §4 `Members` and the functions of "Contracts", §5 for the six methods in scope, §6 failures. `CreateLandscape` and `CreateLandscapeGroup` inside `request.Do`. `SetLabels` and `UpdateLandscapeGroup` with etag. `ListLandscapes` returns name, labels, and deploy mode to every member, and the full state when `HoldsOnAnyProject(landscape.read)` (access §9, D-919). Groups list the count of enrolled members. Log IDs only. |
| K-9 | `controlplane/core/internal/repository/repository.go`, `controlplane/core/internal/repository/service.go`, `controlplane/core/internal/repository/url.go`, `controlplane/core/internal/repository/secret.go`, `controlplane/core/go.mod`, `controlplane/core/go.sum` | K-2, K-3, K-5, K-6, K-7 | Repository §3 to §7 without the rescan. `url.go`: the URL forms of §6 to the canonical URL. `secret.go`: the shapes of §7, at most 8 KiB. It parses SSH keys with `golang.org/x/crypto/ssh`, in the version that the issuer requires. `CreateCredential`: shape check, `request.Find`, `keyring.Client.Encrypt` with `GIT_CREDENTIAL`, the organisation of the project, and the credential ID as context, then the insert inside `request.Do`. `CreateRepository` returns the row of a known URL. `UpdateRepository` with etag and mask `credential_id`. Nothing returns or logs a secret, a ciphertext, a URL, or a name. |
| K-10 | `controlplane/core/internal/application/application.go`, `controlplane/core/internal/application/service.go`, `controlplane/core/internal/application/sources.go`, `controlplane/core/internal/application/graph.go`, `controlplane/core/internal/application/values.go`, `controlplane/core/internal/application/draft.go` | K-2, K-3, K-6, K-7, K-8, K-9 | Application §3 to §9: the whole service. `CreateApplication` validates first, then inside `request.Do` in one transaction writes the application, sources, rings, members, and edges and deletes the draft of the caller. `sources.go`: §6 with `repository.FindInProject`. `graph.go`: §7 with `landscape.CheckTargets`, 1 to 50 rings, one ring per target, no cycle, the broken rule named in the details. `values.go`: §8, `SaveValues` checks `values.edit` with `access.Allowed` (D-916). `draft.go`: §9. `UpdateApplication`, `ReplaceSources`, `ReplaceGraph` with etag. Log IDs only. |
| K-11 | `controlplane/core/core.go` | K-5, K-8, K-9, K-10 | Core §4 and §9: register `ApplicationService`, `RepositoryService`, and `LandscapeService` on the public port; fill `ApplicationProject` and `LandscapeOrganisation` of the Directory from `application.ProjectOf` and `landscape.OrganisationOf`; hand the keyring client to `repository`. The start check of access rules covers the new services. |

The waves run in this order:

1. K-1, K-3
2. K-2, K-4, K-5, K-7
3. K-6
4. K-8, K-9
5. K-10
6. K-11

7 test groups plus the largest wave of 4 make 11 agents, within the 20 of D-565.

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "applications-api",
  "checkout": "/Users/fkasper/src/github.com/konfidence-project/konfidence-v2",
  "plan": "/Users/fkasper/src/github.com/konfidence-project/konfidence-v2/docs/plans/10-applications-api.md",
  "scope": "core",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-exit",
      "cases": ["X-1"],
      "files": ["controlplane/core/applications_rest_test.go"],
      "specs": ["controlplane/core/internal/application/SPEC.md", "controlplane/core/internal/repository/SPEC.md", "controlplane/core/internal/landscape/SPEC.md", "docs/specs/public-api/SPEC.md"]
    },
    {
      "id": "G-application",
      "cases": ["AP-1", "AP-2", "AP-3", "AP-4", "AP-5", "AP-6", "AP-7", "AP-8", "AP-11"],
      "files": ["controlplane/core/application_test.go"],
      "specs": ["controlplane/core/internal/application/SPEC.md", "controlplane/core/internal/request/SPEC.md"]
    },
    {
      "id": "G-values",
      "cases": ["AP-9", "AP-10", "AP-12"],
      "files": ["controlplane/core/values_test.go"],
      "specs": ["controlplane/core/internal/application/SPEC.md", "controlplane/core/internal/access/SPEC.md"]
    },
    {
      "id": "G-repository",
      "cases": ["RP-1", "RP-2", "RP-3", "RP-4", "RP-5", "RP-6", "RP-7"],
      "files": ["controlplane/core/repository_test.go", "controlplane/core/keyring_fake_test.go"],
      "specs": ["controlplane/core/internal/repository/SPEC.md", "controlplane/core/internal/request/SPEC.md", "controlplane/keyring/SPEC.md"]
    },
    {
      "id": "G-landscape",
      "cases": ["LS-1", "LS-2"],
      "files": ["controlplane/core/landscape_test.go"],
      "specs": ["controlplane/core/internal/landscape/SPEC.md"]
    },
    {
      "id": "G-access",
      "cases": ["AC-1", "AC-2", "AC-3"],
      "files": ["controlplane/core/access_scope_test.go"],
      "specs": ["controlplane/core/internal/access/SPEC.md", "controlplane/core/internal/application/SPEC.md", "controlplane/core/internal/landscape/SPEC.md"]
    },
    {
      "id": "G-keyring",
      "cases": ["KR-1", "KR-2"],
      "files": ["controlplane/keyring/keyring_test.go"],
      "specs": ["controlplane/keyring/SPEC.md"]
    }
  ],
  "tasks": [
    {"id": "K-1", "files": ["proto/konfidence/application/", "proto/konfidence/repository/", "proto/konfidence/landscape/", "proto/konfidence/internal/keyring/v1/keyring_service.proto", "api/konfidence/", "platforms/kden-api/src/", "controlplane/core/internal/apidoc/openapi.json"], "dependsOn": [], "specs": ["controlplane/core/internal/application/SPEC.md", "controlplane/core/internal/repository/SPEC.md", "controlplane/core/internal/landscape/SPEC.md", "controlplane/keyring/SPEC.md", "docs/specs/public-api/SPEC.md", "controlplane/core/internal/access/SPEC.md"], "rules": "See plan row K-1 and the section Contracts."},
    {"id": "K-2", "files": ["controlplane/core/migrations/00019_landscape_create_tables.sql", "controlplane/core/migrations/00020_repository_create_tables.sql", "controlplane/core/migrations/00021_application_create_tables.sql", "controlplane/core/sqlc.yaml", "controlplane/core/internal/landscape/queries.sql", "controlplane/core/internal/landscape/queries.sql.go", "controlplane/core/internal/landscape/queries_db.go", "controlplane/core/internal/landscape/queries_models.go", "controlplane/core/internal/landscape/exports.sql", "controlplane/core/internal/repository/queries.sql", "controlplane/core/internal/repository/queries.sql.go", "controlplane/core/internal/repository/queries_db.go", "controlplane/core/internal/repository/queries_models.go", "controlplane/core/internal/repository/exports.sql", "controlplane/core/internal/application/queries.sql", "controlplane/core/internal/application/queries.sql.go", "controlplane/core/internal/application/queries_db.go", "controlplane/core/internal/application/queries_models.go", "controlplane/core/internal/application/exports.sql", "controlplane/core/internal/request/queries.sql", "controlplane/core/internal/request/queries.sql.go", "controlplane/core/internal/request/queries_db.go", "controlplane/core/internal/request/queries_models.go", "controlplane/core/internal/account/queries_models.go", "controlplane/core/internal/organisation/queries_models.go", "controlplane/core/internal/binding/queries_models.go", "controlplane/core/internal/keyring/queries_models.go", "controlplane/core/internal/project/queries_models.go", "controlplane/core/internal/broker/internal/broker/queries_models.go"], "dependsOn": ["K-1"], "specs": ["controlplane/core/internal/db/SPEC.md", "controlplane/core/internal/application/SPEC.md", "controlplane/core/internal/repository/SPEC.md", "controlplane/core/internal/landscape/SPEC.md", "controlplane/core/internal/request/SPEC.md"], "rules": "See plan row K-2 and the section The database."},
    {"id": "K-3", "files": ["controlplane/core/internal/publicid/publicid.go"], "dependsOn": [], "specs": ["docs/specs/public-api/SPEC.md"], "rules": "See plan row K-3."},
    {"id": "K-4", "files": ["controlplane/keyring/keyring.go", "controlplane/keyring/internal/signing/", "controlplane/keyring/internal/keyfile/keyfile.go"], "dependsOn": ["K-1"], "specs": ["controlplane/keyring/SPEC.md"], "rules": "See plan row K-4."},
    {"id": "K-5", "files": ["controlplane/core/internal/keyring/client.go", "controlplane/core/internal/keyring/keyring.go", "controlplane/core/internal/keyring/store.go"], "dependsOn": ["K-1"], "specs": ["controlplane/keyring/SPEC.md"], "rules": "See plan row K-5."},
    {"id": "K-6", "files": ["controlplane/core/internal/request/request.go"], "dependsOn": ["K-2"], "specs": ["controlplane/core/internal/request/SPEC.md"], "rules": "See plan row K-6."},
    {"id": "K-7", "files": ["controlplane/core/internal/access/access.go", "controlplane/core/internal/access/allowed.go"], "dependsOn": ["K-1", "K-3"], "specs": ["controlplane/core/internal/access/SPEC.md"], "rules": "See plan row K-7 and the section Contracts."},
    {"id": "K-8", "files": ["controlplane/core/internal/landscape/landscape.go", "controlplane/core/internal/landscape/service.go", "controlplane/core/internal/landscape/groups.go"], "dependsOn": ["K-2", "K-3", "K-6", "K-7"], "specs": ["controlplane/core/internal/landscape/SPEC.md", "controlplane/core/internal/access/SPEC.md", "controlplane/core/internal/request/SPEC.md"], "rules": "See plan row K-8."},
    {"id": "K-9", "files": ["controlplane/core/internal/repository/repository.go", "controlplane/core/internal/repository/service.go", "controlplane/core/internal/repository/url.go", "controlplane/core/internal/repository/secret.go", "controlplane/core/go.mod", "controlplane/core/go.sum"], "dependsOn": ["K-2", "K-3", "K-5", "K-6", "K-7"], "specs": ["controlplane/core/internal/repository/SPEC.md", "controlplane/core/internal/request/SPEC.md", "controlplane/keyring/SPEC.md"], "rules": "See plan row K-9."},
    {"id": "K-10", "files": ["controlplane/core/internal/application/application.go", "controlplane/core/internal/application/service.go", "controlplane/core/internal/application/sources.go", "controlplane/core/internal/application/graph.go", "controlplane/core/internal/application/values.go", "controlplane/core/internal/application/draft.go"], "dependsOn": ["K-2", "K-3", "K-6", "K-7", "K-8", "K-9"], "specs": ["controlplane/core/internal/application/SPEC.md", "controlplane/core/internal/access/SPEC.md", "controlplane/core/internal/request/SPEC.md"], "rules": "See plan row K-10."},
    {"id": "K-11", "files": ["controlplane/core/core.go"], "dependsOn": ["K-5", "K-8", "K-9", "K-10"], "specs": ["controlplane/core/SPEC.md", "controlplane/core/internal/access/SPEC.md"], "rules": "See plan row K-11."}
  ]
}
```

## Open questions

None.

Gate A confirmed that K-2 owns every query.

## Four findings of gate B follow later

### F-1: the request hash covers a credential secret without a key

- **Due:** before the first released version.
- **Problem:** `hashRequest` in `controlplane/core/internal/request/request.go` uses plain SHA-256 over the whole request. With a database dump, someone can test guesses for a weak secret offline. This weakens D-079.
- **Proposal:** change request spec §6, then use a keyed MAC for requests that carry a secret. Keep the secret in the hash. Otherwise a retry with another secret returns the first credential.

### F-2: the group list shows the enrolled count without `landscape.read`

- **Due:** with the enrolment of M3. Every count is 0 until then.
- **Problem:** `ListLandscapeGroups` returns `enrolled_member_count` to every member. A group over one landscape shows the enrolment state that `ListLandscapes` hides. The access spec and the landscape spec disagree.
- **Proposal:** return the count only to a caller with `landscape.read` on any project.

### F-3: some input rules exist only in Go

- **Due:** with the wizard, plan 11.
- **Problem:** public API spec §11 wants every input rule in the schema. The wizard cannot check these rules in its form:
  - one chart source with one path, and YAML files for values sources;
  - unique ring names, one ring per target, and edges that name existing rings;
  - the host and the form of a repository URL;
  - the App IDs of a GitHub App credential;
  - the level and scope of values;
  - the fields of an update mask.
- **Proposal:** add CEL rules where CEL can express them. Record an exemption in §11 for the cycle check, the YAML parse, and the shape of secrets.

### F-4: two inputs get a wrong answer

- **Due:** with the wizard, plan 11.
- **Partial update:** an update of only the description fails without a name, because the schema checks the whole resource. `UpdateApplication`, `UpdateLandscapeGroup`, and `UpdateProject` share this. Set `IGNORE_IF_ZERO_VALUE` on these fields, after a check that the handlers validate them on create.
- **NUL in a draft:** it probably ends in `internal`, because PostgreSQL rejects it in `jsonb`. Nobody reproduced this yet. Reproduce it, then refuse it with `INVALID_REQUEST`. Check the `text` columns too.
