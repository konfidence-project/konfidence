# Plan 01: the core serves the UI and answers one anonymous call through the access chain

**Slice:** core-skeleton · **Branch:** `feat/core-skeleton` · **Status:** approved
**Specs:** the nine of the table below. **Decisions:** D-468 to D-470, D-566, D-572 to D-593

Status values: draft, approved, built, merged.

## The slice ends when the exit check passes

- Outcome: `task dev` opens the UI on the public port of the core, and an anonymous client reads the setup state.
- Exit check: test case T-1, run by `mise exec -C /Users/fkasper/orca/workspaces/konfidence-v2/base-setup -- task lint test`.

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `controlplane/core/SPEC.md` | 0.1.0 | §3 to §10, appendix B |
| `controlplane/core/internal/setup/SPEC.md` | 0.1.0 | §4, §6 |
| `internal/runtime/SPEC.md` | 0.8.1 | §4 with `DefineCore` only, §5 `CoreEnv` only, §7, §10 server side, §11, §12 without OTLP, §13, §14, §15 without step 2 |
| `controlplane/core/internal/db/SPEC.md` | 0.3.0 | §4 without `ErrStale`, §5, §6, §10, the suite of §12 (D-584) |
| `controlplane/core/internal/access/SPEC.md` | 0.3.0 | §3 for open kinds, §4 |
| `docs/specs/public-api/SPEC.md` | 0.2.0 | §3, §4, §5 for one method and OpenAPI, §10, §11 for the core |
| `docs/specs/toolchain/SPEC.md` | 0.11.0 | TC-32a to TC-32d, TC-41a, TC-41b, TC-46, TC-51 to TC-51b, TC-61a |
| `docs/specs/layout/SPEC.md` | 0.11.3 | §4 to §6 for the new packages |
| `docs/specs/commands/SPEC.md` | 0.6.1 | §5 for `run`, `schema migrate`, `config validate`, `config defaults` |

## The slice leaves these cases out

- Workers, request-path components, `Env`, `RequestPathEnv`, `Dial`, and network clients (runtime §5, §8, §9). Split mode follows D-572 and D-587.
- OTLP push of runtime §12, and step 2 of the drain in runtime §15. The bridge slice brings held sync calls.
- Runtime §16 rows about the builder, the issuer, split mode, held sync calls, and `Dial` inside `InTx`.
- sqlc, the ownership test, the query tracer, and `ErrStale`, which P2 covers (D-584).
- Permissions, roles, bindings, and the catalogue of access §5 to §13, which P4 covers.
- The lint of access rules and HTTP annotations, which an issue tracks (D-581).
- The internal access table, which the keyring of P2 brings (D-589).
- The closing of the setup service, which P2 covers (D-574).
- The access row "a browser with an expired session cookie opens the login", which P3 covers with discovery.
- Public API §6 to §9 and §13, which come with the first resource and the first client.
- Any API call from the UI (D-591).
- TC-54 (ESLint and Prettier) and the depguard rules for layout §7, which issues track.

## These test cases prove the slice

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| T-1 | `run all` answers a public call and reports ready | runtime §16 | G-core |
| T-A1 | an anonymous client reads the setup state | core §10, setup §6 | G-core |
| T-A2 | an anonymous client with a stale cookie reads the setup state | core §10, setup §6 | G-core |
| T-A3 | the same read over REST and Connect | core §10, public API §14, setup §6 | G-core |
| T-A4 | a tool reads the API description | core §10 | G-core |
| T-A5 | an unknown procedure is not answered by the UI | core §10 | G-core |
| T-A6 | an unknown REST path is not answered by the UI | core §10 | G-core |
| T-A7 | a login path is not answered by the UI before the issuer exists | core §10 | G-core |
| T-A8 | an MCP client finds no endpoint before the MCP server exists | core §10 | G-core |
| T-A9 | a request that breaks a validation rule reaches no handler | core §10, public API §14 | G-core |
| T-A10 | the core refuses an anonymous caller before the handler | core §10 | G-core |
| T-A11 | an invalid request to a protected method names the input first | core §10 | G-core |
| T-A12 | a method without an access rule stops the start | core §10 | G-core |
| T-U1 | a browser opens the start page of a built binary | core §10 | G-core |
| T-U2 | a browser reloads a deep link of the UI | core §10 | G-core |
| T-U3 | a binary without a built UI still starts and says so | core §10 | G-core |
| T-U4 | a missing asset does not answer a page | core §10 | G-core |
| T-U5 | a browser loads the UI of a new release | core §10 | G-core |
| T-U6 | a change of the UI reaches the developer without a rebuild | core §10 | G-core |
| T-U7 | the hot reload of Vite reaches the browser | core §10 | G-core |
| T-U8 | a stopped dev server shows the cause | core §10 | G-core |
| T-S1 | a typo in the core section stops the start | core §10 | G-core |
| T-S2 | an empty database URL stops the start | core §10 | G-core |
| T-S3 | the core waits for its migrations | core §10 | G-core |
| T-S4 | the core turns ready after the migration | core §10 | G-core |
| T-S5 | the public port serves TLS from files | core §10 | G-core |
| T-R1 | a failed component stops the process | runtime §16 | G-runtime |
| T-R2 | an unset variable stops the start | runtime §16 | G-runtime |
| T-R3 | `config defaults` prints every component | runtime §16 | G-runtime |
| T-R4 | `/metrics` shows a meter of a component | runtime §16 | G-runtime |
| T-R5 | a renewed certificate reaches new connections | runtime §16 | G-runtime |
| T-D1 | a slow query fails the request within 5 s and frees its connection | db §12 | G-db |
| T-D2 | a request that hangs inside a transaction frees its connection within 10 s | db §12 | G-db |
| T-D3 | two operators who change the same thing at once both succeed | db §12 | G-db |
| T-D4 | a failed request leaves no half-written change | db §12 | G-db |
| T-D5 | a repeated upgrade does not fail on migrations | db §12 | G-db |
| T-D6 | two upgrades started at once apply each migration once | db §12 | G-db |

The runtime tests use a core of their own, built with `DefineCore` inside the test files.
T-R2 puts `${MISSING}` into the section of the test core, because P1 registers no other component.

## The tasks run in waves of their dependencies

Two tasks never share a file. K-3 owns every protobuf file and runs `task generate`.

| ID | Files | Depends on | Spec rules |
| --- | --- | --- | --- |
| K-1 | `Taskfile.yml`, `.air.controlplane.toml`, `.github/workflows/ci.yml`, `konfidence.dev.yaml`, `.gitignore` | none | toolchain TC-32a to TC-32d, TC-41a, TC-41b, TC-46, TC-51a, TC-51b; core appendix B |
| K-2 | every `go.mod` and `go.sum` of `internal`, `api`, `controlplane/core`, `cmd/konfidence`; `go.work.sum` | none | toolchain TC-03 |
| K-3 | `proto/`, `buf.yaml`, `buf.lock`, `buf.gen.yaml`, `buf.gen.chaintest.yaml`, `mise.toml`, `mise.lock`, `api/konfidence/`, `platforms/kden-api/src/`, `controlplane/core/internal/apidoc/`, `controlplane/core/internal/chaintest/` | K-1, K-2 | access §4; public API §4, §5, §10; setup §4; D-577, D-578, D-590 |
| K-4 | `internal/runtime/component.go`, `internal/runtime/env.go`, `internal/runtime/config.go`, `internal/runtime/expand.go`, `internal/runtime/transaction.go` | K-2 | runtime §4, §5, §8 (refusal), §11 |
| K-5 | `internal/runtime/run.go`, `internal/runtime/listen.go`, `internal/runtime/operations.go`, `internal/runtime/tls.go`, `internal/runtime/drain.go` | K-4 | runtime §5, §7, §10, §12 to §15 |
| K-6 | `controlplane/core/internal/db/db.go`, `controlplane/core/internal/db/tx.go`, `controlplane/core/internal/db/migrate.go`, `controlplane/core/internal/db/dbtest/` (non-test files) | K-2, K-5 | db §4 to §6, §10, §12 (dbtest) |
| K-7 | `controlplane/core/internal/access/` (non-test `.go` files), `controlplane/core/internal/validation/` | K-3 | access §3, §4; public API §3, §10, §11; D-579, D-580 |
| K-8 | `controlplane/core/internal/setup/service.go` | K-3 | setup §4 |
| K-9 | `controlplane/core/internal/webui/` (non-test files, `placeholder/index.html`, `dist/.gitkeep`) | none | core §6 |
| K-10 | `controlplane/core/core.go`, `controlplane/core/config.go`, `controlplane/core/routes.go`, `controlplane/core/ready.go`, `controlplane/core/migrate.go`, `controlplane/core/migrations/` | K-5, K-6, K-7, K-8, K-9 | core §3 to §8 |
| K-11 | `cmd/konfidence/cmd/root.go`, `cmd/konfidence/cmd/deps/`, `cmd/konfidence/cmd/registry.go`, `cmd/konfidence/cmd/run.go`, `cmd/konfidence/cmd/schema/`, `cmd/konfidence/cmd/config/` | K-10 | commands §5, §10; runtime §11.2 |

Waves: K-1, K-2, K-9 first. Then K-3 and K-4. Then K-5, K-7, and K-8. Then K-6, then K-10, then K-11.
Three test groups plus the largest wave of three make six agents per pass.

### Contracts between the tests and the code

The tests come before the code, so these Go signatures hold for both sides.

```go
// konfidence.cloud/controlplane/core
func Component() runtime.Component
func MigrateSchema(ctx context.Context, configPath string) error

// unexported, used only through export_test.go of G-core
type options struct {
	publicMethods []connect.Method // wrapped and registered like setup, before the start check of D-580
	ui            fs.FS            // nil means webui.Files()
}
func newComponent(opts options) runtime.Component

// konfidence.cloud/controlplane/core/internal/chaintest (K-3)
func New() *Service                    // ChainTestService: Anonymous, Authenticated, Superadmin
func (s *Service) Methods() []connect.Method
func (s *Service) Handled() []string   // procedures whose handler ran
func NoRuleMethods() []connect.Method  // NoRuleService: one method without an access rule

// konfidence.cloud/controlplane/core/internal/db/dbtest (K-6)
// Both read KONFIDENCE_TEST_DATABASE_URL and fail without it.
func Clone(ctx context.Context, migrations fs.FS) (url string, cleanup func(), err error)
func Empty(ctx context.Context) (url string, cleanup func(), err error)
```

- `runtime.Run` logs through `slog.Default()`, so a test reads the log through `slog.SetDefault`.
- `runtime.Run` returns an error for every exit with 1, and nil after its context ends and the drain finishes.
- The UI file system holds `dist/…` and `placeholder/index.html`, as `webui.Files()` returns it.
- Each `ChainTestService` method takes its own request with `text`, at least one character long.
- The core wraps the `Handler` of each public method with its chain, then registers it on `Servers.Public`. connect-go applies server interceptors only in `NewServer`.

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "core-skeleton",
  "checkout": "/Users/fkasper/orca/workspaces/konfidence-v2/base-setup",
  "plan": "/Users/fkasper/orca/workspaces/konfidence-v2/base-setup/docs/plans/01-core-skeleton.md",
  "scope": "core",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-core",
      "cases": [
        "T-1",
        "T-A1",
        "T-A2",
        "T-A3",
        "T-A4",
        "T-A5",
        "T-A6",
        "T-A7",
        "T-A8",
        "T-A9",
        "T-A10",
        "T-A11",
        "T-A12",
        "T-U1",
        "T-U2",
        "T-U3",
        "T-U4",
        "T-U5",
        "T-U6",
        "T-U7",
        "T-U8",
        "T-S1",
        "T-S2",
        "T-S3",
        "T-S4",
        "T-S5"
      ],
      "files": [
        "controlplane/core/core_suite_test.go",
        "controlplane/core/export_test.go",
        "controlplane/core/helpers_test.go",
        "controlplane/core/api_test.go",
        "controlplane/core/ui_test.go",
        "controlplane/core/start_test.go"
      ],
      "specs": [
        "controlplane/core/SPEC.md",
        "controlplane/core/internal/setup/SPEC.md",
        "internal/runtime/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ]
    },
    {
      "id": "G-runtime",
      "cases": [
        "T-R1",
        "T-R2",
        "T-R3",
        "T-R4",
        "T-R5"
      ],
      "files": [
        "internal/runtime/runtime_suite_test.go",
        "internal/runtime/runtime_test.go"
      ],
      "specs": [
        "internal/runtime/SPEC.md"
      ]
    },
    {
      "id": "G-db",
      "cases": [
        "T-D1",
        "T-D2",
        "T-D3",
        "T-D4",
        "T-D5",
        "T-D6"
      ],
      "files": [
        "controlplane/core/internal/db/db_suite_test.go",
        "controlplane/core/internal/db/db_test.go",
        "controlplane/core/internal/db/testdata/"
      ],
      "specs": [
        "controlplane/core/internal/db/SPEC.md"
      ]
    }
  ],
  "tasks": [
    {
      "id": "K-1",
      "files": [
        "Taskfile.yml",
        ".air.controlplane.toml",
        ".github/workflows/ci.yml",
        "konfidence.dev.yaml",
        ".gitignore"
      ],
      "dependsOn": [],
      "specs": [
        "docs/specs/toolchain/SPEC.md",
        "controlplane/core/SPEC.md"
      ],
      "rules": "Toolchain TC-32a to TC-32d: root test and controlplane:test run postgres:start first; go:test exports KONFIDENCE_TEST_DATABASE_URL for the Postgres of the checkout; the CI Go job of the controlplane end runs postgres as a GitHub Actions service from the image and digest in compose.yaml, trusting connections without a password, and sets KONFIDENCE_TEST_DATABASE_URL; bridge and cli jobs get no service. TC-41a and TC-41b: derive KONFIDENCE_PUBLIC_PORT, KONFIDENCE_BRIDGE_PORT, KONFIDENCE_INTERNAL_PORT, KONFIDENCE_OPERATIONS_PORT, and KONFIDENCE_VITE_PORT from CHECKOUT_ID as POSTGRES_PORT is derived, each overridable by its environment variable and never colliding with each other; controlplane:dev exports them and KONFIDENCE_DATABASE_URL; web:dev runs Vite on KONFIDENCE_VITE_PORT with --strictPort. Write konfidence.dev.yaml exactly as appendix B of the core spec. TC-46: .air.controlplane.toml runs ./bin/konfidence schema migrate --config konfidence.dev.yaml before ./bin/konfidence run all --config konfidence.dev.yaml (a pre-command or a wrapper in args). TC-51a: web:build copies platforms/web/dist into controlplane/core/internal/webui/dist, replacing the old copy but keeping dist/.gitkeep. TC-51b: the root build runs web:build before go:build. proto:generate also runs buf generate --template buf.gen.chaintest.yaml. .gitignore ignores controlplane/core/internal/webui/dist/* except dist/.gitkeep (D-582)."
    },
    {
      "id": "K-2",
      "files": [
        "internal/go.mod",
        "internal/go.sum",
        "api/go.mod",
        "api/go.sum",
        "controlplane/core/go.mod",
        "controlplane/core/go.sum",
        "cmd/konfidence/go.mod",
        "cmd/konfidence/go.sum",
        "go.work.sum"
      ],
      "dependsOn": [],
      "specs": [
        "docs/specs/toolchain/SPEC.md"
      ],
      "rules": "Add every module requirement of the slice with go get at a version at least 7 days old (TC-03), so later tasks never touch a go.mod. internal: connectrpc.com/connect/v2 v2.1.0, go.yaml.in/yaml/v4 v4.0.0, sigs.k8s.io/controller-runtime v0.25.3 (certwatcher), go.opentelemetry.io/otel metric SDK and go.opentelemetry.io/otel/exporters/prometheus v0.70.0 with the otel version it needs, github.com/prometheus/client_golang, github.com/onsi/ginkgo/v2 v2.36.0, github.com/onsi/gomega v1.45.0. api: google.golang.org/protobuf v1.36.12, connectrpc.com/connect/v2 v2.1.0, google.golang.org/genproto/googleapis/api, buf.build/gen/go/bufbuild/protovalidate/protocolbuffers/go. controlplane/core: connectrpc.com/connect/v2 v2.1.0, connectrpc.com/vanguard v0.6.0, buf.build/go/protovalidate v1.4.1, github.com/jackc/pgx/v5 v5.13.0, github.com/pressly/goose/v3 v3.30.2, google.golang.org/genproto/googleapis/rpc (errdetails), github.com/coder/websocket (test only), ginkgo and gomega as above. cmd/konfidence: github.com/spf13/cobra (keep). Run no go mod tidy, because no code imports them yet. Verify each version on proxy.golang.org before you pin it."
    },
    {
      "id": "K-3",
      "files": [
        "proto/",
        "buf.yaml",
        "buf.lock",
        "buf.gen.yaml",
        "buf.gen.chaintest.yaml",
        "mise.toml",
        "mise.lock",
        "api/konfidence/",
        "platforms/kden-api/src/",
        "controlplane/core/internal/apidoc/",
        "controlplane/core/internal/chaintest/"
      ],
      "dependsOn": [
        "K-1",
        "K-2"
      ],
      "specs": [
        "controlplane/core/internal/access/SPEC.md",
        "docs/specs/public-api/SPEC.md",
        "controlplane/core/internal/setup/SPEC.md",
        "controlplane/core/SPEC.md",
        "docs/specs/toolchain/SPEC.md"
      ],
      "rules": "Write proto/konfidence/access/v1alpha1/access.proto with the AccessRule option of access §4 (field 51000, Permission, Open); no permission catalogue yet. Write proto/konfidence/api/v1alpha1/error_reason.proto with ApiErrorReason of public API §10 (API_ERROR_REASON_UNSPECIFIED = 0, then INVALID_REQUEST, UNAUTHENTICATED, PERMISSION_DENIED, NOT_FOUND, STALE_ETAG, REQUEST_ID_REUSED, CLIENT_TOO_OLD); unprefixed reason values carry a buf:lint:ignore ENUM_VALUE_PREFIX comment. Write proto/konfidence/setup/v1alpha1/setup_service.proto as setup §4; SETUP_CLOSED of SetupErrorReason also carries the buf:lint:ignore ENUM_VALUE_PREFIX comment. Add buf.build/bufbuild/protovalidate to buf.yaml deps, pinned in buf.lock (public API §11). Restrict buf.gen.yaml to inputs directory proto, and add protoc-gen-connect-openapi v0.30.0, pinned in mise.toml (D-590), writing one merged JSON document to controlplane/core/internal/apidoc/openapi.json; check the plugin options with its help output. controlplane/core/internal/apidoc/apidoc.go embeds it and exports func JSON() []byte. Add controlplane/core/internal/chaintest/proto as a second module of buf.yaml with konfidence/chaintest/v1alpha1/chaintest.proto: ChainTestService with Anonymous, Authenticated, and Superadmin, one per open kind, each with its own <Method>Request{string text = 1} carrying buf.validate min_len 1 and its own <Method>Response, so buf STANDARD lint passes; NoRuleService with one method Unguarded, its own request and response, and no access rule. Give every chaintest method a google.api.http annotation. buf.gen.chaintest.yaml generates Go and connect-go only, into controlplane/core/internal/chaintest/gen. Write controlplane/core/internal/chaintest/chaintest.go with the contract of the plan: Methods() returns the connect.Method values of the generated code, unwrapped. Run mise exec -- task lint to prove buf lint passes on both modules. Run mise exec -- task generate and commit nothing."
    },
    {
      "id": "K-4",
      "files": [
        "internal/runtime/component.go",
        "internal/runtime/env.go",
        "internal/runtime/config.go",
        "internal/runtime/expand.go",
        "internal/runtime/transaction.go"
      ],
      "dependsOn": [
        "K-2"
      ],
      "specs": [
        "internal/runtime/SPEC.md"
      ],
      "rules": "Build Component, DefineCore, Service, and HandlersOnly of §4 (no Define or DefineRequestPath in P1); the types CoreEnv (with Public *http.ServeMux of D-593) and Servers of §5 in env.go; MarkTransaction and InTransaction of §5; and every rule of §11: the file shape, identity and listener TLS as disabled or files (§10), ${VAR} and ${VAR:-default} expansion after parsing, $${ escape, expansion only in the sections a process uses, decode into a copy of the defaults with go.yaml.in/yaml/v4 and known fields, runtime-owned keys address, listen, and upstreams stripped from the core section, Validate() error called when implemented, every error naming the full key path or the variable. Export ValidateConfig, WriteDefaults, and LoadSection with the signatures of §11.2. ValidateConfig reports every unset variable. Expose an unexported loader that K-5 calls to get the parsed process configuration and the decoded section of each named component. §8: a process that runs the core rejects every core.upstreams entry, because P1 has no request-path component outside the process; the error names the key."
    },
    {
      "id": "K-5",
      "files": [
        "internal/runtime/run.go",
        "internal/runtime/listen.go",
        "internal/runtime/operations.go",
        "internal/runtime/tls.go",
        "internal/runtime/drain.go"
      ],
      "dependsOn": [
        "K-4"
      ],
      "specs": [
        "internal/runtime/SPEC.md"
      ],
      "rules": "Build Run of §4 for the registry checks and the names all or a list, fill CoreEnv and Servers of env.go (K-4): create the three servers with connect.NewServer in step 3, hand Public as an *http.ServeMux, and mount Servers.Public on it through connecthttp.Mount in step 6, after the constructor registered its methods (D-593); and Dial that returns an error for every name because P1 has no request-path component. Open the ports of §7 for the core: public serves CoreEnv.Public, bridge and internal serve their Connect servers. Server side of §10: TLS from files through certwatcher on every listener with a tls section, identity mTLS on the internal port when identity is set, a warning log per disabled certificate. §12: an OpenTelemetry meter provider with a Prometheus exporter, /metrics on the operations port, Meter scoped to the component, a logger with component=<name>; no OTLP. §13 start order with /livez and /readyz, polling Ready of each service. §14 failure handling. §15 drain without step 2, within 30 s, DrainDeadline. Log through slog.Default(). Run returns an error on every exit with 1 and nil after its context ends."
    },
    {
      "id": "K-6",
      "files": [
        "controlplane/core/internal/db/db.go",
        "controlplane/core/internal/db/tx.go",
        "controlplane/core/internal/db/migrate.go",
        "controlplane/core/internal/db/dbtest/dbtest.go"
      ],
      "dependsOn": [
        "K-2",
        "K-5"
      ],
      "specs": [
        "controlplane/core/internal/db/SPEC.md"
      ],
      "rules": "Build §4 without ErrStale, §5, §6, and Migrate of §10 with the goose PostgreSQL session locker. InTx marks the context with runtime.MarkTransaction and refuses a marked context. dbtest: Clone builds a template database once per process from the given migrations and clones it per call; Empty creates an empty database; both read KONFIDENCE_TEST_DATABASE_URL, fail when it is unset, and return a cleanup that drops the database. No query tracer (D-584)."
    },
    {
      "id": "K-7",
      "files": [
        "controlplane/core/internal/access/access.go",
        "controlplane/core/internal/access/authenticate.go",
        "controlplane/core/internal/validation/validation.go"
      ],
      "dependsOn": [
        "K-3"
      ],
      "specs": [
        "controlplane/core/internal/access/SPEC.md",
        "docs/specs/public-api/SPEC.md",
        "controlplane/core/SPEC.md"
      ],
      "rules": "access: read the AccessRule option of each method from its descriptor; CheckRules(methods []connect.Method) error fails for a registered method without a rule or with OPEN_UNSPECIFIED and names the procedure (D-580); an interceptor that answers permission_denied with PERMISSION_DENIED for such a method, unauthenticated with UNAUTHENTICATED for an anonymous caller of OPEN_AUTHENTICATED or OPEN_SUPERADMIN, and lets OPEN_ANONYMOUS pass. authenticate: an interceptor that resolves every caller to anonymous and ignores any cookie or Authorization header (D-579). validation: an interceptor that runs protovalidate on each request and answers invalid_argument with a google.rpc.BadRequest detail naming each field and an ErrorInfo with domain konfidence.cloud and reason INVALID_REQUEST. Every error carries ErrorInfo with a reason of ApiErrorReason (D-578). Export each as a connect.ServerInterceptor; the core composes them in the order authenticate, validate, access and wraps each method Handler itself."
    },
    {
      "id": "K-8",
      "files": [
        "controlplane/core/internal/setup/service.go"
      ],
      "dependsOn": [
        "K-3"
      ],
      "specs": [
        "controlplane/core/internal/setup/SPEC.md"
      ],
      "rules": "Implement SetupService.GetSetupState of setup §4: it answers SETUP_PHASE_REQUIRED. Export New() *Service and (s *Service) Methods() []connect.Method, unwrapped."
    },
    {
      "id": "K-9",
      "files": [
        "controlplane/core/internal/webui/webui.go",
        "controlplane/core/internal/webui/devserver.go",
        "controlplane/core/internal/webui/placeholder/index.html",
        "controlplane/core/internal/webui/dist/.gitkeep"
      ],
      "dependsOn": [],
      "specs": [
        "controlplane/core/SPEC.md"
      ],
      "rules": "Core §6. Files() fs.FS embeds dist and placeholder (use all: in the embed pattern so dist/.gitkeep alone still embeds). Handler(fsys fs.FS, devServer string) (http.Handler, error): with devServer, an httputil.ReverseProxy that keeps method, path, query, headers, and body, passes WebSocket upgrades, and answers 502 with a plain text naming the dev server URL when it cannot reach it; without it, serve dist when dist/index.html exists and placeholder otherwise, a missing file under /assets/ answers 404, any other unknown path answers index.html with 200, /assets/ files carry Cache-Control public, max-age=31536000, immutable, index.html carries no-cache. The placeholder says that the binary holds no UI and names task web:build."
    },
    {
      "id": "K-10",
      "files": [
        "controlplane/core/core.go",
        "controlplane/core/config.go",
        "controlplane/core/routes.go",
        "controlplane/core/ready.go",
        "controlplane/core/migrate.go",
        "controlplane/core/migrations/"
      ],
      "dependsOn": [
        "K-5",
        "K-6",
        "K-7",
        "K-8",
        "K-9"
      ],
      "specs": [
        "controlplane/core/SPEC.md",
        "internal/runtime/SPEC.md",
        "controlplane/core/internal/db/SPEC.md"
      ],
      "rules": "Component() and newComponent(options) with the contract of the plan, through runtime.DefineCore. Config of core §7 with yaml keys database.url, database.maxConns, ui.devServer, and Validate. New: open the pool, collect the methods of setup and every options.publicMethods entry, run access.CheckRules on them and fail the start on an error, wrap each Handler with authenticate(validate(access(handler))), and register them on CoreEnv.Servers.Public; mount Vanguard with vanguard.Mount on a mux of its own and register that mux under /api/ on CoreEnv.Public, because Vanguard claims / of the mux it gets; serve /api/openapi.json from apidoc.JSON(), answer 404 with an empty body on every route of core §4 that has no running owner and on unknown paths under /konfidence., /api/, /auth/, /.well-known/, and /mcp, and send every other path to webui.Handler, with a warning log while devServer is set. Ready of core §8: ping within 1 s and every embedded migration applied, with a log naming the missing version and konfidence schema migrate. Embed controlplane/core/migrations; add 00001_setup_create_schema.sql that creates the schema setup. MigrateSchema reads the core section through runtime.LoadSection and calls db.Migrate. Never migrate on start."
    },
    {
      "id": "K-11",
      "files": [
        "cmd/konfidence/cmd/root.go",
        "cmd/konfidence/cmd/deps/",
        "cmd/konfidence/cmd/registry.go",
        "cmd/konfidence/cmd/run.go",
        "cmd/konfidence/cmd/schema/",
        "cmd/konfidence/cmd/config/"
      ],
      "dependsOn": [
        "K-10"
      ],
      "specs": [
        "docs/specs/commands/SPEC.md",
        "internal/runtime/SPEC.md"
      ],
      "rules": "Commands §5 and §10 and the layout spec §6: define Deps in cmd/konfidence/cmd/deps and keep type Deps = deps.Deps in root.go, so main.go and the existing tests stay unchanged; registry.go lists core.Component() only (D-588); run <component>... calls runtime.Run with a signal context for SIGINT and SIGTERM; the noun schema with the verb migrate calls core.MigrateSchema; the noun config with validate calls runtime.ValidateConfig and defaults calls runtime.WriteDefaults to stdout. run, schema migrate, and config validate take --config, default /etc/konfidence/config.yaml. Each command file only reads flags and calls one function. No schema status in P1."
    }
  ]
}
```

## Open questions

1. Runtime 0.8.0 adds `CoreEnv.Public` and three config functions (D-593). Recommendation: accept it, because no other spec lets the core put REST and the UI on its public port.
   Runtime 0.8.1 also lets the unset-variable test use any named component, because P1 has no builder.
2. T-S3 needs at least one embedded migration, and P1 owns no table. Recommendation: ship `00001_setup_create_schema.sql`, which creates only the schema `setup` for P2.
3. Public API §10 names reasons without a prefix, and buf `STANDARD` requires one. Recommendation: keep the unprefixed names, and silence `ENUM_VALUE_PREFIX` per reason enum with a `buf:lint:ignore` comment.
4. Core §8 limits the readiness ping to 1 s. No decision names that number. Recommendation: keep 1 s.
5. Commands §5 lists `schema status`, and P1 needs it nowhere. Recommendation: defer it to an issue.
