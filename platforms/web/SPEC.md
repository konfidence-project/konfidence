# Web UI specification

**Version:** 0.4.0 · **Status:** draft · **Decisions:** D-083, D-084, D-101, D-102, D-142, D-161, D-162, D-165. Also D-386–D-413, D-574, D-604, D-606, D-607, D-612, D-618 to D-629
**Implementation plan:** `docs/design/build-plan.md`, phase 6

The web UI is the browser client of the control plane. It covers the setup, login, organisations, and the sign-in settings in this version.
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
| Entry layout | `/`, `/setup`, and the login pages | brand panel with the logo, and the content beside it (D-625) |
| App shell | every page after login | top bar, navigation, breadcrumbs, content, and user menu (D-626) |

- Every page MUST work from 320 px on, without scrolling sideways.
- Below 1024 px, the brand panel MUST become a strip with the logo above the content.
- Below 1024 px, the navigation MUST open from a button in the top bar. Escape MUST close it.
- The navigation MUST start with the group "Deliver" and end with the entry "Settings" at its bottom (D-083).
- The user menu MUST hold the name of the person, the organisations, the theme, and the logout.
- The shell MUST show only entries that its caller passes. It MUST NOT hold sample data.
- No route MUST render the shell before P3 (D-626).

## 6. Every path after login starts with the organisation

| Path | Page | Decision |
| --- | --- | --- |
| `/` | Start page. Leads to `/setup` while the setup is required | D-606 |
| `/setup#<token>` | Setup of the first superadmin | D-604, D-606 |
| `/login` | Login, e-mail first, for superadmins too | D-386, D-607 |
| `/<slug>/login` | Login of one organisation | D-388 |
| `/<slug>/…` | Pages of one organisation | D-402 |
| `/<slug>/settings/sign-in` | Sign-in settings | D-101, D-401 |
| `/admin/organisations` | Organisations of the installation, for superadmins | D-393 |

- Every page after login MUST show breadcrumbs from its root to itself (D-102).
- Pages before login, such as `/`, `/setup`, and `/login`, need no breadcrumbs (D-619).
- The user menu MUST be the only place to switch the organisation (D-083).
- A settings page MUST be a full page, with sections on the left and controls on the right (D-101).
- A person without a membership MUST see a page that names no detail of the organisation (D-047).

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
- `kden login` MUST end on the same login page (D-142, D-408).
- An answer `unauthenticated` from the API MUST open the login page with the current path as return path.
- An organisation with single sign-on MUST send a person with a password session to its provider on entry (D-387).
- A superadmin MUST log in on this page with a passkey. No route of its own exists for superadmins (D-607).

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
- The page MUST show the name, the administrators, the status, and the usage of each organisation, and nothing inside it.
- A superadmin MAY send a reset link to an administrator of an organisation (D-410).

## 9a. The setup page creates the first superadmin

```text
/ ── GetSetupState ── SETUP_PHASE_REQUIRED ──► /setup
/setup#<token> ── GetSetupState
   ├─ not_found ─────────────────────────────────────────► set up
   └─ SETUP_PHASE_REQUIRED ── name, e-mail ── BeginSetup ── navigator.credentials.create ── FinishSetup ──► set up
```

- `/` MUST call `GetSetupState` and lead to `/setup` while it answers `SETUP_PHASE_REQUIRED` (D-606).
- `/` MUST show the start page when the call answers `not_found`.
- `/setup` MUST read the token from the URL fragment only. It MUST NOT put the token into a path, a query, storage, or a log (D-606).
- The page MUST read the token once, from the location of the router, and keep it in memory only (D-618).
- The page MUST then replace the history entry with `/setup` without a fragment. A reload then needs the link again.
- The page MUST send the token only in the bodies of `BeginSetup` and `FinishSetup`.
- The page MUST ask for a name and an e-mail address, and check them with the rules of `BeginSetupRequest`.
- The page MUST turn `creation_options_json` into the options of `navigator.credentials.create()`.
- The page MUST send the new credential as `RegistrationResponseJSON` in `response_json`.
- The page MUST NOT create a session or offer a login after the setup. P3 adds the link to `/login` (D-604).

| State | When | The page shows |
| --- | --- | --- |
| Loading | `GetSetupState` has not answered | a progress indicator |
| Missing token | the page opened without a fragment, or a reload lost the token | that a setup link is needed, and the command `konfidence superadmin invite` |
| Form | a token and `SETUP_PHASE_REQUIRED` | the fields for name and e-mail address, and a button that creates the passkey |
| Creating | a call or the passkey dialog runs | the form, with the button disabled |
| Invalid link | `SETUP_LINK_INVALID` | that the link is wrong, used, or expired, and how to get a new one |
| Passkey failed | `SETUP_PASSKEY_INVALID`, or the browser dialog ends without a credential | the form with its values, and a way to try again |
| No passkeys | the browser offers no `PublicKeyCredential` | that this browser cannot create a passkey |
| Error | `INTERNAL`, or the network fails | a generic error and a way to try again |
| Set up | `not_found` on any call, or `FinishSetup` succeeded | that the installation is set up (D-574, D-604) |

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
| Wrong password or wrong second factor | The person stays logged out and sees one message that names no cause. |
| Login with a return path | The person lands on that path. A path on another origin is ignored. |
| Expired session | The next action opens the login and returns to the same path afterwards. |
| `/<slug>/login` | The person goes straight to the provider of that organisation. |
| Single sign-on without a qualified administrator | The settings refuse and name the step that removes the refusal. |
| A person opens an organisation without a membership | The page names no detail of that organisation. |
| A superadmin opens an organisation | Only the name, the administrators, the status, and the usage show. |
| `kden login` | The browser login completes, and `kden` holds a token. |
| A person opens `/` before the setup | The browser lands on `/setup`. |
| A person finishes the setup with a passkey | The page says that the installation is set up (D-612). |
| A person submits the setup form with an expired link | The page says the link is invalid and names how to get a new one. |
| A person opens a setup link after the setup | The page says that the installation is set up. |
| A person opens `/setup` without a token | The page names the command that prints a setup link. |
| A person opens a setup link | The address bar shows no token, and the setup still finishes with it. |
| A person picks a dark theme in the user menu and reloads | The page is dark again, from its first paint. |
| A person goes back to the theme of the system and reloads | The page follows the system again. |

- Component tests MUST run against an in-memory API, built with `createRouterTransport` of connect-es.
- The setup flow MUST run in Playwright against the built binary, with a database of its own (D-612).
- The login flows of P3 MUST run in Playwright against `task dev`, with a local Ory Hydra as the OIDC provider (D-411).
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

## 13. Version 0.4.0 does not cover these cases

- The code of the login pages. P3 builds them from the drafts in the Figma file (D-620).
- Search, the project switch, the health status, and the approval count of the top bar (D-626).
- Which browsers offer `PublicKeyCredential.parseCreationOptionsFromJSON()` and `toJSON()`. The plan checks it before it relies on them.

- The screens for rollouts, promotions, and applications (D-134).
- The operator UI and the switch to it (D-085, D-086).
- SCIM (D-395).
- German and any other language than English (D-407).
