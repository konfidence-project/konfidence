# Member specification

**Version:** 0.2.0 · **Status:** draft · **Decisions:** D-300, D-394, D-410, D-438, D-472, D-476, D-568, D-652, D-656, D-670. Also D-672, D-676 to D-679, D-684, D-688. Also D-440, D-441, D-648, D-753, D-778 to D-782, D-784, D-785, D-793 to D-796, D-798, D-799
**Implementation plan:** `docs/plans/06-projects-and-roles.md`

The capability `member` lets a person accept an invite and replace a lost login.
It also lets Administrators invite people, list and remove members, reset them, and log them out.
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
| Invite | A link of the kind `invite` with an address, a role, a scope, and an inviter (D-796). |
| Scope of an invite | The organisation, or one project of it. |
| Invite ID | The ID of the link, with the prefix `inv_` (public API spec §6). |
| Sudo mode | The state of a session that may run a protected action (access spec §4.2). |
| Switch | The setting `project_owners_invite` of an organisation (D-784, organisation spec). |

## 3. Both links end in new login data and a session

```text
/invite#<token>, /reset#<token>
  │ CheckLink
  ├─ passkey:  BeginPasskey ──► FinishPasskey ────────────────────┐
  ├─ password: BeginPassword ──► key, QR code ──► FinishPassword ─┤ recovery codes
  │                                                               ▼
  │                              invite: account, membership, binding of the invite, session
  │                              reset:  earlier login data and sessions end, session
  └─ invite, and the address has an account: login ──► JoinOrganisation ──► membership, binding of the invite

Administrator, or Project owner with the switch on
  │ CreateInvite ──► member of the organisation, project scope: binding.Create, no link
  │              └─► anybody else: account.CreateInvite ──► invite link
  │ RenewInvite, EndInvite ──► account.link
  │ RemoveMember (sudo) ──► binding.DeleteForMember, account.DeleteMembership, at 0: account.EndSessions
  │ EndMemberSessions ──► account.EndSessions
  └ CreateMemberResetLink (sudo) ──► account.CreateMemberResetLink, only with one membership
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
  // OPEN_SUPERADMIN, sudo mode
  rpc CreateResetLink(CreateResetLinkRequest) returns (CreateResetLinkResponse);        // POST /api/v1alpha1/organisations/{organisation_id}/members/{account_id}:createResetLink
  // Rules of §4a. … is /api/v1alpha1/organisations/{organisation_id}.
  rpc ListMembers(ListMembersRequest) returns (ListMembersResponse);                    // GET …/members
  rpc GetMember(GetMemberRequest) returns (GetMemberResponse);                          // GET …/members/{account_id}
  rpc RemoveMember(RemoveMemberRequest) returns (RemoveMemberResponse);                 // POST …/members/{account_id}:remove
  rpc EndMemberSessions(EndMemberSessionsRequest) returns (EndMemberSessionsResponse);  // POST …/members/{account_id}:endSessions
  rpc CreateMemberResetLink(CreateMemberResetLinkRequest) returns (CreateMemberResetLinkResponse); // POST …/members/{account_id}:createMemberResetLink
  rpc CreateInvite(CreateInviteRequest) returns (CreateInviteResponse);                 // POST …/invites
  rpc ListInvites(ListInvitesRequest) returns (ListInvitesResponse);                    // GET …/invites
  rpc RenewInvite(RenewInviteRequest) returns (RenewInviteResponse);                    // POST …/invites/{invite_id}:renew
  rpc EndInvite(EndInviteRequest) returns (EndInviteResponse);                          // POST …/invites/{invite_id}:end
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

message CreateResetLinkRequest {
  string organisation_id = 1;
  oneof member {
    string account_id = 2;          // acc_…, from the list of administrators
    string email = 3;               // any member, by the address that the person tells the superadmin
  }
}
message CreateResetLinkResponse { ResetLink link = 1; }
message ResetLink { string url = 1; string email = 2; google.protobuf.Timestamp expire_time = 3; }

// Role and Binding come from konfidence.access.v1alpha1.
message Member {
  string account_id = 1;                         // acc_…
  string name = 2;
  string email = 3;
  Role organisation_role = 4;                    // ROLE_UNSPECIFIED without one
  int32 project_count = 5;
  google.protobuf.Timestamp last_login_time = 6; // empty before the first login
}
message MemberSession {
  string user_agent = 1;                         // raw; the UI derives browser and system
  string ip_address = 2;                         // empty when unknown
  google.protobuf.Timestamp login_time = 3;
  google.protobuf.Timestamp last_active_time = 4;
}

message ListMembersRequest { string organisation_id = 1; string filter = 2; int32 page_size = 3; string page_token = 4; }
message ListMembersResponse { repeated Member members = 1; string next_page_token = 2; int32 total_size = 3; }
message GetMemberRequest { string organisation_id = 1; string account_id = 2; }
message GetMemberResponse {
  Member member = 1;
  repeated Binding bindings = 2;                 // every binding in this organisation
  repeated MemberSession sessions = 3;           // live, newest activity first
  bool resettable = 4;                           // false with another membership (D-780)
}
message RemoveMemberRequest { string organisation_id = 1; string account_id = 2; }
message RemoveMemberResponse {}
message EndMemberSessionsRequest { string organisation_id = 1; string account_id = 2; }
message EndMemberSessionsResponse {}
message CreateMemberResetLinkRequest { string organisation_id = 1; string account_id = 2; }
message CreateMemberResetLinkResponse { ResetLink link = 1; }

message CreateInviteRequest {
  string organisation_id = 1;
  string email = 2;                              // 3 to 254 characters
  Role role = 3;                                 // not ROLE_UNSPECIFIED
  string project_id = 4;                         // empty for the organisation
}
message CreateInviteResponse {
  oneof result {
    InviteLink invite_link = 1;                  // a new invite
    Binding binding = 2;                         // a member of the organisation, bound to the project at once
  }
}
message InviteLink { string url = 1; string email = 2; google.protobuf.Timestamp expire_time = 3; }
message Invite {
  string id = 1;                                 // inv_…
  string email = 2;
  Role role = 3;
  string project_id = 4;                         // empty for the organisation
  string project_name = 5;
  string inviter_name = 6;                       // empty for an invite of a superadmin
  google.protobuf.Timestamp expire_time = 7;
  bool expired = 8;
}
message ListInvitesRequest { string organisation_id = 1; string filter = 2; int32 page_size = 3; string page_token = 4; string project_id = 5; }
message ListInvitesResponse { repeated Invite invites = 1; string next_page_token = 2; int32 total_size = 3; }
message RenewInviteRequest { string organisation_id = 1; string invite_id = 2; }
message RenewInviteResponse { InviteLink invite_link = 1; }
message EndInviteRequest { string organisation_id = 1; string invite_id = 2; }
message EndInviteResponse {}

enum MemberErrorReason {
  MEMBER_ERROR_REASON_UNSPECIFIED = 0;
  MEMBER_LINK_INVALID = 1;
  MEMBER_PASSKEY_INVALID = 2;
  MEMBER_SETUP_EXPIRED = 3;
  AUTHENTICATOR_CODE_INVALID = 4;
  MEMBER_ACCOUNT_EXISTS = 5;
  MEMBER_ACCOUNT_MISMATCH = 6;
  MEMBER_ALREADY_MEMBER = 7;
  MEMBER_SELF = 8;
  MEMBER_SEVERAL_ORGANISATIONS = 9;
  INVITE_NOT_ALLOWED = 10;
}
```

- Each call with a token MUST accept only a live link of the kind `invite` or `member_reset`. `JoinOrganisation` MUST accept only an invite.
- The token MUST travel in the body, never in the path or the query.
- An invite MUST need a name that is not only spaces. A reset MUST ignore the name.
- `ListMyOrganisations` MUST return every organisation of the caller, ordered by name. It has no pages, because a person belongs to few.
- `ListMyOrganisations` MUST return an empty list to a superadmin (D-438).
- `CreateResetLink` MUST create a link for any member of that organisation (D-780). Otherwise it answers `not_found`.
- `CreateResetLink` MUST find the member by `account_id` or by `email`, compared with `lower(email)` (D-689, D-807).
  With `email`, it uses the path `POST /api/v1alpha1/organisations/{organisation_id}/members:createResetLink`.
- `CreateResetLink` MUST call `access.RequireSudo` before it writes. It accepts a member of several organisations.
- `CreateResetLink` and `CreateMemberResetLink` MUST end the earlier reset link of the account (D-648).
- No call MUST take a `request_id` (D-656). Each create returns a token or acts at once and idempotently.

## 4a. Each management call checks the role of the caller

| Method | Access rule | Check of the handler |
| --- | --- | --- |
| `ListMembers`, `GetMember` | `organisation.read` on `organisation_id` | |
| `ListInvites` | `Member` on `organisation_id` | `organisation.read` on the organisation, or with `project_id` `role.bind` on that project |
| `RemoveMember` | `role.bind` on `organisation_id` | `MEMBER_SELF`, then `access.RequireSudo` (D-781) |
| `EndMemberSessions` | `role.bind` on `organisation_id` | `MEMBER_SELF`, no sudo mode (D-781) |
| `CreateMemberResetLink` | `role.bind` on `organisation_id` | `MEMBER_SELF`, `access.RequireSudo`, then one membership only (D-780) |
| `CreateInvite` | `Member` on `organisation_id` | `role.bind` on the scope of the request, D-441, and the switch |
| `RenewInvite`, `EndInvite` | `Member` on `organisation_id` | `role.bind` on the scope of the stored invite, D-441, and the switch |

- The scope of an invite is a project or the organisation. One `scope_field` cannot name both, so the handler checks it.
- The handler MUST check `role.bind` with `access.Allowed` on the scope, before any write (access spec §4).
- A project that the caller cannot read, or that belongs to another organisation, MUST answer `not_found`.
- A caller who reads the project but lacks `role.bind` on it MUST get `permission_denied`.
- The caller MUST hold every permission of the role on the scope, else `ROLE_NOT_GRANTABLE` (D-441).
- An invite to a project by a caller without `role.bind` on the organisation MUST need the switch on (D-784).
  With the switch off, it answers `INVITE_NOT_ALLOWED`. The handler reads the switch inside the lock of the organisation.
- `role.bind` on the organisation belongs to Administrators only. Removal, reset, and logout are therefore theirs (access spec §6).
- An account that is no member of the organisation MUST answer `not_found` from every call with an `account_id`.
- `RemoveMember`, `EndMemberSessions`, and `CreateMemberResetLink` MUST refuse the caller themself with `MEMBER_SELF` (D-785, D-805).
- An invite with the role `administrator` MUST call `access.RequireSudo`, because it grants Administrator (D-781, D-805).
- `RenewInvite` MUST check the address again. An address that now holds a membership answers `MEMBER_ALREADY_MEMBER` for an organisation invite (D-805).
- A new membership MUST end every live `member_reset` link of its account, in the same transaction (D-805).
  A person who joins a second organisation after an Administrator made the link is then safe (D-780).
- A Project owner lists the invites of their project with `project_id`. The switch of D-784 does not limit reading.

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
3. Open one transaction. Call `organisation.Lock` for an invite, or lock the row of the account for a reset.
4. Call `account.UseLink`. Of two finishes at once, exactly one then succeeds.
5. Check that the challenge or the setup is the one of step 1. Delete the challenge and the setup of the link.
6. For an invite, create the account with its login data, the membership, and the binding of the invite (D-796).
   The binding carries the role of the invite on its scope.
   For a reset, replace the login data of the account, and end its sessions (D-679).
7. Create a session that replaces the session of the caller. After the commit, set its cookie (login spec §5).

`JoinOrganisation` MUST run these steps in this order:

1. Find the live invite, or answer `MEMBER_LINK_INVALID`.
2. Answer `MEMBER_ACCOUNT_MISMATCH` unless the caller is the member with the invited address (D-677).
3. In one transaction, call `organisation.Lock`, call `account.UseLink`, and create the membership and the binding of the invite.

- Every call that changes an invite or a reset link MUST take the same lock first. No two calls then wait for each other.
  These are `CreateInviteLink`, `CreateResetLink`, `CreateMemberResetLink`, `CreateInvite`, `RenewInvite`, and `EndInvite`.
- A membership that exists already MUST NOT fail the call.
- A binding that exists already on the scope of the invite MUST keep its role. It MUST NOT fail the call.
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
| no such organisation, or the account is no member of it | `not_found` | `NOT_FOUND` |
| too many passwords are hashed at once | `unavailable` | `LOGIN_BUSY` of `AuthErrorReason` |
| the issuer fails otherwise, or misses its deadline of 5 s | `internal` | `INTERNAL` |

- Without a live challenge or setup, the core MUST look at the link again. A link that another call has used answers `MEMBER_LINK_INVALID`.

## 6a. An invite either binds a member at once or creates a link

`CreateInvite` MUST run these steps in this order:

1. Answer `invalid_argument` `ADMINISTRATOR_ON_PROJECT` of `AccessErrorReason` for `administrator` with a project (D-779).
   This check comes before the checks of §4a, which follow next.
2. Open one transaction and call `organisation.Lock`. Read the switch where §4a needs it.
3. Look up a member with the address, in any letter case, and a membership in the organisation.
4. On the organisation, such a member MUST end the call with `MEMBER_ALREADY_MEMBER` and change nothing (D-782).
5. On a project, such a member MUST get the binding through `binding.Create` at once, without a link (D-784, D-796).
   The response then holds the binding. A binding on that project answers `BINDING_EXISTS`.
6. For any other address, call `account.CreateInvite` with the caller as `CreatedBy`. The response holds the invite link.

- For an address without a membership, the answer MUST NOT show whether the address has an account (D-782).
  Code, fields, and the shape of the response MUST be the same with and without an account.
- The link page MAY still show it, through `CheckLink` (D-677, D-782).
- A new invite MUST end the earlier invite of the same organisation, address, and scope (account spec §7).
- `ListInvites` MUST parse `filter` through `listfilter.Parse` with the fields of this table:

| Method | Field | Operators | Matches |
| --- | --- | --- | --- |
| `ListInvites` | `text` | `:` | the address |
| `ListInvites` | `project_id` | `=` | the project of the invite, a `prj_` ID |
| `ListMembers` | `text` | `:` | the name or the address |
| `ListMembers` | `role` | `=` | the organisation role, such as `developer`, or `none` |

- A `project_id` value that is no valid `prj_` ID, and an unknown `role` value, MUST answer `INVALID_REQUEST` on `filter`.
- `ListInvites` MUST list the invites that nobody used or ended, live and expired, in the order of account spec §7a.
- `RenewInvite` MUST create an invite with the address, role, and scope of the old one, and the caller as inviter.
  `account.CreateInvite` ends the old invite in the same transaction (D-778, issuer spec §8).
- `RenewInvite` MUST NOT check memberships. Accepting the new link handles an existing membership (§6).
- `EndInvite` MUST end the invite through `account.EndInvite`. Its link then answers `MEMBER_LINK_INVALID`.
- `RenewInvite` and `EndInvite` MUST answer `not_found` for an invite of another organisation, and for an ended one.

## 6b. Removing a member deletes their bindings, and the last membership ends their sessions

`RemoveMember` MUST run these steps in this order:

1. Answer `MEMBER_SELF` when the account is the caller. Leaving an organisation is another flow (D-755).
2. Call `access.RequireSudo` (D-781, D-793).
3. Open one transaction and call `organisation.Lock`. Find the membership, or answer `not_found`.
4. Call `binding.DeleteForMember`. `binding.ErrLastAdministrator` MUST end the call with `LAST_ADMINISTRATOR`.
5. Call `project.ForgetMember` for the organisation.
6. Call `account.DeleteMembership`. When it returns 0 remaining, call `account.EndSessions` (D-781).

- The removed member MUST lose access to the organisation at once, because access reads bindings on every request (D-439).
- A member with other memberships MUST keep their sessions, and their access to the other organisations.

`EndMemberSessions` MUST find the membership, or answer `not_found`. It then calls `account.EndSessions`.

- `EndMemberSessions` MUST end every session of the person, in every organisation (D-440, D-781).

`CreateMemberResetLink` MUST run these steps in this order:

1. Call `access.RequireSudo` (D-780).
2. Open one transaction, call `organisation.Lock`, and lock the row of the account with `account.LockMember`.
3. Find the membership, or answer `not_found`.
4. Answer `MEMBER_SEVERAL_ORGANISATIONS` when `account.CountMemberships` is above 1. No link then exists (D-780).
5. Call `account.CreateMemberResetLink`. The response holds the reset link.

`GetMember` MUST return the member, every binding of the member in the organisation, and the live sessions of the person.

- `resettable` MUST be true only when the member holds no other membership (D-780).
- `ListMembers` MUST order by name, then by ID (account spec §9), and page as public API spec §7 requires.

## 6c. The management calls answer these failures

| Failure | Code | Reason |
| --- | --- | --- |
| a field breaks its rule, or `filter` is broken | `invalid_argument` | `INVALID_REQUEST` |
| `administrator` with a project | `invalid_argument` | `ADMINISTRATOR_ON_PROJECT` of `AccessErrorReason` |
| the caller lacks `role.bind` on the scope | `permission_denied` | `PERMISSION_DENIED` |
| the caller lacks a permission of the role (D-441) | `permission_denied` | `ROLE_NOT_GRANTABLE` of `AccessErrorReason` |
| an invite to a project without `role.bind` on the organisation, with the switch off | `permission_denied` | `INVITE_NOT_ALLOWED` |
| an invite on the organisation for an address with a membership | `already_exists` | `MEMBER_ALREADY_MEMBER` |
| a member already holds a binding on the project | `already_exists` | `BINDING_EXISTS` of `AccessErrorReason` |
| the caller removes themself | `failed_precondition` | `MEMBER_SELF` |
| the removal leaves the organisation without an Administrator | `failed_precondition` | `LAST_ADMINISTRATOR` of `AccessErrorReason` |
| an Administrator resets a member of several organisations | `failed_precondition` | `MEMBER_SEVERAL_ORGANISATIONS` |
| a removal or a reset outside sudo mode | `failed_precondition` | `SUDO_REQUIRED` of `ApiErrorReason` |
| no such member, project, or invite in the organisation | `not_found` | `NOT_FOUND` |

- A refused call MUST change nothing, the refusal of `RequireSudo` included (D-757).

## 7. The log holds IDs only

| Line at INFO | Attributes |
| --- | --- |
| `invite accepted` | `account_id`, `organisation_id`, `invite_id`, `role`, `project_id` |
| `invite created` | `invite_id`, `organisation_id`, `role`, `project_id`, `by_account_id` |
| `invite renewed` | `invite_id`, `ended_invite_id`, `organisation_id`, `by_account_id` |
| `invite ended` | `invite_id`, `organisation_id`, `by_account_id` |
| `member bound by invite` | `binding_id`, `account_id`, `organisation_id`, `project_id`, `by_account_id` |
| `member removed` | `account_id`, `organisation_id`, `by_account_id`, `sessions_ended` |
| `member sessions ended` | `account_id`, `organisation_id`, `by_account_id`, `sessions_ended` |
| `member reset link created` | `account_id`, `organisation_id`, `by_account_id` |
| `member reset finished` | `account_id` |

- These lines serve the operator. They are no audit log, and P4b writes none (D-794).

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
| a superadmin resets any member of that organisation | reset a Developer of two organisations as superadmin, expect a link |
| a superadmin resets nobody outside that organisation | ask for an account of another organisation, expect `not_found` and no link |
| a superadmin resets a member by address | reset a Developer by the address in another letter case, expect a link for that member |
| an address without a membership gets no link | reset by an address of another organisation, expect `not_found` and no link |
| an Administrator resets a member of one organisation | reset in sudo mode, expect a link, and the old login to fail after the finish |
| an Administrator cannot take over another organisation | reset a member of two organisations, expect `MEMBER_SEVERAL_ORGANISATIONS` and no link |
| a reset outside sudo mode changes nothing | let sudo mode expire, reset, expect `SUDO_REQUIRED` and no link |
| an invited Developer of a project joins with that role only | accept a project invite, expect the project in `ListProjects` and no organisation role |
| an existing member joins a project at once | invite a member to a project, expect a binding in the response, no link, and access at once |
| an invite reveals no account | invite an address with an account and one without, expect identical answers |
| an existing member cannot be invited twice | invite a member on the organisation, expect `MEMBER_ALREADY_MEMBER` and no link |
| a renewed invite replaces the old link | renew an invite, expect `MEMBER_LINK_INVALID` for the old token and success with the new one |
| an ended invite opens nothing | end an invite, expect `MEMBER_LINK_INVALID` and the invite gone from `ListInvites` |
| an expired invite stays in the list until it ends | expire an invite, expect it in `ListInvites` with `expired` |
| a Project owner adds people only with the switch on | invite to the own project with the switch off, expect `INVITE_NOT_ALLOWED`; switch on, expect a link |
| a Project owner grants no Administrator | invite with `ROLE_ADMINISTRATOR`, expect `ADMINISTRATOR_ON_PROJECT`; to the organisation, expect `permission_denied` |
| a removed member loses the organisation at once | remove a member of two organisations, expect `not_found` there and the other one to work |
| a removed member with no other organisation is logged out | remove the last membership, expect `unauthenticated` on the next call |
| the last Administrator stays | remove the only Administrator, expect `LAST_ADMINISTRATOR` and no change |
| an Administrator cannot remove themself | remove the own account, expect `MEMBER_SELF` |
| a removal outside sudo mode changes nothing | remove after sudo mode ended, expect `SUDO_REQUIRED`, then success after `FinishSudo` |
| an Administrator logs a member out everywhere without sudo | end the sessions of a member of two organisations, expect `unauthenticated` in both |
| the member list finds people by name and role | list with `text : "jon" AND role = "developer"`, expect only matching members and the right total |
| a broken filter tells the client why | list with `role > "x"`, expect `INVALID_REQUEST` on `filter` |
| a Developer sees no member list | list members as a Developer, expect `permission_denied` |
| nobody outside the organisation sees its members | list members as a member of another organisation, expect `not_found` |
| nobody but a superadmin creates a reset link | call it without a session and as a member, expect `unauthenticated` and `permission_denied` |
| a copy of the database holds no login secret | join with a password, expect no password, authenticator key, recovery code, or token in any table |
| the log names no person and no secret | run both flows, expect no name, address, token, password, code, or key in the log |

## 9. The flows change safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a link kind or a reason | yes | An old UI treats it as an invalid link or shows its generic error. |
| Add a filter field | yes | Add it to the table of §6a. An old client never sends it. |
| Add a role to invites | yes | `binding` adds the role first. Invites accept it from the next release on. |
| Change the life of a password setup | yes | Change the code. Live rows keep their expiry. |

## 10. Version 0.2.0 does not cover these cases

- The SCIM mark, and the rules for members from SCIM or single sign-on (D-778, D-780, D-785). They wait for D-395 and D-685 (D-795).
- Leaving an organisation (D-755, D-762). P4c brings it.
- The audit entry of "log out everywhere" (D-781). It follows with the audit log (D-794).
- Changing the login data while logged in. The settings page "Second factor" brings it.
- A notice to a person after a reset (D-672).
