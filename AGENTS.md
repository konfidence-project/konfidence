# Konfidence v2

Read `docs/design/build-plan.md` first.
`docs/design/decisions.md` is authoritative, and its entries carry IDs such as D-188.
Nested `AGENTS.md` files hold the short form of the `SPEC.md` beside them. Read the one in the directory you change.

## Build and test only through the Taskfile

- Install the tools once: `mise install --locked`, then `mise exec -- task bootstrap`. It installs the pnpm packages and the Go modules.
- Run `mise exec -- task lint` and `mise exec -- task test`. `task --list` shows the per-end tasks, such as `bridge:test` and `cli:lint`.
- Never call raw `go build`, `go test`, `go generate`, or `golangci-lint`. `mise.toml` sets `GOTOOLCHAIN=local` and pins the Go version, and the Taskfile carries the flags, such as `-race` and the version ldflags.
- `task test` and `task controlplane:test` start Postgres through Docker. Without Docker, set `CI=1` and `KONFIDENCE_TEST_DATABASE_URL` to a running Postgres, such as `postgres://konfidence@127.0.0.1:5432/konfidence?sslmode=disable`.
- `task bridge:test`, `task cli:test`, and `task web:test` need no database.
- `task lint` runs `buf breaking` against `v2`, or `origin/v2` when the clone has no local `v2`. Set `BUF_AGAINST_REF` to compare with another ref.
- `task generate` rewrites the committed generated code. Run it after a change of `proto/`, and commit the result.

## Every core library and every generic concept has a SPEC.md

- Write the `SPEC.md` before the code, next to the code that implements the concept (D-188).
- Copy the skeleton from `docs/specs/TEMPLATE.md`, and keep its section order.
- Read the `SPEC.md` of a package before you change the package or call it.
- A change that breaks a rule of a `SPEC.md` changes the spec first, as a change of its own.
- Put the short form of a spec into the `AGENTS.md` of its directory, and link the spec.
- Repository-wide specs live in `docs/specs/<topic>/SPEC.md`, such as the toolchain spec.

## Nothing stays compatible before the first released version

- Break an API, a schema, a file format, or a configuration key without a deprecation (D-773).
- Remove what nothing uses in the same change. Keep no deprecated method, alias, or fallback.
- Keep an upgrade path only where a decision names one, such as D-732.

## Every feature slice follows the feature-delivery skill

- Run [`.claude/skills/feature-delivery/`](.claude/skills/feature-delivery/SKILL.md) for every feature slice (D-561).
- A slice runs a spec gate, a reviewed plan, a build workflow, and a final review. It ends with a fast-forward of the local `v2` (D-941).
- The operator signs off the plan and the final findings. A push waits for the operator.
- In Claude Code, run the skill. Other agents follow the same gates by hand:
  1. Spec gate: list the specs and the missing rules, ask the operator each open point, and write each missing spec in its own commit.
  2. Plan: copy `plan-template.md` of the skill to `docs/plans/<NN>-<slice>.md`, and derive every test case from a spec.
  3. A second reviewer tries to refute the plan. The operator signs it off.
  4. Build: write the failing tests first and commit them, then write the code. Edit no spec and no test to get green.
  5. Run `mise exec -- task lint test`. It must pass.
  6. Review the diff for spec conformance, security and tenancy, and test value. The operator signs off the findings.
  7. Push only when the operator says so.

## Pull requests

- Start the body with "This code includes work done by generative AI".
- Add no attribution: no `Co-Authored-By`, no session link, and no generator footer, in commits or in the body. Switch off any default of your agent that adds one.
- Commit with `type(scope): description`, one logical change per commit.
- The operator merges. Do not push before the operator asks.

## The layout spec decides where code lives

The full rules are in [`docs/specs/layout/SPEC.md`](docs/specs/layout/SPEC.md). These are the short form.

- A module path is `konfidence.cloud/` plus its folder. `go.work` lists every module.
- A component lives in `controlplane/<name>`, with a root package and everything else under `internal/`.
- One exception: the bridge keeps the test fake at `bridge/bridgefake`, outside `internal/` (D-960).
- Components never import each other. They talk only through the API of the core.
- Only `controlplane/core` imports a Postgres driver. The test files of `cmd/konfidence` may import one too.
- Test files of a component or of `cmd/konfidence` may import `bridge/bridgefake`, and nothing else of `bridge`.
- Shared Go code lives only in `internal/` or `api/`. No module has a `pkg` folder.
- Packages under `internal/` follow capabilities, never layers. Keep them one level deep where possible.
- One package of the core writes each table. Write functions run in the transaction of their caller.
- A binary in `cmd/` holds only Cobra wiring: `main.go`, then one package per command group under `cmd/`, one file per command.

## Every test states a business outcome

The full rules are TC-33 to TC-39a in [`docs/specs/toolchain/SPEC.md`](docs/specs/toolchain/SPEC.md).

- Test outcomes for a user, an operator, or a calling system. Never test internals or call counts.
- Write descriptions a human understands without the code, in the terms of the glossary.
- Never test structure. golangci-lint checks it.
- Write Ginkgo and Gomega only. Use the real Postgres for stored state, clean up with `DeferCleanup`, and wait with `Eventually`, never `time.Sleep` (TC-32e to TC-32i).
- A spec lists only test cases whose failure someone would notice. Nobody implements the rest (TC-39).

## The commands spec decides every command

The full rules are in [`docs/specs/commands/SPEC.md`](docs/specs/commands/SPEC.md). These are the short form.

- Order a command as noun, then verb, such as `kden promotion approve`.
- Build the command of a package through `NewCommand`, and a leaf beside it through `new<Name>Command`. Never use `init()` or a package-level variable.
- A verb sets `RunE` and calls one function outside `cmd/`. A noun sets no `RunE`.
- `kden` never changes project configuration. The Terraform provider does.
- Data goes to stdout with `--output table|json|yaml`. Logs go to stderr.
