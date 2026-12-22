# controlplane/core/internal/release

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `release` owns the schema `release`: one counter row per application, one row per release number, and the commit rows.
- A row moves `building` → `signing` → `released`, or to `failed`. A released row never changes state and never goes away.
- History and promotion read only `released` rows. `ListReleases` shows other states only through the filter `state`.
- `StartBuild` takes the next number from `release.counter` and writes the row, the commits, and `BuildRelease` in the caller's transaction.
- Never compute a number as the highest plus one. A deleted row leaves a gap, and a number never repeats.
- `ResolveBuild` locks the counter row, then matches the hash. A released match with its bundle deletes the build's row and moves its commits.
- A match on a row in `building` or `signing` fails the attempt with `aborted`. A removed bundle never matches.
- The broker hooks of `BuildRelease` and `SignRelease` set `failed` and copy the public message. `RetryJob` sets `building` or `signing` again.
- A retry whose row the cleanup removed fails in the hook, and `RetryJob` answers `failed_precondition`.
- The manifest field `created_at` is the row's `created_at`, the build start. `released_at` serves the display only.
- `FinishRelease` calls `LockCurrent` of `keyset` first. It answers `aborted` when a newer keyset got published during the signature (D-1001, D-1207).
- The envelope pointer counts as a reference, so a removed bundle keeps its envelope.
- `blob`, `slot`, and `registry` read rows only through `exports.sql`. `registry` finds the application of a build there.
- `release` serves `BuilderService` and `SignerService`. It calls `blob`, `registry`, and `keyset` through interfaces handed in at construction.
- Lock a release row only through `LockForRemoval` or `LockForPromotion`. No other package locks it.
- `blob` calls `MarkBundleRemoved`, `SetKeptByHand`, and `DeleteFailedBuilds`. The handler of `PublishKeyset` calls `SwitchEnvelope`. `release` never imports `blob`.
- `release.build_log` keeps one log per attempt. It holds at most the first and the last 512 KiB. `AppendLog` is idempotent by offset. `ApplyLifecycle` drops logs after 14 days.
- `GetBuildLog` needs `release.create`. The worker redacts before it sends; the core never redacts.
- `CreateRelease` takes no commit (D-1011).
- A pin carries `size_bytes`, an image also `platforms`, from the build record. `bundle_bytes` comes from `blob` and is 0 without the bundle (D-1105).
- `core.builder.keepFailed` keeps 20 failed rows per application by default, from 1 to 100.
- Log IDs and numbers only. Never log a ref, an image reference, or a failure message.
