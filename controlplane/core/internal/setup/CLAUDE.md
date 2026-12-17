# controlplane/core/internal/setup

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `setup` owns `SetupService` and the flow, and no table. It calls the exported functions of `account`.
- Every method is anonymous and answers even with a stale or invalid credential.
- Once a superadmin exists, every call that passes validation answers `not_found` with `SETUP_CLOSED`, checked on each call.
- `BeginSetup` and `FinishSetup` take the token in the body and pass WebAuthn JSON unparsed to and from the issuer.
- Call the issuer only outside a transaction. `FinishSetup` writes everything in one Serializable transaction that checks again for a superadmin.
- A wrong, used, or expired link answers `SETUP_LINK_INVALID`. A refused passkey or a missing challenge answers `SETUP_PASSKEY_INVALID`.
- Never log a token, a ceremony, or WebAuthn JSON.
- `CreateLink` serves `konfidence superadmin invite` and `core.setup.logLink`.
- Test outcomes through the public API, as section 10 lists. One Playwright flow in Chrome is the exit check of P2.
