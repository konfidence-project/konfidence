# Setup specification

**Version:** 0.3.1 · **Status:** draft · **Decisions:** D-300, D-486, D-573, D-574, D-579, D-600, D-602, D-603. Also D-604, D-606, D-608 to D-610, D-612, D-616 to D-618, D-632, D-642, D-645, D-647
**Implementation plan:** `docs/design/build-plan.md`, P2

The capability `setup` lets the first superadmin create an account and a passkey from a setup link.
Engineers and AI agents read this spec before they change the setup flow.
The package `konfidence.cloud/controlplane/core/internal/setup` implements it.
`setup` owns the service and the flow, and no table. The capability `account` owns every table of the setup (D-601).

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/setup`.
"A client" means the UI or any other caller of the public port. A credential is optional.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Setup | The time before the first superadmin exists. |
| Setup state | The answer of `GetSetupState`: the phase of the setup. |
| Closed | The state after the first superadmin exists. The service then answers `not_found`. |
| Setup link | The URL `<publicURL>/setup#<token>`, backed by a link row of `account` (D-603, D-606). |
| Token | The secret of a setup link: 43 characters of base64url (account spec §2). |
| Ceremony | The state of one passkey registration that the issuer returns and the core stores (issuer spec §5.1). |

## 3. The browser registers a passkey in two calls, and the issuer checks it

```text
browser at /setup#<token>                 core                                   issuer
  │ BeginSetup(token, name, email) ──────►│ closed? link live?   (pool)
  │                                       │ BeginRegistration ──────────────────►│ options, ceremony
  │                                       │ InTx: CreateChallenge
  │◄──── creation_options_json ───────────┤
  │ navigator.credentials.create()
  │ FinishSetup(token, response_json) ───►│ closed? link live? challenge?  (pool)
  │                                       │ FinishRegistration ─────────────────►│ verified passkey
  │                                       │ InTx Serializable: closed? link? challenge?
  │                                       │   CreateSuperadmin, DeleteChallenges, EndLinks, CreateSession
  │◄──── FinishSetupResponse, Set-Cookie ─┤
```

- The core MUST call the issuer through `CoreEnv.Dial("issuer")` and the generated `PasskeyServiceClient` (D-600).
- No call of the issuer MUST happen inside a transaction (D-300). The client of the runtime refuses it.
- A finished setup MUST log the person in, so the browser opens the organisations without a second passkey dialog (D-632).

## 4. GetSetupState answers anonymously

```proto
package konfidence.setup.v1alpha1;

service SetupService {
  rpc GetSetupState(GetSetupStateRequest) returns (GetSetupStateResponse) {
    option (konfidence.access.v1alpha1.access).open = OPEN_ANONYMOUS;
    option (google.api.http) = { get: "/api/v1alpha1/setup" };
  }
}

message GetSetupStateRequest {}

message GetSetupStateResponse {
  SetupState setup_state = 1;
}

message SetupState {
  SetupPhase phase = 1;
}

enum SetupPhase {
  SETUP_PHASE_UNSPECIFIED = 0;
  SETUP_PHASE_REQUIRED = 1;
}
```

- `GetSetupState` MUST carry the access rule `OPEN_ANONYMOUS` (D-573).
- It MUST answer even when the request carries an invalid or expired credential (D-579).
- It MUST answer `SETUP_PHASE_REQUIRED` while no superadmin exists, and close as section 7 states.

## 5. BeginSetup and FinishSetup carry the token in the body

```proto
service SetupService {
  rpc BeginSetup(BeginSetupRequest) returns (BeginSetupResponse) {
    option (konfidence.access.v1alpha1.access).open = OPEN_ANONYMOUS;
    option (google.api.http) = { post: "/api/v1alpha1/setup:begin" body: "*" };
  }
  rpc FinishSetup(FinishSetupRequest) returns (FinishSetupResponse) {
    option (konfidence.access.v1alpha1.access).open = OPEN_ANONYMOUS;
    option (google.api.http) = { post: "/api/v1alpha1/setup:finish" body: "*" };
  }
}

message BeginSetupRequest {
  string token = 1 [(buf.validate.field).string.pattern = "^[A-Za-z0-9_-]{43}$"];
  string name = 2 [(buf.validate.field).string = { min_len: 1, max_len: 100, pattern: "\\S" }];
  string email = 3 [(buf.validate.field).string = { email: true, max_len: 254 }];
}

message BeginSetupResponse {
  // The member publicKey of PublicKeyCredentialCreationOptionsJSON, WebAuthn Level 3.
  string creation_options_json = 1;
}

message FinishSetupRequest {
  string token = 1 [(buf.validate.field).string.pattern = "^[A-Za-z0-9_-]{43}$"];
  // RegistrationResponseJSON of WebAuthn Level 3.
  string response_json = 2 [(buf.validate.field).string = { min_len: 1, max_bytes: 65536 }];
}

message FinishSetupResponse {}

enum SetupErrorReason {
  SETUP_ERROR_REASON_UNSPECIFIED = 0;
  SETUP_CLOSED = 1;
  SETUP_LINK_INVALID = 2;
  SETUP_PASSKEY_INVALID = 3;
}
```

- `BeginSetup` and `FinishSetup` MUST carry the access rule `OPEN_ANONYMOUS` (D-609).
- The token MUST travel in the body, never in the path or the query (D-606).
- WebAuthn options and responses MUST travel as JSON strings. The core MUST NOT parse them (D-600, D-609).
- Neither method takes a `request_id` (D-609, public API spec §9).
- Like `SETUP_CLOSED`, each new reason MUST carry the comment `buf:lint:ignore ENUM_VALUE_PREFIX`.
- The core MUST NOT log a token, `creation_options_json`, `response_json`, or a ceremony.
  The only exception is the `setup link` line of section 9, which a developer opens (D-618).

`BeginSetup` MUST run these steps in this order:

1. Answer `SETUP_CLOSED` while a superadmin exists (section 7).
2. Find the live setup link of the token, or answer `SETUP_LINK_INVALID`.
3. Draw a new user handle, and call `BeginRegistration` with the labels of issuer spec §5.1.
4. In one Read Committed transaction, store the challenge with the ceremony, the user handle, the name, and the address.
   It replaces any challenge of the link (account spec §8).
5. Answer `creation_options_json`.

`FinishSetup` MUST run these steps in this order:

1. Answer `SETUP_CLOSED` while a superadmin exists.
2. Find the live setup link of the token, or answer `SETUP_LINK_INVALID`.
3. Find the live challenge of the link, or answer `SETUP_PASSKEY_INVALID`.
4. Call `FinishRegistration` with the ceremony, the user handle, and `response_json`.
5. Open one Serializable transaction, take the setup lock, and run the steps 6 to 10 in it (D-610, D-642).
6. Answer `SETUP_CLOSED` while a superadmin exists.
7. Find the link again, or answer `SETUP_LINK_INVALID`. Find the same challenge again, or answer `SETUP_PASSKEY_INVALID`.
8. Create the superadmin with the name, the address, the user handle, and the verified passkey.
9. Delete every challenge of every setup link, and end every live setup link (account spec §7, §8).
10. Create a session for the new superadmin. It replaces the session of the caller (account spec §8b).
11. After the commit, set the session cookie (login spec §5).

## 6. Each failure answers one code and one reason

| Failure | Code | Reason |
| --- | --- | --- |
| a field breaks a rule of section 5 | `invalid_argument` | `INVALID_REQUEST` |
| a superadmin exists | `not_found` | `SETUP_CLOSED` |
| the token is wrong, used, ended, or expired | `failed_precondition` | `SETUP_LINK_INVALID` |
| no live challenge for the link, or another challenge than step 3 found | `failed_precondition` | `SETUP_PASSKEY_INVALID` |
| the issuer refuses the response with `invalid_argument` | `failed_precondition` | `SETUP_PASSKEY_INVALID` |
| the issuer fails otherwise, or misses its deadline of 5 s | `internal` | `INTERNAL` |

- One reason MUST cover a wrong, a used, and an expired link. The remedy is the same: a new link (D-609).
- `SETUP_PASSKEY_INVALID` tells the person to create the passkey again with the same link.
- Over REST, `not_found` MUST answer HTTP 404.

## 7. The service closes once a superadmin exists

- Every call of `SetupService` that passes validation MUST answer `not_found` with the reason `SETUP_CLOSED` once a superadmin exists (D-574).
- A call that fails validation answers `invalid_argument` first, because validation runs before the handler (public API §3, §11).
- The check MUST run on each call, so every replica closes at the same time without a restart.
- The UI MUST read `not_found` on `GetSetupState` as an installation that is set up.
- A retry of `FinishSetup` after its success MUST answer `SETUP_CLOSED` and set no cookie (D-609). The person then logs in on `/login`.
- Further superadmins join through `SuperadminService`, never through `SetupService` (D-647).
- A reset of a superadmin MUST keep the setup closed (D-605).

## 8. The first finished setup wins

- `FinishSetup` MUST create the account and the passkey in one Serializable transaction (D-610).
- The same transaction MUST delete every challenge of every setup link and end every setup link (D-617).
- After the setup, the database MUST hold no name and no address of another attempt (D-617).
- That transaction MUST check again that no superadmin exists.
- Of two setups at once, exactly one MUST create the superadmin. The other MUST answer `SETUP_CLOSED`.
- `FinishSetup` and `CreateLink` MUST call `account.LockSetup` before any other statement of their transaction (D-642).
- The second setup therefore waits until the first one is committed and visible, however slow the commit is.
- `db.InTx` then retries its serialization failure (database spec §5). The retry finds the superadmin and answers `SETUP_CLOSED`.
- Several setup links MAY be live at once. Any of them MAY finish the setup (D-603).
- A second `BeginSetup` with the same link MUST replace the challenge of the first. A `FinishSetup` of the first then answers `SETUP_PASSKEY_INVALID`.
- A link MUST hold at most one challenge. A unique constraint on `link_id` enforces it (account spec §4, D-616).
- Of two `BeginSetup` calls with one link at once, both MUST succeed, and the one that commits later wins. The `FinishSetup` of the winner MUST succeed.
- Every replica MUST accept every live link and every live challenge, because both lie in PostgreSQL (D-603, D-608).

## 9. A setup link comes from a command or from the start of a core in development

```go
// ErrClosed reports that a superadmin exists.
var ErrClosed = errors.New("setup: a superadmin exists")

// CreateLink creates a setup link in the transaction of its caller and returns its URL.
func CreateLink(ctx context.Context, tx db.Tx, publicURL *url.URL) (link string, expiresAt time.Time, err error)
```

- `CreateLink` MUST return `ErrClosed` while a superadmin exists, and create no link then (D-603).
- `CreateLink` MUST return the URL `<publicURL>/setup#<token>`.
- The caller of `CreateLink` opens the transaction. It is the command or the start of the core (database spec §2).
- Both callers MUST open a Serializable transaction (D-617). A link created beside a finishing setup then never outlives the setup.
- `db.InTx` retries a serialization failure. The retry finds the superadmin, and `CreateLink` returns `ErrClosed`.
- `konfidence superadmin invite` MUST call `CreateLink` and print the URL (commands spec §5).
- With `core.setup.logLink` set, each start of the core MUST call `CreateLink` once and log the URL while no superadmin exists (D-603).
- The core MUST call it once the database holds every embedded migration (core spec §8).
- The log line MUST carry the message `setup link` and the attributes `url` and `expires_at`, at level INFO.
- A failure of `CreateLink` at start MUST log an error and MUST NOT stop the core. `superadmin invite` still works.
- `core.setup.logLink` MUST default to off. Only `konfidence.dev.yaml` turns it on (D-603).

## 10. Conformance is tested through the public API and one browser flow

The Go tests run against the core and a clone of the template database.
Layout spec §7 forbids a test of the core to import the issuer.
The suite therefore registers a test issuer under the name `issuer`, through `runtime.DefineRequestPath`.
It serves `PasskeyService` on `github.com/go-webauthn/webauthn` v0.18.2, by the rules of issuer spec §5.1.
For the member spec, the test issuer also serves `CredentialService`, by the rules of issuer spec §5.3.
The issuer spec §16 tests the real issuer. The Playwright flow tests the binary.
The tests drive the passkey with `github.com/descope/virtualwebauthn` v1.0.5 (D-612).

| Outcome | Test |
| --- | --- |
| A new installation asks for its setup | call `GetSetupState` without a credential, expect `SETUP_PHASE_REQUIRED` |
| A browser with a stale cookie still reaches the setup | send an invalid session cookie, expect `SETUP_PHASE_REQUIRED` |
| The setup page reads the state over REST | GET `/api/v1alpha1/setup`, expect `"phase": "SETUP_PHASE_REQUIRED"` |
| The first superadmin finishes the setup | create a link, call `BeginSetup` and `FinishSetup`, expect success, then `GetSetupState` answers `not_found` |
| The first superadmin is logged in after the setup | finish a setup, call `GetSession` with its cookie, expect the name and the address |
| A setup that loses logs nobody in | finish two setups at once, expect a cookie only for the winner |
| An installation with a superadmin closes every method | after a setup, call each method with valid fields, expect `not_found` and `SETUP_CLOSED` |
| A link used twice fails | finish a setup with a link, call `BeginSetup` with the same link, expect `SETUP_CLOSED` |
| A retried finish after success fails safely | repeat the successful `FinishSetup`, expect `SETUP_CLOSED` and one superadmin |
| An expired link fails | create a link, move its expiry into the past, call `BeginSetup`, expect `SETUP_LINK_INVALID` |
| A wrong link fails | call `BeginSetup` with a random token of 43 characters, expect `SETUP_LINK_INVALID` |
| An invite after the setup fails | finish a setup, run `konfidence superadmin invite`, expect a refusal that says a superadmin exists, and no link |
| A malformed token is refused before any lookup | call `BeginSetup` with a token of 10 characters, expect `INVALID_REQUEST` |
| Two browsers finish at once | finish two setups with two links and two addresses at the same time, expect one success, one `SETUP_CLOSED`, and one superadmin |
| A second setup and an invite wait for a slow commit | hold the commit of a finishing setup, finish another one and run `konfidence superadmin invite`, release the commit, expect one success, one `SETUP_CLOSED`, and a refusal that says a superadmin exists |
| Two browsers begin with one link at once | call `BeginSetup` twice with one link at the same time, expect both to answer, one challenge for the link, and a finish that succeeds |
| A finished setup keeps no data of another attempt | begin with a second link as another person, finish with the first link, expect no name or address of the other person in the database |
| A failing issuer shows the client no cause | let the issuer fail, call `BeginSetup`, expect `internal` and `INTERNAL` without the cause, and a log line that names the cause and the procedure (public API spec §10) |
| A link from one replica works on another | start two cores on one database, begin on the first, finish on the second, expect success |
| A passkey for another origin is refused | sign the response for another origin, expect `SETUP_PASSKEY_INVALID` and no superadmin |
| A late finish is refused | finish after the challenge expired, expect `SETUP_PASSKEY_INVALID`, then a new `BeginSetup` succeeds |
| A development start shows a link | start with `core.setup.logLink: true`, expect the `setup link` line, and the URL opens the setup |
| A production start shows no link | start without `core.setup.logLink`, expect no `setup link` line |
| A setup call over REST answers like Connect | POST `/api/v1alpha1/setup:begin` with a wrong token, expect `failed_precondition` and `SETUP_LINK_INVALID` |

One Playwright flow covers the setup in a real browser, and CI runs it (D-612). Web spec §11 continues it up to the second login:

| Outcome | Test |
| --- | --- |
| A person sets up an installation in a real browser | run `konfidence superadmin invite`, open the URL in Chrome with its virtual authenticator, enter a name and an address, expect the empty list of organisations (D-632) |

- The flow MUST open the host of `publicURL`, such as `localhost`, never `127.0.0.1`. Only then does Chrome check the relying party ID against the origin.

## 11. Setup changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a phase | yes | Add it to `SetupPhase`. An old UI treats it as unknown and shows the setup page. |
| Add a method | yes | Give it an access rule and the check of section 7. |
| Add a reason | yes | Add it to `SetupErrorReason`. An old UI shows its generic error. |
| Change a validation rule | no | Loosen it first, then tighten it after the UI follows. |

## 12. Version 0.3.1 does not cover these cases

- The reset of a superadmin and invites of further superadmins. The [superadmin spec](../superadmin/SPEC.md) fixes them.
- How the Helm install prints the setup link of D-486. The Helm chart spec decides it.
- A limit of `BeginSetup` calls per link. Only a holder of a live link reaches the issuer.
