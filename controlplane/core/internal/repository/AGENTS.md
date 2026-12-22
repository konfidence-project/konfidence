# controlplane/core/internal/repository

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `repository` owns the repositories of a project and their credentials, in the schema `repository`.
- A repository lives on `github.com`. Store the canonical URL, and keep one row per URL and project (D-520).
- `CreateRepository` returns the existing row for a known URL and changes nothing.
- `CreateCredential` calls `request.Find`, then encrypts the secret with the `GIT_CREDENTIAL` key of the organisation, then writes in `request.Do`. Store only the ciphertext.
- No answer and no log line holds a secret, a ciphertext, a URL, or a credential name.
- A Developer creates repositories and credentials, because the wizard creates them in place (D-825).
- A Personal Access Token gets its token type from its prefix at create: `ghp_` classic, `github_pat_` fine-grained. Refuse every other prefix.
- `PullSecret` hands `registry` the credential of a repository for a pull from `ghcr.io`. Only a classic token or an App serves it.
- The schema checks the URL forms and the App IDs. Only the shape of a secret stays in Go (D-930).
- A new credential of a repository applies to every application that reads it (D-938).
- `CreateRepository` takes no `request_id`. A known URL already returns the first row (D-918).
- `repository` serves `ScannerService` (scanner spec §7) and owns the scan state, `ref_tip`, and `path_state`. Path states are per application.
- A success resets the interval to 3 min. From the third failure in a row it doubles, from 6 min up to 1 h. The third sets `failure_notified`.
- `ScanRepository` and a new credential start an Interactive scan, or raise the waiting one. `ScanState` carries a code, never a text. `SCANNING` means the job of `scan_job_id` waits or runs.
- Test outcomes through the public API, as section 8 lists.
