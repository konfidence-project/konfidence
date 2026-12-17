# controlplane/core/internal/superadmin

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `superadmin` owns `SuperadminService` and no table. It calls the exported functions of `account`.
- The list and the link calls need a superadmin. `CheckLink` and the four flow calls are anonymous, and the token is the proof.
- Call the issuer only outside a transaction. A finish call takes `account.UseLink` first, so a link works once.
- A reset adds a passkey to the same account and keeps the earlier passkeys and sessions.
- Both finish calls create a session and set its cookie.
- `CheckLink` answers `LINK_KIND_SETUP` also for a used setup link.
- Never log a name, an address, a token, or WebAuthn JSON.
- Test outcomes through the public API, as section 8 lists.
