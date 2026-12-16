# bridge

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Only the leader of the Lease syncs, applies, attests, writes the Secret, and runs adapters.
- Verify an intent in the order of section 11. A failed signature, landscape, number, checkpoint, or manifest refuses the whole intent.
- Trust control-plane keys only through the keyset chain. Never accept a lower keyset number.
- An expired intent key refuses new intents and keeps reconciling applied slots.
- A slot missing from an intent deletes nothing. A downgrade or a removal waits for an approval of its release number.
- Apply the `LandscapePolicy` after verification and before writing a `Slot`. The values digest covers the values before the policy.
- Keep the fields of bridge, adapter, and operator apart with server-side apply.
- Every signature of the bridge uses ML-DSA-65. Rotate the bridge key through a statement signed by both keys.
- Store each attestation as one `Attestation` and one `SlotAttestation` per slot. A redacted field keeps its salted hash.
- Resolve a file digest to a signed link right before each download. Verify every digest.
- On SIGTERM, finish the step, write the owed attestation, release the Lease, and exit within 30 s.
