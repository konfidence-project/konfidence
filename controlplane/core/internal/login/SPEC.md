# Login specification

**Version:** 0.3.0 · **Status:** draft · **Decisions:** D-300, D-391, D-451, D-473. Also D-632, D-644, D-645, D-652 to D-655, D-672, D-673, D-675, D-680, D-684, D-688, D-806. And D-753, D-759, D-793, D-795
**Implementation plan:** `docs/plans/06-projects-and-roles.md`

The capability `login` is the side of the core in a login. The issuer decides who may log in.
`login` forwards `AuthService` to the issuer, serves `IssuerService`, and owns the session cookie.
Engineers and AI agents read this spec before they change a login, a session, or the cookie.
The package `konfidence.cloud/controlplane/core/internal/login` implements it. It owns no table.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/login`.
"A caller" means another package of the core, such as `setup`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Forwarded call | A call of `AuthService` that the core passes on to the issuer. |
| Session cookie | The cookie of issuer spec §7. |
| Address hash | The keyed hash of a login address (account spec §2). |
| Password login | A login whose password was correct and whose second factor is open (account spec §2). |
| Replaced session | The session that the same browser held before a login (D-645). |
| Client data | The user agent and the IP address of the browser that opens a session (D-795). |
| Trusted proxy | A hop in `core.http.trustedProxies` whose `X-Forwarded-For` entry the core believes (core spec §7). |
| Sudo mode | The time after a second factor in which protected actions pass (issuer spec §7.1). |

## 3. A login crosses the issuer and comes back to the core

```text
browser ── AuthService ──► core: chain ──► login: forward ── Dial("issuer") ──► issuer: AuthService
   ▲                                                                              │ IssuerService, in process
   │                                        login: IssuerService ◄────────────────┘
   │                                          ├─► account: login_challenge, passkey, password_login, session
   │                                          └─► keyring: Hmac of the address
   └────────── Set-Cookie ◄── core ◄── issuer ◄── CreateSession
```

- Internal API spec §7b fixes the messages, the headers, and the errors of both hops.
- `login` MUST forward a call outside every transaction (D-300).
- `login` MUST send the issuer nothing of the request but its message, the session ID, and the client data.
- `login` MUST carry the client data in the headers `Konfidence-Client-Agent` and `Konfidence-Client-Address` (section 5.2).
- `login` MUST build both headers itself. It MUST drop headers of the same names that the client sent.
- `login` MUST leave out `Konfidence-Client-Address` when the address is unknown.

## 4. login serves IssuerService on the internal port

- The core MUST register `IssuerService` on `CoreEnv.Servers.Internal`.
- Every call MUST pass the access table of access spec §14 before its handler.
- `CreateSession` MUST call `account.UsePasskey` and `account.CreateSession` in one transaction.
- `CreateSession` MUST refuse a `credential_id` that does not belong to `account_id`, with `failed_precondition`.
- `CreateSession`, `FinishCodeLogin`, and `FinishNewAuthenticator` each create a session.
- Each of them MUST store the client data of its request, and start sudo mode (issuer spec §7.1).
- The end of sudo mode MUST be the time of the database plus `core.sudo.length`.
- An `ip_address` that does not parse as an IP address MUST be stored as unknown.

### 4.3 login keeps sudo mode for the issuer

- `BeginSudo` MUST return the passkeys of the account of the session, and whether it has an authenticator.
- `FindSudoAuthenticator` MUST count an attempt for the address hash of the account, as section 4.2 counts a code.
  It MUST commit the attempt before it answers, and answer `LOGIN_DELAYED` while the address waits.
- `RenewSudo` MUST call `account.RenewSudo` in one transaction with the use of its proof.
- For a passkey, that transaction MUST also call `account.UsePasskey`.
- `RenewSudo` MUST refuse a passkey of another account with `failed_precondition`.
- For a code, `RenewSudo` MUST use the time step and reset the count, as `FinishCodeLogin` does.
- `RenewSudo` MUST refuse a used step or a changed authenticator with `failed_precondition`.
- `EndSudo` MUST call `account.EndSudo`, and MUST succeed when sudo mode has already ended.
- Each of the four MUST answer `not_found` for a session that has ended.

### 4.1 A failed login keeps its reason on the way to the client

- `apierror.Forward(err error) error` MUST turn the error of an internal call into one for the caller of the core.
- For an error with a reason, it MUST build a new error. It copies the code, the message, and the details.
- It MUST NOT return the error itself. Connect turns a remote error into `internal` and drops the reason.
- The forwarder MUST pass every error of the issuer through it. One without a reason MUST reach the client as `internal`, without the code of the issuer.
- Every forwarded call MUST carry a deadline of 5 s (internal API spec §8).

### 4.2 login counts each attempt before the issuer checks it

- `login` MUST turn the address into lowercase, and ask the keyring for its MAC with the purpose `LOGIN_ADDRESS` (D-675).
- `login` MUST call the keyring outside every transaction (D-300).
- `StartPasswordLogin` and `StartCodeLogin` MUST call `account.AddAttempt` and commit it before they answer.
- For a waiting address, both MUST answer `LOGIN_DELAYED` with the remaining time, rounded up to full seconds.
- `StartPasswordLogin` MUST count and wait for an address without an account exactly as for a known one.
- `AcceptPassword` and `UseRecoveryCode` MUST take back only the attempt that they name.
- `AcceptPassword` MUST refuse an account that the address does not name, with `failed_precondition`.
- `StartCodeLogin`, `UseRecoveryCode`, and both finish calls MUST take the address hash from the row of the password login.
- `FinishCodeLogin` and `FinishNewAuthenticator` MUST reset the count and create the session in one transaction.
- `UseRecoveryCode` MUST NOT create a session (D-680).
- The answer of an internal call MUST be the code of internal API spec §7b. The issuer turns it into the answer for the client.

## 5. One package builds and reads the cookie

```go
package login

// CookieName returns the name of the session cookie for the scheme of publicURL.
func CookieName(publicURL *url.URL) string

// SessionCookie returns the Set-Cookie value that opens the session.
func SessionCookie(publicURL *url.URL, value account.SessionValue, expiresAt time.Time) string

// EndedCookie returns the Set-Cookie value that removes the session cookie.
func EndedCookie(publicURL *url.URL) string

// Sessions finds the caller behind a cookie for the access chain (access spec §4.1).
type Sessions struct { /* unexported */ }

func NewSessions(p *db.Pool) *Sessions
func (s *Sessions) FindCaller(ctx context.Context, value string) (access.Caller, error)

// Client is the client data of a request. Address is the zero value when it is unknown.
type Client struct {
	UserAgent string
	Address   netip.Addr
}

// ClientOf reads the client data of a request. peer is the remote address of the connection.
func ClientOf(header http.Header, peer string, trusted []netip.Prefix) Client
```

| `publicURL` | Name | `Secure` |
| --- | --- | --- |
| `https` | `__Host-konfidence-session` | yes |
| `http://localhost` | `konfidence-session` | no |

- No other package MUST build or parse the cookie.
- `FindCaller` MUST return the kind of the account: `Superadmin` or `Member`.
- `FindCaller` MUST fill `SessionID` and `SudoUntil` of the caller from the session (access spec §4.1).
- `FindCaller` MUST call `account.TouchSession` after it found the session. The core writes the last activity at most once a minute (D-753).
- A failed `TouchSession` MUST NOT fail the request. `FindCaller` logs `session touch failed` at WARN with `session_id`.
- `RenewSudo` MUST return `SessionCookie` with the new session value and the unchanged expiry of the session.
- `login` MUST hand the cookie to the issuer only after the commit. The old value then opens nothing.
- `EndSudo` MUST NOT set a cookie, because the session value stays.
- `setup`, `superadmin`, and `member` MUST create their session through `account.CreateSession`, and set `SessionCookie` only after the commit.

### 5.1 Setup, superadmin, and member register passkeys through login

```go
// ErrRegistrationRefused reports that the issuer refused the response of the browser.
var ErrRegistrationRefused = errors.New("login: passkey registration refused")

// BeginRegistration returns the creation options for the browser and the ceremony to store.
func BeginRegistration(ctx context.Context, c issuerv1connect.PasskeyServiceClient, kind account.Kind, userHandle []byte, name, email string) (optionsJSON string, ceremony []byte, err error)

// FinishRegistration returns the verified passkey.
func FinishRegistration(ctx context.Context, c issuerv1connect.PasskeyServiceClient, ch account.Challenge, responseJSON string) (account.Passkey, error)
```

- Both MUST use a deadline of 5 s. `BeginRegistration` MUST use the labels of issuer spec §5.1 for the kind of the account.
- `FinishRegistration` MUST return `ErrRegistrationRefused` when the issuer answers `invalid_argument`.
- Any other failure MUST reach the client as `internal`, without the code of the issuer.

### 5.2 The core reads the client data from the request

- The user agent MUST be the header `User-Agent`, cut to 512 bytes at a UTF-8 boundary.
- Without a trusted proxy, the address MUST be the address of the connection.
- When the connection comes from a trusted proxy, `ClientOf` MUST read `X-Forwarded-For` from the right.
  It MUST skip each entry inside `core.http.trustedProxies`, and take the first other entry.
- An entry that does not parse as an IP address MUST end the walk with an unknown address.
- A list of trusted entries only MUST yield its leftmost entry.
- `setup`, `superadmin`, and `member` MUST take the client data of their own request through `ClientOf`.
- The core MUST store the raw user agent. The UI derives the browser and the system for display (D-795).

## 6. The log holds IDs only

| Line at INFO | Attributes |
| --- | --- |
| `login` | `account_id` |
| `logout` | `account_id` |
| `recovery code used` | `account_id` |
| `sudo started` | `account_id` |
| `sudo ended` | `account_id` |

- The issuer logs a failed login, because only it knows the cause (issuer spec §5.2).
- No line and no error MUST hold a cookie, a session value, a name, or an address (D-652).
- The same holds for a hash, a secret, an address hash, a user agent, and an IP address.

## 7. Conformance is tested through the public API

The tests use the test issuer of setup spec §10. It also serves `AuthService`, by the rules of issuer spec §5.2.
The tests of the password login act as the issuer. They call `IssuerService` on the internal port.

| Outcome | Test |
| --- | --- |
| a superadmin logs in and is known | log in with the passkey, call `GetSession`, expect the name and the address |
| a failed login tells the person so | log in with an unknown passkey through the public port, expect `unauthenticated` and `LOGIN_FAILED` |
| a logout ends the session on every replica | log out on one core, use the old cookie on a second core, expect `unauthenticated` |
| a session ends after 12 hours | move its expiry into the past, expect `unauthenticated` |
| a new login replaces the session of the browser | log in twice with the cookie jar of one browser, expect the first cookie to open nothing |
| a script of a page cannot read the cookie, and it never leaves HTTPS | log in under an `https` public URL, expect `HttpOnly`, `Secure`, `SameSite=Lax`, and the `__Host-` name |
| a caller that names no component creates no session | call `CreateSession` on the internal port with a certificate of the identity CA that names no component, expect `permission_denied` and no session |
| a member logs in with a passkey and is known | log in, call `GetSession`, expect `ACCOUNT_KIND_MEMBER`, the name, and the address |
| a password alone opens no session | call `StartPasswordLogin` and `AcceptPassword`, expect no session, and `not_found` from `FinishNewAuthenticator` |
| a one-time code works once | finish two logins with one time step at the same time, expect one session |
| a recovery code works once | use one code in two logins, expect the second to fail |
| a recovery code alone opens no session | call `UseRecoveryCode`, expect no session, and `not_found` from `FinishCodeLogin` |
| a person with a new authenticator has 10 new recovery codes | finish the new authenticator, expect the old codes to fail and a new one to work |
| an unfinished change of the authenticator keeps the old one | call only `UseRecoveryCode`, expect the old authenticator to log in |
| an unknown address waits like a known one | start 5 logins for each, expect the same answers and `LOGIN_DELAYED` with the same time for the sixth |
| another letter case gives no further attempts | start 5 logins for one address in different letter case, expect `LOGIN_DELAYED` for the sixth |
| guesses at the same time count one by one | start 20 logins for one address at once, expect 5 to pass |
| a correct password does not clear the count of others | fail 4 times, accept a password, fail once, expect the next attempt to wait |
| a complete login clears the count | fail 4 times, finish a login, expect 4 more attempts without a wait |
| a superadmin has no password login | call `StartPasswordLogin` with the address of a superadmin, expect the answer for an unknown address |
| a copy of the database names no failed address | start a login for an unknown address, expect the address in no table |
| the log names no person | log in, enter and end sudo mode, and log out, expect no name, address, user agent, IP address, or cookie in the log |
| a login records the browser and its address | log in with a `User-Agent`, read the member through `GetMember`, expect that user agent and the client address |
| a client cannot set its own address | send `Konfidence-Client-Address` with a login, expect the address of the connection on the session |
| a trusted proxy names the client | set `core.http.trustedProxies` to the test client, send `X-Forwarded-For`, expect its address on the session |
| an untrusted proxy names nobody | send `X-Forwarded-For` without a trusted proxy, expect the address of the connection |
| the last activity follows use, but not every request | move the last activity 2 minutes back, call twice, expect one new time for both calls |
| a login starts sudo mode | log in, call `GetSession`, expect `sudo_expire_time` one `core.sudo.length` after the login |
| a renewed sudo mode replaces the cookie | finish `RenewSudo`, expect a new cookie, and `unauthenticated` for the old one |
| a code for sudo mode counts as an attempt | fail 5 codes in the sudo dialog, expect `LOGIN_DELAYED` for the next login of that address |
| "End now" keeps the person logged in | call `EndSudo`, expect `GetSession` to work without `sudo_expire_time` |

## 8. The login changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Rename the cookie | no | Read both names for 12 hours, then drop the old one. |
| Add a method to `AuthService` | yes | Forward it, and give it an access rule. |
| Add a trusted proxy | yes | Add its CIDR to `core.http.trustedProxies`. New sessions record the client behind it. |

## 9. Version 0.3.0 does not cover these cases

- Single sign-on and tokens. Later slices add them.
- The new hash of a password after a change of its parameters (issuer spec §18).
- The routes under `/auth/`. They follow with single sign-on.
- A page that lists or ends the own sessions of a person (D-753). It follows in P4c (D-795).
- The header `Forwarded` of RFC 7239. Only `X-Forwarded-For` names a client.
- A location from a GeoIP database (D-753).
