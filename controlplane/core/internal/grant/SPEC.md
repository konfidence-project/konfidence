# Grant specification

**Version:** 0.1.0 · **Status:** draft · **Decisions:** D-040, D-068, D-356, D-443, D-821, D-827, D-831, D-833, D-838, D-844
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

## 3. The first deploy asks, and the landscape answers

```text
promoter ── writes a slot of project P on landscape L ──► Granted(P, L)?
                 open deploy ─────────────────────────────► yes, implicit
                 grant mode, approved row ────────────────► yes
                 grant mode, no row ──── RequestIfMissing ─► grant.grant REQUESTED, same transaction
bridge of L ── stores the slots of P and reports "waiting for a grant" (D-040)
operator ──── approves through a custom resource (D-068, D-356)
bridge ────── reports the decision ──► core ── Decide ──► grant.grant APPROVED or REFUSED
```

- The promoter MUST call `RequestIfMissing` when it writes the first slot of a project on a grant-mode landscape.
- The call MUST run in the transaction of that write.
- The promoter MUST write the slot anyway. The bridge holds it until the approval (D-040).
- A public method MUST NOT create a grant. Nobody requests one by hand (D-831).
- One approval MUST cover every application of the project, now and later (D-833).

## 4. One table holds the grants of landscapes in grant mode

`grant.grant`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `project_id` | `uuid` | `NOT NULL`, references `project.project (id)` `ON DELETE RESTRICT` |
| `landscape_id` | `uuid` | `NOT NULL`, references `landscape.landscape (id)` `ON DELETE RESTRICT` |
| `state` | `grant.grant_state` | `NOT NULL`, `REQUESTED`, `APPROVED`, or `REFUSED` |
| `requested_by_application_id` | `uuid` | `NOT NULL`, the application whose deploy asked first |
| `decided_at` | `timestamptz` | set with `APPROVED` or `REFUSED` |

- `(project_id, landscape_id)` MUST be unique. A project holds one grant per landscape (D-040, D-833).
- `exports.sql` MUST grant `project_id`, `landscape_id`, and `state`, so the access chain can read them (access spec §9).

```go
// Granted reports whether the project may deploy to the landscape: open deploy, or an approved grant.
func Granted(ctx context.Context, q db.Reader, projectID, landscapeID uuid.UUID) (bool, error)

// RequestIfMissing inserts a grant request unless a row exists. It does nothing for a landscape in open-deploy mode.
func RequestIfMissing(ctx context.Context, tx db.Tx, projectID, landscapeID, applicationID uuid.UUID) error

// ApproveRunning approves a grant for every project with a slot on the landscape. SetDeployMode calls it (D-844).
func ApproveRunning(ctx context.Context, tx db.Tx, landscapeID uuid.UUID) error

// Decide records the decision of the landscape operator that the bridge reported.
func Decide(ctx context.Context, tx db.Tx, projectID, landscapeID uuid.UUID, approved bool) error
```

- `RequestIfMissing` MUST insert with `ON CONFLICT DO NOTHING`. Two promotions at once MUST end with one row.
- `Decide` MUST accept the same decision twice. A changed decision MUST overwrite the earlier one.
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
- The UI MUST show a landscape with a `REQUESTED` grant as "needs approval" in the ring that holds it.
- The core MUST NOT log a project or landscape name. It logs IDs only (D-652).

## 6. Conformance is tested through the public API and the bridge port

| Outcome | Test |
| --- | --- |
| an open landscape needs no grant | deploy to it, expect the slot and no grant row |
| the first deploy asks once | deploy two applications of one project to a grant-mode landscape, expect one `REQUESTED` grant |
| the bridge holds slots until the approval | deploy, expect the bridge to report "waiting for a grant" and apply nothing |
| one approval covers the project | approve, deploy a third application, expect no new request and an applied slot |
| a refusal stays visible | refuse, expect `REFUSED` in the list of the project and the ring marked |
| two promotions at once make one request | start both in parallel, expect one row |

## 7. A grant changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a state | yes | Old clients show an unknown state as "needs approval". |
| Let a person request by hand | no | Record a decision first. D-831 rejects it. |

## 8. Version 0.1.0 does not cover these cases

- Revoking an approved grant, and what happens to its slots.
- How the bridge reports a decision. The bridge-protocol spec adds the message.
- Automatic approval through the configuration of a landscape (D-068).
- Grants across organisations (Q-099).
