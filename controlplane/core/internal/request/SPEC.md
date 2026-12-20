# Request ID specification

**Version:** 0.2.0 · **Status:** draft · **Decisions:** D-188, D-302, D-306, D-541, D-609, D-656, D-797, D-917, D-918
**Implementation plan:** `docs/plans/06-projects-and-roles.md`

The capability `request` keeps the request ID of each create or start for 24 hours.
A retry with the same ID then returns the first response and changes nothing (public API §9).
Engineers and AI agents read this spec before they write a handler that takes a `request_id`.
The package `konfidence.cloud/controlplane/core/internal/request` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/request`.
"A handler" means the Connect handler of a create or start method that calls `Do`.
"A client" means the UI, the Terraform provider, a CI system, or any other caller of the public port.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Request ID | A UUID that the client generates once per intended change and repeats on each retry. |
| Key | The caller, the full method name, and the request ID together. |
| Request hash | The SHA-256 of the deterministic protobuf encoding of the request, with `request_id` cleared. |
| Record | One row of `request.request`: the key, the request hash, and the stored response. |
| Retry | A second request with a key that has a live record. |

## 3. One call wraps the change and stores its response in the same transaction

```text
handler, InTx(tx)
  │ request.Do(ctx, tx, key, req, resp, run)
  │   ├─ pg_advisory_xact_lock(key) ── waits for a parallel retry to commit or roll back
  │   ├─ live record, same hash ─────► unmarshal response into resp, return nil
  │   ├─ live record, other hash ────► return REQUEST_ID_REUSED
  │   └─ no live record
  │        ├─ run() ─────────────────► the change of the handler, fills resp
  │        ├─ INSERT record ─────────► request.request
  │        └─ DELETE ≤ 100 expired ──► request.request, SKIP LOCKED
  ▼ COMMIT: the change and its record land together, or neither does
```

- `request` MUST own the schema `request` with the table `request`, and no other table.
- `request` MUST NOT open a transaction. `Do` takes the `db.Tx` of the handler (D-797).
- `request` MUST export no column. Only `Do` and `Find` read the table, and only `Do` writes it.

## 4. One table holds the records

`request.request`, with the common columns of db spec §7:

| Column | Type | Constraint |
| --- | --- | --- |
| `caller_id` | `uuid` | `NOT NULL`, the account of the caller |
| `method` | `text` | `NOT NULL`, the full procedure, such as `/konfidence.project.v1alpha1.ProjectService/CreateProject` |
| `request_id` | `uuid` | `NOT NULL` |
| `request_hash` | `bytea` | `NOT NULL`, 32 bytes |
| `response` | `bytea` | `NOT NULL`, the binary protobuf encoding of the response |
| `expires_at` | `timestamptz` | `NOT NULL`, `now() + interval '24 hours'` at insert, with an index |

- `(caller_id, method, request_id)` MUST be unique.
- `caller_id` MUST NOT carry a foreign key. A record ends within 24 hours, so no delete of an account waits for it.
- A record MUST NOT change. Rows carry no `version`.

## 5. Do runs the change once per key

```go
type Key struct {
	CallerID  uuid.UUID // access.Caller.AccountID
	Method    string    // connect.Spec.Procedure
	RequestID uuid.UUID // the request_id of the request
}

// Do runs run once per key and stores resp with the change, in tx.
// A retry with the same request fills resp from the record and skips run.
// A retry with another request returns failed_precondition with REQUEST_ID_REUSED.
func Do(ctx context.Context, tx db.Tx, key Key, req, resp proto.Message, run func() error) error
```

- `Do` MUST take a transaction-scoped advisory lock on the key before it reads the table.
- The lock key MUST hash the three parts of the key with a prefix of `request`. Other locks then never share it.
- A collision of two lock hashes MUST only make two requests wait for each other. It MUST NOT merge their records.
- `Do` MUST treat a record with `expires_at` at or before `now()` as absent.
- A live record with the same request hash MUST fill `resp` and return nil. `run` MUST NOT run.
- A live record with another request hash MUST return `failed_precondition` with `REQUEST_ID_REUSED` (public API §9).
- Without a live record, `Do` MUST call `run`. An error of `run` MUST return unchanged, and `Do` stores nothing.
- After `run` succeeds, `Do` MUST insert the record in `tx`. An expired record of the same key MUST be replaced.
- After the insert, `Do` MUST delete up to 100 expired records, skipping rows that another transaction locks.
- `Do` MUST build every error through `internal/apierror`.
- The handler MUST call `Do` after the access check and the validation of the chain. A refused request stores nothing.
- The handler MUST make every write of the change inside `run`, so a retry repeats none of them.
- `run` MUST cause no effect outside the database. Work that calls out goes into a job (db spec §5).

### 5.1 Find answers a retry before the handler calls another component

```go
// Find fills resp from a live record of the key and returns true.
// It returns false without a live record, and REQUEST_ID_REUSED for a record of another request.
func Find(ctx context.Context, q db.Reader, key Key, req, resp proto.Message) (bool, error)
```

- A handler that calls another component before its transaction MUST call `Find` first (D-917).
- When `Find` returns true, the handler MUST answer with `resp` and call nothing else.
- Otherwise the handler calls the component, then `Do` in its transaction. `Do` still decides.
- `Find` MUST take no lock, and MUST answer exactly as `Do` would for the record it reads.
- Two retries at the same moment MAY both call the component. `Do` keeps the first, and the handler drops the other result.

## 6. The request hash ignores only the request ID

- The hash MUST cover the deterministic binary encoding of the request (`proto.MarshalOptions{Deterministic: true}`).
- The hash MUST clear the top-level field `request_id` on a copy first. The request of the caller stays unchanged.
- Every other field MUST count, also the output-only fields of a resource in the request.
- Two requests that differ only in their request ID MUST hash the same.
- A key that names the same caller and method but another body MUST answer `REQUEST_ID_REUSED`, never the first response.

## 7. Only calls without a secret in their answer store a record

| Method | Takes `request_id` | Why |
| --- | --- | --- |
| `CreateProject` | yes | Terraform retries it (D-541). |
| `CreateBinding` | yes | Terraform retries it (D-541). |
| `CreateApplication`, `SaveValues`, `CreateLandscape`, `CreateLandscapeGroup` | yes | Terraform retries them (D-541, D-918). |
| `CreateCredential` | yes, with `Find` first | The keyring encrypts before the transaction (D-917). |
| `CreateRepository` | no | A known URL returns the first repository (D-918). |
| `CreateOrganisation`, `CreateInviteLink` | no | A stored response would keep the token of a link (D-656). |
| `AuthService`, `SuperadminService`, `MemberService` | no | The same reason, or the call acts at once and idempotently (D-656, design sheet §5.2). |
| `BeginSetup`, `FinishSetup` | no | A retry after a success answers `SETUP_CLOSED` (D-609). |

- A method whose response holds a token, a password, or a link MUST NOT call `Do`. The record would keep the secret for 24 hours.
- Each new create or start method MUST call `Do`, unless a decision exempts it.

## 8. Conformance is tested through the public API

The tests use `CreateProject`, the first user of `Do`.

| Outcome | Test |
| --- | --- |
| a Terraform retry makes one resource with the same answer | create twice with one request ID, expect two equal responses and one project |
| a changed body under the same ID is refused | create again with the same ID and another name, expect `REQUEST_ID_REUSED` and one project |
| two parallel retries make one resource | send the same create twice at once, expect two equal responses and one project |
| a failed create can be retried | let the first create fail validation, retry with the same ID and a valid body, expect the project |
| two people may use the same request ID | create as two Administrators with one ID, expect two projects |
| a request ID works again after a day | move the record's `expires_at` into the past, retry, expect a second project |
| old records disappear | insert 150 expired records, create once, expect at most 50 of them left |
| a retry calls no other component | create a credential twice with one request ID, expect one credential and one keyring call |

## 9. A record changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a user of `Do` | yes | Add the `request_id` field and wrap the writes of the handler in `run`. |
| Add a field to a request | yes | A retry that leaves it unset encodes the same bytes, because proto3 skips unset fields. |
| Add a field to a response | yes | A stored response lacks it. The client sees the default value. |
| Rename the method of a user | no | Records under the old name stop matching. Rename in a quiet hour, or accept one duplicate. |
| Change the lifetime of 24 hours | yes | Only new records take the new value. |

## 10. Version 0.2.0 does not cover these cases

- Named start methods, such as `StartPromotion`. They arrive with their slices and follow section 5.
- Service accounts as callers. `CallerID` then holds the service account (D-797 names only the caller).
- A hash that survives a reordering or a removal of request fields. Such a change makes old records fail as `REQUEST_ID_REUSED`.
- A limit on the size of a stored response.
