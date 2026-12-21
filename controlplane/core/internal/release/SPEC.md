# Release specification

**Version:** 0.1.3 · **Status:** draft · **Decisions:** D-032, D-495, D-502, D-508, D-761, D-905, D-906, D-911. Also D-974 to D-980, D-990 to D-996, D-1001, D-1008
**Implementation plan:** plan 12 builds sections 4 and 5 in part (D-990). M2a builds the rest.

The capability `release` owns every build and every release of an application, one row per release number.
Engineers and AI agents read this spec before they start a build, change its state, or show a release.
The package `konfidence.cloud/controlplane/core/internal/release` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/release`.
"A client" means the UI, `kden`, the Terraform provider, or any other caller of the public port.
"A caller" means another package of the core: the scan handler, the builder and signer handlers, `blob`, and `slot`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Release row | One row per release number of an application. It carries the build and, once signed, the release (D-974). |
| Build | A release row in the state `building`. Its job `BuildRelease` carries the ID of the row. |
| Release | A release row in the state `released`. History and promotion see only these rows (D-974). |
| Release number | The number of a row within its application. It never repeats, and a gap stays a gap (D-495). |
| Counter | The row that hands out the next release number of one application (D-990). |
| Commit row | One commit that gave a release: repository, ref, commit SHA, and the signed-commit mark (D-977). |
| Signed-commit mark | `unchecked`, `unsigned`, or `signed` with the account of the key (D-761, D-990). |
| Build record | The chart, images, source values, Kubernetes version, image mode, and release hash of a build, as one protobuf value (D-994). |
| Envelope | The signed DSSE envelope of the release manifest. It lives as a blob in the bundle store (D-976). |
| Trigger | What started a build: a scan, or a person through `CreateRelease` (D-994). |
| Removed bundle | A release whose bundle the lifecycle job removed. The row stays (blob spec §9). |
| Kept by hand | A release that a person keeps on the page Bundle store (D-975). |

## 3. A row moves from build start to release

```text
RecordScan or CreateRelease ──► StartBuild: next number, row building, commit rows, job BuildRelease
builder ── ResolveBuild(pins) ──► core computes the release hash
   released hash with its bundle ──► row deleted, commits move to that release, job done
   hash of a row in building or signing ──► attempt fails, the jobs backoff retries it
builder ── ConfirmUpload, FinishBuild ──► row signing, build record, references, job SignRelease
signer ── FinishRelease ──► row released: manifest digest, envelope, keyset, release time
broker kills BuildRelease ──► hook: row failed, public message copied
RetryJob of that job ──► hook: row building again
```

| From | Event | To | Section |
| --- | --- | --- | --- |
| none | `StartBuild` | `building` | 5 |
| `building` | `ResolveBuild` matches a released hash | row deleted | 6 |
| `building` | `ResolveBuild` matches a row in `building` or `signing` | `building`, the attempt fails | 6 |
| `building` | `FinishBuild` | `signing` | 6 |
| `signing` | `FinishRelease` | `released` | 6 |
| `building` | the broker kills `BuildRelease` | `failed` | 7 |
| `failed` | `RetryJob` of `BuildRelease` | `building` | 7 |

- A row MUST NOT leave the state `released`. Released rows stay forever (D-980).
- Only the lifecycle job removes the bundle of a release. The row and its commits stay (blob spec §9).

## 4. Three tables hold counters, rows, and commits

Every table carries the common columns of db spec §7. Every table whose rows change carries `version`.

```sql
CREATE TYPE release.state AS ENUM ('building', 'signing', 'released', 'failed');
CREATE TYPE release.trigger AS ENUM ('scan', 'person');
CREATE TYPE release.signature AS ENUM ('unchecked', 'unsigned', 'signed');
```

`release.counter`, plan 12:

| Column | Type | Constraint |
| --- | --- | --- |
| `application_id` | `uuid` | `NOT NULL`, unique, references `application.application (id)` `ON DELETE RESTRICT` |
| `last_number` | `bigint` | `NOT NULL`, `CHECK (last_number >= 1)` |

`release.release`:

| Column | Type | Constraint | Slice |
| --- | --- | --- | --- |
| `organisation_id` | `uuid` | `NOT NULL`, references `organisation.organisation (id)` | plan 12 |
| `project_id` | `uuid` | `NOT NULL`, references `project.project (id)` | plan 12 |
| `application_id` | `uuid` | `NOT NULL`, references `application.application (id)` `ON DELETE RESTRICT` | plan 12 |
| `number` | `bigint` | `NOT NULL`, `CHECK (number >= 1)`, unique with `application_id` | plan 12 |
| `state` | `release.state` | `NOT NULL` | plan 12 |
| `trigger` | `release.trigger` | `NOT NULL` | plan 12 |
| `started_by` | `uuid` | the account of a person. `NOT NULL` exactly when `trigger` is `person` | plan 12 |
| `release_hash` | `bytea` | `CHECK (length(release_hash) = 32)`. Set by `ResolveBuild` | M2a |
| `record` | `bytea` | the build record, deterministic protobuf. Set by `FinishBuild` | M2a |
| `failure_message` | `text` | the public message of the attempt that killed the job, at most 2 KiB | M2a |
| `manifest_digest` | `bytea` | `CHECK (length(manifest_digest) = 32)`, the SHA-256 of the manifest payload (D-906) | M2a |
| `envelope_blob_id` | `bigint` | references `blob.blob (id)` `ON DELETE RESTRICT`. The current envelope (D-976) | M2a |
| `keyset_id` | `uuid` | references `keyset.keyset (id)`. The keyset of the current envelope | M2a |
| `kept_by_hand` | `boolean` | `NOT NULL DEFAULT false` (D-975) | M2a |
| `bundle_removed_at` | `timestamptz` | set once by the lifecycle job | M2a |
| `released_at` | `timestamptz` | set by `FinishRelease`, for display only (D-994) | M2a |

- `created_at` MUST hold the build start. The manifest field `created_at` MUST carry this value (D-994).
- A row in `signing` MUST hold `release_hash` and `record`. A CHECK constraint MUST enforce it.
- A row in `released` MUST also hold `manifest_digest`, `envelope_blob_id`, `keyset_id`, and `released_at`.
- `(application_id, release_hash)` MUST be unique among rows in `building`, `signing`, or `released` without `bundle_removed_at`.
- That partial unique index backs the match of section 6. Failed rows and removed bundles stay outside it (D-991).
- An index on `(application_id, state, number DESC)` MUST serve the lists of section 8 and the cleanup of section 9.

`release.commit`, plan 12:

| Column | Type | Constraint |
| --- | --- | --- |
| `release_id` | `uuid` | `NOT NULL`, references `release.release (id)` `ON DELETE CASCADE` |
| `repository_id` | `uuid` | `NOT NULL`, references `repository.repository (id)` `ON DELETE RESTRICT` |
| `ref` | `text` | `NOT NULL`, the branch, or the tag that matched the tag pattern |
| `commit_sha` | `text` | `NOT NULL`, 40 or 64 lowercase hex digits |
| `signature` | `release.signature` | `NOT NULL DEFAULT 'unchecked'` |
| `signed_by` | `uuid` | the account whose key verified the signature. `NOT NULL` exactly when `signature` is `signed` |

- `(release_id, repository_id, ref, commit_sha)` MUST be unique. A repeated commit adds no second row.
- `created_at` of a commit row records when the commit joined the release (D-977).
- Plan 12 MUST write every commit row with `unchecked` (D-990). M2c writes the mark through `FinishBuild` (D-761).

`exports.sql` MUST grant these columns:

| Table | Columns | Reader |
| --- | --- | --- |
| `release.release` | `id`, `organisation_id`, `project_id`, `application_id`, `number`, `state`, `kept_by_hand`, `bundle_removed_at`, `envelope_blob_id`, `manifest_digest`, `created_at` | `blob`, `slot`, `registry` |

- `registry` MUST find the application and the project of a build through this export (registry entry spec §8).
  The job `BuildRelease` names the release row, and the row names both.

## 5. StartBuild creates a build in the transaction of its cause

```go
// StartBuild takes the next number of the application and writes the row in building,
// its commit rows, and the job BuildRelease, all in tx.
func (r *Releases) StartBuild(ctx context.Context, tx db.Tx, in StartBuild) (Build, error)

type StartBuild struct {
	Organisation, Project, Application uuid.UUID
	Commits   []Commit  // one per source; equal entries collapse
	Trigger   Trigger   // TriggerScan or TriggerPerson
	StartedBy uuid.UUID // the account for TriggerPerson, uuid.Nil for TriggerScan
}

type Commit struct {
	Repository uuid.UUID
	Ref        string
	SHA        string
}

type Build struct {
	ID     uuid.UUID
	Number int64
}
```

- `StartBuild` MUST run in the transaction of its caller (layout spec §6, D-289).
- It MUST take the number with one statement on `release.counter`: insert 1, or add 1 on conflict, and return the value.
- The counter MUST never go down. A deleted row leaves its number unused (D-990).
- It MUST insert the row in `building`, then one commit row per distinct commit.
- It MUST enqueue `BuildRelease` with the ID of the row, scoped down to the application (jobs spec §6).
- A build of the trigger `person` MUST carry the priority Interactive (builder spec §4). A scan keeps Normal.
- It MUST refuse an empty commit list and a `StartedBy` that does not match the trigger.
- Plan 12 enqueues `BuildRelease` before any builder runs. The job waits in `builds` and uses no attempt (D-990).

## 6. The builder and the signer move a row forward

`ResolveBuild` (builder spec §4) receives the pins of a build:

1. It MUST lock the counter row of the application with `FOR UPDATE`, so two builds of one hash meet in order.
2. It MUST compute the hash of builder spec §9 from the pins and the image mode of the build (D-1008).
3. It MUST compare the hash with every other row of the application.

| Match | Result |
| --- | --- |
| a row in `released` without `bundle_removed_at` | The build deletes its own row and moves its commit rows to that release. It completes `BuildRelease`. |
| a row in `building` or `signing` | The attempt fails with `aborted`, and the public message names that release number. The jobs backoff retries it. |
| a row in `failed`, a removed bundle, or no row | `ResolveBuild` stores the hash on the row and returns it. |

- A deleted row MUST leave its number as a gap. `GetRelease` and the filter `number` then find nothing (D-991).
- A moved commit row MUST keep its signed-commit mark, and MUST NOT repeat a row that the release already holds.
- A match on a row in `building` or `signing` happens, although the scan compares path states first.
  The scan compares paths, and the hash compares content. `CreateRelease` during a scan build of the same commits gives two builds of one content.
  A row also stays in `signing` after its build job completed.
- A removed bundle never matches. A revert to old content therefore builds a new release (D-991).
- A switch of the image mode of the project changes the hash. The next build then gives a new release for unchanged content.

`FinishBuild` (blob spec §8) MUST, in one transaction:

- move the row from `building` to `signing`, and store the build record,
- write the signed-commit mark of each commit row, once M2c checks signatures,
- link the blobs, enqueue `SignRelease`, and complete `BuildRelease` (D-555).

`FinishRelease` (signer spec §9) MUST answer `aborted` when the keyset of the signature is no longer current (D-1001).
The signer then signs again with the current keyset. Otherwise `FinishRelease` MUST, in one transaction:

- move the row from `signing` to `released`,
- store `manifest_digest`, `envelope_blob_id`, `keyset_id`, and `released_at = now()`,
- complete `SignRelease`.

The package exports these write functions for `blob`. Each runs in the transaction of its caller:

```go
func (r *Releases) MarkBundleRemoved(ctx context.Context, tx db.Tx, release uuid.UUID) error
func (r *Releases) SetKeptByHand(ctx context.Context, tx db.Tx, release uuid.UUID, kept bool) error
func (r *Releases) SwitchEnvelope(ctx context.Context, tx db.Tx, release uuid.UUID, envelope int64, keyset uuid.UUID) error
func (r *Releases) DeleteFailedBuilds(ctx context.Context, tx db.Tx, application uuid.UUID, keep int) ([]uuid.UUID, error)
```

- `SetKeptByHand` MUST refuse a row that is not `released`, with `failed_precondition`.
- `SwitchEnvelope` serves `PublishKeyset` (signer spec §8). It MUST return the old envelope ID, so `blob` sets its collection time.
- `DeleteFailedBuilds` MUST delete the failed rows of the application beyond the newest `keep` by number (section 9).

## 7. A hook of the broker marks a failed build

The core registers a hook for `BuildRelease` with the broker (jobs spec §10.1, D-992).

| Broker event | Hook action |
| --- | --- |
| the job dies: give up, last attempt failed, or last lease expired | set the row to `failed` and copy the public message of that attempt |
| `RetryJob` revives the job | set the row back to `building` and clear `failure_message` |

- The hook MUST run in the transaction of the broker. A failed hook rolls the event back.
- The hook MUST change only a row in the expected state. For any other row, it does nothing.
- A missing row MUST NOT fail the death of a job. The row may have matched a release, or the cleanup removed it.
- `failure_message` MUST hold only the public message (jobs spec §7.2). It stays after the job leaves the table.

## 8. ReleaseService serves the members of a project

```proto
package konfidence.release.v1alpha1;

// proto/konfidence/release/v1alpha1/release_service.proto
service ReleaseService {
  rpc ListReleases(ListReleasesRequest) returns (ListReleasesResponse);    // GET  …/projects/{project_id}/applications/{application_id}/releases
  rpc GetRelease(GetReleaseRequest) returns (GetReleaseResponse);          // GET  …/projects/{project_id}/applications/{application_id}/releases/{release_id}
  rpc CreateRelease(CreateReleaseRequest) returns (CreateReleaseResponse); // POST …/projects/{project_id}/applications/{application_id}/releases
}

message Release {
  string id = 1;                                // rel_…, output only
  string application_id = 2;                    // app_…
  uint64 number = 3;
  State state = 4;                              // BUILDING, SIGNING, RELEASED, or FAILED
  string failure_message = 5;                   // FAILED only
  Trigger trigger = 6;                          // SCAN or PERSON
  string started_by = 7;                        // acc_…, PERSON only
  repeated Commit commits = 8;
  string release_hash = 9;                      // sha256:…, once resolved
  ChartPin chart = 10;                          // from SIGNING on
  repeated ImagePin images = 11;                // from SIGNING on
  string kubernetes_version = 12;
  string manifest_digest = 13;                  // RELEASED only
  bool bundle_removed = 14;
  bool kept_by_hand = 15;
  google.protobuf.Timestamp create_time = 16;   // the build start
  google.protobuf.Timestamp release_time = 17;  // RELEASED only
}

message Commit {
  string repository_id = 1;                     // rep_…
  string ref = 2;
  string sha = 3;
  Signature signature = 4;                      // UNCHECKED, UNSIGNED, or SIGNED
  string signed_by = 5;                         // acc_…, SIGNED only
}

message ChartPin { string name = 1; string version = 2; string digest = 3; }
message ImagePin { string reference = 1; string digest = 2; bool from_source = 3; }
```

| Method | Access rule | Extra rule |
| --- | --- | --- |
| `ListReleases` | `Permission{application.read, application_id}` | filter of public API spec §7a |
| `GetRelease` | `Permission{application.read, application_id}` | |
| `CreateRelease` | `Permission{release.create, application_id}` | `request_id` (D-541) |

- `ListReleases` MUST return only `released` rows when its filter holds no term on `state` (D-993).
- The filter MUST accept `state` with `=`, and `number` with `=`. Both MAY appear together.
- The filter `number` MUST find a row in every state. A page resolves the URL of D-979 through it.
- `ListReleases` MUST order by number, newest first.
- `GetRelease` MUST take the ID. A release of another application than `application_id` MUST answer `not_found`.
- `CreateRelease` MUST call `StartBuild` with the commits of the last recorded scan of each source (D-993).
- `CreateRelease` MUST answer `failed_precondition` with `NOT_SCANNED` while a source lacks a recorded scan.
- `CreateRelease` MUST return the new row in `BUILDING`. The job page offers its retry (D-978).
- The enum `ReleaseErrorReason` MUST hold `NOT_SCANNED`.
- The core MUST NOT log a ref, a reference, or a failure message. It logs IDs and numbers only.

## 9. The bundle store cleans up failed builds

- An application MUST keep its newest failed rows up to `core.builder.keepFailed` (D-980, D-995).
- `ApplyLifecycle` of `blob` MUST delete the reference rows of each older failed row, then call `DeleteFailedBuilds`.
- The cleanup MUST NOT touch a row in `building`, `signing`, or `released`.

```yaml
core:
  builder:
    keepFailed: 20
```

| Key | Rule |
| --- | --- |
| `keepFailed` | failed rows per application, default 20, from 1 to 100. A value outside MUST stop the start. |

- `konfidence config validate` MUST check this key like every other one.

## 10. Every build keeps its full log for 14 days

- The core MUST keep the full log of every build for 14 days (D-996).
- Version 0.1.0 leaves the place, the unit, the readers, the redaction, the size cap, and the transfer open.

## 11. Conformance is tested through outcomes

Each test guards an outcome that a person or an operator notices (TC-39).

| Test | Outcome | Slice |
| --- | --- | --- |
| a scan finds a change in a new application | release 1 exists in `BUILDING` with its commits, and its job waits | plan 12 |
| two scans start builds of one application at once | the numbers differ and follow each other | plan 12 |
| a failed row leaves through the cleanup, then a new build starts | the new build takes the next number, not the deleted one | M2a |
| a build gives up for good | `GetRelease` shows `FAILED` with the message, also after the job left the table | M2a |
| a person retries that job on the jobs page | the release shows `BUILDING` again | M2a |
| a build matches the content of release 4 | its own number answers `not_found`, and release 4 lists its commit | M2c |
| `CreateRelease` runs while a scan build of the same commits runs | one release exists | M2c |
| a revert to the content of a release without its bundle | a new release exists with a new number | M2c |
| a project switches from `copy` to `source`, then a build of unchanged content runs | a new release exists, and it pins its images | M2c |
| the release page opens from a URL with a number | `ListReleases` with that number finds the row in any state | M2a |
| the list of releases shows no running or failed build | until the client asks for them by `state` | M2a |
| `CreateRelease` before the first scan | `failed_precondition` with `NOT_SCANNED`, and no number goes | M2a |
| a Viewer calls `CreateRelease` | `permission_denied` | M2a |
| a client retries `CreateRelease` with one `request_id` | one build exists | M2a |
| 21 failed builds of one application | the oldest one leaves at the next lifecycle run, and released rows stay | M2a |
| a release ID of another application | `not_found` | M2a |

## 12. A release changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| add a state | no | Add the value, teach every reader, then write it. |
| change `keepFailed` | yes | The next lifecycle run applies it. |
| add a field to the build record | yes | Old rows lack it. The signer reads only fields of the manifest. |
| add a filter field to `ListReleases` | yes | Old clients send none. |

## 13. Version 0.1.3 does not cover these cases

- Deleting an application, and what happens to its releases.
- `CreateRelease` with a chosen commit per repository.
- The death and retry of `SignRelease`, and of a row that stays in `signing`.
- The retry of a dead `BuildRelease` whose row the cleanup removed.
- Where the staged envelopes of a rotation live until `PublishKeyset`.
- The place and the readers of the build log (section 10).
- The event "new release" and the notice "bundle done" (D-528, D-704).
