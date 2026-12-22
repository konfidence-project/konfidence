# controlplane/core/internal/login

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `login` forwards `AuthService` to the issuer, serves `IssuerService`, and owns the session cookie. It owns no table.
- Pass the issuer only the message, the session ID, and the client data. Pass back only `Set-Cookie` and errors with a reason.
- Build `Konfidence-Client-Agent` and `Konfidence-Client-Address` yourself through `ClientOf`. Drop the client's own headers of those names.
- Believe `X-Forwarded-For` only from hops in `core.http.trustedProxies`, read from the right.
- `FindCaller` fills `SessionID` and `SudoUntil`, and touches the session. The touch writes at most once a minute and never fails the request.
- A login starts sudo mode for `core.sudo.length`. `RenewSudo` yields a new session value and cookie. `EndSudo` keeps the cookie.
- A sudo code counts as an attempt on the address hash of the account, like a login code.
- Every call of `IssuerService` passes the access table. A caller that names no component always fails.
- Only this package builds or parses the cookie. `Secure` and the name follow the scheme of `publicURL`.
- An attempt counts and commits before the issuer checks it. Known and unknown addresses get the same answers.
- A password or a recovery code alone never creates a session.
- Set the cookie only after the commit.
- Never log a cookie, a name, an address, a hash, a secret, a user agent, or an IP address.
- Test outcomes through the public API, as section 7 lists.
