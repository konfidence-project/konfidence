# Login specification

**Version:** 0.1.0 · **Status:** draft · **Decisions:** D-300, D-391, D-473, D-632, D-644, D-645, D-652 to D-655
**Implementation plan:** `docs/plans/04-superadmin-console.md`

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
| Replaced session | The session that the same browser held before a login (D-645). |

## 3. A login crosses the issuer and comes back to the core

```text
browser ── AuthService ──► core: chain ──► login: forward ── Dial("issuer") ──► issuer: AuthService
   ▲                                                                              │ IssuerService, in process
   │                                        login: IssuerService ◄────────────────┘
   │                                          └─► account: login_challenge, passkey, session
   └────────── Set-Cookie ◄── core ◄── issuer ◄── CreateSession
```

- Internal API spec §7b fixes the messages, the headers, and the errors of both hops.
- `login` MUST forward a call outside every transaction (D-300).
- `login` MUST send the issuer nothing of the request but its message and the session ID.

## 4. login serves IssuerService on the internal port

- The core MUST register `IssuerService` on `CoreEnv.Servers.Internal`.
- Every call MUST pass the access table of access spec §14 before its handler.
- `CreateSession` MUST call `account.UsePasskey` and `account.CreateSession` in one transaction.
- `CreateSession` MUST refuse a `credential_id` that does not belong to `account_id`, with `failed_precondition`.

### 4.1 A failed login keeps its reason on the way to the client

- `apierror.Forward(err error) error` MUST turn the error of an internal call into one for the caller of the core.
- For an error with a reason, it MUST build a new error. It copies the code, the message, and the details.
- It MUST NOT return the error itself. Connect turns a remote error into `internal` and drops the reason.
- The forwarder MUST pass every error of the issuer through it. One without a reason MUST reach the client as `internal`, without the code of the issuer.
- Every forwarded call MUST carry a deadline of 5 s (internal API spec §8).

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

func NewSessions(pool *db.Pool) *Sessions
func (s *Sessions) FindCaller(ctx context.Context, value string) (access.Caller, error)
```

| `publicURL` | Name | `Secure` |
| --- | --- | --- |
| `https` | `__Host-konfidence-session` | yes |
| `http://localhost` | `konfidence-session` | no |

- No other package MUST build or parse the cookie.
- `setup` and `superadmin` MUST create their session through `account.CreateSession`, and set `SessionCookie` only after the commit.

### 5.1 Setup and superadmin register passkeys through login

```go
// ErrRegistrationRefused reports that the issuer refused the response of the browser.
var ErrRegistrationRefused = errors.New("login: passkey registration refused")

// BeginRegistration returns the creation options for the browser and the ceremony to store.
func BeginRegistration(ctx context.Context, c issuerv1connect.PasskeyServiceClient, userHandle []byte, name, email string) (optionsJSON string, ceremony []byte, err error)

// FinishRegistration returns the verified passkey.
func FinishRegistration(ctx context.Context, c issuerv1connect.PasskeyServiceClient, ch account.Challenge, responseJSON string) (account.Passkey, error)
```

- Both MUST use the labels of issuer spec §5.1 and a deadline of 5 s.
- `FinishRegistration` MUST return `ErrRegistrationRefused` when the issuer answers `invalid_argument`.
- Any other failure MUST reach the client as `internal`, without the code of the issuer.

## 6. The log holds IDs only

| Line at INFO | Attributes |
| --- | --- |
| `login` | `account_id` |
| `logout` | `account_id` |

- The issuer logs a failed login, because only it knows the cause (issuer spec §5.2).
- No line and no error MUST hold a cookie, a session value, a name, or an address (D-652).

## 7. Conformance is tested through the public API

The tests use the test issuer of setup spec §10. It also serves `AuthService`, by the rules of issuer spec §5.2.

| Outcome | Test |
| --- | --- |
| a superadmin logs in and is known | log in with the passkey, call `GetSession`, expect the name and the address |
| a failed login tells the person so | log in with an unknown passkey through the public port, expect `unauthenticated` and `LOGIN_FAILED` |
| a logout ends the session on every replica | log out on one core, use the old cookie on a second core, expect `unauthenticated` |
| a session ends after 12 hours | move its expiry into the past, expect `unauthenticated` |
| a new login replaces the session of the browser | log in twice with the cookie jar of one browser, expect the first cookie to open nothing |
| a script of a page cannot read the cookie, and it never leaves HTTPS | log in under an `https` public URL, expect `HttpOnly`, `Secure`, `SameSite=Lax`, and the `__Host-` name |
| a caller that names no component creates no session | call `CreateSession` on the internal port without the header, expect `permission_denied` and no session |
| the log names no person | log in and out, expect no name, address, or cookie in the log |

## 8. The login changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Rename the cookie | no | Read both names for 12 hours, then drop the old one. |
| Add a method to `AuthService` | yes | Forward it, and give it an access rule. |

## 9. Version 0.1.0 does not cover these cases

- Passwords, one-time codes, single sign-on, and tokens. P4 and later slices add them.
- The routes under `/auth/`. They follow with single sign-on.
- A page that lists or ends the other sessions of a person.
