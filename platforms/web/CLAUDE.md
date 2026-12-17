# platforms/web

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- One library per concern: TanStack Router, connect-query on TanStack Query, React Aria Components, Tailwind 4, TanStack Form, Lingui.
- Colours, text, radii, and shadows come only from `src/tokens/theme.css`. Never write a raw colour or a `dark:` class. Change `figma.json`, then run `task web:tokens`.
- The theme follows the system until a person picks one in the user menu. `/theme.js` applies the choice before the first paint.
- Pages before login use the entry layout, pages after login the app shell. Both work from 320 px on.
- Call the API only through the clients that buf generates. Never call `fetch` for the API.
- A route loads data and renders one feature. Features never import each other. Components in `ui/` never call the API.
- Every path after login starts with the organisation slug. Settings are full pages with breadcrumbs. Pages before login need none.
- Every string a person reads comes from the translation catalogue.
- The login page asks for the e-mail address first. Discovery answers from the verified domain only, never from a user record.
- Open a return path only on the same origin.
- `/` leads to `/setup` while `GetSetupState` answers `SETUP_PHASE_REQUIRED`. `/setup` reads the token once from the URL fragment, keeps it in memory, and replaces the entry with `/setup`.
- A finished setup creates no session. The page then says that the installation needs no further setup.
- Superadmins log in on `/login` like everyone. No route exists for them alone.
- The UI never holds a token. The identity service sets the session cookie.
- Test only outcomes a person notices. No snapshot, style, or per-component tests for their own sake.
- Component tests use an in-memory API through `createRouterTransport` and small helpers of their own, no Testing Library. Login flows run in Playwright against `task dev` with Hydra. The setup flow runs in Playwright against the built binary with its own database and the virtual authenticator of Chrome.
