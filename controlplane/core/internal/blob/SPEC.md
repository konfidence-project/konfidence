# Bundle store specification

**Version:** 0.5.0 · **Status:** draft · **Decisions:** D-148, D-149, D-154, D-360, D-370, D-518, D-527. Also D-880 to D-892, D-906, D-911, D-955. Also D-974 to D-976, D-980, D-994, D-995, D-1000, D-1013, D-1014, D-1016, D-1105, D-1108, D-1207
**Implementation plan:** none yet

The bundle store keeps the charts, images, and source values of every release in one S3 bucket.
Engineers and AI agents read it before they change an upload, a link, a lifecycle rule, or the collection.
The package `konfidence.cloud/controlplane/core/internal/blob` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/blob`.
"The core" means `konfidence.cloud/controlplane/core`. "A caller" means another package of the core.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Bundle store | The one S3 bucket of an installation (D-880). |
| Blob | One file in the store, named by its SHA-256 digest (bridge protocol spec §10). |
| Image blob | The index, a manifest, a config, or a layer of an image. |
| Release blob | A chart archive, the source values, an image blob, or the envelope of a release manifest. |
| Object key | The name of a blob in the bucket (section 4). |
| Upload link | A presigned PUT link for one digest and one size. |
| Download link | A presigned GET link for one blob, valid for the link lifetime. |
| Claim | The promise of a build that it reuses or uploads a blob before its deadline. |
| Confirmed blob | A blob whose bytes the core checked in the bucket. Its state is `live` (D-1000). |
| Kept release | A release in the state `released` whose bundle the store keeps (section 9, release spec §2). |
| Removed bundle | The state of a release after the store deleted its references. The release and its envelope stay (D-994). |
| Kept by hand | A release that a person marked on the page Bundle store, so that the rules never remove it (D-975). |
| Collection | The job that deletes blobs that no kept release names (section 10). |

## 3. The core hands out links, and nobody else holds credentials

```text
builder ── PrepareUpload(digests, sizes) ──► core ── claim rows ──► PostgreSQL
   │   ◄──── upload links for missing blobs ───┘
   ├── PUT with signed checksum ──────────────────────────────────► bucket
   └── ConfirmUpload(digests), after each image ──► core ── HEAD ──► bucket, then live
builder ── FinishBuild ──► core ── one transaction: links, release row signing, signing job
bridge  ── FetchFile(digest) ──► core ──► download link ──► bridge ── GET ──► bucket
signer  ── SignerService ──► core ──► download links ──► signer ── GET ──► bucket
daily   ── lifecycle job ──► drop references of removed bundles
daily   ── collection job ──► mark deleting ──► DeleteObjects ──► delete rows
```

- Only the core MUST hold credentials of the bucket (D-882).
- The core MUST NOT stream the bytes of a blob, in either direction (D-148).
- The builder, the signer, and every bridge MUST reach blobs only through links.

## 4. One bucket holds every organisation under its own prefix

- The object key MUST be `orgs/<organisation ID>/blobs/sha256/<64 lowercase hex digits>` (D-881).
- The organisation ID MUST be its public ID, as public API spec §6 encodes it.
- The digest MUST be the SHA-256 of the bytes of the object.
- Two organisations MUST NOT share an object, even for equal bytes (D-149, D-880).
- All projects of one organisation MUST share each object.
- The implementation MUST write no other object into the bucket.

## 5. The configuration file names the bucket

```yaml
core:
  store:
    endpoint: https://s3.eu-central-1.amazonaws.com
    presignEndpoint: ""
    region: eu-central-1
    bucket: konfidence-bundles
    pathStyle: false
    auth:
      mode: ambient
      accessKeyID: ${STORE_ACCESS_KEY_ID:-}
      secretAccessKeyFile: /secrets/store/secret-access-key
    linkLifetime: 15m
    uploadLinkLifetime: 1h
    lifecycle:
      keep: 10
      maxAge: 0s
    collection:
      grace: 168h
      uploadDeadline: 24h
```

| Key | Rule |
| --- | --- |
| `endpoint` | required. The core sends every call of the SDK there. |
| `presignEndpoint` | optional. Download links for landscapes use it. Empty means `endpoint` (D-889). |
| `region`, `bucket` | required |
| `pathStyle` | `true` puts the bucket into the path of each request, as MinIO needs. Default `false`. |
| `auth.mode` | `ambient` uses the default credential chain of the SDK. `static` uses a key and a secret. Default `ambient` (D-888). |
| `auth.accessKeyID` | required for `static`, and refused for `ambient` |
| `auth.secretAccessKey`, `auth.secretAccessKeyFile` | one of both for `static`. Both together MUST stop the start. |
| `linkLifetime` | lifetime of a download link, default 15 min (D-370) |
| `uploadLinkLifetime` | lifetime of an upload link, default 1 h |
| `lifecycle.keep` | releases per application that the store keeps, default 10, from 3 to 50 (D-887) |
| `lifecycle.maxAge` | age after which a release loses its bundle: a multiple of `24h` up to `87600h`. `0s` turns it off, the default (D-1108). |
| `collection.grace` | time between the last reference and the deletion of a blob, default 7 days (D-886) |
| `collection.uploadDeadline` | time after a claim until an unfinished upload expires, default 24 h |

- The bucket MUST live in the configuration file, never in the database. The file is the main way to configure an installation.
- A value MAY come from the environment through `${NAME}` (runtime spec §11.1), or from a file through `secretAccessKeyFile`.
- The core MUST read `secretAccessKeyFile` again at least every 5 min, so that a rotated secret works without a restart.
- No key and no value MUST name a product of a cloud provider. `ambient` covers EKS Pod Identity and IRSA through the SDK.
- `konfidence config validate` MUST check this section like every other one.
- The configuration of `task dev` MUST point at the MinIO of the development stack, with `pathStyle: true` and `static`.
- Without `endpoint`, the core MUST start, and every call that needs the store MUST fail with `failed_precondition`.

## 6. PostgreSQL holds one row per blob and one row per reference

```sql
CREATE TYPE blob.state AS ENUM ('pending', 'live', 'deleting');

CREATE TABLE blob.blob (
    id              bigint GENERATED ALWAYS AS IDENTITY UNIQUE,
    organisation_id uuid NOT NULL,
    digest          bytea NOT NULL CHECK (length(digest) = 32),
    size            bigint NOT NULL CHECK (size >= 0),
    state           blob.state NOT NULL,
    created_at      timestamptz NOT NULL DEFAULT now(),
    collect_after   timestamptz,           -- NULL: a kept release names the blob
    PRIMARY KEY (organisation_id, digest)
);
CREATE INDEX blob_collect ON blob.blob (collect_after) WHERE collect_after IS NOT NULL;

CREATE TABLE blob.release_blob (
    release_id uuid NOT NULL REFERENCES release.release (id) ON DELETE RESTRICT,
    blob_id    bigint NOT NULL REFERENCES blob.blob (id) ON DELETE RESTRICT,
    PRIMARY KEY (release_id, blob_id)
);
CREATE INDEX release_blob_blob ON blob.release_blob (blob_id);

CREATE TABLE blob.lifecycle_override (
    id         uuid PRIMARY KEY DEFAULT uuidv7(),
    project_id uuid NOT NULL UNIQUE REFERENCES project.project (id) ON DELETE RESTRICT,
    keep       integer CHECK (keep BETWEEN 3 AND 50),   -- NULL: the configuration file counts
    max_age    interval CHECK (max_age >= interval '0'), -- NULL: the configuration file counts
    created_at timestamptz NOT NULL DEFAULT now(),
    updated_at timestamptz NOT NULL DEFAULT now(),
    version    bigint NOT NULL DEFAULT 1
);
```

- The capability `blob` MUST own the schema `blob` (D-306).
- A reference row MUST carry the numeric ID of the blob, never the digest (D-885).
- A sizing run measured 2.9 GB for 31 M reference rows with numeric IDs. Digests took 5.3 GB.
- The foreign key MUST stay. A bug then fails the deletion of a row instead of losing a named blob.
- `exports.sql` MUST grant the digest, the size, and the state of a blob, and every column of `release_blob`.
- The envelope of a release is no reference row. The pointer `envelope_blob_id` of the release row counts as one (D-994).
- `blob` MUST read that pointer through the export of `release`, and slots through the export of `slot`.
- A staged envelope of a rotation counts as a reference too (D-1013). A table of `keyset` holds it.
- `blob` MUST read staged envelopes through the export of `keyset.staged_envelope` (keyset spec §4).
- `lifecycle_override` holds the override of a project (D-955). An empty override deletes its row.

| State | Meaning | Next state |
| --- | --- | --- |
| `pending` | A claim created the row. The core has not checked the bytes yet. | `live` through `ConfirmUpload`, or `deleting` through the collection |
| `live` | The core confirmed the bytes in the bucket (D-1000). | `deleting` through the collection |
| `deleting` | The collection deletes the object. No build may use it. | none: the collection deletes the row |

## 7. A build claims its blobs before it uploads

`release` serves `BuilderService` and `SignerService` (D-1016).
It answers `PrepareUpload`, `ConfirmUpload`, and `PrepareManifest` through these functions of `blob`:

```go
// Claim answers PrepareUpload and PrepareManifest in tx (this section).
func (s *Store) Claim(ctx context.Context, tx db.Tx, org uuid.UUID, blobs []BlobRef) (Claims, error)
// Check calls HEAD for each pending digest, outside any transaction (section 8.1).
func (s *Store) Check(ctx context.Context, org uuid.UUID, digests []Digest) (Checked, error)
// Confirm sets the checked blobs live in tx, and returns the digests that the worker uploads again.
func (s *Store) Confirm(ctx context.Context, tx db.Tx, org uuid.UUID, checked Checked) ([]Digest, error)
// LinkRelease clears the collection times and inserts the references of a release in tx (section 8.2).
func (s *Store) LinkRelease(ctx context.Context, tx db.Tx, org, release uuid.UUID, digests []Digest) error
// HintCollection sets the collection time on blobs that lost a reference, in tx (section 10).
func (s *Store) HintCollection(ctx context.Context, tx db.Tx, blobs []int64) error
```

- Each write function MUST run in the transaction of its caller (layout spec §6).
- `Check` MUST run before that transaction, because a HEAD call MUST NOT hold one open.
- The core MUST hand these functions to `release` as an interface. `release` never imports `blob` (D-911).

```proto
// proto/konfidence/internal/builder/v1/builder_service.proto
rpc PrepareUpload(PrepareUploadRequest) returns (PrepareUploadResponse);

message PrepareUploadRequest {
  string lease_token = 1;
  repeated BlobRef blobs = 2;        // every blob of the release, chart, images, and source values
}
message BlobRef { string digest = 1; int64 size = 2; }

message PrepareUploadResponse {
  repeated UploadLink uploads = 1;   // only blobs that the organisation lacks
  repeated string retry = 2;         // digests in the state deleting
  google.protobuf.Timestamp deadline = 3;
}
message UploadLink { string digest = 1; string url = 2; map<string, string> headers = 3; }
```

`PrepareUpload` runs in one transaction:

1. It sets `collect_after` to at least the deadline on each named blob that is not `deleting` and has a collection time.
2. It inserts a `pending` row with `collect_after` at the deadline for each missing digest.
3. It reads the state of each named blob.

| State after the claim | Answer |
| --- | --- |
| `live` | no link. The worker skips the blob (D-149). An earlier attempt may have confirmed it (D-1000). |
| `pending` | an upload link. An equal upload by two builds does no harm. |
| `deleting` | the digest in `retry`. The worker calls again after 5 s. |

- The deadline MUST be the time of the claim plus `collection.uploadDeadline`.
- A second call of the same build MUST extend the claims of that build to a new deadline.
- An upload link MUST sign the headers `x-amz-checksum-sha256` and `Content-Length` (D-883).
- `headers` MUST carry both values, and the worker MUST send them unchanged.
- The bucket then MUST refuse a body with another checksum, another length, or a changed header.
- The implementation MUST refuse a blob above 5 GiB with `invalid_argument`, because one PUT carries at most 5 GiB.
- The implementation MUST refuse a request of more than 10 000 blobs with `invalid_argument`.
- A digest that does not read `sha256:` and 64 lowercase hex digits MUST fail with `invalid_argument`.

## 8. The core confirms each upload, and FinishBuild links the blobs

```proto
// proto/konfidence/internal/builder/v1/builder_service.proto
rpc ConfirmUpload(ConfirmUploadRequest) returns (ConfirmUploadResponse);

message ConfirmUploadRequest {
  string lease_token = 1;
  repeated string digests = 2;       // blobs that the worker uploaded since its last confirm
}
message ConfirmUploadResponse {
  repeated string retry = 1;         // digests that the worker claims and uploads again
}
```

### 8.1 ConfirmUpload sets a checked blob live

The worker calls `ConfirmUpload` after the blobs of each image (D-1000).
It also calls it after the chart and after the source values (D-1014).

1. `ConfirmUpload` reads the row of each digest in the organisation of the job.
2. It calls HEAD with the checksum mode on for each `pending` row whose claim still runs. No transaction stays open meanwhile.
3. In one transaction, it sets `state = 'live'` on each row whose checksum and size match.

| Row before the call | Answer |
| --- | --- |
| `live` | nothing to do, and no HEAD |
| `pending`, the claim runs, and HEAD matches | `live`, with the collection time of the claim |
| `pending`, and the object is missing or differs | the digest in `retry` |
| `pending`, and `collect_after` lies in the past | the digest in `retry` |
| `deleting`, or no row | the digest in `retry` |

- The update MUST filter on `state = 'pending' AND collect_after >= now()`.
- A row that the collection holds then fails the filter, and its digest goes to `retry`.
- The update MUST keep `collect_after`. A confirmed blob without a reference stays a candidate of the collection.
- For a digest in `retry`, the worker MUST call `PrepareUpload` again, upload the blob, and confirm it.
- A second call with the same digests MUST answer like the first.
- More than 10 000 digests, or a malformed digest, MUST fail with `invalid_argument`, as in `PrepareUpload`.
- A retry of the build MUST NOT upload a confirmed blob again. `PrepareUpload` answers `live` for it (D-149).
- A build that fails for good MUST leave its confirmed blobs to the collection. No reference names them.
- `AuditBlobs` leaves a confirmed blob alone, because it still has a collection time.

### 8.2 FinishBuild links the blobs in one transaction

- `FinishBuild` MUST call `LinkRelease`. It sets `collect_after = NULL` on every blob of the release in the state `live`.
- `FinishBuild` MUST NOT call HEAD.
- When that update touches fewer rows than the release names, the transaction MUST roll back.
- The attempt then fails with a retry. Its public message counts the blobs without a confirmation.
- The transaction MUST insert the reference rows, move the release row to `signing`, and enqueue the signing job.
- It MUST complete the job `BuildRelease` in the same transaction (release spec §6, builder spec §10, D-555).
- The update MUST write each row. A concurrent collection then waits for the row lock and checks the row again.
- A blob that the collection marked `deleting` fails the update. The retry claims and uploads it again.

A plain `SELECT … FOR SHARE` is not enough: the collection then sees the old version of the row.

## 9. Lifecycle rules decide which releases keep their bundle

Only rows in the state `released` count for these rules (D-974).
A release keeps its bundle when one of these holds:

| Reason | Source |
| --- | --- |
| It is among the newest `keep` releases of its application. | D-360, D-887 |
| It is the newest release of its application. | D-887 |
| A slot names it, on any landscape. | D-518 |
| A person kept it by hand. | D-887 |

- Otherwise the lifecycle job MUST remove its bundle once it falls out of the newest `keep`.
- With `maxAge` above zero, the job MUST also remove the bundle of a release older than `maxAge`.
- `maxAge` MUST NOT remove a release that a reason of the table keeps, except the first reason.
- A project MAY override `keep` and `maxAge` for all its applications in `lifecycle_override`. Without one, the configuration file counts.
- A removal MUST delete the reference rows of the release, and call `MarkBundleRemoved` of `release` (D-911).
- A removal MUST keep the envelope pointer. The envelope stays as the signature of the release (D-994).
- `KeepRelease` and `StopKeepingRelease` MUST write the mark through `SetKeptByHand` of `release` (D-975).
- In the same transaction, the job MUST set `collect_after = now() + collection.grace` on each blob that lost its last reference.
- That time is only a hint. The collection checks for references again (section 10).
- The release MUST stay in the history, with its commits and its envelope. It MUST NOT be promoted again.

`ApplyLifecycle` also cleans up failed builds (D-980, D-995):

- It MUST keep the newest failed rows of each application up to `core.builder.keepFailed` (release spec §9).
- For each older failed row, it MUST delete the reference rows and call `DeleteFailedBuilds` of `release`.
- It MUST set the collection time on each blob that lost its last reference, as for a removal.
- It MUST call `DropBuildLogs` of `release` with the time 14 days ago (release spec §10, D-1015).

A promotion and a removal can meet on one release:

- The lifecycle job MUST lock the release row through `LockForRemoval` of `release`, and then check that no slot names it.
- A promotion MUST lock the release row through `LockForPromotion` of `release` before it writes the slot.
- Neither MUST lock the row in its own SQL. Only its owner locks it (db spec §8, D-1013).
- The promotion MUST then check that the bundle of the release still exists.
- A promotion that finds a removed bundle MUST fail with `failed_precondition`, and name the release.

## 10. The collection deletes a blob in two steps

| Kind | Queue | Schedule | Timeout | Attempts | Priority |
| --- | --- | --- | --- | --- | --- |
| `ApplyLifecycle` | `blobs` | every 24 h | 15 min | 3 | Background |
| `CollectBlobs` | `blobs` | every 24 h | 15 min | 3 | Background |
| `AuditBlobs` | `blobs` | every 7 days | 1 h | 3 | Background |

- The core MUST subscribe to the queue `blobs` itself, because only the core holds credentials of the bucket (D-886).
- `CollectBlobs` MUST first finish every row that is already `deleting`, then pick new candidates.

Each batch of `CollectBlobs` takes up to 1 000 blobs:

1. Transaction one selects blobs with `collect_after < now()` and not `deleting`, with `FOR UPDATE SKIP LOCKED`.
2. It sets `deleting` on each candidate that no reference row, envelope pointer, or staged envelope names, and commits.
3. It sets `collect_after = NULL` on each candidate that one of the three names.
4. A `DeleteObjects` call removes the objects of the `deleting` rows from the bucket.
5. Transaction two deletes those rows, only where the state is still `deleting`.

- A crash between the steps MUST leave rows in `deleting`. The next run deletes their objects again, which does no harm.
- `AuditBlobs` MUST find blobs without a reference, an envelope pointer, a staged envelope, and a collection time.
- It MUST set `collect_after = now() + collection.grace` on each of them.
- `PublishKeyset` MUST set that collection time on each envelope that a rotation replaced, through `HintCollection` (D-976).
- It MUST do the same for each staged envelope that the publication dropped, and `StoreManifests` for each one it replaced (D-1207).
- `HintCollection` MUST set `collect_after = now() + collection.grace` on each named blob that is not `deleting`.
- It MUST keep a later `collect_after`. The collection still checks for references (section 10).
- `AuditBlobs` MUST log the count it found. A count above zero points at a missed hint.
- A failed `DeleteObjects` entry MUST keep its row in `deleting` for the next run.

## 11. Links carry a digest, never a path

```go
// Link returns a download link for one blob of an organisation.
// For a landscape, it uses presignEndpoint. For a component, it uses endpoint.
func (s *Store) Link(ctx context.Context, org uuid.UUID, digest Digest, audience Audience) (Link, error)
```

- A download link MUST be valid for `linkLifetime`, 15 min by default (D-370).
- A link for a landscape MUST use `presignEndpoint`, and a link for a component MUST use `endpoint` (D-889).
- The core MUST hand out a link only for a blob in the state `live`.
- FetchFile MUST answer `not_found` for a digest that no slot of the landscape needs (bridge protocol spec §12).
- FetchFile MUST resolve a manifest digest to the blob of the current envelope of its release (D-906).
- The signer MUST get links only for the blobs of its job (D-884).

## 12. The page Bundle store shows the space and the rules of a project

```proto
// proto/konfidence/blob/v1alpha1/bundle_store_service.proto
service BundleStoreService {
  rpc GetBundleStore(GetBundleStoreRequest) returns (BundleStore);            // project.read
  rpc UpdateLifecycleRules(UpdateLifecycleRulesRequest) returns (BundleStore); // project.edit, etag
  rpc ListStoredReleases(ListStoredReleasesRequest) returns (ListStoredReleasesResponse); // project.read
  rpc KeepRelease(KeepReleaseRequest) returns (StoredRelease);                // project.edit
  rpc StopKeepingRelease(StopKeepingReleaseRequest) returns (StoredRelease);  // project.edit
  rpc PreviewCleanup(PreviewCleanupRequest) returns (PreviewCleanupResponse); // project.edit
  rpc CleanUp(CleanUpRequest) returns (CleanUpResponse);                      // project.edit, preview token
}

message ListStoredReleasesRequest {
  string organisation_id = 1;
  string project_id = 2;
  string application_id = 3;          // optional filter
  int32 page_size = 4;
  string page_token = 5;
}
message ListStoredReleasesResponse { repeated StoredRelease stored_releases = 1; string next_page_token = 2; int32 total_size = 3; }
message StoredRelease {
  string release_id = 1;              // rel_…
  string application_id = 2;          // app_…
  uint64 number = 3;
  google.protobuf.Timestamp released_at = 4;
  uint64 bundle_bytes = 5;            // as release spec §8 counts it (D-1105)
  repeated KeepReason reasons = 6;    // empty: the next ApplyLifecycle removes the bundle
}
enum KeepReason {
  KEEP_REASON_UNSPECIFIED = 0;
  KEEP_REASON_NEWEST = 1;             // the newest release of its application
  KEEP_REASON_NEWEST_N = 2;           // among the newest `keep`
  KEEP_REASON_SLOT = 3;               // a slot names it
  KEEP_REASON_BY_HAND = 4;            // a person kept it
}
message PreviewCleanupResponse {
  repeated StoredRelease releases = 1; // the releases that would lose their bundle
  uint64 freed_bytes = 2;
  google.protobuf.Duration grace = 3;  // collection.grace
  string preview_token = 4;
}
message CleanUpResponse { string job_id = 1; } // job_…, the enqueued ApplyLifecycle
```

The page follows web spec §9s (D-1108).

| Field of `BundleStore` | Content |
| --- | --- |
| `used_bytes` | the size of the distinct blobs that the kept releases of the project name, envelopes included |
| `kept_releases` | the count of releases with a bundle |
| `keep`, `max_age` | the rules of the project, or the defaults of the installation |
| `rules_source` | `INSTALLATION` or `PROJECT` |
| `etag` | the version of the rules (D-538) |

- `used_bytes` MUST count a blob that two projects share in both. The page says so in its help text.
- `UpdateLifecycleRules` MUST refuse `keep` outside 3 to 50 with `invalid_argument`.
- It MUST refuse a `max_age` that is not a whole number of days, or above 3650 days. Zero turns the age off.
- The core MUST refuse to start when `lifecycle.maxAge` breaks the same rule.
- `ListStoredReleases` MUST list only released rows with their bundle, by application, then newest first.
- `reasons` MUST hold every reason of section 9 that holds for the release.
- An empty override MUST bring back the defaults of the configuration file.
- `PreviewCleanup` MUST list each release that would lose its bundle, and the bytes that the collection would free.
- The token MUST be the SHA-256 over the project ID, the rules version, and the sorted release IDs.
- Nothing signs or stores the token (D-995). A forged token can only match the real list.
- `CleanUp` MUST compute the token again, and refuse a mismatch with `aborted`. The page then shows the new preview.
- `CleanUp` MUST enqueue `ApplyLifecycle` for the project with the priority Interactive, and return at once.
- The freed bytes leave the bucket only after `collection.grace`. The preview MUST return it in `grace`.
- `CleanUp` MUST return the ID of the job that it enqueued.
- The MVP sets no quota (D-891).

## 13. Conformance is tested through outcomes

Each test guards an outcome that a person or an operator notices (TC-39).

| Test | Outcome |
| --- | --- |
| a build reuses a blob while the collection runs, in both orders, with two scripted connections | the release deploys, and its blob exists |
| a build fails after half its images, then retries | the retry uploads only the other half |
| a build fails for good after its uploads | its unlinked blobs leave the bucket at the first collection after the claim |
| a release loses its bundle | it keeps its envelope, and the history shows its signature |
| 21 failed builds of one application | the oldest one and its blob references go, and released rows stay |
| a soak test of builds, lifecycle, and collection for 10 min | every reference names a `live` blob, and HEAD finds each one |
| an upload with a wrong body, a wrong length, or a missing checksum header, on AWS S3 and on MinIO | the bucket refuses it, and no build uses the blob |
| a rollback to a release while the lifecycle job removes it | either the rollback deploys the full bundle, or it fails and names the release |
| a crash of the collection between `DeleteObjects` and the row delete | the next run finishes, and no row points at a missing object |
| two projects build the same chart | the bucket holds one object, and each page counts it |
| a project sets `keep` to 3 | the fourth-newest release loses its bundle at the next run, and stays in the history |
| a release runs on a landscape and falls out of `keep` | its bundle stays |
| a person keeps a release by hand | no rule removes its bundle |
| a cleanup after a new release arrived | the cleanup refuses the old preview and shows the new one |
| a person keeps a release that is also the newest | the list names both reasons, and Stop keeping leaves the bundle |
| a bridge fetches a digest of another organisation | the core answers `not_found` |
| `auth.mode: static` with a rotated secret file | uploads keep working without a restart |

Two tests need slots, which M4 writes: the rollback during a removal, and the release on a landscape (D-954).

The package `blobtest` MUST offer a store on MinIO for tests of other packages, started once per test run.

## 14. The bundle store changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| change `keep` or `maxAge` | yes | The next lifecycle run applies it. A smaller value removes bundles after `collection.grace`. |
| move to another bucket | no | Copy every object, switch the configuration, then keep the old bucket for one `collection.grace`. |
| partition `blob` and `release_blob` | no | Add `organisation_id` to `release_blob` first. Partition by its hash at about 300 M references (D-885). |
| add the web identity of Konfidence to `auth.mode` | yes | Add the value. Old files keep their mode. |
| change the object key | no | Write a new key format beside the old one, and copy before the switch. |

## 15. Version 0.5.0 does not cover these cases

- Uploads in several parts, for a blob above 5 GiB.
- The deletion of every blob of an organisation after its grace period (KR-10). The slice of organisation deletion adds it.
- A rebuild of a release whose bundle the store removed.
- Quotas per organisation or per project (D-891).
- Client-side encryption of value blobs. The bucket encrypts them at rest (D-890).
