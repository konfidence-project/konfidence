# bridge

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Only the leader of the Lease syncs, applies, attests, writes the Secret, and runs adapters.
- Repeat `Enrol` with the same code and key while the core answers `failed_precondition`.
- On `CONNECTION_MODE_MISMATCH` or `permission_denied` from `Enrol`, log the cause and exit with a non-zero code.
- At enrolment, verify the keyset chain from keyset 1 and pin its roots. The configuration holds no control-plane fingerprint or root key (D-972, D-1002).
- An airgapped or offline bridge pins the chain of its first import file the same way (D-1002).
- Trust on first contact is an accepted risk. Every later keyset must chain to the pin (D-1003).
- A failed chain at enrolment stores no landscape ID, and the bridge exits.
- Verify an intent in the order of section 11. A failed signature, landscape, number, or manifest refuses the whole intent. The MVP checks no checkpoint (D-1250).
- Trust control-plane keys only through the keyset chain. Never accept a lower keyset number.
- Each `spec.grants` entry names one project or every project, with `approved` or `refused`. The chart ships the every-project entry.
- A refusal of one project wins over the every-project entry (D-970). Enforce `spec.grants` in every deploy mode (D-973).
- Send the full set of `spec.grants` through `ReportGrants` after each change, and once after enrolment.
- Tests of the control plane use `bridgefake`. Tests of the bridge run the real bridge with the fake adapter.
- An expired intent key refuses new intents and keeps reconciling applied slots.
- A slot missing from an intent deletes nothing. A downgrade or a removal waits for an approval of its release number.
- Apply the `LandscapePolicy` after verification and before writing a `Slot`. The values digest covers the values before the policy.
- Keep the fields of bridge, adapter, and operator apart with server-side apply.
- Every signature of the bridge uses ML-DSA-65. Rotate the bridge key through a statement signed by both keys.
- Store each attestation as one `Attestation` and one `SlotAttestation` per slot. A redacted field keeps its salted hash.
- Resolve a file digest to a signed link right before each download. Verify every digest.
- On SIGTERM, finish the step, write the owed attestation, release the Lease, and exit within 30 s.
