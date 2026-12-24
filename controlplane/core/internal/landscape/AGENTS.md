# controlplane/core/internal/landscape

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `landscape` owns landscapes, landscape groups, and the enrolment rule of an organisation, in the schema `landscape`.
- `CreateLandscape` writes `PENDING` without key and code. `IssueEnrolmentCode` returns a code for a pending online landscape (D-964).
- A code holds at least 128 bits. Store only its hash. It lasts `core.enrolment.codeLifetime`, 24 h by default, for its first use.
- A new code replaces the old one and drops a received key with its confirmation. An approval survives.
- `Enrol` stores the bridge key and binds the code. A mode mismatch stores nothing and answers `CONNECTION_MODE_MISMATCH` (D-965).
- A landscape reaches `ENROLLED` once a person confirmed its key and an Administrator approved it. An Administrator's confirmation approves too (D-966).
- Only an Administrator approves: the handler checks the role after `landscape.manage`. M3 builds approved enrolment only (D-967).
- The fingerprint is 64 hex digits in any case (D-969). A pending landscape shows key received, confirmed, and approved.
- A new landscape starts in open-deploy mode. Open deploy counts as a grant to every project (D-827, D-838).
- A method on one landscape scopes by `landscape_id`. Group creates take a `request_id` (D-915, D-918).
- `SetLabels` replaces every label of a landscape (D-922).
- `landscape.manage` creates landscapes, issues codes, sets labels, and switches the deploy mode (D-842). The operator on the cluster needs none.
- A switch to grant mode approves a grant for every project with a slot there, so nothing stops (D-844).
- Every member reads name, labels, and deploy mode of every landscape. The wizard marks grant-mode ones inactive (D-845).
- A group selects landscapes by labels at read time, through `Members`.
- The wizard counts landscapes by label itself, also pending ones (D-937). The API returns the enrolled count.
- Log IDs only. Never log a name, a label, a code, a fingerprint, or a key.
- Until the fake exists, initial key-binding tests may use a test-only direct gRPC caller against the real bridge port (D-1264). Complete enrolment tests use the bridge fake. Deploy tests run in M4 (D-957).
