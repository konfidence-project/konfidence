# Account specification

**Version:** 0.3.0 · **Status:** draft · **Decisions:** D-287, D-296, D-302, D-306, D-393, D-438, D-472, D-475. Also D-486, D-601, D-603, D-605, D-607, D-608, D-616, D-617, D-632, D-642 to D-648, D-667. Also D-673 to D-680, D-684
**Implementation plan:** `docs/plans/05-member-login.md`

The capability `account` owns the accounts of an installation, their memberships, login data, links, and sessions.
It also owns the rows of unfinished registrations and logins, and the count of failed logins.
Engineers and AI agents read this spec before they change one of these tables or call one of its functions.
The package `konfidence.cloud/controlplane/core/internal/account` implements it.
Version 0.3.0 holds superadmins and members.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/account`.
"A caller" means another package of the core: `setup`, `superadmin`, `member`, `login`, `organisation`, and the commands `konfidence superadmin`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Account | One person in an installation, with a kind (D-472). |
| Superadmin | An account of the kind `superadmin`. It manages organisations and never holds a membership (D-393, D-438). |
| Member | An account of the kind `member`. It belongs to organisations through memberships (D-472). |
| Login data | The password, the passkeys, the authenticator, and the recovery codes of a member. |
| Passkey | A WebAuthn credential of one account, stored as its public key (D-475). |
| User handle | The 32 random bytes that name an account to its passkeys. A passkey login returns them. |
| Link | A row that a single-use URL opens, such as a setup link (D-603). |
| Token | The secret part of a link URL: 32 random bytes, base64url without padding, 43 characters. |
| Token hash | The SHA-256 hash of the 32 bytes of a token. Only the hash lies in the database. |
| Live link | A link that has not ended and has not expired. |
| Passkey challenge | The row that holds one ceremony of the issuer between `BeginSetup` and `FinishSetup` (D-608). |
| Ceremony | The opaque state of one registration or login that the issuer returns (issuer spec §5.1, §5.2). |
| Login challenge | The row that holds the ceremony of one login, before anybody knows the account (D-644). |
| Password setup | The row of an unfinished password with its authenticator (D-676). |
| Password login | The row of a login whose password was correct and whose second factor is open. |
| Address hash | The keyed hash of a login address. The keyring computes it with the purpose `LOGIN_ADDRESS` (D-675). |
| Attempt | One check of a password, a one-time code, or a recovery code for an address hash. |
| Session | The row behind a session cookie (issuer spec §7). |
| Session value | The secret of the cookie: 32 random bytes, base64url without padding. Only its SHA-256 hash lies in the database. |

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

- `account` MUST own the schema `account` with the tables `account`, `passkey`, `link`, `passkey_challenge`, `login_challenge`, and `session` (D-601).
- It MUST also own `membership`, `password`, `authenticator`, `recovery_code`, `password_setup`, `password_login`, and `login_attempt` (D-678).
- `account` MUST NOT open a transaction. Its write functions take the `db.Tx` of their caller (D-289, D-297).
- `account` MUST NOT call another component. The caller calls the issuer outside every transaction (D-300).
- `exports.sql` MUST grant the columns `id`, `kind`, `organisation_id`, `email`, `expires_at`, and `ended_at` of `account.link`.
  The capability `organisation` reads them for its list.
- `exports.sql` MUST grant the columns `id` and `email` of `account.account`, and `account_id` and `organisation_id` of `account.membership`.
- No other column MUST appear there, above all no `token_hash`.

## 4. Thirteen tables hold accounts, login data, links, and sessions

Every table has `id uuid PRIMARY KEY DEFAULT uuidv7()`, `created_at`, and `updated_at`, both `timestamptz NOT NULL DEFAULT now()` (D-302).
Tables whose rows change also have `version bigint NOT NULL DEFAULT 1`.

```sql
CREATE TYPE account.account_kind AS ENUM ('superadmin', 'member');
CREATE TYPE account.link_kind AS ENUM ('setup', 'superadmin', 'reset', 'invite', 'member_reset');
```

`account.account`, with `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `kind` | `account.account_kind` | `NOT NULL` |
| `name` | `text` | `NOT NULL`, 1 to 100 characters |
| `email` | `text` | `NOT NULL`, 3 to 254 characters |
| `user_handle` | `bytea` | `NOT NULL`, `UNIQUE`, exactly 32 bytes |

- A unique index on `lower(email)` `WHERE kind = 'superadmin'` MUST keep an address unique among superadmins (D-607).
- A unique index on `lower(email)` `WHERE kind = 'member'` MUST keep an address unique among members.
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
| `account_id` | `uuid` | the account of a `reset` or a `member_reset`, null for every other kind, references `account.account (id)` `ON DELETE RESTRICT` |
| `organisation_id` | `uuid` | the organisation of an `invite`, null for every other kind, references `organisation.organisation (id)` `ON DELETE RESTRICT` |
| `email` | `text` | the address of an `invite`, 3 to 254 characters, null for every other kind |

- A check MUST require `ended_at` wherever `used_at` is set.
- A check MUST tie `account_id`, `organisation_id`, and `email` to the kinds of the table.

`account.passkey_challenge`, without `version`, because a challenge never changes:

| Column | Type | Constraint |
| --- | --- | --- |
| `link_id` | `uuid` | `NOT NULL`, `UNIQUE`, references `account.link (id)` `ON DELETE RESTRICT` |
| `user_handle` | `bytea` | `NOT NULL`, exactly 32 bytes |
| `ceremony` | `bytea` | `NOT NULL` |
| `name` | `text` | `NOT NULL`, the name for the account to create |
| `email` | `text` | `NOT NULL`, the address for the account to create |
| `expires_at` | `timestamptz` | `NOT NULL` |

`account.login_challenge`, without `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `ceremony` | `bytea` | `NOT NULL` |
| `expires_at` | `timestamptz` | `NOT NULL`, with an index |

`account.session`, without `version`, because a session never changes:

| Column | Type | Constraint |
| --- | --- | --- |
| `account_id` | `uuid` | `NOT NULL`, references `account.account (id)` `ON DELETE RESTRICT`, with an index |
| `value_hash` | `bytea` | `NOT NULL`, `UNIQUE`, exactly 32 bytes |
| `expires_at` | `timestamptz` | `NOT NULL`, with an index |

Members add seven tables. Only those whose rows change have `version`:

| Table | Columns beside the common ones |
| --- | --- |
| `membership` | `account_id`, `organisation_id`, unique together |
| `password`, with `version` | `account_id` unique, `password_hash text` |
| `authenticator`, with `version` | `account_id` unique, `secret bytea`, `key_id text`, `last_step bigint` |
| `recovery_code` | `account_id`, `code_hash bytea`, `key_id text`. `account_id` and `code_hash` are unique together |
| `password_setup` | `link_id` unique, `account_id`, `name`, `password_hash`, `secret`, `key_id`, `expires_at` |
| `password_login`, with `version` | `account_id`, `address_hash`, `new_secret` and `new_key_id` (both null or both set), `expires_at` |
| `login_attempt`, with `version` | `address_hash` unique, `attempts integer`, `last_attempt_id uuid`, `wait_until`, `expires_at` |

- Every column of these tables MUST be `NOT NULL`, except `new_secret` and `new_key_id`.
- `account_id`, `organisation_id`, and `link_id` MUST reference their tables with `ON DELETE RESTRICT`.
  `password_setup.account_id` MUST NOT reference `account`, because the account of an invite does not exist yet.
- `secret` and `new_secret` MUST hold only the ciphertext of the keyring (D-673).
- `password_hash` MUST hold only the stored form of issuer spec §5.3.
- `code_hash` and `address_hash` MUST hold only a MAC of the keyring, 32 bytes.
- The database MUST NOT hold the address of a failed login.
- A link MUST hold at most one challenge. The unique constraint on `link_id` enforces it, also against two calls at once (D-616).
- The database MUST NOT hold a token or a session value, only its hash.
- The database MUST NOT hold a private key of a passkey. The authenticator keeps it.

## 5. Version 0.3.0 knows two kinds of account and five kinds of link

| Kind | Exists in 0.3.0 | Arrived with |
| --- | --- | --- |
| account `superadmin` | yes | P2 |
| account `member` | yes | P4a (D-438, D-670) |
| link `setup` | yes | P2 (D-603) |
| link `superadmin` | yes | P3 (D-647) |
| link `invite` | yes | P3 creates it, and P4a accepts it (D-568, D-670) |
| link `reset` | yes | P3, for the passkey of a superadmin (D-605) |
| link `member_reset` | yes | P4a, for the login data of a member (D-679) |

- A new kind MUST arrive as `ALTER TYPE … ADD VALUE` in a migration of the schema `account`.
- The migration that adds a value MUST NOT use it. PostgreSQL refuses a new value inside its own transaction.
- A `setup` and a `superadmin` link name nobody.
- A reset MUST keep the existing account, so the account and its history stay (D-605).

## 6. account exports functions for links, accounts, and logins

```go
package account

type LinkKind string

const (
	LinkSetup      LinkKind = "setup"
	LinkSuperadmin LinkKind = "superadmin"
	LinkReset      LinkKind = "reset"
	LinkInvite     LinkKind = "invite"
	LinkMemberReset LinkKind = "member_reset"
)

type Kind string

const (
	KindSuperadmin Kind = "superadmin"
	KindMember     Kind = "member"
)

// Token is the secret of a link URL. It never reaches the database.
type Token string

type Link struct {
	ID        uuid.UUID
	Kind      LinkKind
	AccountID uuid.UUID // zero unless Kind is LinkReset or LinkMemberReset
	OrganisationID uuid.UUID // zero unless Kind is LinkInvite
	Email     string    // empty unless Kind is LinkInvite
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

type Account struct {
	ID         uuid.UUID
	Kind       Kind
	Name       string
	Email      string
	UserHandle []byte
	CreatedAt  time.Time
}

type Session struct {
	ID        uuid.UUID
	Account   Account
	ExpiresAt time.Time
}

// SessionValue is the secret of a session cookie. It never reaches the database.
type SessionValue string

// LoginData is what FinishPasskey or FinishPassword stores. Exactly one of both fields is set.
type LoginData struct {
	Passkey  *Passkey
	Password *PasswordData
}

type PasswordData struct {
	PasswordHash  string
	Secret        Secret
	LastStep      int64
	RecoveryCodes []RecoveryCodeHash // 10
}

// Secret is an encrypted authenticator secret.
type Secret struct {
	Ciphertext []byte
	KeyID      string
}

type RecoveryCodeHash struct {
	Hash  []byte
	KeyID string
}

type PasswordSetup struct {
	ID           uuid.UUID
	LinkID       uuid.UUID
	AccountID    uuid.UUID // the future account of an invite
	Name         string
	PasswordHash string
	Secret       Secret
}

type PasswordLogin struct {
	ID          uuid.UUID
	Account     Account
	AddressHash []byte
	Secret      Secret
	NewSecret   *Secret // set once a recovery code passed
}

type Attempt struct {
	ID   uuid.UUID
	Wait time.Duration // above zero: the address waits, and nothing was counted
}

var (
	ErrEmailTaken       = errors.New("account: address belongs to an account of this kind")
	ErrAccountNotFound  = errors.New("account: no such account")
	ErrPasswordLoginInvalid = errors.New("account: no live password login in this state")
	ErrSetupInvalid     = errors.New("account: no live password setup")
	ErrCodeUsed         = errors.New("account: code is unknown or used")
	ErrPasskeyNotFound  = errors.New("account: no such passkey")
	ErrSessionInvalid   = errors.New("account: session is unknown or expired")
	ErrLinkInvalid      = errors.New("account: link is unknown, ended, or expired")
	ErrChallengeInvalid = errors.New("account: no live passkey challenge")
)

func NewUserHandle() ([]byte, error)

func CreateLink(ctx context.Context, tx db.Tx, kind LinkKind) (Token, Link, error)
func FindLink(ctx context.Context, r db.Reader, kind LinkKind, token Token) (Link, error)
func EndLinks(ctx context.Context, tx db.Tx, kind LinkKind, used uuid.UUID) error
func UseLink(ctx context.Context, tx db.Tx, id uuid.UUID) error
func FindLinkKind(ctx context.Context, r db.Reader, token Token) (LinkKind, error)
func CreateResetLink(ctx context.Context, tx db.Tx, accountID uuid.UUID) (Token, Link, error)
func CreateInvite(ctx context.Context, tx db.Tx, organisationID uuid.UUID, email string) (Token, Link, error)
func CreateMemberResetLink(ctx context.Context, tx db.Tx, accountID uuid.UUID) (Token, Link, error)

func CreateChallenge(ctx context.Context, tx db.Tx, c Challenge) (Challenge, error)
func FindChallenge(ctx context.Context, r db.Reader, linkID uuid.UUID) (Challenge, error)
func DeleteChallenges(ctx context.Context, tx db.Tx, kind LinkKind) error
func DeleteChallenge(ctx context.Context, tx db.Tx, linkID uuid.UUID) error
func CreateLoginChallenge(ctx context.Context, tx db.Tx, ceremony []byte) (uuid.UUID, error)
func TakeLoginChallenge(ctx context.Context, tx db.Tx, id uuid.UUID) ([]byte, error)

func LockSetup(ctx context.Context, tx db.Tx) error
func SuperadminExists(ctx context.Context, r db.Reader) (bool, error)
func CreateSuperadmin(ctx context.Context, tx db.Tx, s NewSuperadmin) (uuid.UUID, error)
func EmailTaken(ctx context.Context, r db.Reader, email string) (bool, error)
func FindSuperadmin(ctx context.Context, r db.Reader, id uuid.UUID) (Account, error)
func FindSuperadminByEmail(ctx context.Context, r db.Reader, email string) (Account, error)
func ListSuperadmins(ctx context.Context, r db.Reader, after uuid.UUID, limit int) (page []Account, total int, err error)

func FindMember(ctx context.Context, r db.Reader, id uuid.UUID) (Account, error)
func FindMemberByEmail(ctx context.Context, r db.Reader, email string) (Account, error)
func LockMember(ctx context.Context, tx db.Tx, id uuid.UUID) error
func CreateMember(ctx context.Context, tx db.Tx, a Account, d LoginData) error
func ReplaceLoginData(ctx context.Context, tx db.Tx, accountID uuid.UUID, d LoginData) error
func CreateMembership(ctx context.Context, tx db.Tx, accountID, organisationID uuid.UUID) error

func CreatePasswordSetup(ctx context.Context, tx db.Tx, s PasswordSetup) error
func FindPasswordSetup(ctx context.Context, r db.Reader, linkID uuid.UUID) (PasswordSetup, error)
func DeletePasswordSetup(ctx context.Context, tx db.Tx, linkID uuid.UUID) error

func AddAttempt(ctx context.Context, tx db.Tx, addressHash []byte) (Attempt, error)
func TakeBackAttempt(ctx context.Context, tx db.Tx, addressHash []byte, attemptID uuid.UUID) error
func ResetAttempts(ctx context.Context, tx db.Tx, addressHash []byte) error

func FindPasswordHash(ctx context.Context, r db.Reader, email string) (accountID uuid.UUID, passwordHash string, err error)
func CreatePasswordLogin(ctx context.Context, tx db.Tx, accountID uuid.UUID, addressHash []byte) (uuid.UUID, error)
func FindPasswordLogin(ctx context.Context, r db.Reader, id uuid.UUID) (PasswordLogin, error)
func FinishCodeLogin(ctx context.Context, tx db.Tx, id uuid.UUID, step int64) (PasswordLogin, error)
func UseRecoveryCode(ctx context.Context, tx db.Tx, id uuid.UUID, code RecoveryCodeHash, next Secret) (PasswordLogin, error)
func FinishNewAuthenticator(ctx context.Context, tx db.Tx, id uuid.UUID, step int64, codes []RecoveryCodeHash) (PasswordLogin, error)

func AddPasskey(ctx context.Context, tx db.Tx, accountID uuid.UUID, p Passkey) error
func FindPasskey(ctx context.Context, r db.Reader, credentialID []byte) (Passkey, Account, error)
func UsePasskey(ctx context.Context, tx db.Tx, credentialID []byte, signCount uint32, backupState bool) error

func CreateSession(ctx context.Context, tx db.Tx, accountID uuid.UUID, replaced uuid.UUID) (SessionValue, Session, error)
func FindSession(ctx context.Context, r db.Reader, value SessionValue) (Session, error)
func FindSessionByID(ctx context.Context, r db.Reader, id uuid.UUID) (Session, error)
func EndSession(ctx context.Context, tx db.Tx, id uuid.UUID) error
```

- `NewUserHandle` MUST return 32 bytes from `crypto/rand`.
- `LockSetup` MUST take one transaction-level advisory lock of PostgreSQL, the same in every replica (D-642).
  PostgreSQL releases it once the transaction ends and its rows are visible to others.
- Every expiry MUST compare against `now()` of PostgreSQL, so every replica judges a link alike (D-603).

## 7. A link works once and lives 24 hours or 7 days

- `CreateLink` MUST draw 32 bytes from `crypto/rand`, store their SHA-256 hash, and return the token.
- A `setup`, a `superadmin`, a `reset`, and a `member_reset` link MUST expire after 24 hours (D-486, D-603, D-605).
- An `invite` MUST expire after 7 days (D-477, D-648).
- `FindLink` MUST return `ErrLinkInvalid` for a token of another kind, an unknown token, an ended link, and an expired link.
- `FindLink` MUST return `ErrLinkInvalid` for a token that is not 43 characters of base64url.
- `FindLink` MUST look a token up by its hash only, through the unique index.
- `EndLinks` MUST set `used_at` and `ended_at` on the link `used`, and `ended_at` on every other live link of `kind`.
- `EndLinks` MUST set `updated_at = now()` and `version = version + 1` on each row it changes (D-319).
- Several setup links MAY be live at once. The first finished setup ends all of them (D-603).
- Several `superadmin` links MAY be live at once. Each finishes one account.
- `UseLink` MUST set `used_at` and `ended_at` on a live link, and return `ErrLinkInvalid` when the link is no longer live.
  Of two calls with one link at once, exactly one succeeds.
- `UseLink` MUST NOT end another link, and the caller deletes the challenge of the link with `DeleteChallenge`.
- `FindLinkKind` MUST answer the kind of every known link, live or not, and `ErrLinkInvalid` for an unknown token.
- `CreateResetLink` MUST lock the row of the account, end its earlier reset links, and create the new one (D-648).
- `CreateMemberResetLink` MUST follow the same steps for the kind `member_reset`.
- `CreateInvite` MUST end the earlier invites of the same organisation and the same `lower(email)` (D-648).
- The caller of `CreateInvite` MUST hold the lock on the row of the organisation (organisation spec §6).

## 8. A passkey challenge lives 5 minutes and works once

- `CreateChallenge` MUST insert the challenge, or replace the challenge of the same link in the same statement (D-616).
- A replacement MUST carry a new ID, so a finish that read the old challenge finds another one.
- Of two `CreateChallenge` calls for one link at once, neither MUST fail. The one that commits later wins.
- `CreateChallenge` MUST set `expires_at` to 5 minutes after `now()` (D-608).
- `FindChallenge` MUST return the challenge of the link, or `ErrChallengeInvalid` when it is missing or expired.
- `DeleteChallenges` MUST delete every challenge of every link of `kind`, live or expired. A challenge therefore works once (D-617).
- A finished setup therefore keeps no name and no address of another attempt.
- A challenge MUST lie in PostgreSQL, so another replica can finish the registration (D-608).

## 8a. A login challenge belongs to nobody

- `CreateLoginChallenge` MUST store the ceremony for 5 minutes (D-644).
- `CreateLoginChallenge` MUST also delete up to 100 expired login challenges, and MUST skip rows that another call locks.
- `TakeLoginChallenge` MUST delete the challenge and return its ceremony, in one statement. A second call gets `ErrChallengeInvalid`.
- `TakeLoginChallenge` MUST return `ErrChallengeInvalid` for an expired challenge.

## 8b. A session lives 12 hours

- `CreateSession` MUST draw 32 bytes from `crypto/rand` and store only their SHA-256 hash.
- A session MUST expire 12 hours after `CreateSession` (D-391).
- `CreateSession` MUST delete the session `replaced`. The zero value replaces nothing (D-645).
- `CreateSession` MUST also delete up to 100 expired sessions, and MUST skip rows that another call locks.
- `FindSession` MUST look a session up by the hash of its value only, and return `ErrSessionInvalid` after its expiry.
- `EndSession` MUST delete the session, and MUST succeed when it no longer exists.

## 8c. A password setup lives 1 hour

- `CreatePasswordSetup` MUST insert the setup, or replace the setup of the same link in the same statement (D-676).
- A replacement MUST carry a new ID, so a finish that read the old setup finds another one.
- `CreatePasswordSetup` MUST set `expires_at` to 1 hour after `now()`.
- `CreatePasswordSetup` MUST also delete up to 100 expired setups, and MUST skip rows that another call locks.
- `FindPasswordSetup` MUST return `ErrSetupInvalid` when the setup is missing or expired.

## 8d. An attempt counts before its check

- `AddAttempt` MUST lock the row of the address hash, so parallel attempts count one after the other (D-675).
- Before `wait_until`, `AddAttempt` MUST return the remaining time, and count nothing.
- Otherwise it MUST add 1 to `attempts`, store a new `last_attempt_id`, and set `wait_until` and `expires_at`.
- The first 4 attempts MUST cause no wait. The fifth MUST cause 1 s, and each further one doubles it, up to 5 minutes (D-478).
- `expires_at` MUST be 24 hours after the attempt (D-631). An expired row MUST count as no row.
- `AddAttempt` MUST also delete up to 100 expired rows, and MUST skip rows that another call locks.
- `TakeBackAttempt` MUST subtract 1 from `attempts`. It MUST end the wait only when `attemptID` is still the last attempt.
- `ResetAttempts` MUST delete the row.

## 8e. A password login creates no session by itself

- `FindPasswordHash` MUST find only a member with a password. It compares with `lower(email)`.
- `CreatePasswordLogin` MUST store the row for 5 minutes.
- `CreatePasswordLogin` MUST also delete up to 100 expired rows, and MUST skip rows that another call locks.
- Each function with the ID of a password login MUST return `ErrPasswordLoginInvalid` for an unknown or expired row.
- `FinishCodeLogin` MUST accept a row without `new_secret` only, and `FinishNewAuthenticator` a row with `new_secret` only.
- `FinishCodeLogin` MUST set `last_step` only to a higher step, and return `ErrCodeUsed` otherwise. Of two calls with one code, one succeeds.
- `UseRecoveryCode` MUST delete the code and return `ErrCodeUsed` when no row matches.
- `UseRecoveryCode` MUST store `next` in the row and let the row live 1 hour from then on.
- `UseRecoveryCode` MUST accept a row without `new_secret` only.
- `FinishNewAuthenticator` MUST replace the authenticator, its last step, and every recovery code of the account (D-680).
- Both finish functions MUST delete the password login. The caller creates the session in the same transaction.

## 9. Accounts keep their rows, and a reset replaces login data

- `CreateMember` MUST insert the account of the kind `member` with its login data, under the ID of the caller.
- `CreateMember` MUST return `ErrEmailTaken` when the address belongs to another member, in any letter case.
- `CreateMembership` MUST succeed when the membership exists. It MUST refuse an account of the kind `superadmin` (D-438).
- `ReplaceLoginData` MUST delete the password, the passkeys, the authenticator, the recovery codes, and the password logins of the member.
  It MUST then delete the sessions, and store the new login data (D-679). In this order, a login in progress cannot outlive the reset.
- `ReplaceLoginData` MUST refuse an account of the kind `superadmin` (D-646).

- `CreateSuperadmin` MUST insert the account of the kind `superadmin` and its passkey in the transaction of the caller.
- `CreateSuperadmin` MUST NOT verify the address. A superadmin proves nothing about it (D-607).
- `CreateSuperadmin` MUST return `ErrEmailTaken` when the address belongs to another superadmin, in any letter case.
- `AddPasskey` MUST keep every earlier passkey and every session of the account (D-646).
- `UsePasskey` MUST store the sign count and the backup state that its caller passes.
- The sign count MUST NOT fall. For a count that does not grow, the issuer passes the stored one again (D-667).
- `FindSuperadminByEmail` and `FindMemberByEmail` MUST compare with `lower(email)` (D-689).
- `ListSuperadmins` MUST order by `id`, which grows with time, and start after the ID `after`.
- No function MUST delete an account or a passkey of a superadmin (D-646, D-651).
- No error of this package MUST carry a name, an address, or a token (D-652).
- `SuperadminExists` MUST answer whether any account of the kind `superadmin` exists.
- A superadmin MUST NOT get a password, recovery codes, or a membership (D-393, D-438, D-599).

## 10. Conformance is tested through the setup and the ownership test

Each test guards an outcome that a person or an operator notices (TC-39).
The flow tests live in the specs of `setup`, `superadmin`, `member`, `login`, and `organisation`. They cover every function of this spec.

| Outcome | Test |
| --- | --- |
| a copy of the database opens no setup | create a link, read its `token_hash`, call `BeginSetup` with that value as token, expect `SETUP_LINK_INVALID` |
| a copy of the database opens no session | log in, read the `value_hash`, send it as the cookie, expect `unauthenticated` |
| an export of the database reads no token hash | the ownership test runs the queries of `organisation` as `core_organisation` |
| `setup` changes no table of `account` behind its back | the ownership test of the database spec runs every query of `account` as `core_account` |

## 11. The schema of account changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a kind of account or link | yes | `ALTER TYPE … ADD VALUE` in a migration of `account`. Use it from the next release on. |
| Export a column to another capability | yes | Add `exports.sql` and its line in CODEOWNERS. |
| Change the lifetime of a kind of link | yes | Change the code. Live links keep their `expires_at`. |
| Change the format of a token | no | Accept both formats in `FindLink` for one release, then create only the new one. |

## 12. Version 0.3.0 does not cover these cases

- The proof that an address belongs to a person. Every address counts as unverified (D-674).
- The end of a membership.
- A registration challenge without a link, such as a second passkey of a logged-in person. `link_id` stays `NOT NULL` until then.
- The removal of expired links and expired registration challenges. No schedule exists yet.
- A session limit per organisation (D-391). Every session lives 12 hours.
- The deletion of an account.
- The Go type of an ID. The plan picks it, together with the sqlc setup.
