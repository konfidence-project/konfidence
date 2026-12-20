# Landscape specification

**Version:** 0.2.4 · **Status:** draft · **Decisions:** D-016, D-048, D-078, D-118, D-324, D-325, D-327, D-343, D-344, D-458. Also D-821, D-827, D-838, D-842, D-844 to D-846, D-914, D-915, D-918, D-920, D-922, D-932, D-937
**Implementation plan:** `docs/plans/10-applications-api.md`

The capability `landscape` owns the landscapes of an organisation, their landscape groups, and the approval of their enrolment.
Engineers and AI agents read this spec before they enrol a landscape, select one, or change its deploy mode.
The package `konfidence.cloud/controlplane/core/internal/landscape` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/landscape`.
"A client" means the UI, the Terraform provider, or any other caller of the public port.
"The bridge port" means the calls of the bridge-protocol spec.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Landscape | One Kubernetes cluster with one bridge. It belongs to one organisation (D-048). |
| Connection mode | Online, airgapped, or offline (D-324). The landscape and the bridge both name it (D-343). |
| Deploy mode | Open deploy or grant mode (D-827). Open deploy counts as a grant to every project (D-838). |
| Label | A key and a value on a landscape. Whoever holds `landscape.manage` sets it (D-016, D-842). |
| Landscape group | A named label selector of the organisation (D-016, D-078). |
| Enrolment | The first contact of a bridge with its one-time code and its public key (bridge-protocol spec §7). |
| Enrolment rule | Open or approved enrolment of an organisation. A new organisation starts with approved enrolment (D-344). |

## 3. A landscape enrols once, and then its deploy mode decides who deploys

```text
pairing screen ── CreateLandscape(name, mode, labels) ──► landscape.landscape (PENDING), one-time code
bridge ───────── Enrol(code, key, mode) ────────────────► modes differ? refuse (D-343)
operator ─────── ConfirmEnrolment(fingerprint) ─────────► key trusted (D-325)
administrator ── ApproveEnrolment ──────────────────────► ENROLLED   (only under approved enrolment, D-344)
application ──── ring holds the landscape ──────────────► grant spec: open deploy, or a grant of the project
```

- The core MUST answer `failed_precondition` to `Enrol` while the enrolment waits for an approval (bridge-protocol spec §7).
- An enrolment MUST reach `ENROLLED` only after the fingerprint matches and, under approved enrolment, after the approval.
- A new landscape MUST start in open-deploy mode (D-827).
- Until the enrolment over the bridge port exists, `CreateLandscape` MUST write the state `PENDING` without `key_fingerprint` (D-914).
  It MUST return no one-time code, and MUST call no bridge.

## 4. Three tables hold landscapes, groups, and the enrolment rule

`landscape.landscape`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `organisation_id` | `uuid` | `NOT NULL`, references `organisation.organisation (id)` `ON DELETE RESTRICT` |
| `name` | `text` | `NOT NULL`, 1 to 63 characters of `a-z`, `0-9`, and `-`, unique per organisation |
| `connection_mode` | `landscape.connection_mode` | `NOT NULL`, `ONLINE`, `AIRGAPPED`, or `OFFLINE` |
| `deploy_mode` | `landscape.deploy_mode` | `NOT NULL DEFAULT 'OPEN_DEPLOY'`, or `GRANT` |
| `labels` | `jsonb` | `NOT NULL DEFAULT '{}'`, at most 32 pairs of Kubernetes label syntax |
| `enrolment_state` | `landscape.enrolment_state` | `NOT NULL`, `PENDING`, `ENROLLED`, or `REMOVED` |
| `key_fingerprint` | `text` | the SHA-256 fingerprint of the bridge key, set by the confirmation |

`landscape.landscape_group`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `organisation_id` | `uuid` | `NOT NULL`, references `organisation.organisation (id)` `ON DELETE RESTRICT` |
| `name` | `text` | `NOT NULL`, 1 to 63 characters of `a-z`, `0-9`, and `-`, unique per organisation |
| `selector` | `jsonb` | `NOT NULL`, 1 to 16 pairs that a landscape MUST all carry |

`landscape.enrolment_rule`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `organisation_id` | `uuid` | `NOT NULL`, unique, references `organisation.organisation (id)` |
| `rule` | `landscape.enrolment_rule_kind` | `NOT NULL DEFAULT 'APPROVED'`, or `OPEN` (D-327, D-344) |

- `exports.sql` MUST grant `id`, `organisation_id`, `name`, `deploy_mode`, `labels`, and `enrolment_state` of `landscape.landscape`.
- `exports.sql` MUST grant `id`, `organisation_id`, `name`, and `selector` of `landscape.landscape_group`.

```go
// Members returns the enrolled landscapes whose labels match the selector of the group, at the time of the call.
func Members(ctx context.Context, q db.Reader, groupID uuid.UUID) ([]uuid.UUID, error)
```

- Membership in a group MUST follow the labels at read time. A landscape that gains a matching label joins every ring of its group.

## 5. LandscapeService serves the organisation

```proto
package konfidence.landscape.v1alpha1;

// proto/konfidence/landscape/v1alpha1/landscape_service.proto
service LandscapeService {
  rpc ListLandscapes(ListLandscapesRequest) returns (ListLandscapesResponse);                 // GET   …/organisations/{organisation_id}/landscapes
  rpc GetLandscape(GetLandscapeRequest) returns (GetLandscapeResponse);                       // GET   …/organisations/{organisation_id}/landscapes/{landscape_id}
  rpc CreateLandscape(CreateLandscapeRequest) returns (CreateLandscapeResponse);              // POST  …/organisations/{organisation_id}/landscapes
  rpc ConfirmEnrolment(ConfirmEnrolmentRequest) returns (ConfirmEnrolmentResponse);           // POST  …/organisations/{organisation_id}/landscapes/{landscape_id}:confirmEnrolment
  rpc ApproveEnrolment(ApproveEnrolmentRequest) returns (ApproveEnrolmentResponse);           // POST  …/organisations/{organisation_id}/landscapes/{landscape_id}:approveEnrolment
  rpc SetDeployMode(SetDeployModeRequest) returns (SetDeployModeResponse);                    // POST  …/organisations/{organisation_id}/landscapes/{landscape_id}:setDeployMode
  rpc SetLabels(SetLabelsRequest) returns (SetLabelsResponse);                                // POST  …/organisations/{organisation_id}/landscapes/{landscape_id}:setLabels
  rpc ListLandscapeGroups(ListLandscapeGroupsRequest) returns (ListLandscapeGroupsResponse);  // GET   …/organisations/{organisation_id}/landscapeGroups
  rpc CreateLandscapeGroup(CreateLandscapeGroupRequest) returns (CreateLandscapeGroupResponse); // POST  …/organisations/{organisation_id}/landscapeGroups
  rpc UpdateLandscapeGroup(UpdateLandscapeGroupRequest) returns (UpdateLandscapeGroupResponse); // PATCH …/organisations/{organisation_id}/landscapeGroups/{landscape_group.id}
}
```

| Method | Access rule | Extra rule |
| --- | --- | --- |
| `ListLandscapes` | `Member{organisation_id}` | name, labels, and deploy mode only. Full state needs `landscape.read` (D-845) |
| `GetLandscape` | `Member{landscape_id}` | the same fields as in the list (D-915) |
| `CreateLandscape` | `Permission{landscape.manage, organisation_id}` | `request_id` (D-842) |
| `ConfirmEnrolment`, `ApproveEnrolment` | `Permission{landscape.manage, landscape_id}` | approval only under approved enrolment (D-915) |
| `SetDeployMode`, `SetLabels` | `Permission{landscape.manage, landscape_id}` | etag (D-842, D-915). `SetLabels` replaces every label (D-922) |
| `ListLandscapeGroups` | `Member{organisation_id}` | |
| `CreateLandscapeGroup` | `Permission{landscapegroup.edit, organisation_id}` | `request_id` (D-918) |
| `UpdateLandscapeGroup` | `Permission{landscapegroup.edit, organisation_id}` | etag |

- A landscape in open-deploy mode MUST count as granted to every project of the organisation (D-838, grant spec).
- `ListLandscapeGroups` MUST return the count of the enrolled members of each group.
- The wizard MUST count the landscapes whose labels match the group, also pending ones (D-937, web spec §9l.3).
- The wizard MUST list every landscape of the organisation. One in grant mode without an approved grant shows as inactive and stays selectable (D-831, D-845).
- The landscape operator on the cluster MUST NOT need any permission in the control plane (D-842).
- Among built-in roles only the Administrator MUST carry `landscape.manage`. A custom role on the organisation MAY carry it (D-846).
- The core MUST NOT log a name or a label. It logs IDs only (D-652).

## 6. The deploy mode changes who deploys, never what runs

- `SetDeployMode` MUST change only `deploy_mode`, `updated_at`, and `version`.
- A change to grant mode MUST approve a grant for every project with a slot there (D-844).
- Those grants MUST land in the transaction of the change.
- A change to open deploy MUST let every project deploy at once. Existing grants stay as rows.
- A removed landscape MUST stop syncing and keep what runs (D-458).

| Failure | Code | Reason |
| --- | --- | --- |
| a field breaks its rule, or the modes of landscape and bridge differ | `invalid_argument` | `INVALID_REQUEST` |
| the name is taken in the organisation | `already_exists` | `LANDSCAPE_NAME_TAKEN`, declared by `landscape` |
| the landscape or group does not exist or is unreadable | `not_found` | `NOT_FOUND` |
| the caller reads the organisation but lacks the permission | `permission_denied` | `PERMISSION_DENIED` |
| the fingerprint does not match the enrolled key | `failed_precondition` | `FINGERPRINT_MISMATCH`, declared by `landscape` |
| the etag is stale | `aborted` | `STALE_ETAG` |

## 7. Conformance is tested through the public API and the bridge port

| Outcome | Test |
| --- | --- |
| a bridge enrols under approved enrolment | create, enrol, confirm, expect `PENDING`. Approve, expect `ENROLLED` |
| a wrong fingerprint stops the enrolment | confirm with another fingerprint, expect `FINGERPRINT_MISMATCH` and `PENDING` |
| a bridge with another mode is refused | create an offline landscape, enrol an online bridge, expect a refusal |
| a new landscape takes every project | enrol it, expect it in the landscape list of every project |
| grant mode stays selectable | switch to grant mode, expect it inactive and selectable for a project without a grant |
| a switch stops nothing | deploy from two projects, switch to grant mode, expect two approved grants |
| a group follows its labels | add a matching label, expect the landscape in the members of the group |
| a landscape waits for its bridge | create a landscape before the bridge port exists, expect `PENDING` and no one-time code |
| a Developer cannot switch the mode | switch as a Developer, expect `permission_denied` |
| a member without a role sees only what the wizard needs | list landscapes as that member, expect name, labels, and deploy mode, and no other state |
| the log names no landscape | create and label a landscape, expect no name or label in the log |

## 8. A landscape changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a label to a landscape | yes | The groups follow at read time. A ring of a matching group reaches it on the next promotion. |
| Change the selector of a group | yes | The same as above, for every landscape of the organisation. |
| Change the default deploy mode | no | Record a decision first. D-827 fixes open deploy. |

## 9. Version 0.2.4 does not cover these cases

- Maintenance windows, freeze periods, cadence, owners, reviewers, and approvals of a group (D-050).
- Removing a landscape, and its slots on the side of the core (D-458).
- Airgapped and offline enrolment through an upload (D-326, D-357).
