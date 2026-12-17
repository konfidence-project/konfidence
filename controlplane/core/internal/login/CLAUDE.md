# controlplane/core/internal/login

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `login` forwards `AuthService` to the issuer, serves `IssuerService`, and owns the session cookie. It owns no table.
- Pass the issuer only the message and the session ID. Pass back only `Set-Cookie` and errors with a reason.
- Every call of `IssuerService` passes the access table. A caller that names no component always fails.
- Only this package builds or parses the cookie. `Secure` and the name follow the scheme of `publicURL`.
- Set the cookie only after the commit.
- Never log a cookie, a name, or an address.
- Test outcomes through the public API, as section 7 lists.
