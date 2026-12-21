# controlplane/core/internal/blob

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- One S3 bucket per installation. Every object lives at `orgs/<organisation ID>/blobs/sha256/<hex>`.
- Only the core holds credentials of the bucket. Everybody else gets a presigned link per digest.
- An upload link signs `x-amz-checksum-sha256` and `Content-Length`, so the bucket refuses a wrong body.
- `release_blob` names a blob by its numeric ID, never by its digest.
- `PrepareUpload` claims every blob of a build until its deadline. A `live` blob gets no link.
- `ConfirmUpload` checks each uploaded blob with HEAD and sets it `live`. It keeps the collection time of the claim.
- `FinishBuild` calls no HEAD. It clears the collection time of `live` blobs with an UPDATE, never only with `FOR SHARE`.
- Fewer `live` rows than the release names roll `FinishBuild` back, and the build retries.
- The collection marks `deleting`, deletes the objects, then deletes the rows. A crash repeats safely.
- Only `released` rows count for the lifecycle rules. The lifecycle job also drops failed rows beyond `core.builder.keepFailed`.
- The lifecycle job locks the release row through `LockForRemoval` of `release`, then reads the export of `slot`. Never lock it in blob SQL.
- A removed bundle keeps the release and its envelope in the history. Nobody can promote it again.
- The envelope pointer of a release row and a staged envelope of `keyset` count as references for the collection and `AuditBlobs`.
- `release` serves the worker services and calls `Claim`, `Check`, `Confirm`, and `LinkRelease`. `Check` runs HEAD outside any transaction.
- `ApplyLifecycle` also drops build logs older than 14 days through `release`.
- Write release rows only through the functions of `release`. `release` never imports `blob`.
- The cleanup preview token is an unsigned SHA-256 over project, rules version, and release IDs.
- The bucket lives in the configuration file under `core.store`. A project may override `keep` and `maxAge` in `blob.lifecycle_override`.
- `maxAge` counts whole days, at most 3650. `ListStoredReleases` names the reasons that keep each bundle. The preview returns `grace`, and `CleanUp` returns its job ID (D-1108).
- `HintCollection` sets the collection time on envelopes that a keyset publication replaced or dropped.
