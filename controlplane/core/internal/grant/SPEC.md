# Grant specification

**Version:** 0.3.1 · **Status:** draft · **Decisions:** D-040, D-068, D-356, D-821, D-827, D-831, D-833, D-838, D-844. Also D-957, D-958, D-960 to D-963, D-970, D-971, D-973
**Implementation plan:** none

The capability `grant` decides whether a project may deploy to a landscape, and keeps the grants of landscapes in grant mode.
Engineers and AI agents read this spec before they write a slot or handle an approval.
The package `konfidence.cloud/controlplane/core/internal/grant` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/grant`.
"A caller" means another package of the core. The promoter and the handler of the bridge port are callers.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Grant | The right of one project to deploy to one landscape (D-040). |
| Implicit grant | The grant that open-deploy mode gives every project of the organisation (D-838). |
| Grant request | A grant that waits for the landscape operator. The first deploy of the project creates it (D-831). |
| Landscape operator | The person who runs the landscape and decides on the landscape through custom resources (D-068, D-356). |
| Grant report | The full set of decisions of the landscape operator, signed by the bridge key (D-962). |
| Every-project entry | The default entry of the landscape policy. It approves every project of today and of tomorrow (D-961). |

## 3. The first deploy asks, and the landscape answers

```text
promoter ── writes a slot of project P on landscape L ──► Granted(P, L)?
                 open deploy ─────────────────────────────► yes, implicit
                 grant mode, approved row ────────────────► yes
                 grant mode, no row ──── RequestIfMissing ─► grant.grant REQUESTED, same transaction
bridge of L ── stores the slots of P and reports "waiting for a grant" (D-040)
operator ──── approves or refuses in spec.grants of the landscape policy (D-068, D-356, D-961)
bridge ────── ReportGrants, the full set ──► core ── Report ──► Decide per project ──► APPROVED or REFUSED
```

- The promoter MUST call `RequestIfMissing` when it writes the first slot of a project on a grant-mode landscape.
- The call MUST run in the transaction of that write.
- The promoter MUST write the slot anyway. The bridge holds it until the approval (D-040).
- A public method MUST NOT create a grant. Nobody requests one by hand (D-831, D-963).
- Only a grant report of the bridge MUST decide a grant. The bridge-protocol spec §9a fixes the message.
- One approval MUST cover every application of the project, now and later (D-833).
- The bridge enforces its grants in every deploy mode (D-973). Open deploy changes only what the control plane counts as granted.

## 4. Two tables hold the grants of landscapes in grant mode and their reports

`grant.grant`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `project_id` | `uuid` | `NOT NULL`, references `project.project (id)` `ON DELETE RESTRICT` |
| `landscape_id` | `uuid` | `NOT NULL`, references `landscape.landscape (id)` `ON DELETE RESTRICT` |
| `state` | `grant.grant_state` | `NOT NULL`, `REQUESTED`, `APPROVED`, or `REFUSED` |
| `requested_by_application_id` | `uuid` | the application whose deploy asked first. `NULL` for a decision without a request (D-962) |
| `decided_at` | `timestamptz` | set with `APPROVED` or `REFUSED` |
| `by_every_project` | `boolean` | `NOT NULL DEFAULT false`, true while only the every-project entry approves the grant (D-971) |

- `(project_id, landscape_id)` MUST be unique. A project holds one grant per landscape (D-040, D-833).
- `exports.sql` MUST grant `project_id`, `landscape_id`, and `state`, so the access chain can read them (access spec §9).

`grant.report`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `landscape_id` | `uuid` | `NOT NULL`, unique, references `landscape.landscape (id)` `ON DELETE RESTRICT` |
| `number` | `bigint` | `NOT NULL`, the number of the newest report that counted |
| `every_project` | `boolean` | `NOT NULL`, whether that report held the every-project entry (D-961) |

```go
// Granted reports whether the project may deploy: open deploy, an approved grant, or the every-project entry without a refusal.
func Granted(ctx context.Context, q db.Reader, projectID, landscapeID uuid.UUID) (bool, error)

// RequestIfMissing inserts a grant request unless a row exists. It does nothing for a landscape in open-deploy mode.
func RequestIfMissing(ctx context.Context, tx db.Tx, projectID, landscapeID, applicationID uuid.UUID) error

// ApproveRunning approves a grant for every project with a slot on the landscape. SetDeployMode calls it (D-844).
func ApproveRunning(ctx context.Context, tx db.Tx, landscapeID uuid.UUID) error

// Decide records the decision of the landscape operator that the bridge reported.
func Decide(ctx context.Context, tx db.Tx, projectID, landscapeID uuid.UUID, approved bool) error

// Report records a verified grant report of the bridge of the landscape. It ignores an older report.
func Report(ctx context.Context, tx db.Tx, landscapeID uuid.UUID, r GrantReport) error

// GrantReport is the content of a verified report (bridge-protocol spec §9a).
type GrantReport struct {
	Number       uint64
	EveryProject bool
	Decisions    map[uuid.UUID]bool // project ID to approved
}
```

- `RequestIfMissing` MUST insert with `ON CONFLICT DO NOTHING`. Two promotions at once MUST end with one row.
- `Decide` MUST accept the same decision twice. A changed decision MUST overwrite the earlier one.
- `Decide` MUST insert a grant for a project without a request, with `requested_by_application_id` `NULL` (D-962).
- `Report` MUST do nothing for a number at or below the stored number.
- `Report` MUST call `Decide` for each project of the organisation of the landscape, in one transaction.
- `Report` MUST skip a project of another organisation and an unknown project, and log its ID (D-962).
- A project missing from a later report MUST keep its grant (D-962).
- `Report` MUST store the number and `every_project`.
- `Granted` MUST be true in grant mode while the newest report holds the every-project entry (D-961).
- A `REFUSED` grant MUST win over that entry. `Granted` is then false for its project (D-970).
- With the entry, `RequestIfMissing` MUST insert `APPROVED` with `by_every_project` set.
- A report with the entry MUST approve each `REQUESTED` grant of the landscape and set `by_every_project`.
- Such a report MUST NOT change a `REFUSED` grant (D-970).
- A named decision of `Decide` MUST clear `by_every_project`.
- A report without the entry, after one with it, MUST set each grant with `by_every_project` back to `REQUESTED` (D-971).
- That report MUST clear the mark. A grant of a named entry MUST stay (D-962, D-971).
- A switch of a landscape to grant mode MUST approve a grant for every project with a slot there (D-844).

## 5. GrantService shows grants to the project and to the organisation

```proto
package konfidence.grant.v1alpha1;

// proto/konfidence/grant/v1alpha1/grant_service.proto
service GrantService {
  rpc ListGrants(ListGrantsRequest) returns (ListGrantsResponse);    // GET …/projects/{project_id}/grants, or …/landscapes/{landscape_id}/grants
}

message Grant {
  string project_id = 1;
  string landscape_id = 2;
  GrantState state = 3;                       // IMPLICIT, REQUESTED, APPROVED, or REFUSED
  string requested_by_application_id = 4;
  google.protobuf.Timestamp decide_time = 5;
}
```

| Method | Access rule | Extra rule |
| --- | --- | --- |
| `ListGrants` by project | `Permission{project.read, project_id}` | lists implicit grants too |
| `ListGrants` by landscape | `Permission{landscape.read, landscape_id}` | |

- A list by project MUST show each landscape in open-deploy mode as `IMPLICIT`. No row backs it.
- A `REFUSED` grant MUST show as `REFUSED`, also on a landscape in open-deploy mode. The bridge holds its slots there (D-973).
- A list by project MUST show a grant-mode landscape as `IMPLICIT` while the every-project entry approves it without a row.
- The UI MUST show a landscape with a `REQUESTED` grant as "needs approval" in the ring that holds it.
- M3 builds the grant list of a project and of a landscape from a Figma frame (D-816, D-958).
- The grant list MUST show each grant with its state, and a refused grant as refused.
- The core MUST NOT log a project or landscape name. It logs IDs only (D-652).

## 6. Conformance is tested through the public API and the bridge port

M3 seeds requests through `RequestIfMissing` and reports through the bridge fake (D-957, D-960). Tests with a deploy run in M4.

| Outcome | Test |
| --- | --- |
| a request waits for the operator | seed a request on a grant-mode landscape, expect `REQUESTED` and "needs approval" |
| an approval reaches the project | report an approval through the fake, expect `APPROVED` in the list of the project |
| a refusal stays visible | report a refusal, expect `REFUSED` in the lists of the project and the landscape |
| an operator approves ahead | report an approval for a project without a request, expect `APPROVED` |
| a report reaches no other organisation | report a project of another organisation, expect no grant there and the other decisions recorded |
| a missing project keeps its grant | approve a project, report a set without it, expect `APPROVED` |
| the every-project entry approves new projects | report the entry, seed a request of a new project, expect `APPROVED` |
| a refusal wins over the every-project entry | report the entry and a refusal of project A, expect A `REFUSED` and project B granted |
| the end of the entry ends its grants | seed a request of A, report the entry and B by name, then report B alone. Expect A `REQUESTED` and B `APPROVED` |
| a refusal shows in open-deploy mode | report a refusal for a landscape in open-deploy mode, expect `REFUSED` in the list of the project |
| two promotions at once make one request | call `RequestIfMissing` twice in parallel, expect one row |
| an open landscape needs no grant | in M4: deploy to it, expect the slot and no grant row |
| the first deploy asks once | in M4: deploy two applications of one project to a grant-mode landscape, expect one `REQUESTED` grant |
| the bridge holds slots until the approval | in M4: deploy, expect the bridge to report "waiting for a grant" and apply nothing |
| one approval covers the project | in M4: approve, deploy a third application, expect no new request and an applied slot |

## 7. A grant changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a state | yes | Old clients show an unknown state as "needs approval". |
| Let a person request by hand | no | Record a decision first. D-831 and D-963 reject it. |

## 8. Version 0.3.0 does not cover these cases

- Revoking an approved grant, and what happens to its slots.
- How an airgapped or offline landscape reports its decisions.
- Grants across organisations (Q-099).
