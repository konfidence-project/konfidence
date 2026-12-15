# Konfidence v2

Read `docs/design/build-plan.md` first.
`docs/design/decisions.md` is authoritative, and its entries carry IDs such as D-188.

## Every core library and every generic concept has a SPEC.md

- Write the `SPEC.md` before the code, next to the code that implements the concept (D-188).
- Copy the skeleton from `docs/specs/TEMPLATE.md`, and keep its section order.
- Read the `SPEC.md` of a package before you change the package or call it.
- A change that breaks a rule of a `SPEC.md` changes the spec first, as a change of its own.
- Put the short form of a spec into the `CLAUDE.md` of its directory, and link the spec.
- Repository-wide specs live in `docs/specs/<topic>/SPEC.md`, such as the toolchain spec.

## The layout spec decides where code lives

The full rules are in [`docs/specs/layout/SPEC.md`](docs/specs/layout/SPEC.md). These are the short form.

- A module path is `git.konfidence.cloud/` plus its folder. `go.work` lists every module.
- A component lives in `controlplane/<name>`, with a root package and everything else under `internal/`.
- Components never import each other. They talk only through the API of the core.
- Only `controlplane/core` imports a Postgres driver.
- Shared Go code lives only in `internal/` or `api/`. No module has a `pkg` folder.
- A binary in `cmd/` holds only Cobra wiring: `main.go`, then one package per command group under `cmd/`, one file per command.
