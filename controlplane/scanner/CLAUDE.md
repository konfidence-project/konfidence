# controlplane/scanner

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- List refs first. Fetch only if a tip changed, with depth 1 and `--filter=blob:none`. Never fetch deeper.
- Compare the Git object IDs of the configured paths. Never check out files.
- Use a new directory per scan and delete it afterwards.
- Report tips and path states through `RecordScan`. The core compares them and starts the builds.
- `repository` serves `ScannerService` in the core.
- The core starts each build through `StartBuild` of `release`, in the transaction of `RecordScan`. Its commit rows stay unchecked.
- Take the credential from the job, sealed to a throwaway job key through `SealForWorker`. Never write it to disk, a log, a command line, or a URL.
- A webhook only starts a scan. Read nothing from it but the repository name.
- Report a failed scan through `RecordScan` and return nil. The core slows the repository down.
