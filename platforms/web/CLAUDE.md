# platforms/web

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- One library per concern: TanStack Router, connect-query on TanStack Query, React Aria Components, Tailwind 4, TanStack Form, Lingui.
- Call the API only through the clients that buf generates. Never call `fetch` for the API.
- A route loads data and renders one feature. Features never import each other. Components in `ui/` never call the API.
- Every path after login starts with the organisation slug. Settings are full pages with breadcrumbs.
- Every string a person reads comes from the translation catalogue.
- The login page asks for the e-mail address first. Discovery answers from the verified domain only, never from a user record.
- Open a return path only on the same origin.
- The UI never holds a token. The identity service sets the session cookie.
- Test only outcomes a person notices. No snapshot, style, or per-component tests for their own sake.
- Component tests use an in-memory API through `createRouterTransport`. Login flows run in Playwright against `task dev` with Hydra.
