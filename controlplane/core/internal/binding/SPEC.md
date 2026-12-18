# Binding specification

**Version:** 0.2.0 · **Status:** draft · **Decisions:** D-302, D-306, D-400, D-432, D-438, D-441, D-448, D-538, D-541, D-571, D-670, D-678. Also D-773, D-779, D-781, D-784, D-792, D-793, D-796, D-797, D-799
**Implementation plan:** `docs/plans/06-projects-and-roles.md`

The capability `binding` owns the role bindings of an installation: who holds which role on which scope.
Engineers and AI agents read this spec before they write or read a binding.
The package `konfidence.cloud/controlplane/core/internal/binding` implements it and serves `konfidence.access.v1alpha1.BindingService`.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/binding`.
"A caller" means another package of the core, such as `member`, or a client of `BindingService`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Binding | One subject, one role, and one scope (access spec §2). |
| Built-in role | A role whose permissions live in the code of `access` (D-678). |
| Scope of a binding | The organisation, or one project of it (D-571). |
| Administrator binding | The binding of the role `administrator`. It exists only on an organisation (D-779). |
| Inherited binding | A binding on the organisation, shown in the list of a project where it counts. |

## 3. Every write of a binding runs in the transaction of its caller

```text
BindingService (this package)          member: invite, accept, remove
  │ InTx                                 │ InTx
  ├─► organisation.Lock ◄────────────────┤
  ├─► request.Do (CreateBinding)         │
  └─► Create, ChangeRole, Delete ◄───────┴─ Create, DeleteForMember
            │
            ▼
      binding.binding ──► exports.sql ──► access (ForCaller), account, member, project
```

- `binding` MUST own the schema `binding` with the table `binding`, and no other table.
- `binding` MUST NOT open a transaction in its Go functions. Each write function takes the `db.Tx` of its caller.
- Only the handlers of `BindingService` in this package MAY open a transaction for a binding.
- `exports.sql` MUST grant the columns `id`, `account_id`, `organisation_id`, `project_id`, and `role`.

## 4. One table holds the bindings

```sql
CREATE TYPE binding.role AS ENUM ('administrator', 'project_owner', 'product_manager', 'developer', 'viewer');
```

`binding.binding`, with the common columns of db spec §7, `version` included:

| Column | Type | Constraint |
| --- | --- | --- |
| `account_id` | `uuid` | `NOT NULL`, references `account.account (id)` `ON DELETE RESTRICT` |
| `organisation_id` | `uuid` | `NOT NULL`, references `organisation.organisation (id)` `ON DELETE RESTRICT`, with an index |
| `project_id` | `uuid` | `NULL` on the organisation, references `project.project (id)` `ON DELETE RESTRICT`, with an index |
| `role` | `binding.role` | `NOT NULL` |

- `(account_id, organisation_id, project_id)` MUST be unique `NULLS NOT DISTINCT`. A subject holds one binding per scope.
- The old unique constraint on `(account_id, organisation_id, role)` MUST go.
- A check MUST hold `role <> 'administrator' OR project_id IS NULL` (D-779).
- A project of a binding MUST belong to the organisation of that binding.
- A role on the organisation MUST count on every project of it (access spec §7).
- The proto enum `Role` MUST map one to one onto `binding.role`. `ROLE_UNSPECIFIED` has no row.

## 5. Other packages write bindings through six functions

```go
// Binding is one row of binding.binding.
type Binding struct {
	ID             uuid.UUID
	AccountID      uuid.UUID
	OrganisationID uuid.UUID
	ProjectID      uuid.NullUUID // null on the organisation
	Role           Role
	Version        int64
}

// Create binds the account to the role on the scope.
func Create(ctx context.Context, tx db.Tx, b Binding) (Binding, error)

// ChangeRole replaces the role of one binding, read at the given version.
func ChangeRole(ctx context.Context, tx db.Tx, id uuid.UUID, version int64, role Role) (Binding, error)

// Delete removes one binding. Version 0 deletes whatever version is current.
func Delete(ctx context.Context, tx db.Tx, id uuid.UUID, version int64) error

// DeleteForMember removes every binding of the account in the organisation.
func DeleteForMember(ctx context.Context, tx db.Tx, accountID, organisationID uuid.UUID) error

// CountAdministrators counts the Administrator bindings of the organisation.
func CountAdministrators(ctx context.Context, r db.Reader, organisationID uuid.UUID) (int, error)

// ForCaller returns every binding of the account in the organisation.
func ForCaller(ctx context.Context, r db.Reader, accountID, organisationID uuid.UUID) ([]Binding, error)
```

| Error | Returned by | When |
| --- | --- | --- |
| `ErrNotAMember` | `Create` | the account holds no membership in the organisation |
| `ErrExists` | `Create` | the account holds a binding on that scope |
| `ErrAdministratorOnProject` | `Create`, `ChangeRole` | the role is `administrator` and the scope is a project |
| `ErrLastAdministrator` | `ChangeRole`, `Delete`, `DeleteForMember` | the write leaves the organisation without an Administrator binding |
| `db.ErrStale` | `ChangeRole`, `Delete` | the version does not match the row |

- The caller of a write function MUST hold `organisation.Lock` of the organisation first (organisation spec §6).
  Two removals of the last two Administrators then run one after the other, and the second fails.
- `Create` MUST read the membership from the exports of `account`. A binding without a membership MUST NOT exist.
- The caller MUST NOT bind a superadmin account (D-438). `ErrNotAMember` covers it, because a superadmin holds no membership.
- `ChangeRole`, `Delete`, and `DeleteForMember` MUST count Administrators after the write, inside the lock.
- `ChangeRole` and `Delete` MUST set `updated_at` and `version` as db spec §7 requires.
- The accept of an invite MUST write the membership and the binding of the invite in one transaction (D-796).
- `ForCaller` MUST read on every call. `access` calls it on every request (D-439).
- The Go functions MUST NOT check permissions. The access rule and the handler do (§6).

## 6. BindingService grants and removes roles through the API

```proto
service BindingService {
  rpc ListBindings(ListBindingsRequest) returns (ListBindingsResponse);    // project.read on project_id
  rpc CreateBinding(CreateBindingRequest) returns (CreateBindingResponse); // Member{organisation_id}, then role.bind on the scope
  rpc UpdateBinding(UpdateBindingRequest) returns (UpdateBindingResponse); // Member{organisation_id}, then role.bind on the stored scope
  rpc DeleteBinding(DeleteBindingRequest) returns (DeleteBindingResponse); // Member{organisation_id}, then role.bind on the stored scope
}

message Binding {
  string id = 1;                 // bnd_…
  string account_id = 2;         // acc_…
  string name = 3;               // of the account, output only
  string email = 4;              // of the account, output only
  Role role = 5;
  string organisation_id = 6;
  string project_id = 7;         // empty on the organisation
  string etag = 8;
  bool inherited = 9;            // output only: an organisation binding that counts on the listed project
}
```

| Method | Path |
| --- | --- |
| `ListBindings` | `GET /api/v1alpha1/organisations/{organisation_id}/projects/{project_id}/bindings` |
| `CreateBinding` | `POST …/bindings`, below the organisation or below the project |
| `UpdateBinding` | `PATCH …/bindings/{binding.id}`, below the organisation or below the project |
| `DeleteBinding` | `DELETE …/bindings/{id}`, below the organisation or below the project |

The plan fixes the exact `google.api.http` lines and the request messages.

- A binding on the organisation MUST use the paths below `/organisations/{organisation_id}/bindings`.
- A binding on a project MUST use the paths below `/organisations/{organisation_id}/projects/{project_id}/bindings`.
- `ListBindings` MUST list the people of one project, ordered by name, then by ID.
- `ListBindings` MUST take `filter`, `page_size`, and `page_token` (public API spec §7).
- The filter MUST accept `text` with `:` on the name or the address, and `role` with `=`.
- With `include_inherited`, `ListBindings` MUST add the organisation bindings that count on the project.
  Such an entry carries `inherited = true`. Its role changes on the member page, not in People.
- `CreateBinding` MUST take a `request_id` (D-541). It runs through `request.Do` (D-797).
- `UpdateBinding` MUST accept only `update_mask = ["role"]` and MUST carry the etag (D-538).
- `DeleteBinding` MUST take the etag. Without one it deletes the version that its checks read (public API spec §8).
  A change between the checks and the delete answers `STALE_ETAG`, so no check runs on an old role.
- The caller MUST hold every permission of the new role on the scope (D-441).
- A change or a removal MUST also need every permission of the old role on the scope (access spec §10).
- Granting `administrator`, and changing or removing an Administrator binding, MUST call `access.RequireSudo` (D-781).
- Each request MUST carry `organisation_id`, and `CreateBinding` also an optional `project_id` for its scope.
- The handler MUST check `role.bind` with `access.Allowed` (access spec §4). Update and delete use the scope of the stored binding.
- A binding on a project by a caller without `role.bind` on the organisation MUST need the switch of D-784 (D-812).
  With the switch off, it answers `permission_denied` with `PROJECT_OWNERS_MAY_NOT_ADD`. Changing and removing need it too.
- A binding of another organisation MUST answer `not_found`.
- The handler MUST check in this order: `role.bind` on the scope, `ADMINISTRATOR_ON_PROJECT`, D-441, sudo mode, then the writes.
- A refusal MUST change nothing.

### 6.1 Each refusal carries a reason

`AccessErrorReason` lives in `konfidence.access.v1alpha1`.

| Reason | Code | When |
| --- | --- | --- |
| `BINDING_EXISTS` | `already_exists` | the subject holds a binding on that scope |
| `LAST_ADMINISTRATOR` | `failed_precondition` | the change or removal leaves the organisation without an Administrator |
| `ROLE_NOT_GRANTABLE` | `permission_denied` | the caller lacks a permission of the role on the scope (D-441) |
| `ADMINISTRATOR_ON_PROJECT` | `invalid_argument` | the role `administrator` on a project (D-779) |
| `NOT_A_MEMBER` | `failed_precondition` | the subject holds no membership in the organisation |
| `PROJECT_OWNERS_MAY_NOT_ADD` | `permission_denied` | a Project owner adds a person while the switch of D-784 is off (D-812) |
| `SUDO_REQUIRED` | `failed_precondition` | an Administrator change outside sudo mode (`ApiErrorReason`) |
| `STALE_ETAG` | `aborted` | the etag does not match the row (`ApiErrorReason`) |

## 7. Conformance is tested through the public API

The ownership test of the database spec runs every query of `binding` as `core_binding`.
The check `role <> 'administrator' OR project_id IS NULL` fails a migration test that writes such a row.
These tests run against the core and the template database. Each states an outcome a person notices.

| Test | Outcome |
| --- | --- |
| An Administrator binds a member as Developer on a project | the member reads the project, and People lists them |
| An Administrator binds Developer to an address without a membership | `NOT_A_MEMBER`, and no binding exists |
| A Project owner binds a Developer while the switch is off | `PROJECT_OWNERS_MAY_NOT_ADD`, and no binding exists |
| An Administrator binds a second role to a member on the same project | `BINDING_EXISTS`, and the first role stays |
| An Administrator binds Administrator on a project | `ADMINISTRATOR_ON_PROJECT`, and no binding exists |
| A client retries `CreateBinding` with the same request ID | the same binding returns, and one binding exists |
| An Administrator changes a role from a stale etag | `STALE_ETAG`, and the role stays |
| An Administrator changes Developer to Viewer, and the member starts a promotion | `permission_denied` |
| The last Administrator changes their own role to Developer | `LAST_ADMINISTRATOR`, and the role stays |
| Two Administrators remove each other at the same time | one removal passes, and the other answers `LAST_ADMINISTRATOR` |
| A Developer on the organisation opens People of a project with `include_inherited` | the list shows them with an empty project |
| A Project owner filters People by `role = "viewer"` | only Viewers of the project appear |

## 8. A binding changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a built-in role | yes | `ALTER TYPE … ADD VALUE` in a migration of its own. Use it from the next migration on. Add it to access §6 first. |
| Add a scope | yes | Add a nullable column, and extend the unique constraint and the check. |
| Add a filter field | yes | Add it to §6 and to the list query in one change. |

## 9. Version 0.2.0 does not cover these cases

- Custom roles, groups, and service accounts as subjects (D-779).
- Scopes below a project: applications, landscape groups, and landscapes (D-571).
- The audit log of binding changes (D-794).
- A list of all bindings of an organisation. `GetMember` of the member spec shows the bindings of one member.
