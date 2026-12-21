# controlplane/core/internal/keyset

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `keyset` owns the schema `keyset`: keysets, keys, staged envelopes, one rotation row per organisation, and the root report.
- A keyset is `staged` or `published`. A published keyset never changes, and a staged one never goes away.
- The core stores keyset keys only wrapped. It never holds the signer KEK and never unwraps a key.
- Never log a wrapped key, a public key, or an envelope. Log IDs and numbers only.
- `release` serves `SignerService` and hands the seven keyset methods to this package. Their messages live in this spec.
- `CheckKeys` stops the signer only on a KEK mismatch, or when no current keyset names a reported root.
- An organisation is due without a keyset, at half-life, on a newer root, or after `StartKeysetRotation`.
- `CreateOrganisation` calls `Begin` in its transaction. `EnqueueDueKeysets` enqueues a job per due organisation, also beside an open one.
- `StageKeyset` takes only the next number, and answers `aborted` for another staged keyset of it. `PublishKeyset` of a published number completes the job.
- `PublishKeyset` locks the rotation row `FOR UPDATE`. `FinishRelease` calls `LockCurrent`, which locks it `FOR SHARE`.
- `keyset` never imports `release` or `blob`. The handler of `release` switches envelopes and hints the collection.
- Bridges get only published keysets, through `Chain`, from keyset 1. The public API never returns the chain.
- `KeysetService` reads with `key.read`. `StartKeysetRotation` needs `key.edit`, sudo mode, and a `request_id`.
- Organisation admins see `BLOCKED` and the key expiry. Only superadmins see roots, through `ListSigningRoots`.
- The re-signing of kept releases (`ListManifests`, `StoreManifests`, the envelope switch) comes with M2f.
- No configuration key. Lifetimes and the root warning stay under `signer.*`.
