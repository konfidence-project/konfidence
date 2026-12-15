# Toolchain spec for the v2 branch

This spec fixes the tools that build, test, generate, and run Konfidence v2.
It is for engineers and agents who add code to the branch `v2`.
Each requirement has an ID and a check that decides whether it holds.

## Each tool has one job

| Tool | Job |
|------|-----|
| mise | Installs and pins every other tool. That covers Go and Node too. |
| Task | Runs every build, test, lint, generate, and dev command. |
| Cobra | Parses the command line of every binary. |
| Ginkgo with Gomega | Runs every Go test. |
| Air | Rebuilds and restarts the core and the bridge on a change. |
| Vite | Builds and serves the UI in `platforms/web` (D-161). |
| buf | Lints the protobuf schema and generates Go and TypeScript code. |

Phase 2 of the build plan fixes the directory layout.
This spec names a path only where a decision already fixed it.

## The tool manager mise pins every tool

- TC-01: `mise.toml` at the repository root lists every tool with an exact version.
- TC-02: No task calls a tool that `mise.toml` does not pin.
- TC-03: A new tool version is at least 7 days old, like the Dependabot cooldown of v1.

Check: on a clean machine, `mise install` followed by `task build` succeeds.

## Task runs every command

- TC-10: `Taskfile.yml` at the repository root is the only entry point for build, test, lint, generate, and dev.
- TC-11: The tasks `build`, `test`, `lint`, `generate`, and `dev` exist at the root and cover every end.
- TC-12: Each end has its own namespace: `core:`, `bridge:`, `cli:`, and `web:`.
- TC-13: Each namespace builds and tests its end without building another end (D-159).

Check: `task --list` shows every task of TC-11 and TC-12.
Check: `task bridge:build` succeeds in a tree without the core's sources.

## The cmd directory holds only command wiring

- TC-20: Every binary uses Cobra.
- TC-21: Each command lives in a file of its own under `cmd/<binary>/`.
- TC-22: A command file defines the command, reads flags and configuration, and calls one function outside `cmd/`.
- TC-23: `cmd/` holds no business logic, no database access, and no protocol handlers.

Check: a lint rule rejects imports of database, gRPC server, and domain packages under `cmd/` (Q-277).

## Ginkgo runs every Go test

- TC-30: Every Go test uses Ginkgo v2 and Gomega.
- TC-31: Each Go package with tests has one suite file.
- TC-32: `task test` runs every Go suite through the Ginkgo CLI.

Check: `task test` reports every suite, and the repository holds no Go test without Ginkgo.

## Air reloads the Go ends during development

- TC-40: The core and the bridge each have their own Air configuration.
- TC-41: `task dev` starts the core and the bridge under Air, and the UI under Vite.
- TC-42: The bridge under `task dev` runs the fake engine adapter (D-160).

Check: a change to a Go file of the core restarts the core, and the bridge keeps running.

## Vite builds the UI

- TC-50: The UI builds with Vite and React and renders in the browser only (D-161).
- TC-51: The Vite dev server forwards API calls to the core.

Check: `task web:build` produces static files, and `task dev` serves the UI with live API calls.

## The buf CLI owns the schema and the generated code

- TC-60: `buf.yaml` uses config version v2 and lints every protobuf file.
- TC-61: `buf.gen.yaml` generates Go messages, connect-go handlers, and TypeScript types for the UI (D-162, D-165).
- TC-62: Every code generator runs at a pinned version. Q-278 decides where the generators run.
- TC-63: `task lint` runs `buf breaking` against the branch `v2` (D-128).
- TC-64: connect-go serves the UI and every public API service (D-165). Q-280 decides the bridge API and the internal API.

Check: `task generate` followed by `git diff --exit-code` passes on a clean tree.

## Open questions decide the rest of the toolchain

| ID | Question |
|----|----------|
| Q-274 | Does the UI use pnpm or npm? |
| Q-275 | Ginkgo runs Go only. Which tool tests the UI? |
| Q-276 | Does the repository commit generated code, or does every build generate it? |
| Q-277 | Does golangci-lint enforce the import rule of TC-23? |
| Q-278 | Do buf plugins run locally through mise, or remotely on the Buf Schema Registry? |
| Q-279 | Which tool starts the local Postgres and the local cluster for `task dev`? |
