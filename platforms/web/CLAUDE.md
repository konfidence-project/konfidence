# platforms/web

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- One library per concern: TanStack Router, connect-query on TanStack Query, React Aria Components, Tailwind 4, TanStack Form, Lingui, `uqr`.
- Colours, text, radii, and shadows come only from `src/tokens/theme.css`. Never write a raw colour or a `dark:` class. Change `figma.json`, then run `task web:tokens`.
- The theme follows the system until a person picks one in the user menu. `/theme.js` applies the choice before the first paint.
- Pages before login use the entry layout, pages after login the app shell. Both work from 320 px on.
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
- A new link shows once in the link card and lives in memory only. It never reaches the history or storage.
- The UI never holds a token. The identity service sets the session cookie.
- Test only outcomes a person notices. No snapshot, style, or per-component tests for their own sake.
- Component tests use an in-memory API through `createRouterTransport` and small helpers of their own, no Testing Library. Single sign-on flows run in Playwright against `task dev` with Hydra. The flow from the setup to the second login runs in Playwright against the built binary. It has its own database and the virtual authenticator of Chrome.
