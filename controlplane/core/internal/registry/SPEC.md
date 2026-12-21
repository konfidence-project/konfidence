# Registry entry specification

**Version:** 0.2.3 · **Status:** draft · **Decisions:** D-079, D-541, D-652, D-735, D-982, D-984, D-985, D-987. Also D-997, D-998, D-999, D-1005, D-1006, D-1009, D-1016, D-1018, D-1107
**Implementation plan:** none yet

The capability `registry` owns the registry entries of a project and picks the pull credential of each image reference.
Engineers and AI agents read it before they change an entry, the match, or the hand-over.
The package `konfidence.cloud/controlplane/core/internal/registry` implements it.
The builder pulls with these credentials as the [registries spec](../../../builder/internal/registry/SPEC.md) states.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/registry`.
"A client" means the UI, the Terraform provider, or any other caller of the public port.
"The worker" means the process of the builder (builder spec §2).

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Source registry | An OCI registry that the builder pulls images and charts from (D-989). |
| Registry entry | A host pattern, an optional login host, a username, and a token of one project (D-984, D-998, D-1006). |
| Pattern | The hosts and paths that a registry entry serves, such as `ghcr.io/acme` (section 6). |
| Login host | The host where a registry takes the login, when it differs from the registry, such as `gitlab.com` (D-1006). |
| Docker Hub host set | `docker.io`, `index.docker.io`, `registry-1.docker.io`, and `auth.docker.io`. They count as one host (D-985, D-997). |
| GitHub fallback | The credential of the chart repository for a pull from `ghcr.io` without a matching entry (D-984). |
| Job key | The throwaway HPKE key pair that the worker creates for one job (D-735). |
| Sealed token | A token that the keyring encrypted to the public job key. Only the worker opens it. |

## 3. A token goes to the keyring before a row names it, and leaves it only sealed

```text
client ── CreateRegistryEntry(project, pattern, username, token) ──► core chain (project.edit on project)
                         handler ── request.Find ── stored? ─► same entry, no keyring call
                         handler ── Encrypt(REGISTRY_CREDENTIAL, context = entry ID) ──► keyring
                                  ◄── ciphertext ──────────────────────────────────────────┘
                         InTx: request.Do ── registry.entry INSERT (pattern, username, ciphertext)
client ◄── the entry, never the token

worker ── GetPullCredentials(lease, references, public job key) ──► core
                         match each reference: entry, else GitHub fallback, else none
                         SealForWorker(ciphertext, public job key) ──► keyring
worker ◄── sealed tokens for matched references only
```

- `CreateRegistryEntry` MUST call the keyring before it opens its transaction (core rules: never inside a transaction).
- The core MUST store only the ciphertext. It MUST NOT hold the token after the call returns (D-079).
- A method of the public API MUST NOT return a token or a ciphertext.
- `Encrypt` MUST use the `REGISTRY_CREDENTIAL` key of the organisation of the project (keyring spec §4, D-998).

## 4. One table holds the registry entries

`registry.entry`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `project_id` | `uuid` | `NOT NULL`, references `project.project (id)` `ON DELETE RESTRICT` |
| `pattern` | `text` | `NOT NULL`, the normalised pattern of section 6 |
| `login_host` | `text` | `NOT NULL DEFAULT ''`, a host and an optional port, or empty (section 6) |
| `username` | `text` | `NOT NULL`, 1 to 255 characters |
| `ciphertext` | `bytea` | `NOT NULL`, the token as the keyring encrypted it |

- `(project_id, pattern)` MUST be unique (D-997).
- `registry` MUST own the schema `registry` with the table `entry`, and no other table.
- `registry.entry` MUST NOT be exported. Only this package reads a ciphertext.

## 5. RegistryEntryService serves the members of a project

```proto
package konfidence.registry.v1alpha1;

// proto/konfidence/registry/v1alpha1/registry_entry_service.proto
service RegistryEntryService {
  rpc ListRegistryEntries(ListRegistryEntriesRequest) returns (ListRegistryEntriesResponse);    // GET    …/projects/{project_id}/registryEntries
  rpc CreateRegistryEntry(CreateRegistryEntryRequest) returns (CreateRegistryEntryResponse);    // POST   …/projects/{project_id}/registryEntries
  rpc UpdateRegistryEntry(UpdateRegistryEntryRequest) returns (UpdateRegistryEntryResponse);    // PATCH  …/projects/{registry_entry.project_id}/registryEntries/{registry_entry.id}
  rpc DeleteRegistryEntry(DeleteRegistryEntryRequest) returns (DeleteRegistryEntryResponse);    // DELETE …/projects/{project_id}/registryEntries/{registry_entry_id}
}

message RegistryEntry {
  string id = 1;                                // rge_…, output only
  string project_id = 2;                        // prj_…
  string pattern = 3;                           // section 6, such as ghcr.io/acme
  string username = 4;                          // 1 to 255 characters, no colon
  string token = 5;                             // input only, never stored as plaintext, never returned
  google.protobuf.Timestamp update_time = 6;    // output only
  string etag = 7;                              // from version
  string login_host = 8;                        // optional, such as gitlab.com (D-1006)
}

message ListRegistryEntriesRequest { string organisation_id = 1; string project_id = 2; int32 page_size = 3; string page_token = 4; }
message ListRegistryEntriesResponse { repeated RegistryEntry registry_entries = 1; string next_page_token = 2; int32 total_size = 3; }
message CreateRegistryEntryRequest { string organisation_id = 1; string project_id = 2; RegistryEntry registry_entry = 3; string request_id = 4; }
message CreateRegistryEntryResponse { RegistryEntry registry_entry = 1; }
message UpdateRegistryEntryRequest { string organisation_id = 1; RegistryEntry registry_entry = 2; google.protobuf.FieldMask update_mask = 3; }
message UpdateRegistryEntryResponse { RegistryEntry registry_entry = 1; }
message DeleteRegistryEntryRequest { string organisation_id = 1; string project_id = 2; string registry_entry_id = 3; string etag = 4; }
message DeleteRegistryEntryResponse {}
```

| Method | Access rule | Extra rule |
| --- | --- | --- |
| `ListRegistryEntries` | `Permission{project.read, project_id}` | |
| `CreateRegistryEntry` | `Permission{project.edit, project_id}` | `request_id`, `request.Find` before the keyring (D-541) |
| `UpdateRegistryEntry` | `Permission{project.edit, registry_entry.project_id}` | etag, mask `pattern`, `login_host`, `username`, or `token` |
| `DeleteRegistryEntry` | `Permission{project.edit, project_id}` | etag optional (public API §8) |

- Every request MUST carry `organisation_id` beside the project, because the REST path names both (D-543).
- A list MUST order by `pattern`, then by `id`.
- The page Project settings › Registries shows the entries as web spec §9r states (D-1107).
- An update with `token` in its mask MUST call the keyring before its transaction, with the same context.
- An update without `token` in its mask MUST keep the stored ciphertext.
- A delete MUST NOT reach a build that already holds its sealed token. That build ends with the token it got.
- The core MUST NOT log a pattern, a username, or a token. It logs IDs only (D-652).

## 6. A pattern names a host, and optionally a path

```text
pattern = [ "*." ] host [ ":" port ] [ "/" path ]
```

- `host` MUST be a DNS name of at least two labels, or an IPv4 address. It MUST NOT be `localhost` (D-985).
- `*.` MUST stand only before the first label, and MUST precede at least two labels (D-997). It never comes with an IPv4 address.
- `port` MUST lie between 1 and 65535. `path` MUST follow the path grammar of an image reference.
- A pattern MUST NOT hold a scheme, a tag, a digest, or another `*`.
- The implementation MUST store the pattern in lowercase, without a trailing `/`.
- A pattern on a host of the Docker Hub host set MUST be stored with the host `docker.io`.

A reference matches a pattern when every rule holds:

- The host of the reference counts after the grammar of D-985, so `nginx` reads `docker.io/library/nginx`.
- The hosts MUST be equal. A `*` stands for exactly one label, so `*.acme.io` matches `a.acme.io`, not `a.b.acme.io`.
- The ports MUST be equal. A pattern without a port matches only a reference without a port.
- The path of the pattern MUST be a prefix of the path of the reference, in whole segments.
  `ghcr.io/acme` matches `ghcr.io/acme/api`, not `ghcr.io/acme-corp/api`.

The longest match wins (D-997):

1. The pattern with more path segments wins.
2. Among equal counts, an exact host wins over a `*.` host.

- Two patterns of one project never tie, because a pattern is unique per project.
- An entry with the host `docker.io` serves the whole Docker Hub host set, `auth.docker.io` included (D-997).
- The single-label `*` and the explicit port follow the kubelet credential provider, which has the same rules.
- These rules follow D-997 and D-1006.

A login host follows the same grammar, with fewer parts (D-1006):

- `login_host` MUST be empty, or a host and an optional port as in a pattern.
- It MUST NOT hold `*`, a path, or `localhost`.
- The implementation MUST store it in lowercase.
- A credential MAY reach the hosts that its pattern matches, and its login host. It MUST reach nothing else.

## 7. An entry keeps its token write-only

- `token` MUST hold 1 byte to 8 KiB, the limit of the keyring. A JSON key file of a cloud registry fits.
- `username` MUST NOT hold a colon or a control character, because a Basic login joins both with a colon.
- A create MUST carry `pattern`, `username`, and `token`.
- An entry whose host is `ghcr.io` MUST refuse a token that does not start with `ghp_` (D-998, D-1005).
  GitHub documents only the classic token for its registry. An entry for another host takes any token.
- An update that moves the pattern to the host `ghcr.io` MUST carry `token` in the same mask. The core cannot read the old token.
- A project MUST hold at most 50 entries (D-999). A create beyond them MUST fail.
- The create MUST take a transaction-scoped advisory lock on the project ID before it counts. Two creates at once then stay within 50.
- Saving MUST NOT test the token against the registry. The first build reports a failure (D-998).
- A retry with the same `request_id` MUST return the first entry. It calls the keyring no second time (request spec §5.1).

| Failure | Code | Reason |
| --- | --- | --- |
| a field breaks its rule, or a `ghcr.io` entry gets a token without `ghp_` | `invalid_argument` | `INVALID_REQUEST` |
| the pattern exists in the project after normalisation | `already_exists` | `REGISTRY_PATTERN_TAKEN`, declared by `registry` |
| the project already holds 50 entries | `failed_precondition` | `REGISTRY_ENTRY_LIMIT_REACHED`, declared by `registry` |
| the project or the entry does not exist or is unreadable | `not_found` | `NOT_FOUND` |
| the caller reads the project but lacks the permission | `permission_denied` | `PERMISSION_DENIED` |
| the etag is stale | `aborted` | `STALE_ETAG` |
| the request ID came before with another request | `failed_precondition` | `REQUEST_ID_REUSED` |

## 8. GetPullCredentials hands a build only the tokens its references need

```proto
// proto/konfidence/internal/builder/v1/builder_service.proto, served by release (D-999, D-1016)
rpc GetPullCredentials(GetPullCredentialsRequest) returns (GetPullCredentialsResponse);

message GetPullCredentialsRequest {
  string lease_token = 1;
  repeated string references = 2;   // images, oci:// charts, and OCM images, 1 to 1000
  bytes job_public_key = 3;         // the public job key, encoded as section 9 states
}
message GetPullCredentialsResponse { repeated PullCredential credentials = 1; }
message PullCredential {
  repeated string references = 1;   // the references of the request that this credential serves
  string pattern = 2;               // the hosts it may reach. ghcr.io for the GitHub fallback
  string username = 3;
  bytes sealed_token = 4;           // section 9
  string login_host = 5;            // the one more host it may reach, or empty
}
```

- `release` serves `BuilderService` and checks the lease (release spec §7a, D-1016). `registry` answers this method.
- The core MUST hand the function of `registry` to `release` as an interface at construction.
- The method MUST accept only the lease token of a `BuildRelease` job (internal API spec §6).
- The core MUST find the project through the build of the job and its application, never through the request.
- Each reference MUST get one credential, in this order:
  1. the entry of the project with the longest match (section 6),
  2. otherwise, for the host `ghcr.io`, the GitHub fallback of the table below,
  3. otherwise none. The worker then pulls without a credential.
- A reference without a credential MUST NOT appear in the response.
- One credential MUST appear once, with every reference that it serves.
- An entry of another project MUST NOT reach the build.
- The method MUST NOT write. A failed call leaves the build as it was.

The kind of the credential of the chart repository picks one path to `ghcr.io` (D-984, D-1005):

| Credential of the chart repository | Credential of the pull |
| --- | --- |
| Personal Access Token, `classic` | the token (repository spec §7) |
| GitHub App | an installation token of the App with `packages: read`, from `SealGitHubAppToken` (keyring spec §6.6, D-1018) |
| Personal Access Token, `fine-grained` | none |
| SSH key, or no credential | none |

- A denied pull with a credential MUST end the pull. It never tries again without one (D-984, D-987).
- A classic token without `read:packages` fails even a public pull (D-1005). The build names the scope (registries spec §9).
- `TODO(operator): verify before M2d` whether `ghcr.io` takes App installation tokens, and which username goes with each token (D-1005).

## 9. The keyring seals each token to the job key

- The core MUST call `SealForWorker` of the keyring once per credential of the response (keyring spec §6.5).
- An entry MUST use the purpose `REGISTRY_CREDENTIAL`, and the GitHub fallback the purpose `GIT_CREDENTIAL`.
- For a GitHub App, the core MUST call `SealGitHubAppToken` with `PACKAGES_READ` instead (keyring spec §6.6).
- `info` of the seal MUST be the text `konfidence.pull-credential.v1`, a line feed, and the public ID of the job.
- The worker MUST open each token with its private job key and the same `info`.
- The worker MUST keep the private job key and each token in memory only, for the job only.
- It MUST NOT write either to disk, to a log, to a command line, or into an error.

## 10. Conformance is tested through the public API and the builder service

| Outcome | Test |
| --- | --- |
| a token never comes back | create an entry, list as a Viewer, expect the pattern and username, and no token or ciphertext |
| the database holds no plaintext token | create an entry, expect the token in no column of the database |
| a Developer cannot add an entry | create one as a Developer, expect `permission_denied` |
| a pattern exists once per project | create `index.docker.io/acme`, then `docker.io/acme`, expect `REGISTRY_PATTERN_TAKEN` |
| a project holds at most 50 entries | create 50, then 2 at once, expect one `REGISTRY_ENTRY_LIMIT_REACHED` and 51 never |
| only a classic GitHub token fits a `ghcr.io` entry | create `ghcr.io/acme` with `github_pat_…` and with a token without prefix, expect `INVALID_REQUEST` twice |
| a login host never widens to other hosts | entry `registry.gitlab.com` with login host `gitlab.com`, expect both in the credential and no other host |
| a build gets only what its references need | two entries, references of one host, expect one credential |
| the longest pattern wins | entries `ghcr.io` and `ghcr.io/acme`, reference `ghcr.io/acme/api`, expect the token of `ghcr.io/acme` |
| a wildcard stops at one label | entry `*.acme.io`, expect a credential for `a.acme.io/x` and none for `a.b.acme.io/x` |
| an entry of another project never reaches a build | entry in project B, build in project A, expect no credential |
| the GitHub fallback uses a classic token | no entry, chart repository with a classic token, reference on `ghcr.io`, expect that token |
| a fine-grained token or an SSH key leads to an anonymous pull | the same with each, expect no credential |
| a sealed token opens only with its job key | open with the job key, expect the token. Open with another key, expect a failure |
| a finished build gets no more tokens | complete the job, call with its lease token, expect a refusal |
| the log names no token, pattern, or username | create, update, and hand over, expect none of them in the log |

## 11. Registry entries change safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Raise the limit of 50 entries | yes | Change section 7 and the check. |
| Add a credential kind, such as workload identity | yes | Add a column for the kind, and its hand-over to section 8. |
| Change the match rules | no | Existing entries then serve other references. Announce it, and list the affected entries first. |

## 12. Version 0.2.3 does not cover these cases

- Cloud workload identity. Amazon's registry stays unusable until it exists (D-998).
- Vault as a store of registry credentials (D-005, D-054, D-989).
- A login test of an entry at save (D-998).
- An audit entry for a change of an entry.
