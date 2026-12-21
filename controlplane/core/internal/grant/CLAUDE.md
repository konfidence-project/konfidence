# controlplane/core/internal/grant

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `grant` owns `grant.grant`: one row per project and grant-mode landscape, `REQUESTED`, `APPROVED`, or `REFUSED`.
- `grant.report` keeps the number and the every-project entry of the newest grant report per landscape.
- `Granted` is true for a landscape in open-deploy mode, or for an approved grant (D-838).
- The promoter calls `RequestIfMissing` in the transaction of the first slot of a project on a grant-mode landscape (D-831).
- The promoter writes the slot anyway. The bridge holds it until the operator approves (D-040).
- No public method creates a grant, and no permission requests one (D-963). One approval covers every application of the project (D-833).
- Only a grant report of the bridge decides. `Report` ignores an older number and calls `Decide` per project of the organisation.
- `Decide` inserts a grant without a request, with no requesting application (D-962). Skip and log a foreign or unknown project.
- A project missing from a later report keeps its grant.
- The effect of the every-project entry in the core is still open. Store it, and decide nothing from it yet.
- `ListGrants` by project shows open-deploy landscapes as `IMPLICIT`. M3 builds the grant list page (D-958).
- Log IDs only. M3 seeds requests and reports through the bridge fake. Deploy tests run in M4 (D-957).
