# bridge/bridgefake

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- The fake speaks the bridge protocol as one bridge, without a cluster. One fake is one landscape (D-960).
- Tests of the control plane drive every step. The fake runs nothing in the background and never retries.
- One Go method per step: `Enrol`, `Login`, and `ReportGrants`. `Status` returns what the fake holds and its last call.
- `konfidence-bridge-fake` wraps the package: `enrol`, `login`, `grant report`, and `status`, each with `--state <folder>`.
- A command exits with 0 on success and 1 otherwise. `status --output json` shows the code and the reason of the last call.
- The state folder holds the key, the core address, the landscape ID, the pins, the token, and the report number.
- After a successful `Enrol`, verify the keyset chain from keyset 1 with the packages of the bridge, then pin it. Take no fingerprint (D-972).
- Create faults through steps: another mode, a second state folder, a wrong fingerprint, or a foreign project.
- A report file may also refuse one project beside the every-project entry, or drop that entry.
- Import no Kubernetes client. Import from the bridge module only the packages that check the protocol.
