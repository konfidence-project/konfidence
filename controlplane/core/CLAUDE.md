# controlplane/core

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Every path of the public port has one owner in the table of section 4. Add a route there first.
- Paths under `/konfidence.`, `/api/`, `/auth/`, `/.well-known/`, and `/mcp` never reach the UI. Unknown ones answer 404.
- A route whose owner does not run in the process answers 404.
- Every public call passes authenticate, validate, access, and the handler, over Connect, gRPC, and REST alike.
- The core refuses to start when a public method lacks an access rule.
- Build every error of the public API with `internal/apierror`. Pass the error of an internal call on only through `apierror.Forward`. An error without a reason reaches the client only as `INTERNAL`.
- With `core.ui.devServer` set, UI paths go to Vite, WebSockets included. Otherwise the embedded UI answers.
- An unknown UI path answers `index.html`. A missing file under `/assets/` answers 404.
- The core never migrates on start. It turns ready once the database holds every embedded migration.
- The core stops at start without `publicURL`. Only `konfidence.dev.yaml` sets `core.setup.logLink`, which logs a setup link at start.
- `login` forwards `AuthService` to the issuer and serves `IssuerService`. The internal port checks every call against the access table.
- `member` serves the invite and the reset of a member. `binding` owns the role bindings.
- Build and read public IDs only with `internal/publicid`.
- The issuer and the keyring run in the process of the core. Reach them only through `CoreEnv.Dial`, never inside a transaction.
- `internal/keyring` owns the table `keyring.key` and fills the wrapped key of every keyring call. Call the keyring only through it.
- The core calls `Unlock` of the keyring before it turns ready, and refuses keyring calls until then.
- Test outcomes through the binary and the public port, as section 10 lists.
