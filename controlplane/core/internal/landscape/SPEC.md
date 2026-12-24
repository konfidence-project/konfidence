# Landscape specification

**Version:** 0.3.2 · **Status:** draft · **Decisions:** D-016, D-048, D-078, D-118, D-324, D-325, D-327, D-343, D-344, D-458. Also D-821, D-827, D-838, D-842, D-844 to D-846, D-914, D-915, D-918, D-920, D-922, D-932, D-937. Also D-957 to D-959, D-964 to D-969, D-1264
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
| Enrolment | The way of a bridge from its first `Enrol` to the state `ENROLLED` (bridge-protocol spec §7). |
| One-time code | The secret that lets one bridge call `Enrol` for one landscape (D-325, D-964). |
| Pairing screen | The page where a person with `landscape.manage` gets the code and enters the fingerprint (D-842, D-958). |
| Enrolment rule | Open or approved enrolment of an organisation. A new organisation starts with approved enrolment (D-344). |

## 3. A landscape enrols once, and then its deploy mode decides who deploys

```text
pairing screen ── CreateLandscape(name, mode, labels) ──► landscape.landscape PENDING
pairing screen ── IssueEnrolmentCode ───────────────────► one-time code for 24 h, hash stored (D-964)
bridge ───────── Enrol(code, key, mode) ────────────────► modes differ? CONNECTION_MODE_MISMATCH (D-965)
                                                          key received, failed_precondition while it waits
pairing screen ── ConfirmEnrolment(fingerprint) ────────► key confirmed (D-325). An Administrator also approves
Administrator ─── ApproveEnrolment ─────────────────────► approved (D-344, D-966)
core ──────────── confirmed and approved ───────────────► ENROLLED
bridge ───────── Enrol again ───────────────────────────► landscape ID and keyset chain (D-968)
application ──── ring holds the landscape ──────────────► grant spec: open deploy, or a grant of the project
```

- `CreateLandscape` MUST write the state `PENDING` without a key and without a code. It calls no bridge.
- `IssueEnrolmentCode` MUST answer only for a pending landscape in the connection mode `ONLINE` (D-343).
- A code MUST hold at least 128 bits from `crypto/rand`. The core MUST store only its SHA-256 hash (D-964).
- The core MUST return the code once, in the answer of `IssueEnrolmentCode`. No read returns it again.
- `IssueEnrolmentCode` MUST return the new code and its first-use expiry time. The expiry time is not a promise that a code already bound to a bridge stops working then.
- `IssueEnrolmentCode` MUST take no `request_id`. Each call issues a new code (D-914).
- A new code MUST replace the earlier code. It MUST drop a key that arrived earlier, with its confirmation (D-964).
- An approval MUST survive a new code. It approves the landscape, not a key.
- A code MUST reach its first `Enrol` within `core.enrolment.codeLifetime`, 24 h by default (D-964).
- `Enrol` MUST store the bridge key and its fingerprint, and bind the code to that key.
- A repeat with the bound key MUST work after the lifetime. It answers as the bridge-protocol spec §7 states.
- `Enrol` of an enrolled landscape MUST return `Chain(org, 0)` of keyset spec §9 (D-968).
- With an empty chain, `Enrol` MUST answer `failed_precondition`, as for a waiting enrolment.
- A mode that differs from the landscape MUST leave the code unbound and store no key (D-965).
- A landscape MUST reach `ENROLLED` once a person confirmed its key and an Administrator approved it (D-966).
- An approval MAY come before the confirmation, also before the key arrives (D-966).
- Version 0.3.1 MUST build approved enrolment only (D-967). Every organisation keeps the rule `APPROVED`.
- A new landscape MUST start in open-deploy mode (D-827).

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
| `bridge_key` | `bytea` | the encoded public key of the bridge, set by `Enrol`, 1952 bytes |
| `key_fingerprint` | `text` | 64 lowercase hex digits of the SHA-256 of `bridge_key`, set by `Enrol` |
| `key_confirmed_at` | `timestamptz` | set by a matching `ConfirmEnrolment`, cleared with the key |
| `approved_at` | `timestamptz` | set by `ApproveEnrolment`, or by the confirmation of an Administrator |
| `enrolment_code_hash` | `bytea` | the SHA-256 of the newest code. A bound code keeps it for repeats |
| `enrolment_code_expires_at` | `timestamptz` | the end of the first use of that code |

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
- It MUST also grant `bridge_key` and `key_fingerprint`, so the handler of the bridge port checks proofs and reports.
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
  rpc IssueEnrolmentCode(IssueEnrolmentCodeRequest) returns (IssueEnrolmentCodeResponse);     // POST  …/organisations/{organisation_id}/landscapes/{landscape_id}:issueEnrolmentCode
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
| `IssueEnrolmentCode` | `Permission{landscape.manage, landscape_id}` | no `request_id`. Each call issues a new code (D-964) |
| `ConfirmEnrolment` | `Permission{landscape.manage, landscape_id}` | the confirmation of an Administrator also approves (D-966) |
| `ApproveEnrolment` | `Permission{landscape.manage, landscape_id}` | the handler also checks Administrator on the organisation (D-966, access spec §4) |
| `SetDeployMode`, `SetLabels` | `Permission{landscape.manage, landscape_id}` | etag (D-842, D-915). `SetLabels` replaces every label (D-922) |
| `ListLandscapeGroups` | `Member{organisation_id}` | |
| `CreateLandscapeGroup` | `Permission{landscapegroup.edit, organisation_id}` | `request_id` (D-918) |
| `UpdateLandscapeGroup` | `Permission{landscapegroup.edit, organisation_id}` | etag |

- A landscape in open-deploy mode MUST count as granted to every project of the organisation (D-838, grant spec).
- `ListLandscapeGroups` MUST return the count of the enrolled members of each group.
- The wizard MUST count the landscapes whose labels match the group, also pending ones (D-937, web spec §9l.3).
- The wizard MUST list every landscape of the organisation. One in grant mode without an approved grant shows as inactive and stays selectable (D-831, D-845).
- The landscape operator on the cluster MUST NOT need any permission in the control plane (D-842).
- `ConfirmEnrolment` MUST take the fingerprint as 64 hex digits in any case (D-969). It compares in lowercase.
- A pending landscape MUST show three derived fields: key received, key confirmed, and approved (D-967).
- Those fields MUST need `landscape.read`, as every other field of the full state (D-845).
- M3 builds three pages from Figma frames (D-816, D-958). They are the pairing screen, the approval, and the deploy-mode switch.
- The pairing screen MUST show a code once, and take the fingerprint that the operator reads off the bridge.
- The core MUST NOT log a code, a fingerprint, or a key.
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
| a field breaks its rule | `invalid_argument` | `INVALID_REQUEST` |
| the modes of landscape and bridge differ, on the bridge port | `invalid_argument` | `CONNECTION_MODE_MISMATCH`, with both modes (D-965) |
| a code for a landscape that is enrolled or not online | `failed_precondition` | `ENROLMENT_CLOSED`, declared by `landscape` |
| a confirmation before any key arrived | `failed_precondition` | `NO_BRIDGE_KEY`, declared by `landscape` (D-966) |
| an approval under open enrolment | `failed_precondition` | `ENROLMENT_OPEN`, declared by `landscape` (D-966) |
| an approval by a caller who is no Administrator | `permission_denied` | `PERMISSION_DENIED` (D-966) |
| the name is taken in the organisation | `already_exists` | `LANDSCAPE_NAME_TAKEN`, declared by `landscape` |
| the landscape or group does not exist or is unreadable | `not_found` | `NOT_FOUND` |
| the caller reads the organisation but lacks the permission | `permission_denied` | `PERMISSION_DENIED` |
| the fingerprint does not match the received key | `failed_precondition` | `FINGERPRINT_MISMATCH`, declared by `landscape` |
| the etag is stale | `aborted` | `STALE_ETAG` |

## 7. Conformance is tested through the public API and the bridge port

Until `bridge/bridgefake` exists, initial `Enrol` key-binding tests MAY use a test-only direct gRPC caller against the real bridge port (D-1264). Complete enrolment tests drive the bridge through the fake (D-960). Tests that need a deploy run in M4 (D-957).

| Outcome | Test |
| --- | --- |
| a bridge enrols under approved enrolment | issue a code, enrol the fake, confirm as a custom role, expect `PENDING` and the fake waiting. Approve as an Administrator, expect `ENROLLED` and the keyset chain pinned in the fake |
| an Administrator enrols in one step | confirm as an Administrator, expect `ENROLLED` |
| a custom role cannot approve | approve as a custom role with `landscape.manage`, expect `permission_denied` and `PENDING` |
| a wrong fingerprint stops the enrolment | confirm with another fingerprint, expect `FINGERPRINT_MISMATCH` and `PENDING` |
| the pairing screen shows each wait | enrol, confirm, and approve in turn, expect the three fields to follow |
| a bridge with another mode is refused | enrol the fake as airgapped on an online landscape, expect both modes. Enrol online with the same code, expect success |
| a code serves one bridge | enrol a second fake with the same code, expect `permission_denied`. The first fake still enrols |
| a new code drops the earlier bridge | enrol, issue a new code, expect the first fake refused and a second fake enrolled with the new code |
| an old code enrols nothing | wait past the lifetime of the code, enrol, expect `permission_denied` |
| the log holds no secret | enrol a landscape, expect no code, fingerprint, or key in the log |
| a new landscape takes every project | enrol it, expect it in the landscape list of every project |
| grant mode stays selectable | switch to grant mode, expect it inactive and selectable for a project without a grant |
| a switch stops nothing | in M4: deploy from two projects, switch to grant mode, expect two approved grants |
| a group follows its labels | add a matching label, expect the landscape in the members of the group |
| a Developer cannot switch the mode | switch as a Developer, expect `permission_denied` |
| a member without a role sees only what the wizard needs | list landscapes as that member, expect name, labels, and deploy mode, and no other state |
| the log names no landscape | create and label a landscape, expect no name or label in the log |

## 8. A landscape changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a label to a landscape | yes | The groups follow at read time. A ring of a matching group reaches it on the next promotion. |
| Change the selector of a group | yes | The same as above, for every landscape of the organisation. |
| Change the default deploy mode | no | Record a decision first. D-827 fixes open deploy. |

## 9. Version 0.3.2 does not cover these cases

- Maintenance windows, freeze periods, cadence, owners, reviewers, and approvals of a group (D-050).
- Removing a landscape, and its slots on the side of the core (D-458).
- Airgapped and offline enrolment through an upload (D-326, D-357).
- Open enrolment and the RPC that sets the enrolment rule (D-967).
- A limit of `Enrol` attempts per address.
