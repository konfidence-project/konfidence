# controlplane/scanner

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- List refs first. Fetch only if a tip changed, with depth 1 and `--filter=blob:none`. Never fetch deeper.
- Compare the Git object IDs of the configured paths. Never check out files.
- Use a new directory per scan and delete it afterwards.
- Report tips and path states through `RecordScan`. The core compares them and starts the builds.
- `repository` serves `ScannerService` in the core.
- The core starts each build through `StartBuild` of `release`, in the transaction of `RecordScan`. Its commit rows stay unchecked.
- Take the credential from `GetScan`, sealed to a throwaway job key through `SealForWorker` or `SealGitHubAppToken`. Never write it to disk, a log, a command line, or a URL.
- A ref without a recorded tip gets a fetch, also when the listed tip looks known. A new application needs its path states.
- A webhook only starts a scan. Read nothing from it but the repository name. A later slice builds webhooks (D-1020).
- A failing repository keeps its interval, even when a new application names an unrecorded path (D-1258).
- `GetScan` and `RecordScan` accept only the lease of the scan of that repository (D-1259).
- When `GetScan` cannot seal the credential, the core records the failure and the scanner returns nil (D-1260).
- List only the tags below the prefix of a pattern, and stop a listing above `limits.listSize` (D-1261).
- "Scan now" is `RepositoryService.ScanRepository`. It raises a waiting scan to Interactive instead of adding one.
- Report a failed scan through `RecordScan` with a `ScanError` code and return nil. The core slows the repository down; the UI writes the text.
- Tests reach a local Git server from `internal/gittest` only through an option of `scanner.ComponentWith`, never a configuration key.
