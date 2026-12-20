# controlplane/core/internal/landscape

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `landscape` owns landscapes, landscape groups, and the enrolment rule of an organisation, in the schema `landscape`.
- A landscape reaches `ENROLLED` after its fingerprint matches and, under approved enrolment, after an approval (D-325, D-344).
- The core refuses an enrolment whose connection mode differs from the landscape (D-343).
- A new landscape starts in open-deploy mode. Open deploy counts as a grant to every project (D-827, D-838).
- Until the bridge port enrols, `CreateLandscape` writes `PENDING`, returns no code, and calls no bridge (D-914).
- A method on one landscape scopes by `landscape_id`. Group creates take a `request_id` (D-915, D-918).
- `SetLabels` replaces every label of a landscape (D-922).
- `landscape.manage` creates landscapes, sets labels, and switches the deploy mode (D-842). Administrators and custom roles carry it (D-846). The operator on the cluster needs none.
- A switch to grant mode approves a grant for every project with a slot there, so nothing stops (D-844).
- Every member reads name, labels, and deploy mode of every landscape. The wizard marks grant-mode ones inactive (D-845).
- A group selects landscapes by labels at read time, through `Members`.
- The wizard counts landscapes by label itself, also pending ones (D-937). The API returns the enrolled count.
- Log IDs only. Never log a name or a label.
- Test outcomes through the public API and the bridge port, as section 7 lists.
