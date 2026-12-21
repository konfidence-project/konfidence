# Repository layout specification

**Version:** 0.12.3 · **Status:** draft · **Decisions:** D-159, D-174, D-181, D-189, D-191, D-194, D-206, D-208, D-216, D-217, D-250. Also D-283, D-285–D-294, D-305–D-307, D-333, D-437, D-470, D-472, D-583, D-774, D-899, D-960, and D-981.
**Implementation plan:** `docs/design/build-plan.md`, phase 2

This spec fixes where code lives in the branch `v2` and which module may import which.
Engineers, reviewers, and AI agents read it before they add a module, a package, or an import.
`task lint` checks the import rules of section 7. Reviewers check the rest (D-208).

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The repository" means the branch `v2` of `konfidence-project/konfidence`.
"A module" means a Go module with its own `go.mod`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Component | A unit of the control plane with a module of its own (D-174). |
| Component name | One lowercase word that names a component everywhere (D-191). |
| End | The control plane, the bridge, the CLI, or the UI. Each end builds alone from the full repository (D-159, D-217). |
| Adapter | A binary that hands deployments to one engine, such as Flux (D-184). |
| Shared code | Go code that more than one module uses. It lives only in `internal/` and `api/`. |
| Binary module | A module under `cmd/` that builds one binary. |

## 3. Modules depend in one direction

```text
cmd/konfidence ──► controlplane/<component> ──┐
cmd/konfidence-bridge ──► bridge ─────────────┼──► internal ──► api
cmd/konfidence-bridge-fake ──► bridge/bridgefake ┤
cmd/konfidence-adapter-<engine> ──► adapters/<engine> ──┘          ▲
cmd/kden ──► kden ─────────────────────────────────────────────────┘

proto/ ──buf generate──► api/ (Go) and platforms/kden-api/ (TypeScript)
```

An arrow means "imports".
The tests of a component and of `cmd/konfidence` also import `bridge/bridgefake` (section 7, D-960).
No arrow points back up, and no arrow joins two boxes on the same level.

## 4. The repository has twelve top-level folders

| Folder | Holds | Modules |
| --- | --- | --- |
| `proto/` | Protobuf files under `konfidence/<api>/v1/` | none |
| `api/` | Generated Go code only (TC-65) | `konfidence.cloud/api` |
| `internal/` | Shared Go code: runtime, attestation, telemetry, keyset verification (D-1211) | `konfidence.cloud/internal` |
| `controlplane/` | One folder per component | one per component |
| `bridge/` | The bridge | `konfidence.cloud/bridge` |
| `adapters/` | One folder per engine: `flux`, `argocd`, `fake` | one per adapter |
| `kden/` | The logic of the CLI | `konfidence.cloud/kden` |
| `cmd/` | One folder per binary | one per binary |
| `platforms/` | `web/` for the UI and `kden-api/` for the generated TypeScript (D-187) | none |
| `helm/` | The Helm charts (D-180) | none |
| `tools/` | Development tools, such as the analyzers in `tools/lint` (D-206) | one per tool |
| `docs/` | Design log and repository specs | none |

- The repository MUST NOT hold another top-level folder with Go code.
- `go.work` at the repository root MUST list every module, and no other file MAY join modules.
- No module MAY contain a folder named `pkg` (D-181).

## 5. A module path is the domain plus the folder

```abnf
module-path = "konfidence.cloud/" folder
folder      = <the path of the module's folder, relative to the repository root>
```

- A module path MUST follow this grammar (D-185, D-216).
- A component folder MUST be `controlplane/<component name>`.
- An adapter binary MUST be named `konfidence-adapter-<engine>` (D-189).

| Component | Folder | Job |
| --- | --- | --- |
| `core` | `controlplane/core` | API, database, job broker |
| `builder` | `controlplane/builder` | reads sources and builds releases |
| `promoter` | `controlplane/promoter` | walks the rollout graph and writes slots |
| `signer` | `controlplane/signer` | signs keysets, release manifests, and intents |
| `issuer` | `controlplane/issuer` | login, tokens, and issuer keys |
| `notifier` | `controlplane/notifier` | webhooks, chat, and e-mail |
| `scanner` | `controlplane/scanner` | reads Git |
| `keyring` | `controlplane/keyring` | decrypts credentials and serves public keys |

## 6. Every module follows the standard Go layout

- A component, the bridge, an adapter, and `kden` MUST follow the layout "package with supporting packages" of `go.dev/doc/modules/layout`.
- Its root package MUST carry the name of its folder, such as `package builder`.
- Every other package of such a module MUST live under its `internal/`.
- One exception holds: the bridge keeps the package `bridgefake` at `bridge/bridgefake` (D-960).
- A binary module MUST keep only `main.go` at its root, in `package main` (D-194).
- Its commands MUST live under `cmd/`, nested as the Cobra user guide suggests.
- A command with subcommands MUST be a package of its own. Each command MUST have a file of its own.
- A parent command MUST add only its immediate subcommands.
- A binary module MUST NOT hold business logic, database access, or protocol handlers (TC-23).

The packages under `internal/` of a module follow its capabilities:

- Each package MUST hold one capability, such as `release` or `landscape` (D-285).
- A package MUST NOT be named after a layer: `handler`, `service`, `store`, `model`, `util`, `common`, or `helpers`.
- A package SHOULD sit one level below `internal/`. It MAY nest deeper when one level does not fit (D-286).
- A large capability MUST split into sibling capabilities. It nests only private parts, under `<capability>/internal/` (D-305).
- The package of a capability MUST implement the Connect handler of its service (D-290).
- Workers and request-path components MUST use the Protobuf messages as their types (D-292).
- The core MUST keep its own types and convert them in its handlers.
- The bridge and each adapter MUST follow these rules where they apply (D-293).

The core shares one database across its packages:

- Exactly one package of the core MUST write each table (D-287).
- Each capability of the core MUST own the PostgreSQL schema of its name (D-306).
- Another package MUST read that table only through the columns that `<capability>/exports.sql` grants (D-307).
- A package MUST export its write functions, and each MUST run in the transaction of its caller (D-289).
- Each package MUST keep its queries and their generated code beside it (D-291).
- `controlplane/core` MUST hold one migration folder and one `sqlc.yaml` that lists every package.
- `konfidence schema migrate` MUST apply the migrations. The Helm chart runs it before install and upgrade (D-288).

## 7. Imports follow the arrows of section 3

| Module | MAY import from the repository | MUST NOT import |
| --- | --- | --- |
| `api` | nothing | everything |
| `internal` | `api` | every other module |
| a component | `api`, `internal` | another component, `bridge`, `adapters`, `kden` |
| `bridge` | `api`, `internal` | `controlplane`, `adapters`, `kden` |
| an adapter | `api`, `internal` | every other module |
| `kden` | `api`, `internal` | `controlplane`, `bridge`, `adapters` |
| `cmd/konfidence` | `internal`, the root packages of the components | `bridge`, `adapters`, `kden` |
| `cmd/konfidence-bridge` | `internal`, `bridge` | `controlplane`, `adapters`, `kden` |
| `cmd/konfidence-bridge-fake` | `internal`, `bridge/bridgefake` | `controlplane`, `adapters`, `kden`, other packages of `bridge` |
| `cmd/konfidence-adapter-<engine>` | `internal`, its adapter | every other module |
| `cmd/kden` | `internal`, `kden` | `controlplane`, `bridge`, `adapters` |
| a module under `tools/` | nothing | everything |

- Components talk only through the API of the core (D-117), never through imports.
- The bridge talks to an adapter only through custom resources (D-333).
- Only `controlplane/core` MAY import a Postgres driver (D-058).
- A `_test.go` file follows the same rules, with one exception.
- A `_test.go` file of `cmd/konfidence` MAY import a Postgres driver (D-774).
  The tests of the binary run every component on one database, and read stored rows.
- A `_test.go` file of a component or of `cmd/konfidence` MAY import `konfidence.cloud/bridge/bridgefake` (D-960).
  Tests of the control plane drive the bridge port through it. They MUST NOT import another package of `bridge`.
- `bridge/bridgefake` MUST NOT import a Kubernetes client, so these tests pull in no cluster library.

## 8. Shared code needs a spec

- Every package under `internal/` MUST have a `SPEC.md` before it has code (D-188).
- A package MUST move to `internal/` only when a second module needs it.
- `internal/` MAY hold code that only one end uses, such as the runtime (D-250).

## 9. Conformance is tested by task lint and task test

| Violation | Fails in |
| --- | --- |
| an import against section 7 | golangci-lint import rules of the module |
| a Postgres driver outside `controlplane/core` and the tests of `cmd/konfidence` | golangci-lint import rules of the module |
| an import of `bridge` outside `bridge/bridgefake` in a test of the control plane | golangci-lint import rules of the module |
| a package named after a layer | golangci-lint rule on package names (D-294) |
| a write to, or a read of an unexported column of, a table of another package | the ownership test of the core (D-308) |

CI runs `task lint` and `task test` on every change, so a violation fails the change.
Reviewers check the other rules of this spec (D-208).

## 10. The layout changes safely in these steps

| Change | Safe in one change | How |
| --- | --- | --- |
| add a component | yes | add the folder, `go.work`, the registry entry, and the Helm values |
| add a package to `internal/` | yes | write its `SPEC.md` first |
| rename a component | no | the name reaches the `run` argument, Helm values, and metrics. Ship both names for one release. |
| move code between modules | yes | move it, and check section 7 on both sides |
| add a top-level folder | no | change this spec first, as a change of its own |

## 11. Version 0.12.3 does not cover these cases

- The names of the Helm charts under `helm/`.
- The place of `pnpm-workspace.yaml` under `platforms/` or at the root.
- The Protobuf packages under `proto/konfidence/`. Phase 5 of the build plan fixes them.
- The rules of the database. `controlplane/core/internal/db/SPEC.md` fixes them.

## Appendix A. Example: the builder, the core, and kden

The repository holds no code yet, so the example shows the folders of two components and one binary.

```text
controlplane/builder/
  go.mod              module konfidence.cloud/controlplane/builder
  builder.go          package builder: the entry point that the registry calls
  builder_suite_test.go
  internal/
    render/           renders a chart with standard Helm (D-143)
    pull/             pulls images by digest (D-122, D-123)
```

```text
controlplane/core/
  go.mod              module konfidence.cloud/controlplane/core
  core.go             package core: Component, Config, New, and Migrate
  sqlc.yaml           lists every package below
  migrations/         the one migration folder, one file per schema change (D-315)
  internal/
    access/           the access check and the compiled table (D-277, D-437)
    db/               the pool, transactions, and the ownership test (D-295)
    broker/           owns the schema broker with the job table (jobs spec)
    release/          owns the schema release: handler, queries.sql, exports.sql
    slot/             owns the schema slot: queries.sql, exports.sql
    landscape/        owns the schema landscape with the enrolment tables
    account/          owns the schema account: accounts, memberships, credentials, sessions (D-472)
    organisation/     owns the schema organisation (D-643)
    superadmin/       owns no table: invites and resets of superadmins (D-647)
    login/            owns no table: the session cookie and the calls of the issuer (D-653)
    publicid/         builds and reads the IDs of the public API (D-536)
    webui/            embeds the built UI, a copy that git ignores (D-470)
```

```text
cmd/kden/
  go.mod              module konfidence.cloud/cmd/kden
  main.go             package main: calls cmd.Execute
  cmd/
    root.go           adds login, logout, promotion, and the other nouns
    login.go
    promotion/
      promotion.go    adds approve, get, list, reject, and start
      approve.go
      list.go
```
