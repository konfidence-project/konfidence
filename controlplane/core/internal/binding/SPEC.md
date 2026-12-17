# Binding specification

**Version:** 0.1.0 · **Status:** draft · **Decisions:** D-302, D-306, D-400, D-432, D-438, D-441, D-448, D-571, D-670, D-678
**Implementation plan:** `docs/plans/05-member-login.md`

The capability `binding` owns the role bindings of an installation: who holds which role on which scope.
Engineers and AI agents read this spec before they write or read a binding.
The package `konfidence.cloud/controlplane/core/internal/binding` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/binding`.
"A caller" means another package of the core, such as `member`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Binding | One subject, one role, and one scope (access spec §2). |
| Built-in role | A role whose permissions live in the code of `access` (D-678). |
| Administrator binding | The binding of the role `administrator` on an organisation. |

## 3. The flow that adds a person writes the binding

```text
member.FinishPasskey, FinishPassword, JoinOrganisation (opener)
  │ InTx
  ├─► account.CreateMembership ──► account.membership
  └─► binding.CreateAdministrator ──► binding.binding
                                          │ exports.sql
organisation.ListOrganisations ◄──────────┘ who administrates an organisation
```

- `binding` MUST own the schema `binding` with the table `binding`, and no other table.
- `binding` MUST NOT open a transaction. Its write function takes the `db.Tx` of its caller.
- `exports.sql` MUST grant the columns `account_id`, `organisation_id`, and `role`.

## 4. One table holds the bindings

```sql
CREATE TYPE binding.role AS ENUM ('administrator');
```

`binding.binding`, with the common columns of db spec §7:

| Column | Type | Constraint |
| --- | --- | --- |
| `account_id` | `uuid` | `NOT NULL`, references `account.account (id)` `ON DELETE RESTRICT` |
| `organisation_id` | `uuid` | `NOT NULL`, references `organisation.organisation (id)` `ON DELETE RESTRICT`, with an index |
| `role` | `binding.role` | `NOT NULL` |

- `account_id`, `organisation_id`, and `role` together MUST be unique.
- A binding of version 0.1.0 counts on its whole organisation. P4b adds the project as a scope (D-571).

```go
// CreateAdministrator makes the account an administrator of the organisation.
func CreateAdministrator(ctx context.Context, tx db.Tx, accountID, organisationID uuid.UUID) error

// IsAdministrator reports whether the account administrates the organisation.
func IsAdministrator(ctx context.Context, r db.Reader, accountID, organisationID uuid.UUID) (bool, error)
```

- The caller MUST create the membership in the same transaction. A binding without a membership MUST NOT exist.
- The caller MUST NOT bind a superadmin account (D-438).

## 5. Conformance is tested through the flows that use a binding

The tests of the member spec and of the organisation spec cover both functions.
The ownership test of the database spec runs every query of `binding` as `core_binding`.

## 6. A binding changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a built-in role | yes | `ALTER TYPE … ADD VALUE` in a migration of its own. Use it from the next migration on. |
| Add a scope | yes | Add a nullable column. A binding without a value counts on its organisation. |

## 7. Version 0.1.0 does not cover these cases

- Every role but `administrator`, custom roles, and every scope below an organisation (D-571).
- Granting and removing a binding through the API, with the rules of access spec §10.
- Groups and service accounts as subjects.
