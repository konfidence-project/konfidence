# controlplane/core/internal/binding

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `binding` owns the schema `binding` with one table. No other package writes it.
- The permissions of a role live in the code of `access`. The table holds only the name of the role.
- Create the membership in the same transaction as the binding. A superadmin never holds one.
- Version 0.1.0 knows the role `administrator` on an organisation, and nothing else.
