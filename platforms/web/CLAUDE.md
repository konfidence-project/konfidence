# platforms/web

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- One library per concern: TanStack Router, connect-query on TanStack Query, React Aria Components, Tailwind 4, TanStack Form, Lingui, `uqr`.
- Colours, text, radii, and shadows come only from `src/tokens/theme.css`. Never write a raw colour or a `dark:` class. Change `figma.json`, then run `task web:tokens`.
- The theme follows the system until a person picks one in the user menu. `/theme.js` applies the choice before the first paint.
- Pages before login use the entry layout. A project page uses the top bar and the project sidebar: Applications, Fleet, Insights, and Project settings at the bottom. Settings of the organisation, a project, and the account use the settings layout with a back link. `/<slug>` is a full screen. Every layout works from 320 px on.
- The top bar holds the logo, the project switcher, the disabled search and approvals, the sudo indicator, and the avatar. The user menu switches the organisation.
- The Figma frame named in the spec is the visual spec of a page. Compare the built page with it before gate B.
- Every navigation entry and user menu entry shows its 16 px icon from `ui/Icon.tsx`. A new icon exists in Figma first.
- Call the API only through the clients that buf generates. Never call `fetch` for the API.
- A route loads data and renders one feature. Features never import each other. Components in `ui/` never call the API.
- Every path after login starts with the organisation slug, or with `/admin` for superadmins. A new path at the root needs a reserved slug first. Settings are full pages with breadcrumbs. Pages before login need none.
- Every string a person reads comes from the translation catalogue.
- The login page asks for the e-mail address first. Discovery, once it exists, answers from the verified domain only, never from a user record.
- Open a return path only on the same origin.
- `/` leads to `/setup` while `GetSetupState` answers `SETUP_PHASE_REQUIRED`. `/setup` reads the token once from the URL fragment, keeps it in memory, and replaces the entry with `/setup`.
- After the setup, `/` leads to `/login` or `/admin/organisations`. A finished setup, invite, or reset of a superadmin opens `/admin/organisations`, and that of a member their organisation. Both are already logged in.
- `/setup` also serves the invite of a further superadmin, and `/reset` a new passkey. `CheckLink` answers the kind of the link.
- Superadmins log in on `/login` like everyone. `Continue` shows the password field without a call until single sign-on exists.
- `/invite` and the member form of `/reset` keep the token, the password, and the recovery codes in memory only. The browser draws the QR code itself.
- A member lands in their only organisation, or picks one on `/`. A foreign or unknown path shows one page that names no detail.
- Opening an organisation lands on `…/applications` of `GetLandingProject`. Without one, `/<slug>` shows a full screen of D-791 (D-815).
- A resource segment is `<name as slug>-<base32 ID>`. Only the ID finds the resource. An old name redirects only after the read answered.
- Hide every action whose permission `GetMyAccess` does not return. The role picker shows roles a person cannot grant as disabled, with the reason.
- `SUDO_REQUIRED` opens "Confirm it's you" in place, then repeats the same call. Passkey or authenticator code only.
- Tables show 25 rows, "1–25 of 132", and keep the tokens of earlier pages for "previous". Roles change through the row menu. Empty states sit on the canvas.
- A stale etag shows "Changed by someone else" and keeps the input.
- Inactive pages and controls send no request beyond the shell.
- A new link shows once in the link card and lives in memory only. It never reaches the history or storage.
- The UI never holds a token. The identity service sets the session cookie.
- Test only outcomes a person notices. No snapshot, style, or per-component tests for their own sake.
- Component tests use an in-memory API through `createRouterTransport` and small helpers of their own, no Testing Library. Single sign-on flows run in Playwright against `task dev` with Hydra. The flow from the setup to the second login runs in Playwright against the built binary. It has its own database and the virtual authenticator of Chrome.
