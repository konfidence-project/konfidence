# Account specification

**Version:** 0.1.3 · **Status:** draft · **Decisions:** D-287, D-296, D-302, D-306, D-393, D-438, D-472, D-475. Also D-486, D-601, D-603, D-605, D-607, D-608, D-616, D-617, D-642
**Implementation plan:** `docs/design/build-plan.md`, P2

The capability `account` owns the accounts of an installation, their passkeys, their links, and the challenges of a passkey registration.
Engineers and AI agents read this spec before they change one of these tables or call one of its functions.
The package `konfidence.cloud/controlplane/core/internal/account` implements it.
Version 0.1.0 holds what the first superadmin needs. It keeps room for invites, resets, and members.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/account`.
"A caller" means another package of the core. In P2 these are `setup` and the command `konfidence superadmin invite`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Account | One person in an installation, with a kind (D-472). |
| Superadmin | An account of the kind `superadmin`. It manages organisations and never holds a membership (D-393, D-438). |
| Passkey | A WebAuthn credential of one account, stored as its public key (D-475). |
| User handle | The 32 random bytes that name an account to its passkeys. A passkey login returns them. |
| Link | A row that a single-use URL opens, such as a setup link (D-603). |
| Token | The secret part of a link URL: 32 random bytes, base64url without padding, 43 characters. |
| Token hash | The SHA-256 hash of the 32 bytes of a token. Only the hash lies in the database. |
| Live link | A link that has not ended and has not expired. |
| Passkey challenge | The row that holds one ceremony of the issuer between `BeginSetup` and `FinishSetup` (D-608). |
| Ceremony | The opaque state of one registration that the issuer returns (issuer spec §5.1). |

## 3. Callers open the transaction, and account writes its own schema

```text
setup.BeginSetup (opener)                      setup.FinishSetup (opener)
  │ pool: SuperadminExists, FindLink              │ pool: SuperadminExists, FindLink, FindChallenge
  │ issuer: BeginRegistration (no transaction)    │ issuer: FinishRegistration (no transaction)
  │ InTx(Read Committed)                          │ InTx(Serializable): LockSetup
  ▼                                               ▼
account.CreateChallenge ──► account.passkey_challenge    account.SuperadminExists, FindLink, FindChallenge
                                                  account.CreateSuperadmin ──► account.account, account.passkey
                                                  account.DeleteChallenges ──► account.passkey_challenge
                                                  account.EndLinks         ──► account.link
```

- `account` MUST own the schema `account` with the tables `account`, `passkey`, `link`, and `passkey_challenge` (D-601).
- `account` MUST NOT open a transaction. Its write functions take the `db.Tx` of their caller (D-289, D-297).
- `account` MUST NOT call another component. The caller calls the issuer outside every transaction (D-300).
- Version 0.1.0 MUST NOT hold an `exports.sql`. No other capability reads these tables in SQL.

## 4. Four tables hold accounts, passkeys, links, and challenges

Every table has `id uuid PRIMARY KEY DEFAULT uuidv7()`, `created_at`, and `updated_at`, both `timestamptz NOT NULL DEFAULT now()` (D-302).
Tables whose rows change also have `version bigint NOT NULL DEFAULT 1`.

```sql
CREATE TYPE account.account_kind AS ENUM ('superadmin');
CREATE TYPE account.link_kind AS ENUM ('setup');
```

`account.account`, with `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `kind` | `account.account_kind` | `NOT NULL` |
| `name` | `text` | `NOT NULL`, 1 to 100 characters |
| `email` | `text` | `NOT NULL`, 3 to 254 characters |
| `user_handle` | `bytea` | `NOT NULL`, `UNIQUE`, exactly 32 bytes |

- A unique index on `lower(email)` `WHERE kind = 'superadmin'` MUST keep an address unique among superadmins (D-607).
- The address of a superadmin MUST NOT be unique across kinds, because one person may hold two accounts (D-438).

`account.passkey`, with `version`, because a login changes `sign_count` and `backup_state`:

| Column | Type | Constraint |
| --- | --- | --- |
| `account_id` | `uuid` | `NOT NULL`, references `account.account (id)` `ON DELETE RESTRICT` |
| `credential_id` | `bytea` | `NOT NULL`, `UNIQUE`, 1 to 1023 bytes |
| `public_key` | `bytea` | `NOT NULL`, the COSE_Key |
| `sign_count` | `bigint` | `NOT NULL`, 0 to 4294967295 |
| `aaguid` | `bytea` | `NOT NULL`, exactly 16 bytes |
| `transports` | `text[]` | `NOT NULL DEFAULT '{}'` |
| `backup_eligible` | `boolean` | `NOT NULL` |
| `backup_state` | `boolean` | `NOT NULL` |

`account.link`, with `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `kind` | `account.link_kind` | `NOT NULL` |
| `token_hash` | `bytea` | `NOT NULL`, `UNIQUE`, exactly 32 bytes |
| `expires_at` | `timestamptz` | `NOT NULL` |
| `used_at` | `timestamptz` | null until the link finished its flow |
| `ended_at` | `timestamptz` | null while the link may still work |

- A check MUST require `ended_at` wherever `used_at` is set.

`account.passkey_challenge`, without `version`, because a challenge never changes:

| Column | Type | Constraint |
| --- | --- | --- |
| `link_id` | `uuid` | `NOT NULL`, `UNIQUE`, references `account.link (id)` `ON DELETE RESTRICT` |
| `user_handle` | `bytea` | `NOT NULL`, exactly 32 bytes |
| `ceremony` | `bytea` | `NOT NULL` |
| `name` | `text` | `NOT NULL`, the name for the account to create |
| `email` | `text` | `NOT NULL`, the address for the account to create |
| `expires_at` | `timestamptz` | `NOT NULL` |

- A link MUST hold at most one challenge. The unique constraint on `link_id` enforces it, also against two calls at once (D-616).
- The database MUST NOT hold a token, only its hash.
- The database MUST NOT hold a private key of a passkey. The authenticator keeps it.

## 5. Version 0.1.0 knows one kind of account and one kind of link

| Kind | Exists in 0.1.0 | Arrives with |
| --- | --- | --- |
| account `superadmin` | yes | P2 |
| account `member` | no | the slice that adds memberships (D-438) |
| link `setup` | yes | P2 (D-603) |
| link `invite` | no | the slice that adds invites (issuer spec §8) |
| link `reset` | no | P3, for the passkey of a superadmin (D-605) and the second factor of a member (D-476) |

- A new kind MUST arrive as `ALTER TYPE … ADD VALUE` in a migration of the schema `account`.
- A link that names an account, such as a reset, MUST add a nullable column `account_id`. A setup link names no account.
- A reset MUST register the new passkey on the existing account, so the account and its history stay (D-605).

## 6. account exports functions for links, challenges, and superadmins

```go
package account

type LinkKind string

const LinkSetup LinkKind = "setup"

// Token is the secret of a link URL. It never reaches the database.
type Token string

type Link struct {
	ID        uuid.UUID
	Kind      LinkKind
	ExpiresAt time.Time
}

type Challenge struct {
	ID         uuid.UUID
	LinkID     uuid.UUID
	UserHandle []byte
	Ceremony   []byte
	Name       string
	Email      string
	ExpiresAt  time.Time
}

type Passkey struct {
	CredentialID   []byte
	PublicKey      []byte
	SignCount      uint32
	AAGUID         []byte
	Transports     []string
	BackupEligible bool
	BackupState    bool
}

type NewSuperadmin struct {
	Name       string
	Email      string
	UserHandle []byte
	Passkey    Passkey
}

var (
	ErrLinkInvalid      = errors.New("account: link is unknown, ended, or expired")
	ErrChallengeInvalid = errors.New("account: no live passkey challenge")
)

func NewUserHandle() ([]byte, error)

func CreateLink(ctx context.Context, tx db.Tx, kind LinkKind) (Token, Link, error)
func FindLink(ctx context.Context, r db.Reader, kind LinkKind, token Token) (Link, error)
func EndLinks(ctx context.Context, tx db.Tx, kind LinkKind, used uuid.UUID) error

func CreateChallenge(ctx context.Context, tx db.Tx, c Challenge) (Challenge, error)
func FindChallenge(ctx context.Context, r db.Reader, linkID uuid.UUID) (Challenge, error)
func DeleteChallenges(ctx context.Context, tx db.Tx, kind LinkKind) error

func LockSetup(ctx context.Context, tx db.Tx) error
func SuperadminExists(ctx context.Context, r db.Reader) (bool, error)
func CreateSuperadmin(ctx context.Context, tx db.Tx, s NewSuperadmin) (uuid.UUID, error)
```

- `NewUserHandle` MUST return 32 bytes from `crypto/rand`.
- `LockSetup` MUST take one transaction-level advisory lock of PostgreSQL, the same in every replica (D-642).
  PostgreSQL releases it once the transaction ends and its rows are visible to others.
- Every expiry MUST compare against `now()` of PostgreSQL, so every replica judges a link alike (D-603).

## 7. A link works once and lives 24 hours

- `CreateLink` MUST draw 32 bytes from `crypto/rand`, store their SHA-256 hash, and return the token.
- A setup link MUST expire 24 hours after `CreateLink` (D-486, D-603).
- `FindLink` MUST return `ErrLinkInvalid` for a token of another kind, an unknown token, an ended link, and an expired link.
- `FindLink` MUST return `ErrLinkInvalid` for a token that is not 43 characters of base64url.
- `FindLink` MUST look a token up by its hash only, through the unique index.
- `EndLinks` MUST set `used_at` and `ended_at` on the link `used`, and `ended_at` on every other live link of `kind`.
- `EndLinks` MUST set `updated_at = now()` and `version = version + 1` on each row it changes (D-319).
- Several setup links MAY be live at once. The first finished setup ends all of them (D-603).

## 8. A passkey challenge lives 5 minutes and works once

- `CreateChallenge` MUST insert the challenge, or replace the challenge of the same link in the same statement (D-616).
- A replacement MUST carry a new ID, so a finish that read the old challenge finds another one.
- Of two `CreateChallenge` calls for one link at once, neither MUST fail. The one that commits later wins.
- `CreateChallenge` MUST set `expires_at` to 5 minutes after `now()` (D-608).
- `FindChallenge` MUST return the challenge of the link, or `ErrChallengeInvalid` when it is missing or expired.
- `DeleteChallenges` MUST delete every challenge of every link of `kind`, live or expired. A challenge therefore works once (D-617).
- A finished setup therefore keeps no name and no address of another attempt.
- A challenge MUST lie in PostgreSQL, so another replica can finish the registration (D-608).

## 9. A superadmin starts with one passkey

- `CreateSuperadmin` MUST insert the account of the kind `superadmin` and its passkey in the transaction of the caller.
- `CreateSuperadmin` MUST NOT verify the address. A superadmin proves nothing about it (D-607).
- `SuperadminExists` MUST answer whether any account of the kind `superadmin` exists.
- A superadmin MUST NOT get a password, recovery codes, or a membership (D-393, D-438, D-599).

## 10. Conformance is tested through the setup and the ownership test

Each test guards an outcome that a person or an operator notices (TC-39).
The flow tests live in the setup spec §10. They cover every function of this spec.

| Outcome | Test |
| --- | --- |
| a copy of the database opens no setup | create a link, read its `token_hash`, call `BeginSetup` with that value as token, expect `SETUP_LINK_INVALID` |
| `setup` changes no table of `account` behind its back | the ownership test of the database spec runs every query of `account` as `core_account` |

## 11. The schema of account changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a kind of account or link | yes | `ALTER TYPE … ADD VALUE` in a migration of `account`. Use it from the next release on. |
| Link a link to an account | yes | Add a nullable `account_id` with a foreign key to `account.account (id)`. |
| Export a column to another capability | yes | Add `exports.sql` and its line in CODEOWNERS. |
| Change the lifetime of a kind of link | yes | Change the code. Live links keep their `expires_at`. |
| Change the format of a token | no | Accept both formats in `FindLink` for one release, then create only the new one. |

## 12. Version 0.1.3 does not cover these cases

- Members, memberships, sessions, passwords, TOTP, and recovery codes. P3 and P4 add them.
- Invites, resets, and passkey logins. P3 and later slices add them.
- A challenge without a link, such as a second passkey of a logged-in person. `link_id` stays `NOT NULL` until then.
- The removal of expired links and expired challenges. No schedule exists in P2.
- The deletion of an account.
- The Go type of an ID. The plan picks it, together with the sqlc setup.
