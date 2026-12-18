# Plan 06: an Administrator creates a project, and an invited Developer lands in it

**Slice:** projects-and-roles · **Branch:** `nirnanaaa/feat-p4b-projects-and` · **Status:** approved
**Specs:** the seventeen of the table below. **Decisions:** D-776 to D-809

Status values: draft, approved, built, merged.

The slice stays on the current branch of the checkout, as the operator asked, not on `feat/projects-and-roles`.
It ends with a fast-forward of the local `v2` to that branch. It opens no pull request (D-810).

The slice fits one plan: 11 test groups and a largest wave of 8 tasks make 19 agents (D-565).

## The slice ends when the exit check passes

- Outcome: an Administrator creates a project and invites a Developer to it.
  The invitee opens the link, joins with a password, and lands on the Applications page of that project.
- Exit check: test case X-1, run by `mise exec -C /Users/fkasper/orca/workspaces/konfidence-v2/halfbeak -- task web:e2e`.
- `task lint test` does not run X-1. Its `test` runs only `go:test` and `web:test` (`Taskfile.yml`, task `test`).
- `task web:e2e` builds the binary and runs Playwright against its own database (`Taskfile.yml:261`). The CI job `e2e` runs it too (D-612).
- The gate of the workflow runs `task lint test`. The orchestrator runs `task web:e2e` once more before the fast-forward.

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `controlplane/core/internal/access/SPEC.md` | 0.6.0 | §3 to §10, §14, §16 |
| `controlplane/core/internal/binding/SPEC.md` | 0.2.0 | all |
| `controlplane/core/internal/account/SPEC.md` | 0.4.0 | §3, §4, §6 to §9, §10 |
| `controlplane/core/internal/member/SPEC.md` | 0.2.0 | all |
| `controlplane/core/internal/organisation/SPEC.md` | 0.3.0 | §3, §4, §6, §7, §8 |
| `controlplane/core/internal/project/SPEC.md` | 0.1.0 | all |
| `controlplane/core/internal/request/SPEC.md` | 0.1.0 | all |
| `controlplane/core/internal/listfilter/SPEC.md` | 0.1.0 | all |
| `controlplane/core/internal/login/SPEC.md` | 0.3.0 | §3 to §7 |
| `controlplane/core/SPEC.md` | 0.7.0 | §7, §9, §10 |
| `controlplane/issuer/SPEC.md` | 0.5.0 | §7, §7.1, §7.2, §8, §16 |
| `docs/specs/internal-api/SPEC.md` | 0.7.0 | §5, §7b, §9 |
| `docs/specs/public-api/SPEC.md` | 0.7.0 | §4, §6 to §10, §14 |
| `platforms/web/SPEC.md` | 0.7.0 | §5 to §6, §7, §9, §9c to §9j, §11 |
| `controlplane/core/internal/db/SPEC.md` | 0.5.0 | §4, §7 to §10 |
| `docs/specs/layout/SPEC.md` | 0.11.5 | all, for the new packages |
| `docs/specs/toolchain/SPEC.md` | 0.12.2 | TC-33 to TC-39b |

## The slice leaves these cases out

- Access §16 rows on promotions, tokens, approvals, and gates. No promotion, claim rule, approval rule, or gate exists yet.
  They are "A Developer starts a promotion", "A Viewer starts a promotion", and "A token matches two claim rules".
  They are also the two approval rows, and the two rows on `gate.override`.
- Binding §7 "An Administrator changes Developer to Viewer, and the member starts a promotion", for the same reason.
- Issuer §16 "An approval in sudo mode, then one after its length", for the same reason.
- Rows of earlier slices whose outcome stays. They run unchanged, such as access §16 "A superadmin logs out".
- The audit log, also for "Log out everywhere" (D-794).
- The own Sessions page, the changes of the own login, and leaving an organisation. P4c covers them (D-795).
- The SCIM mark and the rules of D-780 and D-785 for members from SCIM or single sign-on (D-795).
- Custom roles, group bindings, service accounts, and the deletion of a project (D-777, D-779).
- Single sign-on, `/<slug>/login`, and the content of the sign-in page (web §9i, §13).
- The reset of a member of several organisations in the superadmin console. Open question 1 asks gate A (web §13).

## The operator accepted these gaps

- The invite link page of an Administrator shows whether its address has an account (D-782). The invite dialog does not.
- P4b writes no audit log. The log lines of member §7 serve the operator only (D-794).

## These test cases prove the slice

The IDs below quote their spec rows. A test description uses the terms of the glossary instead, never a field, method, or type name (TC-35).

Each case comes from the test table of its spec. A case that no spec lists went to the open questions.

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| X-1 | the flow of web §11 goes on: the Administrator creates a project and invites a Developer to it; the invitee opens the link, joins with a password, and lands on the Applications page of that project | web §11 | G-e2e |
| A-1 | a Project owner of project A reads project B: `not_found`, and B is missing from the list | access §16 | G-access |
| A-2 | a member of organisation X reads an object of organisation Y: `not_found` | access §16 | G-access |
| A-3 | an administrator removes a binding, and its subject calls again: the next call ends in `permission_denied` | access §16 | G-access |
| A-4 | a Project owner binds Administrator to a colleague on the organisation: `permission_denied` | access §16 | G-access |
| A-5 | a Project owner binds Developer to a member on their project: the member reads the project | access §16 | G-access |
| A-6 | a Project owner invites to their project while the switch of D-784 is off: `permission_denied` with `INVITE_NOT_ALLOWED` | access §16 | G-access |
| A-7 | a Project owner asks for their access on their project while the switch is on: `can_invite` is true | access §16 | G-access |
| A-8 | a Viewer asks for their access on their project: no `role.bind`, and `can_invite` is false | access §16 | G-access |
| A-9 | a Developer on the organisation opens any project: the project answers | access §16 | G-access |
| A-10 | the last Administrator removes their own Administrator binding: `LAST_ADMINISTRATOR`, and the binding stays | access §16 | G-access |
| A-11 | an Administrator grants Administrator outside sudo mode: `SUDO_REQUIRED`, and nothing changes | access §16 | G-access |
| A-12 | an Administrator changes a Developer to a Viewer outside sudo mode: the role changes | access §16 | G-access |
| A-13 | a member without any role lists the projects: the list is empty | access §16 | G-access |
| A-14 | a member of organisation X lists the roles of organisation Y: `not_found` | access §16 | G-access |
| A-15 | a superadmin reads a project: `not_found` | access §16 | G-access |
| B-1 | an Administrator binds a member as Developer on a project: the member reads the project, and People lists them | binding §7 | G-binding |
| B-2 | an Administrator binds Developer to an address without a membership: `NOT_A_MEMBER`, and no binding exists | binding §7 | G-binding |
| B-3 | an Administrator binds a second role to a member on the same project: `BINDING_EXISTS`, and the first role stays | binding §7 | G-binding |
| B-4 | an Administrator binds Administrator on a project: `ADMINISTRATOR_ON_PROJECT`, and no binding exists | binding §7 | G-binding |
| B-5 | a client retries `CreateBinding` with the same request ID: the same binding returns, and one binding exists | binding §7 | G-binding |
| B-6 | an Administrator changes a role from a stale etag: `STALE_ETAG`, and the role stays | binding §7 | G-binding |
| B-7 | the last Administrator changes their own role to Developer: `LAST_ADMINISTRATOR`, and the role stays | binding §7 | G-binding |
| B-8 | two Administrators remove each other at the same time: one removal passes, and the other answers `LAST_ADMINISTRATOR` | binding §7 | G-binding |
| B-9 | a Developer on the organisation opens People of a project with `include_inherited`: the list shows them with an empty project | binding §7 | G-binding |
| B-10 | a Project owner filters People by `role = "viewer"`: only Viewers of the project appear | binding §7 | G-binding |
| O-1 | a new organisation keeps project owners from inviting: the switch reads off | organisation §8 | G-binding |
| O-2 | an Administrator lets project owners invite: the switch reads on | organisation §8 | G-binding |
| O-3 | a Project owner cannot change the switch: `permission_denied`, and the switch stays | organisation §8 | G-binding |
| O-4 | two Administrators change the switch from one etag: `STALE_ETAG` for the second | organisation §8 | G-binding |
| O-5 | a superadmin cannot change the switch: `not_found` | organisation §8 | G-binding |
| P-1 | an Administrator creates a project: it shows in the list with its name and description | project §10 | G-project |
| P-2 | a retried create makes one project: the same project twice, and one row | project §10 | G-project |
| P-3 | the core refuses a changed retry: `REQUEST_ID_REUSED`, and one project | project §10 | G-project |
| P-4 | a Developer lists only their project: only A, with a total of 1 | project §10 | G-project |
| P-5 | a member without a role lists no project: an empty list | project §10 | G-project |
| P-6 | a project of another organisation stays hidden: `not_found` | project §10 | G-project |
| P-7 | a Viewer cannot rename a project: `permission_denied` | project §10 | G-project |
| P-8 | two edits from one etag keep the first: `STALE_ETAG` for the second, and the first name | project §10, db §10 | G-project |
| P-9 | a rename keeps old links working: the ID finds the new name | project §10 | G-project |
| P-10 | the switcher finds a project by part of its name: `text : "PAY"` finds "Payments" and not "Billing" | project §10 | G-project |
| P-11 | a person returns to their last project: B is the landing project | project §10 | G-project |
| P-12 | a person who lost their last project lands elsewhere: the first readable project by name | project §10 | G-project |
| P-13 | a person without projects lands nowhere: an empty response | project §10 | G-project |
| P-14 | the log names no project: no name or description in the log | project §10 | G-project |
| P-15 | a list of 120 projects with a page size of 50: three pages, and each carries a total of 120 | public API §14 | G-project |
| P-16 | a client pages through the projects while others get added: no row of the first state repeats or vanishes | public API §14 | G-project |
| R-1 | a Terraform retry makes one resource with the same answer: two equal responses, and one project | request §8 | G-project |
| R-2 | the core refuses a changed body under the same ID: `REQUEST_ID_REUSED`, and one project | request §8 | G-project |
| R-3 | two parallel retries make one resource: two equal responses, and one project | request §8 | G-project |
| R-4 | a client retries a failed create: the retry with a valid body creates the project | request §8 | G-project |
| R-5 | two people may use the same request ID: two projects | request §8 | G-project |
| R-6 | a request ID works again after a day: a second project | request §8 | G-project |
| R-7 | old records disappear: of 150 expired records, at most 50 stay | request §8 | G-project |
| F-1 | a person searches the members by part of a name: `text : "JO"` finds Jonas and Johanna, not Mara | listfilter §7 | G-filter |
| F-2 | two terms narrow the list: only the developer Jonas | listfilter §7 | G-filter |
| F-3 | a search for `%` finds only a literal `%` | listfilter §7 | G-filter |
| F-4 | a search for `_` finds only a literal `_` | listfilter §7 | G-filter |
| F-5 | a quote inside a value works | listfilter §7 | G-filter |
| F-6 | an unknown field names the problem: `INVALID_REQUEST` with a violation on `filter` | listfilter §7 | G-filter |
| F-7 | the list refuses a wrong operator | listfilter §7 | G-filter |
| F-8 | the list refuses a lower-case `and` | listfilter §7 | G-filter |
| F-9 | the list refuses `OR` | listfilter §7 | G-filter |
| F-10 | the list refuses nine terms | listfilter §7 | G-filter |
| F-11 | the list refuses an expression of 513 bytes | listfilter §7 | G-filter |
| F-12 | a page token works only with its filter | listfilter §7 | G-filter |
| F-13 | the error repeats no searched address | listfilter §7 | G-filter |
| F-14 | a list call with a filter on an unknown field: `invalid_argument` names `filter`, and no row returns | public API §14 | G-filter |
| M-1 | a superadmin resets any member of that organisation: a link for a Developer of two organisations | member §8 | G-members |
| M-2 | a superadmin resets nobody outside that organisation: `not_found`, and no link | member §8 | G-members |
| M-25 | a superadmin resets a member by address: a link for that member, also in another letter case | member §8 | G-members |
| M-26 | an address without a membership gets no link: `not_found`, and no link | member §8 | G-members |
| M-3 | an Administrator resets a member of one organisation: a link, and the old login fails after the finish | member §8 | G-members |
| M-4 | an Administrator cannot take over another organisation: `MEMBER_SEVERAL_ORGANISATIONS`, and no link | member §8 | G-members |
| M-5 | a reset outside sudo mode changes nothing: `SUDO_REQUIRED`, and no link | member §8 | G-members |
| M-6 | an invited Developer of a project joins with that role only: the project in `ListProjects`, and no organisation role | member §8 | G-members |
| M-7 | an existing member joins a project at once: a binding in the response, no link, and access at once | member §8 | G-members |
| M-8 | an invite reveals no account: identical answers with and without an account | member §8 | G-members |
| M-9 | an Administrator cannot invite an existing member twice: `MEMBER_ALREADY_MEMBER`, and no link | member §8 | G-members |
| M-10 | a renewed invite replaces the old link: `MEMBER_LINK_INVALID` for the old token, success with the new one | member §8 | G-members |
| M-11 | an ended invite opens nothing: `MEMBER_LINK_INVALID`, and the list no longer shows the invite | member §8 | G-members |
| M-12 | an expired invite stays in the list until it ends: listed as expired | member §8 | G-members |
| M-13 | a Project owner adds people only with the switch on: `INVITE_NOT_ALLOWED`, then a link | member §8 | G-members |
| M-14 | a Project owner grants no Administrator: `ADMINISTRATOR_ON_PROJECT` on the project, `permission_denied` on the organisation | member §8 | G-members |
| M-15 | a removed member loses the organisation at once: `not_found` there, and the other one works | member §8 | G-members |
| M-16 | a removed member with no other organisation loses the session: `unauthenticated` on the next call | member §8 | G-members |
| M-17 | the last Administrator stays: `LAST_ADMINISTRATOR`, and no change | member §8 | G-members |
| M-18 | an Administrator cannot remove themself: `MEMBER_SELF` | member §8 | G-members |
| M-19 | a removal outside sudo mode changes nothing: `SUDO_REQUIRED`, then success after `FinishSudo` | member §8 | G-members |
| M-20 | an Administrator logs a member out everywhere without sudo: `unauthenticated` in both organisations | member §8 | G-members |
| M-21 | the member list finds people by name and role: only matching members, and the right total | member §8 | G-members |
| M-22 | a client with a broken filter learns the cause: `INVALID_REQUEST` on `filter` | member §8 | G-members |
| M-23 | a Developer gets no member list: `permission_denied` | member §8 | G-members |
| M-24 | nobody outside the organisation lists its members: `not_found` | member §8 | G-members |
| AC-3 | the member list shows when a person last logged in, and none for a member who never did | account §10 | G-members |
| AC-4 | the member page shows the sessions with browser, address, and login time | account §10 | G-members |
| AC-5 | an invite to a second project leaves the first one working: both invite links work | account §10 | G-members |
| AC-6 | a new invite to the same scope ends the old link: `MEMBER_LINK_INVALID` for the first link | account §10 | G-members |
| I-9 | an Administrator resets a member of two organisations: the core refuses it, and no link exists | issuer §16 | G-members |
| L-1 | the log names no person: log in, enter and end sudo mode, log out, and no name, address, user agent, IP address, or cookie shows | login §7 | G-sudo |
| L-2 | a login records the browser and its address: `GetMember` shows that user agent and the client address | login §7 | G-sudo |
| L-3 | a client cannot set its own address: the session holds the address of the connection | login §7 | G-sudo |
| L-4 | a trusted proxy names the client: the session holds the address of `X-Forwarded-For` | login §7 | G-sudo |
| L-5 | an untrusted proxy names nobody: the session holds the address of the connection | login §7 | G-sudo |
| L-6 | the last activity follows use, but not every request: one new time for two calls | login §7 | G-sudo |
| L-7 | a login starts sudo mode: `sudo_expire_time` lies one `core.sudo.length` after the login | login §7 | G-sudo |
| L-8 | a renewed sudo mode replaces the cookie: a new cookie, and `unauthenticated` for the old one | login §7 | G-sudo |
| L-9 | a code for sudo mode counts as an attempt: after 5 failed codes, the next login waits with `LOGIN_DELAYED` | login §7 | G-sudo |
| L-10 | "End now" keeps the person logged in: `GetSession` works without `sudo_expire_time` | login §7 | G-sudo |
| AC-1 | a cookie from before a sudo renewal stops working, and the new cookie works | account §10 | G-sudo |
| AC-2 | a fresh login can change protected things at once: a removal passes without the sudo dialog | account §10 | G-sudo |
| I-1 | a person logs in, then removes a member at once: the removal passes without "Confirm it's you" | issuer §16 | G-sudo |
| I-7 | a person chooses "End now", then removes a member: `SUDO_REQUIRED`, and the member stays | issuer §16 | G-sudo |
| IA-1 | a caller that names no component calls `RenewSudo` on the internal port: `permission_denied`, and sudo mode does not start | internal API §9 | G-sudo |
| C-1 | a sudo length outside its range stops the start: exit 1 and the key | core §10 | G-sudo |
| C-2 | a trusted proxy that is no CIDR stops the start: exit 1 and the key with its index | core §10 | G-sudo |
| I-2 | a person enters sudo mode with a passkey of the account: the browser gets a new session cookie and the end time of sudo mode | issuer §16 | G-issuer |
| I-3 | a person enters sudo mode with a code of the authenticator: the browser gets a new session cookie and the end time of sudo mode | issuer §16 | G-issuer |
| I-4 | a person enters a recovery code in the dialog: the core refuses it, and sudo mode does not start | issuer §16 | G-issuer |
| I-5 | a person enters a code that already logged them in: `SUDO_FAILED`, and the session stays without sudo mode | issuer §16 | G-issuer |
| I-6 | a person enters sudo mode with a passkey of another account: `SUDO_FAILED`, and sudo mode does not start | issuer §16 | G-issuer |
| I-8 | a person enters sudo mode: the answer carries a cookie with another value than the one of the request | issuer §16 | G-issuer |
| W-1 | an invited person chooses a password, adds the authenticator, and saves the codes: the landing of the organisation opens | web §9c, §9d, §11 | G-web-landing |
| W-2 | an invited person creates a passkey: the landing of the organisation opens | web §9c, §9d, §11 | G-web-landing |
| W-3 | a member logs in with password and code: the landing of the organisation opens | web §7.1, §9d, §11 | G-web-landing |
| W-4 | a member logs in with a recovery code: they add a new authenticator and see new codes before the landing opens | web §7.1, §9d, §11 | G-web-landing |
| W-5 | a member logs in after working in a project: the Applications page of that last project opens | web §9d, §11 | G-web-landing |
| W-6 | a member without any role opens the organisation: `Nothing is shared with you yet`, and no sidebar | web §9d, §11 | G-web-project |
| W-7 | an Administrator opens an organisation without projects: they create the first project on the full screen, and its Applications page opens | web §9d, §11 | G-web-project |
| W-8 | a person opens a project link with an old name: the address changes to the new name, and only after the read answered | web §6, §11 | G-web-project |
| W-9 | a person opens a project link of another organisation: the page does not exist, and it names no detail | web §6, §11 | G-web-project |
| W-10 | a person saves project settings after someone else changed them: "Changed by someone else" shows, and the input stays | web §9e, §9j, §11 | G-web-project |
| W-11 | a person opens Fleet, Insights, or a later project section: an empty canvas, and no request beyond the shell | web §9i, §11 | G-web-project |
| W-12 | an Administrator removes a member outside sudo mode: "Confirm it's you" opens, and after the code the list no longer holds the member, without a second click | web §9f, §9h, §11 | G-web-members |
| W-13 | a person closes "Confirm it's you": nothing changed, and the input stays | web §9h, §11 | G-web-members |
| W-14 | a Project owner opens the role picker: Administrator shows disabled, with its reason | web §9g, §11 | G-web-members |
| W-15 | a Viewer opens People: no action that changes people shows | web §9g, §11 | G-web-members |
| W-16 | a Project owner invites while the organisation switch is off: no "Invite" shows | web §9g, §11 | G-web-members |
| W-17 | an Administrator invites an existing member to a project: the member shows in People at once, and no link shows | web §9f, §11 | G-web-members |
| W-18 | an Administrator invites an address that is a member already: "Already a member" shows at the address field | web §9f, §11 | G-web-members |
| W-19 | a person pages back in a table of 132 members: the first page shows again with "1–25 of 132" | web §9j, §11 | G-web-members |
| W-20 | the last Administrator opens their own member page: no remove shows, and the page links to the account settings | web §9f, §11 | G-web-members |
| W-21 | a superadmin resets a member by address: the link card shows the reset link once | web §9, §11 | G-web-members |
| W-22 | a superadmin types an address without a membership: the field says so, and no link shows | web §9, §11 | G-web-members |

| Group | What changes in a test that exists |
| --- | --- |
| G-e2e | The invite flow lands on "Create the first project of <organisation>", not on the empty Projects page. X-1 goes on from there. No other step changes. |
| G-binding | `organisation_test.go` gains O-1 to O-5. No expectation changes. |
| G-members | `memberreset_test.go` loses "a superadmin resets only administrators of that organisation". Member §8 replaced it with M-1 and M-2. `invite_test.go` gains M-6. No other expectation changes. |
| G-sudo | `helpers_test.go` gains the helpers of "Contracts". The test issuer of `issuer_test.go` serves the sudo calls and passes the client data back. `login_test.go` extends "the log names no person" by sudo mode (L-1). `start_test.go` gains C-1 and C-2. |
| G-issuer | The fake core of `login_test.go` serves the four sudo calls of `IssuerService` and records `client`. No expectation changes. |
| G-web-landing | The in-memory APIs serve `GetLandingProject`. Each landing turns into that of web §9d. `App.test.tsx` follows the layouts of web §5b. |
| G-web-project | `AppShell.test.tsx` opens the user menu in the new top bar. No expectation changes. |

| Group | Files |
| --- | --- |
| G-e2e | `platforms/web/e2e/setup.test.ts` |
| G-access | `controlplane/core/access_test.go` |
| G-binding | `controlplane/core/binding_test.go`, `controlplane/core/organisation_test.go` |
| G-project | `controlplane/core/project_test.go`, `controlplane/core/request_test.go` |
| G-filter | `controlplane/core/internal/listfilter/listfilter_suite_test.go`, `controlplane/core/internal/listfilter/listfilter_test.go`, `controlplane/core/filter_test.go` |
| G-members | `controlplane/core/members_test.go`, `controlplane/core/invites_test.go`, `controlplane/core/invite_test.go`, `controlplane/core/memberreset_test.go` |
| G-sudo | `controlplane/core/helpers_test.go`, `controlplane/core/issuer_test.go`, `controlplane/core/export_test.go`, `controlplane/core/login_test.go`, `controlplane/core/sudo_test.go`, `controlplane/core/session_test.go`, `controlplane/core/start_test.go` |
| G-issuer | `controlplane/issuer/login_test.go`, `controlplane/issuer/sudo_test.go` |
| G-web-landing | `platforms/web/src/App.test.tsx`, `platforms/web/src/features/login/login.test.tsx`, `platforms/web/src/features/invite/invite.test.tsx` |
| G-web-project | `platforms/web/src/ui/AppShell.test.tsx`, `platforms/web/src/features/session/shell.test.tsx`, `platforms/web/src/features/projects/projects.test.tsx` |
| G-web-members | `platforms/web/src/features/members/members.test.tsx`, `platforms/web/src/features/members/people.test.tsx`, `platforms/web/src/features/organisations/organisations.test.tsx` |

## The tasks run in waves of their dependencies

Two tasks never share a file. K-1 owns every protobuf file and runs `task generate`.

| ID | Files | Depends on | What it builds |
| --- | --- | --- | --- |
| K-1 | `proto/konfidence/`, `api/konfidence/`, `platforms/kden-api/src/`, `controlplane/core/internal/apidoc/openapi.json` | none | Every protobuf message, method, enum value, access rule, and HTTP annotation of access §4, §5, and §9.1; binding §6 and §6.1; member §4; organisation §7; project §5; issuer §7.1 with `Session.sudo_expire_time`; internal API §7b; and public API §6 and §10 (`SUDO_REQUIRED`). New files: `access/v1alpha1/role_service.proto`, `access/v1alpha1/binding_service.proto`, `organisation/v1alpha1/organisation_settings_service.proto`, and `project/v1alpha1/project_service.proto`. BindingService takes the messages and paths of "Contracts" in the plan. Run task generate. Hand-written Go does not compile until its own task runs, so check only `buf lint` and the generated packages. Member §4: `CreateResetLinkRequest` holds a oneof of `account_id` and `email`, with a second HTTP binding for the address (D-811). |
| K-2 | `controlplane/core/migrations/`, `controlplane/core/sqlc.yaml`, `controlplane/core/internal/account/queries.sql`, `controlplane/core/internal/account/queries.sql.go`, `controlplane/core/internal/account/queries_db.go`, `controlplane/core/internal/account/queries_models.go`, `controlplane/core/internal/account/exports.sql`, `controlplane/core/internal/organisation/queries.sql`, `controlplane/core/internal/organisation/queries.sql.go`, `controlplane/core/internal/organisation/queries_db.go`, `controlplane/core/internal/organisation/queries_models.go`, `controlplane/core/internal/organisation/exports.sql`, `controlplane/core/internal/binding/queries.sql`, `controlplane/core/internal/binding/queries.sql.go`, `controlplane/core/internal/binding/queries_db.go`, `controlplane/core/internal/binding/queries_models.go`, `controlplane/core/internal/binding/exports.sql`, `controlplane/core/internal/project/queries.sql`, `controlplane/core/internal/project/queries.sql.go`, `controlplane/core/internal/project/queries_db.go`, `controlplane/core/internal/project/queries_models.go`, `controlplane/core/internal/project/exports.sql`, `controlplane/core/internal/request/queries.sql`, `controlplane/core/internal/request/queries.sql.go`, `controlplane/core/internal/request/queries_db.go`, `controlplane/core/internal/request/queries_models.go` | K-1 | The seven migrations of "The database" in the plan. Two new entries in `sqlc.yaml` for project and request, with the options of the others. One query per statement that account §6 to §9, binding §4 and §5, organisation §3 and §4, project §4, §6, and §9, and request §4 and §5 need. Filters follow listfilter §6: one text[] argument per field, `= ALL` for values, `LIKE ALL` with `lower` on both sides for patterns. Lists of IDs use `= ANY` (db §7). Exports as account §3, binding §3, organisation §3, and project §3; request exports nothing. Run task generate after K-1, so its proto output stays unchanged. Hand-written Go does not compile until its own task runs, so check only that sqlc and goose accept the files. Write every query that a capability task of this plan needs, also the People list, the read of a stored binding, and the insert and versioned update of a project (binding §6, project §3 and §7). A capability task reports blocked only for a query that no spec names. |
| K-3 | `controlplane/core/internal/db/db.go`, `controlplane/core/internal/publicid/publicid.go` | none | db §4: `var ErrStale = errors.New("db: stale version")` (D-611, db §4). public API §6: the kinds `Project` (`prj`), `Binding` (`bnd`), and `Invite` (`inv`). |
| K-4 | `controlplane/core/internal/listfilter/listfilter.go` | none | The whole listfilter spec, §3 to §6, with the exact Go API of §5. Errors through internal/apierror: invalid_argument, INVALID_REQUEST, one BadRequest violation on `filter` with the byte offset and no value. |
| K-5 | `controlplane/core/internal/request/request.go` | K-2 | The whole request spec, §3 to §7, with the exact Go API of §5. The advisory lock hashes a `request` prefix and the three parts of the key. Errors through internal/apierror. |
| K-6 | `controlplane/core/internal/account/account.go`, `controlplane/core/internal/account/link.go`, `controlplane/core/internal/account/invite.go`, `controlplane/core/internal/account/member.go`, `controlplane/core/internal/account/session.go` | K-2, K-3 | Account §6 to §9 for every new and changed function, with the exact signatures of §6: CreateInvite with Invite, FindInvite, ListInvites, and EndInvite (§7, §7a) in `invite.go`; FindLink returns Role, ProjectID, and CreatedBy; DeleteMembership, CountMemberships, FindMembership, and ListMembers (§9); CreateSession with NewSession, TouchSession, RenewSudo, EndSudo, ListSessions, and EndSessions (§8b, §8f). CreateMembership also ends every live member_reset link of the account (account §9, D-809). Leave every other function as it is. |
| K-7 | `controlplane/core/internal/access/access.go`, `controlplane/core/internal/access/authenticate.go`, `controlplane/core/internal/access/internal.go`, `controlplane/core/internal/access/methods.go`, `controlplane/core/internal/access/allowed.go`, `controlplane/core/internal/access/sudo.go`, `controlplane/core/internal/access/roles.go`, `controlplane/core/internal/access/roleservice.go` | K-1, K-3 | Access §3 to §10 and §14, with the Go API of "Contracts" in the plan. The interceptor checks Permission and Member rules on the scope chain of §7 through the Directory; a scope_field may be a dotted path. Caller gains SessionID and SudoUntil (§4.1); RequireSudo of §4.2; the role table of §6 in `roles.go`; Allowed and Holds for handlers (§4, §10); RoleService of §9.1. The table of §14 lets the issuer call the four sudo methods. The start still refuses a method without a rule or with an empty permission name. |
| K-8 | `controlplane/core/internal/binding/binding.go`, `controlplane/core/internal/binding/service.go` | K-2, K-4, K-5, K-7 | Binding §3 to §6.1. The six functions of §5 replace CreateAdministrator and IsAdministrator, which go (D-773). BindingService with the messages of "Contracts": CreateBinding inside `request.Do`; the check order of §6; RequireSudo for every Administrator change; a project_id in the path that differs from the stored binding answers not_found. ListBindings parses `filter` with listfilter (`text :`, `role =`), binds it into the page token, and marks inherited bindings. |
| K-9 | `controlplane/core/internal/organisation/organisation.go`, `controlplane/core/internal/organisation/service.go`, `controlplane/core/internal/organisation/settings.go`, `controlplane/core/internal/organisation/slug.go` | K-2, K-3, K-6, K-7 | Organisation §3: FindSettings. §6: `account.CreateInvite` with an Invite of the role administrator on the organisation and no CreatedBy; the administrators come from the binding of the role administrator without a project. §7: OrganisationSettingsService in `settings.go`, with the etag, the mask `project_owners_invite`, `db.ErrStale` as STALE_ETAG, and its log line. Organisation §5: add `account` to the reserved slugs in `slug.go`. |
| K-10 | `controlplane/core/internal/project/project.go`, `controlplane/core/internal/project/service.go` | K-2, K-4, K-5, K-7, K-8 | The whole project spec, §3 to §9: Find, ForgetMember, and OrganisationOf of "Contracts" in `project.go`; ProjectService in `service.go`. Readable projects come from `binding.ForCaller` and the role table of access. CreateProject runs its insert inside `request.Do`. UpdateProject takes the etag and the mask. GetLandingProject writes nothing. |
| K-11 | `controlplane/core/internal/login/sessions.go`, `controlplane/core/internal/login/forward.go`, `controlplane/core/internal/login/issuerservice.go`, `controlplane/core/internal/login/passwordlogin.go`, `controlplane/core/internal/login/client.go`, `controlplane/core/internal/login/sudo.go` | K-6, K-7 | Login §3, §4, §4.3, §5, §5.2, and §6, and internal API §7b. `client.go` holds Client and ClientOf. The forwarder builds Konfidence-Client-Agent and Konfidence-Client-Address itself, drops those headers of the client, and forwards BeginSudo, FinishSudo, and EndSudo. CreateSession, FinishCodeLogin, and FinishNewAuthenticator store the client data and start sudo mode. `sudo.go` holds the four sudo methods of IssuerService. FindCaller fills SessionID and SudoUntil and touches the session. |
| K-12 | `controlplane/core/internal/member/service.go`, `controlplane/core/internal/member/invite.go`, `controlplane/core/internal/member/reset.go`, `controlplane/core/internal/member/passkey.go`, `controlplane/core/internal/member/password.go`, `controlplane/core/internal/member/members.go`, `controlplane/core/internal/member/invites.go` | K-4, K-6, K-8, K-9, K-10, K-11 | The whole member spec, §3 to §7. `invite.go` and `service.go` write the binding of the invite through `binding.Create`, in place of `binding.CreateAdministrator`. `reset.go`: CreateResetLink accepts any member of the organisation and calls RequireSudo, in place of `binding.IsAdministrator`. `members.go` holds ListMembers, GetMember, RemoveMember, EndMemberSessions, and CreateMemberResetLink; `invites.go` holds CreateInvite, ListInvites, RenewInvite, and EndInvite. RemoveMember calls `project.ForgetMember` after `binding.DeleteForMember` (member §6b). Sessions start through `account.CreateSession` with the client data of `login.ClientOf`. `reset.go` also finds the member of CreateResetLink by `email` with `lower(email)` (member §4, D-811). |
| K-13 | `controlplane/core/internal/setup/service.go`, `controlplane/core/internal/superadmin/service.go` | K-6, K-11 | Login §5 and §5.2: setup and superadmin create their session through `account.CreateSession` with NewSession, the client data of `login.ClientOf`, and the sudo length. Their constructors take the sudo length and the trusted proxies. |
| K-14 | `controlplane/core/core.go`, `controlplane/core/config.go` | K-12, K-13, K-15 | Core §7: the keys `core.sudo.length` (5m to 12h, default 1h) and `core.http.trustedProxies`, with the refusals of Validate. §9: register RoleService, BindingService, ProjectService, and OrganisationSettingsService; build the access Directory from account, binding, project, and organisation; hand the sudo length and the trusted proxies to login, setup, superadmin, and member. The start check of access rules covers every new service. |
| K-15 | `controlplane/issuer/internal/auth/`, `controlplane/issuer/internal/passkey/` | K-1 | Issuer §7.1: BeginSudo, FinishSudo, and EndSudo through BeginSudo, FindSudoAuthenticator, RenewSudo, and EndSudo of IssuerService; one attempt per passkey response; SUDO_FAILED with one message; the log line `sudo failed` with its cause. §7.2: pass Konfidence-Client-Agent and Konfidence-Client-Address back unchanged as `client` in CreateSession, FinishCodeLogin, and FinishNewAuthenticator. GetSession returns sudo_expire_time. |
| KW-1 | `platforms/web/src/ui/AppShell.tsx`, `platforms/web/src/ui/Navigation.tsx`, `platforms/web/src/ui/UserMenu.tsx`, `platforms/web/src/ui/Breadcrumbs.tsx`, `platforms/web/src/ui/Page.tsx`, `platforms/web/src/ui/ProjectSidebar.tsx`, `platforms/web/src/ui/SettingsLayout.tsx`, `platforms/web/src/ui/FullScreen.tsx`, `platforms/web/src/ui/ProjectSwitcher.tsx`, `platforms/web/src/ui/SudoIndicator.tsx` | none | Web §5b to §5e and §9i: the project layout, the settings layout, the full screen, and the admin shell; the top bar with logo, project switcher, disabled search and approvals, sudo indicator, and avatar; the user menu; the project sidebar of §5d. No component calls the API; each takes its data and actions from its caller. Every layout works from 320 px on. |
| KW-2 | `platforms/web/src/ui/Table.tsx`, `platforms/web/src/ui/RolePicker.tsx`, `platforms/web/src/ui/SudoDialog.tsx`, `platforms/web/src/ui/sudo.tsx`, `platforms/web/src/ui/StaleBanner.tsx`, `platforms/web/src/ui/Dialog.tsx`, `platforms/web/src/ui/EmptyCanvas.tsx`, `platforms/web/src/ui/EmptyState.tsx`, `platforms/web/src/ui/resourceSegment.ts`, `platforms/web/src/ui/apiError.ts` | none | Web §9j: the data table with 25 rows, the range, and the kept tokens for previous; empty states on the canvas. §9g: the role picker with disabled roles and their reason. §9h: the dialog "Confirm it's you" and `sudo.tsx` with a provider and a hook that opens it on SUDO_REQUIRED and repeats the call once; the provider receives begin and finish as functions. §6: format and parse of a resource segment. §9j: the banner "Changed by someone else". `apiError.ts` gains the checks for SUDO_REQUIRED and STALE_ETAG. |
| KW-3 | `platforms/web/src/features/session/session.tsx`, `platforms/web/src/features/session/shell.tsx`, `platforms/web/src/features/session/sudo.tsx`, `platforms/web/src/features/start/start.tsx` | K-1, KW-1, KW-2 | Web §5c, §9d for `/`, §9g, §9h, and §9i. The guards render the top bar: ListProjects in pages of 50 with `text :` for the switcher, "New project" with CreateProject and a request_id, GetMyAccess, and the sudo indicator from sudo_expire_time with EndSudo. `sudo.tsx` feeds BeginSudo and FinishSudo into the provider of ui/sudo.tsx. The user menu shows "Organisation settings" for an Administrator and "Account settings" to /account/overview. The shell sends only its four calls. |
| KW-4 | `platforms/web/src/features/projects/projects.tsx`, `platforms/web/src/features/projects/applications.tsx`, `platforms/web/src/features/projects/general.tsx`, `platforms/web/src/features/projects/inactive.tsx` | K-1, KW-1, KW-2 | Web §6 resource segments, §9d, §9e, and §9i. /<slug> calls GetLandingProject and opens its Applications page, or shows "Select project" or a full screen of D-791. Opening another project calls MarkProjectVisited. General updates name and description with the etag, shows the stale banner, and moves to the new segment after a rename. An old name redirects only after GetProject answered. Inactive pages send nothing. |
| KW-5 | `platforms/web/src/features/members/members.tsx`, `platforms/web/src/features/members/invites.tsx`, `platforms/web/src/features/members/member.tsx`, `platforms/web/src/features/members/roles.tsx`, `platforms/web/src/features/members/people.tsx`, `platforms/web/src/features/members/inviteDialog.tsx` | K-1, KW-1, KW-2 | Web §9e People, §9f, §9g, and §9h. Members and Invites tabs with search and filter, the switch of D-784, the invite dialog with role picker and scope, the member page with roles, sessions, and actions, and the read-only Roles page. Remove, reset, and Administrator changes go through the sudo hook of ui/sudo.tsx. Actions hide by GetMyAccess. |
| KW-6 | `platforms/web/src/features/settings/settings.tsx`, `platforms/web/src/features/settings/account.tsx` | K-1, KW-1, KW-2 | Web §5e and §9i: the settings layout of the organisation with Members, Roles, Sign-in, and Security, where Sign-in and Security are inactive (web §9i). `account.tsx`: /account/overview as an inactive page in the settings layout, with a back link to the organisation the person came from. |
| KW-7 | `platforms/web/src/features/organisations/organisation.tsx` | K-1, KW-2 | Web §9 and §9h: `New reset link` calls CreateResetLink through the sudo hook of ui/sudo.tsx, because member §4 now needs sudo mode. A superadmin confirms with a passkey only. Web §9: `Reset a member` with an address field calls CreateResetLink with `email`, and `not_found` shows at the field (D-811). |
| KW-8 | `platforms/web/src/App.tsx`, `platforms/web/src/routes/`, `platforms/web/src/routeTree.gen.ts`, `platforms/web/src/locales/` | KW-3, KW-4, KW-5, KW-6, KW-7 | Web §5 and §6: one route file per path of the table of §6, with its redirects; /account below the root. Each route renders one feature. Regenerate `routeTree.gen.ts`, and extract the catalogue with lingui. |

The waves run in this order:

1. K-1, K-3, K-4, KW-1, KW-2
2. K-2, K-7, K-15, KW-3, KW-4, KW-5, KW-6, KW-7
3. K-5, K-6, KW-8
4. K-8, K-9, K-11
5. K-10, K-13
6. K-12
7. K-14

11 test groups plus the largest wave of 8 make 19 agents, within the 20 of D-565.
No two tasks share a file or a folder, and no two groups do. A script checked both, and the order of the waves.

### One task owns the schema and every query

K-2 owns every migration, `sqlc.yaml`, each `queries.sql`, each `exports.sql`, and the generated query code.
The brief asked for each `queries.sql` in the task of its capability. The plan deviates for two reasons:

- `sqlc generate` writes every package in one run. It cannot generate one entry of `sqlc.yaml` alone (`sqlc generate --help`, v1.31.1).
- One broken `queries.sql` fails the run for every package. Parallel tasks would break each other.

Plans 04 and 05 used the same split. Open question 2 asks the operator to confirm it.
A capability task that needs another query reports "blocked". The orchestrator then answers as skill section 9 states.

### The database

| File | Content |
| --- | --- |
| `00011_project_create_tables.sql` | the schema `project`, `project.project`, and `project.last_project` of project §4 |
| `00012_binding_add_roles.sql` | `ALTER TYPE binding.role ADD VALUE` for the four roles besides Administrator. Its `Down` does nothing |
| `00013_binding_add_projects.sql` | `project_id`, `version`, the unique `NULLS NOT DISTINCT` in place of the old one, the check, and an index (binding §4) |
| `00014_account_add_invite_scope.sql` | `role`, `project_id`, and `created_by` on `account.link`, `role = 'administrator'` on every earlier invite, and the new check (account §4) |
| `00015_account_add_session_data.sql` | `sudo_until`, `user_agent`, `ip_address`, `last_active_at`, and `version` on `account.session`. `last_login_at` on `account.account` |
| `00016_organisation_add_settings.sql` | `project_owners_invite boolean NOT NULL DEFAULT false` (organisation §4) |
| `00017_request_create_tables.sql` | the schema `request` and `request.request` of request §4 |

- A new enum value works only after the transaction that adds it. So 00012 adds the roles, and 00013 uses none of them.
- The ownership test reads `sqlc.yaml` and every `exports.sql`. It covers the new queries without an edit.

### Contracts between the tests and the code

`access` cannot import `binding` or `project`, because both import `access`. The core hands it a directory instead.

```go
// internal/access (K-7)
type Role string // "administrator", "project_owner", "product_manager", "developer", "viewer"
type Scope struct{ OrganisationID, ProjectID uuid.UUID } // ProjectID is zero on the organisation
type Grant struct {
	Role      Role
	ProjectID uuid.UUID // zero on the organisation
}
// Directory reads what the check needs. The core builds it from account, binding, project, and organisation.
type Directory struct {
	IsMember            func(ctx context.Context, accountID, organisationID uuid.UUID) (bool, error)
	Grants              func(ctx context.Context, accountID, organisationID uuid.UUID) ([]Grant, error)
	ProjectOrganisation func(ctx context.Context, projectID uuid.UUID) (uuid.UUID, error) // ErrScopeNotFound for none
	ProjectOwnersInvite func(ctx context.Context, organisationID uuid.UUID) (bool, error)
}
var ErrScopeNotFound = errors.New("access: no such scope")
func Check(d Directory) connect.Interceptor                           // the rule check of §4, in place of Interceptor
func Allowed(ctx context.Context, permission string, s Scope) error  // not_found or permission_denied as §8
func Holds(ctx context.Context, s Scope, r Role) error              // ROLE_NOT_GRANTABLE as §10
func Permissions(r Role) []string                                   // §6
func RequireSudo(ctx context.Context) error                         // §4.2
func NewRoleService() *RoleService

// internal/project (K-10), besides Find and ForgetMember of project §4
func OrganisationOf(ctx context.Context, r db.Reader, id uuid.UUID) (uuid.UUID, error) // ErrNotFound for none
func NewService(pool *db.Pool, log *slog.Logger) *Service

// internal/binding (K-8), besides the functions of binding §5
func NewService(pool *db.Pool, log *slog.Logger) *Service

// internal/organisation (K-9)
func NewSettingsService(pool *db.Pool, log *slog.Logger) *SettingsService

// internal/login (K-11)
func NewForwarder(c authv1alpha1connect.AuthServiceClient, trusted []netip.Prefix) *Forwarder
func NewIssuerService(pool *db.Pool, keyring *keyring.Client, publicURL *url.URL, sudoLength time.Duration, log *slog.Logger, now func() time.Time) *IssuerService
```

`BindingService` takes these messages and paths. Binding §6 leaves both to the plan.

```proto
message ListBindingsRequest { string organisation_id = 1; string project_id = 2; string filter = 3; int32 page_size = 4; string page_token = 5; bool include_inherited = 6; }
message ListBindingsResponse { repeated Binding bindings = 1; string next_page_token = 2; int32 total_size = 3; }
message CreateBindingRequest { string organisation_id = 1; string project_id = 2; Binding binding = 3; string request_id = 4; } // binding: account_id and role
message CreateBindingResponse { Binding binding = 1; }
message UpdateBindingRequest { string organisation_id = 1; string project_id = 2; Binding binding = 3; google.protobuf.FieldMask update_mask = 4; }
message UpdateBindingResponse { Binding binding = 1; }
message DeleteBindingRequest { string organisation_id = 1; string project_id = 2; string id = 3; string etag = 4; }
message DeleteBindingResponse {}

// ListBindings:  get    /api/v1alpha1/organisations/{organisation_id}/projects/{project_id}/bindings
// CreateBinding: post   /api/v1alpha1/organisations/{organisation_id}/bindings, body "*"
//                and    /api/v1alpha1/organisations/{organisation_id}/projects/{project_id}/bindings
// UpdateBinding: patch  …/bindings/{binding.id}, body "binding", below the organisation and below the project
// DeleteBinding: delete …/bindings/{id}, below the organisation and below the project
// ListBindings carries Permission{project.read, project_id}. The other three carry Member{organisation_id}.
```

G-sudo gives these helpers to every other group of the core. Every other helper carries the prefix of its group.

```go
func (b *browser) roles() accessv1alpha1connect.RoleServiceClient
func (b *browser) bindings() accessv1alpha1connect.BindingServiceClient
func (b *browser) projects() projectv1alpha1connect.ProjectServiceClient
func (b *browser) organisationSettings() organisationv1alpha1connect.OrganisationSettingsServiceClient

// member is a person who joined an organisation with a password, logged in in b.
type member struct {
	b              *browser
	saved          *savedPassword
	accountID      string // acc_…
	organisationID string // org_…
}
func (p *process) organisationWithAdministrator(superadmin *browser, slug, email string) *member
func (p *process) memberWith(by *member, email string, role accessv1alpha1.Role, projectID string) *member // invite, then join
func (b *browser) createProject(organisationID, name string) *projectv1alpha1.Project
func (p *process) expireSudo(b *browser)                // moves sudo_until of the session of b into the past
func (b *browser) confirmWithCode(m *member) error      // BeginSudo and FinishSudo with the next code
func (b *browser) clientHeader(userAgent string)        // sets the User-Agent of every later call
```

- The test issuer passes `Konfidence-Client-Agent` and `Konfidence-Client-Address` back as `client`.
- It serves `BeginSudo`, `FinishSudo`, and `EndSudo` by the rules of issuer §7.1, with simple code of its own.

The web tests and the web tasks share these texts, all from web spec 0.7.0:

| Place | Text |
| --- | --- |
| top bar | `No project`, `Confirmed · <n> min`, `End now`, `New project` |
| user menu | `Organisation settings`, `Account settings` |
| `/<slug>` | `Select project`, `Create the first project of <organisation>`, `Nothing is shared with you yet` |
| Applications | `No applications` |
| forms | `Changed by someone else` |
| sudo dialog | `Confirm it's you` |
| Members | tabs `Members` and `Invites`, `Project owners may add people to their projects`, `Already a member` |
| member page | `Remove`, `Create reset link`, `Log out everywhere` |
| tables | `1–25 of 132` |

### Facts the plan relies on

| Fact | Source |
| --- | --- |
| `task test` runs `go:test` and `web:test`, and no Playwright | `Taskfile.yml`, task `test` |
| `task web:e2e` builds the binary and runs Playwright with its own database | `Taskfile.yml:261` |
| sqlc generates every entry of `sqlc.yaml` in one run | `sqlc generate --help`, v1.31.1 |
| `binding.CreateAdministrator` has two callers, `binding.IsAdministrator` one | `member/invite.go:35`, `member/invite.go:74`, `member/reset.go:38` |
| `account.CreateInvite` has two callers in `organisation` | `organisation/service.go:243`, `organisation/service.go:293` |
| `account.CreateSession` has five callers | `setup/service.go:189`, `member/service.go:308`, `superadmin/service.go:365`, `login/issuerservice.go:137`, `login/passwordlogin.go:230` |
| `binding.role` holds only `administrator` today | `migrations/00009_binding_create_tables.sql` |
| `db.ErrStale` does not exist yet | `grep -rn ErrStale controlplane/core` finds no Go code |
| `publicid` knows only `acc` and `org` | `publicid/publicid.go:18` |

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "projects-and-roles",
  "checkout": "/Users/fkasper/orca/workspaces/konfidence-v2/halfbeak",
  "plan": "/Users/fkasper/orca/workspaces/konfidence-v2/halfbeak/docs/plans/06-projects-and-roles.md",
  "scope": "core",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-e2e",
      "cases": [
        "X-1"
      ],
      "files": [
        "platforms/web/e2e/setup.test.ts"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/project/SPEC.md"
      ]
    },
    {
      "id": "G-access",
      "cases": [
        "A-1",
        "A-2",
        "A-3",
        "A-4",
        "A-5",
        "A-6",
        "A-7",
        "A-8",
        "A-9",
        "A-10",
        "A-11",
        "A-12",
        "A-13",
        "A-14",
        "A-15"
      ],
      "files": [
        "controlplane/core/access_test.go"
      ],
      "specs": [
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/project/SPEC.md",
        "controlplane/core/internal/member/SPEC.md"
      ]
    },
    {
      "id": "G-binding",
      "cases": [
        "B-1",
        "B-2",
        "B-3",
        "B-4",
        "B-5",
        "B-6",
        "B-7",
        "B-8",
        "B-9",
        "B-10",
        "O-1",
        "O-2",
        "O-3",
        "O-4",
        "O-5"
      ],
      "files": [
        "controlplane/core/binding_test.go",
        "controlplane/core/organisation_test.go"
      ],
      "specs": [
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/core/internal/request/SPEC.md"
      ]
    },
    {
      "id": "G-project",
      "cases": [
        "P-1",
        "P-2",
        "P-3",
        "P-4",
        "P-5",
        "P-6",
        "P-7",
        "P-8",
        "P-9",
        "P-10",
        "P-11",
        "P-12",
        "P-13",
        "P-14",
        "R-1",
        "R-2",
        "R-3",
        "R-4",
        "R-5",
        "R-6",
        "R-7",
        "P-15",
        "P-16"
      ],
      "files": [
        "controlplane/core/project_test.go",
        "controlplane/core/request_test.go"
      ],
      "specs": [
        "controlplane/core/internal/project/SPEC.md",
        "controlplane/core/internal/request/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "docs/specs/public-api/SPEC.md",
        "controlplane/core/internal/db/SPEC.md"
      ]
    },
    {
      "id": "G-filter",
      "cases": [
        "F-1",
        "F-2",
        "F-3",
        "F-4",
        "F-5",
        "F-6",
        "F-7",
        "F-8",
        "F-9",
        "F-10",
        "F-11",
        "F-12",
        "F-13",
        "F-14"
      ],
      "files": [
        "controlplane/core/internal/listfilter/listfilter_suite_test.go",
        "controlplane/core/internal/listfilter/listfilter_test.go",
        "controlplane/core/filter_test.go"
      ],
      "specs": [
        "controlplane/core/internal/listfilter/SPEC.md",
        "docs/specs/public-api/SPEC.md",
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/project/SPEC.md"
      ]
    },
    {
      "id": "G-members",
      "cases": [
        "M-1",
        "M-2",
        "M-3",
        "M-4",
        "M-5",
        "M-6",
        "M-7",
        "M-8",
        "M-9",
        "M-10",
        "M-11",
        "M-12",
        "M-13",
        "M-14",
        "M-15",
        "M-16",
        "M-17",
        "M-18",
        "M-19",
        "M-20",
        "M-21",
        "M-22",
        "M-23",
        "M-24",
        "AC-3",
        "AC-4",
        "AC-5",
        "AC-6",
        "I-9",
        "M-25",
        "M-26"
      ],
      "files": [
        "controlplane/core/members_test.go",
        "controlplane/core/invites_test.go",
        "controlplane/core/invite_test.go",
        "controlplane/core/memberreset_test.go"
      ],
      "specs": [
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/issuer/SPEC.md"
      ]
    },
    {
      "id": "G-sudo",
      "cases": [
        "L-1",
        "L-2",
        "L-3",
        "L-4",
        "L-5",
        "L-6",
        "L-7",
        "L-8",
        "L-9",
        "L-10",
        "AC-1",
        "AC-2",
        "I-1",
        "I-7",
        "IA-1",
        "C-1",
        "C-2"
      ],
      "files": [
        "controlplane/core/helpers_test.go",
        "controlplane/core/issuer_test.go",
        "controlplane/core/export_test.go",
        "controlplane/core/login_test.go",
        "controlplane/core/sudo_test.go",
        "controlplane/core/session_test.go",
        "controlplane/core/start_test.go"
      ],
      "specs": [
        "controlplane/core/internal/login/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/issuer/SPEC.md",
        "controlplane/core/SPEC.md"
      ]
    },
    {
      "id": "G-issuer",
      "cases": [
        "I-2",
        "I-3",
        "I-4",
        "I-5",
        "I-6",
        "I-8"
      ],
      "files": [
        "controlplane/issuer/login_test.go",
        "controlplane/issuer/sudo_test.go"
      ],
      "specs": [
        "controlplane/issuer/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ]
    },
    {
      "id": "G-web-landing",
      "cases": [
        "W-1",
        "W-2",
        "W-3",
        "W-4",
        "W-5"
      ],
      "files": [
        "platforms/web/src/App.test.tsx",
        "platforms/web/src/features/login/login.test.tsx",
        "platforms/web/src/features/invite/invite.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/project/SPEC.md"
      ]
    },
    {
      "id": "G-web-project",
      "cases": [
        "W-6",
        "W-7",
        "W-8",
        "W-9",
        "W-10",
        "W-11"
      ],
      "files": [
        "platforms/web/src/ui/AppShell.test.tsx",
        "platforms/web/src/features/session/shell.test.tsx",
        "platforms/web/src/features/projects/projects.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/project/SPEC.md",
        "controlplane/core/internal/access/SPEC.md"
      ]
    },
    {
      "id": "G-web-members",
      "cases": [
        "W-12",
        "W-13",
        "W-14",
        "W-15",
        "W-16",
        "W-17",
        "W-18",
        "W-19",
        "W-20",
        "W-21",
        "W-22"
      ],
      "files": [
        "platforms/web/src/features/members/members.test.tsx",
        "platforms/web/src/features/members/people.test.tsx",
        "platforms/web/src/features/organisations/organisations.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/access/SPEC.md"
      ]
    }
  ],
  "tasks": [
    {
      "id": "K-1",
      "files": [
        "proto/konfidence/",
        "api/konfidence/",
        "platforms/kden-api/src/",
        "controlplane/core/internal/apidoc/openapi.json"
      ],
      "dependsOn": [],
      "specs": [
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/project/SPEC.md",
        "controlplane/issuer/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "Every protobuf message, method, enum value, access rule, and HTTP annotation of access §4, §5, and §9.1; binding §6 and §6.1; member §4; organisation §7; project §5; issuer §7.1 with `Session.sudo_expire_time`; internal API §7b; and public API §6 and §10 (`SUDO_REQUIRED`). New files: `access/v1alpha1/role_service.proto`, `access/v1alpha1/binding_service.proto`, `organisation/v1alpha1/organisation_settings_service.proto`, and `project/v1alpha1/project_service.proto`. BindingService takes the messages and paths of \"Contracts\" in the plan. Run task generate. Hand-written Go does not compile until its own task runs, so check only `buf lint` and the generated packages. Member §4: `CreateResetLinkRequest` holds a oneof of `account_id` and `email`, with a second HTTP binding for the address (D-811)."
    },
    {
      "id": "K-2",
      "files": [
        "controlplane/core/migrations/",
        "controlplane/core/sqlc.yaml",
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
        "controlplane/core/internal/binding/exports.sql",
        "controlplane/core/internal/project/queries.sql",
        "controlplane/core/internal/project/queries.sql.go",
        "controlplane/core/internal/project/queries_db.go",
        "controlplane/core/internal/project/queries_models.go",
        "controlplane/core/internal/project/exports.sql",
        "controlplane/core/internal/request/queries.sql",
        "controlplane/core/internal/request/queries.sql.go",
        "controlplane/core/internal/request/queries_db.go",
        "controlplane/core/internal/request/queries_models.go"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/core/internal/db/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/project/SPEC.md",
        "controlplane/core/internal/request/SPEC.md",
        "controlplane/core/internal/listfilter/SPEC.md"
      ],
      "rules": "The seven migrations of \"The database\" in the plan. Two new entries in sqlc.yaml for project and request, with the options of the others. One query per statement that account §6 to §9, binding §4 and §5, organisation §3 and §4, project §4, §6, and §9, and request §4 and §5 need. Filters follow listfilter §6: one text[] argument per field, `= ALL` for values, `LIKE ALL` with `lower` on both sides for patterns. Lists of IDs use `= ANY` (db §7). Exports as account §3, binding §3, organisation §3, and project §3; request exports nothing. Run task generate after K-1, so its proto output stays unchanged. Hand-written Go does not compile until its own task runs, so check only that sqlc and goose accept the files. Write every query that a capability task of this plan needs, also the People list, the read of a stored binding, and the insert and versioned update of a project (binding §6, project §3 and §7). A capability task reports blocked only for a query that no spec names."
    },
    {
      "id": "K-3",
      "files": [
        "controlplane/core/internal/db/db.go",
        "controlplane/core/internal/publicid/publicid.go"
      ],
      "dependsOn": [],
      "specs": [
        "controlplane/core/internal/db/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "db §4: `var ErrStale = errors.New(\"db: stale version\")` (D-611, db §4). public API §6: the kinds `Project` (`prj`), `Binding` (`bnd`), and `Invite` (`inv`)."
    },
    {
      "id": "K-4",
      "files": [
        "controlplane/core/internal/listfilter/listfilter.go"
      ],
      "dependsOn": [],
      "specs": [
        "controlplane/core/internal/listfilter/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "The whole listfilter spec, §3 to §6, with the exact Go API of §5. Errors through internal/apierror: invalid_argument, INVALID_REQUEST, one BadRequest violation on `filter` with the byte offset and no value."
    },
    {
      "id": "K-5",
      "files": [
        "controlplane/core/internal/request/request.go"
      ],
      "dependsOn": [
        "K-2"
      ],
      "specs": [
        "controlplane/core/internal/request/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "The whole request spec, §3 to §7, with the exact Go API of §5. The advisory lock hashes a `request` prefix and the three parts of the key. Errors through internal/apierror."
    },
    {
      "id": "K-6",
      "files": [
        "controlplane/core/internal/account/account.go",
        "controlplane/core/internal/account/link.go",
        "controlplane/core/internal/account/invite.go",
        "controlplane/core/internal/account/member.go",
        "controlplane/core/internal/account/session.go"
      ],
      "dependsOn": [
        "K-2",
        "K-3"
      ],
      "specs": [
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/db/SPEC.md",
        "controlplane/core/internal/member/SPEC.md"
      ],
      "rules": "Account §6 to §9 for every new and changed function, with the exact signatures of §6: CreateInvite with Invite, FindInvite, ListInvites, and EndInvite (§7, §7a) in invite.go; FindLink returns Role, ProjectID, and CreatedBy; DeleteMembership, CountMemberships, FindMembership, and ListMembers (§9); CreateSession with NewSession, TouchSession, RenewSudo, EndSudo, ListSessions, and EndSessions (§8b, §8f). CreateMembership also ends every live member_reset link of the account (account §9, D-809). Leave every other function as it is."
    },
    {
      "id": "K-7",
      "files": [
        "controlplane/core/internal/access/access.go",
        "controlplane/core/internal/access/authenticate.go",
        "controlplane/core/internal/access/internal.go",
        "controlplane/core/internal/access/methods.go",
        "controlplane/core/internal/access/allowed.go",
        "controlplane/core/internal/access/sudo.go",
        "controlplane/core/internal/access/roles.go",
        "controlplane/core/internal/access/roleservice.go"
      ],
      "dependsOn": [
        "K-1",
        "K-3"
      ],
      "specs": [
        "controlplane/core/internal/access/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "Access §3 to §10 and §14, with the Go API of \"Contracts\" in the plan. The interceptor checks Permission and Member rules on the scope chain of §7 through the Directory; a scope_field may be a dotted path. Caller gains SessionID and SudoUntil (§4.1); RequireSudo of §4.2; the role table of §6 in roles.go; Allowed and Holds for handlers (§4, §10); RoleService of §9.1. The table of §14 lets the issuer call the four sudo methods. The start still refuses a method without a rule or with an empty permission name."
    },
    {
      "id": "K-8",
      "files": [
        "controlplane/core/internal/binding/binding.go",
        "controlplane/core/internal/binding/service.go"
      ],
      "dependsOn": [
        "K-2",
        "K-4",
        "K-5",
        "K-7"
      ],
      "specs": [
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/core/internal/request/SPEC.md",
        "controlplane/core/internal/listfilter/SPEC.md",
        "controlplane/core/internal/db/SPEC.md"
      ],
      "rules": "Binding §3 to §6.1. The six functions of §5 replace CreateAdministrator and IsAdministrator, which go (D-773). BindingService with the messages of \"Contracts\": CreateBinding inside request.Do; the check order of §6; RequireSudo for every Administrator change; a project_id in the path that differs from the stored binding answers not_found. ListBindings parses `filter` with listfilter (`text :`, `role =`), binds it into the page token, and marks inherited bindings."
    },
    {
      "id": "K-9",
      "files": [
        "controlplane/core/internal/organisation/organisation.go",
        "controlplane/core/internal/organisation/service.go",
        "controlplane/core/internal/organisation/settings.go",
        "controlplane/core/internal/organisation/slug.go"
      ],
      "dependsOn": [
        "K-2",
        "K-3",
        "K-6",
        "K-7"
      ],
      "specs": [
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/access/SPEC.md"
      ],
      "rules": "Organisation §3: FindSettings. §6: account.CreateInvite with an Invite of the role administrator on the organisation and no CreatedBy; the administrators come from the binding of the role administrator without a project. §7: OrganisationSettingsService in settings.go, with the etag, the mask `project_owners_invite`, db.ErrStale as STALE_ETAG, and its log line. Organisation §5: add `account` to the reserved slugs in `slug.go`."
    },
    {
      "id": "K-10",
      "files": [
        "controlplane/core/internal/project/project.go",
        "controlplane/core/internal/project/service.go"
      ],
      "dependsOn": [
        "K-2",
        "K-4",
        "K-5",
        "K-7",
        "K-8"
      ],
      "specs": [
        "controlplane/core/internal/project/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/core/internal/request/SPEC.md",
        "controlplane/core/internal/listfilter/SPEC.md"
      ],
      "rules": "The whole project spec, §3 to §9: Find, ForgetMember, and OrganisationOf of \"Contracts\" in project.go; ProjectService in service.go. Readable projects come from binding.ForCaller and the role table of access. CreateProject runs its insert inside request.Do. UpdateProject takes the etag and the mask. GetLandingProject writes nothing."
    },
    {
      "id": "K-11",
      "files": [
        "controlplane/core/internal/login/sessions.go",
        "controlplane/core/internal/login/forward.go",
        "controlplane/core/internal/login/issuerservice.go",
        "controlplane/core/internal/login/passwordlogin.go",
        "controlplane/core/internal/login/client.go",
        "controlplane/core/internal/login/sudo.go"
      ],
      "dependsOn": [
        "K-6",
        "K-7"
      ],
      "specs": [
        "controlplane/core/internal/login/SPEC.md",
        "docs/specs/internal-api/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/issuer/SPEC.md"
      ],
      "rules": "Login §3, §4, §4.3, §5, §5.2, and §6, and internal API §7b. client.go holds Client and ClientOf. The forwarder builds Konfidence-Client-Agent and Konfidence-Client-Address itself, drops those headers of the client, and forwards BeginSudo, FinishSudo, and EndSudo. CreateSession, FinishCodeLogin, and FinishNewAuthenticator store the client data and start sudo mode. sudo.go holds the four sudo methods of IssuerService. FindCaller fills SessionID and SudoUntil and touches the session."
    },
    {
      "id": "K-12",
      "files": [
        "controlplane/core/internal/member/service.go",
        "controlplane/core/internal/member/invite.go",
        "controlplane/core/internal/member/reset.go",
        "controlplane/core/internal/member/passkey.go",
        "controlplane/core/internal/member/password.go",
        "controlplane/core/internal/member/members.go",
        "controlplane/core/internal/member/invites.go"
      ],
      "dependsOn": [
        "K-4",
        "K-6",
        "K-8",
        "K-9",
        "K-10",
        "K-11"
      ],
      "specs": [
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/account/SPEC.md",
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/core/internal/organisation/SPEC.md",
        "controlplane/core/internal/project/SPEC.md",
        "controlplane/core/internal/listfilter/SPEC.md",
        "controlplane/core/internal/login/SPEC.md"
      ],
      "rules": "The whole member spec, §3 to §7. invite.go and service.go write the binding of the invite through binding.Create, in place of binding.CreateAdministrator. reset.go: CreateResetLink accepts any member of the organisation and calls RequireSudo, in place of binding.IsAdministrator. members.go holds ListMembers, GetMember, RemoveMember, EndMemberSessions, and CreateMemberResetLink; invites.go holds CreateInvite, ListInvites, RenewInvite, and EndInvite. RemoveMember calls project.ForgetMember after binding.DeleteForMember (member §6b). Sessions start through account.CreateSession with the client data of login.ClientOf. `reset.go` also finds the member of CreateResetLink by `email` with `lower(email)` (member §4, D-811)."
    },
    {
      "id": "K-13",
      "files": [
        "controlplane/core/internal/setup/service.go",
        "controlplane/core/internal/superadmin/service.go"
      ],
      "dependsOn": [
        "K-6",
        "K-11"
      ],
      "specs": [
        "controlplane/core/internal/login/SPEC.md",
        "controlplane/core/internal/account/SPEC.md"
      ],
      "rules": "Login §5 and §5.2: setup and superadmin create their session through account.CreateSession with NewSession, the client data of login.ClientOf, and the sudo length. Their constructors take the sudo length and the trusted proxies."
    },
    {
      "id": "K-14",
      "files": [
        "controlplane/core/core.go",
        "controlplane/core/config.go"
      ],
      "dependsOn": [
        "K-12",
        "K-13",
        "K-15"
      ],
      "specs": [
        "controlplane/core/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/core/internal/login/SPEC.md"
      ],
      "rules": "Core §7: the keys core.sudo.length (5m to 12h, default 1h) and core.http.trustedProxies, with the refusals of Validate. §9: register RoleService, BindingService, ProjectService, and OrganisationSettingsService; build the access Directory from account, binding, project, and organisation; hand the sudo length and the trusted proxies to login, setup, superadmin, and member. The start check of access rules covers every new service."
    },
    {
      "id": "K-15",
      "files": [
        "controlplane/issuer/internal/auth/",
        "controlplane/issuer/internal/passkey/"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/issuer/SPEC.md",
        "docs/specs/internal-api/SPEC.md"
      ],
      "rules": "Issuer §7.1: BeginSudo, FinishSudo, and EndSudo through BeginSudo, FindSudoAuthenticator, RenewSudo, and EndSudo of IssuerService; one attempt per passkey response; SUDO_FAILED with one message; the log line `sudo failed` with its cause. §7.2: pass Konfidence-Client-Agent and Konfidence-Client-Address back unchanged as `client` in CreateSession, FinishCodeLogin, and FinishNewAuthenticator. GetSession returns sudo_expire_time."
    },
    {
      "id": "KW-1",
      "files": [
        "platforms/web/src/ui/AppShell.tsx",
        "platforms/web/src/ui/Navigation.tsx",
        "platforms/web/src/ui/UserMenu.tsx",
        "platforms/web/src/ui/Breadcrumbs.tsx",
        "platforms/web/src/ui/Page.tsx",
        "platforms/web/src/ui/ProjectSidebar.tsx",
        "platforms/web/src/ui/SettingsLayout.tsx",
        "platforms/web/src/ui/FullScreen.tsx",
        "platforms/web/src/ui/ProjectSwitcher.tsx",
        "platforms/web/src/ui/SudoIndicator.tsx"
      ],
      "dependsOn": [],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "Web §5b to §5e and §9i: the project layout, the settings layout, the full screen, and the admin shell; the top bar with logo, project switcher, disabled search and approvals, sudo indicator, and avatar; the user menu; the project sidebar of §5d. No component calls the API; each takes its data and actions from its caller. Every layout works from 320 px on."
    },
    {
      "id": "KW-2",
      "files": [
        "platforms/web/src/ui/Table.tsx",
        "platforms/web/src/ui/RolePicker.tsx",
        "platforms/web/src/ui/SudoDialog.tsx",
        "platforms/web/src/ui/sudo.tsx",
        "platforms/web/src/ui/StaleBanner.tsx",
        "platforms/web/src/ui/Dialog.tsx",
        "platforms/web/src/ui/EmptyCanvas.tsx",
        "platforms/web/src/ui/EmptyState.tsx",
        "platforms/web/src/ui/resourceSegment.ts",
        "platforms/web/src/ui/apiError.ts"
      ],
      "dependsOn": [],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "Web §9j: the data table with 25 rows, the range, and the kept tokens for previous; empty states on the canvas. §9g: the role picker with disabled roles and their reason. §9h: the dialog \"Confirm it's you\" and sudo.tsx with a provider and a hook that opens it on SUDO_REQUIRED and repeats the call once; the provider receives begin and finish as functions. §6: format and parse of a resource segment. §9j: the banner \"Changed by someone else\". apiError.ts gains the checks for SUDO_REQUIRED and STALE_ETAG."
    },
    {
      "id": "KW-3",
      "files": [
        "platforms/web/src/features/session/session.tsx",
        "platforms/web/src/features/session/shell.tsx",
        "platforms/web/src/features/session/sudo.tsx",
        "platforms/web/src/features/start/start.tsx"
      ],
      "dependsOn": [
        "K-1",
        "KW-1",
        "KW-2"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/access/SPEC.md",
        "controlplane/core/internal/project/SPEC.md",
        "controlplane/issuer/SPEC.md"
      ],
      "rules": "Web §5c, §9d for `/`, §9g, §9h, and §9i. The guards render the top bar: ListProjects in pages of 50 with `text :` for the switcher, \"New project\" with CreateProject and a request_id, GetMyAccess, and the sudo indicator from sudo_expire_time with EndSudo. sudo.tsx feeds BeginSudo and FinishSudo into the provider of ui/sudo.tsx. The user menu shows \"Organisation settings\" for an Administrator and \"Account settings\" to /account/overview. The shell sends only its four calls."
    },
    {
      "id": "KW-4",
      "files": [
        "platforms/web/src/features/projects/projects.tsx",
        "platforms/web/src/features/projects/applications.tsx",
        "platforms/web/src/features/projects/general.tsx",
        "platforms/web/src/features/projects/inactive.tsx"
      ],
      "dependsOn": [
        "K-1",
        "KW-1",
        "KW-2"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/project/SPEC.md"
      ],
      "rules": "Web §6 resource segments, §9d, §9e, and §9i. /<slug> calls GetLandingProject and opens its Applications page, or shows \"Select project\" or a full screen of D-791. Opening another project calls MarkProjectVisited. General updates name and description with the etag, shows the stale banner, and moves to the new segment after a rename. An old name redirects only after GetProject answered. Inactive pages send nothing."
    },
    {
      "id": "KW-5",
      "files": [
        "platforms/web/src/features/members/members.tsx",
        "platforms/web/src/features/members/invites.tsx",
        "platforms/web/src/features/members/member.tsx",
        "platforms/web/src/features/members/roles.tsx",
        "platforms/web/src/features/members/people.tsx",
        "platforms/web/src/features/members/inviteDialog.tsx"
      ],
      "dependsOn": [
        "K-1",
        "KW-1",
        "KW-2"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/member/SPEC.md",
        "controlplane/core/internal/binding/SPEC.md",
        "controlplane/core/internal/access/SPEC.md"
      ],
      "rules": "Web §9e People, §9f, §9g, and §9h. Members and Invites tabs with search and filter, the switch of D-784, the invite dialog with role picker and scope, the member page with roles, sessions, and actions, and the read-only Roles page. Remove, reset, and Administrator changes go through the sudo hook of ui/sudo.tsx. Actions hide by GetMyAccess."
    },
    {
      "id": "KW-6",
      "files": [
        "platforms/web/src/features/settings/settings.tsx",
        "platforms/web/src/features/settings/account.tsx"
      ],
      "dependsOn": [
        "K-1",
        "KW-1",
        "KW-2"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "Web §5e and §9i: the settings layout of the organisation with Members, Roles, Sign-in, and Security, where Sign-in and Security are inactive (web §9i). account.tsx: /account/overview as an inactive page in the settings layout, with a back link to the organisation the person came from."
    },
    {
      "id": "KW-7",
      "files": [
        "platforms/web/src/features/organisations/organisation.tsx"
      ],
      "dependsOn": [
        "K-1",
        "KW-2"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/member/SPEC.md"
      ],
      "rules": "Web §9 and §9h: `New reset link` calls CreateResetLink through the sudo hook of ui/sudo.tsx, because member §4 now needs sudo mode. A superadmin confirms with a passkey only. Web §9: `Reset a member` with an address field calls CreateResetLink with `email`, and `not_found` shows at the field (D-811)."
    },
    {
      "id": "KW-8",
      "files": [
        "platforms/web/src/App.tsx",
        "platforms/web/src/routes/",
        "platforms/web/src/routeTree.gen.ts",
        "platforms/web/src/locales/"
      ],
      "dependsOn": [
        "KW-3",
        "KW-4",
        "KW-5",
        "KW-6",
        "KW-7"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "Web §5 and §6: one route file per path of the table of §6, with its redirects; /account below the root. Each route renders one feature. Regenerate routeTree.gen.ts, and extract the catalogue with lingui."
    }
  ]
}
```

## Open questions

Gate A answered every open question on 2026-12-18. D-811 adds "Reset a member" to this slice.
K-2 owns every query. Figma frames P5 and T14 are compared at gate B.
