# Toolchain specification

**Version:** 0.13.1 · **Status:** draft · **Decisions:** D-159–D-173 (not D-163, D-167, D-169), D-194, D-203–D-206, D-217. Also D-255–D-257, D-261, D-268, D-316, D-406, D-411, D-412, D-469, D-470, D-582, D-583, D-585, D-586, D-590, D-612, D-622, and D-624. And D-764, D-773, and D-805.
**Implementation plan:** `docs/design/build-plan.md`, phase 3

This spec fixes the tools that build, test, lint, generate, and run Konfidence v2, and the tasks that call them.
Engineers and AI agents read it before they add a tool, a task, or a check.
Each rule has an ID, such as TC-13, that other specs and decisions cite.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The repository" means the branch `v2` of `konfidence-project/konfidence`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| End | The control plane, the bridge, the CLI, or the UI (D-159). |
| Runner | Task, through `Taskfile.yml` at the repository root. |
| Namespace | The tasks of one end, such as `controlplane:build`. |
| Base ref | The git ref that `buf breaking` compares the schema with. |

## 3. Every command goes through the runner

```text
engineer or CI ── task <name> ──► Taskfile.yml ── tools that mise pins ──► go, ginkgo, golangci-lint, buf, air, pnpm
                                        │
                                        └── docker compose ──► Postgres of this checkout
```

## 4. Each tool has one job

| Tool | Job |
| --- | --- |
| mise | Installs and pins every other tool, Go and Node included. It does not install Docker. |
| Task | Runs every build, test, lint, generate, and dev command. |
| Cobra | Parses the command line of every binary. |
| Ginkgo with Gomega | Runs every Go test. |
| Vitest | Runs every UI test. |
| Playwright | Runs the flows of the UI end to end in a browser. |
| ESLint with Prettier | Lints and formats the UI (D-406). |
| golangci-lint | Runs every check that `tools/lint/SPEC.md` maps to a spec rule. |
| Air | Rebuilds and restarts the control plane and the bridge on a change. |
| Docker Compose | Runs the local Postgres, and Ory Hydra for login flows (D-411). |
| kind | Runs the local cluster for the Flux and Argo CD adapters. |
| Vite | Builds and serves the UI in `platforms/web` (D-161). |
| pnpm | Installs the packages of the UI. |
| buf | Lints the protobuf schema, checks it for breaking changes, and generates Go and TypeScript code. |
| Vanguard | Serves REST paths on the public port (D-171). |
| sqlc | Generates the typed Go queries of the core from `controlplane/core/sqlc.yaml` (D-291). |
| protoc-gen-connect-openapi | Generates the OpenAPI description of the public API (D-544, D-590). |

## 5. mise pins every tool

- TC-01: `mise.toml` at the repository root MUST list every tool with an exact version. Docker and `protoc-gen-es` are the exceptions.
- TC-02: A task MUST NOT call a tool that `mise.toml` does not pin.
- TC-03: A new tool version MUST be at least 7 days old, like the Dependabot cooldown of v1.
- TC-04: The repository MUST commit `mise.lock`, and CI MUST install in locked mode (D-268).
- TC-04a: The pnpm workspace MUST install `protoc-gen-es`, so `pnpm-lock.yaml` pins its dependencies.

## 6. Task runs every command

- TC-10: `Taskfile.yml` at the repository root MUST be the only entry point for build, test, lint, generate, and dev.
- TC-11: The tasks `build`, `test`, `lint`, `generate`, and `dev` MUST exist at the root and cover every end.
- TC-11a: The task `bootstrap` MUST exist at the root. It installs the pinned tools in locked mode, the pnpm packages, and the Go modules of every end, and it MUST NOT change a tracked file.
- TC-12: Each end MUST have its own namespace: `controlplane:`, `bridge:`, `cli:`, and `web:`. The bridge namespace covers the adapters.
- TC-13: Each namespace MUST build and test its end from the full repository, without building another end (D-159, D-217).
- TC-14: No end needs to build from a tree that lacks the other ends, because `go.work` lists every module (D-217).
- TC-15: CI MUST run `lint`, `build`, and `test` of each end in a job of its own, plus the workflow audit.
- TC-16: CI MUST end with the job `CI Gate`. It calls the gate workflow of `konfidence-project/.github` and needs every other job (D-256).
- TC-16a: The ruleset of the default branch requires the check `CI Gate / CI Gate`. No other check is required.
- TC-17: CI MUST run on pull requests, in the merge queue, and on pushes to `v2`.
- TC-18: CI MUST pin every action and every reusable workflow by commit, with its tag in a comment.
- TC-18a: CI MUST install mise through the local action `.github/actions/mise`. It checks the release binary against its SHA-256.
- TC-18b: CI MUST use only actions that the allowlist of the organisation admits. It blocks `jdx/mise-action`.
- TC-19: The workflow `reuse` MUST run `reuse lint` at a pinned version, outside the gate. No task runs it (D-257).
- TC-20: CI MUST cache Go modules, the Go build cache, the golangci-lint cache, and the pnpm store.
- TC-20a: Only pushes to `v2` MUST save a cache. Pull requests and the merge queue only restore.
- TC-20b: Each CI job MUST install only the tools its tasks run.

## 7. The cmd directory holds only command wiring

- TC-20: Every binary MUST use Cobra.
- TC-21: Each command MUST live in a file of its own under `cmd/<binary>/cmd/`, nested as the layout spec says (D-194).
- TC-22: A command file MUST only define the command, read flags and configuration, and call one function outside `cmd/`.
- TC-23: `cmd/` MUST NOT hold business logic, database access, or protocol handlers.
- TC-24: `task lint` MUST run a golangci-lint binary that `golangci-lint custom` builds with the analyzers of `tools/lint` (D-206).
- TC-25: One hand-written `.golangci.yml` at the repository root MUST hold every rule. Each message names its spec section (D-205).

## 8. Ginkgo runs every Go test

- TC-30: Every Go test MUST use Ginkgo v2 and Gomega.
- TC-31: Each Go package with tests MUST have one suite file.
- TC-32: `task test` MUST run every Go suite through the Ginkgo CLI.
- TC-32a: `task test` and `task controlplane:test` MUST start the Postgres of the checkout first (D-585).
- TC-32b: Go tests MUST read the URL of their database from `KONFIDENCE_TEST_DATABASE_URL`.
- TC-32c: CI MUST run Postgres as a service of the control plane jobs, from the image and digest of `compose.yaml`.
- TC-32d: Jobs of the bridge and the CLI MUST run without Postgres.
- TC-32e: A suite MUST use a real Postgres from `KONFIDENCE_TEST_DATABASE_URL` for stored state, never a mock of the database.
- TC-32f: A test MUST clean up with `DeferCleanup`, registered next to the setup it undoes. It MUST NOT use `AfterEach` for this.
- TC-32g: A test waits for an outcome with `Eventually` or `Consistently`. It MUST NOT call `time.Sleep` to wait.
  Elapsed time MAY be the input of a test, such as an outage longer than a lease. A comment then says so.
- TC-32h: A file MUST use `Describe` for the unit, `Context` for a condition, and `It` for one behaviour.
  Three or more cases of one shape MUST use `DescribeTable` and `Entry`.
- TC-32i: An assertion MUST use the most specific matcher. Examples: `Expect(err).ToNot(HaveOccurred())` and not `BeNil()`, `HaveLen` and not `Equal` on `len()`, `ContainElement` and `HaveKey` and not a loop, `MatchError` for an error.

## 9. Every test states a business outcome

These rules hold for Go tests and UI tests alike (D-204).

- TC-33: A test MUST check an outcome that a user, an operator, or a calling system cares about.
- TC-34: A human MUST understand every test description without reading the code.
- TC-35: A description MUST use the terms of the glossary, never a function, type, or field name.
- TC-36: A test MUST assert what the boundary shows: output, exit code, API response, stored state, or a sent message.
- TC-37: A test MUST NOT check structure, wiring, or call counts. golangci-lint checks structure (D-203).
- TC-38: Test data SHOULD look like real use, such as `checkout-api` going from 1.4.1 to 1.4.2.
- TC-39: A spec MUST list only test cases whose failure users, operators, or calling systems would notice (D-255).
- TC-39a: Nobody implements a test case that guards no such outcome. Review removes it from the spec.
- TC-39b: A refusal at a tenant, component, or identity boundary counts as noticed.

## 10. Air reloads the Go ends during development

- TC-40: The control plane and the bridge MUST each have their own Air configuration: `.air.controlplane.toml` and `.air.bridge.toml`.
- TC-41: `task dev` MUST start Postgres, then the control plane and the bridge under Air, and the UI under Vite.
- TC-41a: The control plane under `task dev` MUST run `konfidence run all --config konfidence.dev.yaml` (D-586).
- TC-41b: Task MUST derive the public, bridge, operations, and Vite ports from the checkout, as for Postgres.
  `task dev` opens no internal port, because its configuration sets no `identity` (D-805).
- TC-41c: `konfidence.dev.yaml` MUST set `keyring.kek.file` to `tmp/keyring.kek` of the checkout (D-764).
  Two checkouts then never share a KEK. It MUST keep `keyring.file` at `tmp/keyring.json` for one minor version (D-732).
- TC-41d: `task web:e2e` MUST start without a KEK file, and use a path of its own under `tmp/`.
- TC-42: The bridge under `task dev` MUST run the fake engine adapter (D-160).
- TC-43: Air MUST build through the namespace of its end, such as `task controlplane:build`, and start the binary from `bin/`.
- TC-44: Air MUST keep the last good process when a build fails.
- TC-45: Air MUST stop a process with SIGINT, so the runtime drains.
- TC-46: Air MUST run `konfidence schema migrate` before `konfidence run all` (D-583).

## 11. Vite builds the UI

- TC-50: The UI MUST build with Vite and React and render in the browser only (D-161).
- TC-51: Under `task dev`, the core MUST forward every path of the UI to Vite (D-469).
- The core spec lists the paths that never reach the UI: the public API, `/auth/`, `/.well-known/`, and `/mcp`.
- TC-51a: `task web:build` MUST copy `platforms/web/dist` into `controlplane/core/internal/webui/dist` (D-470, D-582).
- TC-51b: The root `task build` MUST run `web:build` before it builds the Go binaries (D-582).
- TC-52: pnpm MUST install the packages of the UI from a committed lockfile.
- TC-53: Every UI test MUST use Vitest, and `task web:test` runs them.
- TC-54: `task web:lint` MUST run ESLint with `eslint-plugin-react-hooks` and check the format with Prettier (D-406).
- TC-54a: `task web:lint` MUST also check the types with `tsc`. ESLint reads TypeScript through `@babel/eslint-parser` (D-624).
- TC-55: `task web:e2e` MUST run the setup and the passkey login against the built binary.
  The task brings a database of its own (D-612).
  The flows of single sign-on MUST run against `task dev` with Hydra.
- TC-56: Docker Compose MAY run Ory Hydra as the OIDC provider of the login flows (D-411).
- TC-57: The UI MUST build with the React Compiler and render inside Strict Mode (D-412).
- TC-58: `task web:tokens` MUST write the Tailwind theme from the committed Figma export, and `task generate` MUST run it (D-622).

## 12. The buf CLI owns the schema and the generated code

- TC-60: `buf.yaml` MUST use config version v2, lint every protobuf file, and set `ignore_unstable_packages` (D-261).
- TC-61: `buf.gen.yaml` MUST generate Go messages, connect-go v2 code, and TypeScript types for the UI (D-165, D-170).
- TC-61a: `buf.gen.yaml` MUST also generate the OpenAPI description that the core serves (D-544, D-590).
- TC-62: Every code generator MUST run locally at a pinned version. No build runs a remote plugin.
- TC-62a: `task generate` MUST run `buf`, its plugins, and `sqlc` from the paths that mise pins, ahead of every other directory on `PATH`. A copy in `~/go/bin` MUST NOT win.
- TC-63: `task lint` MUST run `buf breaking` against the base ref (D-128).
- TC-63a: `buf.yaml` MUST skip `proto/konfidence/internal` in `breaking` until the first released version (D-773).
- TC-64: connect-go v2 MUST serve every API. The public, the bridge, and the internal API each listen on a port of their own (D-170, D-172).
- TC-65: The repository MUST commit generated code.
- TC-65a: `task generate` MUST run sqlc for `controlplane/core/sqlc.yaml` (D-316).
- TC-66: Every method of the public API MUST carry a `google.api.http` annotation, and Vanguard serves it as REST (D-171).
- TC-67: `buf.lock` MUST pin `buf.build/googleapis/googleapis` by commit and digest (D-173).
- TC-68: The base ref MUST default to the local branch `v2`, and to `origin/v2` when the clone has no local `v2`. The environment variable `BUF_AGAINST_REF` overrides both.
- TC-68a: When neither `v2` nor `origin/v2` exists and `BUF_AGAINST_REF` is unset, the task MUST fail and name `BUF_AGAINST_REF`. It MUST NOT compare with `HEAD`.
- TC-69: For a pull request or the merge queue, CI MUST compare with the target branch as `origin/<branch>`.
- TC-69a: For a push, CI MUST compare with the commit before the push. A new branch has nothing to compare.
- TC-69b: A package MUST start unstable, such as `v1alpha1`, and turn stable only when it ships (D-261).

`buf breaking` fails on a base ref without `.proto` files, so the task skips the check until the base holds a schema.
A missing base ref fails the task, so a check never passes by accident.

## 13. Docker runs Postgres and the local cluster

- TC-70: The machine MUST provide Docker. mise does not install it (D-168).
- TC-71: `compose.yaml` at the repository root MUST run Postgres from an image pinned by digest.
- TC-71a: The local Postgres MUST trust connections without a password. The repository then holds no credential for secret scanning to flag.
- TC-72: Each checkout MUST run its own Postgres with its own host port, so worktrees run side by side.
- TC-73: kind MUST run the local cluster for the Flux and Argo CD adapters (D-168).
- TC-74: `task dev` MUST NOT start a cluster while the bridge runs the fake engine adapter (D-160).

## 14. Conformance is checked by commands that run

| Rules | Check |
| --- | --- |
| TC-01, TC-02 | On a clean machine, `mise install` followed by `task build` succeeds. |
| TC-04 | `mise install --locked` succeeds, also for only the Go tools. |
| TC-11, TC-12 | `task --list` shows every task of TC-11 and TC-12. |
| TC-11a | In a fresh clone, `task bootstrap` succeeds twice in a row, and `git status --short` prints nothing. |
| TC-13 | `task bridge:build` builds no module of the control plane. CI runs each namespace in a job of its own. |
| TC-15 to TC-18 | A pull request with one failing job shows a failed `CI Gate / CI Gate`, and the merge queue holds it back. |
| TC-23 | golangci-lint rejects database drivers, connect servers, and packages under a component's `internal/` in `cmd/` (D-166). |
| TC-30 to TC-32 | `task test` reports every suite, and the repository holds no Go test without Ginkgo. |
| TC-32e to TC-32i | A reviewer finds no database mock, no `AfterEach` cleanup, no `time.Sleep` that waits, and no loop where a matcher exists. |
| TC-32a to TC-32d | With Postgres stopped, `task test` starts it and the suites of the core pass. CI passes the same suites. |
| TC-33 to TC-39b | A reviewer reads only the descriptions of a suite and can state what the product does. |
| TC-80 to TC-83 | A reviewer finds no `init()`, no discarded error, no logged-and-returned error, and no goroutine without an owner. |
| TC-40 to TC-46 | A change to a Go file of the core restarts the control plane, and the bridge keeps running. |
| TC-50 to TC-53, TC-51b | `task web:build` produces static files, and `task dev` serves the UI with live API calls. |
| TC-54 to TC-57 | A hook that breaks a React Compiler rule fails `task web:lint`. `task web:e2e` sets up an installation with a passkey. |
| TC-58, TC-60 to TC-67, TC-65a | `task generate` followed by `git diff --exit-code` passes on a clean tree. |
| TC-62a | With a `sqlc` of another version in `~/go/bin`, `task generate` followed by `git diff --exit-code` passes. |
| TC-63, TC-68 | A changed field type in a stable package fails `task lint`. The same change in `v1alpha1` passes. |
| TC-68a | In a clone without `v2` and `origin/v2`, `task lint` fails and names `BUF_AGAINST_REF`. |
| TC-72 | Two worktrees run `task dev` at the same time, and each reaches only its own Postgres. |
| TC-73 | One task creates a kind cluster, and one task deletes it again. |

## 15. The toolchain changes safely in these steps

| Change | Safe in one commit | How |
| --- | --- | --- |
| Add a tool | yes | Pin it in `mise.toml`, then call it from a task. |
| Raise a tool version | yes, when the version is 7 days old | Change `mise.toml`, and `.custom-gcl.yml` for golangci-lint. |
| Add a task to a namespace | yes | Add it to the namespace and to the root task of the same name. |
| Add an end | no | Change the layout spec first, then add the namespace and the CI matrix entry. |
| Change the base ref | no | Change TC-68 first, then the task and CI together. |

## 16. Version 0.11.1 does not cover these cases

- A tool outside mise that shadows a pinned tool on `PATH` in any task but `generate`, such as an `air` in `~/go/bin`.
- Release builds, image builds, and their signatures.

## 17. Go code follows four rules that no linter checks

Review checks these rules. Section 4 of the lint spec lists the rules that a linter checks.

- TC-80: Code MUST initialise in `main` or in a constructor, never in `init()`. A library that needs `init()` to register itself, such as an analyzer plugin, MAY use it.
- TC-81: Code MUST handle every error, and MUST wrap it with context: `fmt.Errorf("connect to db: %w", err)`.
- TC-82: Code MUST log an error or return it, never both. Both print one failure twice.
- TC-83: Every goroutine MUST have a managed lifecycle, through `errgroup` or the cancellation of a context.

## Appendix A. Example: the control plane under Air

The runtime has no `run` command yet, so the binary stops after the build.

```text
$ task controlplane:dev
task: [controlplane:dev] air -c .air.controlplane.toml
task: [go:build] cd cmd/konfidence && go build -trimpath -ldflags "-X main.version=dev" -o ".../bin/konfidence" .
running...
Error: unknown command "run" for "konfidence"
Process Exit with Code: 1
```
