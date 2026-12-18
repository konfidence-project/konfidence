# Web UI specification

**Version:** 0.6.0 · **Status:** draft · **Decisions:** D-083, D-084, D-101, D-102, D-142, D-161, D-162, D-165. Also D-386–D-413, D-574, D-604, D-606, D-607, D-612, D-618 to D-629. Also D-632 to D-641, D-645 to D-650, D-657. Also D-670, D-672, D-676, D-677, D-679 to D-687
**Implementation plan:** `docs/plans/05-member-login.md`

The web UI is the browser client of the control plane. It covers the setup, login, invites, organisations, and the sign-in settings in this version.
Engineers and AI agents read this spec before they add a route, a feature, a component, or a test.
The folder `platforms/web` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `platforms/web`.
"The API" means the public API of the core, served through connect-go on the same origin (D-165).

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Route | One file under `src/routes/` that maps a URL to a page (D-402). |
| Feature | One folder under `src/features/` that holds the screens and logic of one area, such as `login`. |
| Organisation slug | The short name of an organisation that starts every path after login (D-402). |
| Session | The login of a person in the browser, held in a cookie that the identity service sets. |
| Sign-in settings | The settings page of an organisation for login methods, domains, the identity provider, and sessions. |
| Qualified administrator | An administrator with a password and a second factor (D-397, D-410). |
| Translation catalogue | The file that holds every string a person reads (D-407). |

## 3. The browser talks only to the API, and the identity service sets the session

```text
browser (platforms/web)
  │ Connect calls, same origin, session cookie
  ▼
core, public port ──► identity service: discovery, password, second factor, passkey
  │                          │ SAML and OIDC callbacks, kden authorisation (D-408)
  │                          ▼
  │                   identity provider of the organisation (SAML or OIDC, D-396)
  ▼
other services of the core
```

The UI never holds a token. The identity service sets the session cookie, and the browser sends it with every call.

## 4. The UI uses one library per concern

| Concern | Library | Decision |
| --- | --- | --- |
| Rendering | React 19, in the browser only, with the React Compiler and Strict Mode | D-161, D-412 |
| Fonts | Inter and Roboto Mono, from the Fontsource packages | D-623 |
| Build and dev server | Vite 8 | D-161 |
| Routing | TanStack Router 1, file-based routes | D-402 |
| API calls | connect-es 2 and connect-query 2 on TanStack Query 5 | D-162, D-165 |
| Components | React Aria Components 1 | D-403 |
| Styling | Tailwind 4, themed with the Figma tokens | D-084, D-404 |
| Forms | TanStack Form 1 | D-405 |
| QR codes | `uqr` 0.1.3, drawn as SVG in the page | D-687 |
| Translation catalogue | Lingui 6, compiled at build time | D-407, D-413 |
| Lint and format | ESLint 10 with `eslint-plugin-react-hooks` 7 and `@babel/eslint-parser` 8, and Prettier 3 | D-406, D-624 |
| Tests | Vitest 5, Playwright for flows | TC-53, D-619 |

- The implementation MUST NOT add a second library for a concern in this table.
- Component tests find elements through small helpers of their own, by role and accessible name. They need no Testing Library (D-619).
- P2 adds TanStack Router, TanStack Form, connect-query with connect-es and TanStack Query, Lingui, React Aria Components, and Tailwind (D-606).
- P2 also adds `protovalidate-es`, because public API spec §11 requires it for every form.
- `pnpm-lock.yaml` MUST pin every version. pnpm resolves no release younger than 7 days (TC-03).
- The implementation MUST call the API only through clients that buf generates into `platforms/kden-api`.
- The implementation MUST NOT call `fetch` for the API.

## 5. Routes stay thin, and features hold the logic

```text
platforms/web/
  src/
    main.tsx               Connect transport, Strict Mode
    App.tsx                router, query client, translations
    routes/                one file per URL (D-402)
    features/<area>/       screens, hooks, and forms of one area
    ui/                    shared components and both layouts, on React Aria (D-403)
    tokens/                figma.json, and theme.css generated from it (D-404, D-622)
    locales/en/            translation catalogue (D-407)
  public/                  theme.js and the favicon, served unchanged
  scripts/                 generator of theme.css
  e2e/                     Playwright flows
```

- A route MUST only load its data and render the screen of one feature.
- A feature MUST NOT import from another feature. Shared code moves to `ui/`.
- A component in `ui/` MUST NOT call the API, and MUST NOT know a route. It takes links and actions from its caller.
- Every string that a person reads MUST come from the translation catalogue (D-407).

## 5a. The theme comes from the Figma tokens

```text
Figma variables ── export at gate B ──► figma.json ── task web:tokens ──► theme.css ──► Tailwind classes
localStorage ── /theme.js, before the first paint ──► data-theme on <html> ──► light or dark values
```

- `figma.json` MUST hold the primitives, the semantic colours in both modes, the spacing, the radii, the text styles, and the shadows.
- `task web:tokens` MUST write `theme.css` from `figma.json` alone, and the same input MUST give the same file.
- The generator MUST fail on a reference to an unknown primitive and on a colour without both modes.
- `theme.css` MUST remove the default colours, fonts, text sizes, radii, and shadows of Tailwind.
- A component MUST use only classes of `theme.css` for colours, text, radii, and shadows. It MUST NOT hold a raw colour or a `dark:` class.
- Each semantic colour MUST carry its light and its dark value in one variable.
- Contrast below WCAG 2.2 AA MUST NOT fail the build (D-629).

| Choice | Stored under `konfidence.theme` | Page |
| --- | --- | --- |
| System, the default | nothing | follows the system, also when it changes |
| Light | `light` | light |
| Dark | `dark` | dark |

- The choice MUST live in the `localStorage` of the browser and MUST survive a reload (D-621).
- `index.html` MUST load `/theme.js` as a blocking script before the styles. The page then never paints the wrong theme first.
- Any other stored value, and a storage that the browser blocks, MUST count as System.
- The user menu MUST hold the only theme choice. The pages before login offer none.
- The UI MUST load its fonts from its own origin. It MUST work without a request to another host (D-623).
- The build MUST ship the licence text of each font under `/licenses/`.

## 5b. Two layouts hold every page

| Layout | Pages | Parts |
| --- | --- | --- |
| Entry layout | `/setup`, `/reset`, `/invite`, and the login pages | brand panel with the logo, and the content beside it (D-625) |
| App shell | every page after login | top bar, navigation, breadcrumbs, content, and user menu (D-626) |

- Every page MUST work from 320 px on, without scrolling sideways.
- Below 1024 px, the brand panel MUST become a strip with the logo above the content.
- Below 1024 px, the navigation MUST open from a button in the top bar. Escape MUST close it.
- The navigation MUST end with the entry "Settings" at its bottom (D-083).
- A superadmin MUST see the group "Installation" with the entry "Organisations" (D-640).
- A member MUST see the group "Deliver", with "Projects" until applications exist (D-640).
- A settings page MUST show its own navigation: a link back, the title "Settings", and its pages.
- The user menu MUST hold the name of the person, the organisations, the theme, and the logout.
- The shell MUST show only entries that its caller passes. It MUST NOT hold sample data.

## 6. Every path starts with the organisation or with admin

| Path | Page | Decision |
| --- | --- | --- |
| `/` | Leads to `/setup`, `/login`, `/admin/organisations`, or `/<slug>`. With several organisations, a member picks one here | D-606, D-632, D-681 |
| `/setup#<token>` | Setup of the first superadmin, and the form of a further one | D-606, D-647 |
| `/reset#<token>` | A new passkey for a superadmin, or a new login for a member | D-605, D-679 |
| `/invite#<token>` | Joining an organisation | D-568, D-676 |
| `/login` | Login, e-mail first, for superadmins too | D-386, D-607 |
| `/<slug>/login` | Login of one organisation | D-388 |
| `/<slug>` | The projects of the organisation | D-687 |
| `/<slug>/settings` | The settings of the organisation | D-687 |
| `/<slug>/…` | Pages of one organisation | D-402 |
| `/<slug>/settings/sign-in` | Sign-in settings | D-101, D-401 |
| `/<slug>/<area>/<name>-<id>` | One resource of an organisation, such as a project | D-638 |
| `/admin/organisations` | Organisations of the installation | D-393 |
| `/admin/organisations/new` | Form for a new organisation | D-635 |
| `/admin/organisations/<slug>` | One organisation from the outside | D-393 |
| `/admin/settings/superadmins` | Superadmins of the installation | D-647 |

- `/admin/settings` MUST lead to `/admin/settings/superadmins`.
- The first path segment of every page without a slug MUST be a reserved slug (organisation spec §5, D-637).

A link to a resource follows these rules from the first resource page on (D-638, D-639):

- The ID at the end of the last segment MUST find the resource. It is the base32 form of the ID without its prefix.
- A URL with an old name MUST change to the current name, and only after the API answered the read.
- A resource of another organisation than `<slug>` MUST show the same page as a missing one.

These rules hold for every page:

- Every page after login MUST show breadcrumbs from its root to itself (D-102).
- Pages before login, such as `/setup` and `/login`, need no breadcrumbs (D-619).
- The user menu MUST be the only place to switch the organisation (D-083).
- A settings page MUST be a full page, with sections on the left and controls on the right (D-101).
- A person without a membership MUST see a page that names no detail of the organisation (D-047).
- An unknown slug, a slug of another organisation, and `/admin/…` for a member MUST show that same page.

| The page does not exist | Text | Button |
| --- | --- | --- |
| for a member, outside their organisations | `This page does not exist` and `Or you have no access to it.` | `Go to your organisation` |
| for a member, below their organisation | the same, and `Ask an administrator of <organisation>.` | `Go to projects` |
| for a superadmin | `This page does not exist` and `Or you have no access to it.` | `Go to organisations` |

- The first and the last row MUST show no breadcrumbs, because a breadcrumb would name the organisation.

## 7. The login page asks for the e-mail address first

```text
/login ── e-mail ──► Discover(e-mail)
                       ├─ single sign-on ──► identity service ──► provider ──► callback ──► cookie ──► return path
                       └─ password ──► password field fades in ──► second factor ──► cookie ──► return path
passkey ── autofill on the e-mail field ──► cookie ──► return path
```

- The page MUST show only the e-mail field first (D-386).
- The page MUST fade in the password field when discovery answers with password.
- The fade MUST become instant when the browser asks for reduced motion.
- The page MUST redirect to the identity service when discovery answers with single sign-on.
- Discovery MUST answer only from the verified domain of the address, never from a user record (D-386).
- `/<slug>/login` MUST skip the e-mail step for an organisation with single sign-on (D-388).
- The e-mail field MUST offer passkey autofill (D-389).
- The e-mail step MUST also show a button that starts the passkey login (D-628).
- Every failed login MUST show the same message, whatever failed (D-627).
- The wait after failed attempts MUST look the same for a known and an unknown address (D-627).
- A password login MUST ask for the second factor before it creates a session (D-389).
- After login, the page MUST open the return path only if it is a path on the same origin.
- Without a return path, a superadmin MUST land on `/admin/organisations`, and a member where `/` leads (D-681).
- `kden login` MUST end on the same login page (D-142, D-408).
- An answer `unauthenticated` from the API MUST open the login page with the current path as return path.
- An organisation with single sign-on MUST send a person with a password session to its provider on entry (D-387).
- A superadmin MUST log in on this page with a passkey. No login page of its own exists for superadmins (D-607).

### 7.1 Version 0.6.0 logs in with a passkey, or with a password and a second factor

```text
e-mail ── Continue, no call ──► password ── LoginPassword ──► code ── VerifyCode ──► landing
                                                               └─ recovery code ── UseRecoveryCode
                                                                    └─► new authenticator ── ConfirmAuthenticator ──► recovery codes ──► landing
```

- The page MUST show the e-mail field, `Continue`, and `Use a passkey`, as drafted (D-650).
- `Continue` MUST show the password field without a call (D-685). The page then shows the address and `Use another address`.
- The code step MUST offer `Use a recovery code`, and the recovery step `Use your authenticator app`.
- After a recovery code, the page MUST show the authenticator step and the recovery codes of section 9c.
- The password, the codes, and the challenge MUST live in the memory of the page only.

| Answer | The page shows |
| --- | --- |
| `LOGIN_FAILED` | `Login failed. Try again.` on the same step, with an empty password or code field |
| `LOGIN_DELAYED` | `Too many attempts. Try again in <n> seconds.`, counts down, and disables the button until then |
| `LOGIN_BUSY` | `Too many logins right now. Try again.` |
| `LOGIN_EXPIRED` | the e-mail step with `The login took too long. Start again.` |
| `NEW_AUTHENTICATOR_CODE_INVALID` | `This code is not valid. Enter the code that the app shows now.`, with the same key |

The passkey works in two ways (D-686):

- The e-mail field MUST offer passkey autofill where the browser supports it.
- The page MUST call `BeginPasskey` when it opens, and again every 4 minutes while its tab is visible.
- A tab that turns visible again after 4 minutes MUST fetch a new challenge at once.
- `Use a passkey` MUST end the waiting autofill first. An ended autofill MUST show no error.
- `Use a passkey` MUST call `BeginPasskey`, `navigator.credentials.get()`, and `FinishPasskey`.
- `FinishPasskey` MUST get the raw ID of the credential in `credential_id`, beside `response_json` (issuer spec §5.2).
- `LOGIN_FAILED` and a closed passkey dialog MUST show `Login failed. Try again.`
- A browser without `PublicKeyCredential` MUST show that it cannot use a passkey, and no button for it.
- The return path MUST travel in the query parameter `return`. Section 7 states where a person lands without one.
- A person with a live session who opens `/login` MUST land on the same target.
- The user menu MUST call `Logout` and then open `/login`. No data of the session MUST stay in the memory of the page.

## 8. The sign-in settings page changes how an organisation logs in

| Section | Controls | Decision |
| --- | --- | --- |
| Methods | Password, single sign-on, creation of users on first login | D-397, D-398 |
| Domains | Add a domain, show its DNS TXT record, verify it | D-399 |
| Identity provider | SAML metadata, or OIDC issuer and client | D-396 |
| Sessions | Session limit, 12 h by default. Idle limit, off by default | D-391, D-409 |
| Trusted issuers | OIDC issuers that machine callers may present | D-392 |

- Only an administrator of the organisation MUST reach this page.
- The page MUST refuse to turn on single sign-on without a qualified administrator (D-410).
- The refusal MUST name the step that removes it.
- The page MUST NOT offer SCIM in the first release (D-395).

## 9. A superadmin sees organisations from the outside

- A superadmin MUST create organisations on `/admin/organisations` (D-393).
- The list MUST show the name, the administrators, and the status of each organisation. It shows no usage yet (D-641).
- An empty list MUST say "Create the first organisation" and hold the button to the form (D-635).
- The list MUST show every organisation, also beyond one page of the API.
- The page of an organisation MUST show `New reset link` beside an active administrator, and call `CreateResetLink` of `MemberService` (D-410).
- The new reset link MUST show in the link card.

| State of the administrator | Status in the list |
| --- | --- |
| open | `Invite open until <date>`, and the button `New link` |
| expired | `Invite expired`, and the button `New link` |
| active | `Active`, and no button `New link` |

- The form MUST suggest a slug from the name until the person edits the slug.
- The form MUST show the full address below the field, and that nobody can change it later (D-637).
- `SLUG_UNAVAILABLE` MUST show `This address is not available.` at the field and keep every value.
- The form MUST check the rules of `CreateOrganisationRequest` before it calls the API.
- After `CreateOrganisation` and after `New link`, the page of the organisation MUST open with the link card.

The link card shows a new link once (D-657):

- It MUST name the person, the expiry, the link, and a button that copies the link.
- It MUST say that the link shows only now.
- The link MUST live in the memory of the page only. It MUST NOT reach a path, a query, the history, storage, or a log.
- After a reload, the page MUST show no link.

## 9a. The setup page creates each superadmin

```text
/ ── GetSetupState
   ├─ SETUP_PHASE_REQUIRED ──► /setup
   └─ not_found ── GetSession ──► /admin/organisations, the organisation of a member, or /login without a session
/setup#<token> ── GetSetupState
   ├─ SETUP_PHASE_REQUIRED ── name, e-mail ── BeginSetup ── create passkey ── FinishSetup ──► /admin/organisations
   └─ not_found ── CheckLink
        ├─ LINK_KIND_SUPERADMIN ── name, e-mail ── BeginSuperadmin ── create passkey ── FinishSuperadmin ──► /admin/organisations
        ├─ LINK_KIND_SETUP, or no token ──► set up, with the button "Log in"
        └─ anything else ──► invalid link
/reset#<token> ── CheckLink
   ├─ LINK_KIND_RESET ── BeginReset ── create passkey ── FinishReset ──► /admin/organisations
   └─ LINK_KIND_MEMBER_RESET ──► section 9c
```

- `/` MUST call `GetSetupState` and lead to `/setup` while it answers `SETUP_PHASE_REQUIRED` (D-606).
- When the call answers `not_found`, `/` MUST lead to `/login`, `/admin/organisations`, or the organisation of a member (D-632, D-681).
- `/setup` and `/reset` MUST follow the same rules for the token and the passkey below.
- `/setup` MUST read the token from the URL fragment only. It MUST NOT put the token into a path, a query, storage, or a log (D-606).
- The page MUST read the token once, from the location of the router, and keep it in memory only (D-618).
- The page MUST then replace the history entry with `/setup` without a fragment. A reload then needs the link again.
- The page MUST ignore an answer to a call that carried an earlier token.
- The page MUST send the token only in the bodies of calls of `SetupService`, `SuperadminService`, and `MemberService`.
- The page MUST ask for a name and an e-mail address, and check them with the rules of `BeginSetupRequest`.
- The page MUST turn `creation_options_json` into the options of `navigator.credentials.create()`.
- The page MUST send the new credential as `RegistrationResponseJSON` in `response_json`.
- A finished setup, invite, or reset of a superadmin MUST open `/admin/organisations`, because the core has logged the person in (D-632).
- For a superadmin, `/reset` MUST name the address of the account and ask for nothing but the passkey. Section 9c holds the reset of a member.

| State | When | The page shows |
| --- | --- | --- |
| Loading | `GetSetupState` has not answered | a progress indicator |
| Missing token | `SETUP_PHASE_REQUIRED`, and the page opened without a fragment, or a reload lost the token | that a setup link is needed, and the command `konfidence superadmin invite` |
| Form | a token, and `SETUP_PHASE_REQUIRED` or `LINK_KIND_SUPERADMIN` | the fields for name and e-mail address, and a button that creates the passkey |
| Creating | a call or the passkey dialog runs | the form, with the button disabled |
| Invalid setup link | `SETUP_LINK_INVALID` | that the link is wrong, used, or expired, and the command `konfidence superadmin invite` |
| Invalid superadmin or reset link | `SUPERADMIN_LINK_INVALID`, `/reset` without a token, or a link whose kind belongs to the other page | that the link is wrong, used, or expired. Another superadmin or `konfidence superadmin reset` gives a new one |
| Address taken | `EMAIL_TAKEN` | the form with its values, and the error at the address field |
| Passkey failed | `SETUP_PASSKEY_INVALID`, `SUPERADMIN_PASSKEY_INVALID`, or the browser dialog ends without a credential | the form with its values, and a way to try again |
| No passkeys | the browser offers no `PublicKeyCredential` | that this browser cannot create a passkey |
| Error | `INTERNAL`, or the network fails | a generic error and a way to try again |
| Set up | `SETUP_CLOSED` on any call, and an old setup link or no token | that the installation is set up, and the button `Log in` (D-574, D-632) |

## 9b. The superadmins page invites and resets

- The table MUST show the name, the address, and the status of each superadmin. The status is `You` or `Active`.
- `Invite superadmin` MUST call `CreateSuperadminLink`, and `New passkey link` MUST call `CreateResetLink`.
- `New passkey link` MUST show only beside other superadmins.
- Each new link MUST show in the link card above the table. A further one replaces it.
- An open superadmin link MUST NOT show in the table.

## 9c. The invite page joins a person to an organisation

```text
/invite#<token> ── CheckLink of MemberService
   ├─ no account ── name ─┬─ Create passkey ── BeginPasskey ── FinishPasskey ──► /<slug>
   │                      └─ Use a password instead ── password ── BeginPassword ── QR code, code ── FinishPassword ── recovery codes ──► /<slug>
   ├─ account exists ── login on /login ──► Join ── JoinOrganisation ──► /<slug>
   └─ MEMBER_LINK_INVALID ──► invalid link
/reset#<token>, LINK_KIND_MEMBER_RESET ──► the same steps without a name
```

- `/invite` and `/reset` MUST handle the token as section 9a states for `/setup`: read once, memory only, no fragment left in the history.
- The page MUST name the organisation and the address: `Join <organisation>`. A reset MUST name the address.
- The password MUST have 15 to 128 characters after NFC. Otherwise the field shows `Use at least 15 characters.` or `Use at most 128 characters.`
- The authenticator step MUST show the QR code of `otpauth_uri`, and the key.
  The key shows in groups of 4 characters with a space between them.
- The QR code MUST carry the accessible name `QR code for your authenticator app` (D-689).
- The browser MUST draw the QR code itself. The key MUST NOT reach another host, the history, storage, or a log.
- The last step MUST show the 10 recovery codes once, with `Copy codes` and `I saved the codes`.
- `I saved the codes` MUST open the organisation. The person is logged in from the moment the codes show (D-676).
- After a reload during the password or the authenticator step, the person MUST open the link again.

| State | When | The page shows |
| --- | --- | --- |
| Other session | the browser holds a session, and the invite creates an account | a warning that joining ends that session in this browser. It names a superadmin as such |
| Account exists | `account_exists`, or `MEMBER_ACCOUNT_EXISTS` on any call | that the address has an account, and the button `Log in to join` |
| Join | `account_exists`, and the session of that address | the organisation, the address, and the button `Join` |
| Wrong account | `MEMBER_ACCOUNT_MISMATCH`, or a session of another address with `account_exists` | which address the invite names, and the button `Log in to join` |
| Invalid invite | `MEMBER_LINK_INVALID`, or no token | `This invite link does not work`, and to ask the person who sent it for a new one |
| Passkey failed | `MEMBER_PASSKEY_INVALID`, or the dialog ends without a credential | `The passkey was not created. Try again.` |
| No passkeys | the browser offers no `PublicKeyCredential` | only the way with a password |
| Wrong code | `AUTHENTICATOR_CODE_INVALID` | `This code is not valid. Enter the code that the app shows now.`, with the same key |
| Setup expired | `MEMBER_SETUP_EXPIRED` | the password step again, with the reason |

- `Log in to join` MUST open `/login` with the return path `/invite`. The token MUST stay in the memory of the page meanwhile (D-677).
- `Log in to join` MUST end a session of another address first, through `Logout`.
- A reload during that login MUST lead to the state "Invalid invite", because the token is gone.

## 9d. A member lands in their organisation

- `/` MUST open the only organisation of a member directly. With several, it MUST list them by name (D-681).
- A member without an organisation MUST see `You do not belong to an organisation.` and the logout.
- `/<slug>` MUST show the breadcrumbs `<organisation> / Projects` and the text `No projects yet`. It has no button until P4b (D-687).
- `/<slug>/settings` MUST show the title `Settings` and the text `No settings yet` (D-687).
- Every page below `/<slug>` MUST find the organisation through `ListMyOrganisations`.
- The user menu MUST list the organisations of the member and switch between them.

## 10. The build runs the compiler, the linter, and the formatter

- `vite.config.ts` MUST run `babel-plugin-react-compiler` through `@rolldown/plugin-babel`, with the `reactCompilerPreset` of `@vitejs/plugin-react` (D-412).
- The Lingui plugin MUST run before the compiler, because it expands the macros.
- `main.tsx` MUST render the app inside `StrictMode` (D-412).
- ESLint MUST run the recommended rules of `eslint-plugin-react-hooks`, which include the React Compiler rules (D-406).
- `task web:lint` MUST check the types, run ESLint, and check the Prettier format.
- Prettier MUST break lines at 100 characters and skip generated files (D-624).
- `task web:test` MUST run Vitest, and `task web:e2e` MUST run Playwright.

## 11. Conformance is tested through outcomes a person notices

Each row guards an outcome that a person or the control plane notices (TC-39).
Nobody writes a test for a component, a style, or a snapshot for its own sake (TC-39a).

| Test | Outcome |
| --- | --- |
| E-mail of a domain with single sign-on | The browser goes to the provider of that organisation. |
| E-mail of any other address | The password field appears. A known and an unknown address get the same answer. |
| An invited person chooses a password, adds the authenticator, and saves the codes | The Projects page of the organisation opens. |
| An invited person creates a passkey | The Projects page of the organisation opens. |
| A person mistypes the code of the new authenticator | The error shows at the field, and the key stays the same. |
| A person opens an invite | The address bar shows no token, and the invite still finishes with it. |
| A person with an account opens an invite | They log in, confirm, and land in the new organisation. |
| A logged-in superadmin opens an invite | The page warns that joining ends that session. |
| A person opens a dead invite | The page says that the link does not work and whom to ask. |
| A short password | The field names the minimum, and nothing is sent. |
| A member finishes a reset | The same steps run without a name, and the organisation opens. |
| A member logs in with password and code | The Projects page opens. |
| A member logs in with a recovery code | They add a new authenticator and see new codes before the Projects page opens. |
| A person waits after failed attempts | The button stays disabled and counts down, then works again. |
| A login that took too long | The page starts again with the e-mail address and says why. |
| A person picks a passkey from the autofill | They land as with the button. |
| The login page stays open for longer than 5 minutes | The passkey login still works. |
| A member of two organisations opens `/` | They pick one, and the user menu switches to the other. |
| A member opens an unknown page or `/admin/organisations` | The page does not exist, and it names no detail. |
| A superadmin opens `/<slug>` | The page does not exist, and the button leads to the organisations. |
| A superadmin resets an active administrator | The page of the organisation shows the reset link once. |
| Wrong password or wrong second factor | The person stays logged out and sees one message that names no cause. |
| Login with a return path | The person lands on that path. A path on another origin is ignored. |
| Expired session | The next action, a button included, opens the login and returns to the same path afterwards. |
| `/<slug>/login` | The person goes straight to the provider of that organisation. |
| Single sign-on without a qualified administrator | The settings refuse and name the step that removes the refusal. |
| A person opens an organisation without a membership | The page names no detail of that organisation. |
| A superadmin opens an organisation | Only its address, its administrators, and its date of creation show. |
| `kden login` | The browser login completes, and `kden` holds a token. |
| A person opens `/` before the setup | The browser lands on `/setup`. |
| A person finishes the setup with a passkey | The empty list of organisations opens, and no second login asks for anything (D-632). |
| A superadmin creates an organisation | Its page shows the invite link once. After a reload, the link is gone. |
| A superadmin picks an address that is taken | The error shows at the address field, and every value stays. |
| A superadmin asks for a new link in the list | The page of the organisation shows the new link. |
| An invite ran out | The list shows `Invite expired` with the button for a new link. |
| A superadmin logs out and in again with the passkey | The list of organisations opens again. |
| A passkey login fails | The login page stays open and shows one message without a cause. |
| A second superadmin opens an invite | The form of the setup creates the account, and the list of organisations opens. |
| A superadmin replaces a lost passkey | The reset page names the address, and the list of organisations opens afterwards. |
| A superadmin invites a second one, or helps with a lost passkey | The page lists every superadmin, and the new link shows once. |
| A person opens a dead reset link | The page says that the link does not work and names both ways to a new one. |
| A person opens `/` after the setup | The login opens, or the list of organisations with a live session. |
| A person submits the setup form with an expired link | The page says the link is invalid and names how to get a new one. |
| A person opens a setup link after the setup | The page says that the installation is set up and offers the login. |
| A person opens `/setup` without a token | The page names the command that prints a setup link. |
| A person opens a setup link | The address bar shows no token, and the setup still finishes with it. Going back shows no token either. |
| A late answer for an old setup link arrives after a person opened a new one | The page keeps the form of the new link. |
| A person picks a dark theme in the user menu and reloads | The page is dark again, from its first paint. |
| A person goes back to the theme of the system and reloads | The page follows the system again. |

- Component tests MUST run against an in-memory API, built with `createRouterTransport` of connect-es.
- The setup flow MUST run in Playwright against the built binary, with a database of its own (D-612).
- One Playwright flow MUST run from the setup to the second login against the built binary:
  set up, create an organisation, see the invite link, log out, and log in with the passkey.
- The same flow MUST continue with the invite (D-670).
  It opens the link, chooses a password, adds the authenticator, and saves the recovery codes.
  It then sees the Projects page, logs out, and logs in again with password and code.
- The flow MUST compute each code from the key that the page shows. The login MUST use the code of the next time step, because each code works once.
- The flows of single sign-on MUST run in Playwright against `task dev`, with a local Ory Hydra as the OIDC provider (D-411).
- No test covers a vendor identity provider or SAML (D-411).
- The setup flow MUST run in Playwright with the virtual authenticator of Chrome, and CI MUST run it (D-612).
- That flow MUST open the host of `publicURL`, such as `localhost`, because Chrome checks the relying party ID against it.

## 12. The UI changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a route | Yes | Add the file under `src/routes/`. |
| Rename a path | No | Keep the old path as a redirect for one release. |
| Add a string | Yes | Add it to the catalogue in the same change. |
| Change an API field the UI reads | No | The core serves both fields until the UI reads the new one. |

## 13. Version 0.6.0 does not cover these cases

- The login with single sign-on, `/<slug>/login`, and `Discover` (D-685).
- The content of the Projects page and of the settings of an organisation. P4b and later slices build them (D-670).
- A check of a new password against common passwords (D-683).
- The settings page "Second factor". The first action that asks for a second factor brings it.
- Search, the project switch, the health status, and the approval count of the top bar (D-626).
- Which browsers offer `PublicKeyCredential.parseCreationOptionsFromJSON()` and `toJSON()`. The plan checks it before it relies on them.

- The screens for rollouts, promotions, and applications (D-134).
- The operator UI and the switch to it (D-085, D-086).
- SCIM (D-395).
- German and any other language than English (D-407).
