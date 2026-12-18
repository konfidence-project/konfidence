# controlplane/core/internal/grant

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `grant` owns `grant.grant`: one row per project and grant-mode landscape, `REQUESTED`, `APPROVED`, or `REFUSED`.
- `Granted` is true for a landscape in open-deploy mode, or for an approved grant (D-838).
- The promoter calls `RequestIfMissing` in the transaction of the first slot of a project on a grant-mode landscape (D-831).
- The promoter writes the slot anyway. The bridge holds it until the operator approves (D-040).
- No public method creates a grant. One approval covers every application of the project (D-833).
- `ListGrants` by project shows open-deploy landscapes as `IMPLICIT`.
- Log IDs only. Test outcomes through the public API and the bridge port, as section 6 lists.
