# Core specification

**Version:** 0.12.0 · **Status:** draft · **Decisions:** D-179, D-195, D-234, D-288, D-468 to D-470, D-543, D-544. Also D-572 to D-592, D-596, D-598, D-600 to D-603, D-643 to D-655, D-661 to D-664, D-671, D-673, D-678. And D-765 to D-767, D-805, D-806. Also D-451, D-753, D-776, D-777, D-784, D-793, D-795, D-797 to D-799. Also D-856, D-868, D-872, D-879. Also D-959, D-964, D-989. Also D-735, D-911, D-1007, D-1016, D-1018, D-1200, D-1203, D-1205
**Implementation plan:** `docs/plans/06-projects-and-roles.md`

The core is the component that owns the public API, the database, and the job broker.
This spec fixes its configuration, the owner of each public path, the embedded UI, and its readiness.
Engineers and AI agents read it before they add a route, a configuration key, or a service to the core.
The package `konfidence.cloud/controlplane/core` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core` and its packages under `internal/`.
"A client" means a browser, `kden`, the Terraform provider, a CI system, or an MCP client on the public port.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Public route | A path prefix of the public port, together with the owner that answers it. |
| Owner | The code that answers a public route: a capability of the core, the issuer, the MCP server, or the UI. |
| Reserved route | A public route whose owner does not run in this process. It answers 404. |
| Embedded UI | The files of `platforms/web/dist` inside the binary, through the package `webui` (D-470). |
| Placeholder | The page that the core serves when the binary holds no built UI. |
| Dev server | The Vite dev server that `task dev` runs, named in `core.ui.devServer` (D-469). |
| Setup | The time before the first superadmin exists (D-573, D-574). |
| Public URL | The top-level key `publicURL`: the address under which people reach the installation (D-602). |
| Setup link | A URL `<publicURL>/setup#<token>` that opens the setup of the first superadmin (D-603). |
| Sudo mode | The time after a second factor in which protected actions pass (issuer spec §7.1). |
| Trusted proxy | A hop whose `X-Forwarded-For` entry the core believes, listed in `core.http.trustedProxies`. |

## 3. The public port routes every path to one owner

```text
client ── public port 8443 (core.listen.public)
  │
  ├── /konfidence.<area>.<version>.<Service>/<Method>    Connect, gRPC, gRPC-Web
  │      └─► chain: authenticate ─► validate ─► access ─► handler of a capability
  ├── /api/<version>/…                                    REST through Vanguard
  │      └─► the same chain and the same handler
  ├── /api/openapi.json ──────────────────────────────────► the generated OpenAPI document
  │      └─► AuthService: the same chain, then login forwards it to the issuer
  ├── /auth/… ────────────────────────────────────────────► issuer, or 404
  ├── /.well-known/… ─────────────────────────────────────► issuer or MCP server, or 404
  ├── /mcp, /mcp/… ───────────────────────────────────────► MCP server, or 404
  └── every other path ───────────────────────────────────► dev server, or the embedded UI
```

## 4. Each public route has exactly one owner

| Route | Owner | Spec of the content | Answers in 0.4.0 |
| --- | --- | --- | --- |
| `/konfidence.` followed by a service name | the capability of the service | public API spec | each registered service |
| `/api/` | Vanguard, for the same services | public API spec | each registered service |
| `/api/openapi.json` | the core | public API spec §5 | yes |
| `/konfidence.auth.v1alpha1.AuthService/` | the issuer, forwarded by `login` | issuer spec §5.2 | yes |
| `/auth/` | the issuer, forwarded | issuer spec | 404 |
| `/.well-known/oauth-authorization-server/auth` | the issuer | issuer spec | 404 |
| `/.well-known/openid-configuration/auth` | the issuer | issuer spec | 404 |
| `/.well-known/oauth-protected-resource/mcp` | the MCP server | to come | 404 |
| `/mcp` and every path below it | the MCP server | to come | 404 |
| every other path under `/.well-known/` | nobody | none | 404 |
| every other path | the UI | web spec | yes |

- Every route MUST have exactly one owner in this table (D-575). A new route changes this table first.
- A path under `/konfidence.`, `/api/`, `/auth/`, `/.well-known/`, or `/mcp` MUST NOT reach the UI.
- A procedure that no service of the core registers MUST answer HTTP 404, never a page of the UI.
- An unknown method of a registered service MUST answer `not_found` with the reason `NOT_FOUND`. Over gRPC, the HTTP status stays 200 (D-596).
- A reserved route MUST answer HTTP 404 with an empty body.
- The issuer serves `/auth/.well-known/openid-configuration` below `/auth/`. MCP clients try it last (D-576).
- The core MUST NOT serve a `registration_endpoint` of RFC 7591 on any route (D-576).

## 5. Every call of the public API passes the chain of the public API spec

- The core MUST register every public service on `CoreEnv.Servers.Public` with the interceptors of the chain.
- The chain MUST run authenticate, then validate, then access, then the handler, as public API spec §3 states.
- REST through Vanguard MUST pass the same interceptors. `vanguard.Mount` on the public server provides that.
- Authenticate MUST resolve the caller from the session cookie (access spec §4.1).
- `AuthService` MUST pass the same chain before the core forwards it (D-653).
- A cross-origin call that changes data MUST end in 403 before the chain (runtime spec §7, D-645).
- The core MUST stop at start when a public method has no access rule, or has `OPEN_UNSPECIFIED` (D-580).
- That stop MUST name the procedure and exit with 1 before the listeners open.
- Every error of the chain MUST carry an `ErrorInfo` with a reason of `konfidence.api.v1alpha1.ApiErrorReason` (D-578).

| Failure in the chain | Code | Reason |
| --- | --- | --- |
| a request breaks a `buf.validate` rule | `invalid_argument`, with a `BadRequest` detail | `INVALID_REQUEST` |
| a request cannot be decoded, or is too large | the code of the transport | `INVALID_REQUEST` |
| a method needs a caller, and the caller is anonymous | `unauthenticated` | `UNAUTHENTICATED` |
| the caller lacks the open kind or the permission of the method | `permission_denied` | `PERMISSION_DENIED` |
| the method has no access rule | `permission_denied` | `PERMISSION_DENIED` |
| a step or the handler fails without a reason of its own | `internal`, and the log holds the cause | `INTERNAL` |

## 6. The UI comes from the dev server or from the binary

- With `core.ui.devServer` set, the core MUST forward every UI path to the dev server (D-469).
- The forward MUST keep the method, the path, the query, the headers, and the body.
- The forward MUST keep the `Host` header too, so the dev server can refuse a foreign host name.
- The forward MUST pass WebSocket upgrades through, so the hot reload of Vite works.
- An unreachable dev server MUST answer 502 with a plain text that names the URL of the dev server.
- The core MUST log a warning at start while `core.ui.devServer` is set.
- Without a dev server, the core MUST serve the embedded UI.

The package `webui` holds two trees (D-582):

```text
controlplane/core/internal/webui/
├── dist/.gitkeep             committed; task web:build copies platforms/web/dist here
├── dist/…                    ignored by git
└── placeholder/index.html    committed
```

- `webui` MUST embed both trees.
- The core MUST serve `dist` when it holds an `index.html`, and the placeholder otherwise.
- The placeholder MUST say that the binary holds no UI and name `task web:build`.
- A path that names an existing file MUST answer that file.
- A path under `/assets/` that names no file MUST answer 404.
- Every other path MUST answer `index.html` with 200, so the router of the UI resolves it.
- Files under `/assets/` MUST carry `Cache-Control: public, max-age=31536000, immutable`. Vite puts a hash in their names.
- `index.html` MUST carry `Cache-Control: no-cache`, so a browser loads the UI of a new release.
- The root `task build` MUST run `web:build` before it builds the binary (D-582).

## 7. The core reads its section of the configuration file

| Key | Type | Default | Rule |
| --- | --- | --- | --- |
| `core.address` | host and port | empty | Runtime §9. Read only by processes without the core. |
| `core.listen.public` | listener | `:8443`, TLS required | Runtime §7 and §10. |
| `core.listen.bridge` | listener | `:8444`, TLS required | Runtime §7 and §10. |
| `core.listen.internal` | listener | `:8445` | Runtime §7 and §10. Opens only with `identity`, always with mTLS. Refused without `identity` (D-805, D-806). |
| `core.upstreams.<name>.address` | host and port | none | Runtime §8. Refused in single-binary mode. |
| `core.database.url` | PostgreSQL URL | none | Required. The start stops while it is empty. |
| `core.database.maxConns` | integer | `0` | `0` keeps the pgxpool default. A negative value stops the start. |
| `core.ui.devServer` | URL | empty | Empty serves the embedded UI. Otherwise `http` or `https` with a host. |
| `core.setup.logLink` | boolean | `false` | `true` logs a setup link at each start while no superadmin exists (D-603). |
| `core.sudo.length` | duration | `1h` | How long sudo mode lasts after a second factor, from `5m` to `12h` (D-451, D-793). |
| `core.http.trustedProxies` | list of CIDRs | empty | Hops whose `X-Forwarded-For` entry names the client (login spec §5.2, D-795). |
| `core.jobs.*` | durations and an integer | jobs spec §11 | The settings of the job broker. A value of zero or less stops the start (D-868). |
| `core.enrolment.codeLifetime` | duration | `24h` | How long a one-time code of an enrolment waits for its first use (landscape spec §3, D-964). |
| `core.bridge.publicAddress` | host and port | empty | The address that bridges dial, behind the gateway. Required by the core. The audience of a bridge proof (issuer spec §10.1, D-959). |
| `publicURL` | URL | empty | Top-level key of the runtime, runtime spec §11.3. Required by the core. |

- The runtime owns `address`, `listen`, and `upstreams`, and strips them before it decodes the section (runtime §11).
- `Validate` of the core MUST reject an empty `database.url`, a negative `maxConns`, and a `devServer` that is no HTTP URL.
- `Validate` MUST reject a `sudo.length` below `5m` or above `12h`. The upper end is the life of a session (D-391).
- `Validate` MUST reject an `enrolment.codeLifetime` of zero or less.
- `Validate` MUST reject an empty `bridge.publicAddress`, and one that is no host and port.
- `Validate` MUST reject an entry of `http.trustedProxies` that `netip.ParsePrefix` refuses, such as a bare address.
  The refusal MUST name the entry by its index, such as `core.http.trustedProxies[2]`.
- D-451 lets a superadmin set the sudo length. The configuration file of the installation satisfies it (D-793).
- Each refusal MUST name the full key, such as `core.database.url`.
- A listener MUST hold `tls: disabled` or a `tls` with `cert` and `key` (runtime §10).
- The single binary MUST accept certificates on every port (D-587).
- The core MUST stop at start while `publicURL` is empty, with an error that names `publicURL` (D-602).
- `core.setup.logLink` MUST stay off in every example but `konfidence.dev.yaml` (D-603).

## 8. The core is ready when its database is reachable and migrated

- The core MUST NOT migrate on start (D-195, D-583). `konfidence schema migrate` applies the migrations.
- `Ready` of the core MUST return nil only while its pool reaches PostgreSQL within 1 s.
- `Ready` MUST also require that the database holds every migration that the binary embeds.
- The core MUST log the missing migration version and `konfidence schema migrate` while it waits for them.
- A database without the migrations MUST NOT stop the process. It stays unready until the migrations arrive.

An upgrade then runs `schema migrate` first, and new replicas turn ready once it finishes.

- With `core.setup.logLink` on, the core MUST create and log one setup link once the migrations arrive (setup spec §9).

## 9. The capabilities of the core serve people and workers, and the issuer runs beside them

```text
process: konfidence run all
  core ─┬─ setup, superadmin ─┬─► account ───────────────► schema account
        ├─ member ────────────┼─► binding ─┬─────────────► schema binding
        ├─ login ─────────────┘            └─► request ──► schema request
        ├─ access: RoleService ──► binding (read)
        ├─ project ───────────────► request, schema project
        ├─ organisation ─────────────────────────────────► schema organisation
        ├─ application, repository, landscape, grant ────► one schema each
        ├─ release, slot, blob, registry ────────────────► one schema each, blob also the bucket
        ├─ keyset ───────────────────────────────────────► schema keyset
        └─ member, binding, project ──► listfilter: parse a filter, no table
    │  ▲
    │  └── IssuerService, internal port, in process ── issuer
    ├── CoreEnv.Dial("issuer"), in process ──────────► issuer: PasskeyService, CredentialService, AuthService
    └── CoreEnv.Dial("keyring"), in process ─────────► keyring: KeyringService
```

| Package under `controlplane/core/internal/` | Public service | Owns | Spec |
| --- | --- | --- | --- |
| `setup` | `SetupService` | none | [spec](internal/setup/SPEC.md) |
| `account` | none | accounts, memberships, login data, links, sessions (D-601, D-678) | [spec](internal/account/SPEC.md) |
| `organisation` | `OrganisationService`, `OrganisationSettingsService` | schema `organisation` | [spec](internal/organisation/SPEC.md) |
| `superadmin` | `SuperadminService` | none | [spec](internal/superadmin/SPEC.md) |
| `member` | `MemberService`, with members, invites, resets, and removals (D-799) | none | [spec](internal/member/SPEC.md) |
| `binding` | `BindingService` of the area `access` | schema `binding` | [spec](internal/binding/SPEC.md) |
| `access` | `RoleService` of the area `access` | none | [spec](internal/access/SPEC.md) |
| `project` | `ProjectService` | schema `project`, with the last project (D-776, D-799) | [spec](internal/project/SPEC.md) |
| `application` | `ApplicationService` | schema `application`: applications, sources, the rollout graph, values, and drafts | [spec](internal/application/SPEC.md) |
| `repository` | `RepositoryService` | schema `repository`: repositories and their credentials | [spec](internal/repository/SPEC.md) |
| `landscape` | `LandscapeService` | schema `landscape`: landscapes, landscape groups, and the enrolment rule | [spec](internal/landscape/SPEC.md) |
| `grant` | `GrantService` | schema `grant`: the grants and reports of landscapes in grant mode | [spec](internal/grant/SPEC.md) |
| `release` | `ReleaseService` | schema `release`: counters, release rows, and commit rows (D-911, D-974) | [spec](internal/release/SPEC.md) |
| `slot` | none | schema `slot`: the slots (D-911, D-981) | [spec](internal/slot/SPEC.md) |
| `blob` | `BundleStoreService` | schema `blob`: blobs, references, and lifecycle overrides. Also the objects of the bucket | [spec](internal/blob/SPEC.md) |
| `registry` | `RegistryEntryService` | schema `registry`: the registry entries of a project | [spec](internal/registry/SPEC.md) |
| `keyset` | `KeysetService`, `SigningRootService` | schema `keyset`: keysets, wrapped keys, staged envelopes, rotations, and the root report (D-1200) | [spec](internal/keyset/SPEC.md) |
| `request` | none | schema `request`, the stored request IDs (D-797) | [spec](internal/request/SPEC.md) |
| `listfilter` | none | no table. It parses filter expressions (D-798) | [spec](internal/listfilter/SPEC.md) |
| `login` | forwards `AuthService`, serves `IssuerService` | no table | [spec](internal/login/SPEC.md) |
| `broker` | `BackgroundJobService`, and `JobService` on the internal port | schema `broker` | [jobs spec](../../internal/jobs/SPEC.md) |

Workers reach these internal services on the internal port (D-1016):

| Internal service | Served by | Calls that another owner answers |
| --- | --- | --- |
| `JobService` | `broker` | none |
| `ScannerService` | `repository` | `RecordScan` starts each build through `StartBuild` of `release` |
| `BuilderService` | `release` | `PrepareUpload` and `ConfirmUpload` by `blob`. `GetPullCredentials` by `registry` |
| `SignerService` | `release` | `PrepareManifest` by `blob`. `CheckKeys` and the other keyset methods by `keyset` (keyset spec §6) |

- Each package of these tables MUST implement the services of its row, by the rules of its spec.
- A server MUST check the lease and its scope, then call the function of the owner of the data (D-1016).
- `binding`, `project`, and `keyset` MUST store request IDs only through `request` (D-797).
- A list method that takes `filter` MUST parse it only through `listfilter`. No package builds SQL from the text.
- An ID of the public API MUST be built and read only by `controlplane/core/internal/publicid` (public API spec §6).
- The component registry of `cmd/konfidence` MUST hold `core`, `issuer`, `keyring`, and `signer` (D-588, D-600, D-661).
  M2b adds `signer`, so `run all` publishes keysets (D-1200).
- `controlplane/core/internal/keyring` MUST forward `Sign`, `Hmac`, `Encrypt`, and `Decrypt` ([spec](../keyring/SPEC.md), section 7).
- It MUST call `SealForWorker` and `SealGitHubAppToken` only for the core itself.
  Keyring spec §6.5 and §6.6, internal API spec §7, D-735, D-1007, and D-1018 hold their rules.
- The core MUST dial the keyring at start, like the issuer. Without a keyring in the process, the start fails.
- The core MUST unlock the keyring before it turns ready, as section 7.1 of that spec states (D-765, D-767).
- `controlplane/core/internal/keyring` MUST own the schema `keyring` with the table `keyring.key` (D-766).
- The core MUST reach the issuer only through `CoreEnv.Dial("issuer")`. In P2 the issuer runs in the process of the core (runtime spec §8.1).
- The core MUST hand `core.sudo.length` and `core.http.trustedProxies` to `login` at construction.

## 10. Conformance is tested through the binary

- Tests MUST start `konfidence run all` or `runtime.Run` with the core, and call its public port.
- Tests MUST use a clone of the template database of `dbtest` (database spec §12).
- The chain tests MUST use the test service of D-577. The binary never registers it.

| Outcome | Test |
| --- | --- |
| a browser opens the start page of a built binary | GET `/`, expect 200 and the `index.html` of `dist` |
| a browser reloads a deep link of the UI | GET `/acme/projects`, expect 200 and `index.html` |
| a binary without a built UI still starts and says so | build without `dist`, GET `/`, expect the placeholder |
| a missing asset does not answer a page | GET `/assets/missing.js`, expect 404 |
| a browser loads the UI of a new release | GET `/`, expect `Cache-Control: no-cache` |
| a developer sees a change of the UI without a rebuild | set `devServer`, GET `/`, expect the answer of the dev server |
| the hot reload of Vite reaches the browser | open a WebSocket on `/` through the core, expect the frames of the dev server |
| a foreign web page cannot read the dev server through the core | GET `/` with a foreign `Host`, expect the dev server to receive that host |
| a stopped dev server shows the cause | set `devServer` to a closed port, expect 502 and its URL |
| an unknown procedure is not answered by the UI | call `/konfidence.nothing.v1.NoService/Get`, expect 404 |
| an unknown method of a known service is not found | call `SetupService/Nope`, expect 404 and `NOT_FOUND` |
| an unknown REST path is not answered by the UI | GET `/api/v1alpha1/nothing`, expect 404 |
| a login path is not answered by the UI before the issuer exists | GET `/auth/login`, expect 404 |
| an MCP client finds no endpoint before the MCP server exists | GET `/.well-known/oauth-protected-resource/mcp`, expect 404 |
| an anonymous client reads the setup state | call `GetSetupState` without a credential, expect `SETUP_PHASE_REQUIRED` |
| an anonymous client with a stale cookie reads the setup state | send an invalid session cookie, expect `SETUP_PHASE_REQUIRED` |
| the same read over REST and Connect | GET `/api/v1alpha1/setup` and call `GetSetupState`, expect the same data |
| a tool reads the API description | GET `/api/openapi.json`, expect a document that lists `GetSetupState` |
| a request that breaks a validation rule reaches no handler | call the test service with an invalid field, expect `invalid_argument` and no handler call |
| a malformed request names its reason | send broken JSON, expect `invalid_argument` and `INVALID_REQUEST` |
| a failing handler hides its cause from the client | call the failing method of the test service, expect `INTERNAL`, and the cause only in the log |
| an anonymous caller is refused before the handler | call the `OPEN_AUTHENTICATED` method, expect `unauthenticated` and no handler call |
| an invalid request to a protected method names the input first | call the `OPEN_AUTHENTICATED` method with an invalid field, expect `invalid_argument` |
| a method without an access rule stops the start | register one, expect exit 1 and the procedure in the log |
| a permission rule without a name stops the start | register one, expect exit 1 and the procedure in the log |
| a typo in the core section stops the start | set `core.databse.url`, expect exit 1 and the key path |
| an empty database URL stops the start | leave `core.database.url` empty, expect exit 1 and the key |
| the core waits for its migrations | start on an empty database, expect 503 on `/readyz` and the log line |
| the core turns ready after the migration | run `schema migrate`, expect 200 on `/readyz` |
| the public port serves TLS from files | start with a certificate, call over HTTPS, expect the certificate |
| a core without a public URL stops the start | leave `publicURL` empty, expect exit 1 and the key |
| a development start shows a setup link | start with `core.setup.logLink: true`, expect the `setup link` line in the log |
| a sudo length outside its range stops the start | set `core.sudo.length: 13h`, expect exit 1 and the key |
| a trusted proxy that is no CIDR stops the start | set `core.http.trustedProxies: ["10.0.0.1"]`, expect exit 1 and the key with its index |

The test of the handler call counts no calls. It reads a value that only the handler writes.

## 11. The core changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a public service | yes | Add its access rule and its HTTP annotation. The start refuses it otherwise. |
| Add a public route | yes | Add it to the table of section 4 first. |
| Give a reserved route its owner | yes | Register the owner, and change its row of section 4. |
| Add a key with a default | yes | Add the field and its default. `config defaults` shows it. |
| Add a migration | yes | Run `schema migrate` before the new replicas. Old replicas stay ready. |
| Rename a key | no | Accept both for one release with a warning, then drop the old one. |

## 12. Version 0.12.0 does not cover these cases

- The bridge port. Its services come with the bridge spec.
- The content of `/auth/`, of the OIDC metadata, and of Client ID Metadata Documents. The issuer spec adds them.
- The MCP server and its protected resource metadata (D-576).
- Network clients of the core and `CoreEnv.Dial` over the network. They follow with split mode (D-587).
- The check of `Konfidence-Client-Version` of public API spec §13.
- The deletion of a project (D-777).
- The own Sessions page of a person, the changes of the own login, and leaving an organisation (D-795). They follow in P4c.
- The SCIM mark and the rules of D-780 for members from SCIM or single sign-on (D-795).
- A sudo length per organisation. One length holds for the installation (D-451).
- Custom roles. The five built-in roles live in the code of `access`.

## Appendix A. Example: the configuration of a single binary with TLS

The binary serves TLS itself, without an ingress (D-587).

```yaml
publicURL: https://konfidence.example.com
operations: { address: ":9090" }
telemetry:
  otlp: { endpoint: "${OTEL_COLLECTOR:-}" }

core:
  listen:
    public:   { address: ":8443", tls: { cert: /tls/public.crt, key: /tls/public.key } }
    bridge:   { address: ":8444", tls: { cert: /tls/bridge.crt, key: /tls/bridge.key } }
  bridge:
    publicAddress: bridge.konfidence.example.com:443
  database:
    url: "${KONFIDENCE_DATABASE_URL}"
    maxConns: 20
```

## Appendix B. Example: the configuration of task dev

`konfidence.dev.yaml` at the repository root (D-586). Task sets each variable from the checkout, so worktrees run side by side.
The public URL names `localhost`, because a passkey refuses an IP address. The listeners stay on 127.0.0.1 (D-602).

```yaml
publicURL: "http://localhost:${KONFIDENCE_PUBLIC_PORT}"
operations: { address: "127.0.0.1:${KONFIDENCE_OPERATIONS_PORT}" }

core:
  listen:
    public:   { address: "127.0.0.1:${KONFIDENCE_PUBLIC_PORT}", tls: disabled }
    bridge:   { address: "127.0.0.1:${KONFIDENCE_BRIDGE_PORT}", tls: disabled }
  bridge:
    publicAddress: "127.0.0.1:${KONFIDENCE_BRIDGE_PORT}"
  database:
    url: "${KONFIDENCE_DATABASE_URL}"
  ui:
    devServer: "http://127.0.0.1:${KONFIDENCE_VITE_PORT}"
  setup:
    logLink: true

keyring:
  kek:
    file: "${KONFIDENCE_KEYRING_KEK_FILE}"
  file: "${KONFIDENCE_KEYRING_FILE}"
```
