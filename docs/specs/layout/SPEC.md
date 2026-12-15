# Repository layout specification

**Version:** 0.4.0 · **Status:** draft · **Decisions:** D-159, D-174, D-181, D-189, D-191, D-194, D-206, D-207
**Implementation plan:** `docs/design/build-plan.md`, phase 2

This spec fixes where code lives in the branch `v2` and which module may import which.
Engineers, reviewers, and AI agents read it before they add a module, a package, or an import.
`task lint` checks every rule of sections 5 to 8.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The repository" means the branch `v2` of `konfidence-project/konfidence`.
"A module" means a Go module with its own `go.mod`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Component | A unit of the control plane with a module of its own (D-174). |
| Component name | One lowercase word that names a component everywhere (D-191). |
| End | The control plane, the bridge, the CLI, or the UI. Each end builds without the others (D-159). |
| Adapter | A binary that hands deployments to one engine, such as Flux (D-184). |
| Shared code | Go code that more than one module uses. It lives only in `internal/` and `api/`. |
| Binary module | A module under `cmd/` that builds one binary. |

## 3. Modules depend in one direction

```text
cmd/konfidence ──► controlplane/<component> ──┐
cmd/konfidence-bridge ──► bridge ─────────────┼──► internal ──► api
cmd/konfidence-adapter-<engine> ──► adapters/<engine> ──┘          ▲
cmd/kden ──► kden ─────────────────────────────────────────────────┘

proto/ ──buf generate──► api/ (Go) and platforms/kden-api/ (TypeScript)
```

An arrow means "imports".
No arrow points back up, and no arrow joins two boxes on the same level.

## 4. The repository has twelve top-level folders

| Folder | Holds | Modules |
| --- | --- | --- |
| `proto/` | Protobuf files under `konfidence/<api>/v1/` | none |
| `api/` | Generated Go code only (TC-65) | `git.konfidence.cloud/api` |
| `internal/` | Shared Go code: runtime, attestation, telemetry | `git.konfidence.cloud/internal` |
| `controlplane/` | One folder per component | one per component |
| `bridge/` | The bridge | `git.konfidence.cloud/bridge` |
| `adapters/` | One folder per engine: `flux`, `argocd`, `fake` | one per adapter |
| `kden/` | The logic of the CLI | `git.konfidence.cloud/kden` |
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
module-path = "git.konfidence.cloud/" folder
folder      = <the path of the module's folder, relative to the repository root>
```

- A module path MUST follow this grammar (D-175, D-185).
- A component folder MUST be `controlplane/<component name>`.
- An adapter binary MUST be named `konfidence-adapter-<engine>` (D-189).

| Component | Folder | Job |
| --- | --- | --- |
| `core` | `controlplane/core` | API, database, job broker |
| `builder` | `controlplane/builder` | reads sources and builds releases |
| `promoter` | `controlplane/promoter` | walks the rollout graph and writes slots |
| `signer` | `controlplane/signer` | signs intents and bundles |
| `issuer` | `controlplane/issuer` | login, tokens, and issuer keys |
| `notifier` | `controlplane/notifier` | webhooks, chat, and e-mail |
| `scanner` | `controlplane/scanner` | reads Git |
| `keyring` | `controlplane/keyring` | decrypts credentials and serves public keys |

## 6. Every module follows the standard Go layout

- A component, the bridge, an adapter, and `kden` MUST follow the layout "package with supporting packages" of `go.dev/doc/modules/layout`.
- Its root package MUST carry the name of its folder, such as `package builder`.
- Every other package of such a module MUST live under its `internal/`.
- A binary module MUST keep only `main.go` at its root, in `package main` (D-194).
- Its commands MUST live under `cmd/`, nested as the Cobra user guide suggests.
- A command with subcommands MUST be a package of its own. Each command MUST have a file of its own.
- A parent command MUST add only its immediate subcommands.
- A binary module MUST NOT hold business logic, database access, or protocol handlers (TC-23).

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
| `cmd/konfidence-adapter-<engine>` | `internal`, its adapter | every other module |
| `cmd/kden` | `internal`, `kden` | `controlplane`, `bridge`, `adapters` |
| a module under `tools/` | nothing | everything |

- Components talk only through the API of the core (D-117), never through imports.
- The bridge talks to an adapter only through gRPC over a Unix socket (D-184).
- Only `controlplane/core` MAY import a Postgres driver (D-058).
- A `_test.go` file follows the same rules.

## 8. Shared code needs a spec

- Every package under `internal/` MUST have a `SPEC.md` before it has code (D-188).
- A package MUST move to `internal/` only when a second module needs it.
- `internal/` MUST NOT hold code that only one end uses.

## 9. Conformance is tested by task lint

| Violation | Fails in |
| --- | --- |
| an import against section 7 | golangci-lint import rules of the module |
| a Postgres driver outside `controlplane/core` | golangci-lint import rules of the module |
| a module missing from `go.work` | golangci-lint, analyzer `kdenlayout` (D-207) |
| a module path against section 5 | golangci-lint, analyzer `kdenlayout` (D-207) |
| a `pkg` folder, or an unknown top-level folder with Go code | golangci-lint, analyzer `kdenlayout` (D-207) |
| a package under `internal/` without `SPEC.md` | golangci-lint, analyzer `kdenlayout` (D-207) |
| a binary module with more than `main.go` at its root | golangci-lint, analyzer `kdenlayout` (D-207) |

CI runs `task lint` on every change, so a violation fails the change.

## 10. The layout changes safely in these steps

| Change | Safe in one change | How |
| --- | --- | --- |
| add a component | yes | add the folder, `go.work`, the registry entry, and the Helm values |
| add a package to `internal/` | yes | write its `SPEC.md` first |
| rename a component | no | the name reaches the `run` argument, Helm values, and metrics. Ship both names for one release. |
| move code between modules | yes | move it, and check section 7 on both sides |
| add a top-level folder | no | change this spec first, as a change of its own |

## 11. Version 0.4.0 does not cover these cases

- The names of the Helm charts under `helm/`.
- The place of `pnpm-workspace.yaml` under `platforms/` or at the root.
- The Protobuf packages under `proto/konfidence/`. Phase 5 of the build plan fixes them.
- The component for gate signals, which Q-264 decides.

## Appendix A. Example: the builder and kden

The repository holds no code yet, so the example shows the folders of one component and one binary.

```text
controlplane/builder/
  go.mod              module git.konfidence.cloud/controlplane/builder
  builder.go          package builder: the entry point that the registry calls
  builder_suite_test.go
  internal/
    render/           renders a chart with standard Helm (D-143)
    pull/             pulls images by digest (D-122, D-123)
```

```text
cmd/kden/
  go.mod              module git.konfidence.cloud/cmd/kden
  main.go             package main: calls cmd.Execute
  cmd/
    root.go           adds login, logout, promotion, and the other nouns
    login.go
    promotion/
      promotion.go    adds approve, get, list, reject, and start
      approve.go
      list.go
```
