# Keyset specification

**Version:** 0.1.2 · **Status:** draft · **Decisions:** D-347, D-349, D-352, D-555, D-894 to D-898, D-903, D-906 to D-908, D-968. Also D-976, D-994, D-1001 to D-1004, D-1013, D-1016, D-1200 to D-1212, D-1250
**Implementation plan:** M2b builds every section but the re-signing of kept releases. M2f builds that part (D-1200).

The capability `keyset` stores the keysets of every organisation, and the wrapped keys that the signer made for them.
Engineers and AI agents read it before they change a keyset table, a keyset method, or the chain.
The package `konfidence.cloud/controlplane/core/internal/keyset` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/keyset`.
"The signer spec" means `controlplane/signer/SPEC.md`. "The protocol spec" means `docs/specs/bridge-protocol/SPEC.md`.
"A caller" means another package of the core: `organisation`, `release`, `landscape`, and the bridge port.
"A client" means the UI or any other caller of the public port.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Keyset | The numbered, signed list of the intent, manifest, and log keys of one organisation (D-896). |
| Keyset key | The intent, manifest, or log key of a keyset. |
| Wrapped key | The seed of a keyset key, encrypted with the signer KEK. The core never unwraps it (D-894). |
| Staged keyset | A keyset that the core stores, but hands to no bridge yet. An organisation has at most one. |
| Published keyset | A keyset that the core hands to bridges. Its number never changes. |
| Current keyset | The published keyset with the highest number of its organisation. |
| Chain | Every published keyset of an organisation, from keyset 1 upward, as signed envelopes (D-968). |
| Staged envelope | A new envelope of a kept release that a rotation signed with the staged manifest key (D-1013). |
| Kept release | A release in the state `released` that keeps its bundle (signer spec §2, D-994). |
| Rotation | The work of one `RotateKeyset` job: stage a keyset, sign the kept releases again, and publish. |
| Due | An organisation whose next keyset should exist now (section 7). |
| Root report | The configured roots that the signer sends: ID, `sign_until`, warning time, and current or next (D-1203). |
| Fingerprint | The SHA-256 of the encoded public key, in lowercase hex, as the bridge prints it (D-1205). |

## 3. A keyset moves from staged to published, and bridges receive only published ones

```text
organisation ── CreateOrganisation, in its tx ──► keyset.Begin: rotation row, job RotateKeyset
schedule, every 24 h ── CheckKeysets ──► signer ── EnqueueDueKeysets ──► RotateKeyset per due organisation
Administrator ── StartKeysetRotation ──► rotation row, job RotateKeyset (D-1202)
signer ── GetKeysetWork ──► current keyset, staged keyset, due
signer ── StageKeyset(envelope, wrapped keys) ──► keyset N+1 staged
signer ── ListManifests, PrepareManifest, StoreManifests ──► staged envelopes          M2f
signer ── PublishKeyset(N+1) ──► one tx: lock, check, switch envelopes, publish, finish the job
landscape, bridge port, archive builder ── Chain(org, above) ──► published envelopes
release ── Current, LockCurrent ──► the keyset that signs, and the lock of FinishRelease
blob ── exports.sql ──► staged envelopes count as references
client ── KeysetService ──► keysets, keys, fingerprints, rotation state
```

| From | Event | To |
| --- | --- | --- |
| none | `StageKeyset` | `staged` |
| `staged` | `PublishKeyset` | `published` |

- A published keyset MUST NOT change and MUST NOT go away.
- A staged keyset MUST NOT go away. A later attempt continues it (signer spec §8).
- Only `PublishKeyset` MUST move a keyset from `staged` to `published`.

## 4. Five tables hold keysets, keys, staged envelopes, rotations, and roots

Every table carries the common columns of db spec §7. Every table whose rows change carries `version`.

```sql
CREATE TYPE keyset.state AS ENUM ('staged', 'published');
CREATE TYPE keyset.purpose AS ENUM ('intent', 'manifest', 'log');
CREATE TYPE keyset.root_role AS ENUM ('current', 'next');
```

`keyset.keyset`, M2b. Its migration lands before the migration of `release` in M2a (D-1200):

| Column | Type | Constraint |
| --- | --- | --- |
| `organisation_id` | `uuid` | `NOT NULL`, references `organisation.organisation (id)` |
| `number` | `bigint` | `NOT NULL`, `CHECK (number >= 1)`, unique with `organisation_id` |
| `state` | `keyset.state` | `NOT NULL` |
| `envelope` | `bytea` | `NOT NULL`, the `signed.v1alpha1.Envelope` of the keyset, protobuf binary |
| `root_ids` | `text[]` | `NOT NULL`, the IDs of the roots that the payload names (signer spec §6) |
| `threshold` | `integer` | `NOT NULL`, `CHECK (threshold >= 1)` |
| `signed_at` | `timestamptz` | `NOT NULL`, `signed_at` of the payload |
| `roots_expire_at` | `timestamptz` | `NOT NULL`, `roots_expire_at` of the payload |
| `published_at` | `timestamptz` | set by `PublishKeyset`. `NOT NULL` exactly when `state` is `published` |

- A partial unique index on `organisation_id` where `state = 'staged'` MUST admit one staged keyset per organisation.
- An index on `(organisation_id, number DESC)` MUST serve the current keyset and the chain.

`keyset.key`, M2b:

| Column | Type | Constraint |
| --- | --- | --- |
| `id` | `uuid` | the UUIDv7 of the key ID. The signer chooses it, so the column has no default |
| `organisation_id` | `uuid` | `NOT NULL`, references `organisation.organisation (id)` |
| `keyset_id` | `uuid` | `NOT NULL`, references `keyset.keyset (id)` |
| `purpose` | `keyset.purpose` | `NOT NULL`, unique with `keyset_id` |
| `public_key` | `bytea` | `NOT NULL`, `CHECK (length(public_key) = 1952)` |
| `wrapped_key` | `bytea` | `CHECK (wrapped_key IS NULL OR length(wrapped_key) = 60)` |
| `kek_id` | `text` | `NOT NULL`, the KEK ID of signer spec §5 |
| `expires_at` | `timestamptz` | `NOT NULL`, `expires_at` of the key in the payload |
| `destroyed_at` | `timestamptz` | `NOT NULL` exactly when `wrapped_key` is NULL (D-898) |

`keyset.staged_envelope`, M2f. A row never changes, so the table has no `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `keyset_id` | `uuid` | `NOT NULL`, references `keyset.keyset (id)` |
| `release_id` | `uuid` | `NOT NULL`, references `release.release (id)` `ON DELETE RESTRICT`, unique with `keyset_id` |
| `blob_id` | `bigint` | `NOT NULL`, references `blob.blob (id)` `ON DELETE RESTRICT` |

`keyset.rotation`, M2b. One row per organisation (D-1204):

| Column | Type | Constraint |
| --- | --- | --- |
| `organisation_id` | `uuid` | `NOT NULL`, unique, references `organisation.organisation (id)` |
| `job_id` | `uuid` | `NOT NULL`, the last `RotateKeyset`. No foreign key, because the broker deletes old jobs |
| `requested_at` | `timestamptz` | the last `StartKeysetRotation` that enqueued a job, or NULL (D-1202) |

`keyset.root`, M2b. The newest root report of the installation (D-1203):

| Column | Type | Constraint |
| --- | --- | --- |
| `root_id` | `text` | `NOT NULL`, unique, `root_` and 16 lowercase hex digits |
| `role` | `keyset.root_role` | `NOT NULL` |
| `sign_until` | `timestamptz` | `NOT NULL` |
| `warn_at` | `timestamptz` | `NOT NULL`, `sign_until` minus `signer.rootWarning` |

`exports.sql` MUST grant these columns:

| Table | Columns | Reader |
| --- | --- | --- |
| `keyset.keyset` | `id`, `organisation_id`, `number`, `state` | `release` |
| `keyset.staged_envelope` | `keyset_id`, `release_id`, `blob_id` | `blob` |

- `blob` MUST count each staged envelope as a reference for the collection and for `AuditBlobs` (blob spec §10, D-1013).
- A key ID MUST be `key_` plus the UUID of the row, in the encoding of public API spec §6.
- The implementation MUST build and read key IDs only through `publicid`.

## 5. The core stores keyset keys wrapped and never unwraps them

- The core MUST store a keyset key only wrapped, as signer spec §5 states, with its KEK ID (D-894).
- The core MUST NOT hold the signer KEK, a seed, or an unwrapped key. No function of this package takes one.
- The core MUST hand a wrapped key only to the signer, and only through `GetKeysetWork` and `GetRelease`.
- The public API MUST NOT return a wrapped key, nor say which KEK wrapped it.
- The core MUST NOT log a wrapped key, a public key, or an envelope. It logs IDs and numbers only.
- `EnqueueDueKeysets` MUST set `wrapped_key = NULL` and `destroyed_at = now()` on each key past its `expires_at` (D-898).
- It MUST spare the keys of the current keyset and of a staged keyset. The public key always stays.

## 6. SignerService answers the keyset methods

`release` serves `SignerService` (D-1016). It hands each keyset method to a function of this package.
This spec defines the messages of those seven methods. The signer spec refers to them (D-1208).

```proto
// proto/konfidence/internal/signer/v1/signer_service.proto
// A caller with a job holds its lease in the header Konfidence-Lease (jobs spec §7.1).

message Root {
  string root_id = 1;                           // root_…, signer spec §6
  google.protobuf.Timestamp sign_until = 2;
  google.protobuf.Timestamp warn_at = 3;        // sign_until minus signer.rootWarning
  bool next = 4;                                // a file of root.nextFiles
}

message WrappedKey {
  string key_id = 1;                            // key_…
  Purpose purpose = 2;                          // INTENT, MANIFEST, or LOG
  bytes wrapped_key = 3;                        // 60 bytes, signer spec §5
  string kek_id = 4;                            // kek_…
}

message CheckKeysRequest { string kek_id = 1; repeated Root roots = 2; }
message CheckKeysResponse {
  bool kek_mismatch = 1;                        // a stored wrapped key carries another KEK ID
  bool root_mismatch = 2;                       // no current keyset names a reported root
  uint32 organisations_without_root = 3;        // current keysets that name no reported root
  repeated string organisation_ids = 4;         // org_…, at most 100 of them
}

message EnqueueDueKeysetsRequest { repeated Root roots = 1; }
message EnqueueDueKeysetsResponse {
  uint32 enqueued = 1;
  uint32 on_old_root = 2;                       // current keysets that name no next root while one exists
  uint32 destroyed_keys = 3;
}

message GetKeysetWorkRequest {}
message GetKeysetWorkResponse {
  signed.v1alpha1.Envelope current = 1;         // absent before keyset 1
  signed.v1alpha1.Envelope staged = 2;          // absent without a staged keyset
  WrappedKey staged_manifest_key = 3;           // with staged only
  bool due = 4;                                 // section 7
}

message StageKeysetRequest {
  signed.v1alpha1.Envelope keyset = 1;
  repeated WrappedKey keys = 2;                 // one per purpose
}
message StageKeysetResponse { uint64 number = 1; }

message ListManifestsRequest { string page_token = 1; }
message ListManifestsResponse {
  repeated KeptManifest manifests = 1;          // at most 500
  string next_page_token = 2;
  repeated signed.v1alpha1.Envelope keysets = 3; // each keyset that a manifests entry names
}
message KeptManifest {
  string release_id = 1;                        // rel_…
  uint64 keyset_number = 2;                     // the keyset of its current envelope
  string url = 3;                               // a download link of the current envelope
}

message StoreManifestsRequest { repeated StoredManifest manifests = 1; }
message StoredManifest { string release_id = 1; string digest = 2; int64 size = 3; }
message StoreManifestsResponse { repeated string retry = 1; } // digests to upload again

message PublishKeysetRequest { uint64 number = 1; }
message PublishKeysetResponse {}
```

| Method | Lease | Answered in | Slice |
| --- | --- | --- | --- |
| `CheckKeys` | none | 6.1 | M2b |
| `EnqueueDueKeysets` | `CheckKeysets`, finishes it | 6.2 | M2b |
| `GetKeysetWork` | `RotateKeyset` | 6.3 | M2b |
| `StageKeyset` | `RotateKeyset` | 6.3 | M2b |
| `ListManifests`, `StoreManifests` | `RotateKeyset` | 6.4 | M2f |
| `PublishKeyset` | `RotateKeyset`, finishes it | 8 | M2b, the envelope switch M2f |

- The handler of `release` MUST check the lease and its scope before it calls this package (internal API spec §6).
- A method of `CheckKeysets` MUST serve every organisation, because its job has an empty scope (D-1206).
- A method of `RotateKeyset` MUST serve only the organisation of its job. Another one gets `permission_denied`.
- The access table MUST allow these methods to `signer` only (internal API spec §5).

### 6.1 CheckKeys compares the KEK and the roots of the signer

The signer calls `CheckKeys` at its start, before it claims a job (signer spec §5.1).

1. In one transaction, `CheckKeys` replaces the rows of `keyset.root` with the roots of the request.
2. It looks for a stored wrapped key whose `kek_id` differs from the request.
3. It counts the current keysets whose `root_ids` name no root of the request.

| Finding | Answer | The signer |
| --- | --- | --- |
| a wrapped key with another KEK ID | `kek_mismatch` | claims no job, and readiness names the mismatch |
| every current keyset names no reported root | `root_mismatch` | claims no job, and readiness names the mismatch |
| some current keysets name no reported root | the count and the organisations | claims jobs, and logs the organisations |
| neither | empty | claims jobs |

- A partial mismatch MUST NOT stop the jobs of other organisations (D-1206).
- The jobs of a named organisation then fail in the signer, and their messages name the organisation.
- An installation without a current keyset MUST answer without a mismatch.
- The answer MUST name at most 100 organisations, and MUST count all of them.
- `CheckKeys` MUST refuse an empty `kek_id`, or a root ID of another form, with `invalid_argument`.

### 6.2 EnqueueDueKeysets enqueues a rotation for each due organisation

`EnqueueDueKeysets` runs in one transaction:

1. It replaces the rows of `keyset.root` with the roots of the request (D-1203).
2. It enqueues `RotateKeyset` for each due organisation, with the scope of that organisation (section 7).
3. It writes the ID of each new job to the rotation row of its organisation, and creates a missing row.
4. It destroys each wrapped key whose lifetime ended (section 5).
5. It calls `Finish` of the broker for `CheckKeysets` (jobs spec §7.1).

- It MUST enqueue a job for a due organisation, also when an earlier job of it waits or runs (D-1207).
- Two jobs of one organisation converge through sections 6.3 and 8.
- `on_old_root` MUST count the current keysets that name no `next` root of the request, while one exists.
- The signer logs that count (signer spec §7). The operator moves the files once it reaches zero.

### 6.3 GetKeysetWork and StageKeyset start or continue a rotation

`GetKeysetWork` MUST return the current keyset, the staged keyset, and whether the organisation is due.
With a staged keyset, it MUST also return the wrapped manifest key of that keyset.

`StageKeyset` MUST check the request before it stores anything:

| Check | On failure |
| --- | --- |
| `payload_type` is the keyset type of protocol spec §5, and the payload parses | `invalid_argument` |
| `number` is the current number plus one, or 1 without a current keyset | `aborted` |
| no other staged keyset holds this number, unless it holds the same envelope bytes | `aborted` (D-1207) |
| the signatures satisfy the chain rules of protocol spec §6 against the current keyset | `invalid_argument` |
| `keys` holds one entry per purpose, each a valid `key_` ID, 60 bytes, and a KEK ID | `invalid_argument` |
| the payload names one public key per purpose, with an `expires_at` | `invalid_argument` |

- The signature check MUST call `internal/keysetverify`, which the bridge also calls (D-1211).
- On success, `StageKeyset` MUST store the keyset and its three keys in one transaction.
- Each key row MUST take its public key and `expires_at` from the payload, and its wrapped key from `keys`.
- `root_ids` MUST hold the root IDs of signer spec §6, computed from the roots of the payload.
- A second call with the same envelope bytes MUST answer like the first and store nothing new.
- On `aborted`, the signer MUST start again at step 1 of signer spec §8. It then continues the stored keyset.

### 6.4 ListManifests and StoreManifests carry the re-signing, from M2f

`ListManifests` MUST list each kept release of the organisation without a staged envelope of the staged keyset.

- It MUST order by release ID, and page by that ID, at most 500 per page (signer spec §11).
- Each entry MUST carry the number of the keyset of the current envelope, and a download link of `blob`.
- `keysets` MUST carry the envelope of each keyset that an entry names.
- `ListManifests` MUST answer `failed_precondition` without a staged keyset.
- The signer gets an upload link for each new envelope through `PrepareManifest` of `blob` (blob spec §7).

The handler of `release` makes every call to `blob`, because `keyset` imports neither package.
`StoreManifests` MUST confirm each upload, then store the staged envelopes:

1. It calls `Check` of `blob` for the digests, outside any transaction.
2. In one transaction, it calls `Confirm` of `blob`, and inserts a staged envelope for each confirmed digest.
3. It returns the digests that `Confirm` refused, in `retry`.

- A second envelope for the same release and keyset MUST replace the first.
- The replaced blob MUST get a collection time through `HintCollection` of `blob`.
- `StoreManifests` MUST refuse a release that is no kept release of the organisation, with `failed_precondition`.

## 7. An organisation is due for one of four reasons

| Condition | Source |
| --- | --- |
| It has no published keyset. | D-903 |
| Its current keyset reached half the lifetime of its keys. | D-349, D-897 |
| Its current keyset names a root other than the newest reported root. | D-908 |
| `requested_at` of its rotation row lies after the publication of its current keyset. | D-1202 |

- Half the lifetime MUST be `signed_at` plus half the span to the earliest `expires_at` of its keys.
- The newest reported root MUST be the root with the role `next`, or the `current` root without one.
- Keyset 1 names the newest reported root, so a new organisation is not due at once (D-1207).
- The core MUST compute "due" from the stored rows and the root report. It holds no configuration of its own.

Three paths enqueue `RotateKeyset`:

| Path | Caller | Rule |
| --- | --- | --- |
| a new organisation | `CreateOrganisation`, through `Begin` | in the transaction of the organisation (D-903) |
| the daily schedule | `EnqueueDueKeysets` | once per period, and at the first start of the core in a period (D-1206) |
| an Administrator | `StartKeysetRotation` | section 10 (D-1202) |

```go
// Begin writes the rotation row of a new organisation and enqueues its first RotateKeyset, in tx.
func (k *Keysets) Begin(ctx context.Context, tx db.Tx, org uuid.UUID) error
```

- `Begin` MUST run in the transaction of `CreateOrganisation`. Neither the organisation nor the job exists alone.
- An organisation without a rotation row, such as one from before M2b, gets one from `EnqueueDueKeysets`.

## 8. Publication leaves no gap in the numbers and no release on an old key

```go
// LockCurrent takes FOR SHARE on the rotation row of org, then reads the current keyset, in tx.
func (k *Keysets) LockCurrent(ctx context.Context, tx db.Tx, org uuid.UUID) (Current, error)

type Current struct {
	ID          uuid.UUID
	Number      uint64
	Envelope    []byte
	ManifestKey WrappedKey // key ID, wrapped bytes, and KEK ID
}
```

`PublishKeyset` runs in one transaction:

1. It takes `FOR UPDATE` on the rotation row of the organisation, then reads the current and the staged keyset.
2. A published `number` MUST complete the job through `Finish`, and change nothing else (D-1207).
3. A `number` that is not the staged number MUST answer `failed_precondition`.
4. From M2f, it checks that each kept release holds a staged envelope. A missing one answers `failed_precondition`.
5. From M2f, it drops the staged envelope of each release whose bundle the lifecycle job removed (D-994, D-1207).
6. From M2f, it returns each other staged envelope to `release`, which switches the release to it.
7. It sets `state = 'published'` and `published_at = now()`, and deletes the staged envelopes of the keyset.
8. It calls `pg_notify('keysets', <organisation ID>)`, so a held sync answers at once (protocol spec §9).
9. It calls `Finish` of the broker for `RotateKeyset`.

```go
// Publish runs steps 1 to 5 and 7 to 9 in tx, and returns the switches of step 6.
func (k *Keysets) Publish(ctx context.Context, tx db.Tx, org uuid.UUID, number uint64) (Publication, error)

type Publication struct {
	AlreadyPublished bool
	Switches         []Switch // release ID, new envelope blob ID, keyset ID
	Dropped          []int64  // blobs of dropped staged envelopes
}
```

- The handler MUST call `SwitchEnvelope` of `release` for each switch, in release ID order (release spec §6).
- It MUST do so in the transaction of `Publish`, before the commit.
- It MUST hand each old envelope and each dropped blob to `HintCollection` of `blob` (D-976).
- `keyset` MUST NOT import `release` or `blob`. The handler of `release` joins the three in one transaction.
- `FinishRelease` MUST call `LockCurrent` before it writes its row (release spec §6, D-1207, D-1210).
- A `FinishRelease` that commits first leaves a release without a staged envelope. Step 4 then refuses.
- A `PublishKeyset` that commits first makes `FinishRelease` answer `aborted` (D-1001).
- After `failed_precondition`, the signer MUST return to step 4 of signer spec §8.

| The signer stops after | The core holds | The next attempt |
| --- | --- | --- |
| making new keys, before `StageKeyset` | nothing new | makes new keys for the same number |
| `StageKeyset` committed, the answer lost | keyset N+1 staged | gets it from `GetKeysetWork`, and continues |
| some `StoreManifests` | N+1 staged, some staged envelopes | lists only the releases without one |
| `PublishKeyset` committed, the answer lost | N+1 published, the job complete | none: the job ended with the publication |

- A keyset number MUST rise by one per publication. No staged keyset goes away, so no number is skipped.

## 9. Bridges receive the chain from keyset 1

```go
// Chain returns the envelopes of the published keysets of org above the number `above`, ascending.
func (k *Keysets) Chain(ctx context.Context, r db.Reader, org uuid.UUID, above uint64) ([][]byte, error)
// Current returns the current keyset of org, or ErrNoKeyset.
func (k *Keysets) Current(ctx context.Context, r db.Reader, org uuid.UUID) (Current, error)
```

| Caller | Call | Rule |
| --- | --- | --- |
| `Enrol`, `landscape` | `Chain(org, 0)` | An empty chain answers `failed_precondition` (protocol spec §7, D-968). |
| `Sync`, the bridge port | `Chain(org, keyset_number)` | The keysets above the number of the bridge (protocol spec §9). |
| the archive builder | `Chain(org, 0)` | Every archive carries the chain from keyset 1 (D-1002, D-1004). |
| `GetRelease`, `release` | `Current(org)` | The keyset and the wrapped manifest key that sign a release (signer spec §9). |

- `Chain` MUST return only published keysets. A staged keyset never reaches a bridge (signer spec §11).
- `Chain` MUST return the stored envelope bytes unchanged, because the bridge verifies those bytes.
- The public API MUST NOT return the chain (D-1208).

## 10. KeysetService shows keysets and starts a rotation

```proto
package konfidence.keyset.v1alpha1;

// proto/konfidence/keyset/v1alpha1/keyset_service.proto
service KeysetService {
  rpc ListKeysets(ListKeysetsRequest) returns (ListKeysetsResponse);                         // GET  /api/v1alpha1/organisations/{organisation_id}/keysets
  rpc GetKeysetRotation(GetKeysetRotationRequest) returns (GetKeysetRotationResponse);       // GET  /api/v1alpha1/organisations/{organisation_id}/keysetRotation
  rpc StartKeysetRotation(StartKeysetRotationRequest) returns (StartKeysetRotationResponse); // POST /api/v1alpha1/organisations/{organisation_id}/keysetRotation:start
}

// proto/konfidence/keyset/v1alpha1/signing_root_service.proto
service SigningRootService {
  rpc ListSigningRoots(ListSigningRootsRequest) returns (ListSigningRootsResponse);          // GET  /api/v1alpha1/signingRoots
}

message Keyset {
  uint64 number = 1;
  State state = 2;                              // STAGED or PUBLISHED
  bool current = 3;
  repeated Root roots = 4;
  uint32 threshold = 5;
  repeated Key keys = 6;                        // intent, manifest, and log
  google.protobuf.Timestamp sign_time = 7;
  google.protobuf.Timestamp publish_time = 8;   // PUBLISHED only
  google.protobuf.Timestamp roots_expire_time = 9;
}

message Root { string root_id = 1; string fingerprint = 2; }

message Key {
  string id = 1;                                // key_…
  Purpose purpose = 2;                          // INTENT, MANIFEST, or LOG
  string algorithm = 3;                         // "ML-DSA-65"
  string fingerprint = 4;                       // 64 lowercase hex digits
  google.protobuf.Timestamp expire_time = 5;
  bool private_key_destroyed = 6;
}

message KeysetRotation {
  RotationState state = 1;                      // IDLE, RUNNING, WAITING, FAILED, or BLOCKED
  uint64 current_number = 2;                    // 0 before keyset 1
  google.protobuf.Timestamp keys_expire_time = 3; // the earliest expiry of the current keys
  google.protobuf.Timestamp next_due_time = 4;  // IDLE only
  uint64 staged_number = 5;                     // 0 without a staged keyset
  uint64 releases_signed = 6;                   // RUNNING, from M2f
  uint64 releases_total = 7;                    // RUNNING, from M2f
  string job_id = 8;                            // job_…, empty once the broker deleted the job
  string failure_message = 9;                   // FAILED only
}

message SigningRoot {
  string root_id = 1;
  RootRole role = 2;                            // CURRENT or NEXT
  google.protobuf.Timestamp sign_until = 3;
  bool warning = 4;                             // the warning time has passed
  uint32 organisations = 5;                     // current keysets that name this root
}

message StartKeysetRotationRequest { string organisation_id = 1; string request_id = 2; }
message StartKeysetRotationResponse { KeysetRotation rotation = 1; }
```

| Method | Access rule | Extra rule |
| --- | --- | --- |
| `ListKeysets` | `Permission{key.read, organisation_id}` | newest number first, pages of public API spec §7 |
| `GetKeysetRotation` | `Permission{key.read, organisation_id}` | |
| `StartKeysetRotation` | `Permission{key.edit, organisation_id}` | sudo mode, `request_id` (D-1202) |
| `ListSigningRoots` | `OPEN_SUPERADMIN` | no pages, because an installation has at most two roots |

- `ListKeysets` MUST list staged and published keysets, and set `current` on the current one (D-1205).
- A keyset MUST go by its number within its organisation. It has no public ID (D-1205).
- A fingerprint MUST be the SHA-256 of the encoded public key, in lowercase hex (bridge spec §6, D-1205).
- `Root.fingerprint` MUST use the same rule on the public key of the root in the payload.
- The handler MUST call `RequireSudo` after the access check and before any write (access spec §4.2).
- It MUST store `request_id` only through `request` (D-797). A retry returns the first answer.
- With a staged keyset, `StartKeysetRotation` MUST change nothing, and answer the current rotation (D-1202).
- Otherwise it MUST set `requested_at = now()`, enqueue `RotateKeyset`, and store the job ID, in one transaction.
- The job MUST take the priority Interactive, because a person waits for it (jobs spec §5).
- `ListSigningRoots` MUST read `keyset.root`, and set `warning` once `warn_at` has passed (D-1203).
- An organisation admin MUST NOT see `sign_until` or a root warning. They see `BLOCKED` and `keys_expire_time`.

The rotation state follows the first row that holds (D-1204):

| State | Holds when |
| --- | --- |
| `BLOCKED` | The organisation is due, and fewer than `threshold` roots of its current keyset sign still. |
| `FAILED` | The job of the rotation row is `dead`. |
| `RUNNING` | The job is `leased`. |
| `WAITING` | The job is `available`. No signer claimed it yet, or it waits for a retry. |
| `IDLE` | Any other case, also when the broker deleted the job. |

- A root signs still when the root report holds it with a `sign_until` in the future.
- Without a current keyset, `BLOCKED` MUST hold when the newest reported root does not sign still.
- `next_due_time` MUST be the earliest time at which a condition of section 7 holds.
- The core MUST read the job through `Get` of the broker, and take its last public message for `FAILED`.
- `releases_total` MUST count the kept releases. `releases_signed` MUST count those with a staged envelope.
- The UI polls `GetKeysetRotation` while the state is `RUNNING` or `WAITING` (public API spec §12).

## 11. Metrics show the roots and the rotation states

| Metric | Type | Unit | Attributes | Source |
| --- | --- | --- | --- | --- |
| `konfidence.signer.root.sign_remaining` | gauge | `s` | `root_id`, `role` | the signer, from its root files (signer spec §6) |
| `konfidence.keyset.organisations` | gauge | `{organisation}` | `state` | the core, from section 10 |

- The default Prometheus exporter names them `konfidence_signer_root_sign_remaining_seconds` and `konfidence_keyset_organisations`.
- `state` MUST hold the lowercase names of section 10, such as `blocked`.
- The core MUST compute the counts at most once a minute, and serve the cached values in between.
- It MUST read the jobs of all rotation rows with one call of `States` of the broker (jobs spec §6).
- The core does not export the time per root. The signer holds the true value (D-1203).

## 12. The keyset capability adds no configuration key

- The lifetimes and `rootWarning` MUST stay under `signer.*` (signer spec §4, D-1208).
- The period of `CheckKeysets` MUST stay a constant of the catalog: 24 h (jobs spec §5).
- The page size of `ListManifests` MUST stay 500.

## 13. Conformance is tested through outcomes

Tests MUST run the core with the signer of `signertest` (signer spec §12) and the bridge fake (protocol spec §15).
Each test guards an outcome that a person, an operator, or a calling system notices (TC-39).

| Test | Outcome | Slice |
| --- | --- | --- |
| a superadmin creates an organisation, and a signer runs | keyset 1 is published, and a bridge that enrols pins it | M2b |
| a bridge enrols before keyset 1 exists | `Enrol` answers `failed_precondition`, and the bridge enrols once it exists | M2b |
| the current keyset reaches half its lifetime | the next daily run publishes the next keyset, and a synced bridge accepts it | M2b |
| the signer crashes after `StageKeyset` | the next attempt publishes that keyset, and the numbers have no gap | M2b |
| two rotation jobs of one organisation run at once | one new keyset exists, and both jobs complete | M2b |
| a bridge enrols after three rotations | it walks the chain from keyset 1 and pins the newest | M2b |
| a stored keyset whose signatures fail the chain rules | `StageKeyset` refuses it, and bridges never see it | M2b |
| an Administrator starts a rotation outside sudo mode | `SUDO_REQUIRED`, and no job exists | M2b |
| an Administrator starts a rotation twice with one `request_id` | one job exists | M2b |
| an Administrator starts a rotation while a keyset is staged | nothing changes, and the answer shows the staged number | M2b |
| a Developer lists the keysets | `permission_denied` | M2b |
| an Administrator opens the keysets | each key shows, and each fingerprint matches the one the bridge prints | M2b |
| a member of another organisation lists the keysets | `not_found` | M2b |
| no signer runs while a rotation is due | the rotation shows `WAITING` | M2b |
| the rotation job dies | the rotation shows `FAILED` with the message of the job | M2b |
| the root stops signing while a rotation is due | the organisation shows `BLOCKED` and its key expiry, and `ListSigningRoots` shows the warning | M2b |
| an operator sets `nextFiles` | each organisation moves to the next root, and `organisations` of the old root reaches 0 | M2b |
| the signer reports roots that some keysets do not name | the other organisations still rotate | M2b |
| a key passes its lifetime | `private_key_destroyed` is true, and the older keysets still verify | M2b |
| a scrape of the operations port | it shows the time per root and the organisations per state | M2b |
| a release finishes its signature while its keyset gets published | the release carries an envelope of the new keyset | M2f |
| a build finishes during a rotation | the publication waits until its release holds a staged envelope | M2f |
| the lifecycle job removes a bundle during a rotation | the publication succeeds, and the dropped envelope leaves after the grace | M2f |
| a rotation while one release runs on a landscape | a bridge with only the new keyset still deploys that release | M2f |

## 14. A keyset changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| add a field to the keyset payload | no | Add a payload type version. Bridges accept both for three minor versions (D-128). |
| add a field to a message of section 6 or 10 | yes | Old callers send none. |
| add a rotation state | yes | Add the value, then teach the UI. Old clients show it as unknown. |
| add a reason to due | yes | The next daily run applies it. |
| change a column of `exports.sql` | no | db spec §11. |

## 15. Version 0.1.2 does not cover these cases

- The keysets of an organisation after its deletion (KR-10).
- The audit of rotations. It waits for Q-398 (D-1208).
- A root or a KEK in a KMS (D-894).
- The replacement of the signer KEK, and a scheduled root rotation (D-908).
- A notification when a rotation fails or blocks. The notifier spec decides it.
- The archive builder and the bridge port. They call `Chain` only.
- The transparency log. Each keyset keeps its log key, so the format stays stable (D-1250).
