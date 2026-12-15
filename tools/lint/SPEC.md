# Lint analyzer specification

**Version:** 0.2.0 · **Status:** draft · **Decisions:** D-188, D-201, D-203, D-205, D-206, D-207
**Implementation plan:** `docs/design/build-plan.md`, phase 3

The module `tools/lint` holds the analyzers that turn spec rules into golangci-lint findings.
Engineers and AI agents read this spec before they add a rule, an analyzer, or an entry in `.golangci.yml`.
It also maps every structural rule of the other specs to the check that enforces it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `git.konfidence.cloud/tools/lint`. "The config" means the root `.golangci.yml`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Rule | One MUST or MUST NOT sentence of a spec that a machine can check. |
| Check | The thing that fails a change on a rule: a built-in linter setting or an analyzer. |
| Analyzer | A `go/analysis` analyzer in `tools/lint`, built into the linter binary as a module plugin. |
| Linter binary | The binary `custom-gcl` that `golangci-lint custom` builds from `.custom-gcl.yml`. |
| Finding | One message of a check, at one position in the code. |
| Constructor | A function under `cmd/` that returns `*cobra.Command`. |
| Suite file | The file `<package>_suite_test.go` that starts the Ginkgo suite of a package. |

## 3. A rule reaches CI through one config

```text
spec rule ── named in ──► table of section 4
                              │
          ┌── built-in check ─┴─ analyzer check ──┐
          ▼                                       ▼
   .golangci.yml settings              tools/lint/<analyzer>
          │                                       │ golangci-lint custom
          │                                       ▼
          └──────────► custom-gcl ◄──── .custom-gcl.yml
                          │ task lint
                          ▼
                     CI fails the change
```

## 4. Every structural rule has exactly one check

A spec rule MUST appear in this table before the config or an analyzer enforces it.
A rule without a row MUST NOT get a check.

| Rule | Check |
| --- | --- |
| layout §7: imports follow the module arrows | `depguard`, one rule per module |
| layout §7: only `controlplane/core` imports a Postgres driver or `database/sql` | `depguard` |
| layout §4: Go code sits only in the twelve top-level folders | analyzer `kdenlayout` |
| layout §5: a module path is the domain plus its folder | analyzer `kdenlayout` |
| layout §6: no `pkg` folder, and a binary module root holds only `main.go` | analyzer `kdenlayout` |
| layout §8: a package under `internal/` has a `SPEC.md` | analyzer `kdenlayout` |
| layout §9: `go.work` lists every module | analyzer `kdenlayout` |
| commands §4: a command name is one lowercase word | analyzer `kdencommand` |
| commands §10: constructor names and one constructor per file | analyzer `kdencommand` |
| commands §10: a parent adds only its immediate subcommands | analyzer `kdencommand` |
| commands §10: a verb sets `RunE`, a noun sets none | analyzer `kdencommand` |
| commands §11: every command sets `Short` | analyzer `kdencommand` |
| commands §11: a data verb of `kden` registers `--output` | analyzer `kdencommand` |
| commands §10: no `init()` and no package-level variable under `cmd/` | `gochecknoinits` and `gochecknoglobals`, scoped to `cmd/` |
| TC-23: `cmd/` holds no database access and no protocol handlers | `depguard`, scoped to `cmd/` |
| D-202: `kden` imports no configuration client | `depguard`, scoped to `kden/` and `cmd/kden/` |
| TC-30: Go tests use Ginkgo and Gomega | `depguard` denies other test libraries |
| TC-31: a package with tests has one suite file | analyzer `kdensuite` |
| TC-30: only the suite file imports `testing` | `depguard`, scoped to test files except suite files |

- A check SHOULD be a built-in linter setting when one exists. An analyzer covers what no setting reaches.
- An analyzer MUST NOT enforce a rule that a built-in setting already enforces.

## 5. Every finding names its spec section

```text
<spec> §<section>: <rule as one sentence>
```

- A finding MUST start with the spec and section of its rule, such as `commands §10: a noun sets no RunE`.
- A `depguard` deny entry MUST carry the same text in its `desc`.
- A finding MUST state the rule, not the code that broke it.
- A finding SHOULD name the fix when one exists, such as `move the leaf into its own file`.

## 6. People maintain the config by hand

- The config MUST be the only golangci-lint configuration of the repository (D-205).
- No tool MAY generate or rewrite the config.
- The config MUST set `relative-path-mode: gitroot`, so `files` globs match from the repository root.
- Every `depguard` rule and every `custom` linter entry MUST carry a comment that names its row of section 4.
- A change of the config MUST change section 4 in the same commit when it adds or drops a check.

## 7. The linter binary builds from local source

```yaml
version: v2.16.0
plugins:
  - module: git.konfidence.cloud/tools/lint
    path: ./tools/lint
```

- `.custom-gcl.yml` MUST pin the golangci-lint version that `mise.toml` pins.
- A plugin MUST come from `path`, never from a Go proxy. The vanity domain serves no module proxy.
- `task lint` MUST build the linter binary when `tools/lint` or `.custom-gcl.yml` changed, then run it.
- The linter binary MUST NOT enter the repository. `.gitignore` lists it.

## 8. The module registers one plugin per analyzer

```go
package lint

func init() {
	register.Plugin("kdencommand", command.New)
	register.Plugin("kdensuite", suite.New)
	register.Plugin("kdenlayout", layout.New)
}
```

```text
tools/lint/
├── go.mod          module git.konfidence.cloud/tools/lint
├── plugin.go       registers every analyzer
├── command/        analyzer kdencommand
├── suite/          analyzer kdensuite
└── layout/         analyzer kdenlayout
```

- Each analyzer MUST live in a package of its own, named after its subject.
- Each analyzer name MUST start with `kden`, so findings never clash with a built-in linter.
- `plugin.go` MAY use `init()`, because `register.Plugin` needs it. The `cmd/` rule of section 4 does not reach `tools/`.
- An analyzer MUST NOT import a module of the repository (layout §7).
- An analyzer MUST declare `register.LoadModeTypesInfo` when it resolves a type or a package path.

## 9. kdencommand checks the code shape of commands

The analyzer runs on packages under `cmd/<binary>/cmd/`.
It decides noun or verb from the constructor: a constructor that calls `AddCommand` on its command builds a noun.

| Finding | Rule |
| --- | --- |
| `commands §4: a command name is one lowercase word without a hyphen` | The first word of `Use` matches `^[a-z0-9]+$`. |
| `commands §10: the command of a package is built by NewCommand` | A package has exactly one exported constructor, named `NewCommand`. |
| `commands §10: a leaf is built by new<Name>Command in a file of its own` | Every other constructor is unexported, matches `^new[A-Z][A-Za-z0-9]*Command$`, and shares no file with another constructor. |
| `commands §10: a parent adds only its immediate subcommands` | Each `AddCommand` argument is a call to `NewCommand` of a direct child package, or to a constructor of the same package. |
| `commands §10: a verb sets RunE` | A verb sets `RunE` and sets neither `Run` nor `PersistentRun`. |
| `commands §10: a noun sets no RunE` | A noun sets neither `RunE` nor `Run`. |
| `commands §11: every command sets Short` | The `cobra.Command` literal sets `Short` to a non-empty string. |
| `commands §11: a data verb registers --output` | A `kden` verb named `list`, `get`, or `diff` registers a flag named `output`. |

- The analyzer MUST report a constructor that it cannot read, such as one that builds the command in a helper.
- The analyzer MUST NOT report code outside `cmd/<binary>/cmd/`.

## 10. kdensuite checks the shape of Go test packages

| Finding | Rule |
| --- | --- |
| `toolchain TC-31: a package has one suite file` | Exactly one test file per package declares a function `Test<Name>(*testing.T)`. |
| `toolchain TC-31: the suite file is named <package>_suite_test.go` | That function sits in the file `<package>_suite_test.go`. |
| `toolchain TC-31: the suite file starts Ginkgo` | That function calls `RegisterFailHandler(Fail)` and `RunSpecs`. |

- The analyzer MUST run only on test files.
- The analyzer MUST NOT read test descriptions. TC-33 to TC-36 and TC-38 stay with the reviewer.

## 11. kdenlayout checks where code lives

The analyzer runs on every package. It finds the repository root as the folder that holds `go.work`.

| Finding | Rule | Runs on |
| --- | --- | --- |
| `layout §4: Go code sits in a known top-level folder` | The first folder of the package is one of the twelve. | every package |
| `layout §5: a module path is the domain plus its folder` | The package path equals `git.konfidence.cloud/` plus its folder. | every package |
| `layout §6: no module has a pkg folder` | No folder of the package path is named `pkg`. | every package |
| `layout §6: a binary module root holds only main.go` | A package `cmd/<binary>` has the one Go file `main.go`. | binary roots |
| `layout §8: shared code needs a SPEC.md` | The folder of a package under `internal/` holds `SPEC.md`. | `internal/` packages |
| `layout §9: go.work lists every module` | Every `go.mod` below the root appears in a `use` line of `go.work`. | `git.konfidence.cloud/tools/lint` |
| `layout §4: Go code sits in a known top-level folder` | No `go.mod` sits outside the twelve folders. | `git.konfidence.cloud/tools/lint` |

- The analyzer MUST run each whole-repository check on one package only, so a finding appears once.
- The analyzer MUST skip `testdata/` folders and folders that start with `.` or `_`, as the Go tool does.
- The analyzer MAY read the file system, but only below the repository root.

## 12. Conformance is tested against example packages

- Each analyzer MUST have a Ginkgo suite that runs `analysistest.Run` with `GinkgoT()` on packages under `testdata/`.
- A testdata package MUST look like a real command or a real test package, such as `kden promotion approve`.
- Each finding of sections 9 to 11 MUST have one testdata case that triggers it and one that passes.
- A test description MUST state what an engineer gets, such as "a noun with RunE fails the lint".
- `task lint` MUST pass on the repository itself before an analyzer change merges.

## 13. A check changes safely in these steps

| Change | Safe in one commit | How |
| --- | --- | --- |
| Add a check | yes, when the repository already passes | Add the row of section 4, then the config entry or the analyzer. |
| Add a check the repository fails | no | Fix the code first, then add the check. |
| Tighten a finding | yes, when the repository already passes | Change the spec rule first, as a change of its own. |
| Drop a check | yes | Drop the row of section 4 and the config entry in one commit. |
| Rename an analyzer | yes | Change `register.Plugin`, the config, and section 4 together. |

## 14. Version 0.2.0 does not cover these cases

- Stale `kdenlayout` findings. golangci-lint may cache a finding until a Go file of the package changes. TODO(kden-maintainer): verify, and clear the cache in `task lint` if so. CI starts with an empty cache.
- The proto package of the configuration services. Section 4 names the `depguard` rule for D-202, but the package path is open.
- A check of test descriptions against TC-35, such as rejecting Go identifiers in `It` texts.
- TC-22: a verb calls one function outside `cmd/`. A reviewer checks it.
- Generated code. The config excludes it, and section 4 has no row for it.

## Appendix A. Example: a noun with RunE fails the lint

```go
// cmd/kden/cmd/promotion/promotion.go
func NewCommand(deps Deps) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "promotion",
		Short: "Start, follow, and decide promotions",
		RunE:  func(*cobra.Command, []string) error { return nil },
	}
	cmd.AddCommand(newApproveCommand(deps))
	return cmd
}
```

```text
cmd/kden/cmd/promotion/promotion.go:6:3: commands §10: a noun sets no RunE (kdencommand)
```

The repository has no command code yet. Replace this example with real code once the bootstrap lands.
