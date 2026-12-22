# controlplane/core/internal/account

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `account` owns the schema `account`: `account`, `passkey`, `link`, `passkey_challenge`, `login_challenge`, `session`, and the seven tables of members. No other package writes them.
- Write functions take the `db.Tx` of the caller. `account` never opens a transaction and never calls a component.
- Kinds in version 0.4.0: the accounts `superadmin` and `member`, and the links `setup`, `superadmin`, `reset`, `invite`, and `member_reset`. New kinds arrive through `ALTER TYPE … ADD VALUE`.
- Store only the SHA-256 hash of a link token. A token is 32 random bytes, base64url, 43 characters.
- An invite lives 7 days, every other link 24 hours. A new reset link ends the earlier one.
- An invite carries a role, a scope, and its inviter. A new invite ends the earlier one of the same organisation, address, and scope.
- The invite list shows every invite whose `ended_at` is null, expired ones included.
- A session lives 12 hours. Store only the hash of its value. A login challenge lives 5 minutes and works once.
- A login starts sudo mode for `core.sudo.length`. Each renewal draws a new session value. `TouchSession` writes at most once a minute.
- `DeleteMembership` returns the remaining memberships. The caller deletes the bindings first, and ends the sessions at 0.
- A reset of a superadmin adds a passkey and keeps the earlier passkeys and sessions. A reset of a member replaces all login data and ends every session, the sessions last.
- An attempt counts before its check. `AddAttempt` locks the row of the address hash.
- Passwords, recovery codes, and login addresses reach the database only as keyed hashes, and authenticator secrets only encrypted.
- Never put a name, an address, or a token into an error or a log line. The first finished setup ends every live setup link.
- A passkey challenge lives 5 minutes. A unique `link_id` keeps one per link; a new one replaces the old in one statement, and the later commit wins.
- A finished setup deletes every challenge of every setup link.
- `LockSetup` serialises the transactions that finish a setup or create a setup link.
- Compare every expiry with `now()` of PostgreSQL, so every replica agrees.
- An e-mail address is unique per kind of account, and nobody verifies it.
- Test outcomes through the setup flow and the ownership test, as section 10 lists.
