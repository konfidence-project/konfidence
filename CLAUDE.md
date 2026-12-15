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
