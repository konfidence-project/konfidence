# Scanner specification

**Version:** 0.2.3 · **Status:** draft · **Decisions:** D-011, D-018, D-034, D-146, D-490, D-492, D-496, D-501 to D-505. Also D-519 to D-522, D-525, D-529 to D-531, D-553, D-555. Also D-974, D-977, D-990, D-991, D-735, D-1009, D-1016
**Implementation plan:** `docs/design/build-plan.md`: phase 6

The scanner finds out which applications changed in Git and reports them to the core.
It builds nothing and decides nothing about a rollout.
Read this spec before you change a scan, a webhook, or the rule that starts a build.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/scanner`.
"The core" means `konfidence.cloud/controlplane/core`. It owns every table that this spec names.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Source | One repository, one branch or tag pattern, and the configured paths of one application (D-019, D-501). |
| Configured path | A file or a folder that an application reads: its chart, or a values file. |
| Tip | The commit that the branch or the tag pattern of a source points at now. |
| Path state | The Git object ID of each configured path at one commit. A missing path has the state "missing". |
| Sweep | The periodic job that starts the due scans (D-519). |
| Scan | One job that reads one repository for one project (D-520). |
| Build | A release row in the state `building` (release spec §2). It carries its release number from its start (D-495). |

## 3. A scan lists refs first and fetches only on a change

```text
sweep, every 1 min ──► core: which repositories are due? ──► one scan job each
GitHub webhook ──► core ──► keyring checks the signature ──► one scan job
"Scan now" in the UI ──► core ──────────────────────────────► one scan job

scan ──1── credential ◄── core ◄── keyring
     ──2── list refs ───► GitHub        same tip as last time: report it, done
     ──3── fetch the tip, depth 1, no file contents
     ──4── read the object IDs of the configured paths, delete the clone
     ──5── report tips and path states ──► core ──► one build per changed application
```

## 4. The catalog declares two kinds on two queues

| Kind | Queue | Timeout | Attempts | Priority | Right |
| --- | --- | --- | --- | --- | --- |
| `SweepRepositories` | `scan-sweeps` | 30 s | 3 | Background | `installation.operate` |
| `ScanRepository` | `scans` | 3 min | 3 | Normal | `project.edit` |

- The scanner MUST own both queues. A slow scan never delays a sweep (D-238).
- `SweepRepositories` MUST run every minute through `jobs.Every` (D-254, D-519).
- The sweep handler MUST ask the core to start the due scans. The core selects them and enqueues the jobs in one transaction.
- A repository is due when its last scan started at least its scan interval ago. The interval is 3 min (D-018).
- The core MUST NOT enqueue a scan for a repository of a project while another one waits. The waiting scan reads the latest state anyway.
- A scan that a person starts MUST have the priority Interactive.
- `ScanRepository` MUST carry only the ID of the repository. Its scope is the project.

## 5. Listing refs answers most scans

- The scanner MUST list only the refs that the sources of the project follow, through protocol version 2.
- For a branch, the tip MUST be the commit of that branch.
- For a tag pattern, the tip MUST be the commit of the matching tag with the highest semantic version.
- The scanner MUST ignore a matching tag that is no semantic version.
- If every tip equals the recorded one, the scanner MUST report that and stop without a fetch.
- If several commits arrived since the last scan, only the tip counts (D-492).
- The scanner MUST NOT compare histories. A force push is a changed tip like any other (D-505).

## 6. The fetch brings folders and no file contents

The scanner runs the `git` binary. The commands below are the contract:

```text
git init --quiet <empty directory>
git fetch --quiet --depth 1 --filter=blob:none <url> <tip>
git ls-tree <tip> -- <configured path>
```

- The scanner MUST fetch each changed tip by commit ID, with depth 1 (D-525).
- It MUST NOT fall back to a deeper or a full fetch.
- It MUST set `GIT_NO_LAZY_FETCH=1` for every command after the fetch, so that no command fetches file contents.
- It MUST NOT check out files.
- It MUST use a new directory for each scan and delete it afterwards, also after a failure (D-529).
- It MUST delete leftover directories when it starts.
- It MUST ignore the system and user configuration of Git, and it MUST disable hooks and terminal prompts.
- It MUST NOT fetch submodules or LFS objects. A configured path inside or on a submodule MUST fail the scan (D-531).

Measured on 2026-12-17 against `github.com/kubernetes/kubernetes`, from one developer machine:

| Command | Time | Size |
| --- | --- | --- |
| list one branch | 0.8 s | none |
| fetch with depth 1 and `blob:none` | 1.0 s | 1.3 MB |
| fetch with depth 1 and all files | 10.1 s | 49 MB |

## 7. The core starts a build for each changed application

```proto
// proto/konfidence/internal/scanner/v1/scanner_service.proto (D-552, D-553)
// The caller holds the lease of its job (D-258).
service ScannerService {
  rpc StartDueScans(StartDueScansRequest) returns (StartDueScansResponse);
  rpc GetScan(GetScanRequest) returns (GetScanResponse);          // sources, recorded tips, credential
  rpc RecordScan(RecordScanRequest) returns (RecordScanResponse); // tips and path states, or a failure
}
```

- `repository` MUST serve `ScannerService` in the core (D-1016). It calls `StartBuild` of `release` for each build.
- `RecordScan` MUST compare the path states of each application with the recorded ones, and store the new ones.
- A difference MUST create one build with the newest known commit of every source of the application (D-502).
- `RecordScan` MUST create the build through `StartBuild` of `release`, in its own transaction (release spec §5, D-990).
- `StartBuild` takes the release number, writes one commit row per source, and enqueues `BuildRelease`.
- A commit row MUST name the repository, the branch or the matching tag, and the tip (D-977).
- The scanner checks no signature. The signed-commit mark of the row stays unchecked until M2c (D-761, D-990).
- Until M2c runs a builder, `BuildRelease` waits in the queue `builds` and uses no attempt (D-990).
- `RecordScan` MUST complete the job `ScanRepository` in the same transaction (D-555). The ack of the jobs library afterwards changes nothing.
- An application whose path states stay the same MUST get no build, even if its repository has a new commit.
- An application without a recorded state counts as changed. It MUST wait until each of its repositories has one scan.
- The core MUST refuse the result of a scan that started before the last recorded scan of the same repository.
- `RecordScan` MUST accept the same result twice.
- Path states only decide whether a build starts. They are no part of the release hash, which the builder spec defines.
- A build with the content of an earlier release joins that release at its hash (release spec §6, D-991).

## 8. A webhook only asks for a scan

- The core MUST receive webhooks of GitHub on its public port, at one URL per project (D-146, D-503).
- The core MUST hand the raw body and the header `X-Hub-Signature-256` to the keyring, which checks the HMAC-SHA-256.
- The core MUST answer `401` to a wrong or missing signature, and start nothing.
- From a valid webhook, the core MUST read only the name of the repository, and start a scan for it.
- The core MUST NOT take a commit, a branch, or a path from a webhook.
- The core MUST answer a valid webhook for an unknown repository like one for a known repository.

## 9. The scanner gets its credential for one job

| Credential | What the scanner receives |
| --- | --- |
| Personal Access Token | the token, sealed to the job key |
| SSH key | the private key, sealed to the job key, for the lifetime of the job |
| GitHub App | an installation token. The key of the App stays in the keyring. The call that gets the token is open. Plan 12 specifies it (D-1009). |

- The first release MUST read from `github.com` only (D-504).
- The scanner MUST get the credential through the core from the keyring, for each job (D-522).
- The scanner MUST create a throwaway job key pair per job, and send its public key with `GetScan` (D-735).
- The core MUST hand over a token or an SSH key only through `SealForWorker` of the keyring (keyring spec §6.5).
- The scanner MUST open the seal with its private job key, and keep both in memory only.
- It MUST NOT write a credential to disk, to a log, to a command line, or into a Git URL.
- For SSH, it MUST accept only the host keys of GitHub that ship with Konfidence (D-034, D-504).
- It MUST refuse a redirect to another host.

## 10. A failing repository gets fewer scans

- A failed scan MUST report its failure through `RecordScan` and then return nil. The next sweep retries it.
- After 3 failures in a row, each further failure MUST double the scan interval, up to 1 h (D-521).
- A success MUST reset the interval to 3 min.
- A webhook and "Scan now" MUST start a scan at once, whatever the interval.
- On the third failure, the core MUST start one job for the notifier. It MUST NOT repeat that message before a success.

| Failure | Text in the UI |
| --- | --- |
| GitHub refuses the credential | the credential cannot read the repository |
| the repository does not exist | the repository does not exist, or the credential cannot see it |
| no ref matches | no branch or tag matches `<ref>` |
| a limit or a timeout | the repository exceeds the limit `<name>` |
| a submodule or a missing object | the path `<path>` needs a feature that Konfidence does not support |
| anything else | the fixed text of D-267 |

## 11. Every limit is a setting

| Setting in the section `scanner` | Default |
| --- | --- |
| `concurrency` | 10 scans per process |
| `limits.listTimeout` | 15 s |
| `limits.fetchTimeout` | 60 s |
| `limits.repositorySize` | 500 MB |
| `workDir` | a folder below the temporary directory of the system |

- D-530 fixes these values. They are starting values and no result of a load test.
- The scanner MUST stop a fetch that exceeds `limits.repositorySize` while it runs, not after it.
- It MUST stop a `git` process and all its children when the timeout ends or the job loses its lease.

## 12. Conformance is tested through outcomes

Each test guards an outcome that a user notices (TC-39). The tests use a local Git server instead of GitHub.

| Test | Outcome |
| --- | --- |
| a commit changes the chart of an application | one build starts, with that commit, and the next release number |
| a commit changes only a file outside the configured paths | no build starts |
| one commit changes one of five applications in a repository | only that application gets a build |
| three commits arrive between two scans | one build starts, for the newest |
| a force push replaces the branch with the same content | no build starts |
| a commit in the values repository only | one build starts, with the newest commit of both repositories |
| an older scan reports after a newer one | no build of the older commit starts |
| a new tag `v1.10.0` next to `v1.9.0` | the build uses `v1.10.0` |
| a webhook with a wrong signature | the caller gets `401`, and no scan starts |
| a webhook that names a commit which does not exist | a scan starts and finds the real tip |
| an expired credential | the UI names the cause, the project gets one message, and scans slow down |
| the credential works again, and someone presses "Scan now" | the scan runs at once, and the interval is back at 3 min |
| a repository above the size limit | the scan fails with the name of the limit, and other repositories continue |

## 13. The scanner changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| change a limit or an interval | yes | Change the setting and restart. |
| change how a path state is computed | no | Version the state. Record the new version without a build, then compare. |
| add another Git host | yes | Add its host keys, its credential form, and its webhook check. |

## 14. Version 0.2.3 does not cover these cases

- The call that gets an installation token of a GitHub App for a job. Plan 12 specifies it (D-1009).
- The rate limits of GitHub for listing and fetching. Check them before the first load test.
- GitHub Enterprise Server, and every Git host other than `github.com`.
- Submodules and LFS (D-531).
- Change detection for charts from OCI and HTTP (R-021). A user creates such a release on demand (D-508).
- Tag patterns for tags that are no semantic versions.
