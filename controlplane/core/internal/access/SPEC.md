# Access specification

**Version:** 0.12.0 · **Status:** draft · **Decisions:** D-040, D-047, D-076, D-104, D-277, D-341. Also D-390 to D-400, D-429 to D-451, D-508, D-523, D-538, D-541, D-571. Also D-579 to D-581, D-645, D-653 to D-655, D-670, D-673, D-677, D-678. Also D-710, D-757, D-759, D-779 to D-781, D-784, D-792 to D-794, D-799, D-856, D-872. Also D-842, D-845, D-846, D-915, D-916, D-919 to D-921, D-963, D-966, D-999, D-1201, D-1202, D-1256
**Implementation plan:** `docs/plans/06-projects-and-roles.md`

The package `access` decides whether a caller may run an RPC of the core.
It holds the compiled table for internal calls and the check for people and service accounts.
Engineers and AI agents read this spec before they add an RPC, a permission, or a role.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/access`.
"A caller" means a person, a service account, a superadmin, or a component that calls the core.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Principal | A person or a service account of one organisation. Only a principal holds bindings. |
| Superadmin | An account that manages organisations and never holds a membership (D-393, D-438). |
| Component | A process of the control plane, such as the builder. The compiled table authorizes it (D-277). |
| Permission | One entry of the catalogue, named `resource.verb`, such as `promotion.start` (D-433). |
| Role | A named set of permissions. Built-in roles ship with Konfidence, and custom roles belong to one organisation. |
| Binding | One subject, one role, and one scope. |
| Subject | The holder of a binding: a person, a service account, or a group of the identity provider (D-400). |
| Scope | An organisation, a project, an application, a landscape group, or a landscape (D-432). |
| Scope chain | A scope and every scope above it, up to the organisation. |
| Sudo mode | A span after a second factor in which a session may run protected actions (D-451, D-793). |
| Access rule | The protobuf option of an RPC that names its permission and its scope field (D-437). |
| Claim rule | A rule that maps a token of a trusted issuer to one service account (D-436). |
| Approval rule | A rule on an edge or a landscape that names a role and a count (D-104). |

## 3. Every request passes one check before its handler

```text
request ── session cookie, API token, or issuer token
  │
  ▼ authenticate (issuer, D-392, D-408)
caller: principal, superadmin, or anonymous
  │
  ▼ access rule of the RPC (protobuf option)
permission or member + scope field ──► scope id from the request
  │
  ▼ scope chain: application ► project ► organisation, project ► organisation,
  │              landscape ► organisation, organisation ► itself
  │ later: landscape ► landscape groups ► organisation
  ▼ bindings of the caller, read from the database (D-439)
union of permissions on the chain
  │
  ├── no membership, organisation differs, or nothing readable ─► not_found
  ├── permission missing ──────────────────────────────────────► permission_denied
  └── permission held, or member rule passed ──────────────────► handler
                                                                  │ protected action
                                                                  ▼ access.RequireSudo
```

## 4. Each RPC declares its access rule in the protobuf

```proto
extend google.protobuf.MethodOptions {
  AccessRule access = 51000;
}

message AccessRule {
  oneof rule {
    Permission permission = 1;
    Open open = 2;
    Member member = 3;     // any member of the organisation that owns the scope, without a permission
  }
}

message Permission {
  string name = 1;         // "promotion.start"
  string scope_field = 2;  // "application_id", a field of the request
}

message Member {
  string scope_field = 1;  // "organisation_id" or "project_id"
}

enum Open {
  OPEN_UNSPECIFIED = 0;
  OPEN_ANONYMOUS = 1;      // login discovery, before any session
  OPEN_AUTHENTICATED = 2;  // any caller with a session, such as "log out"
  OPEN_SUPERADMIN = 3;     // only a superadmin, under /admin
}
```

- Every RPC of the public API MUST carry exactly one access rule (D-437).
- A lint rule MUST fail an RPC without an access rule, or with `OPEN_UNSPECIFIED`.
- `scope_field` MUST name a field of the request that holds the ID of one scope.
- A list RPC MUST name the scope that it lists in, such as the project of a list of applications.
- The core MUST check the access rule on every request, in an interceptor, before the handler runs.
- The core MUST stop at start when a registered public method has no access rule or has `OPEN_UNSPECIFIED` (D-580).
- The same stop MUST happen for a permission rule with an empty `name`.
- The interceptor MUST answer `permission_denied` to a method without an access rule.
- An `OPEN_ANONYMOUS` method MUST answer even when the request carries an invalid or expired credential (D-579).
- An `OPEN_AUTHENTICATED` or `OPEN_SUPERADMIN` method MUST answer `unauthenticated` to an anonymous caller.
- An `OPEN_AUTHENTICATED` method MUST admit a member and a superadmin (D-655). It MUST show only what belongs to the caller.
- An `OPEN_SUPERADMIN` method MUST answer `permission_denied` to a caller who is no superadmin.
- A method with a permission MUST pass only a caller who holds it on the scope chain (§7).
- A `Member` rule MUST pass a person with a membership in the organisation of the scope. Others get `not_found` (§8).
- A `Member` rule on a project MUST also need `project.read` on that project, else `not_found` (D-442).
- `Member` serves `GetMyAccess`, `ListRoles`, `GetLandingProject`, `MarkProjectVisited`, and `ListProjects` without a further check.
- A `Member` or permission rule MUST answer `not_found` to a superadmin (D-393, D-438).
- A request that carries an `organisation_id` and a project of another organisation MUST end in `not_found`.
- A handler MUST NOT check permissions of its own RPC again, with one exception.
  An RPC whose scope lies in the stored object or in optional fields carries a `Member` rule.
  Its handler MUST then check the permission with `access.Allowed` on that scope, before any write.
  These RPCs are `CreateBinding`, `UpdateBinding`, `DeleteBinding`, `CreateInvite`, `ListInvites`, `RenewInvite`, and `EndInvite`.
- A second exception holds for `ListJobs`, `GetJob`, and `RetryJob` of `BackgroundJobService` (D-872).
  They carry `OPEN_AUTHENTICATED`, because the scope of each job lies in the stored job.
  Their handlers MUST check each job with `access.Allowed`, on the right and the scope that the job stores.
  A job that the caller may not see MUST answer `not_found`, also when the caller can read its project.
  A superadmin MUST see only the jobs with an empty scope, and a member never sees them (D-856).
- A third exception holds for `SaveValues` of `ApplicationService` (D-916).
  It carries `Member{project_id}`, because the level of the values decides the scope.
  Its handler MUST check `values.edit` with `access.Allowed` before any write.
  It checks on the application, or on the project for the level `PROJECT`.
- A fourth exception holds for `ApproveEnrolment` and `ConfirmEnrolment` of `LandscapeService` (D-966).
  Both carry `Permission{landscape.manage, landscape_id}`. Only an Administrator approves an enrolment.
  The handler of `ApproveEnrolment` MUST check a binding of Administrator on the organisation before any write.
  The handler of `ConfirmEnrolment` MUST approve as well when the caller holds that binding.
- `scope_field` MAY name a nested field with a dot, such as `project.id`.
- A handler MAY call `access.Allowed` for a second object that the request touches.
The protocol spec of D-284 fixes the protobuf package of the option.

### 4.1 The session cookie names the caller

```go
// Caller is who the authenticate step resolved a request to.
type Caller struct {
	Kind      CallerKind // Anonymous, Superadmin, or Member
	AccountID uuid.UUID  // zero for Anonymous
	SessionID uuid.UUID  // zero for Anonymous
	SudoUntil time.Time  // zero without sudo mode
}

// Sessions finds the caller behind the value of a session cookie.
type Sessions interface {
	FindCaller(ctx context.Context, value string) (Caller, error)
}

// RequireSudo fails with SUDO_REQUIRED unless the caller is in sudo mode.
func RequireSudo(ctx context.Context) error
```

- The interceptor MUST read only the session cookie of issuer spec §7. No other credential exists in version 0.6.0.
- A missing, unknown, ended, or expired session MUST resolve to `Anonymous`, never to an error (D-579).
- A session of an account of the kind `member` MUST resolve to `Member`.
- A failure of the database MUST answer `internal`. It MUST NOT resolve to `Anonymous`.
- The interceptor MUST look the session up on every request, so an ended session stops at once on every replica.

### 4.2 Protected actions need sudo mode

- `FindCaller` MUST set `SudoUntil` to zero when `sudo_until` of the session is null or past.
- `FindCaller` MUST compare with the clock of the database, in the query that finds the session.
- `RequireSudo` MUST answer `failed_precondition` with the reason `SUDO_REQUIRED` when `SudoUntil` is zero.
- `SUDO_REQUIRED` MUST live in `ApiErrorReason` (public API spec §10). Several areas use it.
- A handler MUST call `RequireSudo` after the access check and before any write.
- A refusal of `RequireSudo` MUST change nothing (D-757).
- Sudo mode MUST belong to the session, not to the organisation.
- The protected actions of version 0.6.0 are three (D-793).
  They are the reset of a member, the removal of a member, and granting or removing Administrator.
- Ending all sessions of a member and every other role change MUST NOT need sudo mode (D-781).
- `StartKeysetRotation` MUST need sudo mode too (keyset spec §10, D-1202).

## 5. The catalogue holds every permission

| Permission | Covers |
| --- | --- |
| `organisation.read` | the members and the settings of the organisation |
| `organisation.edit` | settings, sign-in, and trusted issuers |
| `webhook.edit` | endpoints and their log (D-710) |
| `role.edit` | custom roles |
| `role.bind` | bindings (D-441) |
| `serviceaccount.edit` | service accounts and claim rules |
| `project.create` | new projects |
| `project.read` | a project and its settings |
| `project.edit` | settings, repositories, credentials, registry entries, and integrations |
| `application.read` | applications, releases, and promotions |
| `application.edit` | applications, settings, and dependencies |
| `rollout.edit` | the rollout graph after the create, and "feedback required" (D-416, D-921) |
| `values.edit` | values of an application on every level, from the project to the landscape (D-523) |
| `release.create` | a release on demand (D-508) |
| `promotion.start` | promotions and rollbacks |
| `promotion.pause` | pausing and resuming a running promotion |
| `promotion.cancel` | cancelling a running promotion |
| `landscape.read` | landscapes, landscape groups, and their state |
| `landscapegroup.edit` | landscape groups |
| `landscape.manage` | landscapes, their enrolment, labels, and deploy mode (D-327, D-842) |
| `key.read` | keysets, keys, fingerprints, and the rotation state (D-1201) |
| `key.edit` | signing keys: starting a keyset rotation (D-1202) |
| `gate.override` | passing a failed gate in the control plane (D-444) |

- The catalogue MUST live in the protobuf, beside the access rule.
- A custom role MUST combine only permissions of the catalogue (D-433).
- A role MUST only allow. No role denies a permission (D-435).
- A binding on a landscape group or a landscape MUST carry only `landscape.read` and `gate.override` (D-432).
- A custom role MAY hold no permission. An approval rule then gives it meaning.
- A custom role on the organisation MAY carry `landscape.manage`. A binding on a project MUST NOT carry it (D-846).
- The catalogue holds no approval permission. Holding the role of an approval rule is enough (D-104).

## 6. Five built-in roles ship with fixed permissions

| Permission | Administrator | Project owner | Product manager | Developer | Viewer |
| --- | --- | --- | --- | --- | --- |
| `organisation.read` | org | no | no | no | no |
| `organisation.edit`, `webhook.edit`, `role.edit`, `serviceaccount.edit` | org | no | no | no | no |
| `project.create`, `landscapegroup.edit`, `landscape.manage`, `key.read`, `key.edit` | org | no | no | no | no |
| `gate.override` | org | no | no | no | no |
| `role.bind` | org | own | no | no | no |
| `project.read`, `application.read`, `landscape.read` | org | own | own | own | own |
| `project.edit` | org | own | no | no | no |
| `application.edit`, `values.edit`, `release.create`, `promotion.start`, `promotion.pause`, `promotion.cancel` | org | own | own | own | no |
| `rollout.edit` | org | own | own | no | no |

"org" means a binding on the organisation. "own" means the scope of the binding and everything below it.
"own" on the organisation grants nothing on the organisation itself, only on its projects.

- The built-in roles MUST hold the permissions of this table (D-448).
- The roles and their permissions MUST live in the code of this package. The database holds only the name of a role (D-678).
- The names in the database MUST be `administrator`, `project_owner`, `product_manager`, `developer`, and `viewer`.
- The proto enum `konfidence.access.v1alpha1.Role` MUST name them `ROLE_ADMINISTRATOR` to `ROLE_VIEWER`, beside `ROLE_UNSPECIFIED`.
- The order above MUST be the order of every list of roles.
- Administrator MUST exist only on the organisation (D-779). Every other role MAY sit on the organisation or on a project.
- A role on the organisation MUST count on every project of it (D-779).
- `webhook.edit` MUST stay unused by any RPC of version 0.6.0 (D-710).
- No organisation MAY change a built-in role.
- An organisation MAY define custom roles. Their names MUST NOT repeat a built-in name.

## 7. A binding counts on its scope and everything below it

- The scope chain of an application MUST be the application, its project, then the organisation (D-915).
- The scope chain of a project MUST be the project, then the organisation. The chain of an organisation is itself (D-571).
- The scope chain of a landscape MUST be the landscape, then the organisation. Its groups join it with bindings on groups (D-915).
- A method on one landscape MUST name `landscape_id` as its scope field (D-915).
  Its request also carries `organisation_id` for the REST path. A landscape of another organisation MUST end in `not_found` (D-920).
- The core MUST resolve the scope chain of the request scope before it reads bindings.
- An unknown application, project, or landscape MUST end in `not_found`, like one of another organisation.
- A binding MUST count when its scope lies on that chain (D-400).
- A landscape MAY sit in several landscape groups. Each of them MUST count as part of the chain.
- An RPC on a slot MUST count the chains of both its application and its landscape.
- The permissions of a caller MUST be the union of all counted bindings.
- The core MUST read the bindings from the database on every request (D-439).
- A change of a binding MUST apply to the next request of its subject.
- The session MUST carry only the identity and the groups of the person.

## 8. No access crosses an organisation

- Every scope MUST belong to exactly one organisation (D-047).
- A person MAY hold memberships in several organisations (D-387). Each request MUST run in exactly one of them.
- A request whose scope belongs to another organisation MUST end in `not_found`.
- A request for a scope that the caller cannot read MUST end in `not_found` (D-442).
- A request for a readable scope without the permission MUST end in `permission_denied`.
- A superadmin MUST reach only open methods, never one with a permission (D-393, D-655).
- A superadmin account MUST NOT hold a membership or a binding (D-438).

## 9. A member sees only what their roles reach

- A list of projects MUST hold only projects where the caller holds `project.read` (D-442).
- A list of landscapes MUST hold every landscape of the organisation, with name, labels, and deploy mode only (D-845).
- Any other field of a landscape MUST need `landscape.read` on the landscape or on a project it is granted to.
- `landscape.read` on a project MUST reach every landscape granted to that project.
- A landscape in open-deploy mode MUST count as granted to every project of its organisation (D-838).
- A landscape in grant mode MUST count as granted to a project only with an approved grant (grant spec §4).
- An administrator MUST see every project and every landscape of the organisation.
- Any principal MUST read the name and the slug of its organisations, and its own bindings.
- A member without any binding MUST see an empty organisation. The UI shows a designed empty page for it.
- `ListProjects` MUST filter to projects with `project.read`. An Administrator sees all of them.

### 9.1 RoleService tells a member what they may do

```proto
service RoleService {
  rpc ListRoles(ListRolesRequest) returns (ListRolesResponse);       // Member{organisation_id}
  rpc GetMyAccess(GetMyAccessRequest) returns (GetMyAccessResponse); // Member{organisation_id}
}

message ListRolesRequest { string organisation_id = 1; }
message ListRolesResponse { repeated RoleInfo roles = 1; }
message RoleInfo {
  Role role = 1;
  repeated string permissions = 2;
  bool organisation_only = 3;
}

message GetMyAccessRequest {
  string organisation_id = 1;
  string project_id = 2;                // optional
}
message GetMyAccessResponse {
  Role organisation_role = 1;           // ROLE_UNSPECIFIED without one
  Role project_role = 2;                // only with project_id
  repeated string permissions = 3;      // effective on the scope asked for
  bool can_invite = 4;                  // D-779, D-784 evaluated for that scope
}
```

| Method | Path |
| --- | --- |
| `ListRoles` | `GET /api/v1alpha1/organisations/{organisation_id}/roles` |
| `GetMyAccess` | `GET /api/v1alpha1/organisations/{organisation_id}/myAccess` |

- `RoleService` MUST live in the area `access`, served by this package.
- `ListRoles` MUST return the five built-in roles in the order of §6, without pages.
- `RoleInfo.permissions` MUST hold the permissions of §6 for the role. `organisation_only` is true only for Administrator.
- `GetMyAccess` with a `project_id` that the caller cannot read MUST end in `not_found` (D-442).
- `organisation_role` MUST name the role of the binding of the caller on the organisation.
- `project_role` MUST name the role of the binding of the caller on the project. It stays empty without `project_id`.
- `permissions` MUST be the union of every binding on the chain of the scope asked for (§7).
- On the organisation, `can_invite` MUST be true when the caller holds `role.bind` there.
- On a project, `can_invite` MUST be true with `role.bind` on the organisation.
- On a project, `can_invite` MUST also be true with `role.bind` on the project while the switch of D-784 is on.
- The UI MUST hide actions by `permissions` and `can_invite`, and MUST show the role in the header (D-779).
- The UI MUST show a role that the caller cannot grant as disabled, with the reason (D-779).

## 10. Nobody grants more than they hold

- `role.bind` MUST let a caller bind a role only on a scope where the caller holds the permission.
- The caller MUST also hold every permission of that role on that scope (D-441).
- Removing a binding MUST follow the same two rules.
- A role change MUST follow them for the old role and for the new role.
- A Project owner therefore cannot bind Administrator, nor change or remove an Administrator binding.
- Inviting to a project without `role.bind` on the organisation MUST need the switch of D-784.
  With the switch off, the core answers `permission_denied` with `INVITE_NOT_ALLOWED` (member spec).
- The core MUST refuse to remove the last Administrator binding of an organisation, with `LAST_ADMINISTRATOR`.
- Granting or removing Administrator MUST need sudo mode (§4.2, D-781).
- The core MUST refuse to delete a custom role while an approval rule or a binding names it.

### 10.1 Each action of version 0.6.0 checks one permission

| Action | Permission and scope | Extra rule |
| --- | --- | --- |
| list, read members, invites | `organisation.read` on the organisation | |
| read organisation settings | `organisation.read` on the organisation | |
| change organisation settings | `organisation.edit` on the organisation | etag (D-538) |
| create project | `project.create` on the organisation | `request_id` (D-541) |
| read project | `project.read` on the project | |
| change project (name, description) | `project.edit` on the project | etag |
| list bindings of a project (People) | `project.read` on the project | |
| create, change, delete a binding | `role.bind` on the scope of the binding | D-441 and §10; sudo for `administrator` granted or removed (D-781) |
| invite to the organisation | `role.bind` on the organisation | D-441 on the role |
| invite to a project | `role.bind` on the project | D-441; without `role.bind` on the organisation the switch MUST be on (D-784) |
| renew or end an invite | `role.bind` on the scope of the invite | the same switch rule |
| remove a member | `role.bind` on the organisation | sudo; refuse the last Administrator; refuse the caller (`MEMBER_SELF`, D-755) |
| reset a member (Administrator) | `role.bind` on the organisation | sudo; the member holds no other membership (D-780) |
| log a member out everywhere | `role.bind` on the organisation | no sudo (D-781) |

- Only Administrators hold `role.bind` on the organisation, so the last four rows are theirs alone.
- The specs of `member`, `binding`, `project`, and `organisation` MUST name these rules for their RPCs.


## 11. Service accounts hold bindings like people

- A service account MUST belong to one organisation (D-392).
- A service account MUST hold bindings like a person (D-436).
- A service account authenticates with an API token or with a token of a trusted issuer.
- A claim rule MUST name one trusted issuer and one or more claims with exact values.
- A token MUST match exactly one claim rule. The core MUST refuse a token that matches none or several.
- The core MUST store an API token only as its SHA-256 hash.
- An API token MUST expire after 90 days by default. An organisation MAY set up to one year (D-450).
- An Administrator MUST be able to issue a second token before revoking the first, so a rotation needs no downtime.
- People MUST NOT hold API tokens (D-392).

## 12. Groups of the identity provider refresh at login

- A group binding MUST name the group as the identity provider sends it.
- The core MUST read the groups of a person at each login and store them in the session (D-440).
- A changed group MUST apply from the next login of the person.
- An administrator MUST be able to end all sessions of a person in one call.

## 13. Approvals count people, not roles

- An approval MUST count only when the person holds the role of the rule on the chain of its object.
- One person MUST count once, even when they hold several matching roles (D-449).
- The person who started the promotion MAY approve it (D-447).
- An organisation setting MUST be able to forbid that. The setting is off by default.
- A second factor MUST put the person into sudo mode, for one hour by default (D-451).
- The configuration key `core.sudo.length` MUST set that length for the installation (D-793).
- An approval rule that needs a second factor MUST accept sudo mode.
  Outside it, the core answers `SUDO_REQUIRED`, and the dialog of D-757 renews sudo mode.
- `gate.override` MUST always need sudo mode (D-444).

## 14. The compiled table authorizes components

- The core MUST check every internal call against the compiled table of this package (D-277).
- The table MUST map each component name to the internal procedures it may call.
- The table MUST change only through code review. No configuration key extends it.
- The runtime spec fixes how the core learns the component of a caller.
- Version 0.6.0 of the table MUST hold one row, for `issuer`.
  It may call every method of `IssuerService`, and `Sign`, `Hmac`, `Encrypt`, and `Decrypt` of `KeyringService` (D-653, D-673).
- A call without a component MUST answer `permission_denied`. A caller that names several passes when the table allows one of them.
- The core MUST stop at start when the table names no method of an internal service. A single method without a row answers `permission_denied`.

## 15. The landscape keeps its own access

- The bridge chart MUST ship the ClusterRoles `konfidence-operator` and `konfidence-viewer` (D-445).
- Kubernetes RBAC MUST stay the only check on the landscape. The bridge spec fixes both roles.
- A binding of the control plane MUST NOT reach a custom resource on a landscape.

## 16. Conformance is tested through the public API

A violation of a structural rule fails here:

| Violation | Fails in |
| --- | --- |
| an RPC without an access rule | lint of the protobuf, and the start of the core (D-580) |
| a `scope_field` that names no field of the request | lint of the protobuf |
| a call of a configuration RPC in `kden` | review (D-446) |

These tests run against the core and the template database of the database spec.
Each states an outcome that a person or an operator notices.

| Test | Outcome |
| --- | --- |
| A Developer starts a promotion in their project | the promotion starts |
| A Viewer starts a promotion | `permission_denied` |
| A Project owner of project A reads project B | `not_found`, and B is missing from the list |
| A member of organisation X reads an object of organisation Y | `not_found` |
| An administrator removes a binding, and its subject calls again | the next call ends in `permission_denied` |
| A Project owner binds Administrator to a colleague on the organisation | `permission_denied` |
| A Project owner binds Developer to a member on their project | the member reads the project |
| A Project owner invites to their project while the switch of D-784 is off | `permission_denied` with `INVITE_NOT_ALLOWED` |
| A Project owner asks for their access on their project while the switch is on | `can_invite` is true |
| A Viewer asks for their access on their project | no `role.bind`, and `can_invite` is false |
| A Developer on the organisation opens any project | the project answers |
| The last Administrator removes their own Administrator binding | `LAST_ADMINISTRATOR`, and the binding stays |
| An Administrator grants Administrator outside sudo mode | `SUDO_REQUIRED`, and nothing changes |
| An Administrator changes a Developer to a Viewer outside sudo mode | the role changes |
| A member without any role lists the projects | the list is empty |
| A member of organisation X lists the roles of organisation Y | `not_found` |
| A token matches two claim rules | the core refuses the token |
| One person with two matching roles approves a rule that needs two | the rule still needs one more person |
| The starter approves, with self-approval forbidden | the approval does not count |
| A person overrides a gate more than one hour after their second factor | `SUDO_REQUIRED` |
| A superadmin reads a project | `not_found` |
| A member lists the organisations of the installation | `permission_denied` |
| A superadmin logs out | the next call with the old cookie answers `unauthenticated` |
| A person without a session lists the organisations | `unauthenticated` |
| A caller that names no component calls `IssuerService` on the internal port | `permission_denied`, and no session exists |
| A browser with an expired session cookie opens the login | the anonymous discovery call answers |
| A custom role with `gate.override` on the group `edge` overrides a gate outside `edge` | `permission_denied` |
| A Developer of project A edits an application of project A, then one of project B | the first edit passes, the second ends in `not_found` |
| An Administrator of organisation X sets the labels of a landscape of organisation Y | `not_found`, and the labels stay |
| A Developer of project A saves values of the project level of project B | `not_found`, and no values version exists |
| A Project owner on the organisation lists the keysets | `permission_denied`, because only Administrators hold `key.read` |

## 17. Access changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a permission | yes | Add it to the catalogue. Built-in roles get it only through a change of section 6. |
| Remove a permission | no | First remove it from every custom role, then from the catalogue. |
| Change a built-in role | yes | Change section 6 first, as a spec change, then the code. |
| Add an RPC | yes | Add its access rule in the same change. |
| Change the scope field of an RPC | no | Add the new field, move the access rule, then drop the old field. |

## 18. Version 0.12.0 does not cover these cases

- The events of the audit log (Q-398). P4b writes none, also not for "log out everywhere" (D-794).
- The audit entry of a gate override (D-444). It comes with the audit log after the MVP (D-1256).
- Custom roles, group bindings, and service accounts (D-779). The caller `service account` does not exist yet.
- Bindings on applications, landscape groups, and landscapes (D-571). Until they exist, a landscape group is no scope.
- An RPC that uses `webhook.edit` (D-710).
- The tables of custom roles and service accounts. The [binding spec](../binding/SPEC.md) holds the bindings, and the [account spec](../account/SPEC.md) the memberships.
- A test double for the handler tests of other capabilities.
- SCIM (D-395).
- The lint of the protobuf for access rules. An issue tracks it, and the start of the core guards until then (D-581).
