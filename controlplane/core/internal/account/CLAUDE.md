# controlplane/core/internal/account

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `account` owns the schema `account`: `account`, `passkey`, `link`, `passkey_challenge`, `login_challenge`, and `session`. No other package writes them.
- Write functions take the `db.Tx` of the caller. `account` never opens a transaction and never calls a component.
- Kinds in version 0.2.0: the account `superadmin`, and the links `setup`, `superadmin`, `reset`, and `invite`. New kinds arrive through `ALTER TYPE … ADD VALUE`.
- Store only the SHA-256 hash of a link token. A token is 32 random bytes, base64url, 43 characters.
- An invite lives 7 days, every other link 24 hours. A new invite or reset link ends the earlier one.
- A session lives 12 hours. Store only the hash of its value. A login challenge lives 5 minutes and works once.
- A reset adds a passkey and keeps the earlier passkeys and sessions.
- Never put a name, an address, or a token into an error or a log line. The first finished setup ends every live setup link.
- A passkey challenge lives 5 minutes. A unique `link_id` keeps one per link; a new one replaces the old in one statement, and the later commit wins.
- A finished setup deletes every challenge of every setup link.
- `LockSetup` serialises the transactions that finish a setup or create a setup link.
- Compare every expiry with `now()` of PostgreSQL, so every replica agrees.
- The e-mail address of a superadmin is unique among superadmins only, and nobody verifies it.
- Test outcomes through the setup flow and the ownership test, as section 10 lists.
