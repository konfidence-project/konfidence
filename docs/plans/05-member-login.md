# Plan 05: an invited administrator joins, and logs in with a password and a code

**Slice:** member-login · **Branch:** `feat/member-login` · **Status:** approved
**Specs:** the sixteen of the table below. **Decisions:** D-670 to D-688

Status values: draft, approved, built, merged.

## The slice ends when the exit check passes

- Outcome: the first administrator opens the invite link and gives a name.
  They choose a passkey, or a password with an authenticator app. They land on the empty Projects page, log out, and log in again.
- Test case T-O1 proves that the superadmin then sees them as active.
- Exit check: test case T-X1, run by `task web:e2e` after the environment of "The tools of this checkout".
- `task lint test` does not run T-X1. The CI job `e2e` runs it on every pull request (D-612).

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `controlplane/core/internal/member/SPEC.md` | 0.1.0 | all |
| `controlplane/core/internal/binding/SPEC.md` | 0.1.0 | all |
| `controlplane/core/internal/account/SPEC.md` | 0.3.0 | §3 to §10 |
| `controlplane/core/internal/login/SPEC.md` | 0.2.0 | §4 to §7 |
| `controlplane/core/internal/organisation/SPEC.md` | 0.2.0 | §3, §6, §7 |
| `controlplane/core/internal/superadmin/SPEC.md` | 0.2.0 | §4, §8 |
| `controlplane/core/internal/setup/SPEC.md` | 0.3.1 | §10 |
| `controlplane/core/internal/access/SPEC.md` | 0.5.0 | §4, §4.1, §14, §16 |
| `controlplane/core/SPEC.md` | 0.5.0 | §7, §9 |
| `controlplane/issuer/SPEC.md` | 0.4.0 | §4, §5 to §5.4, §7, §8, §14 to §16 |
| `controlplane/keyring/SPEC.md` | 0.2.0 | §4 to §8 |
| `internal/runtime/SPEC.md` | 0.11.0 | §7, §10, §16 |
| `docs/specs/internal-api/SPEC.md` | 0.5.0 | §5, §7, §7a.1, §7b |
| `docs/specs/public-api/SPEC.md` | 0.6.0 | §4, §5, §7, §9, §10 |
| `controlplane/core/internal/db/SPEC.md` | 0.4.1 | §7 to §12 |
| `platforms/web/SPEC.md` | 0.6.0 | §4 to §7.1, §9, §9a, §9c, §9d, §11 |

## The slice leaves these cases out

- Projects, permissions, invites from an administrator, and every role but Administrator. P4b covers them (D-670).
- Single sign-on, `Discover`, domains, and the proof of an address (D-674, D-685).
- E-mail delivery, and the proof of the caller on the internal port. P5 covers them (D-671).
- `kden` login, sudo mode, and the settings page "Second factor".
- A blocklist of passwords (D-683), and draft S5 with it.
- The new hash of a password after a change of parameters, and the rotation of the new keys (issuer §18).
- Web §11 rows on single sign-on and `kden login`.
- Issuer §16 rows on single sign-on, tokens, sudo mode, and an administrator who ends sessions.
- Access §16 rows on permissions, roles, and bindings. P4b covers them.

## The operator accepted these gaps

- A superadmin can take over the account of an administrator through a reset link. The log names both IDs (D-672).
- A process on the same host can claim to be the issuer. It can then read password hashes and decrypt authenticator secrets (D-671).
- A live invite reveals whether its address has an account (D-677).
- A person who closes the page before they save the recovery codes has lost them (D-676).

## The key file now guards every password

An installation that loses its key file loses every password, authenticator, and recovery code.
Passkeys need no key, so superadmins still log in.
The first start of this version adds three keys to the file and logs a warning for each. The operator then needs a new backup.
The version before refuses the changed file, so a downgrade needs the old backup (keyring §9).

## These test cases prove the slice

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| T-X1 | the P3 flow goes on: open the invite, choose a password, add the authenticator, save the codes, see the Projects page, log out, and log in with password and code | web §11 | G-e2e |
| T-R1 | an installation without certificates never opens its internal port to the network | runtime §10, §16 | G-process |
| T-Y1 | an installation of the version before keeps its keys and gets the new ones | keyring §8 | G-process |
| T-Y2 | a secret of one account is useless for another | keyring §8 | G-process |
| T-Y3 | a secret survives a restart | keyring §8 | G-process |
| T-Y4 | the log holds no key and no plaintext | keyring §8 | G-process |
| T-L1 | a member logs in with a passkey and is known | login §7 | G-login |
| T-L2 | a password alone opens no session | login §7 | G-login |
| T-L3 | a one-time code works once | login §7 | G-login |
| T-L4 | a recovery code works once | login §7 | G-login |
| T-L5 | a recovery code alone opens no session | login §7 | G-login |
| T-L6 | a person with a new authenticator has 10 new recovery codes | login §7 | G-login |
| T-L7 | an unfinished change of the authenticator keeps the old one | login §7 | G-login |
| T-L8 | an unknown address waits like a known one | login §7 | G-login |
| T-L15 | another letter case gives no further attempts | login §7 | G-login |
| T-L9 | guesses at the same time count one by one | login §7 | G-login |
| T-L10 | a correct password does not clear the count of others | login §7 | G-login |
| T-L11 | a complete login clears the count | login §7 | G-login |
| T-L12 | a superadmin has no password login | login §7 | G-login |
| T-L13 | a copy of the database names no failed address | login §7 | G-login |
| T-L14 | the log names no person | login §7 | G-login |
| T-M1 | an invited person joins with a password | member §8 | G-invite |
| T-M2 | an invited person joins with a passkey | member §8 | G-invite |
| T-M3 | a password without the authenticator creates nothing | member §8 | G-invite |
| T-M4 | a person who mistypes the code tries again | member §8 | G-invite |
| T-M5 | an invite works once | member §8 | G-invite |
| T-M6 | an expired or replaced invite opens nothing | member §8 | G-invite |
| T-M8 | a person with an account joins a second organisation | member §8 | G-invite |
| T-M9 | an invite changes no existing account | member §8 | G-invite |
| T-M10 | nobody joins with the invite of another person | member §8 | G-invite |
| T-M11 | nobody sees an organisation they do not belong to | member §8 | G-invite |
| T-M16 | a copy of the database holds no login secret | member §8 | G-invite |
| T-M7 | a reset link of a superadmin opens no member flow | member §8 | G-reset |
| T-M12 | a reset ends every earlier login | member §8 | G-reset |
| T-M13 | an unfinished reset changes nothing | member §8 | G-reset |
| T-M14 | a superadmin resets only administrators of that organisation | member §8 | G-reset |
| T-M15 | nobody but a superadmin creates a reset link | member §8 | G-reset |
| T-M17 | the log of both flows names no person and no secret | member §8 | G-reset |
| T-S1 | a member with a reset link reaches the right page | superadmin §8 | G-reset |
| T-O1 | an administrator who accepted shows as active | organisation §7, access §16 | G-org |
| T-O2 | nobody but a superadmin reads the organisations, so a member gets `permission_denied` | organisation §7, access §16 | G-org |
| T-I1 | a password login without the one-time code: no cookie, and no session exists | issuer §16 | G-issuer |
| T-I2 | a correct password and code: a session exists, and the cookie carries no readable data | issuer §16 | G-issuer |
| T-I3 | a login with a recovery code, without the new authenticator: no cookie, and no session exists | issuer §16 | G-issuer |
| T-I4 | a code that already logged somebody in fails with `LOGIN_FAILED`. The core refuses its step, and T-L3 proves that rule | issuer §16 | G-issuer |
| T-I5 | a code of the step before or after works | issuer §16 | G-issuer |
| T-I6 | a password typed in another Unicode form works | issuer §16 | G-issuer |
| T-I7 | a new password of 14 characters is refused, and 15 characters pass | issuer §16 | G-issuer |
| T-I8 | more logins at once than the limit allows, for longer than 2 s: the surplus one gets `LOGIN_BUSY`, and no attempt counts | issuer §16 | G-issuer |
| T-I9 | a known and an unknown address with a wrong password get the same answer after the same hashing work | issuer §16 | G-issuer |
| T-I10 | six wrong passwords in a row: the sixth attempt gets `LOGIN_DELAYED` with the remaining time and without hashing. The account works again after the wait | issuer §16 | G-issuer |
| T-I11 | a log of every kind of failed login names the cause, and no address, password, or code | issuer §16 | G-issuer |
| T-W1 | an invited person chooses a password, adds the authenticator, and saves the codes | web §9c, §11 | G-web-invite |
| T-W2 | an invited person creates a passkey | web §9c, §11 | G-web-invite |
| T-W3 | a person mistypes the code of the new authenticator | web §9c, §11 | G-web-invite |
| T-W4 | a person opens an invite, and the address bar shows no token | web §9c, §11 | G-web-invite |
| T-W5 | a person with an account opens an invite | web §9c, §11 | G-web-invite |
| T-W6 | a logged-in superadmin opens an invite | web §9c, §11 | G-web-invite |
| T-W7 | a person opens a dead invite | web §9c, §11 | G-web-invite |
| T-W8 | a short password | web §9c, §11 | G-web-invite |
| T-W9 | a member finishes a reset | web §9c, §11 | G-web-invite |
| T-W10 | a member logs in with password and code | web §7.1, §11 | G-web-login |
| T-W11 | a member logs in with a recovery code | web §7.1, §11 | G-web-login |
| T-W12 | a person waits after failed attempts | web §7.1, §11 | G-web-login |
| T-W13 | a login that took too long | web §7.1, §11 | G-web-login |
| T-W14 | a person picks a passkey from the autofill | web §7.1, §11 | G-web-login |
| T-W15 | the login page stays open for longer than 5 minutes | web §7.1, §11 | G-web-login |
| T-W16 | wrong password or wrong second factor | web §7.1, §11 | G-web-login |
| T-W21 | the e-mail of any address shows the password field | web §7.1, §11 | G-web-login |
| T-W17 | a member of two organisations opens `/` | web §6, §9, §9d, §11 | G-web-member |
| T-W18 | a member opens an unknown page or `/admin/organisations` | web §6, §9, §9d, §11 | G-web-member |
| T-W19 | a superadmin opens `/<slug>` | web §6, §9, §9d, §11 | G-web-member |
| T-W20 | a superadmin resets an active administrator | web §6, §9, §9d, §11 | G-web-member |

| Group | What changes in a test that exists |
| --- | --- |
| G-e2e | The first flow goes on after the invite link. No earlier step changes. |
| G-login | The helpers gain members. The test issuer gains `CredentialService`, and the test keyring the new purposes. No expectation changes. |
| G-reset | `superadmin_test.go` gains T-S1. No expectation changes. |
| G-org | `organisation_test.go` gains T-O1 and T-O2. No expectation changes. |
| G-web-login | The file gains the password cases. The return path and the passkey tests stay. |
| G-web-member | `App.test.tsx` loses the test "shows no error to the first administrator who opens an invite". It guards the empty page of D-649, which web §9c replaces. T-W7 takes its place. Both files gain cases, and no other expectation changes. |
| G-issuer | The fake core of `login_test.go` serves the new calls of `IssuerService` and `KeyringService`. No expectation changes. |
| G-web-invite | `reset.test.tsx` gains T-W9. No expectation changes. |
| G-process | `runtime_test.go` and `keyring_test.go` gain cases. No expectation changes. |

| Group | Files |
| --- | --- |
| G-e2e | `platforms/web/e2e/setup.test.ts` |
| G-process | `internal/runtime/runtime_test.go`, `controlplane/keyring/keyring_test.go` |
| G-login | `controlplane/core/helpers_test.go`, `controlplane/core/issuer_test.go`, `controlplane/core/keyring_fake_test.go`, `controlplane/core/login_test.go`, `controlplane/core/passwordlogin_test.go` |
| G-invite | `controlplane/core/invite_test.go` |
| G-reset | `controlplane/core/memberreset_test.go`, `controlplane/core/superadmin_test.go` |
| G-org | `controlplane/core/organisation_test.go` |
| G-issuer | `controlplane/issuer/login_test.go`, `controlplane/issuer/passwordlogin_test.go`, `controlplane/issuer/credential_test.go` |
| G-web-invite | `platforms/web/src/features/invite/invite.test.tsx`, `platforms/web/src/features/setup/reset.test.tsx` |
| G-web-login | `platforms/web/src/features/login/login.test.tsx` |
| G-web-member | `platforms/web/src/App.test.tsx`, `platforms/web/src/features/organisations/organisations.test.tsx` |

## The tasks run in waves of their dependencies

| ID | Files | Depends on | What it builds |
| --- | --- | --- | --- |
| K-1 | `proto/konfidence/member/`, `proto/konfidence/auth/v1alpha1/auth_service.proto`, `proto/konfidence/organisation/v1alpha1/organisation_service.proto`, `proto/konfidence/superadmin/v1alpha1/superadmin_service.proto`, `proto/konfidence/internal/`, `api/konfidence/`, `platforms/kden-api/src/`, `controlplane/core/internal/apidoc/openapi.json`, `controlplane/core/sqlc.yaml`, `controlplane/core/migrations/`, `controlplane/core/internal/account/queries.sql`, `controlplane/core/internal/account/queries.sql.go`, `controlplane/core/internal/account/queries_db.go`, `controlplane/core/internal/account/queries_models.go`, `controlplane/core/internal/account/exports.sql`, `controlplane/core/internal/organisation/queries.sql`, `controlplane/core/internal/organisation/queries.sql.go`, `controlplane/core/internal/organisation/queries_db.go`, `controlplane/core/internal/organisation/queries_models.go`, `controlplane/core/internal/organisation/exports.sql`, `controlplane/core/internal/binding/queries.sql`, `controlplane/core/internal/binding/queries.sql.go`, `controlplane/core/internal/binding/queries_db.go`, `controlplane/core/internal/binding/queries_models.go`, `controlplane/core/internal/binding/exports.sql` | none | Every protobuf message and method of member §4, issuer §5.2, organisation §6, superadmin §4, internal API §7, §7a.1, §7b, and keyring §6. The three migrations of "The database" in the plan. One query per statement that account §6 to §9, organisation §3 and §6, and binding §4 need. Exports as account §3, organisation §3, and binding §3. Run task generate. Hand-written Go of other packages does not compile until its own task runs, so check only the schema, the migrations, and the generated packages. |
| K-2 | `internal/runtime/config.go` | none | §10: with identity: disabled, the internal port listens on loopback only. The start fails for any other address, and the error names core.listen.internal.address and identity. §7: the default is 127.0.0.1:8445. |
| K-3 | `controlplane/core/internal/account/account.go`, `controlplane/core/internal/account/link.go`, `controlplane/core/internal/account/challenge.go`, `controlplane/core/internal/account/session.go`, `controlplane/core/internal/account/member.go`, `controlplane/core/internal/account/passwordsetup.go`, `controlplane/core/internal/account/attempt.go`, `controlplane/core/internal/account/passwordlogin.go` | K-1 | §6 to §9, with the exact signatures of §6. Superadmin becomes Account with its Kind. FindPasskey and the session functions return members too. |
| K-4 | `controlplane/core/internal/access/authenticate.go`, `controlplane/core/internal/access/internal.go` | K-1 | §4.1: the caller kind Member. §14: the row of the issuer with the new methods of IssuerService, Encrypt, and Decrypt. |
| K-5 | `controlplane/core/internal/login/sessions.go`, `controlplane/core/internal/login/forward.go`, `controlplane/core/internal/login/issuerservice.go`, `controlplane/core/internal/login/registration.go`, `controlplane/core/internal/login/passwordlogin.go` | K-3, K-4 | §4 to §6 and internal API §7b. passwordlogin.go holds the new methods of IssuerService. NewIssuerService gets the client of the keyring. The label of a passkey depends on account.Kind. |
| K-6 | `controlplane/core/internal/binding/binding.go` | K-1 | §4: CreateAdministrator and IsAdministrator. |
| K-7 | `controlplane/core/internal/organisation/service.go`, `controlplane/core/internal/organisation/exists.go`, `controlplane/core/internal/organisation/organisation.go` | K-3, K-4, K-6 | §3: Find, ListOfMember, Lock, and ErrNotFound in organisation.go. §6: the state ACTIVE with the account ID, and ADMINISTRATOR_ACTIVE. |
| K-8 | `controlplane/core/internal/setup/service.go`, `controlplane/core/internal/superadmin/service.go`, `controlplane/core/internal/superadmin/link.go` | K-5 | Use account.Account, and pass the kind to BeginRegistration. Superadmin §4: CheckLink answers LINK_KIND_MEMBER_RESET for a live member reset link, without an address. |
| K-9 | `controlplane/core/internal/member/service.go`, `controlplane/core/internal/member/invite.go`, `controlplane/core/internal/member/reset.go`, `controlplane/core/internal/member/passkey.go`, `controlplane/core/internal/member/password.go` | K-5, K-6, K-7 | The whole spec. LOGIN_BUSY reaches the client with its code and reason. A refused password answers INVALID_REQUEST with the field password. A wrong code, which is invalid_argument from ConfirmAuthenticator, answers AUTHENTICATOR_CODE_INVALID. Every other failure of the issuer ends as internal. |
| K-10 | `controlplane/core/internal/keyring/keyring.go` | K-7 | §7: forward Encrypt and Decrypt. Hmac passes only PEPPER and RECOVERY_CODE. |
| K-11 | `controlplane/core/core.go` | K-8, K-9, K-10 | §9: register MemberService with the chain, use the CredentialService of the issuer, and give the keyring client to the login. The start check of access rules covers MemberService. |
| K-12 | `controlplane/keyring/keyring.go`, `controlplane/keyring/internal/` | K-1 | §4 to §6: the three new purposes, the start that adds missing keys with a WARN line, and Encrypt and Decrypt with AES-256-GCM. |
| K-13 | `controlplane/issuer/internal/password/`, `controlplane/issuer/internal/authenticator/`, `controlplane/issuer/internal/credential/`, `controlplane/issuer/go.mod`, `controlplane/issuer/go.sum` | K-1 | §5.3 and internal API §7a.1, with the Go API of "Contracts" in the plan. password: NFC, the length, Argon2id, the pepper through the keyring, the limit with its wait of 2 s, and the dummy hash. authenticator: secret, key, URI, the RFC 6238 check that returns the step, and recovery codes. credential: CredentialService on both. |
| K-14 | `controlplane/issuer/issuer.go`, `controlplane/issuer/internal/auth/` | K-13 | §4, §5, §5.2, and §5.4: the four new methods of AuthService, the account kind of the session, and the failure table with its log lines. §5.3: the key passwordHashing.maxParallel with its default and its check. Register CredentialService. |
| K-15 | `cmd/konfidence/go.mod`, `cmd/konfidence/go.sum` | K-11, K-12, K-14 | Only what the new dependencies of the issuer need. Change nothing when the build passes. |
| K-16 | `platforms/web/src/ui/Page.tsx`, `platforms/web/src/ui/EmptyState.tsx`, `platforms/web/src/ui/CodeField.tsx`, `platforms/web/src/ui/PasswordField.tsx`, `platforms/web/src/ui/TextField.tsx`, `platforms/web/src/ui/passkey.ts`, `platforms/web/src/ui/linkToken.ts`, `platforms/web/src/ui/apiError.ts`, `platforms/web/src/ui/AuthenticatorStep.tsx`, `platforms/web/src/ui/RecoveryCodes.tsx`, `platforms/web/src/ui/QrCode.tsx`, `platforms/web/src/ui/MissingPage.tsx`, `platforms/web/package.json`, `pnpm-lock.yaml` | none | §4, §5, §5b, §6, §7.1, and §9c: the parts that several features share, without an API call or a route. uqr 0.1.3 draws the QR code as SVG. linkToken.ts and apiError.ts hold useLinkToken, reasonOf, isNotFound, and invalidFields of features/setup/superadmin.tsx, and the caller passes the path. passkey.ts gets the conditional request with an AbortSignal. |
| K-17 | `platforms/web/src/features/setup/setup.tsx`, `platforms/web/src/features/setup/superadmin.tsx`, `platforms/web/src/features/setup/reset.tsx` | K-1, K-16 | §9a: use the shared helpers of ui/. ResetPage takes the prop memberReset(token, isCurrent) for LINK_KIND_MEMBER_RESET, because a feature never imports another one. Only superadmin flows end on /admin/organisations. Member flows follow §9c. |
| K-18 | `platforms/web/src/features/login/login.tsx`, `platforms/web/src/features/login/password.tsx`, `platforms/web/src/features/login/autofill.ts`, `platforms/web/src/features/start/start.tsx` | K-1, K-16 | §7, §7.1, and §9d for the path /. Without a return path, a superadmin lands on /admin/organisations, and a member on /. |
| K-19 | `platforms/web/src/features/session/session.tsx`, `platforms/web/src/features/projects/projects.tsx`, `platforms/web/src/features/settings/settings.tsx` | K-1, K-16 | §5b, §6 with the table of the missing page, and §9d. AdminGuard and OrganisationGuard share the logic of the session. OrganisationGuard finds the slug in ListMyOrganisations. |
| K-20 | `platforms/web/src/features/invite/invite.tsx`, `platforms/web/src/features/invite/passwordSteps.tsx`, `platforms/web/src/features/invite/memberReset.tsx`, `platforms/web/src/features/invite/pendingInvite.ts` | K-1, K-16 | §9c. pendingInvite.ts keeps the token in memory while the person logs in, as features/organisations/newLink.ts does. |
| K-21 | `platforms/web/src/features/organisations/organisation.tsx`, `platforms/web/src/features/organisations/organisations.tsx` | K-1, K-16 | §9: the state Active without New link, and New reset link on the page of the organisation with the link card. |
| K-22 | `platforms/web/src/App.tsx`, `platforms/web/src/routes/`, `platforms/web/src/routeTree.gen.ts`, `platforms/web/src/locales/` | K-17, K-18, K-19, K-20, K-21 | §6: /$slug with its index, settings, and a catch-all; a catch-all below /admin; /invite; and /reset with the member reset of features/invite. Extract the catalogue. |

The waves run in this order:

1. K-1, K-2, K-16
2. K-3, K-4, K-6, K-12, K-13, K-17, K-18, K-19, K-20, K-21
3. K-5, K-7, K-14, K-22
4. K-8, K-9, K-10
5. K-11
6. K-15

10 test groups plus the largest wave of 10 make 20 agents, below the 20 of D-565.
No two tasks share a file or a folder, and no two groups do. A script checked both.

### The tools of this checkout

Through `mise exec`, `task generate` picks global plugins in this shell and rewrites files wrongly (plan 04).
Every agent therefore runs `. /private/tmp/claude-501/s/693890324717/scratchpad/env.sh` first and calls `task` without `mise exec`.
With that file, `task generate` left the tree clean on 2026-12-17.
The file holds two lines. Write it again when the folder is gone:

```sh
export PATH="${PATH%%:*}:$(mise bin-paths | paste -sd: -):${PATH#*:}"
export KONFIDENCE_TEST_DATABASE_URL='postgres://konfidence@127.0.0.1:29562/konfidence?sslmode=disable'
```

Step 4 runs a copy of `workflow.js` from the scratchpad. The copy differs only in these two commands.

### Facts the plan relies on

| Fact | Source |
| --- | --- |
| One Argon2id hash with the parameters of D-489 takes about 70 ms on one thread | `openssl kdf … ARGON2ID` with OpenSSL 4.1.1 on this machine, 3 runs |
| 4 parallel hashes need 256 MiB | 4 times 64 MiB |
| `db.InTx` retries a deadlock and a serialization failure | `controlplane/core/internal/db/tx.go:93` |
| `apierror.Forward` keeps the code, the reason, and the details of an error | login spec §4.1 |
| A new enum value works only after the transaction that adds it | migrations `00005` and `00006`, proven by `task test` in P3 |
| `uqr` 0.1.3 has the licence MIT | `pnpm view uqr@0.1.3` |
| The dev and the e2e configuration bind the internal port to `127.0.0.1` | `konfidence.dev.yaml`, `platforms/web/e2e/konfidence.e2e.yaml` |

New dependencies: `golang.org/x/crypto` and `golang.org/x/text` for the issuer, and `uqr` for the web.

### The database

- `00007_account_add_member_kinds.sql` adds only the account kind `member` and the link kind `member_reset`. Its `Down` does nothing.
- `00008_account_add_member_tables.sql` adds the unique index on the address of members, and the new check of `account.link`.
  It also creates the seven tables of account §4.
- `00009_binding_create_tables.sql` creates the schema `binding` with its type and its table.
- `sqlc.yaml` gets a third entry for `binding`, with the same options as the others.
- `AddAttempt` needs its lock also for an address without a row. It inserts with `ON CONFLICT DO UPDATE`, so a second call waits for the first.

### Contracts between the tests and the code

```go
// Generated (K-1)
// api/konfidence/member/v1alpha1        memberv1alpha1, memberv1alpha1connect
// api/konfidence/internalapi/issuer/v1  issuerv1, issuerv1connect, now with CredentialService

// internal/access (K-4): the kinds Anonymous, Superadmin, and Member

// internal/login (K-5)
func NewIssuerService(pool *db.Pool, keyring keyringv1connect.KeyringServiceClient, publicURL *url.URL, log *slog.Logger) *IssuerService

// internal/member (K-9)
func New(pool *db.Pool, passkeys issuerv1connect.PasskeyServiceClient, credentials issuerv1connect.CredentialServiceClient, publicURL *url.URL, log *slog.Logger) *Service

// konfidence.cloud/controlplane/issuer (K-14)
type Config struct {
	PasswordHashing PasswordHashing `yaml:"passwordHashing"`
}
type PasswordHashing struct {
	MaxParallel int `yaml:"maxParallel"`
}
func New(ctx context.Context, env runtime.RequestPathEnv, cfg Config) (runtime.Service, error)
// newService keeps its signature for export_test.go and uses the default configuration.
func newService(ctx context.Context, env runtime.RequestPathEnv, now func() time.Time) (runtime.Service, error)

// controlplane/issuer/internal/password (K-13)
var ErrLength = errors.New("password: wrong length")
var ErrBusy = errors.New("password: too many hashes at once")
func New(keyring keyringv1connect.KeyringServiceClient, maxParallel int) *Hasher
func (h *Hasher) Turn(ctx context.Context) (release func(), err error)              // ErrBusy after 2 s
func (h *Hasher) Hash(ctx context.Context, password string) (string, error)         // needs a turn
func (h *Hasher) Verify(ctx context.Context, password, stored string) (bool, error) // needs a turn; an empty stored does the dummy work

// controlplane/issuer/internal/authenticator (K-13)
func New(keyring keyringv1connect.KeyringServiceClient, now func() time.Time) *Authenticators
func (a *Authenticators) Create(ctx context.Context, accountID, email string) (secret *issuerv1.EncryptedSecret, key, uri string, err error)
func (a *Authenticators) Check(ctx context.Context, accountID string, secret *issuerv1.EncryptedSecret, code string) (step int64, ok bool, err error)
func (a *Authenticators) NewRecoveryCodes(ctx context.Context, accountID string) (codes []string, hashes []*issuerv1.RecoveryCodeHash, err error)
func (a *Authenticators) HashRecoveryCode(ctx context.Context, accountID, code string) (*issuerv1.RecoveryCodeHash, error)

// controlplane/issuer/internal/credential (K-13)
func New(h *password.Hasher, a *authenticator.Authenticators) *Service // CredentialServiceHandler
```

- The tests of the issuer reach the passwords and authenticators only through `CredentialService` and `AuthService`.
- T-I8 blocks the fake keyring inside `Hmac`, so 4 logins hold their turn, and the fifth waits.

G-login gives these helpers to G-invite, G-reset, and G-org. Every other helper of a group carries the prefix of its group.

```go
func (b *browser) members() memberv1alpha1connect.MemberServiceClient

// savedPassword is what a person keeps after they chose a password.
type savedPassword struct {
	email, password, key string
	recoveryCodes        []string
}
func (b *browser) joinWithPassword(token, name, password string) *savedPassword // BeginPassword and FinishPassword
func (b *browser) joinWithPasskey(token, name string) *savedPasskey             // BeginPasskey and FinishPasskey
func (b *browser) passwordLogin(s *savedPassword) error                         // acts as the issuer, and keeps the cookie
func (b *browser) useRecoveryCode(s *savedPassword, code string) error          // password login, then the recovery code as the issuer sends it
func testCode(key string, step int64) string                                    // the code that the test issuer accepts
func (p *process) inviteTo(superadmin *browser, name, slug, email string) (organisation *organisationv1alpha1.Organisation, token string)
```

- The test issuer hashes passwords and checks codes with simple code of its own. It encrypts the key through the test keyring.
- `passwordLogin` calls `IssuerService` through `asIssuer`, in the order of issuer §5.4, and uses the next unused time step.

The web tests and the web tasks share these texts:

| Page | Heading, labels, and buttons |
| --- | --- |
| `/invite`, first step | `Join <organisation>`, `You become its administrator and log in with <e-mail>.`, field `Name`, `Create passkey`, `Use a password instead` |
| password step | `Choose a password`, `At least 15 characters. Any characters count.`, field `Password`, `Continue`, `Back` |
| authenticator step | `Add an authenticator app`, `Scan the code with the app, then enter the 6 digits it shows.`, `Cannot scan it? Enter this key:`, field `Code`, `Continue` |
| recovery codes | `Save your recovery codes`, `Each code logs you in once if you lose your authenticator app. You see them only now.`, `Copy codes`, `I saved the codes` |
| dead invite | `This invite link does not work`, `The link is wrong, used, or expired. Ask the person who invited you for a new one.` |
| superadmin session | `You are logged in as a superadmin. Joining ends that session in this browser.` |
| existing account | `<e-mail> already has an account.`, `Log in to join`, then `Join <organisation>` with the button `Join` |
| member reset | `Create a new login`, `For <e-mail>. Your old password, passkeys, and codes stop working.` |
| login, password | `Log in`, the address, field `Password`, `Log in`, `Use another address` |
| login, code | `Enter your code`, `Open your authenticator app and enter the 6-digit code.`, field `Code`, `Log in`, `Use a recovery code` |
| login, recovery | `Enter a recovery code`, `Each recovery code works once.`, field `Recovery code`, `Log in`, `Use your authenticator app` |
| `/` with several organisations | `Choose an organisation`, one link per organisation |
| Projects | breadcrumbs `<organisation> / Projects`, heading `Projects`, `No projects yet` |
| organisation page of a superadmin | `<e-mail>, active`, `New reset link`, card `Send this link to <e-mail>` |

No draft shows the texts of "existing account", "member reset", and "Choose an organisation" (gate answer 17).

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "member-login",
  "checkout": "/Users/fkasper/src/github.com/konfidence-project/konfidence-v2",
  "plan": "/Users/fkasper/src/github.com/konfidence-project/konfidence-v2/docs/plans/05-member-login.md",
  "scope": "core",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-e2e",
      "cases": [
        "T-X1"
      ],
      "files": [
        "platforms/web/e2e/setup.test.ts"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/issuer/SPEC.md"
      ]
    },
    {
      "id": "G-process",
      "cases": [
        "T-R1",
        "T-Y1",
        "T-Y2",
        "T-Y3",
        "T-Y4"
      ],
      "files": [
        "internal/runtime/runtime_test.go",
        "controlplane/keyring/keyring_test.go"
      ],
      "specs": [
        "internal/runtime/SPEC.md",
        "controlplane/keyring/SPEC.md"
      ]
    },
    {
      "id": "G-login",
      "cases": [
        "T-L1",
        "T-L2",
        "T-L3",
        "T-L4",
        "T-L5",
        "T-L6",
        "T-L7",
        "T-L8",
        "T-L15",
        "T-L9",
        "T-L10",
        "T-L11",
        "T-L12",
        "T-L13",
        "T-L14"
      ],
      "files": [
        "controlplane/core/helpers_test.go",
        "controlplane/core/issuer_test.go",
        "controlplane/core/keyring_fake_test.go",
        "controlplane/core/login_test.go",
        "controlplane/core/passwordlogin_test.go"
      ],
      "specs": [
        "controlplane/core/internal/login/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/core/internal/setup/SPEC.md",
        "controlplane/keyring/SPEC.md",
        "controlplane/core/internal/member/SPEC.md"
      ]
    },
    {
      "id": "G-invite",
      "cases": [
        "T-M1",
        "T-M2",
        "T-M3",
        "T-M4",
        "T-M5",
        "T-M6",
        "T-M8",
        "T-M9",
        "T-M10",
        "T-M11",
        "T-M16"
      ],
      "files": [
        "controlplane/core/invite_test.go"
      ],
      "specs": [
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/login/SPEC.md"
      ]
    },
    {
      "id": "G-reset",
      "cases": [
        "T-M7",
        "T-M12",
        "T-M13",
        "T-M14",
        "T-M15",
        "T-M17",
        "T-S1"
      ],
      "files": [
        "controlplane/core/memberreset_test.go",
        "controlplane/core/superadmin_test.go"
      ],
      "specs": [
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/superadmin/SPEC.md",
        "controlplane/core/internal/account/SPEC.md"
      ]
    },
    {
      "id": "G-org",
      "cases": [
        "T-O1",
        "T-O2"
      ],
      "files": [
        "controlplane/core/organisation_test.go"
      ],
      "specs": [
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/core/internal/member/SPEC.md"
      ]
    },
    {
      "id": "G-issuer",
      "cases": [
        "T-I1",
        "T-I2",
        "T-I3",
        "T-I4",
        "T-I5",
        "T-I6",
        "T-I7",
        "T-I8",
        "T-I9",
        "T-I10",
        "T-I11"
      ],
      "files": [
        "controlplane/issuer/login_test.go",
        "controlplane/issuer/passwordlogin_test.go",
        "controlplane/issuer/credential_test.go"
      ],
      "specs": [
        "controlplane/issuer/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/keyring/SPEC.md"
      ]
    },
    {
      "id": "G-web-invite",
      "cases": [
        "T-W1",
        "T-W2",
        "T-W3",
        "T-W4",
        "T-W5",
        "T-W6",
        "T-W7",
        "T-W8",
        "T-W9"
      ],
      "files": [
        "platforms/web/src/features/invite/invite.test.tsx",
        "platforms/web/src/features/setup/reset.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/superadmin/SPEC.md"
      ]
    },
    {
      "id": "G-web-login",
      "cases": [
        "T-W10",
        "T-W11",
        "T-W12",
        "T-W13",
        "T-W14",
        "T-W15",
        "T-W16",
        "T-W21"
      ],
      "files": [
        "platforms/web/src/features/login/login.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/issuer/SPEC.md"
      ]
    },
    {
      "id": "G-web-member",
      "cases": [
        "T-W17",
        "T-W18",
        "T-W19",
        "T-W20"
      ],
      "files": [
        "platforms/web/src/App.test.tsx",
        "platforms/web/src/features/organisations/organisations.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/organisation/SPEC.md"
      ]
    }
  ],
  "tasks": [
    {
      "id": "K-1",
      "files": [
        "proto/konfidence/member/",
        "proto/konfidence/auth/v1alpha1/auth_service.proto",
        "proto/konfidence/organisation/v1alpha1/organisation_service.proto",
        "proto/konfidence/superadmin/v1alpha1/superadmin_service.proto",
        "proto/konfidence/internal/",
        "api/konfidence/",
        "platforms/kden-api/src/",
        "controlplane/core/internal/apidoc/openapi.json",
        "controlplane/core/sqlc.yaml",
        "controlplane/core/migrations/",
        "controlplane/core/internal/account/queries.sql",
        "controlplane/core/internal/account/queries.sql.go",
        "controlplane/core/internal/account/queries_db.go",
        "controlplane/core/internal/account/queries_models.go",
        "controlplane/core/internal/account/exports.sql",
        "controlplane/core/internal/organisation/queries.sql",
        "controlplane/core/internal/organisation/queries.sql.go",
        "controlplane/core/internal/organisation/queries_db.go",
        "controlplane/core/internal/organisation/queries_models.go",
        "controlplane/core/internal/organisation/exports.sql",
        "controlplane/core/internal/binding/queries.sql",
        "controlplane/core/internal/binding/queries.sql.go",
        "controlplane/core/internal/binding/queries_db.go",
        "controlplane/core/internal/binding/queries_models.go",
        "controlplane/core/internal/binding/exports.sql"
      ],
      "dependsOn": [],
      "specs": [
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/issuer/SPEC.md",
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/superadmin/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/keyring/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/db/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "Every protobuf message and method of member §4, issuer §5.2, organisation §6, superadmin §4, internal API §7, §7a.1, §7b, and keyring §6. The three migrations of \"The database\" in the plan. One query per statement that account §6 to §9, organisation §3 and §6, and binding §4 need. Exports as account §3, organisation §3, and binding §3. Run task generate. Hand-written Go of other packages does not compile until its own task runs, so check only the schema, the migrations, and the generated packages."
    },
    {
      "id": "K-2",
      "files": [
        "internal/runtime/config.go"
      ],
      "dependsOn": [],
      "specs": [
        "internal/runtime/SPEC.md"
      ],
      "rules": "§10: with identity: disabled, the internal port listens on loopback only. The start fails for any other address, and the error names core.listen.internal.address and identity. §7: the default is 127.0.0.1:8445."
    },
    {
      "id": "K-3",
      "files": [
        "controlplane/core/internal/account/account.go",
        "controlplane/core/internal/account/link.go",
        "controlplane/core/internal/account/challenge.go",
        "controlplane/core/internal/account/session.go",
        "controlplane/core/internal/account/member.go",
        "controlplane/core/internal/account/passwordsetup.go",
        "controlplane/core/internal/account/attempt.go",
        "controlplane/core/internal/account/passwordlogin.go"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/db/SPEC.md"
      ],
      "rules": "§6 to §9, with the exact signatures of §6. Superadmin becomes Account with its Kind. FindPasskey and the session functions return members too."
    },
    {
      "id": "K-4",
      "files": [
        "controlplane/core/internal/access/authenticate.go",
        "controlplane/core/internal/access/internal.go"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/core/internal/access/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ],
      "rules": "§4.1: the caller kind Member. §14: the row of the issuer with the new methods of IssuerService, Encrypt, and Decrypt."
    },
    {
      "id": "K-5",
      "files": [
        "controlplane/core/internal/login/sessions.go",
        "controlplane/core/internal/login/forward.go",
        "controlplane/core/internal/login/issuerservice.go",
        "controlplane/core/internal/login/registration.go",
        "controlplane/core/internal/login/passwordlogin.go"
      ],
      "dependsOn": [
        "K-3",
        "K-4"
      ],
      "specs": [
        "controlplane/core/internal/login/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/keyring/SPEC.md",
        "controlplane/issuer/SPEC.md"
      ],
      "rules": "§4 to §6 and internal API §7b. passwordlogin.go holds the new methods of IssuerService. NewIssuerService gets the client of the keyring. The label of a passkey depends on account.Kind."
    },
    {
      "id": "K-6",
      "files": [
        "controlplane/core/internal/binding/binding.go"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/db/SPEC.md"
      ],
      "rules": "§4: CreateAdministrator and IsAdministrator."
    },
    {
      "id": "K-7",
      "files": [
        "controlplane/core/internal/organisation/service.go",
        "controlplane/core/internal/organisation/exists.go",
        "controlplane/core/internal/organisation/organisation.go"
      ],
      "dependsOn": [
        "K-3",
        "K-4",
        "K-6"
      ],
      "specs": [
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/binding/SPEC.md"
      ],
      "rules": "§3: Find, ListOfMember, Lock, and ErrNotFound in organisation.go. §6: the state ACTIVE with the account ID, and ADMINISTRATOR_ACTIVE."
    },
    {
      "id": "K-8",
      "files": [
        "controlplane/core/internal/setup/service.go",
        "controlplane/core/internal/superadmin/service.go",
        "controlplane/core/internal/superadmin/link.go"
      ],
      "dependsOn": [
        "K-5"
      ],
      "specs": [
        "controlplane/core/internal/superadmin/SPEC.md",
        "controlplane/core/internal/setup/SPEC.md",
        "controlplane/core/internal/login/SPEC.md"
      ],
      "rules": "Use account.Account, and pass the kind to BeginRegistration. Superadmin §4: CheckLink answers LINK_KIND_MEMBER_RESET for a live member reset link, without an address."
    },
    {
      "id": "K-9",
      "files": [
        "controlplane/core/internal/member/service.go",
        "controlplane/core/internal/member/invite.go",
        "controlplane/core/internal/member/reset.go",
        "controlplane/core/internal/member/passkey.go",
        "controlplane/core/internal/member/password.go"
      ],
      "dependsOn": [
        "K-5",
        "K-6",
        "K-7"
      ],
      "specs": [
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/login/SPEC.md",
        "controlplane/core/internal/organisation/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ],
      "rules": "The whole spec. LOGIN_BUSY reaches the client with its code and reason. A refused password answers INVALID_REQUEST with the field password. A wrong code, which is invalid_argument from ConfirmAuthenticator, answers AUTHENTICATOR_CODE_INVALID. Every other failure of the issuer ends as internal."
    },
    {
      "id": "K-10",
      "files": [
        "controlplane/core/internal/keyring/keyring.go"
      ],
      "dependsOn": [
        "K-7"
      ],
      "specs": [
        "controlplane/keyring/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ],
      "rules": "§7: forward Encrypt and Decrypt. Hmac passes only PEPPER and RECOVERY_CODE."
    },
    {
      "id": "K-11",
      "files": [
        "controlplane/core/core.go"
      ],
      "dependsOn": [
        "K-8",
        "K-9",
        "K-10"
      ],
      "specs": [
        "controlplane/core/SPEC.md",
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/login/SPEC.md"
      ],
      "rules": "§9: register MemberService with the chain, use the CredentialService of the issuer, and give the keyring client to the login. The start check of access rules covers MemberService."
    },
    {
      "id": "K-12",
      "files": [
        "controlplane/keyring/keyring.go",
        "controlplane/keyring/internal/"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/keyring/SPEC.md"
      ],
      "rules": "§4 to §6: the three new purposes, the start that adds missing keys with a WARN line, and Encrypt and Decrypt with AES-256-GCM."
    },
    {
      "id": "K-13",
      "files": [
        "controlplane/issuer/internal/password/",
        "controlplane/issuer/internal/authenticator/",
        "controlplane/issuer/internal/credential/",
        "controlplane/issuer/go.mod",
        "controlplane/issuer/go.sum"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/issuer/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/keyring/SPEC.md"
      ],
      "rules": "§5.3 and internal API §7a.1, with the Go API of \"Contracts\" in the plan. password: NFC, the length, Argon2id, the pepper through the keyring, the limit with its wait of 2 s, and the dummy hash. authenticator: secret, key, URI, the RFC 6238 check that returns the step, and recovery codes. credential: CredentialService on both."
    },
    {
      "id": "K-14",
      "files": [
        "controlplane/issuer/issuer.go",
        "controlplane/issuer/internal/auth/"
      ],
      "dependsOn": [
        "K-13"
      ],
      "specs": [
        "controlplane/issuer/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ],
      "rules": "§4, §5, §5.2, and §5.4: the four new methods of AuthService, the account kind of the session, and the failure table with its log lines. §5.3: the key passwordHashing.maxParallel with its default and its check. Register CredentialService."
    },
    {
      "id": "K-15",
      "files": [
        "cmd/konfidence/go.mod",
        "cmd/konfidence/go.sum"
      ],
      "dependsOn": [
        "K-11",
        "K-12",
        "K-14"
      ],
      "specs": [
        "controlplane/core/SPEC.md"
      ],
      "rules": "Only what the new dependencies of the issuer need. Change nothing when the build passes."
    },
    {
      "id": "K-16",
      "files": [
        "platforms/web/src/ui/Page.tsx",
        "platforms/web/src/ui/EmptyState.tsx",
        "platforms/web/src/ui/CodeField.tsx",
        "platforms/web/src/ui/PasswordField.tsx",
        "platforms/web/src/ui/TextField.tsx",
        "platforms/web/src/ui/passkey.ts",
        "platforms/web/src/ui/linkToken.ts",
        "platforms/web/src/ui/apiError.ts",
        "platforms/web/src/ui/AuthenticatorStep.tsx",
        "platforms/web/src/ui/RecoveryCodes.tsx",
        "platforms/web/src/ui/QrCode.tsx",
        "platforms/web/src/ui/MissingPage.tsx",
        "platforms/web/package.json",
        "pnpm-lock.yaml"
      ],
      "dependsOn": [],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "§4, §5, §5b, §6, §7.1, and §9c: the parts that several features share, without an API call or a route. uqr 0.1.3 draws the QR code as SVG. linkToken.ts and apiError.ts hold useLinkToken, reasonOf, isNotFound, and invalidFields of features/setup/superadmin.tsx, and the caller passes the path. passkey.ts gets the conditional request with an AbortSignal."
    },
    {
      "id": "K-17",
      "files": [
        "platforms/web/src/features/setup/setup.tsx",
        "platforms/web/src/features/setup/superadmin.tsx",
        "platforms/web/src/features/setup/reset.tsx"
      ],
      "dependsOn": [
        "K-1",
        "K-16"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/superadmin/SPEC.md"
      ],
      "rules": "§9a: use the shared helpers of ui/. ResetPage takes the prop memberReset(token, isCurrent) for LINK_KIND_MEMBER_RESET, because a feature never imports another one. Only superadmin flows end on /admin/organisations. Member flows follow §9c."
    },
    {
      "id": "K-18",
      "files": [
        "platforms/web/src/features/login/login.tsx",
        "platforms/web/src/features/login/password.tsx",
        "platforms/web/src/features/login/autofill.ts",
        "platforms/web/src/features/start/start.tsx"
      ],
      "dependsOn": [
        "K-1",
        "K-16"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/issuer/SPEC.md",
        "controlplane/core/internal/member/SPEC.md"
      ],
      "rules": "§7, §7.1, and §9d for the path /. Without a return path, a superadmin lands on /admin/organisations, and a member on /."
    },
    {
      "id": "K-19",
      "files": [
        "platforms/web/src/features/session/session.tsx",
        "platforms/web/src/features/projects/projects.tsx",
        "platforms/web/src/features/settings/settings.tsx"
      ],
      "dependsOn": [
        "K-1",
        "K-16"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/member/SPEC.md"
      ],
      "rules": "§5b, §6 with the table of the missing page, and §9d. AdminGuard and OrganisationGuard share the logic of the session. OrganisationGuard finds the slug in ListMyOrganisations."
    },
    {
      "id": "K-20",
      "files": [
        "platforms/web/src/features/invite/invite.tsx",
        "platforms/web/src/features/invite/passwordSteps.tsx",
        "platforms/web/src/features/invite/memberReset.tsx",
        "platforms/web/src/features/invite/pendingInvite.ts"
      ],
      "dependsOn": [
        "K-1",
        "K-16"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/member/SPEC.md"
      ],
      "rules": "§9c. pendingInvite.ts keeps the token in memory while the person logs in, as features/organisations/newLink.ts does."
    },
    {
      "id": "K-21",
      "files": [
        "platforms/web/src/features/organisations/organisation.tsx",
        "platforms/web/src/features/organisations/organisations.tsx"
      ],
      "dependsOn": [
        "K-1",
        "K-16"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/member/SPEC.md"
      ],
      "rules": "§9: the state Active without New link, and New reset link on the page of the organisation with the link card."
    },
    {
      "id": "K-22",
      "files": [
        "platforms/web/src/App.tsx",
        "platforms/web/src/routes/",
        "platforms/web/src/routeTree.gen.ts",
        "platforms/web/src/locales/"
      ],
      "dependsOn": [
        "K-17",
        "K-18",
        "K-19",
        "K-20",
        "K-21"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "§6: /$slug with its index, settings, and a catch-all; a catch-all below /admin; /invite; and /reset with the member reset of features/invite. Extract the catalogue."
    }
  ]
}
```

## Open questions

None blocks the build. `docs/design/open-questions.md` holds Q-545 and Q-546 for later slices.
