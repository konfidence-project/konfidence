# Bridge fake specification

**Version:** 0.2.0 · **Status:** draft · **Decisions:** D-001, D-160, D-336, D-457, D-773, D-959 to D-962, D-964, D-965, D-968. Also D-970 to D-972
**Implementation plan:** none yet

The bridge fake speaks the bridge protocol as one bridge of one landscape, without a cluster.
Tests of the control plane drive it step by step, in Go or through the binary `konfidence-bridge-fake` as a black box.
Engineers and AI agents read this spec before they test the bridge port or extend the fake.
The package `konfidence.cloud/bridge/bridgefake` and the module `konfidence.cloud/cmd/konfidence-bridge-fake` implement it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means the package `bridgefake` and the binary `konfidence-bridge-fake`.
"A test" means a test of the control plane, in Go or as a black box against the binary.
"The protocol spec" means `docs/specs/bridge-protocol/SPEC.md`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Fake | One instance of the bridge fake. It stands for the bridge of one landscape (D-960). |
| State folder | The folder that holds everything a fake keeps between two steps. |
| Step | One action that a test asks of the fake. It makes the calls it names once. |
| Last call | The method, the Connect code, the reason, and the details of the newest call of a fake. |

## 3. A test drives every step, and the fake makes the calls

```text
test ── IssueEnrolmentCode (public API) ─────────────────► one-time code
test ── enrol --code --mode ──► fake ── Enrol ──────────► core: failed_precondition, kept as last call
test ── status ──► fake ──► fingerprint of the bridge key
test ── ConfirmEnrolment, ApproveEnrolment (public API) ─► landscape ENROLLED
test ── enrol again ──► fake ── Enrol ──────────────────► landscape ID, keyset chain ──► fake verifies and pins
test ── login ──► fake ── Challenge, Authenticate ───────► token for one hour
test ── grant report --file ──► fake ── ReportGrants ───► core records the decisions
test ── status ──► fake ──► landscape ID, pins, token, report number, last call
```

## 4. One step makes its calls once, and nothing runs in between

- Tests MUST orchestrate every step (D-960). The fake MUST NOT run anything in the background.
- The fake MUST NOT retry a call, renew a token, or send a heartbeat on its own.
- A step MUST make the calls it names once each, in the order of the protocol spec.
- A step MUST record its last call, also when the call fails.
- A step MUST return an error for every code except `OK`. The last call then holds the code, the reason, and the details.
- One fake MUST stand for exactly one landscape. A test that needs two landscapes runs two fakes (D-960).

## 5. The Go package offers one method per step

```go
package bridgefake // konfidence.cloud/bridge/bridgefake

// Open loads the fake from its state folder. It creates the folder and a new bridge key on first use.
func Open(dir string) (*Fake, error)

// Enrol calls Enrol once. On success it verifies and pins the keyset chain of the answer.
func (f *Fake) Enrol(ctx context.Context, core Core, code string, mode Mode) error

// Login calls Challenge and Authenticate once each, and keeps the token.
func (f *Fake) Login(ctx context.Context) error

// ReportGrants signs the full set of decisions with the next number and calls ReportGrants once.
func (f *Fake) ReportGrants(ctx context.Context, grants Grants) error

// Status returns what the fake holds and its last call.
func (f *Fake) Status() Status

// Core names the bridge port of the core under test.
type Core struct {
	Address string // host and port of the bridge port
	CAFile  string // a CA to trust besides the system pool, empty for none
}

// Mode is the connection mode that the fake sends: "online", "airgapped", or "offline".
type Mode string

// Grants is the spec.grants list of a LandscapePolicy (bridge spec §12).
type Grants struct {
	EveryProject bool
	Decisions    map[string]Decision // project ID to "approved" or "refused"
}

// Status is the record that a test reads after a step.
type Status struct {
	LandscapeID    string    // empty until Enrol succeeds
	Fingerprint    string    // 64 lowercase hex digits of the bridge key
	KeysetNumber   uint64    // the newest pinned keyset, 0 before enrolment
	TokenExpiresAt time.Time // zero without a token
	ReportNumber   uint64    // the number of the newest report sent
	LastCall       Call
}

// Call is the result of the newest call of the fake.
type Call struct {
	Method  string
	Code    string            // the Connect code, "ok" on success
	Reason  string            // the reason of the error details, empty without one
	Details map[string]string // further error details, such as both modes
}
```

- `Open` MUST create the bridge key with ML-DSA-65 from `crypto/rand`, as the bridge does (bridge spec §6).
- `Enrol` MUST keep the address of the core in the state folder. `Login` and `ReportGrants` use it.
- `Login` MUST sign the proof with the bridge key and the audience of the protocol spec §8.
- `ReportGrants` MUST raise the report number by one per call, also when the call fails.
- `ReportGrants` MUST send the decisions sorted by project ID (protocol spec §9a).

## 6. The state folder keeps one landscape between steps

- The state folder MUST hold one file with mode `0600`.
- That file MUST hold the bridge key, the core address, and the landscape ID.
- It MUST also hold the pins, the token, and the report number.
- Two fakes MUST use two state folders.
- A fresh folder with a code that another fake bound acts as a second bridge with another key.
- The format of the file MAY change in any version. Nothing outside the fake reads it (D-773).

## 7. The fake pins the keyset chain as the bridge does

- After a successful `Enrol`, the fake MUST verify the keyset chain from keyset 1 upward (D-968).
- It MUST verify with the keyset packages of the bridge (bridge spec §7). The fake then fails where the bridge fails.
- It MUST pin the roots of keyset 1, then keep the roots and the number of the newest keyset (D-001).
- A chain that fails MUST fail the step. The fake then stores no landscape ID.
- The fake takes no fingerprint of the control plane, as the bridge takes none (D-972).

## 8. The binary exposes every step as a command

| Command | Step |
| --- | --- |
| `enrol --core <address> --code <code> [--mode <mode>] [--ca <file>]` | `Enrol`, with `online` as the default mode |
| `login` | `Login` |
| `grant report --file <file>` | `ReportGrants` |
| `status [--output table\|json\|yaml]` | `Status` |
| `version` | none |

- Every command except `version` MUST take `--state <folder>`.
- A command MUST exit with 0 when its calls succeeded, and with 1 otherwise.
- A failed command MUST print the last call to stderr in one line.
- `status --output json` MUST print the fields of `Status` in lower camel case. Tests read it.
- The file of `grant report` MUST hold the `spec.grants` list of a `LandscapePolicy` in YAML (bridge spec §12).
- The binary MUST hold only Cobra wiring and call the package (commands spec §10).

```console
$ konfidence-bridge-fake enrol --state ./lsc-a --core 127.0.0.1:8444 --code "$CODE"
failed_precondition: Enrol
$ konfidence-bridge-fake status --state ./lsc-a --output json
{"landscapeId":"","fingerprint":"3f9a…","keysetNumber":0,"reportNumber":0,"lastCall":{"method":"Enrol","code":"failed_precondition"}}
```

## 9. A test creates each fault through a step

| Fault | How a test creates it |
| --- | --- |
| A bridge with another mode | `enrol --mode airgapped` against an online landscape |
| A second bridge with a bound code | `enrol` from a second state folder with the same code |
| A wrong fingerprint | the test confirms another value than `status` shows |
| An enrolment that waits | `enrol` before the confirmation or the approval |
| A project of another organisation | an entry with that project ID in the file of `grant report` |
| A refusal | an entry with `decision: refused` in the file of `grant report` |
| A refusal beside the every-project entry | both entries in one file of `grant report` (D-970) |
| The end of the every-project entry | a second `grant report` whose file lacks that entry (D-971) |

- D-336 rejected faults that a test injects through an API of the fake adapter.
- That rejection does not reach the bridge fake. The fake has no API of its own, and a test only calls steps.
- The fake MUST NOT import a Kubernetes client. Tests of the core then pull in no cluster library (layout spec §7).
- The fake MUST import from the bridge module only the packages that check the protocol.

## 10. Conformance is tested through the tests that use the fake

- The bridge-port tests of the landscape spec §7 and the grant spec §6 MUST run the fake.
- One test MUST run the binary as a black box through a whole enrolment and one grant report.
- The fake MUST verify the golden vector `keyset-chain` of the protocol spec §15.

| Test | Outcome |
| --- | --- |
| The binary enrols, logs in, and reports an approval | the control plane shows the landscape enrolled and the grant approved |
| A keyset chain with a broken signature | the fake refuses it and holds no landscape ID |

## 11. The fake changes safely in these steps

| Change | Safe in one change | How |
| --- | --- | --- |
| Add a step for a later slice | yes | Add the Go method and its command together, with this spec first. |
| Change the state file | yes | Nothing outside the fake reads it (D-773). |
| Add a field to `Status` | yes | Add it to the JSON output too. Tests ignore unknown fields. |

## 12. Version 0.2.0 does not cover these cases

- `Sync`, `Heartbeat`, `FetchFile`, attestations, and renewals. Later slices add them (D-960).
- Whether a release ships the binary, or only the test runner builds it.
