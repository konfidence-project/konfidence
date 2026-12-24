# docs/specs/bridge-protocol

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- The core serves seven calls on its bridge port through connect-go v2. The bridge calls through gRPC.
- The first slice declares all seven RPCs, but only `Enrol` works; later calls return `unimplemented`. Do not guess missing message fields (D-1265).
- The token decides on the bridge port. The access rules of the public API never apply there.
- Every signed message travels in a DSSE envelope with ML-DSA-65. Verify the bytes and the payload type before you parse.
- A one-time code holds at least 128 bits, and the core stores its hash only. Its lifetime limits only the first use.
- `Enrol` repeats with the same code and key. It answers `failed_precondition` while it waits, then the landscape ID and the keyset chain.
- Another key, or an unknown, expired, or replaced code, gets `permission_denied`. The bridge exits.
- A missing enrolment variant, code, or key, or an invalid ML-DSA-65 key gets `invalid_argument` without binding a code. Neither errors nor logs include a code or key.
- Bridge modes use `MODE_UNSPECIFIED=0`, `MODE_ONLINE=1`, `MODE_AIRGAPPED=2`, `MODE_OFFLINE=3`. Unspecified gets `invalid_argument` without binding (D-1266).
- Until the renewal slice, the `renewal` variant gets `unimplemented` without reading or changing a landscape. Do not treat it as initial enrolment.
- A mode mismatch gets `invalid_argument` with `CONNECTION_MODE_MISMATCH` and both modes. The code stays unbound, and the bridge exits.
- `EnrolResponse` carries every published keyset of the organisation from keyset 1. Keyset 1 signs itself and anchors the chain.
- Every archive carries the chain from keyset 1. An airgapped or offline bridge pins the chain of its first archive (D-1002).
- Trust on first contact is an accepted risk. After the pin, every keyset must chain to it (D-1003).
- `Authenticate` works only for an enrolled landscape. The issuer verifies the proof against the enrolled key and signs the token.
- `ReportGrants` carries the full set of operator decisions, signed by the bridge key. The bridge sends it after each change and once after enrolment.
- The core ignores an older report, and a project of another organisation or an unknown one. A missing project keeps its grant.
- A refusal wins over `every_project` (D-970). Dropping `every_project` ends the grants that only it gave (D-971).
- The MVP has no transparency log. A sync carries no checkpoint and no proof, and their field numbers stay reserved (D-1250).
- Every keyset still carries its log key, so its format stays stable.
- Each error code has one reaction of the bridge, as section 14 lists.
- Until the fake exists, tests of initial `Enrol` key binding may use a test-only direct gRPC caller against the real bridge port (D-1264). Complete enrolment tests use `bridge/bridgefake`. Tests of the bridge use the real bridge with the fake adapter.
