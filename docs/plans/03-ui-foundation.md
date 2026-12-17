# Plan 03: the setup page shows the Konfidence look in light and dark

**Slice:** ui-foundation · **Branch:** `nirnanaaa/ui-skeleton` (D-620) · **Status:** merged
**Specs:** the two of the table below. **Decisions:** D-083, D-102, D-403, D-404, D-406, D-412, D-620 to D-629

Status values: draft, approved, built, merged.

## The slice ends when the exit check passes

- Outcome: a person who picks a dark theme gets a dark page again after a reload, from its first paint.
- Exit check: test case T-1, run by `mise exec -C /Users/fkasper/orca/workspaces/konfidence-v2/ui-skeleton -- task lint test`.
- The existing tests of the setup page and the start page stay unchanged and pass.

T-1 runs in jsdom, which computes no colours. Check 1 therefore belongs to the exit check.
The orchestrator runs these checks before gate B, and again after every later fix:

1. In Chromium, `/setup` with a stored `konfidence.theme` of `dark` has the dark `surface-default` behind the form. With `light`, it has the light one. With no stored choice, it follows the emulated system theme.
2. `task web:e2e` passes with its unchanged test.
3. `task generate` leaves no difference in git.
4. A fresh export from Figma equals `figma.json`.
5. Every colour, text, radius, and shadow class in `src/` exists in `theme.css`.
6. In Chromium, the setup page and the shell scroll sideways at no width from 320 px on.
7. In Chromium, the setup page sends no request to another host.
8. `lingui:extract` leaves no new or changed `msgid` in `messages.po`.

Gate B shows screenshots of the setup page and the shell in both themes, beside the Figma drafts.
The orchestrator renders the shell from an uncommitted file, because no route shows it (D-626).

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `platforms/web/SPEC.md` | 0.4.0 | §4 (fonts, lint), §5, §5a, §5b, §9a, §10, §11 theme rows |
| `docs/specs/toolchain/SPEC.md` | 0.12.0 | TC-03, TC-54, TC-54a, TC-57, TC-58 |

## The slice leaves these cases out

- The login pages and every web §7 rule. P3 builds them from the drafts.
- The wait per submitted address of issuer spec §5 (D-627). P3 builds it.
- The other rows of web §11. They belong to P3, P4, and later slices.
- A route for the shell, and the router links inside it. P3 adds both.
- Search, the project switch, the health status, and the approval count (D-626).

## These test cases prove the slice

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| T-1 | A person picks a dark theme in the user menu and reloads. The page is dark again, from its first paint. | `platforms/web/SPEC.md` §11 | G-1 |
| T-2 | A person goes back to the theme of the system and reloads. The page follows the system again. | `platforms/web/SPEC.md` §11 | G-1 |

`src/App.test.tsx`, `src/features/setup/setup.test.tsx`, and `e2e/setup.test.ts` guard the restyled pages.

## The tasks run in waves of their dependencies

Paths start at `platforms/web/`, and a leading `/` means the root of the repository.

| ID | Files | Depends on | Spec rules |
| --- | --- | --- | --- |
| K-1 | `package.json`, `/platforms/pnpm-lock.yaml`, `vite.config.ts`, `tsconfig.json`, `eslint.config.js`, `.prettierrc.json`, `.prettierignore`, `/Taskfile.yml`, `/.github/workflows/ci.yml` | none | Web §4, §5a (fonts, licences), §10; TC-54, TC-54a, TC-57, TC-58 |
| K-2 | `scripts/tokens.ts`, `src/tokens/theme.css`, `src/index.css` | K-1 | Web §5a; TC-58 |
| K-3 | `public/theme.js`, `public/icon.svg`, `index.html`, `src/ui/theme.ts` | none | Web §5a, theme choice |
| K-4 | `src/ui/Logo.tsx`, `src/ui/Button.tsx`, `src/ui/Link.tsx`, `src/ui/TextField.tsx`, `src/ui/PasswordField.tsx`, `src/ui/CodeField.tsx`, `src/ui/Alert.tsx`, `src/ui/Progress.tsx` | K-2 | Web §5, §5a |
| K-5 | `src/ui/EntryLayout.tsx`, `src/routes/__root.tsx`, `src/features/start/start.tsx`, `src/features/setup/setup.tsx` | K-4 | Web §5b entry layout, §9a, §10 |
| K-6 | `src/ui/AppShell.tsx`, `src/ui/Navigation.tsx`, `src/ui/Breadcrumbs.tsx`, `src/ui/UserMenu.tsx` | K-3, K-4 | Web §5b app shell, §5a theme choice |
| K-7 | `src/locales/en/messages.po` | K-5, K-6 | Web §5 |

The orchestrator does two steps before the workflow, each in its own commit:

1. It writes `src/tokens/figma.json` from a fresh export.
2. It formats `src/features/setup/setup.tsx` with Prettier 3.10.2 at 100 characters.

### Versions checked against TC-03 on 2026-12-17

Each version is at least seven days old and the newest such release of its line.

| Package | Version | Kind |
| --- | --- | --- |
| `@fontsource-variable/inter` | 5.3.1 | dependency |
| `@fontsource-variable/roboto-mono` | 5.3.1 | dependency |
| `@babel/core` | 8.1.5 | development |
| `@babel/eslint-parser` | 8.1.5 | development |
| `@rolldown/plugin-babel` | 0.3.2 | development |
| `babel-plugin-react-compiler` | 1.0.0 | development |
| `eslint` | 10.16.0 | development |
| `eslint-plugin-react-hooks` | 7.1.1 | development |
| `prettier` | 3.10.2 | development |

### A scratch copy proved these facts

- Build, types, and the six existing tests pass with all versions above.
- The compiler output appears in the bundle, and the Lingui macros still expand.
- ESLint reads TypeScript only with `parserOpts.plugins`. The Babel presets alone fail.
- ESLint reports one existing error: `setup.tsx` sets state inside an effect.
- At 100 characters, Prettier changes no test file.
- `light-dark()` builds, and no default colour of Tailwind stays in the CSS.
- The user menu of React Aria works in jsdom by click, with the role `menuitemradio`.

### Contracts between the tests and the code

#### The toolchain

- `vite.config.ts` lists the plugins in this order: router, `lingui({ macroTransform: true })`, `react()`, `babel({ presets: [reactCompilerPreset()] })`, Tailwind, licences.
- The licence plugin is a small function in `vite.config.ts`. It emits `licenses/inter.txt` and `licenses/roboto-mono.txt` from the `LICENSE` files of the packages.
- `eslint.config.js` sets `requireConfigFile: false` and `babelOptions: { babelrc: false, configFile: false, parserOpts: { plugins: ["typescript", "jsx"] } }`.
- It runs `reactHooks.configs.flat.recommended.rules` on `**/*.{ts,tsx}` and `public/*.js`. It ignores `dist`, `test-results`, `playwright-report`, and `src/routeTree.gen.ts`.
- `.prettierrc.json` holds `printWidth: 100`. `.prettierignore` names `dist`, `test-results`, `playwright-report`, `src/routeTree.gen.ts`, `src/tokens`, `src/locales`, `public/icon.svg`, `*.md`, and `*.yaml`.
- `package.json` gets the scripts `lint` (`eslint .`), `format:check` (`prettier --check .`), and `tokens` (`node scripts/tokens.ts`).
- `task web:lint` runs `typecheck`, `lint`, and `format:check`.
- `task web:tokens` runs the script `tokens`, and `task generate` calls `web:tokens`.
- `tsconfig.json` includes `scripts`. The comment on `lint` in the job `web` of `ci.yml` names all three checks.

#### The theme file

`figma.json` has the keys `Primitives`, `Color`, `Layout`, `Text`, and `Shadow`.
A colour reads `{"Light": "{color/neutral-0}", "Dark": "{color/neutral-900}"}`.

| Input | Output in `theme.css` |
| --- | --- |
| `Color` `surface/default` | `--surface-default: light-dark(#ffffff, #1a1815)` on `:root`, and `--color-surface-default: var(--surface-default)` in `@theme inline` |
| `Text` `Heading/H1` | `--text-heading-h1` in rem, with `--line-height`, `--letter-spacing`, and `--font-weight` |
| `Text` families | `--font-sans` with `"Inter Variable"`, and `--font-mono` with `"Roboto Mono Variable"`, each with system fonts behind it |
| `Layout` `radius/md` | `--radius-md: 10px` |
| `Layout` `space/1` | `--spacing: 4px`. The generator fails when `space/N` is not N times `space/1`. |
| `Shadow` `Shadow/md` | `--shadow-md` with every layer |

- A slash becomes a dash, and the result is lower case.
- `@theme` first resets `--color-*`, `--font-*`, `--text-*`, `--radius-*`, `--shadow-*`, `--inset-shadow-*`, `--drop-shadow-*`, and `--text-shadow-*` to `initial`.
- `:root` sets `color-scheme: light dark`. `:root[data-theme="light"]` sets `light`, and `:root[data-theme="dark"]` sets `dark`.
- Each error of the generator names the token that caused it.
- Classes then read `bg-surface-default`, `text-text-primary`, `border-border-strong`, `text-heading-h1`, and `rounded-md`.

#### The theme choice

- `src/ui/theme.ts` exports `type ThemeChoice = "system" | "light" | "dark"`, `currentTheme(): ThemeChoice`, and `chooseTheme(choice: ThemeChoice): void`.
- `chooseTheme` sets or removes `data-theme` on `<html>` and the key `konfidence.theme`. It still changes the page when the browser blocks the storage.
- `public/theme.js` is a classic script without imports. It applies a stored `light` or `dark` and ignores everything else.
- `index.html` loads it in `<head>` as `<script src="/theme.js"></script>`, and links `/icon.svg` as the icon.
- `icon.svg` is a copy of `main:apps/konfidence-ui/static/logos/icon.svg`.

#### The components

| Component | Props |
| --- | --- |
| `Logo` | `className?`. One inline SVG with `currentColor`, the role `img`, and the name `Konfidence`. The paths come from `main:apps/konfidence-ui/static/logos/logo-light.svg`. |
| `Button` | the props of React Aria, and `variant?: "primary" \| "secondary"`, with `primary` as the default |
| `Link` | the props of the React Aria link |
| `TextField` | as today |
| `PasswordField` | `label`, `value`, `onChange`, `onBlur?`, `autoComplete?`, `error?`, `isDisabled?`. A toggle button reads "Show" or "Hide". |
| `CodeField` | as `PasswordField`, without `autoComplete` and the toggle. It sets `inputMode="numeric"` and `autoComplete="one-time-code"`. |
| `Alert` | `children`, and `tone?: "error" \| "warning"`, with `error` as the default |
| `Progress` | `label`. An indeterminate React Aria progress bar. |

A shared text of a component comes from Lingui. Every other text comes from the caller.

#### The entry layout

- `EntryLayout` takes `title?`, `subtitle?`, and `children?`. It renders one `main`, and an `h1` only for a `title`.
- The start page and the setup page use it for every state. `Page` in `setup.tsx` goes away.
- `__root.tsx` sets the page colour, the text colour, and the body text style, and renders the outlet.
- The setup form gets the new subtitle "Create the first superadmin with a passkey.". No other text changes.
- `setup.tsx` keeps the previous fragment in state and compares it while it renders. A new fragment sets the token and the outcome there. The effect only navigates.

#### The app shell

```ts
type NavEntry = { label: string; href: string; icon?: ReactNode };
type AppShellProps = {
  navigation: { deliver: NavEntry[]; observe: NavEntry[]; insight: NavEntry[]; settings: NavEntry };
  currentHref: string;
  breadcrumbs: { label: string; href?: string }[];
  person: { name: string };
  organisations: { name: string; href: string; isCurrent: boolean }[];
  onLogout: () => void;
  children: ReactNode;
};
```

- `src/ui/AppShell.tsx` exports `AppShell` and both types.
- The shell hides a group without entries. The entry of `currentHref` carries `aria-current="page"`.
- The button of the user menu has the name "User menu" and shows the initials of the person.
- The theme entries are "System", "Light", and "Dark", with the role `menuitemradio`. The last entry is "Log out".
- Below 1024 px, the button "Open navigation" opens the same navigation in a React Aria modal.

#### The test group

- The test renders `AppShell` inside `I18nProvider`, with the catalogue that `App.tsx` loads.
- It picks the theme through the user menu, then unmounts the shell.
- Its reload clears `data-theme` and runs each blocking script that `index.html` names in `<head>`, from `public/`. A missing script tag then fails the test.
- It expects `data-theme` on `<html>`, because jsdom computes no theme colours.
- Prettier breaks its lines at 100 characters.

### Measurements from Figma

Every value names a token or a number of pixels. The order of a padding is vertical, then horizontal.

| Part | Look |
| --- | --- |
| Button, all | padding 9/16, gap 7, radius md, text `compact-strong`, shadow xs |
| Button, primary | gradient from `accent-primary` to `accent-primary-hover`, text `text-on-accent` |
| Button, secondary | `surface-default`, 1 px `border-default`, text `text-primary` |
| Button, disabled | `surface-sunken`, 1 px `border-subtle`, text `text-disabled`, no shadow |
| Field label | `compact-strong`, `text-primary`, 4 px above the input |
| Input | height 40, padding 0/12, radius md, `surface-default`, 1 px `border-strong`, text `body-regular` |
| Input, focus | 2 px `border-focus` |
| Input, error | 1 px `status-error-solid`, message in `meta-regular` and `status-error-fg` |
| Input, disabled | `surface-subtle`, 1 px `border-default`, text `text-secondary` |
| Show and Hide | `compact-regular`, `text-link`, at the right end of the input |
| Code input | text `mono-meta` |
| Alert | padding 12/12, radius md, `body-regular`, `status-error-*` or `status-warning-*` for `fg` and `bg` |
| Link | `compact-strong`, `text-link` |
| Progress | height 4, radius pill, `surface-sunken`, bar `accent-primary` |
| Brand line, both layouts | height 4, gradient `accent-primary` at 0 %, `accent-primary-hover` at 42 %, `accent-secondary` at 100 % |
| Brand panel | width 560, padding 48, `surface-brand`, logo 24 high, centred vertically, at the left |
| Brand strip, narrow | height 64, padding 16, logo 20 high |
| Entry content | `surface-default`, width up to 360, centred, padding 32 wide and 16 narrow |
| Entry gaps | 8 title to subtitle, 24 between blocks, 16 between fields |
| Title and subtitle | `heading-h1`, and `body-regular` in `text-secondary` |
| Entry button | full width |
| Top bar | height 52, padding 0/20 wide and 0/16 narrow, `surface-default`, 1 px `border-subtle` below, logo 20 high |
| Avatar | 32 round, `accent-secondary`, `meta-strong`, `text-inverse` |
| Sidebar | width 224, padding 8/12/16/12, gap 2, `surface-default`, 1 px `border-subtle` at the right |
| Group label | padding 12/0/4/12, `label-eyebrow`, `text-secondary`, upper case |
| Navigation entry | height 36, padding 8/12, gap 10, radius md, icon 16, `compact-regular`, `text-secondary` |
| Current entry | `surface-selection`, `compact-strong`, `text-selection`, a 3 by 20 bar in `accent-primary` at the left |
| Settings | at the bottom, 8 below a 1 px `border-subtle` line |
| Content | `surface-canvas`, padding 24/32 wide and 16/16 narrow, gap 12 |
| Breadcrumbs | `compact-regular`, gap 8, links in `text-link`, "/" in `text-secondary`, last in `text-primary` |
| User menu | width 288, padding 8, radius lg, `surface-default`, 1 px `border-default`, shadow md |
| Menu entry | padding 8/12, radius md, `compact-regular`, `text-primary` |
| Chosen menu entry | `surface-selection`, `compact-strong`, `text-selection`, a check mark at the right |

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "ui-foundation",
  "checkout": "/Users/fkasper/orca/workspaces/konfidence-v2/ui-skeleton",
  "plan": "/Users/fkasper/orca/workspaces/konfidence-v2/ui-skeleton/docs/plans/03-ui-foundation.md",
  "scope": "web",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-1",
      "cases": [
        "T-1",
        "T-2"
      ],
      "files": [
        "platforms/web/src/ui/AppShell.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ]
    }
  ],
  "tasks": [
    {
      "id": "K-1",
      "files": [
        "platforms/web/package.json",
        "platforms/pnpm-lock.yaml",
        "platforms/web/vite.config.ts",
        "platforms/web/tsconfig.json",
        "platforms/web/eslint.config.js",
        "platforms/web/.prettierrc.json",
        "platforms/web/.prettierignore",
        "Taskfile.yml",
        ".github/workflows/ci.yml"
      ],
      "dependsOn": [],
      "specs": [
        "platforms/web/SPEC.md",
        "docs/specs/toolchain/SPEC.md"
      ],
      "rules": "Web §4, §5a (fonts, licences), §10; TC-54, TC-54a, TC-57, TC-58. Build the toolchain as the plan sections \"Versions\" and \"The toolchain\" state. Update the lockfile with: mise exec -C /Users/fkasper/orca/workspaces/konfidence-v2/ui-skeleton -- pnpm -C /Users/fkasper/orca/workspaces/konfidence-v2/ui-skeleton/platforms install --no-frozen-lockfile."
    },
    {
      "id": "K-2",
      "files": [
        "platforms/web/scripts/tokens.ts",
        "platforms/web/src/tokens/theme.css",
        "platforms/web/src/index.css"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "docs/specs/toolchain/SPEC.md"
      ],
      "rules": "Web §5a; TC-58. Write the generator as the plan section \"The theme file\" states, run task web:tokens, and import the result and both fonts in index.css. figma.json exists already; never change it."
    },
    {
      "id": "K-3",
      "files": [
        "platforms/web/public/theme.js",
        "platforms/web/public/icon.svg",
        "platforms/web/index.html",
        "platforms/web/src/ui/theme.ts"
      ],
      "dependsOn": [],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "Web §5a, theme choice. Build the plan section \"The theme choice\"."
    },
    {
      "id": "K-4",
      "files": [
        "platforms/web/src/ui/Logo.tsx",
        "platforms/web/src/ui/Button.tsx",
        "platforms/web/src/ui/Link.tsx",
        "platforms/web/src/ui/TextField.tsx",
        "platforms/web/src/ui/PasswordField.tsx",
        "platforms/web/src/ui/CodeField.tsx",
        "platforms/web/src/ui/Alert.tsx",
        "platforms/web/src/ui/Progress.tsx"
      ],
      "dependsOn": [
        "K-2"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "Web §5, §5a. Build the components of the plan sections \"The components\" and \"Measurements from Figma\". Keep the props that TextField, Button, and Alert have today."
    },
    {
      "id": "K-5",
      "files": [
        "platforms/web/src/ui/EntryLayout.tsx",
        "platforms/web/src/routes/__root.tsx",
        "platforms/web/src/features/start/start.tsx",
        "platforms/web/src/features/setup/setup.tsx"
      ],
      "dependsOn": [
        "K-4"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "Web §5b entry layout, §9a, §10. Build the plan section \"The entry layout\". Keep every text, state, and call of both pages."
    },
    {
      "id": "K-6",
      "files": [
        "platforms/web/src/ui/AppShell.tsx",
        "platforms/web/src/ui/Navigation.tsx",
        "platforms/web/src/ui/Breadcrumbs.tsx",
        "platforms/web/src/ui/UserMenu.tsx"
      ],
      "dependsOn": [
        "K-3",
        "K-4"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "Web §5b app shell, §5a theme choice. Build the plan section \"The app shell\". Add no route and no sample data."
    },
    {
      "id": "K-7",
      "files": [
        "platforms/web/src/locales/en/messages.po"
      ],
      "dependsOn": [
        "K-5",
        "K-6"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "Web §5, the rule on the Lingui catalogue. Run: mise exec -C /Users/fkasper/orca/workspaces/konfidence-v2/ui-skeleton -- pnpm -C /Users/fkasper/orca/workspaces/konfidence-v2/ui-skeleton/platforms --filter web run lingui:extract. Change nothing by hand."
    }
  ]
}
```

## The operator decided the open questions at gate A

The operator approved every recommendation on 2026-12-17.

- The primary button uses `accent-primary` to `accent-primary-hover`. The Figma button follows at gate B.
- The code uses `surface-selection` and `text-selection`. The two Figma variables follow at gate B.
- `PasswordField` and `CodeField` belong to this slice, although P3 uses them first.

## The operator decided the findings at gate B

The operator approved every recommendation on 2026-12-17.

- D-630 and D-631 close two gaps in the login rules. P3 builds them.
- Issue 590 tracks the late answer of an old setup link and the test of the browser history.
- P3 tests the theme colours in Playwright, once a route shows the shell.
