# controlplane/core/internal/binding

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `binding` owns the schema `binding` with one table. No other package writes it.
- The permissions of a role live in the code of `access`. The table holds only the name of the role.
- A binding sits on the organisation or on one project of it. Administrator exists only on the organisation.
- A subject holds one binding per scope. A role change replaces the role of that binding.
- Other packages write through `Create`, `ChangeRole`, `Delete`, and `DeleteForMember`, in their own transaction.
- Hold `organisation.Lock` before any write. Never leave an organisation without an Administrator.
- Create the membership in the same transaction as the binding, or earlier. A superadmin never holds one.
- `BindingService` checks D-441 on the old and the new role, and sudo mode for every Administrator change.
- Test outcomes a person notices, through the public API, as section 7 lists.
