# Toolchain spec for the v2 branch

This spec fixes the tools that build, test, generate, and run Konfidence v2.
It is for engineers and agents who add code to the branch `v2`.
Each requirement has an ID and a check that decides whether it holds.

## Each tool has one job

| Tool | Job |
|------|-----|
| mise | Installs and pins every other tool. That covers Go and Node too, but not Docker. |
| Task | Runs every build, test, lint, generate, and dev command. |
| Cobra | Parses the command line of every binary. |
| Ginkgo with Gomega | Runs every Go test. |
| Vitest | Runs every UI test. |
| golangci-lint | Lints Go code and enforces the import rules of `cmd/`. |
| Air | Rebuilds and restarts the core and the bridge on a change. |
| Docker Compose | Runs the local Postgres. |
| kind | Runs the local cluster for the Flux and Argo CD adapters. |
| Vite | Builds and serves the UI in `platforms/web` (D-161). |
| pnpm | Installs the packages of the UI. |
| buf | Lints the protobuf schema and generates Go and TypeScript code. |
| Vanguard | Serves REST paths on the public port (D-171). |

Phase 2 of the build plan fixes the directory layout.
This spec names a path only where a decision already fixed it.

## The tool manager mise pins every tool

- TC-01: `mise.toml` at the repository root lists every tool with an exact version. Docker is the one exception (TC-70).
- TC-02: No task calls a tool that `mise.toml` does not pin.
- TC-03: A new tool version is at least 7 days old, like the Dependabot cooldown of v1.

Check: on a clean machine, `mise install` followed by `task build` succeeds.

## Task runs every command

- TC-10: `Taskfile.yml` at the repository root is the only entry point for build, test, lint, generate, and dev.
- TC-11: The tasks `build`, `test`, `lint`, `generate`, and `dev` exist at the root and cover every end.
- TC-12: Each end has its own namespace: `controlplane:`, `bridge:`, `cli:`, and `web:`. The bridge namespace covers the adapters.
- TC-13: Each namespace builds and tests its end from the full repository, without building another end (D-159, D-217).
- TC-14: No end needs to build from a tree that lacks the other ends, because `go.work` lists every module (D-217).

Check: `task --list` shows every task of TC-11 and TC-12.
Check: `task bridge:build` succeeds in a tree without the core's sources.

## The cmd directory holds only command wiring

- TC-20: Every binary uses Cobra.
- TC-21: Each command lives in a file of its own under `cmd/<binary>/cmd/`, nested as the layout spec says (D-194).
- TC-22: A command file defines the command, reads flags and configuration, and calls one function outside `cmd/`.
- TC-23: `cmd/` holds no business logic, no database access, and no protocol handlers.
- TC-24: `task lint` runs a golangci-lint binary that `golangci-lint custom` builds with the analyzers of `tools/lint` (D-206).
- TC-25: One hand-written `.golangci.yml` at the repository root holds every rule. Each message names its spec section (D-205).

Check: golangci-lint rejects imports of database, gRPC server, and domain packages under `cmd/` (D-166).

## Ginkgo runs every Go test

- TC-30: Every Go test uses Ginkgo v2 and Gomega.
- TC-31: Each Go package with tests has one suite file.
- TC-32: `task test` runs every Go suite through the Ginkgo CLI.

Check: `task test` reports every suite, and the repository holds no Go test without Ginkgo.

## Every test states a business outcome

These rules hold for Go tests and UI tests alike (D-204).

- TC-33: A test checks an outcome that a user, an operator, or a calling system cares about.
- TC-34: A human understands every test description without reading the code.
- TC-35: A description uses the terms of the glossary, never a function, type, or field name.
- TC-36: A test asserts what the boundary shows: output, exit code, API response, stored state, or a sent message.
- TC-37: No test checks structure, wiring, or call counts. golangci-lint checks structure (D-203).
- TC-38: Test data looks like real use, such as `checkout-api` going from 1.4.1 to 1.4.2.

Check: a reviewer reads only the descriptions of a suite and can state what the product does.

## Air reloads the Go ends during development

- TC-40: The core and the bridge each have their own Air configuration.
- TC-41: `task dev` starts Postgres, then the core and the bridge under Air, and the UI under Vite.
- TC-42: The bridge under `task dev` runs the fake engine adapter (D-160).

Check: a change to a Go file of the core restarts the core, and the bridge keeps running.

## Vite builds the UI

- TC-50: The UI builds with Vite and React and renders in the browser only (D-161).
- TC-51: The Vite dev server forwards API calls to the core.
- TC-52: pnpm installs the packages of the UI from a committed lockfile.
- TC-53: Every UI test uses Vitest, and `task web:test` runs them.

Check: `task web:build` produces static files, and `task dev` serves the UI with live API calls.

## The buf CLI owns the schema and the generated code

- TC-60: `buf.yaml` uses config version v2 and lints every protobuf file.
- TC-61: `buf.gen.yaml` generates Go messages, connect-go v2 code, and TypeScript types for the UI (D-165, D-170).
- TC-62: Every code generator runs locally at the version that mise pins. No build runs a remote plugin.
- TC-63: `task lint` runs `buf breaking` against the branch `v2` (D-128).
- TC-64: connect-go v2 serves every API. The public API, the bridge API, and the internal API each listen on a port of their own (D-170, D-172).
- TC-65: The repository commits generated code.
- TC-66: Every method of the public API carries a `google.api.http` annotation, and Vanguard serves it as REST (D-171).
- TC-67: `buf.lock` pins `buf.build/googleapis/googleapis` by commit and digest (D-173).

Check: `task generate` followed by `git diff --exit-code` passes on a clean tree.

## Docker runs Postgres and the local cluster

- TC-70: The machine provides Docker. mise does not install it (D-168).
- TC-71: `compose.yaml` at the repository root runs Postgres from an image pinned by digest.
- TC-72: Each checkout runs its own Postgres with its own host port, so worktrees run side by side.
- TC-73: kind runs the local cluster for the Flux and Argo CD adapters (D-168).
- TC-74: `task dev` starts no cluster while the bridge runs the fake engine adapter (D-160).

Check: two worktrees run `task dev` at the same time, and each reaches only its own Postgres.
Check: one task creates a kind cluster, and one task deletes it again.
