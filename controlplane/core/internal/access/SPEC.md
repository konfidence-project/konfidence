# Access specification

**Version:** 0.5.0 · **Status:** draft · **Decisions:** D-040, D-047, D-076, D-104, D-277, D-341. Also D-390 to D-400, D-429 to D-451, D-508, D-523, D-579 to D-581, D-645, D-653 to D-655, D-673, D-677, D-678
**Implementation plan:** `docs/design/build-plan.md`: phases 5 and 6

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
permission + scope field ──► scope id from the request
  │
  ▼ scope chain: application ► project ► organisation
  │              landscape ► landscape groups ► organisation
  ▼ bindings of the caller, read from the database (D-439)
union of permissions on the chain
  │
  ├── organisation differs or nothing readable ─► not_found
  ├── permission missing ───────────────────────► permission_denied
  └── permission held ──────────────────────────► handler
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
  }
}

message Permission {
  string name = 1;         // "promotion.start"
  string scope_field = 2;  // "application_id", a field of the request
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
- A method with a permission MUST answer `permission_denied` to every caller with a session in version 0.5.0.
  No such method exists yet. P4b builds the check (D-670).
- A handler MUST NOT check permissions of its own RPC again.
- A handler MAY call `access.Allowed` for a second object that the request touches.

The protocol spec of D-284 fixes the protobuf package of the option.

### 4.1 The session cookie names the caller

```go
// Caller is who the authenticate step resolved a request to.
type Caller struct {
	Kind      CallerKind // Anonymous, Superadmin, or Member
	AccountID uuid.UUID  // zero for Anonymous
	SessionID uuid.UUID  // zero for Anonymous
}

// Sessions finds the caller behind the value of a session cookie.
type Sessions interface {
	FindCaller(ctx context.Context, value string) (Caller, error)
}
```

- The interceptor MUST read only the session cookie of issuer spec §7. No other credential exists in version 0.5.0.
- A missing, unknown, ended, or expired session MUST resolve to `Anonymous`, never to an error (D-579).
- A session of an account of the kind `member` MUST resolve to `Member`.
- A failure of the database MUST answer `internal`. It MUST NOT resolve to `Anonymous`.
- The interceptor MUST look the session up on every request, so an ended session stops at once on every replica.

## 5. The catalogue holds every permission

| Permission | Covers |
| --- | --- |
| `organisation.read` | the members and the settings of the organisation |
| `organisation.edit` | settings, sign-in, and trusted issuers |
| `role.edit` | custom roles |
| `role.bind` | bindings (D-441) |
| `serviceaccount.edit` | service accounts and claim rules |
| `project.create` | new projects |
| `project.read` | a project and its settings |
| `project.edit` | settings, repositories, credentials, and integrations |
| `grant.request` | grants between a project and a landscape (D-443) |
| `application.read` | applications, releases, and promotions |
| `application.edit` | applications, settings, and dependencies |
| `rollout.edit` | the rollout graph and "feedback required" (D-416) |
| `values.edit` | values of an application on every level, from the project to the landscape (D-523) |
| `release.create` | a release on demand (D-508) |
| `promotion.start` | promotions and rollbacks |
| `promotion.pause` | pausing and resuming a running promotion |
| `promotion.cancel` | cancelling a running promotion |
| `landscape.read` | landscapes, landscape groups, and their state |
| `landscapegroup.edit` | landscape groups |
| `landscape.enrol` | enrolment approvals (D-327) |
| `key.edit` | signing keys |
| `gate.override` | passing a failed gate in the control plane (D-444) |

- The catalogue MUST live in the protobuf, beside the access rule.
- A custom role MUST combine only permissions of the catalogue (D-433).
- A role MUST only allow. No role denies a permission (D-435).
- A binding on a landscape group or a landscape MUST carry only `landscape.read` and `gate.override` (D-432).
- A custom role MAY hold no permission. An approval rule then gives it meaning.
- The catalogue holds no approval permission. Holding the role of an approval rule is enough (D-104).

## 6. Five built-in roles ship with fixed permissions

| Permission | Administrator | Project owner | Product manager | Developer | Viewer |
| --- | --- | --- | --- | --- | --- |
| `organisation.read` | org | no | no | no | no |
| `organisation.edit`, `role.edit`, `serviceaccount.edit` | org | no | no | no | no |
| `project.create`, `landscapegroup.edit`, `landscape.enrol`, `key.edit` | org | no | no | no | no |
| `gate.override` | org | no | no | no | no |
| `role.bind` | org | own | no | no | no |
| `project.read`, `application.read`, `landscape.read` | org | own | own | own | own |
| `project.edit`, `grant.request` | org | own | no | no | no |
| `application.edit`, `values.edit`, `release.create`, `promotion.start`, `promotion.pause`, `promotion.cancel` | org | own | own | own | no |
| `rollout.edit` | org | own | own | no | no |

"org" means a binding on the organisation. "own" means the scope of the binding and everything below it.

- The built-in roles MUST hold the permissions of this table (D-448).
- The roles and their permissions MUST live in the code of this package. The database holds only the name of a role (D-678).
- Version 0.5.0 holds no role in the code, because nothing checks a permission yet. P4b adds the roles with the check (D-670).
- No organisation MAY change a built-in role.
- An organisation MAY define custom roles. Their names MUST NOT repeat a built-in name.

## 7. A binding counts on its scope and everything below it

- The core MUST resolve the scope chain of the request scope before it reads bindings.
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
- A list of landscapes MUST hold only landscapes granted to such a project.
- `landscape.read` on a project MUST reach every landscape granted to that project.
- An administrator MUST see every project and every landscape of the organisation.
- Any principal MUST read the name and the slug of its organisations, and its own bindings.
- A member without any binding MUST see an empty organisation. The UI shows a designed empty page for it.

## 10. Nobody grants more than they hold

- `role.bind` MUST let a caller bind a role only on a scope where the caller holds the permission.
- The caller MUST also hold every permission of that role on that scope (D-441).
- Removing a binding MUST follow the same two rules.
- The core MUST refuse to remove the last Administrator binding of an organisation.
- The core MUST refuse to delete a custom role while an approval rule or a binding names it.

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
- A second factor MUST put the person into sudo mode for one hour (D-451).
- A superadmin MAY change that length for the installation.
- An approval rule that needs a second factor MUST accept sudo mode. Outside it, the core sends the person to a fresh login (D-076, D-390).
- `gate.override` MUST always need sudo mode and MUST enter the audit log (D-444).

## 14. The compiled table authorizes components

- The core MUST check every internal call against the compiled table of this package (D-277).
- The table MUST map each component name to the internal procedures it may call.
- The table MUST change only through code review. No configuration key extends it.
- The runtime spec fixes how the core learns the component of a caller.
- Version 0.5.0 of the table MUST hold one row, for `issuer`.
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
| A Project owner binds Administrator to a colleague | `permission_denied` |
| A token matches two claim rules | the core refuses the token |
| One person with two matching roles approves a rule that needs two | the rule still needs one more person |
| The starter approves, with self-approval forbidden | the approval does not count |
| A person overrides a gate more than one hour after their second factor | the core sends them to a fresh login |
| A member without any binding opens the organisation | every list is empty |
| A superadmin reads a project | `not_found` |
| A member lists the organisations of the installation | `permission_denied` |
| A superadmin logs out | the next call with the old cookie answers `unauthenticated` |
| A person without a session lists the organisations | `unauthenticated` |
| A caller that names no component calls `IssuerService` on the internal port | `permission_denied`, and no session exists |
| A browser with an expired session cookie opens the login | the anonymous discovery call answers |
| A custom role with `gate.override` on the group `edge` overrides a gate outside `edge` | `permission_denied` |

## 17. Access changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a permission | yes | Add it to the catalogue. Built-in roles get it only through a change of section 6. |
| Remove a permission | no | First remove it from every custom role, then from the catalogue. |
| Change a built-in role | yes | Change section 6 first, as a spec change, then the code. |
| Add an RPC | yes | Add its access rule in the same change. |
| Change the scope field of an RPC | no | Add the new field, move the access rule, then drop the old field. |

## 18. Version 0.5.0 does not cover these cases

- The events of the audit log (Q-398).
- The check of permissions, the scope chain, and the permissions of the built-in roles. P4b adds them.
- The caller `service account`.
- The tables of custom roles and service accounts. The [binding spec](../binding/SPEC.md) holds the bindings, and the [account spec](../account/SPEC.md) the memberships.
- A test double for the handler tests of other capabilities.
- SCIM (D-395).
- The lint of the protobuf for access rules. An issue tracks it, and the start of the core guards until then (D-581).
