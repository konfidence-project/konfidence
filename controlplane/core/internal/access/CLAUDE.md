# controlplane/core/internal/access

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Every RPC carries exactly one access rule in the protobuf: a permission with its scope field, or an open kind.
- The interceptor checks the rule before the handler. A handler never checks its own RPC again.
- The core refuses to start when a public RPC lacks an access rule.
- An anonymous RPC answers even when the request carries a stale or invalid credential.
- Read bindings from the database on every request. The session carries only identity and groups.
- A binding counts on its scope and everything below it. Permissions are the union of counted bindings.
- Another organisation, or a scope the caller cannot read, ends in `not_found`. A missing permission ends in `permission_denied`.
- Roles only allow. Built-in roles hold the permissions of section 6, and nobody changes them per organisation.
- A caller binds a role only when they hold all its permissions on that scope.
- One person counts once toward an approval rule.
- Internal calls of components go through the compiled table. Only code review changes it.
- Test outcomes a person notices, through the public API, as section 16 lists.
