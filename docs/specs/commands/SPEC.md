# Command tree specification

**Version:** 0.10.0 · **Status:** draft · **Decisions:** D-176, D-183, D-192 to D-203, D-234 to D-236, D-333, D-430, D-446. Also D-486, D-602, D-603, D-605, D-666, D-960, D-895, D-908, D-1200
**Implementation plan:** `docs/design/build-plan.md`, phase 2

This spec fixes the commands, the grammar, and the code shape of every Konfidence binary.
Engineers, reviewers, and AI agents read it before they add or change a command.
The layout spec fixes where command code lives (D-194).

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"A binary" means `konfidence`, `konfidence-bridge`, `konfidence-bridge-fake`, `konfidence-adapter-<engine>`, or `kden`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Command | One node of a Cobra tree. |
| Noun | A command that only groups verbs, such as `promotion`. |
| Verb | A command that runs an action, such as `approve`. |
| Data verb | A verb named `list`, `get`, `diff`, or `status`, in any binary. It prints records and takes `--output` (D-236). |
| User operation | An action of a person or a CI job on releases, promotions, gates, or transfers (D-193). |
| Project configuration | Projects, applications, rings, landscape groups, landscapes, grants, roles, and values (D-235). |
| Configuration file | The YAML file of a `konfidence` process. The runtime spec defines it. |
| Context | A named target of `kden`: a control plane or the bridge of a landscape (D-199). |
| Control-plane context | A context that points at the public port of a control plane. |
| Landscape context | A context that reaches a bridge through the Kubernetes API of its landscape (D-200). |

## 3. kden reaches both sides through its current context

```text
kden ── control-plane context ── HTTPS ─────────────────────► public port of the core
kden ── landscape context ── kubeconfig ──► Kubernetes API ── port-forward ──► bridge API on localhost
CI   ── kden in a CI job ── token ──────────────────────────► public port of the core
```

## 4. Every command follows one grammar

```abnf
invocation = binary *( SP noun ) SP verb *( SP argument ) *( SP flag )
binary     = "konfidence" / "konfidence-bridge" / "konfidence-bridge-fake" / "konfidence-adapter-" engine / "kden"
noun       = 1*( LOWER / DIGIT )
verb       = 1*( LOWER / DIGIT )
```

- A command MUST order noun before verb (D-192).
- A noun and a verb MUST each be one lowercase word without a hyphen.
- A verb MAY sit at the root when no noun fits: `run`, `enrol`, `login`, `logout`, `serve`, `version`, and `completion`.

## 5. konfidence runs the control plane

| Command | Action | Decision |
| --- | --- | --- |
| `run <component>...` | Start the named components, or every component with `all`. | D-178, D-183 |
| `schema migrate` | Change the database schema, as a job of its own. | D-195, D-234 |
| `schema status` | Show the applied and the pending migrations. | D-195, D-234 |
| `signer keys init` | Create the signer KEK and the root files of an installation (signer spec §6.1). | D-198, D-895 |
| `signer keys rotate-root` | Create the files of the next root. The operator adds them to `signer.root.nextFiles`. | D-908 |
| `config validate` | Check the configuration file. | D-223, D-231 |
| `config defaults` | Print every section of the configuration file with its defaults. | D-223 |
| `superadmin invite` | Print a setup link for the first superadmin. | D-486, D-603 |
| `superadmin reset <email>` | Print a link that adds a passkey to a superadmin. | D-605, D-658 |
| `version`, `completion <shell>` | Print the version, or a shell completion script. | none |

- `run` MUST reject an unknown component name before it starts any component.
- The core MUST NOT migrate the schema on start (D-195).
- `run`, `schema migrate`, `schema status`, `config validate`, `superadmin invite`, and `superadmin reset` MUST read the configuration file named by `--config`.
- `signer keys init` and `signer keys rotate-root` MUST read it too, for the paths of `signer.kek` and `signer.root`.
- M2b builds both `signer keys` commands (D-1200).
- `--config` MUST default to `/etc/konfidence/config.yaml`.

`superadmin invite` creates a link row that every core replica accepts (D-603):

- It MUST read `core.database.url` through `LoadSection` and `publicURL` through `LoadPublicURL` (runtime spec §11.2).
- It MUST start no component and open no port. It needs a database that holds every migration.
- It MUST print only the URL `<publicURL>/setup#<token>` and a line break to stdout.
- It MUST print the time of expiry, 24 hours ahead, to stderr.
- It MUST exit with 1 and print `a superadmin exists` to stderr once a superadmin exists. Further superadmins join through the UI (D-647).
- It MUST exit with 1 while `publicURL` is empty, with an error that names the key.
- Each run MUST create a new link. Earlier links stay valid until they expire or a setup finishes.

`superadmin reset <email>` creates a reset link for one superadmin (D-658):

- It MUST follow the rules of `superadmin invite` for its configuration, its output, and its expiry of 24 hours.
- It MUST print only the URL `<publicURL>/reset#<token>` and a line break to stdout.
- It MUST exit with 1 and print `no superadmin has this address` to stderr for an unknown address.
- Each run MUST end the earlier reset link of the same superadmin (D-648).
- It MUST log `reset link created` with the account ID to stderr, and neither the address nor the token (D-666).

## 6. konfidence-bridge runs on a landscape

| Command | Action | Decision |
| --- | --- | --- |
| `run` | Enrol on the first start, sync, and start the adapters. | D-038, D-190, D-196 |
| `enrol` | Enrol without a network path. | D-196 |
| `version` | Print the version. | none |

- The bridge MUST NOT offer offline transfers or attestation exports. `kden` owns them (D-197).

## 6a. konfidence-bridge-fake drives one fake landscape for tests

| Command | Action | Decision |
| --- | --- | --- |
| `enrol --core <address> --code <code> [--mode <mode>] [--ca <file>]` | Call `Enrol` once, and pin the keyset chain on success. | D-960, D-964, D-968 |
| `login` | Call `Challenge` and `Authenticate` once each. | D-959, D-960 |
| `grant report --file <file>` | Sign the decisions of the file and call `ReportGrants` once. | D-960, D-962 |
| `status` | Show the landscape ID, the fingerprint, the pins, the token, and the last call. | D-960 |
| `version` | Print the version. | none |

- Every command except `version` MUST take `--state <folder>`. One folder stands for one landscape.
- A command MUST exit with 1 when a call fails, and print the last call to stderr.
- `status` is a data verb and takes `--output` (section 9).
- The bridge fake spec in `bridge/bridgefake/SPEC.md` fixes the steps and the state folder.

## 7. An adapter only serves its bridge

| Command | Action | Decision |
| --- | --- | --- |
| `run --config <file>` | Watch `Slot` resources and serve health and metrics. The leader of the bridge starts it. | D-333, D-340, D-346 |
| `version` | Print the version. | none |

## 8. kden runs user operations and shows project configuration

| Command | Context | Action |
| --- | --- | --- |
| `login`, `logout` | control plane | Log in through the browser with PKCE (D-142), or log out. |
| `context list`, `context use <name>` | none | Show or switch the current context. |
| `application list`, `application get <app>` | control plane | Show applications. |
| `release list`, `release get <release>`, `release diff <a> <b>` | control plane | Show releases and their differences. |
| `promotion start <app> <release>` | control plane | Start a promotion. |
| `promotion list`, `promotion get <id>` | control plane | Show promotions. |
| `promotion approve <id>`, `promotion reject <id>` | control plane | Decide a manual approval (D-051). |
| `gate set <promotion> <gate> --payload <file>` | control plane | Report a gate result (D-051). |
| `landscape list`, `landscape get <landscape>` | control plane | Show landscapes and what runs on them. |
| `ring list`, `ring get <ring>` | control plane | Show rings, read-only. |
| `group list`, `group get <group>` | control plane | Show landscape groups, read-only. |
| `grant list`, `grant get <grant>` | control plane | Show grants, read-only. |
| `offline export <landscape> --to <dir>` | control plane | Write an offline archive (D-021). |
| `attestation import <file>` | control plane | Read an offline attestation (D-112). |
| `offline import <archive>` | landscape | Apply an offline archive on the landscape. |
| `attestation export` | landscape | Write the signed attestation to a file (R-042). |
| `version`, `completion <shell>` | none | Print the version, or a shell completion script. |

- `kden` MUST NOT change project configuration. Changes go through the Terraform provider (D-193).
- A command MUST fail before any call when the current context has the wrong kind.
- `attestation export` MUST let the operator add and redact information before it writes the file (R-043).

## 9. Every binary prints data to stdout and logs to stderr

- A data verb MUST accept `--output` with the values `table`, `json`, and `yaml`. The default is `table` (D-236).
- JSON and YAML output MUST stay stable across minor versions. A field MAY be added, never renamed or removed.
- Logs and progress MUST go to stderr.
- A binary MUST exit with 0 on success and with a non-zero code on failure.

## 10. Command code stays wiring only

```go
func NewCommand(d deps.Deps) *cobra.Command        // the command a package stands for
func newApproveCommand(d deps.Deps) *cobra.Command // a leaf in the same package
```

- Each binary MUST define `Deps` in the package `cmd/<binary>/cmd/deps`. The root and every command package import it.
- `Deps` holds the output streams, the configuration, and the clients that a verb hands to code outside `cmd/`.
- The command a package stands for MUST be built by `NewCommand` (D-201).
- A leaf command in the same package MUST be built by `new<Name>Command` in a file of its own.
- A parent MUST call `NewCommand` of a child package, or `new<Name>Command` of a leaf in its own package.
- A command MUST NOT use `init()` or a package-level variable.
- A parent MUST add only its immediate subcommands (D-194).
- Every command MUST set `Short`.
- A verb MUST set `RunE`, read its flags, and call one function outside `cmd/` (TC-22).
- A noun MUST NOT set `RunE`.

## 11. Conformance is checked by golangci-lint

| Violation | Fails in |
| --- | --- |
| a command name against section 4 | golangci-lint |
| a verb without `RunE`, a noun with `RunE` | golangci-lint |
| a command without `Short` | golangci-lint |
| a data verb without `--output` | golangci-lint |
| `init()` or a package-level variable under `cmd/` | golangci-lint |
| a call of an RPC that changes configuration in `kden` | review (D-446) |

No test checks the structure of a command tree (D-203).

## 12. A command changes safely in these steps

| Change | Safe in one release | How |
| --- | --- | --- |
| add a command or a flag | yes | add it with `Short` and a test |
| rename a command | no | keep the old name as an alias for one minor version |
| remove a flag | no | mark it deprecated for one minor version |
| change JSON or YAML output | only additions | add fields, and never rename or remove one |

## 13. Version 0.8.1 does not cover these cases

- An invite of a further superadmin by command. `superadmin invite` refuses once a superadmin exists.
- The flags of each verb beyond those named in section 8.
- Exit codes beyond zero and non-zero.
- How an offline enrolment travels and how the bridge is configured. The bridge spec covers both (D-357).

## Appendix A. Example: one promotion from CI and from a person

The repository holds no code yet, so the example shows calls, not code.

```console
$ kden context use prod-eu
$ kden promotion start checkout-api 1.4.2 --output json
$ kden gate set 7f3c integration-tests --payload result.json
$ kden promotion approve 7f3c
```
