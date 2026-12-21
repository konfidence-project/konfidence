# controlplane/core/internal/release

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `release` owns the schema `release`: one counter row per application, one row per release number, and the commit rows.
- A row moves `building` → `signing` → `released`, or to `failed`. A released row never changes state and never goes away.
- History and promotion read only `released` rows. `ListReleases` shows other states only through the filter `state`.
- `StartBuild` takes the next number from `release.counter` and writes the row, the commits, and `BuildRelease` in the caller's transaction.
- Never compute a number as the highest plus one. A deleted row leaves a gap, and a number never repeats.
- `ResolveBuild` locks the counter row, then matches the hash. A released match with its bundle deletes the build's row and moves its commits.
- A match on a row in `building` or `signing` fails the attempt with `aborted`. A removed bundle never matches.
- The broker hook of `BuildRelease` sets `failed` and copies the public message. `RetryJob` sets `building` again.
- The manifest field `created_at` is the row's `created_at`, the build start. `released_at` serves the display only.
- `FinishRelease` answers `aborted` when a newer keyset got published during the signature (D-1001).
- The envelope pointer counts as a reference, so a removed bundle keeps its envelope.
- `blob`, `slot`, and `registry` read rows only through `exports.sql`. `registry` finds the application of a build there.
- `blob` calls `MarkBundleRemoved`, `SetKeptByHand`, `SwitchEnvelope`, and `DeleteFailedBuilds`. `release` never imports `blob`.
- `core.builder.keepFailed` keeps 20 failed rows per application by default, from 1 to 100.
- Log IDs and numbers only. Never log a ref, an image reference, or a failure message.
