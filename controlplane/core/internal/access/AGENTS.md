# controlplane/core/internal/access

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Every RPC carries exactly one access rule in the protobuf: a permission, a `Member` rule, or an open kind.
- `Member` passes any member of the organisation of the scope. On a project it also needs `project.read`.
- The interceptor checks the rule before the handler. A handler never checks its own RPC again.
- Exceptions: the binding and invite RPCs of §4, `BackgroundJobService`, `SaveValues`, and the enrolment approval.
- `BackgroundJobService` checks each job on its stored right and scope. `SaveValues` checks `values.edit` on the application or the project.
- `ApproveEnrolment` checks a binding of Administrator on the organisation. `ConfirmEnrolment` with that binding also approves (D-966).
- Only a superadmin can read a job with an empty scope. A hidden job answers `not_found`.
- The core refuses to start when a public RPC lacks an access rule.
- An anonymous RPC answers even when the request carries a stale or invalid credential.
- Read bindings from the database on every request. The session carries only identity and groups.
- The scope chains are application, project, organisation, and landscape, organisation. A role on the organisation counts on every project.
- A method on one landscape scopes by `landscape_id`. An open-deploy landscape counts as granted to every project.
- Permissions are the union of counted bindings.
- Another organisation, or a scope the caller cannot read, ends in `not_found`. A missing permission ends in `permission_denied`.
- The five built-in roles live in the code of this package and hold the permissions of section 6.
- Administrator exists only on the organisation. Nobody changes a built-in role per organisation.
- A caller binds, changes, or removes a role only when they hold all its permissions on that scope.
- A Project owner invites to a project only while the switch of the organisation is on.
- The last Administrator binding of an organisation stays.
- `RequireSudo` guards a reset, a removal of a member, and granting or removing Administrator. Call it after the check, before any write.
- `RoleService` returns the roles, and the role, the permissions, and `can_invite` of the caller.
- One person counts once toward an approval rule.
- Internal calls of components go through the compiled table. Only code review changes it. A call that names no component fails.
- The session cookie names the caller. A stale one means anonymous, and a failing database means `internal`.
- `OPEN_AUTHENTICATED` admits members and superadmins, and shows only what belongs to the caller.
- Test outcomes a person notices, through the public API, as section 16 lists.
