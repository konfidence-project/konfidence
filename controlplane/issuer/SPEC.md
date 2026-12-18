# Issuer specification

**Version:** 0.4.0 · **Status:** draft · **Decisions:** D-027, D-052, D-079, D-120, D-129, D-142, D-386 to D-411. Also D-436 to D-440, D-450 to D-455, D-471 to D-489, D-598 to D-608, D-627, D-630 to D-634. Also D-644 to D-659, D-670 to D-688, D-744, D-745
**Implementation plan:** `docs/plans/05-member-login.md`

The issuer logs people in, keeps their sessions, and issues every token that the core accepts.
It also signs the statements that prove an action of a person to the signer.
Engineers and AI agents read this spec before they change a login path, a session rule, or a token.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/issuer`.
"The core" means `konfidence.cloud/controlplane/core` and its capability `account` (D-472).

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Account | One person in an installation. It holds memberships in organisations (D-387). |
| Built-in login | A login with a passkey, or with a password and a one-time code (D-389). |
| Single sign-on | A login through the identity provider of an organisation, by SAML or OIDC (D-396). |
| Discovery | The answer to an e-mail address: password, or the identity provider of a verified domain (D-386). |
| Session | The server-side record behind the session cookie (D-473). |
| Sudo mode | The hour after a second factor, in which actions that need one pass (D-451). |
| Access token | A signed envelope for one hour that names a person or a service account (D-484). |
| Statement | A signed envelope that proves one action of a person to the signer (D-485). |
| Link | A single-use URL to accept an invite, reset a second factor, or set up a superadmin. |
| Pepper | The secret HMAC key that the keyring applies to every password hash (D-489). |
| Public URL | The top-level key `publicURL`, which the runtime hands to the issuer (runtime spec §11.3, D-602). |
| Relying party ID | The host of the public URL. Every passkey of the installation belongs to it. |
| Ceremony | The state of one passkey registration between its two calls. The core stores it, and the issuer reads it. |

## 3. The core forwards logins to the issuer, and the keyring signs

```text
browser, kden, CI
  │ Connect calls, /auth/…   (one origin, D-468, D-473)
  ▼
core, public port ──── session lookup, token check, roles (access spec)
  │ forwards AuthService and /auth/
  ▼
issuer ──── internal API of the core ──► core ──┬─► schema account
  │                                              ├─► keyring or KMS: Sign, HMAC (D-488)
  │                                              └─► job for the notifier: invites, reset links (D-487)
  ├── SAML and OIDC ───────────────────────────► identity provider of the organisation
  └── RFC 8693 exchange ───────────────────────► trusted issuer of a service account (JWKS)
```

- The core MUST forward the Connect service `konfidence.auth.v1alpha1.AuthService` and every path under `/auth/` to the issuer.
- The issuer MUST NOT listen on a port that outside clients reach. Only the core calls it.
- The issuer MUST reach accounts, memberships, credentials, and sessions only through the internal API of the core (D-472).
- The issuer MUST hold no private key. The keyring, or the KMS when configured, signs and applies the pepper (D-488).
- The issuer MUST reach the keyring and the notifier only through the core (D-117). It calls no component directly.
- The core MUST call `PasskeyService` and `CredentialService` (internal API spec §7a) through `CoreEnv.Dial`, outside every transaction (D-300, D-600).
- The internal API spec §7b fixes `IssuerService` and the headers of a forwarded call (D-653).
- Version 0.4.0 runs the issuer only in the process of the core (runtime spec §8.1).

## 4. Discovery answers from the verified domain only

```proto
service AuthService {
  rpc Discover(DiscoverRequest) returns (DiscoverResponse);          // OPEN_ANONYMOUS
  rpc LoginPassword(LoginPasswordRequest) returns (LoginPasswordResponse);  // OPEN_ANONYMOUS
  rpc VerifyCode(VerifyCodeRequest) returns (VerifyCodeResponse);    // OPEN_ANONYMOUS
  rpc UseRecoveryCode(UseRecoveryCodeRequest) returns (UseRecoveryCodeResponse);                 // OPEN_ANONYMOUS
  rpc ConfirmAuthenticator(ConfirmAuthenticatorRequest) returns (ConfirmAuthenticatorResponse);  // OPEN_ANONYMOUS
  rpc BeginPasskey(BeginPasskeyRequest) returns (BeginPasskeyResponse);     // OPEN_ANONYMOUS
  rpc FinishPasskey(FinishPasskeyRequest) returns (FinishPasskeyResponse);  // OPEN_ANONYMOUS
  rpc GetSession(GetSessionRequest) returns (GetSessionResponse);    // OPEN_AUTHENTICATED
  rpc Logout(LogoutRequest) returns (LogoutResponse);                // OPEN_AUTHENTICATED
}
```

- The comment of each RPC names its access rule (access spec §4).
- Version 0.4.0 MUST hold every method but `Discover`. The slice of single sign-on adds it (D-685).

- `Discover` MUST read only the domain of the address and the verified domains of all organisations (D-399).
- A verified domain of an organisation with single sign-on MUST yield the redirect to its provider.
- Every other address MUST yield the password field, whether or not an account exists (D-386).
- `/<slug>/login` MUST yield the provider of that organisation without an address (D-388).
- An organisation with single sign-on MUST send a person who entered with a built-in login to its provider first (D-387).

## 5. A built-in login needs two factors

- A password login MUST ask for a one-time code before it creates a session (D-389).
- A passkey login MUST require user verification and counts as both factors (D-475).
- An account MAY hold several passkeys. The relying party ID MUST be the host of the public URL (D-602).
- A passkey MUST be accepted only from the origin of the public URL.
- One-time codes MUST follow RFC 6238: HMAC-SHA-1, 6 digits, 30 s steps, one step of tolerance (D-474).
- A code MUST work only when its step is later than the last used step of the account.
  The core checks that in `FinishCodeLogin`, and the issuer answers `LOGIN_FAILED` (internal API spec §7b).
- Each account with a password MUST get 10 recovery codes. Each works once, and the core stores only their hashes.
- An account without a password, such as a superadmin, MUST NOT get recovery codes (D-599). A reset link replaces them (D-605).
- Once single sign-on is on, built-in logins MUST work only for administrators who already had both factors (D-397).

### 5.1 The issuer registers passkeys for the core and keeps no state

The issuer creates the options of a registration and verifies its response (D-600).
The core stores the ceremony between both calls, and the passkey after them.

```proto
package konfidence.internal.issuer.v1;

// proto/konfidence/internal/issuer/v1/passkey_service.proto
service PasskeyService {
  rpc BeginRegistration(BeginRegistrationRequest) returns (BeginRegistrationResponse);
  rpc FinishRegistration(FinishRegistrationRequest) returns (FinishRegistrationResponse);
}

message BeginRegistrationRequest {
  bytes user_handle = 1;          // 32 random bytes that the core chose for the account
  string user_name = 2;           // the name that the authenticator shows, see the label rule
  string user_display_name = 3;
}

message BeginRegistrationResponse {
  string creation_options_json = 1; // PublicKeyCredentialCreationOptionsJSON of WebAuthn Level 3
  bytes ceremony = 2;               // opaque to the core, stored and returned unchanged
}

message FinishRegistrationRequest {
  bytes ceremony = 1;
  bytes user_handle = 2;
  string response_json = 3;         // RegistrationResponseJSON of WebAuthn Level 3
}

message FinishRegistrationResponse {
  bytes credential_id = 1;
  bytes public_key = 2;             // COSE_Key
  uint32 sign_count = 3;
  bytes aaguid = 4;
  repeated string transports = 5;
  bool backup_eligible = 6;
  bool backup_state = 7;
}
```

| Rule of a registration | Value | Decision |
| --- | --- | --- |
| Relying party ID | the host of the public URL | D-602 |
| Allowed origin | the origin of the public URL, and no other | D-602 |
| Relying party name | `Konfidence` | none |
| Resident key | `required`, so the passkey is discoverable | D-608 |
| User verification | `required` | D-475, D-608 |
| Attestation | `none` | D-608 |
| Timeout of the options, and life of the ceremony | 5 minutes | D-608 |

- The issuer MUST build the registration on `github.com/go-webauthn/webauthn` v0.18.2.
- The issuer MUST read the relying party ID and the origin only from the public URL. No other key sets them.
- The constructor of the issuer MUST fail while the public URL is empty (D-602).
- The issuer MUST NOT store a ceremony, a challenge, or a passkey. `PasskeyService` calls nothing on the core.
- `creation_options_json` MUST hold the member `publicKey` of the options, as JSON that `PublicKeyCredential.parseCreationOptionsFromJSON()` reads.
- `ceremony` MUST carry the challenge, the user handle, the relying party ID, and the expiry of the ceremony.
- `FinishRegistration` MUST refuse a ceremony whose user handle differs from `user_handle`.
- `FinishRegistration` MUST refuse an expired ceremony, a wrong challenge, a wrong origin, and a missing user verification.
- Each refusal of `FinishRegistration` MUST answer `invalid_argument` with the reason `INVALID_REQUEST`.
- The issuer MUST accept a ceremony that the previous minor version wrote, because a rolling upgrade spans both.
- The issuer MUST NOT log `ceremony`, `response_json`, or `user_handle`.

A person tells the passkeys of two accounts apart by their label (D-607):

- For a superadmin, `user_name` MUST be the e-mail address followed by ` (superadmin)`.
- For a superadmin, `user_display_name` MUST be the name followed by ` (superadmin)`.
- For a member, `user_name` MUST be the plain e-mail address, and `user_display_name` the plain name (D-687).
- The core sets both fields. The issuer passes them on unchanged.

### 5.2 A passkey login needs no address

```proto
package konfidence.auth.v1alpha1;

// proto/konfidence/auth/v1alpha1/auth_service.proto
service AuthService {
  rpc BeginPasskey(BeginPasskeyRequest) returns (BeginPasskeyResponse);     // POST /api/v1alpha1/session:beginPasskey
  rpc FinishPasskey(FinishPasskeyRequest) returns (FinishPasskeyResponse);  // POST /api/v1alpha1/session:finishPasskey
  rpc LoginPassword(LoginPasswordRequest) returns (LoginPasswordResponse);  // POST /api/v1alpha1/session:loginPassword
  rpc VerifyCode(VerifyCodeRequest) returns (VerifyCodeResponse);           // POST /api/v1alpha1/session:verifyCode
  rpc UseRecoveryCode(UseRecoveryCodeRequest) returns (UseRecoveryCodeResponse);                 // POST /api/v1alpha1/session:useRecoveryCode
  rpc ConfirmAuthenticator(ConfirmAuthenticatorRequest) returns (ConfirmAuthenticatorResponse);  // POST /api/v1alpha1/session:confirmAuthenticator
  rpc GetSession(GetSessionRequest) returns (GetSessionResponse);           // GET  /api/v1alpha1/session
  rpc Logout(LogoutRequest) returns (LogoutResponse);                       // POST /api/v1alpha1/session:logout
}

message BeginPasskeyRequest {}
message BeginPasskeyResponse {
  string challenge_id = 1;
  string request_options_json = 2;  // PublicKeyCredentialRequestOptionsJSON of WebAuthn Level 3
}

message FinishPasskeyRequest {
  string challenge_id = 1;          // a UUID
  bytes credential_id = 2;          // 1 to 1023 bytes, the rawId of the credential
  string response_json = 3;         // AuthenticationResponseJSON, 1 to 65536 bytes
}
message FinishPasskeyResponse {}

// Section 5.4 states the rules of these four calls.
message LoginPasswordRequest {
  string email = 1;                 // an address of up to 254 characters
  string password = 2;              // 1 to 1024 bytes
}
message LoginPasswordResponse { string challenge_id = 1; }
message VerifyCodeRequest {
  string challenge_id = 1;          // a UUID
  string code = 2;                  // 6 digits
}
message VerifyCodeResponse {}
message UseRecoveryCodeRequest {
  string challenge_id = 1;
  string recovery_code = 2;         // 1 to 64 bytes
}
message UseRecoveryCodeResponse {
  string key = 1;                   // the key of the new authenticator
  string otpauth_uri = 2;
}
message ConfirmAuthenticatorRequest { string challenge_id = 1; string code = 2; }
message ConfirmAuthenticatorResponse { repeated string recovery_codes = 1; }  // 10

message GetSessionRequest {}
message GetSessionResponse { Session session = 1; }
message Session {
  string account_id = 1;            // acc_…
  AccountKind account_kind = 2;
  string name = 3;
  string email = 4;
  google.protobuf.Timestamp expire_time = 5;
}
enum AccountKind { ACCOUNT_KIND_UNSPECIFIED = 0; ACCOUNT_KIND_SUPERADMIN = 1; ACCOUNT_KIND_MEMBER = 2; }

message LogoutRequest {}
message LogoutResponse {}

enum AuthErrorReason {
  AUTH_ERROR_REASON_UNSPECIFIED = 0;
  LOGIN_FAILED = 1;
  LOGIN_DELAYED = 2;
  LOGIN_BUSY = 3;
  LOGIN_EXPIRED = 4;
  NEW_AUTHENTICATOR_CODE_INVALID = 5;
}
```

- `BeginPasskey` MUST create options without a credential list, with user verification `required`.
- `BeginPasskey` MUST store the ceremony through `CreateLoginChallenge`. A ceremony lives 5 minutes (D-644).
- `FinishPasskey` MUST take the challenge first, so each response gets one attempt.
- `FinishPasskey` MUST find the passkey through `credential_id`, and verify the response against that passkey.
- `FinishPasskey` MUST refuse a response whose own credential ID or user handle differs from that passkey.
- `FinishPasskey` MUST refuse a wrong origin, a wrong relying party ID, and a missing user verification.
- Each refusal MUST answer `unauthenticated` with the reason `LOGIN_FAILED` and the same message (D-627).
- A failed passkey login MUST log `login failed` at INFO with the attribute `cause`: `challenge`, `passkey`, or `verification`.
  The line MUST hold no account, no text of the WebAuthn library, and nothing of the request (D-652).
- A sign count that does not grow MUST log a warning with the account ID. It MUST NOT refuse the login (D-644).
- A success MUST create the session through `CreateSession`, with the ID of the session that the browser held before.
- `GetSession` MUST answer the account and the expiry of the session of the caller.
- `GetSession` MUST answer `unauthenticated` with the reason `UNAUTHENTICATED` when the session has ended in the meantime.
- `account_kind` MUST be the kind that the core returns for the session.
- `Logout` MUST end the session of the caller through `EndSession`.

### 5.3 The issuer hashes passwords and creates authenticators

Passwords follow D-489:

| Rule | Value |
| --- | --- |
| Hash | Argon2id, 64 MiB, 3 passes, 4 lanes, 16-byte salt, 32-byte output (RFC 9106, section 4) |
| Pepper | HMAC-SHA-256 over the Argon2id output, with a 256-bit key in the keyring |
| Stored form | PHC string `$argon2id$v=19$m=65536,t=3,p=4,keyid=<ID of the pepper key>$<salt>$<MAC>` |
| Length | 15 to 128 Unicode code points, after NFC normalisation, never truncated |
| Composition | none |
| Blocklist | none yet (D-683) |

- The salt, the MAC, and the key ID MUST be base64 without padding.
- A password outside the length MUST answer `invalid_argument` with the reason `INVALID_REQUEST` from `HashPassword`.
- `issuer.passwordHashing.maxParallel` MUST limit parallel hashing. Its default is 4, and a value below 1 stops the start (D-682).
- A call MUST wait up to 2 s for its turn. It then answers `unavailable` with the reason `LOGIN_BUSY`.

Authenticators and recovery codes follow D-673 and D-684:

- `CreateAuthenticator` MUST draw a secret of 20 bytes from `crypto/rand`.
- `CreateAuthenticator` MUST encrypt the secret through the keyring with the purpose `AUTHENTICATOR` and the account ID as context.
- `key` MUST be the secret in base32 without padding: 32 characters.
- `otpauth_uri` MUST be `otpauth://totp/Konfidence:<email>?secret=<key>&issuer=Konfidence`.
  Every byte of the address except the unreserved characters of RFC 3986 MUST be percent-encoded (D-745).
- `ConfirmAuthenticator` MUST draw 10 recovery codes of 8 characters from `crypto/rand`.
  Their alphabet is `23456789abcdefghjkmnpqrstuvwxyz`. The shown form is `xxxx-xxxx`.
- The stored hash of a recovery code MUST be the MAC of the keyring with the purpose `RECOVERY_CODE`.
  Its data is the account ID, a zero byte, and the 8 characters.
- The check of a recovery code MUST ignore letter case, spaces, and hyphens.

### 5.4 A password login opens a session only after the second factor

```text
LoginPassword(email, password) ──► StartPasswordLogin ── hash ── AcceptPassword ──► challenge_id
  ├─ VerifyCode(challenge_id, code) ──► StartCodeLogin ── check ── FinishCodeLogin ──► cookie
  └─ UseRecoveryCode(challenge_id, recovery_code) ──► StartCodeLogin ── UseRecoveryCode ──► key of a new authenticator
       └─ ConfirmAuthenticator(challenge_id, code) ──► FindNewAuthenticator ── check ── FinishNewAuthenticator ──► cookie, 10 codes
```

- `LoginPassword` MUST take its turn for hashing before `StartPasswordLogin`. A busy installation then counts no attempt.
- `UseRecoveryCode` MUST create the new secret as section 5.3 states. Only `ConfirmAuthenticator` makes it valid (D-680).
- `ConfirmAuthenticator` MUST return the recovery codes once, and only together with the cookie.

| Failure | Code | Reason | `cause` in the log |
| --- | --- | --- | --- |
| a wrong password, an address without an account or a password, or a password replaced during the login | `unauthenticated` | `LOGIN_FAILED` | `password` |
| a wrong or used one-time code, or one of a replaced authenticator | `unauthenticated` | `LOGIN_FAILED` | `code` |
| a wrong or used recovery code | `unauthenticated` | `LOGIN_FAILED` | `recovery_code` |
| the address waits | `resource_exhausted`, with `RetryInfo` | `LOGIN_DELAYED` | `delayed` |
| the password login is unknown, expired, or in another state | `failed_precondition` | `LOGIN_EXPIRED` | `challenge` |
| a wrong code of the new authenticator | `failed_precondition` | `NEW_AUTHENTICATOR_CODE_INVALID` | none |
| no turn for hashing within 2 s | `unavailable` | `LOGIN_BUSY` | none |

- Each failure with a cause MUST log `login failed` at INFO with that cause. The line MUST hold nothing about the person (D-688).
- The issuer MUST NOT log a password, a code, a key, a URI, or a hash.

These rules hold for the count of attempts:

- After 5 failed attempts for an address, each further attempt MUST wait (D-478, D-627).
- The wait MUST start at 1 s and double up to 5 minutes (D-478).
- The count MUST belong to the submitted address, whether or not an account exists (D-627).
- The count MUST use the normalised form of the address that the account lookup uses (D-631).
- The core MUST store the count under a keyed hash of that address, never under the address (D-631).
- The count MUST expire 24 hours after the last failed attempt (D-631).
- Every password login MUST do the same Argon2id and pepper work (D-630).
- Without an account or a password, the issuer MUST hash against a fixed dummy hash (D-630).
- That work MUST count against the limit of parallel hashing (D-630).
- A success MUST reset the delay. No number of failures locks the account.
- Every `LOGIN_FAILED` MUST carry the same message, whatever failed.

## 6. Single sign-on starts at Konfidence and links by subject

- The issuer MUST accept a login only when it started that login itself (D-479).
- OIDC MUST use the authorisation code flow with PKCE, a `state`, and a `nonce`.
- The issuer MUST verify the ID token: signature, issuer, audience, expiry, and nonce.
- SAML MUST require a signed assertion. A signed response without a signed assertion MUST fail.
- The issuer MUST check the request ID, the audience, the recipient, and the validity window of every assertion.
- The issuer MUST accept each assertion ID once.
- The first login MUST store the issuer and the subject of the provider and link the account by them (D-480).
- On that first login only, the e-mail address MAY link an existing account, within a verified domain.
- Single sign-on MUST NOT link an account whose own address is unverified. Version 0.4.0 verifies no address (D-674).
- Without a link, the issuer MUST create the account only when the organisation allows it (D-398).
- The issuer MUST trust the second factor of the provider (D-390).
- The issuer MUST read the groups from the configured claim or attribute, `groups` by default (D-481).
- Above the group limit of Entra ID, the issuer MUST log a warning and store no groups.

## 7. A session is an opaque cookie that the core looks up

| Cookie attribute | Value |
| --- | --- |
| Name | `__Host-konfidence-session` with `Secure` on, `konfidence-session` with it off |
| Value | 32 random bytes, base64url without padding |
| `HttpOnly` | always |
| `SameSite` | `Lax` |
| `Secure` | on for a `publicURL` with `https`, off for `http://localhost` (D-645) |
| `Path` | `/` |

- The core MUST store only the SHA-256 hash of the session value.
- The core MUST create each session, and MUST build the whole cookie. The issuer passes it on (D-645, D-653).
- The cookie MUST carry `Max-Age` with the remaining life of the session.
- A session MUST end 12 hours after login by default. An organisation MAY change that (D-391).
- An organisation MAY turn on an idle limit. It is off by default (D-409).
- A second factor MUST put the session into sudo mode for one hour (D-451). A superadmin sets that length.
- Every login and every entry into sudo mode MUST yield a new session value.
- A new login MUST end the session that the same browser held before (D-645).
- A finished setup, invite, or reset of a superadmin MUST log the person in (D-632, D-646, D-647).
- A session MUST store the groups per organisation whose provider the person passed (D-440).
- `Logout` MUST end the session in the core and clear the cookie.
- An administrator MUST be able to end every session of a person at once (D-440).

## 8. Links work once and expire

| Link | Lifetime | Sent by | Decision |
| --- | --- | --- | --- |
| Invite | 7 days | an administrator, or a superadmin for the first administrator | D-394, D-477, D-648 |
| Reset of the login data of a member | 24 hours | a superadmin for an administrator. P4b decides who resets the others (D-672) | D-410, D-476, D-679 |
| Setup of the first superadmin | 24 hours | `konfidence superadmin invite`, or the start of a core with `core.setup.logLink` | D-393, D-486, D-603 |
| Further superadmin | 24 hours | another superadmin | D-486, D-647 |
| Reset of a superadmin passkey | 24 hours | another superadmin, or `konfidence superadmin reset <email>` | D-605 |

- A link MUST carry 32 random bytes. The core MUST store only their hash.
- A link MUST work once.
- A new invite MUST end the earlier invite of the same organisation and address (D-648).
- A new reset link MUST end the earlier reset link of the same account (D-648).
- A setup link names no account. The first finished setup MUST end every setup link (D-603, D-610).
- Several setup links MAY be valid at once. Each replica of the core MUST accept each of them (D-603).
- The notifier MUST deliver a link by e-mail when the installation has a mail server (D-487).
- Without one, the UI MUST show the link to its sender once.

## 9. kden logs in through the browser with PKCE

- `kden login` MUST run the authorisation code flow with PKCE against `/auth/kden/` (D-142).
- The redirect MUST go to a loopback address with a random port, as RFC 8252, section 7.3, describes.
- The login page of the UI MUST serve the browser part (D-408).
- The issuer MUST return an access token for one hour and a refresh token that ends with the session (D-482).
- Each refresh MUST return a new refresh token and end the old one.
- A reused refresh token MUST end the whole session.

## 10. Every token is a signed envelope

```proto
message AccessToken {               // application/vnd.konfidence.access-token.v1+protobuf
  string token_id = 1;
  oneof subject {
    string person_id = 2;
    string service_account_id = 3;
  }
  string organisation_id = 4;       // empty for a person until the request names one
  string session_id = 5;            // set for a person
  string audience = 6;              // the address of the public port
  google.protobuf.Timestamp issued_at = 7;
  google.protobuf.Timestamp expires_at = 8;
}
```

- Every access token MUST travel in the envelope of the protocol spec, signed with ML-DSA-65 (D-453, D-484).
- The token key MUST sign access tokens and bridge tokens (D-455). Statements use the statement key.
- An access token MUST live one hour.
- The core MUST check signature, audience, and expiry of every token against the public keys of the keyring.
- The core MUST refuse the token of a person once its session ended.
- A client MUST send a token as `Authorization: Bearer <base64url of the envelope>`.

## 11. Service accounts present an API token or exchange an issuer token

- An API token MUST carry the prefix `kdn_` and 32 random bytes, base32 encoded, so scanners find leaked tokens.
- An API token MUST expire after 90 days by default. An organisation MAY set up to one year (D-450).
- The core MUST accept an API token on every call, without an exchange.
- `/auth/token` MUST implement the token exchange of RFC 8693 for tokens of trusted issuers (D-483).
- The issuer MUST verify the outside token through the keys that its issuer publishes, with signature, audience, and expiry.
- The outside token MUST match exactly one claim rule of the organisation (D-436).
- The exchange MUST return an access token for one hour.

## 12. A statement proves one action of a person

```proto
message Statement {                 // application/vnd.konfidence.statement.v1+protobuf
  string person_id = 1;
  string organisation_id = 2;
  string action = 3;                // a permission of the catalogue, such as "promotion.start"
  string object_digest = 4;         // the digest of the promotion or the gate result
  google.protobuf.Timestamp at = 5;
  google.protobuf.Timestamp second_factor_at = 6;  // empty without sudo mode
}
```

- The issuer MUST sign a statement for each action that the signer checks (D-114, D-129).
- The statement key MUST sign statements and nothing else (D-079, D-485).
- An action that needs a second factor MUST carry `second_factor_at` within sudo mode.

## 13. A superadmin logs in with a passkey only

- A superadmin MUST log in with a passkey, never with a password or single sign-on (D-393).
- A superadmin MUST log in on `/login`, like every other person. The passkey names the account without an address (D-607).
- The e-mail address of a superadmin MUST be present and unique among superadmins. Nobody verifies it (D-607).
- The same address MAY belong to a superadmin and to a member, because D-438 asks one person for two accounts.
- The Helm install MUST print one setup link for the first superadmin (D-486).
- The setup of the first superadmin MUST create a session (D-632).
- A superadmin MAY invite another superadmin, through a link of its own kind (D-647).
- A superadmin who lost the passkey MUST get a reset link. It registers a new passkey on the same account (D-605).
- A reset MUST keep the setup closed.
- A reset MUST keep the earlier passkeys and sessions of the account (D-646).
- Nothing MUST remove a superadmin in version 0.4.0 (D-651).
- A superadmin account MUST NOT hold a membership (D-438).

## 14. The keyring holds five kinds of keys for the issuer

| Key | Purpose | Algorithm |
| --- | --- | --- |
| Token key | signs access tokens and bridge tokens | ML-DSA-65 |
| Statement key | signs statements for the signer | ML-DSA-65 |
| Pepper key | HMAC over password hashes | HMAC-SHA-256, 256 bits |
| Recovery code key | HMAC over recovery codes | HMAC-SHA-256, 256 bits |
| Authenticator key | encrypts authenticator secrets | AES-256-GCM |

- Each organisation has its own token key and statement key. The other keys exist once (D-663, D-673, D-684).
- A key of this table MUST NOT reach the issuer, the core, or PostgreSQL (D-079, D-488).
- The core MUST read the public keys from the keyring and hand them to the signer.

## 15. The issuer builds on five libraries

| Concern | Library |
| --- | --- |
| OIDC and OAuth 2 | `github.com/coreos/go-oidc/v3` and `golang.org/x/oauth2` |
| SAML | `github.com/crewjam/saml` |
| Passkeys | `github.com/go-webauthn/webauthn` v0.18.2 |
| Argon2id | `golang.org/x/crypto/argon2` (D-489) |
| NFC normalisation | `golang.org/x/text/unicode/norm` |

One-time codes need only `crypto/hmac` and follow RFC 6238 directly.

## 16. Conformance is tested through outcomes

Each test guards an outcome that a person or an administrator notices (TC-39).

| Test | Outcome |
| --- | --- |
| An address of an unverified domain asks for discovery | the password field appears, exactly as for an unknown address |
| An address of a verified domain with single sign-on | the browser goes to the provider of that organisation |
| A password login without the one-time code | no cookie, and no session exists |
| A login with a recovery code, without the new authenticator | no cookie, and no session exists |
| A code that already logged somebody in | the login fails |
| A code of the step before or after | the login works |
| A password typed in another Unicode form | the login works |
| A new password of 14 characters | the issuer refuses it, and 15 characters pass |
| More logins at once than the limit allows, for longer than 2 s | the surplus one gets `LOGIN_BUSY`, and no attempt counts |
| A known and an unknown address with a wrong password | both get the same code, reason, and message, after the same hashing work |
| A correct password and code | a session exists, and the cookie carries no readable data |
| Six wrong passwords in a row | the sixth attempt waits, and the account stays usable |
| An attempt for an address that waits | the person gets `LOGIN_DELAYED` with the remaining time, and the issuer hashes nothing |
| A login through Hydra by OIDC | a session exists, linked to issuer and subject (D-411) |
| The provider changes the e-mail of a linked person | the next login still reaches the same account |
| An unknown person logs in, with creation off | the issuer refuses, and no account exists |
| An invite link used twice | the second use fails |
| A session older than its limit | the next call answers `unauthenticated` |
| An administrator ends the sessions of a person | the next call of that person answers `unauthenticated` |
| A refresh token used twice | the whole session ends |
| A CI token that matches one claim rule | the exchange returns an access token for that service account |
| An approval in sudo mode, then one after the hour | the first passes, the second asks for a fresh login |
| A passkey created on another origin than the public URL | the registration fails, and no passkey exists |
| A passkey created without user verification | the registration fails, and no passkey exists |
| A superadmin logs in with the passkey of the setup | a session exists, and the next call knows the account |
| A response used twice | the second login fails |
| A login finished after 5 minutes | the login fails, and the person starts it again |
| A log of every kind of failed login | it names the cause, and no address, password, or code |
| A passkey that no account holds | the login fails with the message of every other failure |
| A response signed for another origin | the login fails, and no session exists |
| A response without user verification | the login fails, and no session exists |
| A person logs out | the old cookie opens nothing |
| A person logs in again in the same browser | the session from before opens nothing |
| A registration finished after 5 minutes | the registration fails, and the person starts it again |

- SAML has no automated test, because the first release tests no provider of a vendor (D-411).
- The core keeps the count of attempts. The login spec §7 tests it for unknown addresses and for another letter case.
- Component tests MUST fake the core through its internal API, which also stands in for the keyring.

## 17. The issuer changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Raise the Argon2id parameters | yes | Old hashes name their parameters and still work. The same change builds the new hash at the next login (section 18). |
| Rotate the recovery code or the authenticator key | no | Version 0.4.0 has no path for it. Keep the old key while a row names it. |
| Rotate the pepper key | yes | Add the new key and build the new hash at the next login (section 18). Keep the old key until no hash names it. |
| Rotate the token or statement key | no | Publish the new public key first, then sign with it, then drop the old key after one hour. |
| Add a field to a token or a statement | no | Add a payload type version, and let verifiers accept both. |
| Add a provider type | yes | Add it behind the discovery answer. |

## 18. Version 0.4.0 does not cover these cases

- The discovery (D-685).
- A blocklist of common and breached passwords (D-683).
- The new hash of a password after a change of parameters or of the pepper key. The first such change builds it.
- What a person gets when an unverified account holds the address of their single sign-on (D-674).
- The removal of a passkey or of a superadmin (D-646, D-651).
- A fresh passkey before a superadmin creates a link (D-659).
- How the Helm install prints the setup link of D-486. The Helm chart spec decides it.

- SCIM (D-395).
- Fetching groups from Entra ID above its group limit (D-481).
- The own database of the issuer (D-069).
- A limit of attempts per IP address (D-478).
- The rotation schedule of the token, statement, and pepper keys.
- The deletion of an account and the fate of its approvals.
- The policy for passkey attestation, such as a list of allowed authenticators.
- The text and layout of mails. The e-mail delivery spec fixes them.
