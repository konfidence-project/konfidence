# controlplane/core/internal/blob

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- One S3 bucket per installation. Every object lives at `orgs/<organisation ID>/blobs/sha256/<hex>`.
- Only the core holds credentials of the bucket. Everybody else gets a presigned link per digest.
- An upload link signs `x-amz-checksum-sha256` and `Content-Length`, so the bucket refuses a wrong body.
- `release_blob` names a blob by its numeric ID, never by its digest.
- `PrepareUpload` claims every blob of a build until its deadline. `FinishBuild` checks each new blob with HEAD.
- `FinishBuild` marks the blobs live with an UPDATE, never only with `FOR SHARE`.
- The collection marks `deleting`, deletes the objects, then deletes the rows. A crash repeats safely.
- The lifecycle job locks the release row with `FOR UPDATE`. A promotion locks it with `FOR SHARE`.
- A removed bundle keeps the release in the history. Nobody can promote it again.
- The bucket lives in the configuration file under `core.store`. A project may override `keep` and `maxAge`.
