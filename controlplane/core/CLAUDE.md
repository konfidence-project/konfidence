# controlplane/core

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Every path of the public port has one owner in the table of section 4. Add a route there first.
- Paths under `/konfidence.`, `/api/`, `/auth/`, `/.well-known/`, and `/mcp` never reach the UI. Unknown ones answer 404.
- A route whose owner does not run in the process answers 404.
- Every public call passes authenticate, validate, access, and the handler, over Connect, gRPC, and REST alike.
- The validation step refuses U+0000 in any string of a request (D-931). An update needs no value outside its mask (D-932).
- Authenticate refuses a caller without a session before validation, unless the method is open to anonymous callers. A request message holds at most 4 MiB and 32 levels (D-942).
- The core refuses to start when a public method lacks an access rule.
- Build every error of the public API with `internal/apierror`. Pass the error of an internal call on only through `apierror.Forward`. An error without a reason reaches the client only as `INTERNAL`.
- With `core.ui.devServer` set, UI paths go to Vite, WebSockets included. Otherwise the embedded UI answers.
- An unknown UI path answers `index.html`. A missing file under `/assets/` answers 404.
- The core never migrates on start. It turns ready once the database holds every embedded migration.
- The core stops at start without `publicURL`. Only `konfidence.dev.yaml` sets `core.setup.logLink`, which logs a setup link at start.
- `login` forwards `AuthService` to the issuer and serves `IssuerService`. The internal port checks every call against the access table.
- `member` serves members, invites, resets, and removals. `binding` owns the role bindings and serves `BindingService`.
- `access` serves `RoleService`. `project` owns the projects and the last project. `organisation` serves the settings of an organisation.
- `application`, `repository`, `landscape`, `grant`, `release`, `slot`, `blob`, and `registry` each own one schema. Section 9 lists their services.
- `release` serves `BuilderService` and `SignerService`, and `repository` serves `ScannerService`. Each calls the owner of foreign data through its functions.
- `keyset` owns the keysets and serves `KeysetService` and `SigningRootService`. `release` hands it the keyset methods of `SignerService`.
- `request` stores every request ID. `listfilter` parses every `filter`. No package builds SQL from the text of a filter.
- `core.sudo.length` sets sudo mode for the installation, from `5m` to `12h`, `1h` by default.
- The core stops at start without `core.bridge.publicAddress`, the address that bridges reach.
- `core.enrolment.codeLifetime` limits the first `Enrol` with a one-time code, `24h` by default.
- `core.http.trustedProxies` lists the CIDRs whose `X-Forwarded-For` entry names the client. Empty trusts nobody.
- Build and read public IDs only with `internal/publicid`.
- `broker` owns the schema `broker`, serves `JobService` on the internal port and `BackgroundJobService` on the public port. The jobs spec holds its rules.
- The signer joins `run all` with M2b.
- The issuer and the keyring run in the process of the core. Reach them only through `CoreEnv.Dial`, never inside a transaction.
- `internal/keyring` owns the table `keyring.key` and fills the wrapped key of every keyring call. Call the keyring only through it.
- The core calls `SealForWorker` and `SealGitHubAppToken` only for itself. Each hands a Git or registry credential to one job.
- The core calls `Unlock` of the keyring before it turns ready, and refuses keyring calls until then.
- Test outcomes through the binary and the public port, as section 10 lists.
