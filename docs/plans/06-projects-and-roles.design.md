# P4b design sheet: names that every spec of projects-and-roles shares

This sheet fixes the names, messages, columns, and rules that several specs of P4b share.
Each spec writer copies from here and keeps the house style of `docs/specs/TEMPLATE.md`.
Decisions: D-441, D-448, D-538, D-541, D-571, D-638, D-639, D-670, D-679, D-710, D-776 to D-800.
Where this sheet and a decision disagree, the decision wins. Report the conflict instead of guessing.
The specs written from it supersede it. It stays as the record of the spec gate and is not maintained.

## 1. Roles and permissions (access 0.6.0, binding 0.2.0)

- Built-in roles, as `binding.role` enum values: `administrator`, `project_owner`, `product_manager`, `developer`, `viewer`.
- Proto enum `konfidence.access.v1alpha1.Role`: `ROLE_UNSPECIFIED`, `ROLE_ADMINISTRATOR`, `ROLE_PROJECT_OWNER`, `ROLE_PRODUCT_MANAGER`, `ROLE_DEVELOPER`, `ROLE_VIEWER`.
- The catalogue (access §5) adds `webhook.edit`: endpoints and their log (D-710). Only Administrator holds it, on the organisation. No RPC uses it in P4b.
- Access §6 table stays as it is, plus `webhook.edit` in the row of `organisation.edit`. The roles live in Go code of `access`.
- A binding has exactly one scope: the organisation, or one project of it (D-571). `administrator` exists only on the organisation (D-779).
- A subject holds at most one binding per scope. A role change replaces the role of that binding (D-792: roles change through the row menu).
- A role on the organisation counts on every project of it (D-779, access §7).
- Scope chain in P4b: project → organisation. The chain of an organisation is itself.

### 1.1 The access rule gets a third kind

```proto
message AccessRule {
  oneof rule {
    Permission permission = 1;
    Open open = 2;
    Member member = 3;     // any member of the organisation that owns the scope, without a permission
  }
}
message Member { string scope_field = 1; }   // "organisation_id" or "project_id"
```

- `Member` passes a person with a membership in the organisation of the scope. Others get `not_found` (access §8).
- A project scope under `Member` also needs `project.read` on that project, else `not_found` (D-442).
  Use `Member` for: `GetMyAccess`, `ListRoles`, `GetLandingProject`, `MarkProjectVisited`, `ListProjects`.
- `ListProjects` filters to projects with `project.read` (access §9). An Administrator sees all.

### 1.2 Permission checks of P4b

| Action | Permission and scope | Extra rule |
| --- | --- | --- |
| list, read members, invites | `organisation.read` on the organisation | |
| read organisation settings | `organisation.read` on the organisation | |
| change organisation settings | `organisation.edit` on the organisation | etag (D-538) |
| create project | `project.create` on the organisation | `request_id` (D-541) |
| read project | `project.read` on the project | |
| change project (name, description) | `project.edit` on the project | etag |
| list bindings of a project (People) | `project.read` on the project | |
| create, change, delete a binding | `role.bind` on the scope of the binding | D-441 and access §10; sudo for `administrator` granted or removed (D-781) |
| invite to the organisation | `role.bind` on the organisation | D-441 on the role |
| invite to a project | `role.bind` on the project | D-441; without `role.bind` on the organisation the organisation switch MUST be on (D-784) |
| renew or end an invite | `role.bind` on the scope of the invite | the same switch rule |
| remove a member | `role.bind` on the organisation | sudo; refuse the last Administrator; refuse the caller themself (`MEMBER_SELF`, leaving is P4c, D-755) |
| reset a member (Administrator) | `role.bind` on the organisation | sudo; the member holds no other membership (D-780) |
| log a member out everywhere | `role.bind` on the organisation | no sudo (D-781) |

- `role.bind` on the organisation is held only by Administrators, so the last four rows are Administrator-only.
- D-441: the caller MUST hold every permission of the role on the scope. A Project owner therefore cannot bind Administrator.

### 1.3 RoleService (access area, package `access`)

```proto
service RoleService {
  rpc ListRoles(ListRolesRequest) returns (ListRolesResponse);       // Member{organisation_id}; GET /api/v1alpha1/organisations/{organisation_id}/roles
  rpc GetMyAccess(GetMyAccessRequest) returns (GetMyAccessResponse); // Member{organisation_id}; GET /api/v1alpha1/organisations/{organisation_id}/myAccess
}
message ListRolesRequest { string organisation_id = 1; }
message ListRolesResponse { repeated RoleInfo roles = 1; }   // the five built-in roles, in the order of §1, no pages
message RoleInfo { Role role = 1; repeated string permissions = 2; bool organisation_only = 3; }
message GetMyAccessRequest { string organisation_id = 1; string project_id = 2; }   // project_id optional
message GetMyAccessResponse {
  Role organisation_role = 1;           // ROLE_UNSPECIFIED without one
  Role project_role = 2;                // only with project_id
  repeated string permissions = 3;      // effective on the scope asked for
  bool can_invite = 4;                  // D-779, D-784 evaluated for that scope
}
```

The UI hides actions by `permissions` and `can_invite`, and shows the role in the header (D-779).

## 2. Bindings (binding 0.2.0, package `binding`, implements `konfidence.access.v1alpha1.BindingService`)

`binding.binding` gains `project_id uuid NULL` (references `project.project (id)` `ON DELETE RESTRICT`), and `version`.
- Unique `(account_id, organisation_id, project_id) NULLS NOT DISTINCT`. Drop the old unique on role.
- A check: `role <> 'administrator' OR project_id IS NULL`.
- `exports.sql` adds `project_id` and `id`.

```proto
service BindingService {
  rpc ListBindings(ListBindingsRequest) returns (ListBindingsResponse);    // project.read on project_id; GET /api/v1alpha1/organisations/{organisation_id}/projects/{project_id}/bindings
  rpc CreateBinding(CreateBindingRequest) returns (CreateBindingResponse); // role.bind on the scope; POST …/bindings
  rpc UpdateBinding(UpdateBindingRequest) returns (UpdateBindingResponse); // role.bind; PATCH …/bindings/{binding.id}
  rpc DeleteBinding(DeleteBindingRequest) returns (DeleteBindingResponse); // role.bind; DELETE …/bindings/{id}
}
message Binding {
  string id = 1;                 // bnd_…
  string account_id = 2;         // acc_…
  string name = 3; string email = 4;   // of the account, output only
  Role role = 5;
  string organisation_id = 6;
  string project_id = 7;         // empty on the organisation
  string etag = 8;
}
```
- Organisation-scope bindings use the paths below `/organisations/{organisation_id}/bindings`; project-scope ones the path above. The plan picks the exact `google.api.http` lines.
- `ListBindings` takes `filter` (§6: fields `text`, `role`), `page_size`, and `page_token`. It lists the people of one project.
  With `include_inherited`, it adds the organisation roles that count there, marked `inherited`. Order: name, then ID.
- `CreateBinding` needs a membership of the subject, takes `request_id`, and answers `BINDING_EXISTS` (`already_exists`) when the subject holds a binding on that scope.
- `UpdateBinding` takes `update_mask = ["role"]` and the etag.
- `DeleteBinding` and a change away from `administrator` MUST refuse the last Administrator binding: `failed_precondition` `LAST_ADMINISTRATOR`.
- A binding change and the removal of a member MUST lock the row of the organisation first.
  Two removals of the last two Administrators then cannot both pass.
- Other packages call these Go functions in their own transaction: `Create`, `ChangeRole`, `Delete`, and `DeleteForMember(accountID, organisationID)`.
  They also call `CountAdministrators` and `ForCaller(r, accountID, organisationID)`. `ForCaller` returns every binding of the caller in the organisation.
- Error enum `AccessErrorReason`: `BINDING_EXISTS`, `LAST_ADMINISTRATOR`, `ROLE_NOT_GRANTABLE` (D-441, `permission_denied`), `ADMINISTRATOR_ON_PROJECT` (`invalid_argument`), `NOT_A_MEMBER` (`failed_precondition`).

## 3. Sudo mode (issuer, login, internal-api, account, access, web; D-451, D-757, D-759, D-793)

- `account.session` gains: `sudo_until timestamptz` (null without sudo mode), `user_agent text NOT NULL DEFAULT ''` (cut to 512 bytes), `ip_address inet` (null when unknown), `last_active_at timestamptz NOT NULL DEFAULT now()`. The login time is `created_at`.
- A login is a second factor (issuer §5): `CreateSession` MUST set `sudo_until = now() + length`. The length comes from the configuration key `core.sudo.length`, a duration from `5m` to `12h`, default `1h`.
- `account.account` gains `last_login_at timestamptz` (null before the first login). `CreateSession` sets it for a member.
- `TouchSession(id)`: one `UPDATE … WHERE last_active_at < now() - interval '1 minute'`. The access chain calls it after it found the session (D-753, D-795).
- `RenewSudo(sessionID, until) (SessionValue, Session)`: new value hash and new `sudo_until` in one statement; every entry into sudo mode yields a new session value (issuer §7).
- `EndSudo(sessionID)`: `sudo_until = null`.
- `ListSessions(accountID)`: live sessions, newest activity first. `EndSessions(accountID) (int, error)`: deletes all.
- The access `Caller` carries `SessionID` and `SudoUntil`. `access.RequireSudo(ctx) error` returns `failed_precondition` with reason `SUDO_REQUIRED` when `SudoUntil` is null or past, by the database clock of the request. Handlers call it after the permission check and before any write.
- `SUDO_REQUIRED` joins `ApiErrorReason` (public API §10), because members, bindings, and later approvals use it.
- Public `AuthService` adds, all `OPEN_AUTHENTICATED`, forwarded to the issuer like the login (login §3):
  - `BeginSudo {}` → `{ string request_options_json = 1; bool code_allowed = 2; }`. Options empty when the account has no passkey. `code_allowed` true when it has an authenticator. A superadmin gets passkeys only.
  - `FinishSudo { oneof proof { string response_json = 1; string code = 2; } }` → `{ Session session = 1; }` and a new cookie.
  - `EndSudo {}` → `{ Session session = 1; }`.
  - `Session` gains `google.protobuf.Timestamp sudo_expire_time` (empty without sudo mode).
- Proof rules (D-759): the passkey MUST belong to the account of the session, with user verification. The code MUST be the next unused step of its authenticator (issuer §5). No password, no recovery code.
- A code counts as an attempt on the address hash of the account, as in login §4.2.
  A wrong proof answers `invalid_argument` with the auth reason `SUDO_FAILED`, and the session stays.
- Internal `IssuerService` adds `BeginSudo(session_id)` → the passkeys and whether an authenticator exists; `FindSudoAuthenticator(session_id)`; `RenewSudo(session_id, credential_id | step)` → the new cookie. Internal API spec §7b writes the exact messages.
- Sudo mode belongs to the session, not to the organisation.

## 4. Session data (account, login, issuer; D-753, D-795)

- The core reads the user agent from the request header and the IP address from the connection.
  `core.http.trustedProxies` (list of CIDRs, default empty) lets the core take the client from `X-Forwarded-For` instead, from the right, skipping trusted hops.
- For a login that the issuer finishes, `login` forwards the user agent and the IP address as headers.
  The headers are `Konfidence-Client-Agent` and `Konfidence-Client-Address`. The issuer passes both back in `CreateSession`. Login §3 "nothing but its message and the session ID" changes accordingly.
- `setup`, `superadmin`, and `member` take both from their own request.
- The browser and the system are parsed for display only. The core stores the raw user agent; the API returns it, and the UI derives "Firefox on macOS".

## 5. Members and invites (member 0.2.0, account 0.4.0)

### 5.1 Storage (account 0.4.0)

- `account.link` gains three columns for the kind `invite` only, checked by kind: `role binding.role` and `project_id uuid`, null for the organisation.
  The third is `created_by uuid`, null for the first invite that a superadmin sends. P3 invites carry `role = 'administrator'`.
  The schema `account` gets `USAGE` on the type through the exports of `binding`.
- `CreateInvite(tx, Invite{OrganisationID, Email, Role, ProjectID, CreatedBy})` ends earlier invites of the same organisation, address, **and scope** (D-648 per scope).
- `ListInvites(r, organisationID, filter, after, limit)`, `FindInvite(r, id)`, `EndInvite(tx, id)`.
- `DeleteMembership(tx, accountID, organisationID) (remaining int, error)`. The caller ends the sessions when `remaining == 0` (D-781).
- `ListMembers(r, organisationID, filter, after, limit)` joins the exported columns of `binding` for the organisation role, the project count, and the `role` filter. Order: name, then ID.
- `CountMemberships(r, accountID)` for D-780.

### 5.2 MemberService additions (area `member`, package `member`)

```proto
rpc ListMembers(ListMembersRequest) returns (ListMembersResponse);           // organisation.read; GET /api/v1alpha1/organisations/{organisation_id}/members
rpc GetMember(GetMemberRequest) returns (GetMemberResponse);                 // organisation.read; GET …/members/{account_id}
rpc RemoveMember(RemoveMemberRequest) returns (RemoveMemberResponse);        // role.bind on org, sudo; POST …/members/{account_id}:remove
rpc EndMemberSessions(EndMemberSessionsRequest) returns (EndMemberSessionsResponse);  // role.bind on org; POST …/members/{account_id}:endSessions
rpc CreateMemberResetLink(CreateMemberResetLinkRequest) returns (CreateMemberResetLinkResponse); // role.bind on org, sudo; POST …/members/{account_id}:createMemberResetLink
rpc CreateInvite(CreateInviteRequest) returns (CreateInviteResponse);        // role.bind on the scope; POST …/invites
rpc ListInvites(ListInvitesRequest) returns (ListInvitesResponse);           // organisation.read; GET …/invites
rpc RenewInvite(RenewInviteRequest) returns (RenewInviteResponse);           // role.bind on the scope; POST …/invites/{invite_id}:renew
rpc EndInvite(EndInviteRequest) returns (EndInviteResponse);                 // role.bind on the scope; POST …/invites/{invite_id}:end
```
- `Member { account_id, name, email, Role organisation_role, int32 project_count, Timestamp last_login_time }`.
- `GetMemberResponse { Member member; repeated access.v1alpha1.Binding bindings; repeated MemberSession sessions; bool resettable; }`.
  `resettable` is false when the member holds another membership (D-780). `MemberSession { string user_agent; string ip_address; Timestamp login_time; Timestamp last_active_time; }`.
- `ListMembers` filter fields: `text` (name or address), `role` (organisation role, or `none`).
- `CreateInviteRequest { organisation_id; string email; Role role; string project_id; }` →
  `CreateInviteResponse { oneof result { InviteLink invite_link = 1; access.v1alpha1.Binding binding = 2; } }`.
  An existing member of the organisation with a project scope gets the binding at once (D-784, D-796).
  An address with a membership and an organisation scope answers `MEMBER_ALREADY_MEMBER` (`already_exists`, D-782).
  For any other address, the answer MUST NOT show whether the address has an account. The dialog shows the same text (D-782).
- `Invite { id, email, Role role, project_id, project_name, inviter_name, Timestamp expire_time, bool expired }`. The invite ID is the link ID with the prefix `inv_` (public API §6 gets the row).
- `ListInvites` lists live and expired invites that nobody used or ended. Filter fields: `text` (address), `project_id`.
- `RenewInvite` ends the invite and returns a new `InviteLink` for the same address, role, and scope (D-778, issuer §8).
- No member call takes a `request_id` (D-656), because each create returns a token or acts at once and idempotently.
- Accepting an invite (`FinishPasskey`, `FinishPassword`, `JoinOrganisation`) writes the membership and the binding of the invite in one transaction (D-796).
- The `CreateResetLink` of superadmins MUST accept any member of the organisation, not only Administrators (D-780).
  A superadmin then resets a member of several organisations. The call needs sudo mode too.
- New reasons: `MEMBER_ALREADY_MEMBER`, `MEMBER_SELF`, `MEMBER_SEVERAL_ORGANISATIONS` (`failed_precondition`, D-780), `INVITE_NOT_ALLOWED` (`permission_denied`, the switch of D-784 is off).

## 6. Filter expressions (public API 0.7.0 §7a, D-798)

```text
filter = term { "AND" term }
term   = field ( "=" | ":" ) string
field  = lowercase letters and "_"
string = '"' { any character but '"' and '\', or '\"' or '\\' } '"'
```
- `=` matches exactly, `:` matches a substring without regard to case (Unicode simple case folding through PostgreSQL `lower`).
- Whitespace between tokens is free. `AND` is upper case. The expression has at most 8 terms and 512 bytes.
- Each list method lists its fields and their allowed operators. An unknown field, a wrong operator, or a broken expression answers `invalid_argument` with `INVALID_REQUEST` and a `BadRequest` on `filter`.
- A page token binds the filter, as §7 already states.
- One package parses it: `controlplane/core/internal/listfilter`, with a spec of its own (D-188).
  `Parse(expr string, fields map[string]Ops) (Filter, error)`; the owner of a query turns a `Filter` into its own SQL arguments. No package builds SQL from text.

## 7. Request IDs (request 0.1.0, D-797)

- Package `controlplane/core/internal/request`, schema `request`, table `request.request`: `caller_id uuid`, `method text`, `request_id uuid`, `request_hash bytea` (SHA-256 of the deterministic protobuf encoding without `request_id`), `response bytea`, `expires_at timestamptz` (24 h). Unique `(caller_id, method, request_id)`.
- `Do(ctx, tx, Key, req, resp proto.Message, run func() error) error` first takes an advisory lock on the key for the transaction.
  A stored row with the same hash fills `resp`. A row with another hash answers `REQUEST_ID_REUSED`.
  Without a row, `Do` runs `run` and stores `resp` in the same transaction. It deletes up to 100 expired rows and skips locked ones.
- Users in P4b: `CreateProject`, `CreateBinding`.

## 8. Projects (project 0.1.0, new capability `project`, area `project`)

- `project.project`: `organisation_id` (references organisation, index), `name` 1 to 100 characters not only spaces, `description text NOT NULL DEFAULT ''` 0 to 500 characters (D-776), `version`. Names are not unique (D-638).
- `project.last_project`: `account_id`, `organisation_id`, `project_id`, unique `(account_id, organisation_id)` (D-789, D-799).
- `exports.sql`: `project.id`, `organisation_id`, `name` (for invites and bindings).

```proto
service ProjectService {
  rpc ListProjects(ListProjectsRequest) returns (ListProjectsResponse);             // Member{organisation_id}, filtered to project.read; GET /api/v1alpha1/organisations/{organisation_id}/projects
  rpc GetProject(GetProjectRequest) returns (GetProjectResponse);                   // project.read on project_id; GET …/projects/{project_id}
  rpc CreateProject(CreateProjectRequest) returns (CreateProjectResponse);          // project.create on organisation_id, request_id; POST …/projects
  rpc UpdateProject(UpdateProjectRequest) returns (UpdateProjectResponse);          // project.edit on project.id, etag, mask name|description; PATCH …/projects/{project.id}
  rpc GetLandingProject(GetLandingProjectRequest) returns (GetLandingProjectResponse); // Member{organisation_id}; GET …/projects:landing
  rpc MarkProjectVisited(MarkProjectVisitedRequest) returns (MarkProjectVisitedResponse); // Member{project_id}; POST …/projects/{project_id}:markVisited
}
message Project { string id = 1; string organisation_id = 2; string name = 3; string description = 4; google.protobuf.Timestamp create_time = 5; string etag = 6; }
```
- `ListProjects` orders by name, then ID; filter field `text` (name : only). The project switcher pages with 50 and searches through `filter`.
- `GetLandingProject` returns the last project while the caller still reads it (D-789).
  Otherwise it returns the first readable project by name, or none (D-791).
- `MarkProjectVisited` writes the last project; the UI calls it when it opens a project other than the stored one.
- P4b deletes no project (D-777).

## 9. Organisation settings (organisation 0.3.0, area `organisation`, package `organisation`)

- `organisation.organisation` gains `project_owners_invite boolean NOT NULL DEFAULT false` (D-784) and `version`.

```proto
service OrganisationSettingsService {
  rpc GetOrganisationSettings(GetOrganisationSettingsRequest) returns (GetOrganisationSettingsResponse);       // organisation.read
  rpc UpdateOrganisationSettings(UpdateOrganisationSettingsRequest) returns (UpdateOrganisationSettingsResponse); // organisation.edit, etag, mask project_owners_invite
}
message OrganisationSettings { string organisation_id = 1; bool project_owners_invite = 2; string etag = 3; }
```
- The Terraform provider sets the switch; the UI is in addition. No configuration key, because it is a setting of one organisation, not of the installation.

## 10. Web (web 0.7.0)

Routes (D-638, D-777, D-778, D-787 to D-792, D-800). `<p>` is `<project name as slug>-<base32 ID>`, `<m>` is `<member name as slug>-<base32 ID>`.
The name part lowercases the name and turns each run of characters outside `a-z0-9` into one `-`, trimmed, at most 40 characters. Only the ID finds the resource.

| Path | Page |
| --- | --- |
| `/<slug>` | "Select project": tiles of the readable projects (D-789). Without any: the full screens of D-791 |
| `/<slug>/projects/<p>` | redirects to `…/applications` |
| `/<slug>/projects/<p>/applications` | "No applications" on the canvas, without a button until M1 (D-786) |
| `/<slug>/projects/<p>/fleet/overview`, `…/fleet/landscapes`, `…/fleet/landscape-groups` | empty canvas (D-800) |
| `/<slug>/projects/<p>/insights/metrics`, `…/insights/audit` | empty canvas |
| `/<slug>/projects/<p>/settings/general` | rename, description, etag banner (D-783) |
| `/<slug>/projects/<p>/settings/people` | table of D-792, invite dialog |
| `/<slug>/projects/<p>/settings/{repositories,values,registries,bundle-store,workload-identity}` | empty page (D-786) |
| `/<slug>/settings/members` | Members, tab Members and tab Invites with the switch of D-784 |
| `/<slug>/settings/members/<m>` | member page (D-778, D-785) |
| `/<slug>/settings/roles` | read-only permissions of each role (D-779) |
| `/<slug>/settings/sign-in`, `/<slug>/settings/security` | sign-in stays; Security empty |
| `/account/overview` | empty page in the settings layout with a back link (D-800) |

- After login, a member lands on `…/applications` of `GetLandingProject` (D-789); without one, on `/<slug>`.
- The top bar holds the logo, the project switcher, the disabled search, and the disabled approvals.
  It also holds the sudo indicator "Confirmed · 42 min" with "End now", and the avatar.
  The avatar menu holds the organisations, "Organisation settings" for Administrators, "Account settings", the theme, and the logout.
- The sudo dialog "Confirm it's you" opens on `SUDO_REQUIRED`, then repeats the same call (D-757).
- Tables page with 25 rows and "1–25 of 132" (D-792). The UI keeps the tokens of earlier pages for "previous".
- Pages of D-800 send no request beyond the shell. The shell sends `ListMyOrganisations`, `GetSession`, `GetMyAccess`, and `ListProjects` for the switcher.
- Figma frames P5 (e-mail field) and T14 (project settings entries) are provisional; the plan revisits them at gate B.

## 11. Open questions for gate A

- `CreateResetLink` accepts any member, but the console of a superadmin lists only Administrators.
  A superadmin therefore reaches a member of several organisations only through the API.
  Recommendation: the organisation page of a superadmin gets "Reset a member" with an address field, in this slice.
