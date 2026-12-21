# Internal API specification

**Version:** 0.11.0 · **Status:** draft · **Decisions:** D-070, D-117, D-170, D-218, D-221, D-277, D-472, D-488. Also D-539, D-549, D-550, D-552 to D-560, D-598, D-600, D-634, D-644, D-645, D-653, D-664, D-671, D-673, D-675, D-676, D-680, D-744. And D-773, D-730, D-734, D-768, D-770, D-771, D-805. Also D-753, D-759, D-793, D-795. Also D-328, D-959, D-735, D-998, D-999, D-1018, D-1026, D-1206, D-1208
**Implementation plan:** `docs/plans/06-projects-and-roles.md`

The internal API joins the core and the other components of the control plane on the internal port.
This spec lists every internal service, who calls it, and the access table that guards it.
Engineers and AI agents read it before they add an internal method or let a component call one.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The core" means `konfidence.cloud/controlplane/core` on its internal port.
"A component" means one of `builder`, `scanner`, `promoter`, `signer`, `notifier`, `issuer`, and `keyring` (D-191).

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Worker | A component that takes jobs and calls only the core (D-218). |
| Request-path component | A component that answers synchronous calls of the core: the issuer and the keyring (D-221, D-554). |
| Component service | The internal service that the core serves for one calling component, such as `BuilderService` (D-553). |
| Access table | The compiled map from each component to the services it may call (D-277). |
| Finishing method | A method of a component service that writes the result of a job and completes it (D-555). |
| Lease token | The proof that a worker holds the lease of one job attempt (jobs spec). |

## 3. Every call between components passes the core

```text
builder ─┐
scanner ─┤  JobService + own component service   ┌─ core ─┐   KeyringService   ┌─ keyring
promoter ┼──────────────────────────────────────►│        ├───────────────────►│
signer  ─┤                                       │        │   AuthService, /auth/
notifier ┘                                       │        ├───────────────────►── issuer
issuer ─────── IssuerService ───────────────────►│        │
                                                 └────────┘
```

- A component MUST NOT call another component. It asks the core, and the core calls on (D-117).
- A worker MUST call only `JobService` and its own component service (D-553).
- A request-path component MUST accept calls only from the core (D-221).
- Every internal service MUST be served through connect-go v2 (D-170). It answers on the internal port when the process sets `identity`, and only in the process otherwise (D-805).

## 4. Each package carries a stable version

```text
proto/konfidence/internal/<component>/v1/<service>_service.proto
package konfidence.internal.<component>.v1;
```

- The package of a component MUST hold the services it serves and the services the core serves for it.
- Each service MUST live in a file named after it, such as `passkey_service.proto` for `PasskeyService`.
- The Go code of an internal package MUST use the import path `konfidence.cloud/api/konfidence/internalapi/<component>/v1`, with the Go package `<component>v1`.
  Go lets only the parent tree of an `internal` element import it. The path `konfidence.cloud/api/konfidence/internal/…` stays closed to the core and the components.
  `buf.gen.yaml` sets this path through a managed `go_package` override and writes both Go plugins with `module=konfidence.cloud/api`.

- An internal package MUST use a stable version, such as `v1` (D-552).
- Until the first released version, an internal package MAY break without a deprecation (D-773).
- `buf breaking` MUST skip `proto/konfidence/internal` until then (TC-63a).
- From the first released version on, `buf breaking` MUST guard every internal package, as for a stable public package (TC-63).
- An internal method MUST then stay compatible for one minor version, for rolling upgrades in split mode (D-550).
- A removal MUST then wait one minor version after the release that stopped every call of it.
- An internal package MUST NOT import a package of the public API. It MAY import `konfidence.signed.v1alpha1`.

## 5. The access table names every allowed call

| Component | Calls on the core | Serves for the core |
| --- | --- | --- |
| `builder` | `JobService` on its queues, `BuilderService` | none |
| `scanner` | `JobService` on its queues, `ScannerService` | none |
| `promoter` | `JobService` on its queues, `PromoterService` | none |
| `signer` | `JobService` on its queues, `SignerService` | none |
| `notifier` | `JobService` on its queues, `NotifierService` | none |
| `issuer` | `IssuerService`, and `Sign`, `Hmac`, `Encrypt`, and `Decrypt` of `KeyringService` | `konfidence.auth.v1alpha1.AuthService`, `/auth/`, `PasskeyService`, `CredentialService`, `BridgeTokenService` |
| `keyring` | none | `KeyringService` |

- The code of `controlplane/core/internal/access` MUST mirror this table (D-559).
- A change of the table MUST change this section and the code in one commit. Review keeps both equal.
- The core MUST answer `permission_denied` to a call that the table does not allow for the caller (D-277).
- The jobs spec names the queues of each component in its catalog.
- P3 builds the table with its first row, `issuer` (D-653, D-661).
- The core MUST accept a call over the network, and check the component that it names (runtime spec §10, D-664).
- A request-path component checks its caller itself (runtime spec §10). The access table plays no part in that check.

## 6. A finishing method writes the result and completes the job at once

- A job with a result MUST complete through the finishing method of its component service (D-555).
- A finishing method MUST take the lease token of the job.
- It MUST write the result and complete the job in one transaction.
- It MUST refuse a lease token that no longer holds the lease, like `JobService.Complete` (jobs spec).
- It MUST return the same answer when it runs again for the same token and result.
- `JobService.Complete` MUST serve the outcomes without a result: ack, fail, give up, and release.
- Every other method that serves one job MUST take its lease token, too.

| Component service | Finishing method | Job kind |
| --- | --- | --- |
| `BuilderService` | `FinishBuild` | `BuildRelease` (builder spec) |
| `ScannerService` | `RecordScan` | `ScanRepository` (scanner spec) |
| `SignerService` | `FinishRelease` | `SignRelease` (signer spec §9) |
| `SignerService` | `EnqueueDueKeysets` | `CheckKeysets` (keyset spec §6.2) |
| `SignerService` | `PublishKeyset` | `RotateKeyset` (keyset spec §8) |

- `CheckKeys` of `SignerService` serves no job and takes no lease. The signer calls it at its start (keyset spec §6.1).
- The keyset spec defines the messages of the keyset methods of `SignerService` (D-1208).
- The specs of the promoter and the notifier add their rows.

## 7. The keyring signs, computes MACs, encrypts, and decrypts

```proto
package konfidence.internal.keyring.v1;

service KeyringService {
  rpc Unlock(UnlockRequest) returns (UnlockResponse);
  rpc CreateKey(CreateKeyRequest) returns (CreateKeyResponse);
  rpc Sign(SignRequest) returns (SignResponse);
  rpc Hmac(HmacRequest) returns (HmacResponse);
  rpc Encrypt(EncryptRequest) returns (EncryptResponse);
  rpc Decrypt(DecryptRequest) returns (DecryptResponse);
  rpc HmacWithSecret(HmacWithSecretRequest) returns (HmacWithSecretResponse);
  rpc VerifyWithSecret(VerifyWithSecretRequest) returns (VerifyWithSecretResponse);
  rpc SealForWorker(SealForWorkerRequest) returns (SealForWorkerResponse);
}

message SignRequest {
  KeyPurpose purpose = 1;          // TOKEN or STATEMENT
  string organisation_id = 2;      // the tenant of the key, empty for the installation
  string payload_type = 3;         // checked against the purpose
  bytes payload = 4;
  WrappedKey key = 5;              // the core fills it from the table keyring.key
}
message SignResponse { bytes signature = 1; string key_id = 2; }
```

| Operation | Purpose | The core forwards it for |
| --- | --- | --- |
| `Sign` | token key, statement key | the issuer (D-488) |
| `Hmac` | pepper key, recovery code key | the issuer (D-489, D-684) |
| `Hmac` | login address key | the core itself (D-675) |
| `Encrypt`, `Decrypt` | authenticator key | the issuer (D-673) |
| `Unlock`, `CreateKey` | every key | the core itself, at its start and for a scope without a key (D-765, D-766) |
| `HmacWithSecret`, `VerifyWithSecret` | webhook secret of an endpoint or a project | the core itself (notifier spec §12, scanner spec §8, D-734) |
| `SealForWorker` | Git and registry credentials | the core itself, sealed to the job key of the builder or the scanner (D-735) |
| `SealGitHubAppToken` | Git credential of a GitHub App | the core itself, sealed to the job key of the builder or the scanner (D-1018) |

- The keyring MUST serve these ten calls and nothing else (D-556, D-673, D-734, D-768, D-735, D-1018).
- Version 0.5.0 of the keyring spec leaves out the callers of `HmacWithSecret` and `VerifyWithSecret`.
- The keyring spec, [`controlplane/keyring/SPEC.md`](../../../controlplane/keyring/SPEC.md), fixes the messages, the keys, and the KEK file.
- The core MUST store every key wrapped, and pass the wrapped key with each call (D-730, D-771).
- The core MUST read public keys from its table `keyring.key`. The keyring serves none (D-768).
- The core MUST refuse a request of a component that carries a wrapped key.
- The keyring MUST NOT return any of its keys unwrapped.
- The keyring MUST refuse a `Sign` whose payload type does not belong to the purpose.
- The core MUST forward an operation only for the callers of this table.
- `SealForWorker` MUST seal a Git or registry credential only to the job key of the worker whose job needs it.
- `Decrypt` MUST NOT serve a Git or registry credential (keyring spec §6).
- A KMS for the KEK follows later (D-736).

## 7a. The issuer registers passkeys for the core

```proto
package konfidence.internal.issuer.v1;

service PasskeyService {
  rpc BeginRegistration(BeginRegistrationRequest) returns (BeginRegistrationResponse);
  rpc FinishRegistration(FinishRegistrationRequest) returns (FinishRegistrationResponse);
}
```

| Method | The core calls it for |
| --- | --- |
| `BeginRegistration` | the begin calls of `SetupService`, `SuperadminService`, and `MemberService` |
| `FinishRegistration` | the finish calls of the same services |

- The issuer spec §5.1 fixes the messages and the rules of both methods (D-600).
- `PasskeyService` MUST hold no state. The core stores the ceremony and the passkey.
- The core MUST call `PasskeyService` outside every transaction (D-300).
- `PasskeyService` itself calls nothing on the core.

### 7a.1 The issuer prepares passwords and authenticators for the core

```proto
package konfidence.internal.issuer.v1;

// proto/konfidence/internal/issuer/v1/credential_service.proto
service CredentialService {
  rpc HashPassword(HashPasswordRequest) returns (HashPasswordResponse);
  rpc CreateAuthenticator(CreateAuthenticatorRequest) returns (CreateAuthenticatorResponse);
  rpc ConfirmAuthenticator(ConfirmAuthenticatorRequest) returns (ConfirmAuthenticatorResponse);
}

message HashPasswordRequest { string password = 1; }
message HashPasswordResponse { string password_hash = 1; }   // issuer spec §5.3

message CreateAuthenticatorRequest {
  string account_id = 1;            // acc_…, also of a future account
  string email = 2;                 // the label in the authenticator app
}
message CreateAuthenticatorResponse {
  EncryptedSecret secret = 1;       // for the database
  string key = 2;                   // base32, for the person
  string otpauth_uri = 3;           // for the QR code
}
message EncryptedSecret { bytes ciphertext = 1; string key_id = 2; }

message ConfirmAuthenticatorRequest {
  string account_id = 1;
  EncryptedSecret secret = 2;
  string code = 3;
}
message ConfirmAuthenticatorResponse {
  int64 step = 1;                   // the time step of the code
  repeated string recovery_codes = 2;        // 10, for the person
  repeated RecoveryCodeHash recovery_code_hashes = 3;  // 10, for the database
}
message RecoveryCodeHash { bytes hash = 1; string key_id = 2; }
```

| Method | The core calls it for |
| --- | --- |
| `HashPassword`, `CreateAuthenticator` | `MemberService.BeginPassword` (member spec) |
| `ConfirmAuthenticator` | `MemberService.FinishPassword` (member spec) |

- `CredentialService` MUST hold no state. The core stores the hash, the encrypted secret, and the hashes of the codes.
- The core MUST call `CredentialService` outside every transaction (D-300).
- `ConfirmAuthenticator` MUST answer `invalid_argument` with the reason `INVALID_REQUEST` for a wrong code.
- Neither side MUST log a password, a hash, a secret, a key, a URI, or a code.

### 7a.2 The issuer signs bridge tokens for the core

```proto
package konfidence.internal.issuer.v1;

// proto/konfidence/internal/issuer/v1/bridge_token_service.proto
service BridgeTokenService {
  rpc IssueBridgeToken(IssueBridgeTokenRequest) returns (IssueBridgeTokenResponse);
}

message IssueBridgeTokenRequest {
  konfidence.signed.v1alpha1.Envelope proof = 1;        // over AuthProof (bridge-protocol spec §8)
  konfidence.signed.v1alpha1.PublicKey bridge_key = 2;  // the enrolled key of the landscape
  string landscape_id = 3;
  string organisation_id = 4;
  bytes nonce = 5;                                      // the nonce that the core issued and used up
}

message IssueBridgeTokenResponse {
  konfidence.signed.v1alpha1.Envelope token = 1;        // over BridgeToken
  google.protobuf.Timestamp expires_at = 2;
}
```

| Method | The core calls it for |
| --- | --- |
| `IssueBridgeToken` | `Authenticate` of the bridge port, after the nonce and the enrolment passed (D-328, D-959) |

- The issuer spec §10.1 fixes the checks of the proof and the content of the token.
- `BridgeTokenService` MUST hold no state. The core stores the nonces and the bridge keys.
- The issuer MUST sign the token through `Sign` of `KeyringService`, with the token key of the organisation.
- A refused proof MUST end in `unauthenticated`. The core passes that code to the bridge.
- The core MUST call `BridgeTokenService` outside every transaction (D-300).
- Neither side MUST log a proof, a nonce, a key, or a token.

## 7b. The core keeps the logins of the issuer

```proto
package konfidence.internal.issuer.v1;

// proto/konfidence/internal/issuer/v1/issuer_service.proto
service IssuerService {
  rpc CreateLoginChallenge(CreateLoginChallengeRequest) returns (CreateLoginChallengeResponse);
  rpc TakeLoginChallenge(TakeLoginChallengeRequest) returns (TakeLoginChallengeResponse);
  rpc FindPasskey(FindPasskeyRequest) returns (FindPasskeyResponse);
  rpc CreateSession(CreateSessionRequest) returns (CreateSessionResponse);
  rpc StartPasswordLogin(StartPasswordLoginRequest) returns (StartPasswordLoginResponse);
  rpc AcceptPassword(AcceptPasswordRequest) returns (AcceptPasswordResponse);
  rpc StartCodeLogin(StartCodeLoginRequest) returns (StartCodeLoginResponse);
  rpc FinishCodeLogin(FinishCodeLoginRequest) returns (FinishCodeLoginResponse);
  rpc UseRecoveryCode(UseRecoveryCodeRequest) returns (UseRecoveryCodeResponse);
  rpc FindNewAuthenticator(FindNewAuthenticatorRequest) returns (FindNewAuthenticatorResponse);
  rpc FinishNewAuthenticator(FinishNewAuthenticatorRequest) returns (FinishNewAuthenticatorResponse);
  rpc GetSession(GetSessionRequest) returns (GetSessionResponse);
  rpc EndSession(EndSessionRequest) returns (EndSessionResponse);
  rpc BeginSudo(BeginSudoRequest) returns (BeginSudoResponse);
  rpc FindSudoAuthenticator(FindSudoAuthenticatorRequest) returns (FindSudoAuthenticatorResponse);
  rpc RenewSudo(RenewSudoRequest) returns (RenewSudoResponse);
  rpc EndSudo(EndSudoRequest) returns (EndSudoResponse);
}

message CreateLoginChallengeRequest { bytes ceremony = 1; }
message CreateLoginChallengeResponse { string challenge_id = 1; }
message TakeLoginChallengeRequest { string challenge_id = 1; }
message TakeLoginChallengeResponse { bytes ceremony = 1; }

message FindPasskeyRequest { bytes credential_id = 1; }
message FindPasskeyResponse {
  string account_id = 1;
  bytes user_handle = 2;
  bytes public_key = 3;             // COSE_Key
  uint32 sign_count = 4;
  bool backup_eligible = 5;
  bool backup_state = 6;
}

message CreateSessionRequest {
  string account_id = 1;
  bytes credential_id = 2;          // the passkey of this login
  uint32 sign_count = 3;
  bool backup_state = 4;
  string replaced_session_id = 5;   // the session of this browser, empty without one
  Client client = 6;
}
message CreateSessionResponse { string set_cookie = 1; }

// Client carries the headers Konfidence-Client-Agent and Konfidence-Client-Address back unchanged.
message Client {
  string user_agent = 1;            // up to 512 bytes, empty when the browser sent none
  string ip_address = 2;            // an IPv4 or IPv6 address, empty when unknown
}

message StartPasswordLoginRequest { string email = 1; }
message StartPasswordLoginResponse {
  string account_id = 1;            // empty without an account that has a password
  string password_hash = 2;         // empty without an account that has a password
  string attempt_id = 3;
  Version password = 4;             // the password row that the hash came from
}
message AcceptPasswordRequest {
  string email = 1;
  string account_id = 2;
  string attempt_id = 3;
  Version password = 4;             // as StartPasswordLogin returned it
}
message AcceptPasswordResponse { string challenge_id = 1; }

message StartCodeLoginRequest { string challenge_id = 1; }
message StartCodeLoginResponse {
  string account_id = 1;
  string email = 2;
  EncryptedSecret secret = 3;
  string attempt_id = 4;
  Version authenticator = 5;        // the authenticator row that the secret came from
}
message FinishCodeLoginRequest {
  string challenge_id = 1;
  int64 step = 2;                   // the time step of the code
  string replaced_session_id = 3;
  Version authenticator = 4;        // as StartCodeLogin returned it
  Client client = 5;
}

// Version names one state of a row: its ID and its version column (db spec §7).
message Version { string id = 1; int64 version = 2; }
message FinishCodeLoginResponse { string set_cookie = 1; }

message UseRecoveryCodeRequest {
  string challenge_id = 1;
  RecoveryCodeHash code = 2;
  EncryptedSecret new_secret = 3;   // the authenticator that the person adds next
  string attempt_id = 4;
}
message UseRecoveryCodeResponse {}

message FindNewAuthenticatorRequest { string challenge_id = 1; }
message FindNewAuthenticatorResponse { string account_id = 1; EncryptedSecret secret = 2; }
message FinishNewAuthenticatorRequest {
  string challenge_id = 1;
  int64 step = 2;
  repeated RecoveryCodeHash recovery_code_hashes = 3;  // 10
  string replaced_session_id = 4;
  Client client = 5;
}
message FinishNewAuthenticatorResponse { string set_cookie = 1; }

message GetSessionRequest { string session_id = 1; }
message GetSessionResponse {
  string account_id = 1;
  string name = 2;
  string email = 3;
  google.protobuf.Timestamp expires_at = 4;
  AccountKind account_kind = 5;
  google.protobuf.Timestamp sudo_until = 6;  // empty without sudo mode
}
enum AccountKind { ACCOUNT_KIND_UNSPECIFIED = 0; ACCOUNT_KIND_SUPERADMIN = 1; ACCOUNT_KIND_MEMBER = 2; }

message EndSessionRequest { string session_id = 1; }
message EndSessionResponse { string set_cookie = 1; }

message BeginSudoRequest { string session_id = 1; }
message BeginSudoResponse {
  string account_id = 1;
  repeated bytes credential_ids = 2; // the passkeys of the account, empty without one
  bool has_authenticator = 3;        // always false for a superadmin
}

message FindSudoAuthenticatorRequest { string session_id = 1; }
message FindSudoAuthenticatorResponse {
  string account_id = 1;
  EncryptedSecret secret = 2;
  string attempt_id = 3;
  Version authenticator = 4;        // the authenticator row that the secret came from
}

message RenewSudoRequest {
  string session_id = 1;
  oneof proof {
    PasskeyProof passkey = 2;
    CodeProof code = 3;
  }
}
message PasskeyProof {
  bytes credential_id = 1;
  uint32 sign_count = 2;
  bool backup_state = 3;
}
message CodeProof {
  int64 step = 1;                   // the time step of the code
  Version authenticator = 2;        // as FindSudoAuthenticator returned it
}
message RenewSudoResponse { string set_cookie = 1; }   // a new session value, same session ID

message EndSudoRequest { string session_id = 1; }
message EndSudoResponse {}
```

| Method | The core does |
| --- | --- |
| `CreateLoginChallenge` | stores the ceremony for 5 minutes (account spec §8a) |
| `TakeLoginChallenge` | returns the ceremony and deletes it, so it works once |
| `FindPasskey` | returns the passkey of a credential ID |
| `CreateSession` | updates the passkey, ends the replaced session, and creates a session, in one transaction |
| `StartPasswordLogin` | adds an attempt for the address, and returns the stored hash (login spec §4.2) |
| `AcceptPassword` | takes back that attempt, and creates a login challenge for the account |
| `StartCodeLogin` | adds an attempt for the address of the challenge, and returns the encrypted secret |
| `FinishCodeLogin` | uses the time step and the challenge, resets the count, and creates a session, in one transaction |
| `UseRecoveryCode` | uses the code, takes back the attempt, and stores the new secret in the challenge, in one transaction |
| `FindNewAuthenticator` | returns the new secret of a challenge whose recovery code passed |
| `FinishNewAuthenticator` | replaces the authenticator and the recovery codes, uses the challenge, resets the count, and creates a session, in one transaction |
| `GetSession` | returns the account behind a live session |
| `EndSession` | ends the session |
| `BeginSudo` | returns the passkeys of the account of the session, and whether it has an authenticator |
| `FindSudoAuthenticator` | adds an attempt for the address hash of the account, and returns the encrypted secret |
| `RenewSudo` | uses the proof, resets the count for a code, and renews sudo mode with a new session value, in one transaction |
| `EndSudo` | ends sudo mode, and keeps the session and its value |

- `account_id` MUST carry the form of public API spec §6, such as `acc_01jfz…`. The issuer passes it on unchanged.
- `challenge_id`, `session_id`, and `replaced_session_id` MUST be plain UUIDs.
- The core MUST build the whole `Set-Cookie` value. The issuer passes it on unchanged (issuer spec §7).
- `TakeLoginChallenge`, `FindPasskey`, and `GetSession` MUST answer `not_found` when nothing matches.
- Every call with a `challenge_id` MUST answer `not_found` for an unknown or expired challenge.
  It MUST answer the same for a challenge in the wrong state.
- `StartPasswordLogin` MUST NOT answer differently for an unknown address, except for its two empty fields.
- `StartPasswordLogin` and `StartCodeLogin` MUST answer `resource_exhausted` with the reason `LOGIN_DELAYED` while the address waits.
  The error MUST carry the remaining time in a `google.rpc.RetryInfo` detail.
- `FinishCodeLogin` and `FinishNewAuthenticator` MUST answer `failed_precondition` for a time step that the account has already used.
- `AcceptPassword` MUST answer `failed_precondition` when the password row is gone or has another version (D-744).
  A login that read the old password then cannot outlive a reset.
- `FinishCodeLogin` MUST answer `failed_precondition` when the authenticator row is gone or has another version.
  A code of a replaced authenticator then opens no session.
- `UseRecoveryCode` MUST answer `failed_precondition` for a code that does not exist or has been used.
- `EndSession` MUST succeed for a session that has already ended.
- `CreateSession`, `FinishCodeLogin`, and `FinishNewAuthenticator` MUST store `client` and start sudo mode (issuer spec §7.1).
- The core MUST store an `ip_address` that does not parse as unknown.
- `BeginSudo`, `FindSudoAuthenticator`, `RenewSudo`, and `EndSudo` MUST answer `not_found` for a session that has ended.
- `FindSudoAuthenticator` MUST answer `not_found` for an account without an authenticator.
- `FindSudoAuthenticator` MUST answer `resource_exhausted` with the reason `LOGIN_DELAYED` while the address waits.
- `RenewSudo` MUST answer `failed_precondition` for a passkey of another account.
- `RenewSudo` MUST answer `failed_precondition` for a used time step, or for an authenticator row that is gone or changed.
- `EndSudo` MUST succeed for a session without sudo mode.
- Neither side MUST log a `set_cookie`, a `ceremony`, a `credential_id`, an `email`, a hash, or a secret.
- Neither side MUST log a `user_agent` or an `ip_address`.

The core forwards each call of `AuthService` after its own chain:

- The core MUST send the ID of the caller's session in the header `Konfidence-Session-Id`, and nothing without a session.
- The core MUST send the client data in `Konfidence-Client-Agent` and `Konfidence-Client-Address` (login spec §5.2).
- The core MUST build both headers itself, and leave out `Konfidence-Client-Address` when the address is unknown.
- The core MUST NOT pass on any other header of the client. A client then sets none of these three.
- The core MUST pass the response header `Set-Cookie` of the issuer on to the client, and no other header.
- The core MUST pass an error of the issuer with a reason on to the client. Any other error becomes `internal`.

## 8. Calls to request-path components end after 5 seconds

- A call from the core to the issuer or the keyring MUST carry a deadline of 5 s (D-557).
- The core MUST NOT retry such a call. The caller of the core retries.
- An internal error MUST use the codes and the reasons of the public API (D-539, D-558).
- An internal message MUST NOT carry a secret in an error, a log line, or a metric.

## 9. Conformance is tested by lint and two outcomes

| Violation | Fails in |
| --- | --- |
| a breaking change in an internal package, from the first released version on | `buf breaking` (TC-63) |
| an internal package in `v1alpha1` | `buf lint` with a rule on `proto/konfidence/internal/` |
| a component that imports the client of another component | golangci-lint import rules (layout spec) |

These tests guard outcomes that an operator notices (D-560, TC-39b):

| Test | Outcome |
| --- | --- |
| The builder calls `ScannerService` | `permission_denied`, and nothing changes |
| A caller that names no component calls `CreateSession` on the internal port | `permission_denied`, and no session exists |
| A caller that names no component calls `RenewSudo` on the internal port | `permission_denied`, and sudo mode does not start |
| A builder one minor version older finishes a build against a newer core | the release exists, and the job completes |

## 10. The internal API changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a method or a field | yes | Add it, then let callers use it in the next release. |
| Let a component call one more service | yes | Change section 5 and the access table in one commit. |
| Remove a method or a field | no | Stop every call, ship that release, then remove it one minor version later. Before the first released version, remove it at once (D-773). |
| Move a component between worker and request path | no | Change this spec and the runtime spec first. |

## 11. Version 0.11.0 does not cover these cases

- The methods of `PromoterService` and `NotifierService`. Their component specs add them.
- How the keys of the keyring rotate.
- The queues of each component. The jobs spec holds them in its catalog.
