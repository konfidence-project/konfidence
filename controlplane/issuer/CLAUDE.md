# controlplane/issuer

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Only the core calls the issuer. It forwards `AuthService` and `/auth/` on the origin of the UI.
- Reach accounts, credentials, and sessions only through the internal API of the core. No database of its own.
- Hold no private key. The keyring or the KMS signs tokens and statements and applies the pepper.
- Reach the keyring and the notifier only through the core. Call no component directly.
- Discovery arrives with single sign-on. It reads only the domain of an address. An unknown or unverified domain always gets the password field.
- A built-in login needs two factors. A passkey counts as both.
- No login step reveals whether an account exists. Every address gets the same message, wait, and hashing work.
- A password login answers a challenge. Only `VerifyCode` or `ConfirmAuthenticator` yields a session.
- Take the turn for hashing first, then count the attempt, then hash. An unknown address does the same work against a dummy hash.
- A recovery code opens no session. The person adds a new authenticator first.
- `CredentialService` hashes passwords and creates authenticators for the core, and keeps no state.
- `PasskeyService` creates registration options and verifies the response, and keeps no state. The core stores the ceremony and the passkey.
- Passkey logins go through `BeginPasskey` and `FinishPasskey`. The core keeps the challenge, and each response gets one attempt. Every refusal answers `LOGIN_FAILED`.
- The core creates sessions and builds the cookie. Pass its `Set-Cookie` on unchanged.
- Never log a name, an address, a user agent, or an IP address.
- Never log a cookie, a credential ID, a password, a code, a key, or WebAuthn JSON.
- The relying party ID and the only origin come from `publicURL`. Registrations require a discoverable credential and user verification, and no attestation.
- A superadmin logs in on `/login` with a passkey, gets no recovery codes, and resets a lost passkey through a link.
- Accept only single sign-on logins that the issuer started. Link accounts by issuer and subject.
- A session is an opaque cookie whose hash the core stores. It records the user agent and IP address that the core sends.
- A login starts sudo mode for `core.sudo.length`, 1 h by default. `FinishSudo` renews it with a passkey or an authenticator code. It accepts no password and no recovery code.
- Every login and every entry into sudo mode yields a new session value. A wrong sudo proof answers `SUDO_FAILED` and changes nothing.
- An invite carries a role and a scope. A new one ends the earlier invite of the same organisation, address, and scope.
- An Administrator resets only a member of their organisation alone. A superadmin resets any member. Both need sudo mode.
- Links, recovery codes, refresh tokens, and nonces work once. Only accounts with a password get recovery codes.
- Every token is a signed envelope with ML-DSA-65. Access tokens live one hour.
- A bridge token needs a proof that the issuer verified against the enrolled bridge key. The core checks the nonce first.
- A bridge token names landscape, organisation, and key fingerprint. The token key of the organisation signs it for one hour.
- Test outcomes a person notices, as section 16 lists. OIDC runs against Hydra. SAML has no automated test.
