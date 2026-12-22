# controlplane/core/internal/slot

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `slot` owns the schema `slot` with one table, `slot.slot`.
- A slot holds the organisation, the application, the landscape, and the release. It stays unique per application and landscape.
- A slot always names a release in 0.1.0. Removal by an empty slot comes later.
- `exports.sql` grants every column of the table to `blob`. The lifecycle job reads it after `FOR UPDATE` on the release row.
- Nothing writes a slot before M4. Add no write function and no RPC before then.
- Add the values digest and the promotion sequence only with their writers in M3 and M4.
