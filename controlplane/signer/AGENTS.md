# controlplane/signer

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `release` serves `SignerService` in the core. A dead `SignRelease` marks its release row `failed`.
- The signer never opens the database. It reaches the core only through `JobService` and `SignerService`.
- The signer KEK wraps every keyset key. The core stores the wrapped bytes and never holds the KEK.
- One root signs the keysets of every organisation. Each organisation has its own keyset chain.
- A keyset holds the intent, manifest, and log keys. No bundle key exists, and no engine verifies a signature.
- Without the KEK or a root file, the signer claims no job, and readiness names the file.
- Before it signs a release, the signer recomputes the chart and values digests and the release hash.
- The signer composes the release manifest itself, with deterministic encoding. `created_at` is the build start of the release row.
- `FinishRelease` answers `aborted` when a newer keyset got published meanwhile. Sign again with the current keyset.
- A slot names the SHA-256 of the manifest payload, so a new signature never changes the digest.
- A rotation stages the keyset, signs every kept manifest again, and only then publishes. A removed bundle keeps its old envelope.
- A staged envelope counts as a reference until `PublishKeyset` switches the release to it.
- The signer verifies an old envelope before it signs its payload again.
- `konfidence signer keys init` and `rotate-root` never overwrite a file and never print a seed.
- In the MVP, the signer signs an intent without a proof check. The intent spec of M4 defines `SignIntent` (D-1250).
- `SignCheckpoint` and the proof check come with the log after the MVP. Each keyset still holds its log key.
