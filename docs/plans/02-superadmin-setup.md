# Plan 02: the first superadmin sets up an installation with a passkey from a setup link

**Slice:** superadmin-setup · **Branch:** `nirnanaaa/superadmin-feature` (D-613) · **Status:** approved
**Specs:** the thirteen of the table below. **Decisions:** D-079, D-221, D-287 to D-323, D-393, D-438, D-472, D-475, D-476, D-486. Also D-573, D-574, D-579 to D-589, D-594, D-598 to D-613, D-616 to D-619

Status values: draft, approved, built, merged.

## The slice ends when the exit check passes

- Outcome: an operator runs `konfidence superadmin invite`, opens the link in Chrome, and creates a passkey. The page then says `Konfidence is set up`.
- Exit check: test case T-X1, run by `mise exec -C /Users/fkasper/orca/workspaces/konfidence-v2/superadmin-feature -- task web:e2e`.
- `task lint test` does not run T-X1, because it needs a built binary and Chromium. The CI job `e2e` runs `task web:e2e` on every pull request, and `ci-gate` needs it.
- The orchestrator runs `task web:e2e` after the workflow passes its gate, and again before gate B (D-612).

T-X1 gets its database, its link, and its browser the same way locally and in CI:

| Need | Source |
| --- | --- |
| Binary with the UI | `task web:e2e` runs `task build`, which runs `web:build` first (TC-51b) and writes `bin/konfidence`. |
| Database | `task web:e2e` starts its own container `konfidence-e2e-<CHECKOUT_ID>` from the image and digest of `compose.yaml`, on `127.0.0.1:<E2E_POSTGRES_PORT>`. It waits for `pg_isready` and runs `bin/konfidence schema migrate`. A `defer:` removes the container. The development database stays untouched. |
| Configuration | `platforms/web/e2e/konfidence.e2e.yaml`, with `publicURL: "${KONFIDENCE_E2E_PUBLIC_URL}"`. The task sets it to `http://localhost:<E2E_PUBLIC_PORT>`. |
| Running core | The `webServer` of `playwright.config.ts` starts `bin/konfidence run all` and waits for `GET /` on the public URL. |
| Setup link | The test runs `bin/konfidence superadmin invite --config …` in `beforeAll` and reads the URL from stdout. |
| Browser | `pnpm exec playwright install chromium`, with `--with-deps` when the variable `CI` holds a value. The test adds the virtual authenticator of Chrome through a CDP session. |

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `controlplane/core/internal/setup/SPEC.md` | 0.2.4 | §3 to §10 |
| `controlplane/core/internal/account/SPEC.md` | 0.1.2 | §3 to §10 |
| `controlplane/core/SPEC.md` | 0.3.1 | §7, §8 (log link), §9, §10 new rows, appendix B |
| `controlplane/core/internal/db/SPEC.md` | 0.4.1 | §2, §4 without `ErrStale`, §7, §10 (`00002`), §12 ownership test and query tracer |
| `controlplane/issuer/SPEC.md` | 0.2.0 | §3 (core calls), §5 (relying party), §5.1, §16 rows of §5.1 |
| `docs/specs/internal-api/SPEC.md` | 0.2.1 | §4 (with the Go import path), §7a, §8 (5 s deadline) |
| `internal/runtime/SPEC.md` | 0.9.1 | §4 `DefineRequestPath`, §5, §8.1, §11 `publicURL`, §11.2 `LoadPublicURL`, §11.3, §16 new rows |
| `internal/runtime/runtimetest/SPEC.md` | 0.4.1 | §4 `NewCore`, `Env`, `RequestPathEnv`, `Dial`, `Start`; §5 `WithPublicURL` |
| `docs/specs/public-api/SPEC.md` | 0.4.0 | §5 (setup paths), §9 (no `request_id`), §10, §11 for the setup form |
| `docs/specs/commands/SPEC.md` | 0.7.0 | §5 `superadmin invite` |
| `platforms/web/SPEC.md` | 0.3.3 | §4 libraries of P2, §5, §6 (`/`, `/setup`), §9a, §11 setup rows |
| `docs/specs/layout/SPEC.md` | 0.11.3 | §6 and §7 for `account`, `superadmin`, and the issuer |
| `docs/specs/toolchain/SPEC.md` | 0.11.1 | TC-03, TC-55, TC-65a, and the `task generate` check of §14 |

## The slice leaves these cases out

- Six runtime §16 rows need split mode, which its own slice covers (D-587):
  - `run builder` opens no API port;
  - `run builder` starts without the database variable;
  - a split installation without certificates builds a release;
  - the core refuses a builder that calls a procedure of the issuer;
  - a builder with a certificate cannot pose as the issuer;
  - the issuer refuses a caller without the certificate of the core.
- Runtime §16 "SIGTERM ends a held sync call", which the bridge slice covers.
- Runtimetest §6 to §8: the fake job queue, `Jobs`, and its suite. The first worker slice covers them.
- Issuer §16 rows 1 to 14 (discovery, password, codes, sessions, OIDC, links of invites, refresh tokens, CI tokens, sudo mode). P3 covers login, codes, sessions, and refresh tokens; P4 and the organisation slices cover OIDC, discovery, invites, and CI tokens.
- Database §12 "a change based on an old view does not overwrite a newer change". The first slice with a versioned update covers it (D-611).
- Internal API §9 "The builder calls `ScannerService`". P3 covers it with the access table (D-598).
- Internal API §9 "A builder one minor version older finishes a build". The builder slice covers it.
- Web §11 rows on login, sessions, return paths, single sign-on, organisations, and `kden login`. P3 and P4 cover them.
- Public API §14 rows on paging, etags, request IDs, and client versions. The first resource slice (P4) covers them.
- `superadmin reset`, invites of further superadmins, and the passkey login, which P3 covers (D-605).

## These test cases prove the slice

Copy each case from its spec. A case that no spec lists goes to the open questions.

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| T-X1 | A person sets up an installation in a real browser | setup §10 (Playwright), web §11 "finishes the setup with a passkey" | G-e2e |
| T-S6 | a core without a public URL stops the start | core §10 | G-core |
| T-S7 | a development start shows a setup link | core §10, setup §10 | G-core |
| T-S8 | a production start shows no link | setup §10 | G-core |
| T-P1 | the first superadmin finishes the setup | setup §10 | G-core |
| T-P2 | an installation with a superadmin closes every method | setup §10 | G-core |
| T-P3 | a link used twice fails | setup §10 | G-core |
| T-P4 | a retried finish after success fails safely | setup §10 | G-core |
| T-P5 | an expired link fails | setup §10 | G-core |
| T-P6 | a wrong link fails | setup §10 | G-core |
| T-P7 | A malformed token is refused before any lookup | setup §10 | G-core |
| T-P8 | two browsers finish at once | setup §10 | G-core |
| T-P9 | a link from one replica works on another | setup §10 | G-core |
| T-P10 | A passkey for another origin is refused | setup §10 | G-core |
| T-P11 | A late finish is refused | setup §10 | G-core |
| T-P12 | a setup call over REST answers like Connect | setup §10 | G-core |
| T-P13 | a copy of the database opens no setup | account §10 | G-core |
| T-P14 | an invite after the setup fails, through `InviteSuperadmin` | setup §10 | G-core |
| T-O1 | `setup` changes no table of `account` behind its back | account §10, db §12 | G-ownership |
| T-O2 | a capability without tables beside capabilities with tables passes the ownership test | db §12 | G-ownership |
| T-R6 | an IP address in `publicURL` stops the start | runtime §16 | G-runtime |
| T-R7 | `run core` without the issuer stops before split mode | runtime §16 | G-runtime |
| T-R8 | a slow issuer cannot hold a database transaction of the core open | runtime §16 | G-runtime |
| T-R9 | the core refuses an upstream for an issuer in its own process | runtime §16 | G-runtime |
| T-I1 | a passkey created on another origin than the public URL | issuer §16 | G-issuer |
| T-I2 | a passkey created without user verification | issuer §16 | G-issuer |
| T-I3 | a registration finished after 5 minutes | issuer §16 | G-issuer |
| T-W1 | a person opens `/` before the setup | web §11 | G-web |
| T-W2 | a person submits the setup form with an expired link | web §11 | G-web |
| T-W3 | a person opens a setup link after the setup | web §11 | G-web |
| T-W4 | a person opens `/setup` without a token | web §11 | G-web |

The P1 rows of setup §10 (state, stale cookie, REST) keep their P1 tests.
T-P2 sends valid fields to each method, because a call that fails validation answers `invalid_argument` first (setup §7).
T-W2 fills the form, submits it, and gets `SETUP_LINK_INVALID` from `BeginSetup`. The page then says the link does not work.
T-R8 calls the in-process issuer from a context marked with `runtime.MarkTransaction`, as `db.InTx` marks it.

These P1 tests break under the new rules. Their test groups change them:

| File | Test group | Change | Spec rule |
| --- | --- | --- | --- |
| `controlplane/core/helpers_test.go` | G-core | Every config gets `publicURL: http://localhost:<public port>`, and every start registers the test issuer beside the core. | core §7 (stop without `publicURL`); setup §3 and §10 (the core dials `issuer`) |
| `controlplane/core/export_test.go` | G-core | `NewTestComponent` keeps its two arguments and sets `queryTracer` to `dbtest.Tracer(GinkgoTB(), ".")`, so every core test through it runs the tracer. | db §12 (D-312) |
| `platforms/web/src/App.test.tsx` | G-web | `App` takes a transport. The test answers `not_found` on `GetSetupState` and still expects the heading `Konfidence`. | web §9a (`/` calls `GetSetupState`) |

No runtime or command test breaks. Runtime tests register only their own core, and `config defaults` still prints `core`.
`api_test.go`, `ui_test.go`, and `start_test.go` stay unchanged. They start the core only through `start`, `startReady`, `runUntilExit`, and `configFile` of `helpers_test.go`, which G-core changes.
The rule test of `api_test.go` still stops before the database and the issuer. The core checks the access rules first (D-580).

## The tasks run in waves of their dependencies

Two tasks never share a file. K-3 owns every protobuf file, the buf configuration, `sqlc.yaml`, every migration, the queries of `account`, and all generated code. It runs `task generate`, which runs buf, then sqlc.
`task generate` installs the pnpm workspace with the frozen lockfile first, so K-3 waits for K-12.

| ID | Files | Depends on | Spec rules |
| --- | --- | --- | --- |
| K-1 | `Taskfile.yml`, `konfidence.dev.yaml`, `.github/workflows/ci.yml`, `.github/CODEOWNERS`, `mise.toml`, `mise.lock`, `.gitignore` | none | core appendix B; toolchain TC-03, TC-10, TC-32c, TC-55, TC-65a, and §14; D-307, D-315, D-612 |
| K-2 | `go.mod` and `go.sum` of `controlplane/core`, `controlplane/issuer`, `cmd/konfidence`, `internal`, `api`; `go.work.sum` | none | toolchain TC-03 |
| K-3 | `proto/konfidence/setup/v1alpha1/setup_service.proto`, `proto/konfidence/internal/issuer/v1/`, `buf.yaml`, `buf.gen.yaml`, `buf.gen.errordetails.yaml`, `api/konfidence/`, `platforms/kden-api/src/`, `controlplane/core/internal/apidoc/openapi.json`, `controlplane/core/sqlc.yaml`, `controlplane/core/migrations/00002_setup_drop_schema.sql`, `controlplane/core/migrations/00003_account_create_tables.sql`, `controlplane/core/internal/account/queries.sql`, `controlplane/core/internal/account/queries.sql.go`, `controlplane/core/internal/account/queries_db.go`, `controlplane/core/internal/account/queries_models.go` | K-1, K-2, K-12 | setup §5; issuer §5.1; internal API §4 (Go import path), §7a; public API §10 (`ErrorInfo` for the UI); account §4, §5; db §7, §10 |
| K-4 | `internal/runtime/component.go`, `internal/runtime/env.go`, `internal/runtime/config.go`, `internal/runtime/run.go`, `internal/runtime/publicurl.go` | none | runtime §4, §5, §8.1, §11, §11.2, §11.3; no caller check (§8.1, §10) |
| K-5 | `internal/runtime/runtimetest/runtimetest.go` | K-4 | runtimetest §4 (without jobs), §5 `WithPublicURL` |
| K-6 | `controlplane/core/internal/db/db.go`, `controlplane/core/internal/db/statements.go`, `controlplane/core/internal/db/dbtest/dbtest.go`, `controlplane/core/internal/db/dbtest/tracer.go` | K-2 | db §4, §12 (tracer, D-312) |
| K-7 | `controlplane/core/internal/account/account.go`, `controlplane/core/internal/account/link.go`, `controlplane/core/internal/account/challenge.go` | K-3, K-6 | account §6 to §9 |
| K-8 | `controlplane/issuer/issuer.go`, `controlplane/issuer/internal/passkey/passkey.go` | K-2, K-3, K-4 | issuer §3, §5, §5.1; internal API §7a |
| K-9 | `controlplane/core/internal/setup/service.go`, `controlplane/core/internal/setup/link.go`, `controlplane/core/internal/apierror/apierror.go` | K-4, K-7 | setup §3 to §9; core §7 (D-580 order) |
| K-10 | `controlplane/core/core.go`, `controlplane/core/config.go`, `controlplane/core/ready.go`, `controlplane/core/setuplink.go`, `controlplane/core/invite.go` | K-6, K-9 | core §7 to §9; setup §9; D-580 |
| K-11 | `cmd/konfidence/cmd/registry.go`, `cmd/konfidence/cmd/root.go`, `cmd/konfidence/cmd/superadmin/superadmin.go`, `cmd/konfidence/cmd/superadmin/invite.go` | K-8, K-10 | commands §5, §10; core §9 (registry); D-600 |
| K-12 | `platforms/web/package.json`, `platforms/kden-api/package.json`, `platforms/pnpm-lock.yaml` | none | web §4; toolchain TC-03 |
| K-13 | `platforms/web/src/main.tsx`, `platforms/web/src/App.tsx`, `platforms/web/src/index.css`, `platforms/web/src/routes/`, `platforms/web/src/routeTree.gen.ts`, `platforms/web/src/features/setup/` (non-test files), `platforms/web/src/ui/`, `platforms/web/src/locales/`, `platforms/web/vite.config.ts`, `platforms/web/lingui.config.ts`, `platforms/web/tsconfig.json` | K-3, K-12 | web §4, §5, §6, §9a; public API §10, §11 |
| K-14 | `platforms/web/playwright.config.ts`, `platforms/web/e2e/konfidence.e2e.yaml` | K-12 | setup §10 (Playwright); web §11; D-612 |

Waves: K-1, K-2, K-4, and K-12 first. Then K-3, K-5, K-6, and K-14. Then K-7, K-8, and K-13. Then K-9, then K-10, then K-11.
Six test groups plus the largest wave of four make ten agents per pass.

The vite router plugin writes `src/routeTree.gen.ts` from the route files of K-13. K-13 owns it as the only generated file outside K-3, because no other task can produce it.

### Versions checked against TC-03 on 2026-12-17 09:47 UTC

| Dependency | Version | Published | Source |
| --- | --- | --- | --- |
| `github.com/go-webauthn/webauthn` | v0.18.2 | 2026-09-19 | `go list -m -json` |
| `github.com/descope/virtualwebauthn` (tests only) | v1.0.5 | 2026-05-10 | `go list -m -json` |
| `github.com/google/uuid` | v1.6.0 | already in `controlplane/core/go.sum` | `controlplane/core/go.mod:51` |
| sqlc (mise, `aqua:sqlc-dev/sqlc`) | 1.31.1 | 2026-04-22 | `gh release list -R sqlc-dev/sqlc` |
| `@tanstack/react-router`, `@tanstack/router-plugin` | 1.171.0, 1.170.1 | 2026-12-05 | `npm view … time` |
| `@tanstack/react-form` | 1.33.6 | 2026-11-26 | `npm view … time` |
| `@tanstack/react-query` | 5.108.7 | 2026-12-08 | `npm view … time` |
| `@connectrpc/connect`, `@connectrpc/connect-web` | 2.3.2 | 2026-12-08 | `npm view … time`; 2.4.0 is younger than 7 days |
| `@connectrpc/connect-query` | 2.3.1 | 2026-08-09 | `npm view … time` |
| `@bufbuild/protobuf` | 2.17.0 | 2026-11-05 | `npm view … time`, already in the lockfile |
| `@bufbuild/protovalidate` | 1.3.2 | 2026-12-09 | `npm view … time` |
| `@lingui/core`, `@lingui/react`, `@lingui/cli`, `@lingui/vite-plugin`, `@lingui/babel-plugin-lingui-macro` | 6.12.0 | 2026-11-03 | `npm view … time`; 6.13.0 is younger than 7 days |
| `react-aria-components` | 1.23.0 | 2026-12-02 | `npm view … time` |
| `tailwindcss`, `@tailwindcss/vite` | 4.3.5 | 2026-11-06 | `npm view … time` |
| `@playwright/test` | 1.65.2 | 2026-12-01 | `npm view … time`; 1.66.0 is younger than 7 days |
| `@types/node` (web, for `e2e/setup.test.ts`) | 26.6.11 | 2026-11-26 | `npm view @types/node time` on 2026-12-17 10:29 UTC; 26.6.12 of 2026-12-10 11:38 UTC is younger than 7 days; major 26 matches node 26.15.0 of `mise.toml` |

`pnpm-workspace.yaml` sets `minimumReleaseAge: 10080`, so pnpm refuses a younger release anyway.
Peer ranges fit Vite 8: `@tailwindcss/vite` 4.3.5 accepts `^8`, `@lingui/vite-plugin` 6.12.0 accepts `^8`, `@tanstack/router-plugin` 1.170.1 accepts `>=6.0.0` and needs `@tanstack/react-router` `^1.171.0`.

### Facts the plan relies on

- Vite 8.4.2 accepts the forwarded `Host: localhost:<port>`: `isHostAllowedInternal` returns true for `localhost` and every `.localhost` name, whatever `allowedHosts` holds (`platforms/node_modules/.pnpm/vite@8.4.2/node_modules/vite/dist/node/chunks/node.js:16960-16975`).
- go-webauthn v0.18.2 refuses an IP address as relying party ID and accepts `localhost` (`protocol/utils.go:276`, `:366`).
- virtualwebauthn v1.0.5 works with these rules by source. `ParseAttestationOptions` reads both the bare options and a `publicKey` member (`attestation.go:28-30`). It sets the UV flag unless `UserNotVerified` (`attestation.go:89-95`). It takes the origin from `RelyingParty.Origin` (`attestation.go:72`). It signs `packed` with an ECDSA key in ASN.1 DER (`ec2.go:62`), which the default `ECDSASignatureEncodingDER` of go-webauthn accepts (`webauthn/types.go:310`).
- A response carries no resident-key flag, so go-webauthn does not check discoverability in a response. The options carry `residentKey: required` for the browser.
- The upstream tests of virtualwebauthn pin go-webauthn v0.16.5 (`go.mod:8`), not v0.18.2. No program ran here, because the permissions deny `go run`. The first G-core and G-issuer runs prove the pair.
- Browsers: `PublicKeyCredential.parseCreationOptionsFromJSON()` and `toJSON()` exist in Chrome and Edge 129, Firefox 119, and Safari 18.4 (`@mdn/browser-compat-data` 8.1.13, `api.PublicKeyCredential`).
- Playwright 1.65.2 offers `context.newCDPSession(page)`. Its CDP types list `WebAuthn.addVirtualAuthenticator` with `protocol`, `transport`, `hasResidentKey`, `hasUserVerification`, `isUserVerified`, and `automaticPresenceSimulation` (`playwright-core` 1.65.2, `types/protocol.d.ts:19816-19873`).
- sqlc reads goose migrations and ignores their `Down` part (https://docs.sqlc.dev/en/latest/howto/ddl.html).
- buf 1.76.0 takes `exclude_types` per plugin in a v2 template (`buf generate --help`, the plugin fields).
  A run over `proto/` with `exclude_types: [konfidence.setup.v1alpha1]` dropped that package from the output of `protoc-gen-es` and of `protoc-gen-connect-openapi`. Other packages stayed.
  The prefix `konfidence.setup` dropped nothing, so each entry names a full package.
- The internal package therefore stays out of `/api/openapi.json` and `platforms/kden-api` through `exclude_types: [konfidence.internal.issuer.v1]` on those two plugins of `buf.gen.yaml`. Go code still gets it. It needs no second template and no task change.
- Go forbids `controlplane/core` and `controlplane/issuer` to import `konfidence.cloud/api/konfidence/internal/…` (internal API §4, 0.2.1).
  buf 1.76.0 ran on a copy of `proto/` with a sample `PasskeyService`. A managed override set `go_package` for `konfidence/internal/issuer/v1`.
  Both Go plugins ran with `module=konfidence.cloud/api`.
  Every Go, TypeScript, and OpenAPI file that exists today came out byte-identical. The new files landed in `api/konfidence/internalapi/issuer/v1/`.
  `go vet` of a module `konfidence.cloud/controlplane/core` that imports `…/internalapi/issuer/v1/issuerv1connect` passed. The same import of `…/internal/issuer/v1` failed with `use of internal package … not allowed`.
- `platforms/kden-api` gets `google.rpc.ErrorInfo` only from a second template `buf.gen.errordetails.yaml` with the plugin `protoc-gen-es`.
  A second input in `buf.gen.yaml` fails: buf runs each input on its own, so `exclude_types` stops with `exclusion of type … not found`.
  The same holds for `types`. Without a filter, the Go plugins and the merged OpenAPI document would run on `error_details.proto`.
  The second template wrote only `platforms/kden-api/src/google/rpc/error_details_pb.ts`, and every other file stayed byte-identical.
- `createRouterTransport` of `@connectrpc/connect` 2.3.2 passes on a raw detail `{ type, value }`: `errorToJson` encodes it unchanged, and `errorFromJson` decodes it (`dist/esm/protocol-connect/error-json.js`).
  A run of `findDetails(ErrorInfoSchema)` on the client read the reason `SETUP_CLOSED` and the domain `konfidence.cloud`.

### Contracts between the tests and the code

The tests come before the code, so these signatures hold for both sides.

```go
// konfidence.cloud/internal/runtime (K-4)
func DefineRequestPath[C any](name string, defaults C, fn func(context.Context, RequestPathEnv, C) (Service, error)) Component
func LoadPublicURL(configPath string) (*url.URL, error)
// Env, RequestPathEnv, and CoreEnv as runtime §5, with PublicURL *url.URL.
// Errors of §8.1 name the component and the words "split mode".

// konfidence.cloud/internal/runtime/runtimetest (K-5)
func NewCore(tb testing.TB, opts ...Option) *Core
func (c *Core) Env(name string) runtime.Env
func (c *Core) RequestPathEnv(name string) runtime.RequestPathEnv
func (c *Core) Dial(name string) *connect.Client
func (c *Core) Start(svc runtime.Service) (stop func())
func WithPublicURL(u *url.URL) Option // default http://localhost

// konfidence.cloud/controlplane/core/internal/db (K-6)
type Config struct {
	URL      string
	MaxConns int32
	Tracer   pgx.QueryTracer // nil in production
}
func (p *Pool) Ping(ctx context.Context) error
func (p *Pool) AppliedVersions(ctx context.Context) ([]int64, error)
func Statements() []string // every SQL text that db sends itself

// konfidence.cloud/controlplane/core/internal/db/dbtest (K-6)
// Tracer fails tb on any statement that is no query constant of a *.sql.go file
// below roots, no entry of db.Statements, and no transaction or setting statement of pgx.
func Tracer(tb testing.TB, roots ...string) pgx.QueryTracer

// konfidence.cloud/api/konfidence/internalapi/issuer/v1 (package issuerv1) and its
// connect package …/internalapi/issuer/v1/issuerv1connect (K-3, internal API §4)

// konfidence.cloud/controlplane/core/internal/setup (K-9)
func New(pool *db.Pool, passkeys issuerv1connect.PasskeyServiceClient, publicURL *url.URL) *Service
// Methods replaces (*Service).Methods. The specs come from the generated registration,
// so the methods of an unimplemented handler carry the same access rules.
func Methods(h setupv1alpha1connect.SetupServiceHandler) []connect.Method

// konfidence.cloud/controlplane/core (K-10)
func Component() runtime.Component
func MigrateSchema(ctx context.Context, configPath string) error
var ErrSetupClosed = errors.New("a superadmin exists")
func InviteSuperadmin(ctx context.Context, configPath string) (link string, expiresAt time.Time, err error)

// unexported, used only through export_test.go of G-core
type options struct {
	publicMethods []connect.Method
	ui            fs.FS
	queryTracer   pgx.QueryTracer
}
func newComponent(opts options) runtime.Component
// export_test.go: NewTestComponent(publicMethods []connect.Method, ui fs.FS) runtime.Component
// sets queryTracer to dbtest.Tracer(GinkgoTB(), ".") for every core test that builds it.

// konfidence.cloud/controlplane/issuer (K-8)
type Config struct{}
func Component() runtime.Component // DefineRequestPath("issuer", Config{}, New)
func New(ctx context.Context, env runtime.RequestPathEnv, cfg Config) (runtime.Service, error)
// unexported, used only through export_test.go of G-issuer
func newService(ctx context.Context, env runtime.RequestPathEnv, now func() time.Time) (runtime.Service, error)
// export_test.go: NewWithClock(ctx, env, now) (runtime.Service, error)
```

- `newCore` runs in this order, so a bad access rule still stops the start without a database (D-580, `controlplane/core/core.go:37-41`):
  1. `access.CheckRules` on `setup.Methods(setupv1alpha1connect.UnimplementedSetupServiceHandler{})` plus `opts.publicMethods`;
  2. a nil `env.PublicURL` fails the start, and the error names `publicURL`;
  3. `env.Dial("issuer")`; without an issuer the start fails, and the error names `issuer`;
  4. `db.Open` with `opts.queryTracer`;
  5. registration of `setup.Methods(setup.New(pool, passkeys, env.PublicURL))` plus `opts.publicMethods`, each wrapped in the chain.
- `core.setup.logLink` is `Setup.LogLink` with the YAML key `logLink`. The core creates the link once, after `Ready` first returns nil, through `db.InTx` and `setup.CreateLink`.
- The log line is `msg="setup link"` with the attributes `url` and `expires_at`, at INFO, through the logger of the core.
- `InviteSuperadmin` reads `core.database.url` with `runtime.LoadSection` and the URL with `runtime.LoadPublicURL`. It returns `ErrSetupClosed` while a superadmin exists.
- `superadmin invite` prints the link and a line break to stdout, and `link expires at <RFC 3339>` to stderr. On `ErrSetupClosed` it returns an error whose text is `a superadmin exists`.
- The issuer refuses an expired ceremony through its own `now` before go-webauthn runs, so T-I3 needs no wait.
- IDs in `account` are `github.com/google/uuid.UUID`. `sqlc.yaml` overrides `uuid` to it.
- sqlc writes into the package `account`: `queries.sql.go`, `queries_db.go`, `queries_models.go`.

The test issuer of G-core lives in `controlplane/core/issuer_test.go` (setup §10):

- `runtime.DefineRequestPath("issuer", …)` registers `issuerv1connect.RegisterPasskeyServiceHandler(env.Internal, svc)`.
- It runs go-webauthn v0.18.2 with the table of issuer §5.1, relying party from `env.PublicURL`.
- The test drives the passkey through virtualwebauthn v1.0.5. It calls `BeginSetup`, parses `creation_options_json` with `ParseAttestationOptions`, and sends `CreateAttestationResponse` as `response_json`.
- G-core adds the test issuer to the registry of every start in `helpers_test.go`.

The ownership test lives in `controlplane/core/ownership_test.go`, package `core_test`.
Its helpers carry the prefix `ownership`, so they never collide with G-core.

UI test hooks hold for G-web, G-e2e, and K-13. Every string comes from the catalogue `src/locales/en/messages.po`.

| Element | Role and accessible name |
| --- | --- |
| Start page | heading level 1 `Konfidence` |
| Setup form | heading level 1 `Set up Konfidence`; textbox `Name`; textbox `E-mail address`; button `Create passkey` |
| Set up | heading level 1 `Konfidence is set up` |
| Invalid link | heading level 1 `This setup link does not work`; text that contains `konfidence superadmin invite` |
| Missing token | heading level 1 `A setup link is needed`; text that contains `konfidence superadmin invite` |
| Passkey failed | an alert with the text `The passkey was not created` and the button `Create passkey` again |

```ts
// platforms/web/src/App.tsx (K-13)
export function App(props: { transport: Transport; history?: RouterHistory }): JSX.Element
// main.tsx passes createConnectTransport({ baseUrl: "/" }) and the browser history.
```

- Component tests pass `createRouterTransport` of `@connectrpc/connect` and `createMemoryHistory({ initialEntries: [url] })`.
- The page calls `PublicKeyCredential.parseCreationOptionsFromJSON(JSON.parse(json))`, `navigator.credentials.create({ publicKey })`, and `JSON.stringify(credential.toJSON())`. G-web stubs these three.
- `vite.config.ts` excludes `e2e/**` from Vitest.

The Playwright contract holds for G-e2e and K-14:

- `playwright.config.ts` sets `testDir: "e2e"`, `testMatch: "**/*.test.ts"`, one project `chromium`, `use.baseURL` from `KONFIDENCE_E2E_PUBLIC_URL`, and a `webServer` that runs `${KONFIDENCE_BIN} run all --config e2e/konfidence.e2e.yaml`.
- `task web:e2e` sets `KONFIDENCE_BIN`, `KONFIDENCE_E2E_CONFIG`, `KONFIDENCE_E2E_PUBLIC_URL`, the four port variables, and `KONFIDENCE_DATABASE_URL` of the container.
- The test opens a CDP session and calls `WebAuthn.enable` and `WebAuthn.addVirtualAuthenticator` with `{ protocol: "ctap2", transport: "internal", hasResidentKey: true, hasUserVerification: true, isUserVerified: true, automaticPresenceSimulation: true }`.
- The ports of `web:e2e` sit in their own bands, each plus the port offset of the checkout.
- The bands start at 15000 (public), 16000 (bridge), 17000 (internal), 18000 (operations), and 19000 (Postgres).

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "superadmin-setup",
  "checkout": "/Users/fkasper/orca/workspaces/konfidence-v2/superadmin-feature",
  "plan": "/Users/fkasper/orca/workspaces/konfidence-v2/superadmin-feature/docs/plans/02-superadmin-setup.md",
  "scope": "core",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-core",
      "cases": ["T-S6", "T-S7", "T-S8", "T-P1", "T-P2", "T-P3", "T-P4", "T-P5", "T-P6", "T-P7", "T-P8", "T-P9", "T-P10", "T-P11", "T-P12", "T-P13", "T-P14"],
      "files": [
        "controlplane/core/helpers_test.go",
        "controlplane/core/export_test.go",
        "controlplane/core/issuer_test.go",
        "controlplane/core/setup_test.go",
        "controlplane/core/setuplink_test.go"
      ],
      "specs": [
        "controlplane/core/SPEC.md",
        "controlplane/core/internal/setup/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/issuer/SPEC.md",
        "internal/runtime/SPEC.md"
      ]
    },
    {
      "id": "G-ownership",
      "cases": ["T-O1", "T-O2"],
      "files": ["controlplane/core/ownership_test.go"],
      "specs": [
        "controlplane/core/internal/db/SPEC.md",
        "controlplane/core/internal/account/SPEC.md"
      ]
    },
    {
      "id": "G-runtime",
      "cases": ["T-R6", "T-R7", "T-R8", "T-R9"],
      "files": [
        "internal/runtime/publicurl_test.go",
        "internal/runtime/requestpath_test.go"
      ],
      "specs": ["internal/runtime/SPEC.md"]
    },
    {
      "id": "G-issuer",
      "cases": ["T-I1", "T-I2", "T-I3"],
      "files": [
        "controlplane/issuer/issuer_suite_test.go",
        "controlplane/issuer/export_test.go",
        "controlplane/issuer/passkey_test.go"
      ],
      "specs": [
        "controlplane/issuer/SPEC.md",
        "internal/runtime/runtimetest/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ]
    },
    {
      "id": "G-web",
      "cases": ["T-W1", "T-W2", "T-W3", "T-W4"],
      "files": [
        "platforms/web/src/App.test.tsx",
        "platforms/web/src/features/setup/setup.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/setup/SPEC.md"
      ]
    },
    {
      "id": "G-e2e",
      "cases": ["T-X1"],
      "files": ["platforms/web/e2e/setup.test.ts"],
      "specs": [
        "controlplane/core/internal/setup/SPEC.md",
        "platforms/web/SPEC.md",
        "docs/specs/commands/SPEC.md"
      ]
    }
  ],
  "tasks": [
    {
      "id": "K-1",
      "files": [
        "Taskfile.yml",
        "konfidence.dev.yaml",
        ".github/workflows/ci.yml",
        ".github/CODEOWNERS",
        "mise.toml",
        "mise.lock",
        ".gitignore"
      ],
      "dependsOn": [],
      "specs": [
        "docs/specs/toolchain/SPEC.md",
        "controlplane/core/SPEC.md",
        "controlplane/core/internal/db/SPEC.md"
      ],
      "rules": "Pin sqlc = \"1.31.1\" in mise.toml and refresh mise.lock (TC-03). proto:generate runs buf generate as today, then buf generate --template buf.gen.errordetails.yaml when that file exists (K-3 writes it), then sqlc generate -f controlplane/core/sqlc.yaml when that file exists. Add task web:e2e as the Exit check section of the plan states: deps web:install; task build; docker run of the postgres image and digest of compose.yaml as konfidence-e2e-{{.CHECKOUT_ID}} on 127.0.0.1:E2E_POSTGRES_PORT with POSTGRES_USER konfidence, POSTGRES_DB konfidence, POSTGRES_HOST_AUTH_METHOD trust; a defer that removes it; wait for pg_isready through docker exec; bin/konfidence schema migrate --config platforms/web/e2e/konfidence.e2e.yaml; pnpm --filter web exec playwright install chromium, with --with-deps when CI is set; pnpm --filter web exec playwright test. Ports: E2E public 15000, bridge 16000, internal 17000, operations 18000, Postgres 19000, each plus PORT_OFFSET, each overridable like the dev ports. Export KONFIDENCE_BIN, KONFIDENCE_E2E_CONFIG (e2e/konfidence.e2e.yaml), KONFIDENCE_E2E_PUBLIC_URL (http://localhost:<port>), KONFIDENCE_E2E_PUBLIC_PORT, KONFIDENCE_E2E_BRIDGE_PORT, KONFIDENCE_E2E_INTERNAL_PORT, KONFIDENCE_E2E_OPERATIONS_PORT, KONFIDENCE_DATABASE_URL. task lint test stays without e2e. konfidence.dev.yaml: add publicURL: \"http://localhost:${KONFIDENCE_PUBLIC_PORT}\" at the top and core.setup.logLink: true, exactly as core appendix B. ci.yml: add a job e2e (ubuntu-24.04, timeout 20 min) with the mise action for go node pnpm task, the Go and pnpm cache steps of the other jobs, and run: task web:e2e with CI set; add e2e to needs of ci-gate. Add a job generate (ubuntu-24.04, timeout 15 min) with the mise action for every generator tool (go task buf node pnpm sqlc and the pinned protoc plugins) and the pnpm cache step; it runs task generate, then git diff --exit-code (toolchain §14, TC-65, TC-65a); add generate to needs of ci-gate. CODEOWNERS: add **/exports.sql and /controlplane/core/migrations/ for @konfidence-project/kden-maintainer (D-307, D-315). .gitignore: platforms/web/test-results/ and platforms/web/playwright-report/."
    },
    {
      "id": "K-2",
      "files": [
        "controlplane/core/go.mod",
        "controlplane/core/go.sum",
        "controlplane/issuer/go.mod",
        "controlplane/issuer/go.sum",
        "cmd/konfidence/go.mod",
        "cmd/konfidence/go.sum",
        "internal/go.mod",
        "internal/go.sum",
        "api/go.mod",
        "api/go.sum",
        "go.work.sum"
      ],
      "dependsOn": [],
      "specs": ["docs/specs/toolchain/SPEC.md", "docs/specs/layout/SPEC.md"],
      "rules": "Add only these versions, each older than 7 days (TC-03): github.com/go-webauthn/webauthn v0.18.2 to controlplane/issuer and controlplane/core (the test issuer); github.com/descope/virtualwebauthn v1.0.5 to controlplane/issuer and controlplane/core (tests); github.com/google/uuid v1.6.0 as a direct requirement of controlplane/core; connectrpc.com/connect/v2 v2.1.0, github.com/onsi/ginkgo/v2 v2.36.0, and github.com/onsi/gomega v1.45.0 to controlplane/issuer, matching controlplane/core. go.yaml.in/yaml/v4 v4.0.0 becomes a direct requirement of controlplane/core, and google.golang.org/protobuf v1.36.12 a direct requirement of internal; both resolve today as indirect. Modules of the repository resolve through go.work and need no require line. Run go mod tidy through the runner only if a task exists for it; otherwise edit and verify with task controlplane:build. Commit go.work.sum only with lines these modules need."
    },
    {
      "id": "K-3",
      "files": [
        "proto/konfidence/setup/v1alpha1/setup_service.proto",
        "proto/konfidence/internal/issuer/v1/",
        "buf.yaml",
        "buf.gen.yaml",
        "buf.gen.errordetails.yaml",
        "api/konfidence/",
        "platforms/kden-api/src/",
        "controlplane/core/internal/apidoc/openapi.json",
        "controlplane/core/sqlc.yaml",
        "controlplane/core/migrations/00002_setup_drop_schema.sql",
        "controlplane/core/migrations/00003_account_create_tables.sql",
        "controlplane/core/internal/account/queries.sql",
        "controlplane/core/internal/account/queries.sql.go",
        "controlplane/core/internal/account/queries_db.go",
        "controlplane/core/internal/account/queries_models.go"
      ],
      "dependsOn": ["K-1", "K-2", "K-12"],
      "specs": [
        "controlplane/core/internal/setup/SPEC.md",
        "controlplane/issuer/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/db/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "Setup §5: add BeginSetup and FinishSetup with their access rules, HTTP annotations, buf.validate rules, and the reasons SETUP_LINK_INVALID = 2 and SETUP_PASSKEY_INVALID = 3, each with the comment buf:lint:ignore ENUM_VALUE_PREFIX like SETUP_CLOSED. Issuer §5.1: proto/konfidence/internal/issuer/v1/passkey_service.proto with package konfidence.internal.issuer.v1 and the messages of that section; give it no access rule and no HTTP annotation. Internal API §4 (0.2.1): its Go import path is konfidence.cloud/api/konfidence/internalapi/issuer/v1 with the Go package issuerv1, and the connect package is konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect. In buf.gen.yaml add to managed.override an entry file_option: go_package, path: konfidence/internal/issuer/v1, value: konfidence.cloud/api/konfidence/internalapi/issuer/v1;issuerv1, and change opt of protoc-gen-go and protoc-gen-connect-go from paths=source_relative to module=konfidence.cloud/api. The proto path and the proto package stay. Every Go file under api/ that exists today stays byte-identical, and the new files land in api/konfidence/internalapi/issuer/v1/. Never write Go code to api/konfidence/internal/, because Go forbids controlplane/core and controlplane/issuer to import it. Adjust buf.yaml only if buf lint needs it for the internal package. In buf.gen.yaml add exclude_types: [konfidence.internal.issuer.v1] to the plugins protoc-gen-es and protoc-gen-connect-openapi, so the internal PasskeyService reaches neither /api/openapi.json nor platforms/kden-api; keep it for protoc-gen-go and protoc-gen-connect-go. Each entry names a full package; a prefix matches nothing. Public API §10: the UI reads google.rpc.ErrorInfo from kden-api. Write buf.gen.errordetails.yaml at the root: version v2; one input module buf.build/googleapis/googleapis:8ac61b9e502343289c8c42b17aa5b245 (the googleapis commit of buf.lock; keep both equal) with paths [google/rpc/error_details.proto]; no managed block; one plugin, local platforms/kden-api/node_modules/.bin/protoc-gen-es, out platforms/kden-api/src, opt target=ts, no include_imports. It writes only platforms/kden-api/src/google/rpc/error_details_pb.ts. Never add googleapis as a second input of buf.gen.yaml: buf runs each input on its own, so exclude_types fails with not found, and the Go plugins and the OpenAPI document would run on error_details.proto. After task generate, grep proves that neither controlplane/core/internal/apidoc/openapi.json nor platforms/kden-api/src names PasskeyService. Migrations: 00002_setup_drop_schema.sql drops the schema setup (Down recreates it); 00003_account_create_tables.sql creates the schema account, the enums account.account_kind ('superadmin') and account.link_kind ('setup'), and the four tables of account §4 with every column, check, unique index, and foreign key there (Down drops the schema). sqlc.yaml in controlplane/core, every path relative to controlplane/core: engine postgresql, schema migrations, one entry for queries internal/account/queries.sql with gen.go.package account (the name of the capability) and gen.go.out internal/account, sql_package pgx/v5, output_db_file_name queries_db.go, output_models_file_name queries_models.go, an override of uuid to github.com/google/uuid.UUID, and no querier interface. queries.sql holds the queries that account §6 to §9 need, every table qualified with its schema, expiry against now(), updates that set updated_at = now() and version = version + 1, lists through = ANY($n). Run task generate, which writes api/, platforms/kden-api/src/, apidoc/openapi.json, and the sqlc output. Never edit generated files by hand."
    },
    {
      "id": "K-4",
      "files": [
        "internal/runtime/component.go",
        "internal/runtime/env.go",
        "internal/runtime/config.go",
        "internal/runtime/run.go",
        "internal/runtime/publicurl.go"
      ],
      "dependsOn": [],
      "specs": ["internal/runtime/SPEC.md"],
      "rules": "Runtime §4: DefineRequestPath with the signature of the plan. §5: PublicURL *url.URL on Env and CoreEnv, nil while publicURL is empty; RequestPathEnv with its own connect.Server per component. §8.1: build the server of each request-path component in the process; CoreEnv.Dial(name) returns a connectinprocess client on it with the default ProtoCopy; put no caller name into the context, because nothing reads it until split mode (runtime §8.1); the existing refusal of a marked context stays; Dial of an unknown name errors. Stop the process, before any constructor, when it runs a request-path component without the core (error names the component and split mode), or runs the core while a request-path component of the registry is not in the names (error names the component). Refuse core.upstreams as today and a listen key in a request-path section. Request-path components start after the core and drain with the other components. §11, §11.3: publicURL is a top-level key, expanded like the others; check scheme https, or http with host localhost; refuse an IP address host with an error that contains publicURL and IP address, a path other than empty or /, user info, query, and fragment; strip a trailing /. §11.2: LoadPublicURL with the same rules; ValidateConfig checks it too."
    },
    {
      "id": "K-5",
      "files": ["internal/runtime/runtimetest/runtimetest.go"],
      "dependsOn": ["K-4"],
      "specs": ["internal/runtime/runtimetest/SPEC.md", "internal/runtime/SPEC.md"],
      "rules": "Build only NewCore, Server, Env, RequestPathEnv, Dial, Start, and the option WithPublicURL of runtimetest §4 and §5, with the rules there. Leave out the fake job queue, Jobs, and the other options. Env and RequestPathEnv set PublicURL to http://localhost or the option. Dial returns a connectinprocess client on the server that RequestPathEnv created, without a caller name (runtime §8.1)."
    },
    {
      "id": "K-6",
      "files": [
        "controlplane/core/internal/db/db.go",
        "controlplane/core/internal/db/statements.go",
        "controlplane/core/internal/db/dbtest/dbtest.go",
        "controlplane/core/internal/db/dbtest/tracer.go"
      ],
      "dependsOn": ["K-2"],
      "specs": ["controlplane/core/internal/db/SPEC.md"],
      "rules": "Db §4 and §12 with the contract of the plan. Config.Tracer goes into the pgx connection config when not nil. Ping runs the readiness probe, AppliedVersions reads the applied goose versions; both move here from controlplane/core/ready.go so the tracer knows their SQL. statements.go holds every SQL text that db sends (session settings, the version check, Ping, AppliedVersions) and Statements returns them. dbtest.Tracer parses each *.sql.go below the given roots with go/parser, collects the string constants, and fails tb on any other statement unless db.Statements holds it or it is a transaction or setting statement of pgx (BEGIN, COMMIT, ROLLBACK, SAVEPOINT, RELEASE, SET, SHOW, DEALLOCATE). Do not define ErrStale (D-611). Clone and Empty keep their behaviour."
    },
    {
      "id": "K-7",
      "files": [
        "controlplane/core/internal/account/account.go",
        "controlplane/core/internal/account/link.go",
        "controlplane/core/internal/account/challenge.go"
      ],
      "dependsOn": ["K-3", "K-6"],
      "specs": ["controlplane/core/internal/account/SPEC.md", "controlplane/core/internal/db/SPEC.md"],
      "rules": "Account §6 to §9 exactly, on the generated queries of K-3: the types, ErrLinkInvalid, ErrChallengeInvalid, NewUserHandle, CreateLink (32 bytes from crypto/rand, SHA-256 hash stored, token base64url without padding, 24 hours), FindLink (ErrLinkInvalid for kind, unknown, ended, expired, and a token that is not 43 base64url characters), EndLinks (used_at and ended_at on used, ended_at on every other live link of the kind), CreateChallenge (delete the other challenges of the link, expiry now() + 5 minutes), FindChallenge, DeleteChallenge, SuperadminExists, CreateSuperadmin (account and passkey). Write functions take db.Tx, read functions db.Reader. No exports.sql. No transaction of its own, no component call."
    },
    {
      "id": "K-8",
      "files": [
        "controlplane/issuer/issuer.go",
        "controlplane/issuer/internal/passkey/passkey.go"
      ],
      "dependsOn": ["K-2", "K-3", "K-4"],
      "specs": ["controlplane/issuer/SPEC.md", "docs/specs/internal-api/SPEC.md", "internal/runtime/SPEC.md"],
      "rules": "Issuer §5.1 with the contract of the plan. Component uses runtime.DefineRequestPath(\"issuer\", Config{}, New); New calls newService with time.Now. newService fails while env.PublicURL is nil, with an error that names publicURL, and registers PasskeyService on env.Internal. internal/passkey implements BeginRegistration and FinishRegistration on go-webauthn v0.18.2: RPID the host of PublicURL, RPOrigins only its origin, RPDisplayName Konfidence, resident key required, user verification required, attestation none, registration timeout 5 minutes enforced. creation_options_json is the JSON of CredentialCreation.Response (the publicKey member). ceremony is the JSON of webauthn.SessionData. FinishRegistration checks the expiry of the ceremony against now before go-webauthn, refuses a user handle that differs from the ceremony, parses response_json with protocol.ParseCredentialCreationResponseBytes, and answers each refusal invalid_argument with ErrorInfo reason INVALID_REQUEST of konfidence.api.v1alpha1. Return credential ID, public key, sign count, AAGUID, transports, and the backup flags. Log nothing of ceremony, response_json, or user_handle. Store nothing."
    },
    {
      "id": "K-9",
      "files": [
        "controlplane/core/internal/setup/service.go",
        "controlplane/core/internal/setup/link.go",
        "controlplane/core/internal/apierror/apierror.go"
      ],
      "dependsOn": ["K-4", "K-7"],
      "specs": ["controlplane/core/internal/setup/SPEC.md", "controlplane/core/internal/account/SPEC.md", "controlplane/core/internal/db/SPEC.md"],
      "rules": "Setup §3 to §9 with the contract of the plan. New(pool *db.Pool, passkeys issuerv1connect.PasskeyServiceClient, publicURL *url.URL) *Service. Replace the method (*Service).Methods with the package function Methods(h setupv1alpha1connect.SetupServiceHandler) []connect.Method, built as today on the handler it gets. The core checks the access rules on Methods(setupv1alpha1connect.UnimplementedSetupServiceHandler{}) before it opens the pool (D-580). GetSetupState answers SETUP_PHASE_REQUIRED or not_found with SETUP_CLOSED through apierror. BeginSetup and FinishSetup run the steps of §5 in order; every issuer call has a 5 s deadline (internal API §8) and runs outside InTx; FinishSetup runs steps 6 to 9 in one InTx with Serializable; map errors as the table of §6, an issuer invalid_argument to SETUP_PASSKEY_INVALID and any other issuer error to internal. Labels of issuer §5.1: user_name is the e-mail plus \" (superadmin)\", user_display_name the name plus \" (superadmin)\". link.go: ErrClosed and CreateLink(ctx, tx, publicURL) of §9, returning <publicURL>/setup#<token>. Never log a token, a ceremony, or WebAuthn JSON."
    },
    {
      "id": "K-10",
      "files": [
        "controlplane/core/core.go",
        "controlplane/core/config.go",
        "controlplane/core/ready.go",
        "controlplane/core/setuplink.go",
        "controlplane/core/invite.go"
      ],
      "dependsOn": ["K-6", "K-9"],
      "specs": ["controlplane/core/SPEC.md", "controlplane/core/internal/setup/SPEC.md", "internal/runtime/SPEC.md"],
      "rules": "Core §7 to §9 with the contract of the plan. config.go: setup.logLink (default false). core.go: keep the order of the contract of the plan. First access.CheckRules on setup.Methods(setupv1alpha1connect.UnimplementedSetupServiceHandler{}) plus opts.publicMethods, before any database work (D-580). Then fail when env.PublicURL is nil, naming publicURL; call env.Dial(\"issuer\") and fail naming issuer; open the pool with options.queryTracer as db.Config.Tracer; register setup.Methods(setup.New(pool, issuerv1connect.NewPasskeyServiceClient on the Dial client, env.PublicURL)) plus opts.publicMethods with the chain. ready.go: use pool.Ping and pool.AppliedVersions instead of its own SQL. setuplink.go: with logLink on, once Ready first returns nil, run InTx with setup.CreateLink and log msg setup link with url and expires_at at INFO; on setup.ErrClosed log nothing; on another error log an error and keep running. invite.go: ErrSetupClosed and InviteSuperadmin, which reads the core section with runtime.LoadSection and the URL with runtime.LoadPublicURL, errors naming publicURL when it is nil, opens the pool, runs one InTx with setup.CreateLink, maps setup.ErrClosed to ErrSetupClosed, and closes the pool."
    },
    {
      "id": "K-11",
      "files": [
        "cmd/konfidence/cmd/registry.go",
        "cmd/konfidence/cmd/root.go",
        "cmd/konfidence/cmd/superadmin/superadmin.go",
        "cmd/konfidence/cmd/superadmin/invite.go"
      ],
      "dependsOn": ["K-8", "K-10"],
      "specs": ["docs/specs/commands/SPEC.md", "controlplane/core/SPEC.md"],
      "rules": "registry.go lists core.Component() and issuer.Component() (D-600). root.go adds the noun superadmin through superadmin.NewCommand. superadmin.go: the noun, Short set, no RunE. invite.go: newInviteCommand, verb invite, flag --config with default /etc/konfidence/config.yaml, RunE calls core.InviteSuperadmin and prints the link plus a line break to stdout and link expires at <RFC 3339> to stderr; on core.ErrSetupClosed it returns an error with the text a superadmin exists. No reset command in P2."
    },
    {
      "id": "K-12",
      "files": [
        "platforms/web/package.json",
        "platforms/kden-api/package.json",
        "platforms/pnpm-lock.yaml"
      ],
      "dependsOn": [],
      "specs": ["platforms/web/SPEC.md", "docs/specs/toolchain/SPEC.md"],
      "rules": "Add exactly the versions of the table Versions checked against TC-03 of the plan, with save-exact. web dependencies: @tanstack/react-router, @tanstack/react-form, @tanstack/react-query, @connectrpc/connect, @connectrpc/connect-web, @connectrpc/connect-query, @bufbuild/protobuf, @bufbuild/protovalidate, @lingui/core, @lingui/react, react-aria-components, and kden-api as workspace:*. web devDependencies: @tanstack/router-plugin, @lingui/cli, @lingui/vite-plugin, @lingui/babel-plugin-lingui-macro, tailwindcss, @tailwindcss/vite, @playwright/test, and @types/node 26.6.11 for e2e/setup.test.ts. Add no Testing Library. Add the scripts e2e (playwright test) and lingui:extract. kden-api: dependency @bufbuild/protobuf 2.17.0, and an exports map so web imports kden-api/konfidence/setup/v1alpha1/setup_service_pb and kden-api/google/rpc/error_details_pb. Run pnpm install from platforms/ to update the lockfile; pnpm refuses any release younger than 7 days."
    },
    {
      "id": "K-13",
      "files": [
        "platforms/web/src/main.tsx",
        "platforms/web/src/App.tsx",
        "platforms/web/src/index.css",
        "platforms/web/src/routes/",
        "platforms/web/src/routeTree.gen.ts",
        "platforms/web/src/features/setup/setup.tsx",
        "platforms/web/src/features/setup/passkey.ts",
        "platforms/web/src/ui/",
        "platforms/web/src/locales/",
        "platforms/web/vite.config.ts",
        "platforms/web/lingui.config.ts",
        "platforms/web/tsconfig.json"
      ],
      "dependsOn": ["K-3", "K-12"],
      "specs": ["platforms/web/SPEC.md", "controlplane/core/internal/setup/SPEC.md", "docs/specs/public-api/SPEC.md"],
      "rules": "Web §4, §5, §6, §9a with the UI test hooks and the App contract of the plan. vite.config.ts: router plugin (file-based, routes in src/routes, output src/routeTree.gen.ts), React with the React Compiler as today, Lingui, Tailwind; Vitest excludes e2e/**. Routes: src/routes/__root.tsx, src/routes/index.tsx (calls GetSetupState through connect-query; SETUP_PHASE_REQUIRED navigates to /setup; not_found shows the start page), src/routes/setup.tsx (renders the feature). features/setup/setup.tsx: the states of web §9a with TanStack Form and React Aria fields, checks with protovalidate-es against BeginSetupRequest, the token only from the hash of the router location (useLocation of TanStack Router, so the memory history of the tests carries it), never from window.location, and only into the request bodies. Read the reason of an error with ConnectError.from(err).findDetails(ErrorInfoSchema), ErrorInfoSchema from kden-api/google/rpc/error_details_pb (public API §10), and compare it with the names of SetupErrorReason. features/setup/passkey.ts: parseCreationOptionsFromJSON, navigator.credentials.create, toJSON. ui/: the shared field, button, and alert on React Aria, without API calls. locales/en/messages.po holds every string. Tailwind default theme, no Figma tokens. tsconfig.json type-checks src with its tests and e2e/ (include e2e), with the types of node for e2e/setup.test.ts. Never call fetch for the API."
    },
    {
      "id": "K-14",
      "files": [
        "platforms/web/playwright.config.ts",
        "platforms/web/e2e/konfidence.e2e.yaml"
      ],
      "dependsOn": ["K-12"],
      "specs": ["controlplane/core/internal/setup/SPEC.md", "platforms/web/SPEC.md", "controlplane/core/SPEC.md"],
      "rules": "The Playwright contract of the plan. konfidence.e2e.yaml: publicURL \"${KONFIDENCE_E2E_PUBLIC_URL}\", identity disabled, operations 127.0.0.1:${KONFIDENCE_E2E_OPERATIONS_PORT}, core.listen public and bridge on 127.0.0.1 with the E2E port variables and tls: disabled, core.listen internal with only an address on 127.0.0.1 and its E2E port, because the internal listener has no tls key (internal/runtime/config.go:65) and identity disabled turns its TLS off, core.database.url \"${KONFIDENCE_DATABASE_URL}\", no devServer, no logLink. playwright.config.ts: testDir e2e, testMatch **/*.test.ts, one chromium project, baseURL from KONFIDENCE_E2E_PUBLIC_URL, fullyParallel false, webServer that runs ${KONFIDENCE_BIN} run all --config e2e/konfidence.e2e.yaml, url the base URL plus /, reuseExistingServer false, timeout 60 s."
    }
  ]
}
```

## The operator decided the open questions at gate A

The operator approved every recommendation on 2026-12-17.

- The Go tests of the setup run against a test issuer. G-issuer and T-X1 cover the real issuer.
- `WithPublicURL` of runtimetest defaults to `http://localhost`.
- The core dials the issuer in its constructor, so `run core` without the issuer stops at start until split mode.
- T-P14 tests that an invite fails after the setup.
- No test covers `publicURL` in `konfidence.dev.yaml`.
- An issuer timeout answers `internal` until split mode changes it to `unavailable`.
- Playwright 1.65.2, connect 2.3.2, and Lingui 6.12.0 satisfy TC-03.
- Issues track the pin of Chromium in CI and the lint for internal packages in the OpenAPI document.
- K-13 owns and commits `routeTree.gen.ts`.
