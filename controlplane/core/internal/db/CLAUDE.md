# controlplane/core/internal/db

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Write functions take `db.Tx`, read functions take `db.Reader`. No exported function of a capability takes `*Pool`.
- Only a Connect handler, a broker call, or a schedule opens a transaction with `InTx`. Never nest one.
- Read Committed by default. Ask for Serializable when the transaction needs it; `InTx` then retries 3 times.
- Never call another component inside a transaction. Enqueue a job instead.
- Each capability owns the schema of its name. Qualify every table with its schema.
- An update sets `updated_at = now()` and `version = version + 1` and filters on the read version. No match returns `db.ErrStale`, answered as `aborted`.
- Read another capability's table only through the columns its `exports.sql` grants. Never write, lock, or truncate it.
- A foreign key into another schema targets `id` and never cascades.
- One migration changes one schema: `NNNNN_<schema>_<what>.sql`.
- A change to an exported column updates every reader in the same pull request.
- The ownership test runs each generated query under the role of its capability. Fix the query, not the test.
