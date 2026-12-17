# Superadmin specification

**Version:** 0.2.0 · **Status:** draft · **Decisions:** D-393, D-486, D-600, D-605, D-632, D-646 to D-648, D-651, D-652. Also D-656 to D-659, D-666, D-679
**Implementation plan:** `docs/plans/05-member-login.md`

The capability `superadmin` lets a superadmin invite another one and replace a lost passkey.
Engineers and AI agents read this spec before they change these flows.
The package `konfidence.cloud/controlplane/core/internal/superadmin` implements it.
`superadmin` owns the service and the flows, and no table. The capability `account` owns the tables.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/superadmin`.
"A client" means the UI or any other caller of the public port.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Superadmin link | The URL `<publicURL>/setup#<token>` with a link of the kind `superadmin` (D-647). |
| Reset link | The URL `<publicURL>/reset#<token>` with a link of the kind `reset` (D-605). |
| Finish call | `FinishSuperadmin` or `FinishReset`. |

## 3. Both links end in a new passkey and a session

```text
superadmin ── CreateSuperadminLink ──► /setup#<token> ── BeginSuperadmin ── FinishSuperadmin ──► new account, passkey, session
superadmin ── CreateResetLink ───────► /reset#<token> ── BeginReset ─────── FinishReset ───────► same account, one more passkey, session
server ── konfidence superadmin reset ──► the same reset link
```

- The core MUST call the issuer outside every transaction, as the setup does (setup spec §3).
- WebAuthn options and responses MUST travel as JSON strings. The core MUST NOT parse them.

## 4. SuperadminService holds the list, the links, and both flows

```proto
package konfidence.superadmin.v1alpha1;

// proto/konfidence/superadmin/v1alpha1/superadmin_service.proto
service SuperadminService {
  // OPEN_SUPERADMIN
  rpc ListSuperadmins(ListSuperadminsRequest) returns (ListSuperadminsResponse);                    // GET  /api/v1alpha1/superadmins
  rpc CreateSuperadminLink(CreateSuperadminLinkRequest) returns (CreateSuperadminLinkResponse);     // POST /api/v1alpha1/superadmins:createLink
  rpc CreateResetLink(CreateResetLinkRequest) returns (CreateResetLinkResponse);                    // POST /api/v1alpha1/superadmins/{superadmin_id}:createResetLink
  // OPEN_ANONYMOUS. The token is the proof.
  rpc CheckLink(CheckLinkRequest) returns (CheckLinkResponse);                                      // POST /api/v1alpha1/superadmins:checkLink
  rpc BeginSuperadmin(BeginSuperadminRequest) returns (BeginSuperadminResponse);                    // POST /api/v1alpha1/superadmins:begin
  rpc FinishSuperadmin(FinishSuperadminRequest) returns (FinishSuperadminResponse);                 // POST /api/v1alpha1/superadmins:finish
  rpc BeginReset(BeginResetRequest) returns (BeginResetResponse);                                   // POST /api/v1alpha1/superadmins:beginReset
  rpc FinishReset(FinishResetRequest) returns (FinishResetResponse);                                // POST /api/v1alpha1/superadmins:finishReset
}

message Superadmin { string id = 1; string name = 2; string email = 3; }   // id: acc_…
message SuperadminLink { string url = 1; google.protobuf.Timestamp expire_time = 2; }

message ListSuperadminsRequest { int32 page_size = 1; string page_token = 2; }
message ListSuperadminsResponse { repeated Superadmin superadmins = 1; string next_page_token = 2; int32 total_size = 3; }
message CreateSuperadminLinkRequest {}
message CreateSuperadminLinkResponse { SuperadminLink link = 1; }
message CreateResetLinkRequest { string superadmin_id = 1; }
message CreateResetLinkResponse { SuperadminLink link = 1; }

// token: the pattern of setup spec §5. name, email, and response_json: the rules of BeginSetup and FinishSetup.
message CheckLinkRequest { string token = 1; }
message CheckLinkResponse { LinkKind kind = 1; string email = 2; }         // email only for a reset
enum LinkKind { LINK_KIND_UNSPECIFIED = 0; LINK_KIND_SETUP = 1; LINK_KIND_SUPERADMIN = 2; LINK_KIND_RESET = 3; LINK_KIND_MEMBER_RESET = 4; }
message BeginSuperadminRequest { string token = 1; string name = 2; string email = 3; }
message BeginSuperadminResponse { string creation_options_json = 1; }
message FinishSuperadminRequest { string token = 1; string response_json = 2; }
message FinishSuperadminResponse {}
message BeginResetRequest { string token = 1; }
message BeginResetResponse { string creation_options_json = 1; }
message FinishResetRequest { string token = 1; string response_json = 2; }
message FinishResetResponse {}

enum SuperadminErrorReason {
  SUPERADMIN_ERROR_REASON_UNSPECIFIED = 0;
  SUPERADMIN_LINK_INVALID = 1;
  SUPERADMIN_PASSKEY_INVALID = 2;
  EMAIL_TAKEN = 3;
}
```

- `CheckLink` MUST answer `LINK_KIND_SETUP` for every setup link, also for a used one. The UI then says that the installation is set up (D-632).
- `CheckLink` MUST answer the other kinds only for a live link.
- `CheckLink` MUST answer `LINK_KIND_MEMBER_RESET` without an address. `/reset` then goes on with the member spec.
- `CheckLink` MUST answer the address of the account for a reset link, because the page names it.
- Each flow MUST accept only a link of its own kind.
- The token MUST travel in the body, never in the path or the query.
- `ListSuperadmins` MUST page by ID. Open superadmin links MUST NOT appear in it (D-657).
- No call MUST take a `request_id` (D-656). No call removes a superadmin (D-651).

## 5. A finish call writes everything in one transaction

`BeginSuperadmin` and `BeginReset` MUST run these steps in this order:

1. Find the live link of the token, or answer `SUPERADMIN_LINK_INVALID`.
2. `BeginSuperadmin` only: answer `EMAIL_TAKEN` when another superadmin holds the address.
3. Call `BeginRegistration`. A reset uses the user handle, the name, and the address of the account.
4. Store the challenge in one transaction. It replaces any challenge of the link.

`FinishSuperadmin` and `FinishReset` MUST run these steps in this order:

1. Find the live link and its live challenge.
2. Call `FinishRegistration`.
3. Open one transaction, and call `account.UseLink` first. Of two finishes at once, exactly one then succeeds.
4. Check that the challenge is the one of step 1, and delete it.
5. Create the superadmin with the passkey, or add the passkey to the account of the reset.
6. Create a session that replaces the session of the caller, and set its cookie (login spec §5).

- Without a live challenge in step 1 or step 4, the core MUST look at the link again. A link that another call has used answers `SUPERADMIN_LINK_INVALID`.
- A reset MUST keep the earlier passkeys and sessions of the account (D-646).
- A reset MUST keep the setup closed (D-605).

| Failure | Code | Reason |
| --- | --- | --- |
| a field breaks its rule | `invalid_argument` | `INVALID_REQUEST` |
| the token is wrong, used, ended, expired, or of another kind | `failed_precondition` | `SUPERADMIN_LINK_INVALID` |
| no live challenge, or the issuer refuses the response | `failed_precondition` | `SUPERADMIN_PASSKEY_INVALID` |
| another superadmin holds the address | `already_exists` | `EMAIL_TAKEN` |
| no superadmin has this ID | `not_found` | `NOT_FOUND` |
| the issuer fails otherwise, or misses its deadline of 5 s | `internal` | `INTERNAL` |

## 6. The server prints a reset link too

```go
// ErrNotFound reports that no superadmin has the address.
var ErrNotFound = errors.New("superadmin: no superadmin has this address")

// CreateResetLinkByEmail creates a reset link in the transaction of its caller and returns its URL
// and the account.
func CreateResetLinkByEmail(ctx context.Context, tx db.Tx, publicURL *url.URL, email string) (accountID uuid.UUID, link string, expiresAt time.Time, err error)
```

- `konfidence superadmin reset <email>` MUST call it (commands spec §5, D-658).
- The address MUST match in any letter case.
- After the commit, the command MUST log `reset link created` to stderr, with the `account_id` only. No superadmin calls it, so `by_account_id` is missing (D-666).

## 7. The log holds IDs only

| Line at INFO | Attributes |
| --- | --- |
| `superadmin link created` | `by_account_id` |
| `superadmin created` | `account_id` |
| `reset link created` | `account_id`, and `by_account_id` for a link from the UI |
| `superadmin reset finished` | `account_id` |

- No line and no error MUST hold a name, an address, a token, a ceremony, or WebAuthn JSON (D-652).

## 8. Conformance is tested through the public API

The tests use the test issuer of setup spec §10.

| Outcome | Test |
| --- | --- |
| a second superadmin joins | create a link, finish it, expect two superadmins and a session that lists the organisations |
| an address that another superadmin holds is refused | begin with the address of the first one in capitals, expect `EMAIL_TAKEN` |
| a superadmin link works once | finish it twice at the same time, expect one new superadmin and one `SUPERADMIN_LINK_INVALID` |
| a superadmin with a lost passkey gets a new one | create a reset link, finish it, expect a session of the same account |
| the old passkey still works after a reset | log in with it, expect a session (D-646) |
| a new reset link ends the earlier one | create two for one account, expect `SUPERADMIN_LINK_INVALID` for the first |
| an expired link fails | move the expiry into the past, expect `SUPERADMIN_LINK_INVALID` |
| a reset link creates no second superadmin | call `BeginSuperadmin` with a reset link, expect `SUPERADMIN_LINK_INVALID` |
| an old setup link is told apart from a dead link | check a used setup link and a random token, expect `LINK_KIND_SETUP` and `SUPERADMIN_LINK_INVALID` |
| a member with a reset link reaches the right page | check a live member reset link, expect `LINK_KIND_MEMBER_RESET` |
| nobody without a session creates a link | call both link calls without a session, expect `unauthenticated` and no link |
| the only superadmin gets back in from the server | run `konfidence superadmin reset <email>`, finish the link, expect a session |
| an operator who mistypes the address learns it | run `konfidence superadmin reset` with an unknown address, expect `no superadmin has this address` and no link |
| a reset link from the server leaves a trace | run `konfidence superadmin reset <email>`, expect `reset link created` with the account ID, and no address or token in the log |
| the log names no person | run both flows, expect no name, address, or token in the log |

## 9. The flows change safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a link kind | yes | Add it to `LinkKind`. An old UI treats it as an invalid link. |
| Add a reason | yes | An old UI shows its generic error. |

## 10. Version 0.2.0 does not cover these cases

- The removal of a superadmin or of a passkey (D-646, D-651).
- A fresh passkey before a superadmin creates a link (D-659).
- The reset of an administrator of an organisation (D-410). The [member spec](../member/SPEC.md) fixes it.
