# Member specification

**Version:** 0.1.0 · **Status:** draft · **Decisions:** D-300, D-394, D-410, D-438, D-472, D-476, D-568, D-652, D-656, D-670. Also D-672, D-676 to D-679, D-684, D-688
**Implementation plan:** `docs/plans/05-member-login.md`

The capability `member` lets a person accept the invite of an organisation and replace a lost login.
Engineers and AI agents read this spec before they change these flows.
The package `konfidence.cloud/controlplane/core/internal/member` implements it.
`member` owns the service and the flows, and no table. `account` and `binding` own the tables (D-678).

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/member`.
"A client" means the UI or any other caller of the public port.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Member | An account of the kind `member`. It belongs to organisations through memberships. |
| Invite link | The URL `<publicURL>/invite#<token>` with a link of the kind `invite`. |
| Member reset link | The URL `<publicURL>/reset#<token>` with a link of the kind `member_reset` (D-679). |
| Login data | The password, the passkeys, the authenticator, and the recovery codes of a member. |
| Password setup | The row that holds an unfinished password with its authenticator (D-676, account spec §8c). |
| Authenticator | The app that shows one-time codes. |

## 3. Both links end in new login data and a session

```text
/invite#<token>, /reset#<token>
  │ CheckLink
  ├─ passkey:  BeginPasskey ──► FinishPasskey ────────────────────┐
  ├─ password: BeginPassword ──► key, QR code ──► FinishPassword ─┤ recovery codes
  │                                                               ▼
  │                              invite: account, membership, Administrator binding, session
  │                              reset:  earlier login data and sessions end, session
  └─ invite, and the address has an account: login ──► JoinOrganisation ──► membership, Administrator binding
```

- The core MUST call the issuer outside every transaction (D-300).
- The core MUST NOT store or log a plain password. It passes the password to `HashPassword` and drops it.
- WebAuthn options and responses MUST travel as JSON strings. The core MUST NOT parse them.

## 4. MemberService holds both flows

```proto
package konfidence.member.v1alpha1;

// proto/konfidence/member/v1alpha1/member_service.proto
service MemberService {
  // OPEN_ANONYMOUS. The token is the proof.
  rpc CheckLink(CheckLinkRequest) returns (CheckLinkResponse);                          // POST /api/v1alpha1/members:checkLink
  rpc BeginPasskey(BeginPasskeyRequest) returns (BeginPasskeyResponse);                 // POST /api/v1alpha1/members:beginPasskey
  rpc FinishPasskey(FinishPasskeyRequest) returns (FinishPasskeyResponse);              // POST /api/v1alpha1/members:finishPasskey
  rpc BeginPassword(BeginPasswordRequest) returns (BeginPasswordResponse);              // POST /api/v1alpha1/members:beginPassword
  rpc FinishPassword(FinishPasswordRequest) returns (FinishPasswordResponse);           // POST /api/v1alpha1/members:finishPassword
  // OPEN_AUTHENTICATED
  rpc JoinOrganisation(JoinOrganisationRequest) returns (JoinOrganisationResponse);     // POST /api/v1alpha1/members:join
  rpc ListMyOrganisations(ListMyOrganisationsRequest) returns (ListMyOrganisationsResponse);  // GET /api/v1alpha1/members:myOrganisations
  // OPEN_SUPERADMIN
  rpc CreateResetLink(CreateResetLinkRequest) returns (CreateResetLinkResponse);        // POST /api/v1alpha1/organisations/{organisation_id}/members/{account_id}:createResetLink
}

// token and response_json: the rules of setup spec §5.
message CheckLinkRequest { string token = 1; }
message CheckLinkResponse {
  LinkKind kind = 1;
  string email = 2;
  string organisation_name = 3;     // only for an invite
  bool account_exists = 4;          // only for an invite: a member holds the address
}
enum LinkKind { LINK_KIND_UNSPECIFIED = 0; LINK_KIND_INVITE = 1; LINK_KIND_RESET = 2; }

message BeginPasskeyRequest { string token = 1; string name = 2; }            // name: up to 100 characters
message BeginPasskeyResponse { string creation_options_json = 1; }
message FinishPasskeyRequest { string token = 1; string response_json = 2; }
message FinishPasskeyResponse {}

message BeginPasswordRequest { string token = 1; string name = 2; string password = 3; }   // password: 1 to 1024 bytes
message BeginPasswordResponse {
  string key = 1;                   // base32, 32 characters
  string otpauth_uri = 2;
}
message FinishPasswordRequest { string token = 1; string code = 2; }          // code: 6 digits
message FinishPasswordResponse { repeated string recovery_codes = 1; }        // 10

message JoinOrganisationRequest { string token = 1; }
message JoinOrganisationResponse { MyOrganisation organisation = 1; }

message MyOrganisation { string id = 1; string name = 2; string slug = 3; }   // id: org_…
message ListMyOrganisationsRequest {}
message ListMyOrganisationsResponse { repeated MyOrganisation organisations = 1; }

message CreateResetLinkRequest { string organisation_id = 1; string account_id = 2; }
message CreateResetLinkResponse { ResetLink link = 1; }
message ResetLink { string url = 1; string email = 2; google.protobuf.Timestamp expire_time = 3; }

enum MemberErrorReason {
  MEMBER_ERROR_REASON_UNSPECIFIED = 0;
  MEMBER_LINK_INVALID = 1;
  MEMBER_PASSKEY_INVALID = 2;
  MEMBER_SETUP_EXPIRED = 3;
  AUTHENTICATOR_CODE_INVALID = 4;
  MEMBER_ACCOUNT_EXISTS = 5;
  MEMBER_ACCOUNT_MISMATCH = 6;
}
```

- Each call with a token MUST accept only a live link of the kind `invite` or `member_reset`. `JoinOrganisation` MUST accept only an invite.
- The token MUST travel in the body, never in the path or the query.
- An invite MUST need a name that is not only spaces. A reset MUST ignore the name.
- `ListMyOrganisations` MUST return every organisation of the caller, ordered by name. It has no pages, because a person belongs to few.
- `ListMyOrganisations` MUST return an empty list to a superadmin (D-438).
- `CreateResetLink` MUST create a link only for an account with an Administrator binding on that organisation. Otherwise it answers `not_found`.
- `CreateResetLink` MUST end the earlier reset link of the account (D-648).
- No call MUST take a `request_id` (D-656).

## 5. Each begin call stores what its finish call needs

`BeginPasskey` and `BeginPassword` MUST run these steps in this order:

1. Find the live link of the token, or answer `MEMBER_LINK_INVALID`.
2. For an invite, answer `MEMBER_ACCOUNT_EXISTS` when a member holds the address.
3. Call the issuer outside every transaction:
   - `BeginPasskey` calls `BeginRegistration`. A reset uses the user handle of the account, and an invite a new one.
   - `BeginPassword` calls `HashPassword`, then `CreateAuthenticator` with the ID of the account. An invite draws the ID of the future account.
4. Store the passkey challenge or the password setup in one transaction. It replaces the earlier one of the link.

- The password rules of issuer spec §5.3 hold. A refused password MUST answer `INVALID_REQUEST` that names the field `password`.
- A password setup MUST live 1 hour (D-676).
- A wrong code MUST keep the password setup, so the key on the page stays valid.

## 6. Each finish call writes everything in one transaction

`FinishPasskey` and `FinishPassword` MUST run these steps in this order:

1. Find the live link, and its live challenge or password setup.
2. Call `FinishRegistration` or `ConfirmAuthenticator` of the issuer.
3. Open one transaction. Lock the row of the organisation for an invite, or the row of the account for a reset.
4. Call `account.UseLink`. Of two finishes at once, exactly one then succeeds.
5. Check that the challenge or the setup is the one of step 1. Delete the challenge and the setup of the link.
6. For an invite, create the account with its login data, the membership, and the Administrator binding.
   For a reset, replace the login data of the account, and end its sessions (D-679).
7. Create a session that replaces the session of the caller. After the commit, set its cookie (login spec §5).

`JoinOrganisation` MUST run these steps in this order:

1. Find the live invite, or answer `MEMBER_LINK_INVALID`.
2. Answer `MEMBER_ACCOUNT_MISMATCH` unless the caller is the member with the invited address (D-677).
3. In one transaction, lock the row of the organisation, call `account.UseLink`, and create the membership and the binding.

- `CreateInviteLink` and `CreateResetLink` MUST take the same lock before they change a link. No two calls then wait for each other.
- A membership or a binding that exists already MUST NOT fail the call.
- The database MUST keep one member per address. An invite that loses that race answers `MEMBER_ACCOUNT_EXISTS`.
- A link whose flow fails before step 7 MUST leave no account, no membership, and no binding.
- The time step of the setup code MUST count as used. A login with the same code then fails (D-684).
- `FinishPassword` MUST return the recovery codes once. No other call returns them.

| Failure | Code | Reason |
| --- | --- | --- |
| a field breaks its rule, or the password breaks issuer spec §5.3 | `invalid_argument` | `INVALID_REQUEST` |
| the token is wrong, used, ended, expired, or of another kind | `failed_precondition` | `MEMBER_LINK_INVALID` |
| no live passkey challenge, or the issuer refuses the response | `failed_precondition` | `MEMBER_PASSKEY_INVALID` |
| no live password setup, or another one than step 1 found | `failed_precondition` | `MEMBER_SETUP_EXPIRED` |
| the one-time code is wrong | `failed_precondition` | `AUTHENTICATOR_CODE_INVALID` |
| a member holds the invited address | `failed_precondition` | `MEMBER_ACCOUNT_EXISTS` |
| the caller of `JoinOrganisation` is another account | `failed_precondition` | `MEMBER_ACCOUNT_MISMATCH` |
| no such organisation, or the account does not administrate it | `not_found` | `NOT_FOUND` |
| too many passwords are hashed at once | `unavailable` | `LOGIN_BUSY` of `AuthErrorReason` |
| the issuer fails otherwise, or misses its deadline of 5 s | `internal` | `INTERNAL` |

- Without a live challenge or setup, the core MUST look at the link again. A link that another call has used answers `MEMBER_LINK_INVALID`.

## 7. The log holds IDs only

| Line at INFO | Attributes |
| --- | --- |
| `invite accepted` | `account_id`, `organisation_id` |
| `member reset link created` | `account_id`, `organisation_id`, `by_account_id` |
| `member reset finished` | `account_id` |

- No line and no error MUST hold a name, an address, or a token (D-652).
- The same holds for a password, a code, a key, and WebAuthn JSON.

## 8. Conformance is tested through the public API

The tests use the test issuer of setup spec §10. It also serves `CredentialService`.

| Outcome | Test |
| --- | --- |
| an invited person joins with a password | finish the invite, expect 10 recovery codes, a session, the organisation in `ListMyOrganisations`, and `ACTIVE` for the superadmin |
| an invited person joins with a passkey | finish the invite, expect a session and the organisation in `ListMyOrganisations` |
| a password without the authenticator creates nothing | call only `BeginPassword`, expect no session, no account, and an invite that still works |
| a person who mistypes the code tries again | finish with a wrong code, expect `AUTHENTICATOR_CODE_INVALID`, then success with the right one |
| an invite works once | finish it twice at the same time, expect one account and one `MEMBER_LINK_INVALID` |
| an expired or replaced invite opens nothing | move the expiry into the past, and create a new link, expect `MEMBER_LINK_INVALID` from every call for the old one |
| a reset link of a superadmin opens no member flow | call `CheckLink` with it, expect `MEMBER_LINK_INVALID` |
| a person with an account joins a second organisation | log in, join, expect both organisations in the list |
| an invite changes no existing account | begin with an invite for the address of a member, expect `MEMBER_ACCOUNT_EXISTS`, and the old login still works |
| nobody joins with the invite of another person | join as another member and as a superadmin, expect `MEMBER_ACCOUNT_MISMATCH` and an invite that still works |
| nobody sees an organisation they do not belong to | list as a member of one of two organisations, expect only that one |
| a reset ends every earlier login | finish a reset with a new password, expect the old session, passkey, and recovery codes to fail, and the new login to work |
| an unfinished reset changes nothing | create a reset link and begin, expect the old login to work |
| a superadmin resets only administrators of that organisation | ask for an account of another organisation, expect `not_found` and no link |
| nobody but a superadmin creates a reset link | call it without a session and as a member, expect `unauthenticated` and `permission_denied` |
| a copy of the database holds no login secret | join with a password, expect no password, authenticator key, recovery code, or token in any table |
| the log names no person and no secret | run both flows, expect no name, address, token, password, code, or key in the log |

## 9. The flows change safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a link kind or a reason | yes | An old UI treats it as an invalid link or shows its generic error. |
| Change the life of a password setup | yes | Change the code. Live rows keep their expiry. |

## 10. Version 0.1.0 does not cover these cases

- Invites from an administrator, and every role but `administrator`. P4b adds them (D-670).
- Who resets a person who belongs to several organisations (D-672).
- What an invite of an administrator reveals about an address with an account (D-677).
- Removing a member, and leaving an organisation.
- Changing the login data while logged in. The settings page "Second factor" brings it.
- A notice to a person after a reset (D-672).
