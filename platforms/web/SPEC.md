# Web UI specification

**Version:** 0.15.3 · **Status:** draft · **Decisions:** D-083, D-084, D-101, D-102, D-142, D-161, D-162, D-165. Also D-386–D-413, D-574, D-604, D-606, D-607, D-612, D-618 to D-629. Also D-632 to D-641, D-645 to D-650, D-657. Also D-670, D-672, D-676, D-677, D-679 to D-687. Also D-749, D-757, D-759, D-776 to D-800, D-815 to D-820, D-822 to D-832, D-836 to D-845, D-925 to D-939, D-943. Also D-963, D-984, D-999. Also D-243, D-1015, D-1017, D-1100 to D-1104. Also D-1019, D-1027, D-1032. Also D-979, D-991, D-1011, D-1105, D-1106. Also D-1107, D-1108, D-1201, D-1262. Also D-816, D-842, D-958, D-964 to D-969
**Implementation plan:** `docs/plans/11-application-wizard.md`. Plan 12 adds the scan state of section 9p.

The web UI is the browser client of the control plane.
This version covers the setup, login, invites, organisations, and the sign-in settings.
It also covers projects, members, roles, and sudo mode.
It also covers the wizard, the list, the overview, and the first settings of an application.
It also covers the background jobs of a project and the job page with its build log.
It also covers the releases of an application, and the registries and the bundle store of a project.
It specifies online landscape pairing from Fleet › Landscapes through confirmation and approval; the pairing UI is not yet implemented.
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
| Resource segment | The last path segment of a resource page: `<name as slug>-<base32 ID>` (D-638). |
| Landing project | The project that `GetLandingProject` returns for a person in one organisation (D-789). |
| Sudo mode | A short time after a proof of the person, in which protected actions run (D-757, D-793). |
| Inactive element | A control or page that P4b draws, but whose slice comes later (D-800). |
| Data table | The one table component of People, Members, Invites, Roles, and Applications (D-792). |
| Wizard | The five steps that create an application: Application, Sources, Landscapes, Rollout graph, and Review (D-822, D-830). |
| Target | A landscape group or a single landscape that a person picks for an application. |
| Reached step | The highest step of the wizard that a person opened. The draft stores it. |
| Left over | A picked target that no ring holds (D-839). |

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
| Rollout graph | own SVG with React Aria Components, no graph library | D-928 |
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
- A feature MUST NOT import from another feature, except from `features/session` (D-940). Other shared code moves to `ui/`.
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

## 5b. Five layouts hold every page

| Layout | Pages | Parts |
| --- | --- | --- |
| Entry layout | `/setup`, `/reset`, `/invite`, and the login pages | brand panel with the logo, and the content beside it (D-625) |
| Project layout | every page of a project outside its settings | top bar, project sidebar, breadcrumbs, and content (D-790) |
| Settings layout | the settings of the organisation, of a project, of an application, and of the account, and the wizard | top bar, back link, title, sections or steps, and content (D-790) |
| Full screen | `/<slug>`: "Select project" and the screens of D-791 | top bar and centred content, without a sidebar |
| Admin shell | every page below `/admin` | top bar, navigation, breadcrumbs, and content (D-626) |

- Every page MUST work from 320 px on, without scrolling sideways.
- Below 1024 px, the brand panel MUST become a strip with the logo above the content.
- Below 1024 px, the sidebar MUST open from a button in the top bar. Escape MUST close it.
- The shell MUST show only entries that its caller passes. It MUST NOT hold sample data.

The admin shell keeps its navigation:

- A superadmin MUST see the group "Installation" with the entry "Organisations" (D-640).
- The navigation MUST end with the entry "Settings" at its bottom (D-083).

### 5c. The top bar holds the same controls on every page after login

| Control | Behaviour | Decision |
| --- | --- | --- |
| Logo | opens the landing project | D-787 |
| Project switcher | names the current project, or "No project" | D-788, D-791 |
| Search | disabled | D-800 |
| Approvals | disabled | D-800 |
| Sudo indicator | "Confirmed · 42 min" with "End now", only in sudo mode | D-757 |
| Avatar | opens the user menu | D-787 |

- The top bar MUST draw every control of this table, also the inactive ones (D-787).
- The top bar MUST look like Figma frame P2 `223:1746` (D-816).
- Logo, project switcher, and search MUST sit on the left. Approvals and the avatar MUST sit on the right.
- The search MUST be a field of up to 420 px with the hint ⌘K (D-818).
- Its placeholder MUST read "Search applications, landscapes, releases".
- "Approvals" MUST be an outlined button without a count while it is disabled (D-818).
- Below 640 px, the switcher and the search MUST move to a second row.
- Below 640 px, "Approvals" MUST show its icon only.
- The user menu MUST hold the name, the organisations, the theme, "Account settings", and the logout.
- The user menu MUST hold "Organisation settings" for an Administrator of the organisation (D-787).
- The user menu MUST follow frame P2b `223:1926`, top to bottom:
  name and address, "Account settings", organisations, "Organisation settings", theme, and "Log out".
- The user menu MUST be the only place that switches the organisation (D-083, D-787).
- "Account settings" MUST open `/account/overview` (D-800).

The project switcher opens a menu (D-788):

- The menu MUST hold a search field, the list of readable projects, and "New project" apart below the list.
- The menu MUST look like Figma frame P2a `223:1822`, 340 px wide (D-816).
- Each row MUST show the name and, when set, the description below it (D-819).
- The current project MUST carry the selection colour and a check mark. "New project" MUST carry a plus.
- The list MUST call `ListProjects` with pages of 50, and search through the filter `text : "…"`.
- "New project" MUST show only with `project.create` on the organisation.
- It MUST open a dialog with name and description. After the create, the Applications page of the new project opens.
- A page MUST NOT list all projects (D-788).

### 5d. The project sidebar names every part of a project

```text
Applications
Fleet       Overview · Landscapes · Landscape groups
Insights    Metrics · Audit · Background jobs
──────────
Project settings                       (pinned to the bottom)
```

- The sidebar MUST show the entries and sections of this diagram, in this order (D-790).
- The sidebar MUST NOT hold a Projects entry or Approvals (D-788, D-790).
- An entry without its slice MUST open an inactive page (section 9i).

### 5e. The settings layout leads back where the person came from

| Settings of | Back link to | Sections |
| --- | --- | --- |
| The organisation | the landing project | Access: Members, Roles, Sign-in, Security |
| A project | the Applications page of the project | General, People, Repositories and credentials, Values, Registries, Bundle store, Workload identity |
| An application | the overview of the application | Application: General, Sources, Values. Delivery: Landscapes, Rings, Rollout rules. Access: People and roles, Danger zone |
| The account | the organisation that the person came from | Overview |

- A settings page MUST show its back link, the title, and its sections on the left (D-101, D-790).
- The sections of the project settings follow Figma frame T14, which is provisional. The plan revisits it at gate B.
- Security of the organisation, and every project section after People, MUST be an inactive page (D-786, D-800).
- The account settings MUST show only Overview, as an inactive page. P4c adds the sections of D-749.

### 5f. Every navigation entry carries its icon from Figma

| Place | Entry and icon |
| --- | --- |
| Project sidebar | Applications: Applications, Overview: Fleet, Landscapes: Server, Landscape groups: ClusterGroup, Metrics: Chart, Audit: Audit, Background jobs: Jobs, Project settings: Settings |
| Project settings | General: Sliders, People: People, Repositories and credentials: Branch, Values: Braces, Registries: Box, Bundle store: Archive, Workload identity: Key |
| Application settings | General: Settings, Sources: Branch, Values: Braces, Landscapes: Server, Rings: Share, Rollout rules: Approve, People and roles: People, Danger zone: Archive |
| Organisation settings | Members: People, Roles: IdCard, Sign-in: LogIn, Security: Shield, Webhooks: Webhook |
| Account settings | Overview: Overview, Personal info: Person, Security: Shield, Sessions: Monitor, Notifications: Bell, Organisations: Organisations, Keys: Key |
| User menu | Account settings: Person, Organisation settings: Settings, Log out: LogOut |
| Admin shell | Organisations: Organisations, Settings: Settings, Superadmins: People |

- Every entry of a sidebar, a section list, and the user menu MUST show its 16 px icon (D-817).
- The icon names follow the Figma components "Icon/…". `ui/Icon.tsx` MUST hold every icon of the UI.
- A new icon MUST exist in Figma before the UI uses it.

## 6. Every path starts with the organisation or with admin

| Path | Page | Decision |
| --- | --- | --- |
| `/` | Leads to `/setup`, `/login`, `/admin/organisations`, or `/<slug>`. With several organisations, a member picks one here | D-606, D-632, D-681 |
| `/setup#<token>` | Setup of the first superadmin, and the form of a further one | D-606, D-647 |
| `/reset#<token>` | A new passkey for a superadmin, or a new login for a member | D-605, D-679 |
| `/invite#<token>` | Joining an organisation | D-568, D-676 |
| `/login` | Login, e-mail first, for superadmins too | D-386, D-607 |
| `/<slug>/login` | Login of one organisation | D-388 |
| `/<slug>` | "Select project", or a full screen of D-791 without projects | D-789, D-791 |
| `/<slug>/projects/<p>` | Leads to `…/applications` | D-790 |
| `/<slug>/projects/<p>/applications` | The applications of the project, and the draft of the person | D-829, D-934 |
| `/<slug>/projects/<p>/applications/new` | Leads to the reached step, or to `new/application` without a draft | D-925 |
| `/<slug>/projects/<p>/applications/new/{application,sources,landscapes,rollout-graph,review}` | One step of the wizard | D-822, D-925 |
| `/<slug>/projects/<p>/applications/<a>` | Overview of one application | D-100, D-826 |
| `/<slug>/projects/<p>/applications/<a>/releases` | The releases of one application | D-1106 |
| `/<slug>/projects/<p>/applications/<a>/releases/<n>` | One release, by its number | D-979, D-1106 |
| `/<slug>/projects/<p>/applications/<a>/settings/general` | Name and description of the application | D-926 |
| `/<slug>/projects/<p>/applications/<a>/settings/sources` | Sources of the application | D-926 |
| `/<slug>/projects/<p>/applications/<a>/settings/{values,landscapes,rings,rollout-rules,people,danger-zone}` | Inactive pages | D-926 |
| `/<slug>/projects/<p>/fleet/landscapes` | Organisation landscapes and online pairing (§9i.1) | D-842, D-958 |
| `/<slug>/projects/<p>/fleet/overview`, `…/fleet/landscape-groups` | Inactive pages | D-790, D-800 |
| `/<slug>/projects/<p>/insights/metrics`, `…/insights/audit` | Inactive pages | D-790, D-800 |
| `/<slug>/projects/<p>/insights/background-jobs` | The background jobs of the project and its applications | D-243, D-1100 |
| `/<slug>/projects/<p>/jobs/<job>` | One job, its attempts, and the log of a build | D-1017, D-1101 |
| `/<slug>/projects/<p>/settings/general` | Name and description of the project | D-777, D-783 |
| `/<slug>/projects/<p>/settings/people` | The people of the project, and the invite dialog | D-777, D-792 |
| `/<slug>/projects/<p>/settings/registries` | The registry entries and the image mode of the project | D-984, D-999, D-1107 |
| `/<slug>/projects/<p>/settings/bundle-store` | The space, the lifecycle rules, and the releases with a bundle | D-887, D-891, D-1108 |
| `/<slug>/projects/<p>/settings/{repositories,values,bundle-store,workload-identity}` | Inactive pages | D-786 |
| `/<slug>/settings/members` | Members, with the tabs Members and Invites | D-778, D-784 |
| `/<slug>/settings/members/<m>` | One member | D-778, D-785 |
| `/<slug>/settings/roles` | The permissions of each role, read-only | D-779 |
| `/<slug>/settings/sign-in` | Sign-in settings | D-101, D-401 |
| `/<slug>/settings/security` | Inactive page | D-778, D-800 |
| `/<slug>/…` | Pages of one organisation | D-402 |
| `/account/overview` | Inactive page in the settings layout | D-749, D-800 |
| `/admin/organisations` | Organisations of the installation | D-393 |
| `/admin/organisations/new` | Form for a new organisation | D-635 |
| `/admin/organisations/<slug>` | One organisation from the outside | D-393 |
| `/admin/settings/superadmins` | Superadmins of the installation | D-647 |

- `/admin/settings` MUST lead to `/admin/settings/superadmins`.
- `/<slug>/settings` MUST lead to `/<slug>/settings/members`. `…/projects/<p>/settings` MUST lead to `…/settings/general`.
- `…/applications/<a>/settings` MUST lead to `…/settings/general`.
- `/account` MUST lead to `/account/overview`.
- `<p>` is the resource segment of a project, `<m>` that of a member, and `<a>` that of an application.
- `<job>` is the public ID of a job, such as `job_01jf…`. A job has no name part.
- The first path segment of every page without a slug MUST be a reserved slug (organisation spec §5, D-637).

A resource segment follows these rules (D-638, D-639):

- The ID at the end of the segment MUST find the resource. It is the base32 form of the ID without its prefix.
- The name part MUST lowercase the name and turn each run of characters outside `a-z0-9` into one `-`.
- The name part MUST hold at most 40 characters, and MUST NOT start or end with `-`.
- A name without any character of `a-z0-9` MUST leave the ID alone as the segment.
- The name part MUST NOT find anything. Two projects with the same name keep apart through their IDs.
- A URL with an old name MUST change to the current name, and only after the API answered the read.
- A resource of another organisation than `<slug>` MUST show the same page as a missing one.

These rules hold for every page:

- Every page after login MUST show breadcrumbs from its root to itself (D-102). The full screens of D-791 show none.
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
- Without a return path, a superadmin MUST land on `/admin/organisations`. A member MUST land as section 9d states (D-681, D-789).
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
- The page of an organisation MUST offer `Reset a member` with an address field (D-811).
  It calls `CreateResetLink` with `email`. `not_found` shows `No member of <organisation> has this address.` at the field.
- Both resets MUST pass the dialog "Confirm it's you" with a passkey (D-780, D-793).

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
   ├─ no account ── name ─┬─ Create passkey ── BeginPasskey ── FinishPasskey ──► landing
   │                      └─ Use a password instead ── password ── BeginPassword ── QR code, code ── FinishPassword ── recovery codes ──► landing
   ├─ account exists ── login on /login ──► Join ── JoinOrganisation ──► landing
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
- `I saved the codes` MUST open the landing of section 9d. The person is logged in from the moment the codes show (D-676).
- An invite to a project MUST land in that project, because the invite wrote its binding (D-796).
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

## 9d. A member lands on their last project

```text
login, finished invite, or choice on / ── GetLandingProject
   ├─ a project ──► /<slug>/projects/<p>/applications
   └─ none ──► /<slug>
                 ├─ project.create ──► "Create the first project of <organisation>"
                 └─ otherwise ──► "Nothing is shared with you yet"
```

- `/` MUST open the only organisation of a member directly. With several, it MUST list them by name (D-681).
- A member without an organisation MUST see `You do not belong to an organisation.` and the logout.
- Opening an organisation from the login, an invite, `/`, or the user menu MUST follow the diagram (D-789).
- Opening a project other than the landing project MUST call `MarkProjectVisited`.
- `/<slug>` with a landing project MUST open its Applications page. The project switcher chooses another project (D-815).
- Every page below `/<slug>` MUST find the organisation through `ListMyOrganisations`.

Without a landing project, `/<slug>` shows a full screen (D-791, D-815):

| Person | The screen shows |
| --- | --- |
| holds `project.create` on the organisation | "Create the first project of <organisation>", with a form for name and description |
| anyone else | the name of the organisation, and below it "Nothing is shared with you yet" |

- A full screen MUST show no sidebar. The project switcher MUST say "No project".
- A full screen MUST NOT list the Administrators (D-791).
- After the first create, the Applications page of the new project MUST open.

## 9e. General and People hold the settings of a project

- `…/applications` MUST follow section 9k.
- General MUST change the name and the description through `UpdateProject`, with the etag of the read.
- The name MUST hold 1 to 100 characters, not only spaces. The description MUST hold at most 500.
- After a rename, the address MUST change to the new resource segment.
- People MUST list the bindings of the project in the data table, through `ListBindings`.
- People MUST mark the organisation roles that count on the project as inherited.
- An inherited role MUST NOT change in the row menu of People. It changes on the member page.
- A role change MUST go through the row menu, never through a select in the row (D-792).
- "Invite" on People MUST open the invite dialog of section 9f with the scope of the project.

## 9f. The organisation settings manage members, invites, and roles

The Members page holds two tabs (D-778, D-784):

| Tab | Columns | Search and filter | Row menu |
| --- | --- | --- | --- |
| Members | name, address, organisation role, number of projects, last login | `text`, and `role` with `none` | opens the member page |
| Invites | address, role, scope, inviter, expiry | `text`, and the project | "New link" (`RenewInvite`), "End invite" (`EndInvite`) |

- An expired invite MUST show as expired in its row.
- A new link MUST show once in the link card of section 9, under the same rules.
- The Invites tab MUST show the switch "Project owners may add people to their projects" (D-784).
- The switch MUST be disabled without `organisation.edit` on the organisation.
- The SCIM mark of D-778 MUST NOT show until SCIM exists (D-795).

The invite dialog asks for an address, a role, and a scope:

- An invite to the organisation MUST offer the role picker of section 9g with the organisation as scope.
- An invite to a project MUST offer the role picker with that project as scope.
- A new link MUST show in the link card. An existing member added to a project MUST show in People at once (D-796).
- `MEMBER_ALREADY_MEMBER` MUST show "Already a member" at the address field (D-782).
- Every other address MUST get the same text, whether it has an account or not (D-782).
- `INVITE_NOT_ALLOWED` MUST show that the organisation does not let project owners add people.
- The e-mail field follows Figma frame P5, which is provisional. The plan revisits it at gate B.

The member page `/<slug>/settings/members/<m>` shows one member (D-778, D-785):

| Part | Content |
| --- | --- |
| Roles | the organisation role and every project role, each with a row menu |
| Sessions | browser and system from the user agent, IP address, login time, and last activity (D-795) |
| Actions | "Remove", "Create reset link", and "Log out everywhere" |

- "Remove" MUST need sudo mode, and MUST stay disabled for the last Administrator (D-778, D-781).
- "Create reset link" MUST need sudo mode, and MUST show only while the member is `resettable` (D-780).
- A member with another membership MUST see the note that a superadmin resets them (D-780).
- The reset dialog MUST name that the finished reset ends every login of the member, then show the link.
- "Log out everywhere" MUST NOT need sudo mode (D-781).
- Granting or removing Administrator MUST need sudo mode. Other role changes MUST NOT (D-781).
- The own member page MUST offer no remove, no reset, and no logout. It MUST link to `/account/overview` (D-785, D-800).

The Roles page shows the permissions of each built-in role from `ListRoles`, read-only (D-779, D-448).
It MUST follow Figma frame P13 `213:877`: one row per group, one column per role (D-820).

| Group | Permissions of access spec §5 |
| --- | --- |
| Organisation settings and sign-in | `organisation.edit` |
| Members and invites | `organisation.read` |
| Role grants | `role.bind`, `role.edit` |
| Service accounts | `serviceaccount.edit` |
| New projects | `project.create` |
| Landscape groups and landscapes | `landscapegroup.edit`, `landscape.manage` |
| Signing keys | `key.read`, `key.edit` |
| Override a failed gate | `gate.override` |
| Webhooks | `webhook.edit` |
| Project settings | `project.edit` |
| Rollout rules | `rollout.edit` |
| Applications, values, releases, and promotions | `application.edit`, `values.edit`, `release.create`, `promotion.start`, `promotion.pause`, `promotion.cancel` |
| Read everything | `project.read`, `application.read`, `landscape.read` |

- A cell MUST read "Organisation" when an organisation-only role holds a permission of the group.
- A cell MUST read "Own projects" when another role holds one. Otherwise it MUST read "—".

## 9g. The UI shows only what a person may do

- The shell MUST call `GetMyAccess` for the organisation, and for the project of the page.
- The UI MUST hide every action whose permission `GetMyAccess` does not return (D-779).
- "Invite" MUST show only while `can_invite` is true for the scope of the page (D-779, D-784).
- The header MUST show the role of the person on the current scope (D-779).

The role picker shows all five roles in the order of `ListRoles`:

- A role MUST be disabled when the person lacks one of its permissions on the scope (D-441).
- Administrator MUST be disabled on a project scope, because it exists only on the organisation.
- A disabled role MUST name its reason beside it. The picker MUST NOT hide it (D-779).

## 9h. Sudo mode confirms a protected action in place

```text
action ── call ── SUDO_REQUIRED ──► "Confirm it's you" ── BeginSudo
                                        ├─ passkey ── navigator.credentials.get() ─┐
                                        └─ authenticator code ─────────────────────┴─ FinishSudo ──► same call again
```

- `SUDO_REQUIRED` MUST open the dialog "Confirm it's you" on the same page (D-757).
- The dialog MUST offer the passkey when `request_options_json` is not empty, and the code when `code_allowed` is true.
- The dialog MUST NOT accept a password or a recovery code (D-759).
- After `FinishSudo`, the UI MUST repeat the same call once, and the page MUST keep its input.
- `SUDO_FAILED` MUST show an error in the dialog. The dialog stays open.
- Closing the dialog MUST save nothing and keep the input of the page.
- An action that meets an expired sudo mode MUST ask again and save nothing (D-757).
- The top bar MUST show "Confirmed · 42 min" while `sudo_expire_time` lies ahead, with the minutes left.
- "End now" MUST call `EndSudo` and hide the indicator.

## 9i. Inactive elements send no request

- Search and Approvals MUST show as disabled controls in the top bar (D-800).
- Fleet Overview and Landscape groups, Metrics, Audit, the later project and application sections, Sign-in, Security, and `/account/overview` MUST open an empty canvas. Fleet › Landscapes follows §9i.1.
- Sign-in stays inactive until single sign-on arrives (D-685). Section 8 holds its rules for that slice.
- An inactive page MUST NOT name a later slice (D-800).
- An inactive page MUST NOT send a request beyond the shell (D-800).
- The shell MUST send only `ListMyOrganisations`, `GetSession`, `GetMyAccess`, and `ListProjects` for the switcher.
- The layout of an application MAY send `GetApplication` for the name and the redirect of §6.
- The project layout belongs to the shell. It MAY send `GetProject` for the name and the redirect of §6, and `MarkProjectVisited` (§9d).

### 9i.1 Fleet › Landscapes pairs an online landscape

The page follows the organisation scope of the landscape API, even when opened from a project sidebar. The online pairing and approval pages MUST have reviewed Figma frames before implementation (D-816, D-958); their frame IDs remain an open spec-gate input.

- Fleet › Landscapes MUST list the landscapes of the current organisation using `ListLandscapes`, across its pages. A person without `landscape.read` MUST see only the fields that the API makes visible; the UI MUST NOT infer pairing state from missing full-state fields (landscape spec §5).
- A caller with `landscape.manage` MUST be able to create a named landscape in connection mode `ONLINE` using `CreateLandscape`. It starts `PENDING`, without a key or code. A caller without that permission MUST NOT see the create or pairing actions; the API still enforces access (D-842).
- A caller with `landscape.manage` MUST be able to start pairing a `PENDING`, `ONLINE` landscape with `IssueEnrolmentCode`. The page MUST display the returned code and first-use expiry once, offer a copy action, and explain how to hand the code to the landscape operator. It MUST NOT put the code in a URL, browser storage, logs, analytics, a cached list/detail response, or a persisted draft. Closing or reloading the page loses it; the UI MUST NOT promise to retrieve it again.
- Before issuing another code, the page MUST warn that the previous code stops working and a received bridge key and its confirmation are cleared, while approval remains. A new issuance MUST display only the new code and expiry. The UI MUST NOT describe the expiry as ending retries by an already bound bridge (landscape spec §3).
- The pairing page MUST show the configured public bridge address for the operator, not the browser origin or a hard-coded local address. Its source through the ordinary public API is an open spec-gate decision; the UI MUST NOT derive it from `core.listen.bridge.address`.
- The operator runs the bridge outside the browser. The UI MUST NOT send `Enrol` on the operator's behalf or introduce a production fake mode. After a bridge key arrives, the page MUST read the full landscape state using `GetLandscape` and distinguish key received, key confirmed, and approved while `PENDING`. It MUST show the fingerprint only to a caller with `landscape.read`; it MUST NOT log it (landscape spec §5).
- A caller with `landscape.manage` MUST confirm the fingerprint using `ConfirmEnrolment`. The input accepts 64 hexadecimal digits in either case. A wrong fingerprint MUST leave the input in place, show `FINGERPRINT_MISMATCH`, and leave the landscape pending. A confirmation before a key arrives MUST show `NO_BRIDGE_KEY`. The UI MUST NOT claim that confirmation alone enrols a landscape for a non-Administrator (D-966, D-969).
- Only an organisation Administrator MUST see the approval action; it calls `ApproveEnrolment` and can be used before or after a key arrives. An Administrator's confirmation also approves. The UI MUST show confirmation and approval as distinct facts until both are true, then show `ENROLLED` from the API, not from local optimistic state (D-966, D-967).
- Once enrolled, the page MUST tell the operator to retry the bridge enrolment call to receive the landscape ID and keyset chain. It MUST NOT claim that the bridge has pinned the chain merely because the UI shows `ENROLLED` (D-968).
- The page MUST render `ENROLMENT_CLOSED`, `NOT_FOUND`, and permission failures without exposing a code or another organisation's landscape. A code is shown only in the successful issuance response.
- The back link of the organisation settings MUST read `Back to <organisation>` and open the landing project.

## 9j. Tables, empty states, and forms behave the same everywhere

- People, Members, Invites, Roles, and Applications MUST use the data table: header, rows, row menu, and pagination (D-792).
- A page of the data table MUST show 25 rows and the range, such as "1–25 of 132".
- "Next" MUST use `next_page_token`. "Previous" MUST use the token that the UI kept for the earlier page.
- A new search or filter MUST start again at the first page, because a token binds its filter.
- A page MAY hide columns of the data table.
- Below 1024 px, the data table MUST stack each row as a card.
- A stacked cell MUST show its column header when its value alone names nothing, as in the Roles matrix.
- Every empty state MUST sit on the canvas, without a card (D-792).
- A save that ends in `STALE_ETAG` MUST show the banner "Changed by someone else" with a reload (D-783).
- The form MUST keep its input while that banner shows.

## 9k. The Applications page lists applications and the draft of the person

The page follows Figma frame A10 `249:1135`.

- The page MUST list the applications of the project in the data table, through `ListApplications`.
- A row MUST show the name, the description, and the time of the create. It MUST link to the overview.
- The page MUST leave out state, release, and the last change of the frame (D-934).
- The draft of the person MUST show as the first row of the first page, in the selection colour.
- The draft row MUST show the name of the draft, or "Unnamed application" without one.
- The draft row MUST show "Draft · step 3 of 5 · only you see it", `Discard`, and `Continue`. The number is the reached step.
- `Continue` MUST open the reached step with every saved input.
- The draft MUST NOT count in the range of the table.
- "Add an application" MUST open `…/applications/new`. With a draft, the wizard opens that draft, because a person has one per project.
- Without an application and a draft, "No applications" MUST show in the centre of the canvas. The same button MUST stand below it.
- "Add an application" and the draft row MUST show only with `application.edit` on the project.
- `Discard` MUST ask for confirmation in a dialog, then call `DiscardDraft`.

## 9l. The wizard creates an application in five steps

```text
Application ── Continue ──► Sources ── Continue ──► Landscapes ── Continue ──► Rollout graph ── Continue ──► Review
                             │ CreateCredential                                                              │
                             │ CreateRepository, UpdateRepository                                           │ CreateApplication
                             ▼                                                                               ▼
                           draft keeps the IDs only                                             overview, and the draft is gone
```

| Step | Path | Figma frame | Title |
| --- | --- | --- | --- |
| 1 | `new/application` | A1 `240:3` | `Name the application` |
| 2 | `new/sources` | A2 `240:92`, A3 `243:110` | `Where Konfidence reads <name>` |
| 3 | `new/landscapes` | A4 `245:232` | `Where <name> runs` |
| 4 | `new/rollout-graph` | A5 `246:316` | `How a release of <name> rolls out` |
| 5 | `new/review` | A6 `247:429` | `Create <name>` |

These rules hold for every step:

- The sidebar MUST show the back link "Applications" and the title "New application". Below them stand the state of the draft and the five steps.
- A step MUST show as done, current, or upcoming. A reached step MUST be a link, and a later one MUST NOT.
- A path of a step beyond the reached one MUST lead to the reached step (D-925).
- `Continue` MUST check the input of its step, and MUST show each error at its field. It opens the next step without an error.
- `Back` MUST open the step before, without a check. Step 1 has no `Back`.
- `Discard draft` MUST ask for confirmation in a dialog. It then calls `DiscardDraft` and opens the Applications page.
- The wizard MUST check the rules of the schema through `protovalidate-es` (public API spec §11).
- A person without `application.edit` on the project MUST see the page that does not exist.

### 9l.1 The draft keeps the input and never a secret

```json
{
  "version": 1,
  "application": { "name": "checkout-api", "description": "Card checkout for the EU shops" },
  "sources": [
    { "role": "CHART", "url": "github.com/northwind/checkout-api", "repositoryId": "rep_…",
      "credentialId": "crd_…", "ref": { "kind": "BRANCH", "value": "main" }, "paths": ["deploy/chart"] }
  ],
  "landscapes": { "groupIds": ["lsg_…"], "landscapeIds": ["lsc_…"] },
  "graph": {
    "rings": [{ "name": "dev", "groupIds": ["lsg_…"], "landscapeIds": [] }],
    "edges": [{ "from": "dev", "to": "staging" }]
  }
}
```

- The body of a draft MUST have this shape (D-929). `step` of the message holds the reached step.
- `landscapes` MUST hold only the targets that are left over (D-839).
- `credentialId` MUST be empty for a public repository. `repositoryId` MUST be empty until the repository exists.
- The body MUST NOT hold the secret of a credential, nor any other input of the form "New credential" (D-837).
- The wizard MUST save the draft on each change of the step. It MUST also save after each create of a credential or a repository.
- It MUST save 2 s after the last edit. A pending save MUST run at once when the person opens another page of the UI.
- The wizard MUST save nothing before the first edit.
- Saves MUST run one at a time. A save that waits MUST carry the newest input.
- The sidebar MUST show "Draft saved 10:42" with the time of the last save.
- A failed save MUST show "Draft not saved" with `Try again`. The input stays.
- A body with another version, or of another shape, MUST show "This draft cannot be opened" with `Discard draft` only.
  The draft row of section 9k then shows `Discard` without `Continue`.

### 9l.2 A source names its repository, its credential, and its ref

- The chart source MUST show the kinds Git, OCI, and HTTP. OCI and HTTP MUST be disabled (D-823).
- The repository field MUST accept the two forms of repository spec §6, and `github.com/<owner>/<name>` without a scheme.
  The UI adds `https://` to the last form before the call.
- The credential field MUST offer "Public repository", every credential of the project with its kind, and "New credential".
- The ref MUST be a branch or a tag pattern. The field below the choice MUST carry the matching label.
- The chart source MUST take one chart path. A values source MUST take its files, one per line.
- The card "Values sources" MUST list each values source with its rank, its URL, its ref, and its files.
- "Add values source" and "Edit" MUST open the same fields in place. "Remove" MUST remove the source from the list.
- A new values source MUST go to the end of the list, because a later one wins (D-077).

`Continue` creates each repository that has no ID yet, through `CreateRepository`.
For a repository that the project already knows, these rules hold (D-938):

- The credential field MUST show the stored credential as soon as the URL names that repository.
  A resumed draft MUST show it too, not the choice of the draft (D-943).
- A choice MUST apply to every source of the wizard with the same repository (D-943).
- Another choice MUST show "This changes the credential for every application that reads this repository."
- `Continue` MUST then call `UpdateRepository` with the etag of the read.
- `STALE_ETAG` MUST show the banner of section 9j and keep the input.
- `CreateRepository` MAY return another credential than the chosen one. The field MUST then show the stored one, and the step MUST stay open.

"New credential" opens the form of frame A3 in place (D-825, D-832):

- The form MUST offer GitHub App, Personal Access Token, and SSH key.
- A GitHub App MUST ask for a name, the App ID, the installation ID, and the private key. The other kinds ask for a name and their secret.
- `Create credential` MUST call `CreateCredential` at once, close the form, and choose the new credential.
- `CREDENTIAL_NAME_TAKEN` MUST show "This name is taken" at the name.
- `INVALID_REQUEST` MUST show "This secret does not fit the kind" at the secret. The schema holds no rule for its shape.
- `Continue` MUST stay disabled while the form is open. `Cancel` closes it.
- The secret MUST live in the memory of the form only. The form MUST forget it after the create, after `Cancel`, and on leaving the step.
- The secret MUST NOT reach a path, the history, storage, a log, or the draft.

### 9l.3 The landscapes step picks groups and single landscapes

- The step MUST read every landscape and every landscape group of the organisation, over all pages of the API.
- A group MUST show its name, its number of landscapes, its selector, and "open deploy".
- A landscape MUST count for a group when its labels carry every pair of the selector. A pending enrolment counts too (D-937).
- The filter MUST match the name, and a label as `key=value`, without regard to case. It MUST NOT change what is picked.
- "Add landscape" MUST open a dialog that searches single landscapes and adds the chosen ones. Each added one MUST have "Remove".
- The summary MUST name the number of groups, of single landscapes, and of distinct landscapes.
- `Continue` MUST need one target at least.
- Without any landscape and any group, the step MUST show "No landscapes yet".
  Below it MUST stand "An Administrator of <organisation> adds them." `Continue` stays disabled (D-927).

Picking changes the rings at once (D-939):

- Picking a target MUST create a ring with the name of the target and without an edge.
- A taken ring name MUST get the suffix `-2`, `-3`, and so on, within 63 characters.
- Removing a target MUST remove it from its ring. A ring without a target MUST go away with its edges.
- With 50 rings, a further target MUST stay left over.

### 9l.4 The rollout graph step connects the rings

- The card MUST draw each ring and each edge, as section 9m states.
- The line below "Rings" MUST name the number of rings and the number of targets that are left over.
- Pressing a ring MUST select it and show its panel: name, "Holds", "Deploys after", and "Remove ring" (D-936).
- "Holds" MUST offer every picked target and take several. A target that another ring holds MUST move.
- A ring that loses its last target to another ring MUST go away with its edges.
- "Deploys after" MUST offer every other ring and take several. A ring that would close a cycle MUST show disabled.
- "Add ring" MUST add an empty ring and select it. "Remove ring" MUST leave its targets left over and drop its edges.
- A new name of a ring MUST keep its edges and its targets.
- `Continue` MUST show an error while a target is left over, a ring holds nothing, or two rings share a name.
- A person MUST reach every edit with the keyboard alone (D-928).

### 9l.5 The review creates the application

- The review MUST show the four cards of frame A6, each with `Edit` that opens its step.
- Two or more rings MAY deploy after no other ring. The review MUST then warn "<n> rings start at the same time" and name them (D-939).
- "What happens next" MUST say "Konfidence creates the application. Its rings stay unused until the first release." (D-935).
- `Create application` MUST wait for a running save of the draft, and MUST start no save after it.
- It MUST call `CreateApplication` with a `request_id`. A retry of the same input MUST keep that ID.
- After the create, the overview MUST open, and going back MUST NOT open the wizard again.

| Answer | The page shows |
| --- | --- |
| `APPLICATION_NAME_TAKEN` | step 1, with "This name is taken in the project" at the name |
| `NOT_FOUND` | "A repository or a landscape no longer exists. Check the sources and the landscapes." |
| `INVALID_REQUEST` | "The application was not created. Check your input." |
| any other failure | "The application was not created. Try again." |

## 9m. The overview shows the whole rollout graph

The overview follows Figma frame A7 `248:474`, and AT2 `251:983` with many rings.

- The page MUST show the name, the description, and "created <time>", read through `GetApplication`.
- The tab "Releases" MUST open the releases of section 9q. The card "Releases" MUST show the newest release, or "No releases yet".
- The card "Sources" MUST list each source with its role, its URL, its ref, and its scan state (section 9p).
- "Settings" MUST show only with `application.edit` on the project. "Edit rings" MUST NOT show (D-934).
- The card "Rings" MUST draw every ring from the first moment (D-826). It MUST say "No rollout has reached a ring yet".

These rules hold for the graph of the overview and of the wizard:

- A ring MUST show its name, its number of distinct landscapes, and "never used".
- A ring MUST stand to the right of every ring that it deploys after.
- The same graph MUST always get the same drawing. The UI places the rings itself (D-928).
- A graph wider than its card MUST keep its scale. It MUST move inside the card by scrolling, dragging, or the arrow keys.
- Only such a graph MUST show the zoom, from 50 % to 150 % in steps of 25 %, and `Fit`.
- A screen reader MUST read each ring with its landscapes, its state, and the rings it deploys after.

On a narrow screen, these rules hold (D-933):

- Below 1024 px, the line "Step 2 of 5" MUST replace the list of steps. The fields of every row MUST stack.
- The navigation button of the top bar MUST still open the steps.
- Below 640 px, the graph MUST become a list of rings in rollout order. Each entry MUST name the rings it deploys after.
- A press on an entry MUST select the ring in the wizard, as in the drawing.

## 9n. The settings of an application change its name and its sources

Sources follows Figma frame A9 `249:950`. General follows frame P3 `211:158` of the project settings (D-926).

- Every settings page of an application MUST need `application.edit` on the project. Without it, the page does not exist.
- The back link MUST name the application and open its overview.
- General MUST change the name and the description through `UpdateApplication`, with the etag of the read.
- `APPLICATION_NAME_TAKEN` MUST show "This name is taken in the project" at the name.
- After a rename, the address MUST change to the new resource segment.
- Sources MUST show the cards of section 9l.2 and follow its rules, also for a new credential.
- `Save changes` on Sources MUST create or update the repositories, then call `ReplaceSources` with the etag of the read.
- `Discard` MUST return to the stored sources. Without a change, the page MUST say "No unsaved changes" and disable both buttons.
- A stale etag MUST show the banner of section 9j.

## 9o. Background jobs and the job page show what runs, what waits, and what died

The pages follow the Figma page "Jobs · 2026-12" `258:2`.

| Frame | Node | Shows |
| --- | --- | --- |
| J1 · Build job · running | `258:4` | the log of a running attempt |
| J2 · Build job · dead | `259:116` | a dead build, its message, the dropped bytes, and Retry |
| J3 · Build job · attempt menu | `259:257` | the menu of attempts after a retry |
| J4 · Background jobs · dead | `260:264` | the list of the project |
| J5 · Signing job · dead | `260:452` | a job without a log |
| JM1 · Build job · 375 | `261:445` | the job page below 640 px |
| JM2 · Background jobs · 375 | `261:500` | the list below 1024 px |

The list of background jobs follows these rules (D-243, D-1100):

- The list MUST call `ListJobs` for the project, with the filter of the chosen state. Dead is the default.
- The filters MUST offer Dead, Running, Queued, and Done, and also the application and the kind.
- A row MUST show the job, its application or repository, the last public message, the attempts, and the time.
- A row MUST open the job page.
- "Retry" MUST show only on a dead job, for holders of its `required_right` on the scope of the job (D-1104).
- The list MUST show only what `ListJobs` returns. A job that the person may not see stays away.

The job page follows these rules (D-1017, D-1101, D-1102):

- The page MUST read the job through `GetJob`. A job that the person may not see MUST show the page that does not exist.
- The title MUST name the job, such as "Build of @129", with its state.
- Opened from a release, the breadcrumbs MUST run through the application, Releases, and the release.
- The attempt menu MUST list every attempt, newest first, grouped by run, with the time and the public message.
- A run MUST name who started it: a scan, or the person who retried the job.
- The page MUST open the newest attempt. Another attempt opens through the menu.
- "Retry" MUST call `RetryJob` without a dialog. After it, the page MUST show the new attempt (D-1104).
- A `failed_precondition` of a build MUST show "The build no longer exists", and the job stays dead (D-1012).

The log of a build follows these rules (D-1015, D-1102):

- Only `BuildRelease` has a log. The page MUST call `GetBuildLog` with the job and the attempt.
- The log MUST show only with `release.create` on the application. Without it, the page shows the attempts only.
- The panel MUST show a line number before each line, and MUST keep dark colours in both themes.
- The panel MUST show `head`, then the line "<n> bytes dropped" when `dropped_bytes` is above 0, then `tail`.
- The UI MUST replace a broken UTF-8 sequence at a cut. It MUST render the log as text, never as HTML.
- While the attempt runs, the page MUST poll `GetBuildLog` every 2 s, and stop once the attempt ended.
- "Follow" MUST keep the last line in view. Scrolling up MUST end it.
- Search MUST find text within the shown log. "Download" MUST save the shown text as a `.txt` file.
- A dead attempt MUST show its public message above the log, and the line of the error in red.
- Below 640 px, long lines MUST wrap. The attempt menu MUST open as a sheet.

A job without a log, such as `SignRelease`, shows a table of its attempts with the time and the message (D-1104).

## 9p. Each source shows the scan state of its repository

The overview follows Figma frames A7a `265:2426` to A7d `265:3015`, and A7e `265:3212` on a narrow screen.
Sources follows A9a `262:1778`, A9b `262:1852`, and A9c `265:1751` on a narrow screen (D-1032).

- Every source MUST show a pill for the `ScanState` of its repository, read through `GetApplication` (D-1019).
- The pill MUST follow the status:

| `ScanStatus` | Pill | Tone |
| --- | --- | --- |
| `NEVER_SCANNED` | waiting for first scan | queued |
| `SCANNING` | scanning | deploying |
| `SCANNED` | scanned `<HH:MM of scanned_at>` | healthy |
| `FAILING` | scan failed | error |
| `SLOWED` | scans slowed | warning |

- A source in `FAILING` or `SLOWED` MUST show one line below it, in the tone of its pill:
  "`<cause>` · `<failures>` failures in a row · next scan `<HH:MM of next_scan_at>`".
- The cause MUST be the text of scanner spec §10 for the `ScanError`, with its parameter. The UI writes it, never the API.
- The line MUST start with a capital letter, as Figma shows (D-1262).
- Times MUST show in the time zone of the browser.
- The card "Sources" of the overview MUST show "Scan now" in its header, only with `application.edit` on the project.
- On Sources, the card "Chart source" MUST show a row above "Kind".
  The row holds the pill, the cause or the progress, and "Scan now".
  On that row the line of a failing source sits beside the pill, once (A9a, A9c).
- On Sources, every values source MUST show its pill, and its line when it fails.
- "Scan now" MUST call `ScanRepository` once for each distinct repository of the sources (D-1027).
- "Scan now" MUST stay disabled while a source shows `SCANNING`, and while its calls run.
- After `Save changes` with a new credential, the chart row MUST say "Scanning with the new credential" (repository spec §6).
- The page MUST read `GetApplication` again every 5 s while a source shows `SCANNING`, and stop afterwards.
- Below 640 px, each source MUST stack its role and URL, its pill, and its line. "Scan now" MUST stay in the header (D-933).
- A failed `ScanRepository` MUST show "The scan did not start. Try again." in the card, and enable the button again.

## 9q. The releases of an application show what builds, what failed, and what is released

The pages follow the Figma page "Releases · 2026-12" `263:2` (D-1106).
They replace the drafts `63:606`, `108:2161`, and `108:2422`.

| Frame | Node | Shows |
| --- | --- | --- |
| R1 · Releases of an application | `263:4` | Now, Needs you, and Released |
| R2 · Release · released | `264:128` | the sizes, the commits, the pins, the hashes, and both jobs |
| R3 · Release · failed | `264:332` | the failure message and the link to the build job |
| R4 · Release · building | `264:479` | a build without pins |
| R5 · Build now · no scan yet | `266:450` | the answer `NOT_SCANNED` |
| RM1 · Releases · 375 | `265:2286` | the list below 1024 px |
| RM2 · Release · 375 | `265:2349` | one release below 1024 px |

The header of an application holds "Build now" (D-1011, D-1106):

- "Build now" MUST sit beside "Settings" in the header of the application, on every tab.
- It MUST show only with `release.create` on the application.
- It MUST call `CreateRelease` with a new `request_id`, then open the page of the new release.
- `NOT_SCANNED` MUST show "Build now needs a scan of every source. <source> has no scan yet." in a banner.
- The project sidebar MUST NOT hold an entry for releases. Applications holds them.

The tab Releases shows three cards:

- Now MUST list the rows in `building` and `signing`, through `ListReleases` with the filter `state`, one call per state.
- Needs you MUST list the rows in `failed` with their `failure_message`. It MUST hide while it is empty.
- Released MUST call `ListReleases` without a filter on `state`, and page as section 9j states.
- A row MUST show the number, a chip with the name of the person who started it, and the commits.
- A build of a scan MUST show no chip.
- A commit MUST show its repository, its short SHA, and its signature mark: "signed by <name>", "unsigned", or "not checked".
- A row in Now or Needs you MUST link its build job, or its signing job while it signs.
- The list MUST NOT mark a gap between numbers (D-991).
- A name that the person may not read MUST show as "A member".

The page of one release follows these rules (D-979, D-1105):

- The page MUST find the row through `ListReleases` with the filter `number`, then read it through `GetRelease`.
- A number without a row MUST show the page that does not exist. A gap leads there too.
- A released row MUST show three sizes on top: the bundle, the chart, and the images with their count.
- The commits MUST show the repository, the ref, the SHA, and the signature mark beside the SHA.
- The pins MUST show the reference, the digest, and the size, with "chart", "copied", or "from source" below the reference.
- The details MUST show the release hash, the manifest digest, the Kubernetes version, and links to both jobs.
- A failed row MUST show its `failure_message` in a banner, and link the build job, where Retry lives (D-1104).
- A row in `building` MUST say "The chart and the images show once the build finished."

## 9r. Registries holds the image mode and the registry entries of a project

The page follows the Figma page "Project settings · 2026-12" `270:2016` (D-1107).

| Frame | Node | Shows |
| --- | --- | --- |
| G1 · Registries | `270:2017` | the image mode, the pull order, and four entries |
| G2 · Registries · empty | `270:2995` | a project without entries |
| G3 · Add an entry | `270:3145` | the dialog with a `ghcr.io` token that lacks `ghp_` |
| G4 · Edit an entry | `270:3274` | the dialog with the confirmation of Delete |
| GM1 · Registries · 375 | `270:3915` | the page below 640 px |
| GM2 · Add an entry · 375 | `270:3965` | the dialog below 640 px |

The card Images sets the image mode (project spec §7, D-988):

- The card MUST offer "Copy into the bundle store" and "Pull from the source registry", read through `GetProject`.
- "Save changes" MUST call `UpdateProject` with the mask `images` and the etag of the read.
- The card MUST say that a change counts from the next build, and that a release keeps its mode.
- The option "Pull from the source registry" MUST say that every landscape needs its own pull secret.

A fixed note states the pull order of registry entry spec §8:

- The note MUST name the longest matching entry, then the credential of the chart repository for `ghcr.io`, then no credential.
- The note MUST NOT name mirrors. The installation configures them.

The card Registry entries lists the entries of the project:

- The card MUST list the entries through `ListRegistryEntries`, in the order of the API.
- A row MUST show the pattern, the login host or "—", the username, and the time of `update_time`.
- The header MUST show the count against the limit, such as "4 of 50".
- "Add an entry" MUST show only with `project.edit`. At 50 entries it MUST stay disabled and say why.
- Without entries, the card MUST say "Builds pull without a credential, except from ghcr.io."
- A person without `project.edit` MUST see the list and the mode without actions, and the options disabled.

One dialog adds and edits an entry:

- The dialog MUST hold the pattern, the optional login host, the username, and the token.
- The token field MUST start empty, also when the dialog edits an entry.
- An edit with an empty token MUST leave `token` out of the mask, so the stored token stays.
- The token MUST be required on a create, and on an edit that moves the pattern to `ghcr.io`.
- A pattern on `ghcr.io` MUST refuse a token without `ghp_` before the call, with the text of registry entry spec §7.
- Delete MUST sit in the edit dialog and ask once in place, with the pattern in the question.
- The question MUST say that builds that already got the token finish with it.
- Below 640 px, the dialog MUST fill the screen. Each entry MUST show as a card with its row menu.

## 9s. Bundle store shows the space, the lifecycle rules, and the releases with a bundle

The page follows the Figma page "Project settings · 2026-12" `270:2016` (blob spec §12, D-1108).

| Frame | Node | Shows |
| --- | --- | --- |
| B1 · Bundle store | `273:271` | a project override and six releases with a bundle |
| B2 · Bundle store · installation defaults | `274:345` | the defaults, with the maximum age off |
| B3 · Clean up now | `274:551` | the preview with the freed bytes and the grace period |
| B4 · Clean up now · list changed | `274:706` | the new preview after `aborted` |
| BM1 · Bundle store · 375 | `275:565` | the page below 640 px |
| BM2 · Clean up now · 375 | `275:700` | the preview below 640 px |

The card Space reads `GetBundleStore`:

- The card MUST show `used_bytes` and the count of releases with a bundle.
- The card MUST say that a blob that two projects share counts in each.

The card Lifecycle rules sets `keep` and the maximum age:

- The card MUST name its source: "Installation default" or "Project override".
- "Keep the newest, per application" MUST take 3 to 50.
- A switch MUST turn the maximum age on. The age MUST take whole days from 1 to 3650.
- "Save changes" MUST call `UpdateLifecycleRules` with the etag of the read.
- "Use the installation defaults" MUST show only for an override, and MUST send an empty override.
- The card MUST say that a change applies at the next daily cleanup, or at once through "Clean up now".

The card Releases with a bundle lists `ListStoredReleases`:

- A row MUST show the application and the number as a link to the release, the release time, and `bundle_bytes`.
- A row MUST show a chip for each reason: "newest", "among the newest <keep>", "on a landscape", "kept by hand".
- A release without a reason MUST show "leaves at the next cleanup".
- A row MUST offer Keep, or Stop keeping for a release that a person kept.
- Stop keeping MUST leave a row in the list while another reason holds.
- A filter MUST narrow the list to one application.

"Clean up now" previews before it removes anything:

- It MUST call `PreviewCleanup` and show each release that loses its bundle, with its size.
- The preview MUST name the freed bytes and the grace period.
  It reads, for example, "Frees 512.6 MB 7 days after the cleanup".
- The confirm button MUST count the bundles, such as "Remove 3 bundles".
- `aborted` MUST replace the list with the new preview and say "The list changed. Check it again."
- After `CleanUp`, the page MUST say "Cleanup started" and link the job page of the returned job.
- Without `project.edit`, the inputs MUST stay disabled, and Keep, Stop keeping, and "Clean up now" MUST NOT show.
- Below 640 px, each release MUST show as a card, and the preview MUST fill the screen.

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
| An invited person chooses a password, adds the authenticator, and saves the codes | The landing of the organisation opens. |
| An invited person creates a passkey | The landing of the organisation opens. |
| A person mistypes the code of the new authenticator | The error shows at the field, and the key stays the same. |
| A person opens an invite | The address bar shows no token, and the invite still finishes with it. |
| A person with an account opens an invite | They log in, confirm, and land in the new organisation. |
| A logged-in superadmin opens an invite | The page warns that joining ends that session. |
| A person opens a dead invite | The page says that the link does not work and whom to ask. |
| A short password | The field names the minimum, and nothing is sent. |
| A member finishes a reset | The same steps run without a name, and the organisation opens. |
| A member logs in with password and code | The landing of the organisation opens. |
| A member logs in with a recovery code | They add a new authenticator and see new codes before the landing opens. |
| A person waits after failed attempts | The button stays disabled and counts down, then works again. |
| A login that took too long | The page starts again with the e-mail address and says why. |
| A person picks a passkey from the autofill | They land as with the button. |
| The login page stays open for longer than 5 minutes | The passkey login still works. |
| A member of two organisations opens `/` | They pick one, and the user menu switches to the other. |
| A member opens an unknown page or `/admin/organisations` | The page does not exist, and it names no detail. |
| A build of an application dies | The list of background jobs shows it under Dead, with its message. |
| A person retries a dead build on the job page | The page shows the next attempt, and the attempt menu keeps the earlier ones. |
| A person without `release.create` opens a build job | The attempts show, and the log does not. |
| A build writes more than 1 MiB of log | The page shows the head, the count of dropped bytes, and the tail. |
| A log line holds `<script>` | The page shows the text, and nothing runs. |
| A Project owner cleans up after a new release arrived | The preview changes in place, and nothing goes before a second confirm. |
| A Project owner stops keeping the newest release | The release stays in the list with the chip "newest". |
| A Viewer opens Bundle store | The space, the rules, and the list show, and nothing changes. |
| A Project owner adds an entry for `ghcr.io/acme` with a fine-grained token | The dialog refuses the token, and no call goes out. |
| A Project owner edits an entry and leaves the token empty | The entry keeps its token, and builds still pull with it. |
| A Viewer opens Registries | The entries and the mode show, and nothing changes. |
| A Project owner switches the mode to source | The next build pins its images, and older releases keep theirs. |
| A person presses "Build now" | The page of the new release opens in "building". |
| A person presses "Build now" before the first scan | The banner names the source without a scan, and no number goes. |
| A build of a scan fails | It shows under Needs you with its message and its build job. |
| A person opens a release URL of a number in a gap | The page does not exist. |
| A Viewer opens the releases | "Build now" does not show. |
| A superadmin opens `/<slug>` | The page does not exist, and the button leads to the organisations. |
| A superadmin resets an active administrator | The page of the organisation shows the reset link once. |
| A superadmin resets a member by address | The link card shows the reset link once. |
| A superadmin types an address without a membership | The field says that no member has this address, and no link shows. |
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
| A member logs in after working in a project | The Applications page of that last project opens. |
| A member without any role opens the organisation | The page shows "Nothing is shared with you yet" and no sidebar. |
| An Administrator opens an organisation without projects | They create the first project on the full screen, and its Applications page opens. |
| A person opens a project link with an old name | The address changes to the new name, and only after the read answered. |
| A person opens a project link of another organisation | The page does not exist, and it names no detail. |
| A person saves project settings after someone else changed them | "Changed by someone else" shows, and the input stays. |
| An Administrator removes a member outside sudo mode | "Confirm it's you" opens. After the code, the member is gone without a second click. |
| A person closes "Confirm it's you" | Nothing changed, and the input stays. |
| A person opens Fleet Overview, Landscape groups, Insights, or a later project section | An empty canvas shows, and no request leaves beyond the shell. |
| An Administrator opens Fleet › Landscapes in an organisation with no landscapes | They can create an online landscape; it appears as pending and has no code until they issue one. |
| An Administrator starts pairing an online pending landscape | The code and first-use expiry show once with a copy action; after reload no code reappears. |
| An Administrator issues another code | A warning appears first; after confirmation only the new code is shown. |
| A person without `landscape.manage` opens Fleet › Landscapes | They see the landscapes they may read, but cannot create one or issue a code. |
| A bridge shows its key, and a caller with `landscape.read` opens the pairing page | The page shows key received, key confirmed, and approved separately, without a code. |
| A person confirms a different fingerprint | The page explains the mismatch and keeps the entered fingerprint; the landscape stays pending. |
| A person with `landscape.manage` but without Administrator confirms the right fingerprint | The page shows confirmed and still pending until an Administrator approves. |
| An Administrator approves before the bridge key arrives | The page shows approved and still pending until the key is received and confirmed. |
| An Administrator confirms the right fingerprint | The page shows confirmed and approved, then `ENROLLED` from the API; it asks the operator to retry the bridge call. |
| A Project owner opens the role picker | Administrator shows disabled, with its reason. |
| A Viewer opens People | No action that changes people shows. |
| A Project owner invites while the organisation switch is off | No "Invite" shows. |
| An Administrator invites an existing member to a project | The member shows in People at once, and no link shows. |
| An Administrator invites an address that is a member already | "Already a member" shows at the address field. |
| A person pages back in a table of 132 members | The first page shows again with "1–25 of 132". |
| The last Administrator opens their own member page | No remove shows, and the page links to the account settings. |
| A Developer leaves the wizard in step 3 and continues from the Applications page | Step 3 opens with every input of the earlier steps. |
| A Developer adds an application while their draft exists | The wizard opens that draft, and nothing is lost. |
| A Developer discards their draft | After the confirmation, the draft is gone from the Applications page. |
| A person opens a draft that the UI cannot read | The page says so and offers only to discard it. |
| A Viewer opens Applications | The list shows, without a button to add and without a draft. |
| A Developer creates a credential in the sources step and leaves | The new credential is chosen. The saved draft holds no secret. |
| A Developer picks a taken name for a credential | The error shows at the name, and every input stays. |
| A Developer types the URL of a known repository | Its stored credential shows. Another choice warns that it affects other applications. |
| Two sources share a repository, and a Developer changes the credential of one | Both show the new choice, and `Continue` updates the repository once. |
| A Developer resumes a draft whose repository got another credential since | The stored credential shows, and `Continue` changes nothing. |
| A Developer gives a values source the file `README.md` | The error shows at the files, and the step stays open. |
| An organisation without landscapes | The step says that an Administrator adds them, and the draft stays. |
| A Developer picks two groups that share a landscape | The summary counts the shared landscape once. |
| A Developer connects and renames rings with the keyboard alone | The review shows the rings and their order. |
| A Developer takes a landscape group out of its ring and continues | The step names the target that is left over and stays open. |
| A ring that would close a cycle | "Deploys after" shows it disabled. |
| A Developer reviews two rings without an edge | The review warns that both start at the same time. |
| A Developer creates an application under a taken name | Step 1 opens with the error at the name, and the draft stays. |
| A save of the draft is still running when the Developer creates | The application exists, and no draft comes back. |
| The answer of a create is lost, and the Developer tries again | One application exists, and its overview opens. |
| A person opens a new application | Each ring shows "never used", and the order of the rings shows. |
| A person opens an application on a phone | The rings show as a list in rollout order, and the page does not scroll sideways. |
| A Developer renames an application | The address and the overview carry the new name. |
| A Developer saves sources after someone else changed them | "Changed by someone else" shows, and the input stays. |
| A Developer opens an application before its first scan | Each source shows "waiting for first scan". |
| A credential stops working | The source shows "scan failed" and the cause, and the other sources stay "scanned". |
| A repository fails three times in a row | The source shows "scans slowed", the failures, and the time of the next scan. |
| A Developer presses "Scan now" | Each source shows "scanning", and the button stays disabled until the scans end. |
| A Viewer opens the overview | The scan state shows, and "Scan now" does not. |
| A Developer saves a new credential on Sources | The chart source shows "Scanning with the new credential". |

- Component tests MUST run against an in-memory API, built with `createRouterTransport` of connect-es.
- The setup flow MUST run in Playwright against the built binary, with a database of its own (D-612).
- One Playwright flow MUST run from the setup to the second login against the built binary:
  set up, create an organisation, see the invite link, log out, and log in with the passkey.
- The same flow MUST continue with the invite (D-670).
  It opens the link, chooses a password, adds the authenticator, and saves the recovery codes.
  It then sees the landing of the organisation, logs out, and logs in again with password and code.
- The same flow MUST continue with projects and roles (D-789, D-796).
  The Administrator creates a project and invites a Developer to it.
  The invitee opens the link, joins, and lands on the Applications page of that project.
- The same flow MUST continue with the first application (D-848).
  The test creates landscapes of two landscape groups over the API as the Administrator.
  The Developer starts the wizard, creates a credential and a repository in place, and leaves.
  They resume from the draft on the Applications page, pick both groups, connect the two rings, review, and create.
  The overview shows both rings as "never used", and the Applications page shows no draft.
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

## 13. Version 0.15.3 does not cover these cases

- The login with single sign-on, `/<slug>/login`, and `Discover` (D-685).
- A check of a new password against common passwords (D-683).
- The settings page "Second factor". The first action that asks for a second factor brings it.
- The content of search and approvals in the top bar (D-800).
- The account settings beyond an empty Overview. P4c builds them (D-749).
- The removal of a project (D-777).
- The content of Fleet Overview and Landscape groups, Metrics, Audit, and the project sections after People (D-786, D-790). Fleet › Landscapes follows §9i.1.
- The lists of background jobs of an organisation and of the installation (D-1100).
- The SCIM mark, and the SCIM and single sign-on rules of the member page (D-795). They wait for SCIM (D-395).
- Custom roles, group bindings, and service accounts (D-779).
- The audit log, also the entry for "Log out everywhere" (D-794).
- Which browsers offer `PublicKeyCredential.parseCreationOptionsFromJSON()` and `toJSON()`. The plan checks it before it relies on them.
- The screens for rollouts and promotions (D-134, D-776). Frame A8 `249:642` belongs to them.
- The settings of an application beyond General and Sources. The graph editor and the values follow in a later slice (D-926).
- Landscapes in grant mode, and frame AT1 `249:1259` (D-919).
- Pages that create landscape groups, airgapped or offline enrolment, and the deploy-mode switch. Online landscape creation and pairing follow §9i.1.
- A warning when one person edits their draft in two tabs. The last save wins.
- A check of a credential before its first scan. The scan state reports a refused credential (section 9p).
- The operator UI and the switch to it (D-085, D-086).
- German and any other language than English (D-407).
