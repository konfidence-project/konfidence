# controlplane/issuer

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Only the core calls the issuer. It forwards `AuthService` and `/auth/` on the origin of the UI.
- Reach accounts, credentials, and sessions only through the internal API of the core. No database of its own.
- Hold no private key. The keyring or the KMS signs tokens and statements and applies the pepper.
- Reach the keyring and the notifier only through the core. Call no component directly.
- Discovery reads only the domain of an address. An unknown or unverified domain always gets the password field.
- A built-in login needs two factors. A passkey counts as both.
- Accept only single sign-on logins that the issuer started. Link accounts by issuer and subject.
- A session is an opaque cookie whose hash the core stores. Sudo mode lasts one hour after a second factor.
- Links, recovery codes, refresh tokens, and nonces work once.
- Every token is a signed envelope with ML-DSA-65. Access tokens live one hour.
- Test outcomes a person notices, as section 16 lists. OIDC runs against Hydra. SAML has no automated test.
