# Plan 04: a superadmin logs in with a passkey and invites an organisation, and the keyring holds the keys

**Slice:** superadmin-console · **Branch:** `nirnanaaa/p3` (D-660) · **Status:** approved
**Specs:** the seventeen of the table below. **Decisions:** D-393, D-486, D-605, D-607, D-628, D-632 to D-664

Status values: draft, approved, built, merged.

## The slice ends when the exit check passes

- Outcome: the first superadmin finishes the setup and is logged in, creates an organisation, and sees the invite link. They log out, and log in again with the passkey.
- Exit check: test case T-X1, run by `task web:e2e` after the environment of "The tools of this checkout".
- The keyring has no effect that a person sees in P3. T-Y1 to T-Y13 prove it through its calls.
- `task lint test` does not run T-X1. The CI job `e2e` runs it on every pull request (D-612).

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `controlplane/keyring/SPEC.md` | 0.1.0 | all |
| `internal/runtime/runtimetest/SPEC.md` | 0.5.0 | §4 |
| `internal/runtime/SPEC.md` | 0.10.0 | §5 `CallerComponents`, §7, §10, §16 |
| `controlplane/core/internal/access/SPEC.md` | 0.4.0 | §4, §4.1, §14, §16 |
| `controlplane/core/internal/account/SPEC.md` | 0.2.0 | §3 to §10 |
| `controlplane/core/internal/setup/SPEC.md` | 0.3.0 | §3, §5, §7, §10 |
| `controlplane/core/internal/organisation/SPEC.md` | 0.1.0 | all |
| `controlplane/core/internal/superadmin/SPEC.md` | 0.1.0 | all |
| `controlplane/core/internal/login/SPEC.md` | 0.1.0 | all |
| `controlplane/core/SPEC.md` | 0.4.0 | §4, §5, §9 |
| `controlplane/issuer/SPEC.md` | 0.3.0 | §3, §5.2, §7, §8, §13, §16 |
| `docs/specs/internal-api/SPEC.md` | 0.4.0 | §5, §7b, §8 |
| `docs/specs/public-api/SPEC.md` | 0.5.0 | §4 to §7, §9, §10 |
| `docs/specs/commands/SPEC.md` | 0.8.0 | §5 `superadmin reset` |
| `platforms/web/SPEC.md` | 0.5.0 | §5b, §6, §7.1, §9, §9a, §9b, §11 |
| `controlplane/core/internal/db/SPEC.md` | 0.4.1 | §7 to §12 |
| `docs/specs/toolchain/SPEC.md` | 0.12.1 | TC-41c, TC-41d, TC-55 |

## The slice leaves these cases out

- Accepting an invite, passwords, one-time codes, recovery codes, projects, and roles. P4 covers them (D-633, D-634).
- D-630 and D-631. They concern a password login, so P4 builds them.
- `Decrypt` and the webhook secrets of the keyring, the KMS, Vault, and key rotation (D-661, D-662).
- The settings page "Second factor" of draft 1.7.
- The states of the login drafts after the e-mail step (D-650).
- Network clients of the core and `Dial` over the network. Split mode covers them (D-587).
- Web §11 rows on single sign-on, passwords, memberships, and `kden login`.
- Access §16 rows on permissions, roles, and bindings. P4 covers them.

## The operator accepted two gaps

These gaps have no GitHub issue, by decision of the operator at the spec gate (D-659).

- Nobody can correct a wrong address of the first administrator. A new link goes to the same address. The slug stays taken too, because nothing deletes an organisation.
- No fresh passkey guards a new superadmin link or reset link. Anyone at an unlocked browser of a superadmin can create one.

D-646 has an effect that operators must know: a reset does not lock out the lost device. Its passkey and its sessions keep working.

## The internal port trusts the header of a caller

With `identity: disabled`, anyone who reaches the internal port can claim to be the issuer (D-664). They can then create a session of a superadmin and get a signature.
The operator accepts this while Konfidence is in development. P5 MUST close it, and the build plan holds that item. The dev and the e2e configuration bind the port to `127.0.0.1`. Its default is `:8445` on every interface.

## The key file needs a backup

An installation that loses its key file loses its keys (D-662). In P3 nothing depends on them yet. From P4 on, every stored password stops working.
The slice builds no Helm values for the volume of the file, because P3 ships no chart.

## These test cases prove the slice

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| T-X1 | a person sets up an installation, creates an organisation, sees the invite link, logs out, and logs in again with the passkey | web §11, setup §10 | G-e2e |
| T-R1 | a foreign web page cannot act for a logged-in person | runtime §16 | G-runtime |
| T-R2 | a tool without a browser still calls the API | runtime §16 | G-runtime |
| T-R3 | a component without a certificate reaches the core | runtime §10, §16 | G-runtime |
| T-R4 | a builder with a certificate cannot pose as the issuer | runtime §10, §16 | G-runtime |
| T-P1 | the first superadmin is logged in after the setup | setup §10 | G-base |
| T-P2 | a setup that loses logs nobody in | setup §10 | G-base |
| T-L1 | a superadmin logs in and is known | login §7 | G-login |
| T-L2 | a logout ends the session on every replica | login §7, access §16 | G-login |
| T-L3 | a session ends after 12 hours | login §7 | G-login |
| T-L4 | a new login replaces the session of the browser | login §7, issuer §16 | G-login |
| T-L5 | a script of a page cannot read the cookie, and it never leaves HTTPS | login §7 | G-login |
| T-L6 | a caller that names no component creates no session | login §7, access §16, internal API §9, runtime §16 | G-login |
| T-L7 | the log of a login and a logout names no person | login §7 | G-login |
| T-L9 | a failed login tells the person so, through the public port | login §4.1, §7 | G-login |
| T-L8 | a copy of the database opens no session | account §10 | G-login |
| T-I1 | a superadmin logs in with the passkey of the setup | issuer §16 | G-issuer |
| T-I2 | a response used twice fails the second time | issuer §16 | G-issuer |
| T-I3 | a login finished after 5 minutes fails, and the person starts it again | issuer §16 | G-issuer |
| T-I4 | a passkey that no account holds fails with the message of every other failure | issuer §16 | G-issuer |
| T-I5 | a response signed for another origin fails | issuer §16 | G-issuer |
| T-I6 | a response without user verification fails | issuer §16 | G-issuer |
| T-I7 | a logout ends the session, so the old cookie opens nothing | issuer §16 | G-issuer |
| T-I8 | a second login in the same browser ends the session from before | issuer §16 | G-issuer |
| T-O1 | a superadmin creates an organisation | organisation §7 | G-org |
| T-O2 | an address that is taken is refused | organisation §7 | G-org |
| T-O3 | an address that the UI needs is refused | organisation §7 | G-org |
| T-O4 | an unusable address is refused | organisation §7 | G-org |
| T-O5 | a new link ends the earlier one | organisation §7 | G-org |
| T-O6 | an invite that ran out shows as expired | organisation §7 | G-org |
| T-O7 | nobody but a superadmin reads the organisations | organisation §7, access §16 | G-org |
| T-O8 | a superadmin pages through many organisations | organisation §7 | G-org |
| T-O9 | the log of a new organisation names no person | organisation §7 | G-org |
| T-S1 | a second superadmin joins | superadmin §8 | G-super |
| T-S2 | an address that another superadmin holds is refused | superadmin §8 | G-super |
| T-S3 | a superadmin link works once | superadmin §8 | G-super |
| T-S4 | a superadmin with a lost passkey gets a new one | superadmin §8 | G-super |
| T-S5 | the old passkey still works after a reset | superadmin §8 | G-super |
| T-S6 | a new reset link ends the earlier one | superadmin §8 | G-super |
| T-S7 | an expired link fails | superadmin §8 | G-super |
| T-S8 | a reset link creates no second superadmin | superadmin §8 | G-super |
| T-S9 | an old setup link is told apart from a dead link | superadmin §8 | G-super |
| T-S10 | nobody without a session creates a link | superadmin §8 | G-super |
| T-S11 | the only superadmin gets back in from the server | superadmin §8, commands §5 | G-super |
| T-S13 | an operator who mistypes the address learns it | superadmin §8, commands §5 | G-super |
| T-S12 | the log of both flows names no person | superadmin §8 | G-super |
| T-Y1 | the first start creates the keys, and only the owner can read the file | keyring §8 | G-keyring |
| T-Y2 | an operator finds the key file at the documented place | keyring §8 | G-keyring |
| T-Y3 | a restart keeps the keys | keyring §8 | G-keyring |
| T-Y4 | an organisation cannot pass as another one | keyring §8 | G-keyring |
| T-Y5 | a doubtful key file stops the start and stays as it is | keyring §8 | G-keyring |
| T-Y6 | two processes never share a key file | keyring §8 | G-keyring |
| T-Y7 | a key that cannot be stored signs nothing | keyring §8 | G-keyring |
| T-Y8 | a token key signs no statement | keyring §8 | G-keyring |
| T-Y9 | the log holds no key | keyring §8 | G-keyring |
| T-Y10 | the issuer gets a signature through the core | keyring §8 | G-keyring |
| T-Y11 | an unknown organisation gets no key | keyring §8 | G-keyring |
| T-Y12 | a component that signs nothing gets no signature | keyring §8 | G-keyring |
| T-Y13 | `config defaults` shows the key file setting without the folder of a person | keyring §8 | G-keyring |
| T-W1 | a person opens `/` after the setup | web §11 | G-web-entry |
| T-W2 | a person finishes the setup with a passkey | web §11 | G-web-entry |
| T-W3 | a person opens a setup link after the setup | web §11 | G-web-entry |
| T-W4 | a second superadmin opens an invite | web §11 | G-web-entry |
| T-W5 | a superadmin replaces a lost passkey | web §11 | G-web-entry |
| T-W6 | a person opens a dead reset link | web §11 | G-web-entry |
| T-W7 | a passkey login fails | web §11 | G-web-entry |
| T-W8 | login with a return path, and a path on another origin | web §11 | G-web-entry |
| T-W9 | an expired session opens the login and returns to the same path | web §11 | G-web-entry |
| T-W15 | a late answer for an old setup link leaves the form of the new link | web §9a, §11 | G-web-entry |
| T-W16 | going back after opening a setup link shows no token | web §11 | G-web-entry |
| T-W10 | a superadmin creates an organisation, and a reload drops the link | web §11 | G-web-admin |
| T-W11 | a superadmin picks an address that is taken | web §11 | G-web-admin |
| T-W12 | a superadmin asks for a new link in the list | web §11 | G-web-admin |
| T-W13 | an invite ran out | web §11 | G-web-admin |
| T-W17 | a superadmin sees every superadmin, invites one, and gets a new passkey link for another | web §9b, §11 | G-web-admin |
| T-W14 | a superadmin opens an organisation from the outside | web §11 | G-web-admin |

- T-X1 runs the whole flow of web §11 in one test. It also picks the dark theme and expects another page colour (plan 03, gate B).
- The ownership test reads `sqlc.yaml` and every `exports.sql`. It covers the queries of `organisation` without an edit (account §10).
- T-L6 calls the internal port over the network without the header `Konfidence-Component`. T-Y12 calls it with the value `builder`.
- T-R3 and T-R4 register a service of the runtime tests on `Servers.Internal` that returns `CallerComponents`.

D-632 changes these tests. The spec changed first, in its own commit, so the change is no way to get green:

| File | Test group | Change | Spec rule |
| --- | --- | --- | --- |
| `platforms/web/e2e/setup.test.ts` | G-e2e | The last step expects the empty list of organisations instead of "Konfidence is set up", and the flow goes on. | web §9a, §11 |
| `platforms/web/src/features/setup/setup.test.tsx` | G-web-entry | A finished setup lands on `/admin/organisations`. An old setup link shows the button "Log in". | web §9a |
| `platforms/web/src/App.test.tsx` | G-web-entry | `/` after the setup leads to `/login` or `/admin/organisations`. The heading "Konfidence" goes away. | web §6 |
| `controlplane/core/helpers_test.go`, `issuer_test.go`, `export_test.go` | G-base | New helpers, `AuthService` in the test issuer, and a test keyring in the registry. No existing expectation changes. | login §7, core §9 |
| `cmd/konfidence/cmd/config_test.go` | G-keyring | The output also holds `keyring` with an empty `file`. | keyring §5 |

## The tasks run in waves of their dependencies

| ID | Files | Depends on | Specs |
| --- | --- | --- | --- |
| K-1 | `proto/konfidence/auth/v1alpha1/`, `proto/konfidence/organisation/v1alpha1/`, `proto/konfidence/superadmin/v1alpha1/`, `proto/konfidence/internal/issuer/v1/issuer_service.proto`, `proto/konfidence/internal/keyring/v1/keyring_service.proto`, `buf.gen.yaml`, `api/konfidence/`, `platforms/kden-api/src/`, `controlplane/core/internal/apidoc/openapi.json`, `controlplane/core/sqlc.yaml`, `controlplane/core/migrations/00004_organisation_create_tables.sql`, `controlplane/core/migrations/00005_account_add_link_kinds.sql`, `controlplane/core/migrations/00006_account_add_sessions.sql`, `controlplane/core/internal/account/queries.sql`, `controlplane/core/internal/account/queries.sql.go`, `controlplane/core/internal/account/queries_db.go`, `controlplane/core/internal/account/queries_models.go`, `controlplane/core/internal/account/exports.sql`, `controlplane/core/internal/organisation/queries.sql`, `controlplane/core/internal/organisation/queries.sql.go`, `controlplane/core/internal/organisation/queries_db.go`, `controlplane/core/internal/organisation/queries_models.go` | none | `controlplane/issuer/SPEC.md`, `docs/specs/internal-api/SPEC.md`, `controlplane/core/internal/organisation/SPEC.md`, `controlplane/core/internal/superadmin/SPEC.md`, `controlplane/core/internal/account/SPEC.md`, `controlplane/core/internal/db/SPEC.md`, `docs/specs/public-api/SPEC.md`, `controlplane/keyring/SPEC.md` |
| K-2 | `internal/runtime/caller.go`, `internal/runtime/run.go`, `internal/runtime/listen.go`, `internal/runtime/runtimetest/runtimetest.go` | none | `internal/runtime/SPEC.md`, `internal/runtime/runtimetest/SPEC.md` |
| K-3 | `controlplane/core/internal/account/account.go`, `controlplane/core/internal/account/link.go`, `controlplane/core/internal/account/challenge.go`, `controlplane/core/internal/account/session.go` | K-1 | `controlplane/core/internal/account/SPEC.md`, `controlplane/core/internal/db/SPEC.md` |
| K-4 | `controlplane/core/internal/access/access.go`, `controlplane/core/internal/access/authenticate.go`, `controlplane/core/internal/access/internal.go`, `controlplane/core/internal/access/methods.go`, `controlplane/core/internal/publicid/publicid.go`, `controlplane/core/internal/apierror/forward.go` | K-1, K-2 | `controlplane/core/internal/access/SPEC.md`, `docs/specs/public-api/SPEC.md`, `docs/specs/internal-api/SPEC.md`, `controlplane/core/internal/login/SPEC.md` |
| K-5 | `controlplane/core/internal/login/cookie.go`, `controlplane/core/internal/login/sessions.go`, `controlplane/core/internal/login/forward.go`, `controlplane/core/internal/login/issuerservice.go`, `controlplane/core/internal/login/registration.go` | K-3, K-4 | `controlplane/core/internal/login/SPEC.md`, `docs/specs/internal-api/SPEC.md`, `controlplane/issuer/SPEC.md` |
| K-6 | `controlplane/core/internal/setup/service.go`, `controlplane/core/internal/setup/link.go` | K-5 | `controlplane/core/internal/setup/SPEC.md`, `controlplane/core/internal/login/SPEC.md` |
| K-7 | `controlplane/core/internal/organisation/service.go`, `controlplane/core/internal/organisation/slug.go`, `controlplane/core/internal/organisation/exists.go` | K-3, K-4 | `controlplane/core/internal/organisation/SPEC.md`, `docs/specs/public-api/SPEC.md` |
| K-8 | `controlplane/core/internal/superadmin/service.go`, `controlplane/core/internal/superadmin/link.go` | K-5 | `controlplane/core/internal/superadmin/SPEC.md`, `controlplane/core/internal/login/SPEC.md` |
| K-9 | `controlplane/core/core.go`, `controlplane/core/invite.go`, `controlplane/core/reset.go`, `controlplane/core/routes.go` | K-6, K-7, K-8, K-18 | `controlplane/core/SPEC.md`, `controlplane/core/internal/login/SPEC.md`, `docs/specs/commands/SPEC.md`, `controlplane/keyring/SPEC.md` |
| K-10 | `controlplane/issuer/issuer.go`, `controlplane/issuer/internal/passkey/passkey.go`, `controlplane/issuer/internal/auth/auth.go` | K-1 | `controlplane/issuer/SPEC.md`, `docs/specs/internal-api/SPEC.md` |
| K-11 | `cmd/konfidence/cmd/superadmin/superadmin.go`, `cmd/konfidence/cmd/superadmin/reset.go` | K-9 | `docs/specs/commands/SPEC.md` |
| K-17 | `controlplane/keyring/keyring.go`, `controlplane/keyring/internal/keyfile/`, `controlplane/keyring/internal/signing/`, `controlplane/keyring/go.mod`, `controlplane/keyring/go.sum` | K-1 | `controlplane/keyring/SPEC.md`, `docs/specs/public-api/SPEC.md` |
| K-18 | `controlplane/core/internal/keyring/keyring.go` | K-4, K-7 | `controlplane/keyring/SPEC.md`, `docs/specs/internal-api/SPEC.md` |
| K-19 | `cmd/konfidence/cmd/registry.go`, `cmd/konfidence/go.mod`, `cmd/konfidence/go.sum`, `konfidence.dev.yaml`, `platforms/web/e2e/konfidence.e2e.yaml`, `Taskfile.yml` | K-9, K-17 | `controlplane/core/SPEC.md`, `controlplane/keyring/SPEC.md`, `docs/specs/toolchain/SPEC.md` |
| K-12 | `platforms/web/src/ui/Navigation.tsx`, `platforms/web/src/ui/AppShell.tsx`, `platforms/web/src/ui/Page.tsx`, `platforms/web/src/ui/LinkCard.tsx`, `platforms/web/src/ui/Table.tsx`, `platforms/web/src/ui/EmptyState.tsx`, `platforms/web/src/ui/Button.tsx`, `platforms/web/src/ui/TextField.tsx`, `platforms/web/src/ui/passkey.ts` | none | `platforms/web/SPEC.md` |
| K-13 | `platforms/web/src/features/setup/setup.tsx`, `platforms/web/src/features/setup/superadmin.tsx`, `platforms/web/src/features/setup/reset.tsx`, `platforms/web/src/features/setup/passkey.ts` | K-1, K-12 | `platforms/web/SPEC.md`, `controlplane/core/internal/setup/SPEC.md`, `controlplane/core/internal/superadmin/SPEC.md` |
| K-14 | `platforms/web/src/features/login/login.tsx`, `platforms/web/src/features/start/start.tsx`, `platforms/web/src/features/session/session.tsx` | K-1, K-12 | `platforms/web/SPEC.md`, `controlplane/issuer/SPEC.md` |
| K-15 | `platforms/web/src/features/organisations/organisations.tsx`, `platforms/web/src/features/organisations/create.tsx`, `platforms/web/src/features/organisations/organisation.tsx`, `platforms/web/src/features/organisations/newLink.ts`, `platforms/web/src/features/superadmins/superadmins.tsx` | K-1, K-12 | `platforms/web/SPEC.md`, `controlplane/core/internal/organisation/SPEC.md`, `controlplane/core/internal/superadmin/SPEC.md` |
| K-16 | `platforms/web/src/App.tsx`, `platforms/web/src/routes/`, `platforms/web/src/routeTree.gen.ts`, `platforms/web/src/locales/` | K-13, K-14, K-15 | `platforms/web/SPEC.md` |

The waves run in this order:

1. K-1, K-2, K-12
2. K-3, K-4, K-10, K-17, K-13, K-14, K-15
3. K-5, K-7, K-16
4. K-6, K-8, K-18
5. K-9
6. K-11, K-19

10 test groups plus the largest wave of 7 make 17 agents, below the 20 of D-565.
No two tasks share a file or a folder, and no two groups do. A script checked both.

### The tools of this checkout

Through `mise exec`, `task generate` picks global plugins in this shell and rewrites six files wrongly. A run on 2026-12-17 showed it.
Every agent therefore runs `. /private/tmp/claude-501/s/980303865980/scratchpad/env.sh` first and calls `task` without `mise exec`.
Step 4 runs a copy of `workflow.js` from the scratchpad. The copy differs only in these two commands.
The file only puts the versions of `mise.toml` first on the `PATH`, and sets `KONFIDENCE_TEST_DATABASE_URL`.

### Facts the plan relies on

| Fact | Source |
| --- | --- |
| `connectinprocess` hands the context of the call to the server, so a context value names the caller | connect v2.1.0, `connectinprocess/stream.go:91` and `:210` |
| A request without `Origin` and `Sec-Fetch-Site` passes `http.CrossOriginProtection` | `go doc net/http.CrossOriginProtection` |
| go-webauthn refuses a login whose backup-eligible flag differs from the stored one, so `FindPasskey` returns it | v0.18.2, `webauthn/login.go`, `validateLogin` |
| go-webauthn needs a user handle in a discoverable login, so a virtual authenticator needs `UserHandle` | v0.18.2, `ValidatePasskeyLogin`; virtualwebauthn v1.0.5, `assertion.go:105` |
| `crypto/mldsa` offers ML-DSA-65 with a 32-byte seed | `go doc crypto/mldsa`, Go 1.27.5 |
| Air removes only `tmp/air-controlplane` at its end, so `tmp/keyring.json` survives | `.air.controlplane.toml`, `tmp_dir` and `clean_on_exit` |
| Kubernetes adds group access to the files of a volume with `fsGroup` | inference from the API documentation of `PodSecurityContext`, not run |
| PostgreSQL refuses to use a new enum value in the transaction that adds it | inference from the PostgreSQL documentation of `ALTER TYPE`. K-1 proves it through `task test`. |

No task adds a dependency.

### The database

- `00004` creates the schema `organisation` with its table (organisation §4).
- `00005` holds only three `ALTER TYPE account.link_kind ADD VALUE` statements. Its `Down` does nothing, because PostgreSQL cannot drop a value.
- `00006` adds the three columns and the check to `account.link`, and creates `account.login_challenge` and `account.session` (account §4).
- `sqlc.yaml` gets a second entry for `organisation`, with the same options as `account`.
- `account/queries.sql` holds one query per statement that the functions of account §6 need. `CreateLink` takes the lifetime, the account, the organisation, and the address.
- `organisation/queries.sql` joins `account.link` through the exported columns. One organisation has one invite with `ended_at IS NULL`.
- A page reads `WHERE id > @after ORDER BY id LIMIT @n`. The page token is the public ID of the last row.

### Contracts between the tests and the code

```go
// konfidence.cloud/internal/runtime (K-2)
func CallerComponents(ctx context.Context) []string
func CallAs(name string) connect.ClientInterceptor

// Generated (K-1)
// api/konfidence/auth/v1alpha1                  authv1alpha1, authv1alpha1connect
// api/konfidence/organisation/v1alpha1          organisationv1alpha1, organisationv1alpha1connect
// api/konfidence/superadmin/v1alpha1            superadminv1alpha1, superadminv1alpha1connect
// api/konfidence/internalapi/issuer/v1          issuerv1, issuerv1connect, now with IssuerService

// api/konfidence/internalapi/keyring/v1         keyringv1, keyringv1connect

// internal/apierror (K-4)
func Forward(err error) error

// internal/publicid (K-4)
type Kind string
const ( Account Kind = "acc"; Organisation Kind = "org" )
func Format(k Kind, id uuid.UUID) string
func Parse(k Kind, s string) (uuid.UUID, error)

// internal/access (K-4). Caller and Sessions as access §4.1.
func Methods(register func(*connect.Server)) []connect.Method   // moved from setup.Methods
func Authenticate(cookieName string, s Sessions) connect.ServerInterceptor
func Internal(next connect.ServerFunc) connect.ServerFunc       // the compiled table
func CheckInternal(methods []connect.Method) error              // access §14: fails for a service of which the table names no method

// internal/login (K-5). Cookie functions, Sessions, and registration as login §5.
func NewForwarder(c authv1alpha1connect.AuthServiceClient) *Forwarder                     // AuthServiceHandler
func NewIssuerService(pool *db.Pool, publicURL *url.URL, log *slog.Logger) *IssuerService // IssuerServiceHandler

// konfidence.cloud/controlplane/keyring (K-17)
type Config struct { File string `yaml:"file"` }
func Component() runtime.Component
func New(ctx context.Context, env runtime.RequestPathEnv, cfg Config) (runtime.Service, error) // opens and locks the file

// internal/keyring of the core (K-18)
func NewForwarder(r db.Reader, c keyringv1connect.KeyringServiceClient) *Forwarder // KeyringServiceHandler

// Capabilities (K-6 to K-8, K-7 also Exists)
func organisation.Exists(ctx context.Context, q db.Reader, id uuid.UUID) (bool, error)
func setup.New(pool *db.Pool, passkeys issuerv1connect.PasskeyServiceClient, publicURL *url.URL) *Service
func organisation.NewService(pool *db.Pool, publicURL *url.URL, log *slog.Logger) *Service
func superadmin.New(pool *db.Pool, passkeys issuerv1connect.PasskeyServiceClient, publicURL *url.URL, log *slog.Logger) *Service

// konfidence.cloud/controlplane/core (K-9)
var ErrNoSuperadmin = errors.New("no superadmin has this address")
func ResetSuperadmin(ctx context.Context, configPath, email string) (link string, expiresAt time.Time, err error)
func resetSuperadmin(ctx context.Context, configPath, email string, tracer pgx.QueryTracer) (link string, expiresAt time.Time, err error)
```

- Each IssuerService method passes `apierror.HideCauses`, then `access.Internal`, then its handler.
- A handler sets a cookie through `connect.CallInfoForServerContext(ctx)` and its `ResponseHeader`.

G-base gives these helpers to G-login, G-org, G-super, and G-keyring. Every other helper of a group carries the prefix of its group.

```go
type savedPasskey struct {
	rp            virtualwebauthn.RelyingParty
	authenticator virtualwebauthn.Authenticator // Options.UserHandle is set
	credential    virtualwebauthn.Credential
}

// browser is one browser profile on the public URL, with a cookie jar.
func (p *process) newBrowser() *browser
func (b *browser) auth() authv1alpha1connect.AuthServiceClient
func (b *browser) organisations() organisationv1alpha1connect.OrganisationServiceClient
func (b *browser) superadmins() superadminv1alpha1connect.SuperadminServiceClient
func (b *browser) setUp() *savedPasskey                                              // a whole setup, logged in afterwards
func (b *browser) createPasskey(creationOptionsJSON string) (k *savedPasskey, responseJSON string)
func (b *browser) login(k *savedPasskey) error                                       // BeginPasskey and FinishPasskey
func (b *browser) finishRequest(k *savedPasskey) (*authv1alpha1.FinishPasskeyRequest, error) // BeginPasskey, then a signed response
func (b *browser) cookie() *http.Cookie                                              // the session cookie, or nil
func (b *browser) setCookie(c *http.Cookie)
func outcome(err error) string                                                       // exists: "success" or "<code> <REASON>"
// export_test.go
func ResetSuperadminTraced(ctx context.Context, configPath, email string) (link string, expiresAt time.Time, err error)
```

- The registry of the core tests is the core, the test issuer, and the test keyring of `keyring_fake_test.go`.

```go
// asIssuer calls the core as the test issuer does, through its Env.Core.
func (p *process) asIssuer() *connect.Client
// signedFor returns the organisation IDs of every Sign that reached the test keyring.
func (p *process) signedFor() []string
```

- The test keyring signs with a fixed key in memory, and answers as keyring §6 states.
- T-Y1 to T-Y9 run `keyring.New` with `runtimetest.Core.RequestPathEnv("keyring")`, and call through `Dial("keyring")`.
- A restart in a test stops the service. It then starts a new one with the same file, on a new fake core.
- The stop function of `Core.Start` waits for `Run`, so the lock is free afterwards.
- T-Y11 uses a well-formed ID that no organisation has.
- T-Y5 and T-Y6 expect the error from `keyring.New`.
- The jar stores cookies for the address that the test dials. T-L5 reads the raw header instead.
- The test issuer answers `unauthenticated` with the reason `LOGIN_FAILED` for a passkey that the core does not know. T-L9 logs in with a passkey that no setup stored.
- T-W9 lets a mutation answer `unauthenticated`, such as `CreateOrganisation`.
- G-issuer registers a fake `IssuerService` on `runtimetest.Core.Server()`. It keeps challenges, passkeys, and sessions in memory.

### The routes

| Route file | Path | Renders |
| --- | --- | --- |
| `index.tsx` | `/` | `features/start` |
| `setup.tsx`, `reset.tsx` | `/setup`, `/reset` | `features/setup` |
| `invite.tsx` | `/invite` | an `EntryLayout` without content |
| `login.tsx` | `/login` with the search parameter `return` | `features/login` |
| `admin.tsx` | layout of `/admin` | the session guard of `features/session` around the outlet |
| `admin.organisations.index.tsx`, `.new.tsx`, `.$slug.tsx` | `/admin/organisations…` | `features/organisations` |
| `admin.settings.index.tsx` | `/admin/settings` | a redirect to `/admin/settings/superadmins` |
| `admin.settings.superadmins.tsx` | `/admin/settings/superadmins` | `features/superadmins` |

- The guard calls `GetSession`. `unauthenticated` opens `/login?return=<path>`.
- An `unauthenticated` answer of any later call does the same. The guard subscribes to the query cache and the mutation cache through `useQueryClient()`. A failed mutation reports only to the mutation cache.
- The guard gives the person, the navigation, and the logout to `ui/Page` through a context of `ui/`.
- The logout calls `Logout`, clears the query cache, and opens `/login`.

### The shared components

| Component | Props |
| --- | --- |
| `Page` | `title`, `breadcrumbs`, `action?`, `section: "installation" \| "settings"`, `children`. Renders `AppShell` from the context. |
| `Navigation` | as today, and `installation?: NavEntry[]`, or a settings navigation with `back`, `title`, and groups |
| `LinkCard` | `title`, `expires`, `url`. Copies through `navigator.clipboard.writeText`. The button then reads "Copied" for 2 s. |
| `Table` | columns, rows, and an action per row. Below 1024 px, each row becomes a block of lines. |
| `EmptyState` | `title`, `text`, `action` |
| `Button` | a third variant `plain`, without a background and a border |
| `TextField` | `hint?: ReactNode` below the input |
| `passkey.ts` | `passkeysSupported()`, `createPasskey(optionsJson)`, and `getPasskey(optionsJson): Promise<{ credentialId: Uint8Array; responseJson: string }>` |

`newLink.ts` hands a new link from the form or the list to the page of the organisation. It holds the link in a variable of the module.
The page takes the link out once. Nothing writes it to the router state, because a browser keeps that across a reload.

### UI hooks of the tests

| Page or state | Role and accessible name |
| --- | --- |
| Organisations, empty | h1 `Organisations`; heading `Create the first organisation`; text `An organisation holds its own projects, landscapes, and people.`; link or button `Create organisation` |
| Organisations, list | h1 `Organisations`; a table with the columns `Name`, `Administrators`, `Status`; `Invite open until 24 December`; `Invite expired`; button `New link` |
| New organisation | h1 `New organisation`; textbox `Name`; textbox `Address`; text `You cannot change the address later.`; heading `First administrator`; text `Runs the organisation and invites everyone else. You cannot open it yourself.`; textbox `E-mail address`; button `Create organisation`; link `Cancel` |
| Address taken | the textbox `Address` is invalid with `This address is not available.` |
| One organisation | h1 is its name; terms `Address`, `Administrators`, `Created`; values `<host>/<slug>`, `<e-mail>, invited` or `<e-mail>, invite expired`, and `17 December 2026` |
| Link card | heading `Send this link to <e-mail>`; text `It works once and expires on 24 December 2026.`; the link as text; button `Copy link`; alert `You see this link only now. You can always create a new one.` |
| Superadmins | h1 `Superadmins`; columns `Name`, `E-mail address`, `Status`; `You`, `Active`; buttons `Invite superadmin` and `New passkey link`; link `Organisations` back |
| Card of a superadmin link | heading `Send this link to the new superadmin` |
| Navigation | group `Installation` with `Organisations`; entry `Settings` |
| Login | h1 `Log in`; textbox `E-mail address`; buttons `Continue` and `Use a passkey`; alert `Login failed. Try again.` |
| Login without passkeys | alert `This browser cannot use a passkey. Open this page in a current browser.` |
| Set up | h1 `Konfidence is set up`; button or link `Log in` |
| Form of a further superadmin | h1 `Set up Konfidence`; subtitle `Create your superadmin account with a passkey.`; the fields of the setup form; `A superadmin with this address exists.` at the address |
| Reset | h1 `Create a new passkey`; text `For the superadmin <e-mail>.`; button `Create passkey`; alert `The passkey was not created. Try again.` |
| Dead link | h1 `This link does not work`; text `The link is wrong, used, or expired. Ask another superadmin for a new one, or run konfidence superadmin reset on the server.` |

- Dates use `Intl.DateTimeFormat("en-GB")` in the time zone of the browser.
- The tests stub `PublicKeyCredential.parseRequestOptionsFromJSON`, `navigator.credentials.get`, and the two calls of the registration.
- A credential of `navigator.credentials.get` has `rawId` as an `ArrayBuffer`, and `toJSON()`.

### Measurements from Figma

Plan 03 fixes the shell, the fields, and the buttons. This table adds the new parts. A padding reads vertical, then horizontal.

| Part | Look |
| --- | --- |
| Page title | `heading-h1`, 12 below the breadcrumbs |
| Title row | height 36, title at the left, action at the right. Below 1024 px, the action sits under the title at full width. |
| Card, every one | `surface-default`, 1 px `border-subtle`, radius lg |
| Empty state | height 275, centred, text up to 440 wide, 8 title to text, 20 text to button |
| Form | up to 480 wide, 12 below the title, 16 between fields, 32 between groups, buttons 12 apart |
| Address hint | `mono-meta` in `text-secondary`, 4 below the field. The warning follows 4 below, in `meta-regular`. |
| Link card | up to 720 wide, padding 24, gap 20 |
| Link value | height 39, padding 11, radius sm, `surface-sunken`, `mono-meta`. The button stands 12 to its right, or 12 below it under 1024 px. |
| Details | up to 720 wide, rows of 50 with 1 px `border-subtle` between them, padding 14/24, the term 160 wide in `text-secondary`, the value 16 to its right |
| Table head | height 37, padding 10/20, `surface-subtle`, `label-eyebrow` in `text-secondary`, upper case |
| Table row | height 64, padding 0/20, columns 360, 360, the rest, and 140 to 160 for the action, 16 apart |
| Table cells | name `body-strong`, second column `text-secondary`, status `text-primary` |
| Table below 1024 px | one block per row, padding 16, lines 4 apart, the action last |
| Settings navigation | back link with an arrow, height 34; title `Settings` in `heading-h3`, height 35; then the group and its entries |

A token that `theme.css` lacks is a question, never a raw value.

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "superadmin-console",
  "checkout": "/Users/fkasper/orca/workspaces/konfidence-v2/p3",
  "plan": "/Users/fkasper/orca/workspaces/konfidence-v2/p3/docs/plans/04-superadmin-console.md",
  "scope": "core",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-runtime",
      "cases": [
        "T-R1",
        "T-R2",
        "T-R3",
        "T-R4"
      ],
      "files": [
        "internal/runtime/crossorigin_test.go",
        "internal/runtime/caller_test.go"
      ],
      "specs": [
        "internal/runtime/SPEC.md"
      ]
    },
    {
      "id": "G-issuer",
      "cases": [
        "T-I1",
        "T-I2",
        "T-I3",
        "T-I4",
        "T-I5",
        "T-I6",
        "T-I7",
        "T-I8"
      ],
      "files": [
        "controlplane/issuer/login_test.go"
      ],
      "specs": [
        "controlplane/issuer/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ]
    },
    {
      "id": "G-base",
      "cases": [
        "T-P1",
        "T-P2"
      ],
      "files": [
        "controlplane/core/helpers_test.go",
        "controlplane/core/issuer_test.go",
        "controlplane/core/export_test.go",
        "controlplane/core/setup_test.go",
        "controlplane/core/keyring_fake_test.go"
      ],
      "specs": [
        "controlplane/core/internal/setup/SPEC.md",
        "controlplane/core/internal/login/SPEC.md",
        "controlplane/issuer/SPEC.md",
        "controlplane/core/SPEC.md",
        "controlplane/keyring/SPEC.md"
      ]
    },
    {
      "id": "G-login",
      "cases": [
        "T-L1",
        "T-L2",
        "T-L3",
        "T-L4",
        "T-L5",
        "T-L6",
        "T-L7",
        "T-L9",
        "T-L8"
      ],
      "files": [
        "controlplane/core/login_test.go"
      ],
      "specs": [
        "controlplane/core/internal/login/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ]
    },
    {
      "id": "G-org",
      "cases": [
        "T-O1",
        "T-O2",
        "T-O3",
        "T-O4",
        "T-O5",
        "T-O6",
        "T-O7",
        "T-O8",
        "T-O9"
      ],
      "files": [
        "controlplane/core/organisation_test.go"
      ],
      "specs": [
        "controlplane/core/internal/organisation/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ]
    },
    {
      "id": "G-super",
      "cases": [
        "T-S1",
        "T-S2",
        "T-S3",
        "T-S4",
        "T-S5",
        "T-S6",
        "T-S7",
        "T-S8",
        "T-S9",
        "T-S10",
        "T-S11",
        "T-S13",
        "T-S12"
      ],
      "files": [
        "controlplane/core/superadmin_test.go"
      ],
      "specs": [
        "controlplane/core/internal/superadmin/SPEC.md",
        "docs/specs/commands/SPEC.md"
      ]
    },
    {
      "id": "G-keyring",
      "cases": [
        "T-Y1",
        "T-Y2",
        "T-Y3",
        "T-Y4",
        "T-Y5",
        "T-Y6",
        "T-Y7",
        "T-Y8",
        "T-Y9",
        "T-Y10",
        "T-Y11",
        "T-Y12",
        "T-Y13"
      ],
      "files": [
        "controlplane/keyring/keyring_suite_test.go",
        "controlplane/keyring/keyring_test.go",
        "controlplane/core/keyring_test.go",
        "cmd/konfidence/cmd/config_test.go"
      ],
      "specs": [
        "controlplane/keyring/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "internal/runtime/runtimetest/SPEC.md",
        "docs/specs/public-api/SPEC.md",
        "controlplane/core/internal/access/SPEC.md"
      ]
    },
    {
      "id": "G-web-entry",
      "cases": [
        "T-W1",
        "T-W2",
        "T-W3",
        "T-W4",
        "T-W5",
        "T-W6",
        "T-W7",
        "T-W8",
        "T-W9",
        "T-W15",
        "T-W16"
      ],
      "files": [
        "platforms/web/src/App.test.tsx",
        "platforms/web/src/features/setup/setup.test.tsx",
        "platforms/web/src/features/setup/reset.test.tsx",
        "platforms/web/src/features/login/login.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/superadmin/SPEC.md",
        "controlplane/issuer/SPEC.md"
      ]
    },
    {
      "id": "G-web-admin",
      "cases": [
        "T-W10",
        "T-W11",
        "T-W12",
        "T-W13",
        "T-W17",
        "T-W14"
      ],
      "files": [
        "platforms/web/src/features/organisations/organisations.test.tsx",
        "platforms/web/src/features/superadmins/superadmins.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/superadmin/SPEC.md"
      ]
    },
    {
      "id": "G-e2e",
      "cases": [
        "T-X1"
      ],
      "files": [
        "platforms/web/e2e/setup.test.ts"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/setup/SPEC.md"
      ]
    }
  ],
  "tasks": [
    {
      "id": "K-1",
      "files": [
        "proto/konfidence/auth/v1alpha1/",
        "proto/konfidence/organisation/v1alpha1/",
        "proto/konfidence/superadmin/v1alpha1/",
        "proto/konfidence/internal/issuer/v1/issuer_service.proto",
        "proto/konfidence/internal/keyring/v1/keyring_service.proto",
        "buf.gen.yaml",
        "api/konfidence/",
        "platforms/kden-api/src/",
        "controlplane/core/internal/apidoc/openapi.json",
        "controlplane/core/sqlc.yaml",
        "controlplane/core/migrations/00004_organisation_create_tables.sql",
        "controlplane/core/migrations/00005_account_add_link_kinds.sql",
        "controlplane/core/migrations/00006_account_add_sessions.sql",
        "controlplane/core/internal/account/queries.sql",
        "controlplane/core/internal/account/queries.sql.go",
        "controlplane/core/internal/account/queries_db.go",
        "controlplane/core/internal/account/queries_models.go",
        "controlplane/core/internal/account/exports.sql",
        "controlplane/core/internal/organisation/queries.sql",
        "controlplane/core/internal/organisation/queries.sql.go",
        "controlplane/core/internal/organisation/queries_db.go",
        "controlplane/core/internal/organisation/queries_models.go"
      ],
      "dependsOn": [],
      "specs": [
        "controlplane/issuer/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/superadmin/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/db/SPEC.md",
        "docs/specs/public-api/SPEC.md",
        "controlplane/keyring/SPEC.md"
      ],
      "rules": "Protobuf of issuer §5.2, internal API §7b, keyring §6, organisation §6, and superadmin §4, with the access rules, HTTP paths (BeginPasskey and FinishPasskey are OPEN_ANONYMOUS), and buf.validate rules of these specs. Migrations, queries, and exports as the plan section \"The database\". buf.gen.yaml treats konfidence.internal.keyring.v1 like konfidence.internal.issuer.v1: a go_package override, and both exclude_types. Run `task generate`. Change no other generated file by hand."
    },
    {
      "id": "K-2",
      "files": [
        "internal/runtime/caller.go",
        "internal/runtime/run.go",
        "internal/runtime/listen.go",
        "internal/runtime/runtimetest/runtimetest.go"
      ],
      "dependsOn": [],
      "specs": [
        "internal/runtime/SPEC.md",
        "internal/runtime/runtimetest/SPEC.md"
      ],
      "rules": "Runtime §5 CallerComponents and §10: CallAs puts the component name into the context, which connectinprocess hands to the server. The runtime and runtimetest use CallAs on every Env.Core. A handler around the internal port puts the names of a network caller into the context: from the URI SANs of the peer certificate, or from the header with identity: disabled. Runtime §7: wrap the handler of the public port, and only that one, in http.CrossOriginProtection with the origin of publicURL as trusted origin."
    },
    {
      "id": "K-3",
      "files": [
        "controlplane/core/internal/account/account.go",
        "controlplane/core/internal/account/link.go",
        "controlplane/core/internal/account/challenge.go",
        "controlplane/core/internal/account/session.go"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/db/SPEC.md"
      ],
      "rules": "Account §5 to §9: every function of §6 that does not exist yet, and the changed ones. Map the unique violation of the address to ErrEmailTaken by its constraint name."
    },
    {
      "id": "K-4",
      "files": [
        "controlplane/core/internal/access/access.go",
        "controlplane/core/internal/access/authenticate.go",
        "controlplane/core/internal/access/internal.go",
        "controlplane/core/internal/access/methods.go",
        "controlplane/core/internal/publicid/publicid.go",
        "controlplane/core/internal/apierror/forward.go"
      ],
      "dependsOn": [
        "K-1",
        "K-2"
      ],
      "specs": [
        "controlplane/core/internal/access/SPEC.md",
        "docs/specs/public-api/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/core/internal/login/SPEC.md"
      ],
      "rules": "Access §4, §4.1, §14, and the contracts of the plan. The table holds both services of access §14. apierror.Forward: login §4.1. publicid: public API §6."
    },
    {
      "id": "K-5",
      "files": [
        "controlplane/core/internal/login/cookie.go",
        "controlplane/core/internal/login/sessions.go",
        "controlplane/core/internal/login/forward.go",
        "controlplane/core/internal/login/issuerservice.go",
        "controlplane/core/internal/login/registration.go"
      ],
      "dependsOn": [
        "K-3",
        "K-4"
      ],
      "specs": [
        "controlplane/core/internal/login/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/issuer/SPEC.md"
      ],
      "rules": "Login §3 to §6 and internal API §7b and §8. Pass every error of the issuer through apierror.Forward. Every forwarded call carries a deadline of 5 s."
    },
    {
      "id": "K-6",
      "files": [
        "controlplane/core/internal/setup/service.go",
        "controlplane/core/internal/setup/link.go"
      ],
      "dependsOn": [
        "K-5"
      ],
      "specs": [
        "controlplane/core/internal/setup/SPEC.md",
        "controlplane/core/internal/login/SPEC.md"
      ],
      "rules": "Setup §3, §5 steps 10 and 11. Use login.BeginRegistration and login.FinishRegistration, and drop the private copies. Drop setup.Methods, because access.Methods replaces it."
    },
    {
      "id": "K-7",
      "files": [
        "controlplane/core/internal/organisation/service.go",
        "controlplane/core/internal/organisation/slug.go",
        "controlplane/core/internal/organisation/exists.go"
      ],
      "dependsOn": [
        "K-3",
        "K-4"
      ],
      "specs": [
        "controlplane/core/internal/organisation/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "Organisation §3 to §6. exists.go holds Exists of §3."
    },
    {
      "id": "K-8",
      "files": [
        "controlplane/core/internal/superadmin/service.go",
        "controlplane/core/internal/superadmin/link.go"
      ],
      "dependsOn": [
        "K-5"
      ],
      "specs": [
        "controlplane/core/internal/superadmin/SPEC.md",
        "controlplane/core/internal/login/SPEC.md"
      ],
      "rules": "Superadmin §3 to §7."
    },
    {
      "id": "K-9",
      "files": [
        "controlplane/core/core.go",
        "controlplane/core/invite.go",
        "controlplane/core/reset.go",
        "controlplane/core/routes.go"
      ],
      "dependsOn": [
        "K-6",
        "K-7",
        "K-8",
        "K-18"
      ],
      "specs": [
        "controlplane/core/SPEC.md",
        "controlplane/core/internal/login/SPEC.md",
        "docs/specs/commands/SPEC.md",
        "controlplane/keyring/SPEC.md"
      ],
      "rules": "Core §4, §5, §9. Register every service through access.Methods: check all rules before the database opens, then wrap each public method in the chain, and each method of IssuerService and KeyringService in apierror.HideCauses and access.Internal on Servers.Internal. reset.go holds ResetSuperadmin and resetSuperadmin. Dial the keyring at start like the issuer. Share the loading of the configuration with invite.go."
    },
    {
      "id": "K-10",
      "files": [
        "controlplane/issuer/issuer.go",
        "controlplane/issuer/internal/passkey/passkey.go",
        "controlplane/issuer/internal/auth/auth.go"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/issuer/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ],
      "rules": "Issuer §3, §5.2, §7. AuthService on RequestPathEnv.Internal, IssuerService through Env.Core. Judge the expiry of a ceremony by the clock of newService, as the registration does."
    },
    {
      "id": "K-11",
      "files": [
        "cmd/konfidence/cmd/superadmin/superadmin.go",
        "cmd/konfidence/cmd/superadmin/reset.go"
      ],
      "dependsOn": [
        "K-9"
      ],
      "specs": [
        "docs/specs/commands/SPEC.md"
      ],
      "rules": "Commands §5 and §10: superadmin reset <email>, beside invite. The noun gets the short text \"Manage the superadmins of the control plane\"."
    },
    {
      "id": "K-17",
      "files": [
        "controlplane/keyring/keyring.go",
        "controlplane/keyring/internal/keyfile/",
        "controlplane/keyring/internal/signing/",
        "controlplane/keyring/go.mod",
        "controlplane/keyring/go.sum"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/keyring/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "Keyring §3 to §6. keyfile owns the file, the lock, and the keys. signing holds the handlers and the key purposes. The keyring has its own encoder for the ID form of public API spec §6, because publicid belongs to the core. Use crypto/mldsa of the standard library. go.mod takes the versions of controlplane/issuer/go.mod and nothing new. New opens and locks the file, and Run releases the lock at its end. New releases it when it fails."
    },
    {
      "id": "K-18",
      "files": [
        "controlplane/core/internal/keyring/keyring.go"
      ],
      "dependsOn": [
        "K-4",
        "K-7"
      ],
      "specs": [
        "controlplane/keyring/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ],
      "rules": "Keyring §7. The forwarder answers PublicKeys with permission_denied, although the table already refuses it."
    },
    {
      "id": "K-19",
      "files": [
        "cmd/konfidence/cmd/registry.go",
        "cmd/konfidence/go.mod",
        "cmd/konfidence/go.sum",
        "konfidence.dev.yaml",
        "platforms/web/e2e/konfidence.e2e.yaml",
        "Taskfile.yml"
      ],
      "dependsOn": [
        "K-9",
        "K-17"
      ],
      "specs": [
        "controlplane/core/SPEC.md",
        "controlplane/keyring/SPEC.md",
        "docs/specs/toolchain/SPEC.md"
      ],
      "rules": "Core §9: the registry holds core, issuer, and keyring. TC-41c and TC-41d: both YAML files read keyring.file from the variable KONFIDENCE_KEYRING_FILE, which the tasks controlplane:dev and web:e2e set to tmp/keyring.json and tmp/keyring-e2e.json of the checkout. web:e2e creates tmp/ and removes its key file before it starts."
    },
    {
      "id": "K-12",
      "files": [
        "platforms/web/src/ui/Navigation.tsx",
        "platforms/web/src/ui/AppShell.tsx",
        "platforms/web/src/ui/Page.tsx",
        "platforms/web/src/ui/LinkCard.tsx",
        "platforms/web/src/ui/Table.tsx",
        "platforms/web/src/ui/EmptyState.tsx",
        "platforms/web/src/ui/Button.tsx",
        "platforms/web/src/ui/TextField.tsx",
        "platforms/web/src/ui/passkey.ts"
      ],
      "dependsOn": [],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "The plan sections \"The shared components\" and \"Measurements from Figma\". Keep every prop that AppShell.test.tsx passes."
    },
    {
      "id": "K-13",
      "files": [
        "platforms/web/src/features/setup/setup.tsx",
        "platforms/web/src/features/setup/superadmin.tsx",
        "platforms/web/src/features/setup/reset.tsx",
        "platforms/web/src/features/setup/passkey.ts"
      ],
      "dependsOn": [
        "K-1",
        "K-12"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/setup/SPEC.md",
        "controlplane/core/internal/superadmin/SPEC.md"
      ],
      "rules": "Web §9a. Delete features/setup/passkey.ts, because ui/passkey.ts replaces it. Ignore an answer to a call that carried an earlier token, and keep replacing the history entry. The UI hooks of the plan fix every text."
    },
    {
      "id": "K-14",
      "files": [
        "platforms/web/src/features/login/login.tsx",
        "platforms/web/src/features/start/start.tsx",
        "platforms/web/src/features/session/session.tsx"
      ],
      "dependsOn": [
        "K-1",
        "K-12"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/issuer/SPEC.md"
      ],
      "rules": "Web §6 for /, §7.1, and the session guard of the plan. The UI hooks of the plan fix every text."
    },
    {
      "id": "K-15",
      "files": [
        "platforms/web/src/features/organisations/organisations.tsx",
        "platforms/web/src/features/organisations/create.tsx",
        "platforms/web/src/features/organisations/organisation.tsx",
        "platforms/web/src/features/organisations/newLink.ts",
        "platforms/web/src/features/superadmins/superadmins.tsx"
      ],
      "dependsOn": [
        "K-1",
        "K-12"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/superadmin/SPEC.md"
      ],
      "rules": "Web §9 and §9b. The UI hooks of the plan fix every text."
    },
    {
      "id": "K-16",
      "files": [
        "platforms/web/src/App.tsx",
        "platforms/web/src/routes/",
        "platforms/web/src/routeTree.gen.ts",
        "platforms/web/src/locales/"
      ],
      "dependsOn": [
        "K-13",
        "K-14",
        "K-15"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "Web §6: the routes of the plan. Wrap the app in the RouterProvider of React Aria, so a Link navigates without a reload. Write routeTree.gen.ts with the router plugin, and the catalogue with `pnpm --filter web run lingui:extract` from platforms/."
    }
  ]
}
```

## The operator decided the open questions at gate A

The operator answered on 2026-12-17.

- `new` is a reserved slug (D-643).
- `Continue` on `/login` does nothing until P4. P3 builds only the e-mail step of the login drafts (D-650).
- The four texts that the drafts lack read as in "UI hooks of the tests".
- A person is logged in after a reset, and the earlier passkey keeps working (D-646).
- Invites live 7 days. Superadmin and reset links live 24 hours.
- This slice fixes both gaps of issue 590, with T-W15 and T-W16.
- The internal port takes calls over the network. P5 MUST close the risk (D-664).
- Step 4 runs the copy of `workflow.js` from the scratchpad.
- The keyring belongs to this slice, with a key file for every kind of installation (D-661, D-662).
- Each organisation has its own signing keys (D-663).

Gate B shows two choices that nobody confirmed: one pepper for all organisations, and group access to the key file.
