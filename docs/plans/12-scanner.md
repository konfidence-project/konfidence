# Plan 12: A new commit to the chart path starts a release build

**Slice:** scanner · **Branch:** `feat/scanner` · **Status:** built
**Specs:** the table "The slice implements these spec sections" names each spec and its version.
**Decisions:** D-018, D-490 to D-533, D-552 to D-555, D-557, D-735, D-832, D-879, D-913.
Also D-974, D-977, D-990, D-991, D-1007, D-1009 to D-1011, D-1016, D-1018 to D-1037, and D-1257 to D-1262.

Status values: draft, approved, built, merged.

## The slice ends when the exit check passes

- Outcome: a commit to the chart path starts the next release build. A broken credential shows its cause.
- Exit check: test case T-E, run by `mise exec -C /Users/fkasper/orca/workspaces/konfidence-v2/job-broker-setup -- task lint test`.

T-E runs the core, the keyring, and the scanner in one process against a local Git server:

1. A Developer creates an application with a chart source and a values source over the public API.
2. Within one sweep, `GetApplication` shows each source `SCANNED`.
   Release 1 sits in `building` with one commit row per repository, and `ListJobs` shows its `BuildRelease` waiting.
3. A commit changes the chart path, and the Developer calls `ScanRepository`. Release 2 starts with the new commit.
4. A commit changes only a file outside the configured paths, and a scan runs. No release starts.
5. The chart repository moves to a token that the server refuses. Its source shows `FAILING` with `CREDENTIAL_REFUSED`.
6. Two more scans fail. The source shows `SLOWED`, and `next_scan_at` lies 6 min after the third failure.
7. The repository moves to a working credential. A scan runs at once, and the source shows `SCANNED`.

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `controlplane/scanner/SPEC.md` | 0.3.4 | §3 to §7, §9 to §12. Not §8 (D-1020) |
| `controlplane/core/internal/repository/SPEC.md` | 0.5.3 | §2, §4, §5 (`ScanRepository`, `ScanState`), §6, §6a, §8 new rows |
| `controlplane/core/internal/release/SPEC.md` | 0.3.0 | §4 (counter, plan 12 columns of the row, commit), §5 |
| `controlplane/keyring/SPEC.md` | 0.6.1 | §6 (`SealForWorker`, `SealGitHubAppToken`), §6.4, §6.5, §6.6, §7.3, §8 new rows |
| `internal/jobs/SPEC.md` | 0.9.0 | §5 catalog table, §6 `Raise` and application scope (D-1010), §12 scope chain, §15 new row |
| `controlplane/core/internal/application/SPEC.md` | 0.4.1 | §5 `scan_state`, §10 new row |
| `controlplane/core/SPEC.md` | 0.11.0 | §9 worker services, the `SealForWorker` and `SealGitHubAppToken` rule |
| `docs/specs/internal-api/SPEC.md` | 0.10.0 | §5 access table for `scanner`, §6 finishing method, §7 keyring row |
| `platforms/web/SPEC.md` | 0.13.0 | §9m Sources card, §9p, §11 new rows |

## The slice leaves these cases out

- Webhooks and their two tests of scanner §12, which a slice of their own covers (D-1020).
- The notifier job at the third failure, which P5c adds (D-1021). The slice sets `failure_notified`.
- The rest of `release`: the hash, signing, the hooks, `GetRelease`, and `ListReleases`. M2a covers them (D-990, D-1029).
- A builder that takes `BuildRelease`. M2c covers it, and the job waits until then (D-990).
- `SealGitHubAppToken` with `PACKAGES_READ` for `ghcr.io`. M2d calls it (registry entry spec §8).
- F-1 of plan 10, which its own slice covers (D-1023).

## These test cases prove the slice

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| T-E | the exit check above | scanner §12, repository §8, release §11, D-1029 | G-e2e |
| T-1 | a commit changes the chart of an application: one build starts, with that commit, and the next release number | scanner §12, release §11 | G-scan-core |
| T-2 | a commit changes only a file outside the configured paths: no build starts | scanner §12 | G-scan-core |
| T-3 | one commit changes one of five applications in a repository: only that application gets a build | scanner §12 | G-scan-core |
| T-4 | a force push replaces the branch with the same content: no build starts | scanner §12 | G-scan-core |
| T-5 | a commit in the values repository only: one build starts, with the newest commit of both repositories | scanner §12 | G-scan-core |
| T-6 | an older scan reports after a newer one: no build of the older commit starts | scanner §12 | G-scan-core |
| T-7 | a new application on a repository that another application already scans: its first build starts within one sweep | scanner §12 | G-scan-core |
| T-8 | two scans start builds of one application at once: the numbers differ and follow each other | release §11 | G-scan-core |
| T-9 | the builder calls `ScannerService`: `permission_denied`, and nothing changes | internal API §9 | G-scan-core |
| T-10 | a component cannot seal a secret: `SealForWorker` and `SealGitHubAppToken` as the issuer get `permission_denied` | keyring §8 | G-scan-core |
| T-11 | three commits arrive between two scans: one build starts, for the newest | scanner §12 | G-e2e |
| T-12 | a new tag `v1.10.0` next to `v1.9.0`: the build uses `v1.10.0` | scanner §12 | G-e2e |
| T-13 | a repository above the size limit: the scan fails with the name of the limit, and other repositories continue | scanner §12 | G-scanner |
| T-14 | a GitHub App credential: the scan reads the repository with an installation token | scanner §12 | G-scanner |
| T-33 | an SSH key credential: the scan reads the repository. A server with an unknown host key fails the scan | scanner §12 | G-scanner |
| T-34 | a scan with each kind of credential: no secret appears in the log, in an argument of `git`, or in the scan directory | scanner §12 | G-scanner |
| T-15 | a sealed token opens only for its job | keyring §8 | G-keyring |
| T-16 | a token of one organisation seals nothing for another | keyring §8 | G-keyring |
| T-17 | a worker gets an App token only for its repositories | keyring §8 | G-keyring |
| T-18 | a refused App shows its cause | keyring §8 | G-keyring |
| T-19 | a broken credential names its cause | repository §8 | G-repo |
| T-20 | three failures slow the scans down | repository §8 | G-repo |
| T-21 | "Scan now" on a slowed repository scans at once, and the interval is back at 3 min | repository §8, scanner §12 | G-repo |
| T-22 | a second press starts no second scan | repository §8 | G-repo |
| T-23 | a Viewer cannot start a scan | repository §8 | G-repo |
| T-24 | a new credential rescans at once | repository §8 | G-repo |
| T-25 | each source shows the scan state of its repository | application §10 | G-app |
| T-26 | a waiting scan that a person asks for runs before other waiting scans | jobs §15 | G-broker |
| T-27 | a Developer opens an application before its first scan: each source shows "waiting for first scan" | web §11 | G-web |
| T-28 | a credential stops working: the source shows "scan failed" and the cause, and the other sources stay "scanned" | web §11 | G-web |
| T-29 | a repository fails three times in a row: "scans slowed", the failures, and the next scan | web §11 | G-web |
| T-30 | a Developer presses "Scan now": each source shows "scanning", and the button stays disabled until the scans end | web §11 | G-web |
| T-31 | a Viewer opens the overview: the scan state shows, and "Scan now" does not | web §11 | G-web |
| T-32 | a Developer saves a new credential on Sources: the chart source shows "Scanning with the new credential" | web §11 | G-web |

- G-scan-core, G-repo, and G-app run the core through `NewTestComponentWithScans(sweep time.Duration) (runtime.Component, *TestJobs)`.
  G-scan-core writes it in `export_test.go`. It builds the catalog queues and a schedule of `sweep` for `SweepRepositories`.
  G-scan-core also adds `SealForWorker` and `SealGitHubAppToken` to the test keyring in `keyring_fake_test.go`, as keyring §6 states.
  They act as the scanner on the internal port: claim with `JobService`, then call `ScannerService` with the lease.
  They need no Git server. A test writes the tips and path states that a scan would report.
- G-scan-core reads release rows with SQL, as D-1029 allows. G-repo and G-app read only through the public API.
- G-scanner runs the scanner against `runtimetest.NewCore` and `internal/gittest`. The fake core serves a test `ScannerService`.
  The failure of T-13 reaches the core as `RecordScan` with `LIMIT_EXCEEDED`, which is what the core shows (scanner §10).
- G-keyring calls the keyring in process, with a fake GitHub API from `httptest.NewTLSServer`.
- G-e2e runs `runtime.Run` in process with `core.Component()`, `keyring.ComponentWith(...)`, and `scanner.ComponentWith(...)`.
  It points both at `internal/gittest` (D-1022). It waits up to 90 s for the first sweep.
  It reads release rows with SQL (D-1029), and uses `ScanRepository` instead of waiting for later sweeps.
  T-11 and T-12 run in the same process as T-E, on repositories of their own.
- G-web runs the Sources card and the chart row with an in-memory API, as `sources.test.tsx` does.

## The tasks run in waves of their dependencies

Two tasks never share a file. K-1 owns the protobuf files and runs `task generate`.
K-3 runs only `sqlc generate -f controlplane/core/sqlc.yaml`, so it rewrites no file of another task.

| ID | Files | Depends on | Spec rules |
| --- | --- | --- | --- |
| K-1 | `buf.gen.yaml`, `proto/konfidence/internal/scanner/v1/scanner_service.proto`, `proto/konfidence/internal/keyring/v1/keyring_service.proto`, `proto/konfidence/repository/v1alpha1/repository_service.proto`, `proto/konfidence/application/v1alpha1/application_service.proto`, `proto/konfidence/jobs/v1alpha1/arguments.proto`, generated code under `api/` and `platforms/kden-api/src/` | none | scanner §7, keyring §6, repository §5, application §5, jobs §5 |
| K-19 | `internal/runtime/component.go`, `internal/runtime/run.go` | none | runtime §4 `Define`, §5 `Env` for a worker |
| K-12 | `internal/gittest/gittest.go`, `internal/gittest/http.go`, `internal/gittest/ssh.go`, `internal/go.mod`, `internal/go.sum` | none | D-1022 |
| K-13 | `controlplane/scanner/internal/git/git.go`, `controlplane/scanner/internal/git/refs.go`, `controlplane/scanner/internal/git/limit.go` | K-1, K-14 | scanner §5, §6, §11 |
| K-14 | `controlplane/scanner/internal/credential/credential.go`, `controlplane/scanner/internal/credential/helper.go`, `controlplane/scanner/internal/credential/ssh.go`, `controlplane/scanner/go.mod`, `controlplane/scanner/go.sum` | none | scanner §9, keyring §6.5 |
| K-2 | `internal/jobs/catalog/catalog.go`, `internal/jobs/catalog/scanner.go`, `internal/jobs/catalog/builder.go`, `internal/jobs/draft.go` | K-1 | jobs §5, §6 (D-1010, D-1030), scanner §4 |
| K-3 | `controlplane/core/migrations/00022_repository_add_scans.sql`, `controlplane/core/migrations/00023_release_create_tables.sql`, `controlplane/core/sqlc.yaml`, `queries.sql` and its generated files in `controlplane/core/internal/repository/`, `controlplane/core/internal/release/`, and `controlplane/core/internal/broker/internal/broker/`, `controlplane/core/internal/release/exports.sql` | K-1 | repository §4, release §4, jobs §6 (`Raise`), §12 (D-1010), database spec §3, §7 |
| K-5 | `controlplane/keyring/keyring.go`, `controlplane/keyring/internal/signing/seal.go`, `controlplane/keyring/internal/github/github.go`, and the four files of `signing` and `keyfile` that know each purpose | K-1 | keyring §6, §6.4 to §6.6, D-1018, D-1022 |
| K-6 | `controlplane/core/internal/keyring/seal.go` | K-1 | keyring §7, core §9 |
| K-17 | `platforms/web/src/features/applications/scanState.tsx`, `platforms/web/src/locales/en/messages.po` | K-1 | web §9p, scanner §10 |
| K-4 | `controlplane/core/internal/broker/raise.go`, `controlplane/core/internal/broker/background.go` | K-3 | jobs §6 (`Raise`), §12 (D-1010) |
| K-7 | `controlplane/core/internal/release/release.go` | K-2, K-3 | release §4, §5 |
| K-15 | `controlplane/scanner/scanner.go`, `controlplane/scanner/config.go`, `controlplane/scanner/scan.go`, `controlplane/scanner/sweep.go` | K-1, K-2, K-13, K-14, K-19 | scanner §4 to §6, §9 to §11 |
| K-18 | `platforms/web/src/features/applications/overview.tsx`, `platforms/web/src/features/applications/settingsSources.tsx`, `platforms/web/src/features/applications/api.ts` | K-17 | web §9m, §9p |
| K-8 | `controlplane/core/internal/repository/service.go`, `controlplane/core/internal/repository/scanstate.go`, `controlplane/core/internal/repository/repository.go` | K-1, K-2, K-3, K-4 | repository §5, §6, §6a |
| K-16 | `cmd/konfidence/cmd/registry.go`, `cmd/konfidence/go.mod`, `cmd/konfidence/go.sum` | K-5, K-12, K-15 | layout spec, D-1022 |
| K-9 | `controlplane/core/internal/repository/scanner_service.go`, `controlplane/core/internal/repository/record.go` | K-6, K-7, K-8 | scanner §4, §5, §7, §9, §10 |
| K-10 | `controlplane/core/internal/application/service.go` | K-8 | application §5 |
| K-11 | `controlplane/core/core.go`, `controlplane/core/internal/access/internal.go` | K-9, K-10 | core §9, internal API §5 |

- K-1 writes the four protobuf changes as the specs show.
  It adds the path of `scanner_service.proto` to `buf.gen.yaml`, beside the other internal services.
  `ScanRepository` carries `(konfidence.access.v1alpha1.access).permission` with `application.edit` on `project_id`.
  `arguments.proto` holds `SweepRepositories {}`, `ScanRepository { string repository_id }`, and `BuildRelease { string release_id }`, in package `konfidence.jobs.v1alpha1`.
  The keyring proto gets `SealForWorker`, `SealGitHubAppToken`, their messages, and `GitHubPermission`.
- K-19 builds `runtime.Define` of runtime §4. A worker runs in the process of the core with `Env` of §5.
  Its `Env.Core` is the in-process client that a request-path component gets. The test build of the plan found it missing.
- K-12 builds the test Git server. It offers this API:
  `New(tb) *Server`, `(s) Repo(owner, name) *Repo`, `(r) Commit(files map[string]string, msg) string`, `(r) Tag(name, sha)`, `(r) ForcePush(sha)`.
  It also offers `(s) RequireToken(token)`, `(s) RequireSSHKey(pub)`, `(s) HTTPSAddr()`, `(s) SSHAddr()`, `(s) CA()`, and `(s) HostKey()`.
  HTTPS runs `git http-backend` with `GIT_PROTOCOL` passed on and `uploadpack.allowFilter` set. A wrong token answers `401`.
  SSH runs `git-upload-pack` for a known key only.
- K-13 runs `git` as scanner §6 states. It lists refs with protocol version 2, and picks the highest semantic version tag.
  A configured path inside or on a submodule fails the scan with `UNSUPPORTED_PATH`.
  It refuses a redirect to another host, and kills the process group when its context ends, which the lease ends.
  It fetches by commit with depth 1 and `blob:none`, and reads `ls-tree` with `GIT_NO_LAZY_FETCH=1`.
  It ignores system and user configuration, and disables hooks and prompts. It kills the process group at a timeout.
  It watches the size of the fetch while it runs. It deletes the scan directory always, and leftovers at start.
  Its errors carry one of the `ScanError` codes and the parameter.
- K-14 creates the job key pair for the suite of D-1007, and opens a seal.
  It serves a token to `git` through a credential helper that reads a named pipe in the scan directory.
  The pipe holds no bytes on disk. The token never reaches an argument, a URL, an environment variable, or a log.
  It serves an SSH key through an in-memory agent on a socket in the scan directory, with `SSH_AUTH_SOCK`.
  It writes a known-hosts file with the host keys of `github.com` that ship with Konfidence, and accepts no other.
  It owns `go.mod` and adds every dependency of the scanner module: `golang.org/x/crypto`, `konfidence.cloud/api`, and `konfidence.cloud/internal`.
- K-2 declares the table of jobs §5 and the one schedule. `draft.go` accepts a scope with an application (D-1010).
- K-3 adds the scan columns, `repository.ref_tip`, and `repository.path_state` (repository §4).
  It adds the schema `release` with the plan 12 columns of release §4 and both indexes of plan 12.
  `release/exports.sql` grants the plan 12 columns of the export table only.
  Its queries cover the due selection, the scan state, the tips, and the path states.
  They also cover the counter, the row, the commits, and `Raise`.
  Repository reads the sources of each application from the exported columns of `application.source` (D-1025).
  `ListJobScopes` and `ListVisibleJobs` gain the application of a job, for the chain of jobs §12 (D-1010).
- K-5 implements `SealForWorker` and `SealGitHubAppToken` in the keyring, and `ComponentWith(WithGitHubAPI(url, ca))`.
  `Component()` stays as it is and passes no option.
- K-6 adds `SealForWorker` and `SealGitHubAppToken` to the core keyring client. It fills the key from the table, as section 7 states.
- K-17 builds the pill, the cause line, and the texts of scanner §10 for each `ScanError`, as web §9p states.
- K-4 adds `Raise`. `background.go` shows a job with an application to holders of its right, through the chain of D-1010.
- K-7 builds `StartBuild` as release §5 states: counter, row, commit rows, and `BuildRelease` scoped to the application.
- K-15 builds `Component()` and `ComponentWith(WithGitHub(httpsAddr, sshAddr, ca, hostKeys))` with the section `scanner` of scanner §11.
  The sweep handler calls `StartDueScans`. The scan handler creates the job key, calls `GetScan`, lists, fetches when needed, and calls `RecordScan`.
  It opens the seal with `info` of D-1033, and cancels `git` when the job loses its lease.
  A failure goes into `RecordScan` as `ScanFailure`, and the handler returns nil (scanner §10).
- K-18 shows the pill on the overview and on Sources, "Scan now" with `application.edit`, and the polling of web §9p.
  A failed `ScanRepository` shows "The scan did not start. Try again."
- K-8 serves `ScanRepository` and fills `scan_state` on `Repository`. `UpdateRepository` starts a scan for a new credential.
  It holds the state rules of §6a: backoff, `failure_notified`, `scan_job_id`, `SCANNING`, and `ScanStates`.
- K-16 adds `scanner.Component()` to the registry of `cmd/konfidence`.
- K-9 serves `ScannerService` behind the lease interceptor of the broker.
  `StartDueScans` enqueues the due scans of repositories that a source names, one per repository, without a second waiting scan.
  It moves `next_scan_at` forward in the same transaction.
  `GetScan` seals the credential through K-6 with `info` of D-1033, and names no recorded tip for a ref with an unrecorded path.
  It reads the sources from `application.source` in its own SQL, never through `application` (D-1025).
  `RecordScan` refuses an older scan, and paths of a ref that `GetScan` did not name with `invalid_argument`.
  It stores tips and path states per application, starts builds through `StartBuild`, and completes the job with `broker.Finish`.
- K-10 fills `scan_state` on each source of `GetApplication` through `repository.ScanStates`.
- K-11 builds `release`, serves `ScannerService` on the internal port, and adds its three methods for `scanner` to the access table.
  It adds `jobSchedules` to `options` in `core.go`, which `NewTestComponentWithScans` sets. Nil means the catalog.

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "scanner",
  "checkout": "/Users/fkasper/orca/workspaces/konfidence-v2/job-broker-setup",
  "plan": "/Users/fkasper/orca/workspaces/konfidence-v2/job-broker-setup/docs/plans/12-scanner.md",
  "scope": "scanner",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-e2e",
      "cases": [
        "T-E",
        "T-11",
        "T-12"
      ],
      "files": [
        "cmd/konfidence/cmd/scanner_test.go"
      ],
      "specs": [
        "controlplane/scanner/SPEC.md",
        "controlplane/core/internal/repository/SPEC.md",
        "controlplane/core/internal/release/SPEC.md",
        "controlplane/keyring/SPEC.md"
      ]
    },
    {
      "id": "G-scan-core",
      "cases": [
        "T-1",
        "T-2",
        "T-3",
        "T-4",
        "T-5",
        "T-6",
        "T-7",
        "T-8",
        "T-9",
        "T-10"
      ],
      "files": [
        "controlplane/core/scan_test.go",
        "controlplane/core/export_test.go",
        "controlplane/core/keyring_fake_test.go"
      ],
      "specs": [
        "controlplane/scanner/SPEC.md",
        "controlplane/core/internal/release/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/keyring/SPEC.md"
      ]
    },
    {
      "id": "G-scanner",
      "cases": [
        "T-13",
        "T-14",
        "T-33",
        "T-34"
      ],
      "files": [
        "controlplane/scanner/scanner_suite_test.go",
        "controlplane/scanner/scanner_test.go"
      ],
      "specs": [
        "controlplane/scanner/SPEC.md"
      ]
    },
    {
      "id": "G-keyring",
      "cases": [
        "T-15",
        "T-16",
        "T-17",
        "T-18"
      ],
      "files": [
        "controlplane/keyring/seal_test.go"
      ],
      "specs": [
        "controlplane/keyring/SPEC.md"
      ]
    },
    {
      "id": "G-repo",
      "cases": [
        "T-19",
        "T-20",
        "T-21",
        "T-22",
        "T-23",
        "T-24"
      ],
      "files": [
        "controlplane/core/scan_state_test.go"
      ],
      "specs": [
        "controlplane/core/internal/repository/SPEC.md",
        "controlplane/scanner/SPEC.md"
      ]
    },
    {
      "id": "G-app",
      "cases": [
        "T-25"
      ],
      "files": [
        "controlplane/core/application_scan_test.go"
      ],
      "specs": [
        "controlplane/core/internal/application/SPEC.md"
      ]
    },
    {
      "id": "G-broker",
      "cases": [
        "T-26"
      ],
      "files": [
        "controlplane/core/internal/broker/raise_test.go"
      ],
      "specs": [
        "internal/jobs/SPEC.md"
      ]
    },
    {
      "id": "G-web",
      "cases": [
        "T-27",
        "T-28",
        "T-29",
        "T-30",
        "T-31",
        "T-32"
      ],
      "files": [
        "platforms/web/src/features/applications/scanState.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ]
    }
  ],
  "tasks": [
    {
      "id": "K-19",
      "files": [
        "internal/runtime/component.go",
        "internal/runtime/run.go"
      ],
      "dependsOn": [],
      "specs": [
        "internal/runtime/SPEC.md"
      ],
      "rules": "Runtime §4 and §5: build Define[C](name, defaults, fn func(ctx, Env, C) (Service, error)) Component, as DefineRequestPath is built. run.go builds a worker in the process of the core with Env: Name, Core as the in-process client with CallAs(name) and SendLease that a request-path component gets, PublicURL, Logger, Meter. A worker needs no request-path check."
    },
    {
      "id": "K-1",
      "files": [
        "buf.gen.yaml",
        "proto/konfidence/internal/scanner/v1/scanner_service.proto",
        "proto/konfidence/internal/keyring/v1/keyring_service.proto",
        "proto/konfidence/repository/v1alpha1/repository_service.proto",
        "proto/konfidence/application/v1alpha1/application_service.proto",
        "proto/konfidence/jobs/v1alpha1/arguments.proto"
      ],
      "dependsOn": [],
      "specs": [
        "controlplane/scanner/SPEC.md",
        "controlplane/keyring/SPEC.md",
        "controlplane/core/internal/repository/SPEC.md",
        "controlplane/core/internal/application/SPEC.md",
        "internal/jobs/SPEC.md",
        "controlplane/keyring/SPEC.md"
      ],
      "rules": "Write the protobuf of scanner §7, keyring §6, repository §5, and application §5, and the argument messages of jobs §5 in arguments.proto. Add the scanner path to buf.gen.yaml. Run task generate with every go/bin folder of the home directory removed from PATH, and keep the generated code. The keyring proto also gets KEY_PURPOSE_REGISTRY_CREDENTIAL = 9 of keyring §4. The Go package of the scanner service is konfidence.cloud/api/konfidence/internalapi/scanner/v1;scannerv1, beside issuer, keyring and jobs in buf.gen.yaml."
    },
    {
      "id": "K-12",
      "files": [
        "internal/gittest/gittest.go",
        "internal/gittest/http.go",
        "internal/gittest/ssh.go",
        "internal/go.mod",
        "internal/go.sum"
      ],
      "dependsOn": [],
      "specs": [
        "controlplane/scanner/SPEC.md"
      ],
      "rules": "Build the test Git server of D-1022 with the API the plan names for K-12: HTTPS through git http-backend with protocol v2, allowFilter, and Basic auth; SSH through x/crypto/ssh running git-upload-pack for known keys."
    },
    {
      "id": "K-13",
      "files": [
        "controlplane/scanner/internal/git/git.go",
        "controlplane/scanner/internal/git/refs.go",
        "controlplane/scanner/internal/git/limit.go"
      ],
      "dependsOn": [
        "K-1",
        "K-14"
      ],
      "specs": [
        "controlplane/scanner/SPEC.md"
      ],
      "rules": "Scanner §5, §6, §11: list refs with protocol v2, pick the highest semver tag, fetch by commit with depth 1 and blob:none, ls-tree with GIT_NO_LAZY_FETCH=1, ignore system and user config, no hooks or prompts, kill the process group at a timeout, stop a fetch above the size limit while it runs, delete the scan directory always and leftovers at start. Errors carry a ScanError code and its parameter. A path inside or on a submodule fails with UNSUPPORTED_PATH. Refuse a redirect to another host. Kill the process group when the context ends, which happens when the job loses its lease."
    },
    {
      "id": "K-14",
      "files": [
        "controlplane/scanner/internal/credential/credential.go",
        "controlplane/scanner/internal/credential/helper.go",
        "controlplane/scanner/internal/credential/ssh.go",
        "controlplane/scanner/go.mod",
        "controlplane/scanner/go.sum"
      ],
      "dependsOn": [],
      "specs": [
        "controlplane/scanner/SPEC.md",
        "controlplane/keyring/SPEC.md"
      ],
      "rules": "Scanner §9 and keyring §6.5: a job key pair of MLKEM768X25519 with HKDF-SHA256 and AES-256-GCM, opening a seal, a credential helper that reads a named pipe in the scan directory (user x-access-token), an in-memory SSH agent on a socket with SSH_AUTH_SOCK, and a known-hosts file of the shipped github.com host keys. No credential reaches disk, an argument, a URL, an environment variable, or a log. Add every dependency of the scanner module to go.mod. The seal info is konfidence.scan.v1: followed by the job ID (D-1033)."
    },
    {
      "id": "K-2",
      "files": [
        "internal/jobs/catalog/catalog.go",
        "internal/jobs/catalog/scanner.go",
        "internal/jobs/catalog/builder.go",
        "internal/jobs/draft.go"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "internal/jobs/SPEC.md",
        "controlplane/scanner/SPEC.md"
      ],
      "rules": "Jobs §5: the queues scan-sweeps, scans, builds and their kinds with the values of the catalog table, one file per owner, and the one schedule. Jobs §6: Record accepts a scope with an application (D-1010)."
    },
    {
      "id": "K-3",
      "files": [
        "controlplane/core/migrations/00022_repository_add_scans.sql",
        "controlplane/core/migrations/00023_release_create_tables.sql",
        "controlplane/core/sqlc.yaml",
        "controlplane/core/internal/repository/queries.sql",
        "controlplane/core/internal/repository/queries.sql.go",
        "controlplane/core/internal/repository/queries_db.go",
        "controlplane/core/internal/repository/queries_models.go",
        "controlplane/core/internal/release/queries.sql",
        "controlplane/core/internal/release/queries.sql.go",
        "controlplane/core/internal/release/queries_db.go",
        "controlplane/core/internal/release/queries_models.go",
        "controlplane/core/internal/release/exports.sql",
        "controlplane/core/internal/broker/internal/broker/queries.sql",
        "controlplane/core/internal/broker/internal/broker/queries.sql.go",
        "controlplane/core/internal/broker/internal/broker/queries_db.go",
        "controlplane/core/internal/broker/internal/broker/queries_models.go"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/core/internal/repository/SPEC.md",
        "controlplane/core/internal/release/SPEC.md",
        "internal/jobs/SPEC.md",
        "controlplane/core/internal/db/SPEC.md",
        "controlplane/core/internal/application/SPEC.md"
      ],
      "rules": "Repository §4: scan columns, repository.scan_error, ref_tip, path_state. Release §4: release.state, release.trigger, release.signature, counter, the plan 12 columns of release.release with its unique and its list index, release.commit; exports.sql grants only the plan 12 columns of the export table. Queries for due scans, scan state, tips, path states, the counter upsert, the row, the commits, and Raise. Repository reads the sources of each application from the exported columns of application.source (D-1025). ListJobScopes and ListVisibleJobs return jobs with an application for the chain of jobs §12 (D-1010). Run only sqlc generate -f controlplane/core/sqlc.yaml with every go/bin folder of the home directory removed from PATH."
    },
    {
      "id": "K-5",
      "files": [
        "controlplane/keyring/keyring.go",
        "controlplane/keyring/internal/signing/seal.go",
        "controlplane/keyring/internal/github/github.go",
        "controlplane/keyring/internal/signing/signing.go",
        "controlplane/keyring/internal/signing/encrypt.go",
        "controlplane/keyring/internal/signing/unlock.go",
        "controlplane/keyring/internal/keyfile/keyfile.go"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/keyring/SPEC.md"
      ],
      "rules": "Keyring §6, §6.4, §6.5, §6.6: SealForWorker and SealGitHubAppToken, the 60 s RS256 JWT with iss the App ID, the call with one permission and the repositories, 4 s timeout (D-1034), no redirect, no cache, GITHUB_REFUSED and unavailable. ComponentWith(WithGitHubAPI(url, ca)) for tests; Component() passes none. Encrypt, Decrypt and SealForWorker serve KEY_PURPOSE_REGISTRY_CREDENTIAL like GIT_CREDENTIAL (keyring §4)."
    },
    {
      "id": "K-6",
      "files": [
        "controlplane/core/internal/keyring/seal.go"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/keyring/SPEC.md",
        "controlplane/core/SPEC.md"
      ],
      "rules": "Keyring §7 and core §9: SealForWorker and SealGitHubAppToken on the core keyring client, with the GIT_CREDENTIAL key of the organisation filled from the table. Only the core calls them."
    },
    {
      "id": "K-17",
      "files": [
        "platforms/web/src/features/applications/scanState.tsx",
        "platforms/web/src/locales/en/messages.po"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/scanner/SPEC.md"
      ],
      "rules": "Web §9p: the pill per ScanStatus with its tone, the cause line with failures and next scan, and the texts of scanner §10 per ScanError, in the time zone of the browser. Follow Figma frames A7a to A7e and A9a to A9c."
    },
    {
      "id": "K-4",
      "files": [
        "controlplane/core/internal/broker/raise.go",
        "controlplane/core/internal/broker/background.go"
      ],
      "dependsOn": [
        "K-3"
      ],
      "specs": [
        "internal/jobs/SPEC.md"
      ],
      "rules": "Jobs §6: Raise moves an available job to an earlier priority and notifies for Interactive. Jobs §12: a job with an application shows to holders of its right on the chain application, project, organisation (D-1010)."
    },
    {
      "id": "K-7",
      "files": [
        "controlplane/core/internal/release/release.go"
      ],
      "dependsOn": [
        "K-2",
        "K-3"
      ],
      "specs": [
        "controlplane/core/internal/release/SPEC.md"
      ],
      "rules": "Release §5: StartBuild in the caller's transaction: counter upsert, row in building, distinct commit rows unchecked, BuildRelease scoped to the application with Normal for a scan and Interactive for a person, build_job_id stored. Refuse an empty commit list and a StartedBy that does not fit the trigger."
    },
    {
      "id": "K-15",
      "files": [
        "controlplane/scanner/scanner.go",
        "controlplane/scanner/config.go",
        "controlplane/scanner/scan.go",
        "controlplane/scanner/sweep.go"
      ],
      "dependsOn": [
        "K-1",
        "K-2",
        "K-13",
        "K-14",
        "K-19"
      ],
      "specs": [
        "controlplane/scanner/SPEC.md",
        "internal/jobs/SPEC.md"
      ],
      "rules": "Scanner §4 to §6, §9 to §11: Component() and ComponentWith(WithGitHub(...)), the section scanner with its defaults, subscribe to scan-sweeps with capacity 1 and scans with concurrency. Sweep calls StartDueScans. Scan: job key, GetScan, list refs, fetch only changed or unrecorded refs, ls-tree, RecordScan; a failure goes into RecordScan as ScanFailure and the handler returns nil. Open the seal with the info of D-1033. Cancel git when the job loses its lease."
    },
    {
      "id": "K-18",
      "files": [
        "platforms/web/src/features/applications/overview.tsx",
        "platforms/web/src/features/applications/settingsSources.tsx",
        "platforms/web/src/features/applications/api.ts"
      ],
      "dependsOn": [
        "K-17"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "Web §9m and §9p: the pill on each source of the overview and of Sources, Scan now in the Sources card header and the chart row with application.edit, one ScanRepository per distinct repository, disabled while scanning, polling GetApplication every 5 s while a source scans, Scanning with the new credential after a save, the narrow layout below 640 px. A failed ScanRepository shows The scan did not start. Try again."
    },
    {
      "id": "K-8",
      "files": [
        "controlplane/core/internal/repository/service.go",
        "controlplane/core/internal/repository/scanstate.go",
        "controlplane/core/internal/repository/repository.go"
      ],
      "dependsOn": [
        "K-1",
        "K-2",
        "K-3",
        "K-4"
      ],
      "specs": [
        "controlplane/core/internal/repository/SPEC.md"
      ],
      "rules": "Repository §5, §6, §6a: ScanRepository with Interactive or Raise of the waiting scan, scan_state on Repository, UpdateRepository with a new credential starts a scan, the success and failure transitions with the backoff and failure_notified, scan_job_id, SCANNING through broker.Get, and ScanStates."
    },
    {
      "id": "K-16",
      "files": [
        "cmd/konfidence/cmd/registry.go",
        "cmd/konfidence/go.mod",
        "cmd/konfidence/go.sum"
      ],
      "dependsOn": [
        "K-5",
        "K-15",
        "K-12"
      ],
      "specs": [
        "controlplane/scanner/SPEC.md"
      ],
      "rules": "Add scanner.Component() to the registry. Pass no test option. Add golang.org/x/crypto and konfidence.cloud/internal to go.mod for the tests of cmd/konfidence."
    },
    {
      "id": "K-9",
      "files": [
        "controlplane/core/internal/repository/scanner_service.go",
        "controlplane/core/internal/repository/record.go"
      ],
      "dependsOn": [
        "K-6",
        "K-7",
        "K-8"
      ],
      "specs": [
        "controlplane/scanner/SPEC.md",
        "controlplane/core/internal/repository/SPEC.md",
        "controlplane/core/internal/release/SPEC.md"
      ],
      "rules": "Scanner §4, §5, §7, §9, §10: StartDueScans enqueues due scans only of repositories a source names and moves next_scan_at forward in the same transaction. GetScan seals with the info of D-1033 and names no recorded tip for an unrecorded path. RecordScan refuses an older scan, refuses paths of a ref GetScan did not name with invalid_argument, stores tips and path states per application, starts one build per changed application through StartBuild, records a failure, and completes the job with broker.Finish in the same transaction. Accept the same result twice. Read sources from the exported columns of application.source in own SQL; never import application (D-1025)."
    },
    {
      "id": "K-10",
      "files": [
        "controlplane/core/internal/application/service.go"
      ],
      "dependsOn": [
        "K-8"
      ],
      "specs": [
        "controlplane/core/internal/application/SPEC.md"
      ],
      "rules": "Application §5: GetApplication fills scan_state of each source through repository.ScanStates."
    },
    {
      "id": "K-11",
      "files": [
        "controlplane/core/core.go",
        "controlplane/core/internal/access/internal.go"
      ],
      "dependsOn": [
        "K-9",
        "K-10"
      ],
      "specs": [
        "controlplane/core/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ],
      "rules": "Core §9: build release, serve ScannerService on the internal port behind the lease interceptor of the broker. Internal API §5: add StartDueScans, GetScan, and RecordScan for scanner to the access table. Add jobSchedules to options in core.go; nil means the catalog. NewTestComponentWithScans in export_test.go sets it."
    }
  ],
  "answers": [
    {
      "for": "all",
      "text": "Repository IDs in the job argument ScanRepository, in GetScan and in RecordScan are UUIDs as text (D-1036)."
    },
    {
      "for": "all",
      "text": "The Go names of the catalog are binding: catalog.ScanSweeps, catalog.Scans, catalog.Builds, catalog.SweepRepositories, catalog.ScanRepository, catalog.BuildRelease."
    },
    {
      "for": "all",
      "text": "The generated Go package of scanner_service.proto is konfidence.cloud/api/konfidence/internalapi/scanner/v1 (scannerv1, scannerv1connect)."
    },
    {
      "for": "all",
      "text": "Constructors: scanner.New(ctx context.Context, env runtime.Env, cfg scanner.Config, opts ...scanner.Option) (runtime.Service, error); scanner.Component() and scanner.ComponentWith(opts ...scanner.Option) runtime.Component wrap it with runtime.Define. scanner.WithGitHub(httpsAddr, sshAddr string, ca *x509.CertPool, hostKeys []ssh.PublicKey) scanner.Option. keyring.New(ctx, env runtime.RequestPathEnv, cfg keyring.Config, opts ...keyring.Option); keyring.ComponentWith(opts ...keyring.Option); keyring.WithGitHubAPI(baseURL string, ca *x509.CertPool) keyring.Option, where the keyring appends /app/installations/{id}/access_tokens to baseURL."
    },
    {
      "for": "K-12",
      "text": "gittest API: New(tb testing.TB) *Server (tests pass GinkgoTB()); (s) Repo(owner, name string) *Repo; (r) Commit(files map[string]string, msg string) string replaces the whole tree and commits to the branch main, the default branch; (r) Tag(name, sha string); (r) ForcePush(sha string); (s) RequireToken(token string); (s) RequireSSHKey(key ssh.PublicKey); (s) HTTPSAddr() string as host:port; (s) SSHAddr() string; (s) CA() *x509.CertPool; (s) HostKey() ssh.PublicKey."
    },
    {
      "for": "all",
      "text": "scanner.Config: Concurrency int, WorkDir string, Limits{ListTimeout, FetchTimeout time.Duration; RepositorySize int64 bytes, default 500*10^6}. ScanFailure.param of a limit names its setting, such as limits.repositorySize (D-1036)."
    },
    {
      "for": "all",
      "text": "GetScanResponse.credential_kind is konfidence.repository.v1alpha1.CredentialKind; UNSPECIFIED marks a public repository (D-1036)."
    },
    {
      "for": "all",
      "text": "An unknown SSH host key fails the scan with INTERNAL (scanner §10, anything else)."
    },
    {
      "for": "all",
      "text": "The scanner runs the git binary it finds on PATH."
    },
    {
      "for": "all",
      "text": "A repository is also due when a source names a path of it without a recorded path state (D-1035). StartDueScans selects it in the same SQL."
    },
    {
      "for": "all",
      "text": "A result of a scan that started before the last recorded scan answers OK, changes nothing, and finishes the job (D-1036). The end of a scan is the time the core records RecordScan."
    },
    {
      "for": "all",
      "text": "StartDueScans does not finish the sweep job: the scanner handler returns nil and the worker library completes it. Only RecordScan finishes a scan job (D-555)."
    },
    {
      "for": "all",
      "text": "UpdateRepository with a new credential_id starts the scan in its own transaction, as ScanRepository does (repository §6a). Any change of credential_id counts."
    },
    {
      "for": "K-17",
      "text": "The cause line reads '1 failure in a row' for one failure and 'N failures in a row' otherwise. The cause text keeps the lowercase start of scanner §10 as written."
    },
    {
      "for": "K-5",
      "text": "K-5 also owns signing/signing.go, signing/encrypt.go, signing/unlock.go and keyfile/keyfile.go: add REGISTRY_CREDENTIAL wherever GIT_CREDENTIAL appears (purpose text registry-credential, AES-256-GCM, organisation scope, 8 KiB limit)."
    },
    {
      "for": "K-17",
      "text": "The cause text of INTERNAL is 'the scan failed, and the log of the scanner names the cause' (scanner §10, D-1037)."
    },
    {
      "for": "all",
      "text": "ListScanStates now selects next_scan_at; the orchestrator regenerated queries.sql.go."
    },
    {
      "for": "all",
      "text": "repository.ScanStates(ctx, q db.Reader, b *broker.Broker, repositoryIDs []uuid.UUID) takes the broker (repository spec 0.5.3). application.NewService gets the broker so GetApplication can pass it; core.go passes it."
    },
    {
      "for": "all",
      "text": "repository.NewService(pool, kr, jobBroker *broker.Broker, log) is the constructor; core.go passes the broker of the core."
    },
    {
      "for": "all",
      "text": "scanstate.go of K-8 holds startScan(ctx, tx, b, repository, priority): enqueue catalog.ScanRepository scoped to organisation and project, or Raise the waiting job of scan_job_id, then store scan_job_id. K-9 reuses it for StartDueScans."
    },
    {
      "for": "K-5",
      "text": "K-5 is done: the orchestrator fixed errorReason in seal_test.go, and the keyring suite passes 30 of 30. The GITHUB_REFUSED reason as a string constant is right. Report status done without changes."
    },
    {
      "for": "all",
      "text": "jobstest spec 0.2.1: Queues() returns builds, scans and scan-sweeps; the scan-sweeps queue in jobstest.go is right."
    },
    {
      "for": "all",
      "text": "The orchestrator fixed the tests: scanner_test.go uses repositoryv1alpha1.CredentialKind (UNSPECIFIED for public), and application_scan_test.go no longer imports applicationv1alpha1. K-9 is done, so the e2e test can now reach release 1 in building; fix what still fails in production code."
    }
  ]
}
```

## Answers of the build

The test agents asked 47 questions on 2026-12-21. D-1035 and D-1036 answer six of them in the specs.
The workflow input carries every answer in `answers`. The orchestrator corrected the tests to match them.

The build changed these specs:

- Repository 0.5.3 passes the broker to `ScanStates`. Repository 0.5.4 restricts `path_state` deletes (D-1257).
- The job conformance suite 0.2.1 adds the queue `scan-sweeps` to `Queues()`.
- Scanner 0.3.5 and 0.3.6 close the findings of gate B (D-1258 to D-1261).
- Web 0.15.1 starts the cause line with a capital letter, and shows every values source's pill (D-1262).

Task K-19 joined the plan, because the runtime spec named `runtime.Define` and no code built it.

## Gate B accepted 15 findings on 2026-12-21

Each accepted finding landed as a failing test first, then as the fix.
These five follow later, as Todoist items of the project:

- The card titles of the shared `Card` take the Figma size.
- git and ssh run in a sandbox, apart from the user of the core.
- The keyring revokes an App installation token after its scan.
- "Scan now" gets a throttle per repository.
- `repository` gets the function that deletes the path states of an application (D-1257).

## Open questions

The operator approved gate A on 2026-12-21 with the recommendations of the plan:

1. Scanner 0.3.2 adds the two tests of the SSH key credential and of leaked secrets, T-33 and T-34.
2. The token reaches `git` through a credential helper on a named pipe. The image ships `sh` with `git`.
3. T-E waits up to 90 s for the first sweep. Every other group uses a schedule of 1 s.
