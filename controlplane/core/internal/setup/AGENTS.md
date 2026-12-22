# controlplane/core/internal/setup

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `setup` owns `SetupService` and the flow, and no table. It calls the exported functions of `account`.
- Every method is anonymous and answers even with a stale or invalid credential.
- Once a superadmin exists, every call that passes validation answers `not_found` with `SETUP_CLOSED`, checked on each call.
- `BeginSetup` and `FinishSetup` take the token in the body and pass WebAuthn JSON unparsed to and from the issuer.
- Call the issuer only outside a transaction. `FinishSetup` writes everything in one Serializable transaction that checks again for a superadmin.
- A link holds at most one challenge. Of two `BeginSetup` calls with one link at once, the later commit wins.
- A finished setup creates a session and sets its cookie after the commit. The browser opens `/admin/organisations`.
- A finished setup deletes every challenge of every setup link, so no name or address of another attempt remains.
- A wrong, used, or expired link answers `SETUP_LINK_INVALID`. A refused passkey or a missing challenge answers `SETUP_PASSKEY_INVALID`.
- Never log a token, a ceremony, or WebAuthn JSON. The only exception is the `setup link` line of section 9.
- `FinishSetup` and `CreateLink` take `account.LockSetup` first, so a second setup waits for a slow commit of the first.
- `CreateLink` serves `konfidence superadmin invite` and `core.setup.logLink`. Both call it in a Serializable transaction.
- Test outcomes through the public API, as section 10 lists. One Playwright flow in Chrome covers the setup and the login.
