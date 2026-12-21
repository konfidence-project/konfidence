# Repository specification

**Version:** 0.5.4 · **Status:** draft · **Decisions:** D-018, D-079, D-504, D-520, D-521, D-522, D-541, D-735. Also D-825, D-832, D-834, D-837, D-913, D-917, D-918, D-930, D-938. Also D-984, D-998, D-1005, D-1016, D-1018, D-1019, D-1021, D-1025 to D-1028, D-1035, D-1036, D-1257
**Implementation plan:** `docs/plans/10-applications-api.md`. Plan 12 adds the scan state, the scan tables, `ScanRepository`, and `ScannerService`.

The capability `repository` owns the Git repositories of a project and the credentials that read them.
Engineers and AI agents read this spec before they add a source, a credential, or a scan.
The package `konfidence.cloud/controlplane/core/internal/repository` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/repository`.
"A client" means the UI, the Terraform provider, or any other caller of the public port.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Repository | One Git repository on `github.com` that a project reads. The scanner scans it once per project (D-520). |
| Credential | A GitHub App, a Personal Access Token, or an SSH key that reads repositories of one project (D-504, D-832). |
| Secret | The private part of a credential: the App key, the token, or the SSH key. Only the keyring reads it (D-079). |
| Canonical URL | `github.com/<owner>/<name>` in lowercase, without a scheme, a user, or `.git`. |
| Token type | `classic` or `fine-grained` for a Personal Access Token, read from its prefix (D-998, D-1005). |
| Scan state | The outcome of the last scan of a repository, its failures in a row, and its next scan (D-1019). |
| Recorded tip | The commit of a ref that the last successful scan reported (scanner spec §2). |
| Recorded path state | The object ID of one configured path of one application at a recorded tip (D-1025). |

## 3. A secret goes to the keyring before any row names it

```text
UI ── CreateCredential(project, kind, metadata, secret) ──► core chain (application.edit on project)
                                     handler ── request.Find ── stored? ─► same credential, no keyring call
                                     handler ── Encrypt(GIT_CREDENTIAL, context = credential ID) ──► keyring
                                              ◄── ciphertext ──────────────────────────────────────────┘
                                     InTx: request.Do ── repository.credential INSERT (metadata, ciphertext)
UI ◄── credential ID, never the secret

scan job ── GetScan(job key) ──► core ── SealForWorker or SealGitHubAppToken (D-735, D-1018) ──► keyring
```

- `CreateCredential` MUST call the keyring before it opens its transaction (core rules: never inside a transaction).
- The core MUST store only the ciphertext. It MUST NOT hold the secret after the call returns (D-079, D-735).
- A method MUST NOT return a secret or a ciphertext. A credential answers with its metadata only.
- `Encrypt` MUST use the `GIT_CREDENTIAL` key of the organisation of the project (keyring spec §4, D-913).

## 4. Two tables hold repositories and credentials

`repository.repository`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `project_id` | `uuid` | `NOT NULL`, references `project.project (id)` `ON DELETE RESTRICT` |
| `url` | `text` | `NOT NULL`, the canonical URL |
| `credential_id` | `uuid` | references `repository.credential (id)`. `NULL` reads a public repository |
| `next_scan_at` | `timestamptz` | `NOT NULL DEFAULT now()`, when the sweep next starts a scan |
| `scan_started_at` | `timestamptz` | the start of the last scan whose result the core recorded |
| `scanned_at` | `timestamptz` | the end of the last successful scan |
| `failures` | `integer` | `NOT NULL DEFAULT 0`, failed scans in a row |
| `last_error` | `repository.scan_error` | the code of the last failure. `NULL` after a success |
| `last_error_param` | `text` | the ref, the limit, or the path of the last failure, at most 1 KiB |
| `failure_notified` | `boolean` | `NOT NULL DEFAULT false`, set at the third failure in a row (D-1021) |
| `scan_job_id` | `uuid` | the job `ScanRepository` that the core enqueued last. No foreign key, because the broker deletes old jobs |

- `(project_id, url)` MUST be unique. Two applications of a project share one repository and one scan (D-520).
- `repository.scan_error` MUST hold `CREDENTIAL_REFUSED`, `REPOSITORY_NOT_FOUND`, `NO_MATCHING_REF`, `LIMIT_EXCEEDED`, `UNSUPPORTED_PATH`, and `INTERNAL`.
- Only `repository` MUST write the scan columns (D-1019).

`repository.ref_tip`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `repository_id` | `uuid` | `NOT NULL`, references `repository.repository (id)` `ON DELETE CASCADE` |
| `ref` | `text` | `NOT NULL`, the branch or the tag pattern of a source |
| `matched_ref` | `text` | `NOT NULL`, the branch, or the tag that matched the pattern |
| `commit_sha` | `text` | `NOT NULL`, 40 or 64 lowercase hex digits |

- `(repository_id, ref)` MUST be unique.

`repository.path_state`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `application_id` | `uuid` | `NOT NULL`, references `application.application (id)` `ON DELETE RESTRICT` (db spec §9, D-1257) |
| `repository_id` | `uuid` | `NOT NULL`, references `repository.repository (id)` `ON DELETE CASCADE` |
| `ref` | `text` | `NOT NULL`, the branch or the tag pattern of the source |
| `path` | `text` | `NOT NULL`, a configured path of the source |
| `object_id` | `text` | the Git object ID. `NULL` means "missing" |
| `commit_sha` | `text` | `NOT NULL`, the tip at which the scan read it |

- `(application_id, repository_id, ref, path)` MUST be unique.
- Deleting an application MUST first delete its path states through a function of `repository` (D-1257).
- The rows of an application MUST hold its own state. A new application has none, even on a path that another application reads (D-1025).

`repository.credential`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `project_id` | `uuid` | `NOT NULL`, references `project.project (id)` `ON DELETE RESTRICT` |
| `name` | `text` | `NOT NULL`, 1 to 63 characters, unique per project |
| `kind` | `repository.credential_kind` | `NOT NULL`, `GITHUB_APP`, `PERSONAL_ACCESS_TOKEN`, or `SSH_KEY` |
| `github_app_id` | `bigint` | `NOT NULL` for `GITHUB_APP` only |
| `github_installation_id` | `bigint` | `NOT NULL` for `GITHUB_APP` only |
| `token_type` | `repository.token_type` | `NOT NULL` for `PERSONAL_ACCESS_TOKEN` only: `CLASSIC` or `FINE_GRAINED` |
| `ciphertext` | `bytea` | `NOT NULL`, the secret as the keyring encrypted it |

- `exports.sql` MUST grant `id`, `project_id`, and `url` of `repository.repository`.
- `repository.credential` MUST NOT be exported. The scan handler and `registry` get a credential through a function of `repository`.
- `repository` MUST read the sources of an application from the exported columns of `application.source`, in its own SQL (D-1025).
  It MUST NOT import `application`, which imports `repository`.
- `repository.ref_tip` and `repository.path_state` MUST NOT be exported. `release` gets the commits of a build from `StartBuild` arguments.

```go
// PullSecret returns the credential of the repository for the GitHub fallback of registry entry spec §8.
// A repository without a credential returns ok == false.
func PullSecret(ctx context.Context, q db.Reader, repositoryID uuid.UUID) (s Secret, ok bool, err error)

type Secret struct {
	CredentialID uuid.UUID
	Kind         CredentialKind
	TokenType    TokenType // set for a Personal Access Token only
	Ciphertext   []byte    // as the keyring encrypted it under GIT_CREDENTIAL
}
```

## 5. RepositoryService serves the members of a project

```proto
package konfidence.repository.v1alpha1;

// proto/konfidence/repository/v1alpha1/repository_service.proto
service RepositoryService {
  rpc ListRepositories(ListRepositoriesRequest) returns (ListRepositoriesResponse);  // GET   …/projects/{project_id}/repositories
  rpc CreateRepository(CreateRepositoryRequest) returns (CreateRepositoryResponse);  // POST  …/projects/{project_id}/repositories
  rpc UpdateRepository(UpdateRepositoryRequest) returns (UpdateRepositoryResponse);  // PATCH …/projects/{project_id}/repositories/{repository.id}
  rpc ListCredentials(ListCredentialsRequest) returns (ListCredentialsResponse);     // GET   …/projects/{project_id}/credentials
  rpc CreateCredential(CreateCredentialRequest) returns (CreateCredentialResponse);  // POST  …/projects/{project_id}/credentials
  rpc ScanRepository(ScanRepositoryRequest) returns (ScanRepositoryResponse);        // POST  …/projects/{project_id}/repositories/{repository_id}:scan
}

message Repository {
  string id = 1; string project_id = 2; string url = 3; string credential_id = 4; string etag = 5;
  ScanState scan_state = 6;         // output only (D-1019)
}

message ScanState {
  ScanStatus status = 1;
  google.protobuf.Timestamp scanned_at = 2;    // the end of the last successful scan
  google.protobuf.Timestamp next_scan_at = 3;
  int32 failures = 4;                          // failed scans in a row
  ScanError error = 5;                         // set when the last scan failed
  string error_param = 6;                      // the ref, the limit, or the path of error
}
enum ScanStatus {
  SCAN_STATUS_UNSPECIFIED = 0;
  SCAN_STATUS_NEVER_SCANNED = 1;
  SCAN_STATUS_SCANNED = 2;                     // the last scan succeeded
  SCAN_STATUS_FAILING = 3;                     // the last scan failed, fewer than 3 in a row
  SCAN_STATUS_SLOWED = 4;                      // 3 or more failures in a row, the interval grows
  SCAN_STATUS_SCANNING = 5;                    // the job of scan_job_id waits or runs (D-1032)
}
enum ScanError {
  SCAN_ERROR_UNSPECIFIED = 0;
  SCAN_ERROR_CREDENTIAL_REFUSED = 1;
  SCAN_ERROR_REPOSITORY_NOT_FOUND = 2;
  SCAN_ERROR_NO_MATCHING_REF = 3;
  SCAN_ERROR_LIMIT_EXCEEDED = 4;
  SCAN_ERROR_UNSUPPORTED_PATH = 5;
  SCAN_ERROR_INTERNAL = 6;
}
message ScanRepositoryRequest { string organisation_id = 1; string project_id = 2; string repository_id = 3; }
message ScanRepositoryResponse { Repository repository = 1; }
message Credential {
  string id = 1;                    // crd_…, output only
  string project_id = 2;
  string name = 3;
  CredentialKind kind = 4;
  int64 github_app_id = 5;
  int64 github_installation_id = 6;
  string etag = 7;
  TokenType token_type = 8;         // output only, for a Personal Access Token
}

enum TokenType {
  TOKEN_TYPE_UNSPECIFIED = 0;
  TOKEN_TYPE_CLASSIC = 1;           // ghp_…
  TOKEN_TYPE_FINE_GRAINED = 2;      // github_pat_…
}
message CreateCredentialRequest {
  string project_id = 1;
  Credential credential = 2;
  string secret = 3;                // input only, never stored as plaintext, never returned
  string request_id = 4;
  string organisation_id = 5;       // for the REST path (D-543)
}
```

| Method | Access rule | Extra rule |
| --- | --- | --- |
| `ListRepositories`, `ListCredentials` | `Permission{project.read, project_id}` | |
| `CreateRepository` | `Permission{application.edit, project_id}` | returns the existing row for a known URL, no `request_id` (D-918) |
| `UpdateRepository` | `Permission{application.edit, project_id}` | etag, mask `credential_id` only |
| `CreateCredential` | `Permission{application.edit, project_id}` | `request_id`, `request.Find` before the keyring (D-541, D-917) |
| `ScanRepository` | `Permission{application.edit, project_id}` | none: a second press finds the waiting scan (D-1027, D-1028) |

- Every request MUST carry `organisation_id` beside `project_id`, because the REST path names both (D-543).
- A Developer creates credentials and repositories, because the wizard creates them in place (D-825).
- The core MUST NOT log a URL, a credential name, or a secret. It logs IDs only (D-652).

## 6. A repository lives on github.com and is known once per project

- `CreateRepository` MUST accept `https://github.com/<owner>/<name>`, with or without `.git`, and `git@github.com:<owner>/<name>.git`.
- It MUST store the canonical URL. Every other host MUST answer `INVALID_REQUEST` (D-504).
- A second create with the same canonical URL in the project MUST return the first repository and change nothing.
- `credential_id` MUST name a credential of the same project. Another one MUST answer `not_found`.
- The schema MUST hold the URL forms and the rule on the two App IDs (D-930, public API spec §11).
- A change of the credential MUST apply to every application that reads the repository (D-938).
- A change of the credential MUST start a scan of the repository at once (scanner spec §10).

## 6a. The scan state follows each recorded scan

```go
// ScanStates returns the scan state of each repository, for the sources of GetApplication.
// The broker reads the job of scan_job_id, for SCANNING.
func ScanStates(ctx context.Context, q db.Reader, b *broker.Broker, repositoryIDs []uuid.UUID) (map[uuid.UUID]ScanState, error)
```

- `ScanRepository` MUST start a scan with the priority Interactive, whatever `next_scan_at` holds (scanner spec §10).
- If a scan of the repository waits, `ScanRepository` MUST raise it through `broker.Raise` and enqueue no second one (D-1028).
- `UpdateRepository` with a new `credential_id` MUST start a scan as `ScanRepository` does, in its transaction.
- A success MUST set `scanned_at`, `failures` to 0, `last_error` to `NULL`, and `failure_notified` to false.
- The end of a scan MUST be the time at which the core records `RecordScan` (D-1036).
- A success MUST set `next_scan_at` to the end of the scan plus 3 min (D-018).
- A failure MUST add 1 to `failures` and store the code and its parameter.
- A failure MUST set `next_scan_at` to its end plus 3 min × 2^max(0, `failures` − 2), at most 1 h (D-521).
  The third failure in a row waits 6 min, the fourth 12 min.
- The third failure in a row MUST set `failure_notified`. Plan 12 enqueues no notifier job (D-1021).
- Every enqueue of `ScanRepository` MUST store the ID of the job in `scan_job_id`. `broker.Raise` takes that ID (D-1028).
- `ScanStatus` MUST be `SCANNING` while the job of `scan_job_id` is `available` or `leased`. `ScanStates` reads it through `broker.Get`.
- Otherwise `ScanStatus` MUST follow the columns: no `scan_started_at` is `NEVER_SCANNED`, no `last_error` is `SCANNED`.
  A `last_error` with fewer than 3 failures is `FAILING`, otherwise `SLOWED`.
- `ScanState` MUST NOT carry a text. The UI writes the text of each code (scanner spec §10).
- `GetApplication` MUST fill the scan state of each source through `ScanStates` (application spec §5).

## 7. A credential keeps its secret write-only

- `CreateCredential` MUST check the shape of the secret before it calls the keyring.
- A GitHub App MUST carry a PEM private key, an App ID, and an installation ID.
- An SSH key MUST be an OpenSSH or PEM private key without a passphrase.
- A Personal Access Token MUST be 1 to 255 printable characters.
- A Personal Access Token MUST get its token type at create (D-998). `ghp_` means classic, and `github_pat_` means fine-grained.
  GitHub documents both prefixes in "About authentication to GitHub".
- A Personal Access Token with another prefix MUST answer `INVALID_REQUEST` at create (D-1005).
- Only a classic token serves the GitHub fallback of a pull from `ghcr.io` (registry entry spec §8, D-984).
- A secret MUST hold at most 8 KiB, the limit of the keyring (D-913).
- A retry with the same `request_id` MUST return the first credential and call the keyring no second time.
  The handler calls `request.Find` before the keyring (request spec §5.1, D-917).
- Two retries at the same moment MAY both call the keyring. Only the first credential MUST remain.
- No method changes a secret in version 0.1.0. A person creates a new credential and points the repository at it.

| Failure | Code | Reason |
| --- | --- | --- |
| a field or a secret breaks its rule, or the host is not `github.com` | `invalid_argument` | `INVALID_REQUEST` |
| the name of a credential is taken in the project | `already_exists` | `CREDENTIAL_NAME_TAKEN`, declared by `repository` |
| the repository or credential does not exist or is unreadable | `not_found` | `NOT_FOUND` |
| the caller reads the project but lacks the permission | `permission_denied` | `PERMISSION_DENIED` |
| the etag is stale | `aborted` | `STALE_ETAG` |
| the request ID came before with another request | `failed_precondition` | `REQUEST_ID_REUSED` |

## 8. Conformance is tested through the public API

| Outcome | Test |
| --- | --- |
| two applications share one repository | create the same URL twice in its HTTPS and SSH form, expect one repository |
| a host other than GitHub is refused | create `gitlab.com/a/b`, expect `INVALID_REQUEST` |
| a secret never comes back | create a credential, list credentials, expect no secret and no ciphertext in the answer |
| the database holds no plaintext | create a token credential, expect the token in no column of the database |
| a stored secret opens for its credential | create a credential, open the stored ciphertext in the test keyring with the ID of the credential, expect the secret |
| a repository keeps its credential | create a repository with a credential, list repositories, expect the ID of the credential |
| a GitHub App keeps its two IDs | create an App credential, list credentials, expect both IDs |
| a token shows whether it is classic | create a `ghp_…` and a `github_pat_…` token, list credentials, expect `CLASSIC` and `FINE_GRAINED` |
| a token of unknown kind is refused | create a token without either prefix, expect `INVALID_REQUEST` and no credential |
| a credential of another project stays hidden | create and update a repository with its ID, expect `not_found` and no change |
| a retried create calls the keyring once | create twice with one `request_id`, expect one credential and one keyring call |
| a Viewer cannot add a credential | create one as a Viewer, expect `permission_denied` |
| a new credential rescans at once | point a failing repository at a new credential, expect a scan within one sweep |
| a broken credential names its cause | scan with a refused token, expect `FAILING` with `CREDENTIAL_REFUSED` on the repository and the source |
| three failures slow the scans down | fail three scans, expect `SLOWED` and `next_scan_at` 6 min after the third |
| "Scan now" on a slowed repository scans at once | press it, expect a scan within seconds and `SCANNED` with 3 min to the next |
| a second press starts no second scan | press twice while a scan waits, expect one waiting scan of priority Interactive |
| a Viewer cannot start a scan | call `ScanRepository` as a Viewer, expect `permission_denied` |
| the log names no secret | create every kind, expect no secret, URL, or name in the log |

## 9. A repository changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add another Git host | yes | Add its URL forms here and its scan rules to the scanner spec. |
| Add a credential kind | yes | Add its secret shape to section 7 and its hand-over to scanner spec §9. |
| Rotate the secret of a credential in place | no | Specify the rotation with the keyring first (D-733). |

## 10. Version 0.5.0 does not cover these cases

- Deleting a repository or a credential while a source names it.
- Rotating the secret of a credential.
- The notifier job at the third failure. P5c adds it (D-1021).
- Webhook endpoints and their secrets (D-503). A slice of their own adds them (D-1020).
