# Plan 11: a Developer creates an application in the wizard and lands on its overview

**Slice:** application-wizard · **Branch:** `feat/application-wizard` · **Status:** merged
**Specs:** the six specs of the next section · **Decisions:** D-822 to D-848, D-919 to D-941

Status values: draft, approved, built, merged.

The slice ends with a fast-forward of the local `v2`. It opens no pull request.

## The slice ends when the exit check passes

- Outcome: a Developer creates an application in the wizard, leaves and resumes the draft, and lands on the overview.
- Exit check 1: test case X-1, run by `mise exec -C /Users/fkasper/src/github.com/konfidence-project/konfidence-v2 -- task web:e2e`.
- Exit check 2: `mise exec -C /Users/fkasper/src/github.com/konfidence-project/konfidence-v2 -- task lint test`.
- `task lint test` runs no Playwright. The orchestrator runs `task web:e2e` after the workflow. CI runs it only after a push.

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `platforms/web/SPEC.md` | 0.9.0 | §4 the graph row, §5b, §5e, §5f, §6, §9j to §9n, §11 the new rows |
| `docs/specs/public-api/SPEC.md` | 0.8.0 | §8 masks, §11, §14 the two new rows |
| `controlplane/core/internal/application/SPEC.md` | 0.3.1 | §5 to §9 the input rules |
| `controlplane/core/internal/repository/SPEC.md` | 0.2.3 | §6 and §7 the input rules |
| `controlplane/core/internal/landscape/SPEC.md` | 0.2.4 | §5 the input rules of groups |
| `controlplane/core/internal/project/SPEC.md` | 0.1.0 | §7 the mask rule |

## The slice leaves these cases out

- The scanner, the scan state, and releases, which plan 12 and later slices cover. Frames A8 and AT1 belong to them.
- Grant mode and enrolment, which M3 covers (D-919).
- The pages that create landscapes and landscape groups. X-1 creates them over the API.
- The six inactive sections of the application settings (D-926).
- Findings F-1 and F-2 of plan 10. They stay open there.

## These test cases prove the slice

Each case comes from the test table of its spec. X-1 is the exit check.
A test description uses the terms of the glossary, never a field, method, or type name (TC-35).

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| X-1 | the flow of web §11 goes on: the Administrator creates landscapes of two landscape groups over the API. The Developer starts the wizard, creates a credential and a repository in place, and leaves. They resume from the draft on the Applications page, pick both groups, connect the two rings, review, and create. The overview shows both rings as "never used", and the Applications page shows no draft | web §11 | G-e2e |
| W-20 | a person opens an application on a phone: the rings show as a list in rollout order, and the page does not scroll sideways | web §9m, §11 | G-e2e |
| V-1 | a client updates only the description of a resource: the update works without the name, and the name stays | public API §8, §14 | G-api |
| V-2 | a request with a NUL character in a name, a description, or a draft: `invalid_argument` with `INVALID_REQUEST`, and nothing is stored | public API §11, §14 | G-api |
| W-1 | a Developer leaves the wizard in step 3 and continues from the Applications page: step 3 opens with every input of the earlier steps | web §9k, §9l.1, §11 | G-web-draft |
| W-2 | a Developer adds an application while their draft exists: the wizard opens that draft, and nothing is lost | web §9k, §11 | G-web-draft |
| W-3 | a Developer discards their draft: after the confirmation, the draft is gone from the Applications page | web §9k, §11 | G-web-draft |
| W-4 | a person opens a draft that the UI cannot read: the page says so and offers only to discard it | web §9l.1, §11 | G-web-draft |
| W-5 | a Viewer opens Applications: the list shows, without a button to add and without a draft | web §9k, §11 | G-web-draft |
| W-15 | a Developer reviews two rings without an edge: the review warns that both start at the same time | web §9l.5, §11 | G-web-draft |
| W-16 | a Developer creates an application under a taken name: step 1 opens with the error at the name, and the draft stays | web §9l.5, §11 | G-web-draft |
| W-17 | a save of the draft is still running when the Developer creates: the application exists, and no draft comes back | web §9l.5, §11 | G-web-draft |
| W-18 | the answer of a create is lost, and the Developer tries again: one application exists, and its overview opens | web §9l.5, §11 | G-web-draft |
| W-6 | a Developer creates a credential in the sources step and leaves: the new credential is chosen, and the saved draft holds no secret | web §9l.1, §9l.2, §11 | G-web-sources |
| W-7 | a Developer picks a taken name for a credential: the error shows at the name, and every input stays | web §9l.2, §11 | G-web-sources |
| W-8 | a Developer types the URL of a known repository: its stored credential shows, and another choice warns that it affects other applications | web §9l.2, §11 | G-web-sources |
| W-9 | a Developer gives a values source the file `README.md`: the error shows at the files, and the step stays open | web §9l.2, §11 | G-web-sources |
| W-22 | a Developer saves sources after someone else changed them: "Changed by someone else" shows, and the input stays | web §9n, §11 | G-web-sources |
| W-10 | an organisation without landscapes: the step says that an Administrator adds them, and the draft stays | web §9l.3, §11 | G-web-graph |
| W-11 | a Developer picks two groups that share a landscape: the summary counts the shared landscape once | web §9l.3, §11 | G-web-graph |
| W-12 | a Developer connects and renames rings with the keyboard alone: the review shows the rings and their order | web §9l.4, §11 | G-web-graph |
| W-13 | a Developer takes a landscape group out of its ring and continues: the step names the target that is left over and stays open | web §9l.4, §11 | G-web-graph |
| W-14 | a ring that would close a cycle: "Deploys after" shows it disabled | web §9l.4, §11 | G-web-graph |
| W-19 | a person opens a new application: each ring shows "never used", and the order of the rings shows | web §9m, §11 | G-web-graph |
| W-21 | a Developer renames an application: the address and the overview carry the new name | web §9n, §11 | G-web-graph |

- V-1 updates a project, an application, and a landscape group.
- V-2 sends the NUL in the name and the description of a project. It also sends one in a value and one in a key of a draft.
- Three tests of earlier slices expect "No applications": `projects.test.tsx`, `invite.test.tsx`, and `login.test.tsx`.
  Their API in memory knows no applications. Before the build, the orchestrator adds an empty answer of `ListApplications` in its own commit. No expectation changes.
- G-e2e replaces nothing of the earlier flow. X-1 and W-20 follow after the Developer lands on the Applications page.

## The tasks run in waves of their dependencies

The path prefix `platforms/web/src/` is left out. The JSON below holds the full paths.

| ID | Files | Depends on | Spec rules |
| --- | --- | --- | --- |
| K-1 | `proto/konfidence/application/v1alpha1/application_service.proto`, `proto/konfidence/repository/v1alpha1/repository_service.proto`, `proto/konfidence/landscape/v1alpha1/landscape_service.proto`, `proto/konfidence/project/v1alpha1/project_service.proto`, `api/konfidence/`, `platforms/kden-api/src/`, `controlplane/core/internal/apidoc/openapi.json` | none | Public API §8 and §11. Build the CEL rules of the section "The schema rules". Generate as that section states. |
| K-2 | `controlplane/core/internal/validation/validation.go` | none | Public API §11: refuse U+0000 in any string, map key, and Struct string, in `validate`, for unary and stream requests. Name the field path. Never echo the value. |
| K-3 | `controlplane/core/internal/application/` | K-1 | Application §5 to §9, public API §11. Remove each Go check that the schema now holds. Keep every check of the table in public API §11, the parse of IDs and etags, and every check against stored rows. |
| K-4 | `controlplane/core/internal/repository/`, `controlplane/core/internal/landscape/`, `controlplane/core/internal/project/` | K-1 | The same as K-3 for repository §6 and §7, landscape §5, and project §7. `canonicalURL` still builds the stored form, and the shape of a secret stays in Go. |
| K-5 | `ui/Icon.tsx`, `ui/Page.tsx`, `ui/AppShell.tsx`, `ui/Navigation.tsx`, `ui/Table.tsx`, `ui/TextField.tsx`, `ui/apiError.ts`, `ui/Select.tsx`, `ui/MultiSelect.tsx`, `ui/Segmented.tsx`, `ui/TextArea.tsx`, `ui/CheckList.tsx`, `ui/RadioCards.tsx`, `ui/Card.tsx`, `ui/ConfirmDialog.tsx`, `ui/Steps.tsx` | none | Web §5b, §5f, §9j, §9l, §9m. Build the shared components of the section "The UI contracts". Frames A1 to A4, A9, and A10. |
| K-6 | `ui/RingGraph.tsx`, `ui/ringLayout.ts` | none | Web §9m, the rules for the graph and for a narrow screen. Build `RingGraph` of the section "The UI contracts". Frames A5, A7, and AT2. |
| K-7 | `features/session/project.ts`, `features/session/shell.tsx`, `features/session/session.tsx`, `features/projects/projects.tsx`, `features/projects/general.tsx`, `features/projects/inactive.tsx`, `features/projects/applications.tsx` | none | Web §5, §6. Move `projectHref` and `useProjectCrumbs` into `session/project.ts`, and add `useProjectPermissions`. Delete `projects/applications.tsx`. K-15 repairs its route. |
| K-8 | `features/applications/draftBody.ts`, `features/applications/graph.ts`, `features/applications/targets.ts`, `features/applications/rules.ts` | K-1, K-5 | Web §9l.1, §9l.3, §9l.4. Pure functions without React, as the section "The UI contracts" lists them. |
| K-9 | `features/applications/wizard.tsx`, `features/applications/api.ts` | K-5, K-7, K-8 | Web §9l, §9l.1, §9m for the narrow list of steps. The provider holds the draft and its saves. `api.ts` holds the reads over all pages and the invalidation of the queries. |
| K-10 | `features/applications/sourceFields.tsx`, `features/applications/credentialForm.tsx`, `features/applications/saveRepositories.ts` | K-5, K-8, K-9 | Web §9l.2, also for §9n. The cards and the form of frames A2, A3, and A9. They take their value and a change function, and know neither the wizard nor the settings. |
| K-11 | `features/applications/stepApplication.tsx`, `features/applications/stepSources.tsx` | K-9, K-10 | Web §9l for steps 1 and 2, frames A1, A2, and A3. |
| K-12 | `features/applications/stepLandscapes.tsx`, `features/applications/stepGraph.tsx`, `features/applications/stepReview.tsx` | K-6, K-9 | Web §9l.3 to §9l.5, frames A4, A5, and A6. |
| K-13 | `features/applications/applications.tsx` | K-5, K-7, K-9 | Web §9k, frame A10. |
| K-14 | `features/applications/overview.tsx`, `features/applications/settingsShell.tsx`, `features/applications/settingsGeneral.tsx`, `features/applications/settingsSources.tsx` | K-6, K-7, K-9, K-10 | Web §5e, §5f, §6, §9m, §9n, frames A7, AT2, and A9. General copies the form of `projects/general.tsx`, frame P3. |
| K-15 | `routes/$slug/projects.$project.applications*.tsx`, `routeTree.gen.ts`, `locales/` | K-11, K-12, K-13, K-14 | Web §5, §6. One thin route per path of §6. Delete `projects.$project.applications.tsx`. Write the route tree and the catalogue as the section "The UI contracts" states. |

## The schema rules

K-1 writes these rules. A rule on a field keeps the field in the answer, so prefer it over a rule on the message.

| Place | Rule |
| --- | --- |
| `Source` | the kind is `GIT` (D-823); a chart source has one path; every path of a values source ends in `.yaml` or `.yml` |
| `CreateApplicationRequest.application`, `ReplaceSourcesRequest.sources` | exactly one chart source |
| `CreateApplicationRequest.application` | a name, at least one source, and a graph |
| `Graph` | ring names are unique; every edge names two existing rings; no edge repeats; at most 1225 edges |
| `Values` | `application_id` and `scope_id` fit the level (application §8) |
| `CreateRepositoryRequest.repository` | a URL |
| `Repository.url` | empty, or a URL form of repository §6 |
| `Landscape.labels`, `LandscapeGroup.selector` | a key has the form that `validKey` accepts today: a prefix of at most 253 characters and a name of at most 63 |
| `Credential` | both App IDs for a GitHub App, and none for another kind |
| `update_mask` of `UpdateApplication`, `UpdateProject`, `UpdateLandscapeGroup`, `UpdateRepository` | required, with one path at least, and only the paths that the handler accepts today |
| `Application.name`, `Project.name`, `LandscapeGroup.name`, `LandscapeGroup.selector` | `IGNORE_IF_ZERO_VALUE` |
| the create request of these three messages | the name, and for a group the selector |
| the update request of these three messages | a masked name or selector is not empty |

- `~/go/bin` holds older plugins. Run `task generate` through mise with every `go/bin` folder of the home directory removed from `PATH`.
- After the run, `git diff` MUST show no change of an import from `connectrpc.com/connect/v2` to version 1.

## The UI contracts

The frames lie as PNG files in `/Users/fkasper/src/github.com/konfidence-project/konfidence-v2/tmp/figma-11/`, such as `A1.png`. Git ignores that folder. Read the frame before you build the page.
The specs win over a frame. Web §9k, §9m, and D-934 name what a frame shows and the UI leaves out.

**Components in `ui/`.** They take values and functions, and never call the API.

| Component | Contract |
| --- | --- |
| `Page` | the new optional prop `navigation` replaces the navigation of the shell; `eyebrow` stands above the title, such as "Step 2 of 5" |
| `Steps` | a navigation with back link, title, state line, and steps as done, current, or upcoming; `AppShell` accepts it |
| `Select`, `MultiSelect` | React Aria `Select` with one or several values; an option carries `id`, `label`, and `isDisabled` |
| `Segmented`, `RadioCards` | React Aria radio groups, as in frames A2 and A3 |
| `CheckList` | rows with a checkbox, a name, a detail, and a trailing text, as in frame A4 |
| `TextArea` | as `TextField`, with several lines, and `monospace` |
| `Card`, `ConfirmDialog` | the card of the frames, and a dialog with one action and "Cancel" |
| `Table` | `leadingRow`, one row in the selection colour that counts in no range |
| `Icon` | `share`, with the path of Figma node `249:1016` below |
| `apiError.ts` | `violations(schema, init)` returns the path and the rule ID of each violation |
| `RingGraph` | `rings: { name, landscapes, after }[]`, `selected`, and `onSelect`; without `onSelect` a ring is no button |

The path of the icon `share`, with the stroke of `Icon.tsx`:

```text
M5.3 8a1.8 1.8 0 1 1-3.6 0 1.8 1.8 0 0 1 3.6 0zM14.3 3.5a1.8 1.8 0 1 1-3.6 0 1.8 1.8 0 0 1 3.6 0z
M14.3 12.5a1.8 1.8 0 1 1-3.6 0 1.8 1.8 0 0 1 3.6 0zM5.2 7.2l5.6-3M5.2 8.8l5.6 3
```

- `RingGraph` reads the width through `matchMedia` and `ResizeObserver`. Without them, as in jsdom, it draws the graph at 100 %.
- It renders either the drawing or the list, never both.

**Functions in `features/applications/`.**

| File | Content |
| --- | --- |
| `draftBody.ts` | the type of web §9l.1, `emptyDraft`, `readDraft` (undefined for another version or shape), `writeDraft` |
| `graph.ts` | `pickTarget`, `dropTarget`, `holdTargets`, `setPredecessors`, `renameRing`, `addRing`, `removeRing`, `leftOver`, `closesCycle`, `startRings` |
| `targets.ts` | `matches(labels, selector)`, `countLandscapes(targets)`, `filterTargets(text)` |
| `rules.ts` | one check per step over `violations`; it returns the text of each error by field |
| `wizard.tsx` | `WizardProvider`, `useWizard()` with `draft`, `edit`, `goTo`, `flush`, `discard`, and `WizardStep`, the frame of a step with its buttons |
| `saveRepositories.ts` | creates or updates the repositories of a list of sources, and returns the sources with their IDs (web §9l.2) |

- Every change of the step adds a history entry. The back button of the browser then opens the step before (D-925).
- The redirects of `new` and of a step beyond the reached one replace their entry.
- Each entry of the wizard carries the history index of its first entry in its state. A reload keeps it.
- After the create, the wizard goes back to that first entry, and the overview replaces it. Going back then opens the page before the wizard (web §9l.5).
- `edit` starts the timer of 2 s. `flush` saves at once and waits. An unmount of the provider flushes too.
- The create waits for a running save, then stops every later one. It keeps its request ID in memory for the same input.
- An application segment uses the prefix `app`. `GetApplication` that ends in `not_found` shows `MissingRoute`.

**Names that tests use.** A control carries this accessible name.

| Place | Names |
| --- | --- |
| Applications page | links "Add an application" and "Continue"; button "Discard" |
| Confirmation | dialog "Discard draft?", buttons "Discard draft" and "Cancel" |
| Every step | button "Discard draft"; steps 2 to 5 "Back"; steps 1 to 4 "Continue" |
| Step 1 | fields "Name" and "Description (optional)" |
| Step 2 | radio groups "Kind" and "Follows"; fields "Repository", "Branch" or "Tag pattern", "Chart path"; select "Credential" |
| Credential options | "Public repository", "<name> · GitHub App", "<name> · Personal Access Token", "<name> · SSH key", "New credential" |
| New credential | group "New credential" with the radio group "Kind of credential"; fields "Name", "App ID", "Installation ID", and "Private key" or "Token"; buttons "Create credential" and "Cancel" |
| Values sources | button "Add values source"; group "Values source <n>" with the fields of step 2, "Files" for the paths, and the button "Done"; a closed row has "Edit" and "Remove" |
| Step 3 | field "Filter"; one checkbox per group with its name; button "Add landscape"; dialog "Add landscape" with the field "Search" and the button "Add" |
| Step 3 summary | a status such as "2 groups · 1 single landscape · 3 landscapes" |
| Step 4 | one button per ring; button "Add ring"; group "Ring <name>" with the field "Name", the selects "Holds" and "Deploys after", and the button "Remove ring" |
| Options of "Holds" | "Group <name>" and "Landscape <name>", each followed by the number of landscapes |
| A ring in every graph | "<name>, <n> landscapes, never used, deploys after <a> and <b>", or "deploys first" |
| Step 5 | button "Create application"; a button "Edit <card>" per card |
| Overview | link "Settings"; tabs "Overview" and "Releases" |
| Settings | General: "Name", "Description", "Save". Sources: "Save changes" and "Discard" |

- A values source edits the draft in place, so leaving the step keeps its input. "Done" checks it and closes it.
- `Continue` opens a values source that holds an error.

**Generated files.** K-15 alone writes them.

- `task web:test` writes `routeTree.gen.ts` through the Vite plugin. Run it before `task web:build`, because the build checks the types first.
- `mise exec -C /Users/fkasper/src/github.com/konfidence-project/konfidence-v2 -- pnpm --dir platforms --filter web run lingui:extract` writes the catalogue.

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "application-wizard",
  "checkout": "/Users/fkasper/src/github.com/konfidence-project/konfidence-v2",
  "plan": "/Users/fkasper/src/github.com/konfidence-project/konfidence-v2/docs/plans/11-application-wizard.md",
  "scope": "web",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-e2e",
      "cases": [
        "X-1",
        "W-20"
      ],
      "files": [
        "platforms/web/e2e/setup.test.ts"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/application/SPEC.md",
        "controlplane/core/internal/repository/SPEC.md",
        "controlplane/core/internal/landscape/SPEC.md"
      ]
    },
    {
      "id": "G-api",
      "cases": [
        "V-1",
        "V-2"
      ],
      "files": [
        "controlplane/core/input_rules_test.go"
      ],
      "specs": [
        "docs/specs/public-api/SPEC.md",
        "controlplane/core/internal/application/SPEC.md",
        "controlplane/core/internal/repository/SPEC.md",
        "controlplane/core/internal/landscape/SPEC.md",
        "controlplane/core/internal/project/SPEC.md"
      ]
    },
    {
      "id": "G-web-draft",
      "cases": [
        "W-1",
        "W-2",
        "W-3",
        "W-4",
        "W-5",
        "W-15",
        "W-16",
        "W-17",
        "W-18"
      ],
      "files": [
        "platforms/web/src/features/applications/draft.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/application/SPEC.md"
      ]
    },
    {
      "id": "G-web-sources",
      "cases": [
        "W-6",
        "W-7",
        "W-8",
        "W-9",
        "W-22"
      ],
      "files": [
        "platforms/web/src/features/applications/sources.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/repository/SPEC.md"
      ]
    },
    {
      "id": "G-web-graph",
      "cases": [
        "W-10",
        "W-11",
        "W-12",
        "W-13",
        "W-14",
        "W-19",
        "W-21"
      ],
      "files": [
        "platforms/web/src/features/applications/graph.test.tsx"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/landscape/SPEC.md"
      ]
    }
  ],
  "tasks": [
    {
      "id": "K-1",
      "files": [
        "proto/konfidence/application/v1alpha1/application_service.proto",
        "proto/konfidence/repository/v1alpha1/repository_service.proto",
        "proto/konfidence/landscape/v1alpha1/landscape_service.proto",
        "proto/konfidence/project/v1alpha1/project_service.proto",
        "api/konfidence/",
        "platforms/kden-api/src/",
        "controlplane/core/internal/apidoc/openapi.json"
      ],
      "dependsOn": [],
      "specs": [
        "docs/specs/public-api/SPEC.md",
        "controlplane/core/internal/application/SPEC.md",
        "controlplane/core/internal/repository/SPEC.md",
        "controlplane/core/internal/landscape/SPEC.md",
        "controlplane/core/internal/project/SPEC.md"
      ],
      "rules": "See plan row K-1 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-2",
      "files": [
        "controlplane/core/internal/validation/validation.go"
      ],
      "dependsOn": [],
      "specs": [
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "See plan row K-2 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-3",
      "files": [
        "controlplane/core/internal/application/"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/core/internal/application/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "See plan row K-3 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-4",
      "files": [
        "controlplane/core/internal/repository/",
        "controlplane/core/internal/landscape/",
        "controlplane/core/internal/project/"
      ],
      "dependsOn": [
        "K-1"
      ],
      "specs": [
        "controlplane/core/internal/repository/SPEC.md",
        "controlplane/core/internal/landscape/SPEC.md",
        "controlplane/core/internal/project/SPEC.md",
        "docs/specs/public-api/SPEC.md"
      ],
      "rules": "See plan row K-4 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-5",
      "files": [
        "platforms/web/src/ui/Icon.tsx",
        "platforms/web/src/ui/Page.tsx",
        "platforms/web/src/ui/AppShell.tsx",
        "platforms/web/src/ui/Navigation.tsx",
        "platforms/web/src/ui/Table.tsx",
        "platforms/web/src/ui/TextField.tsx",
        "platforms/web/src/ui/apiError.ts",
        "platforms/web/src/ui/Select.tsx",
        "platforms/web/src/ui/MultiSelect.tsx",
        "platforms/web/src/ui/Segmented.tsx",
        "platforms/web/src/ui/TextArea.tsx",
        "platforms/web/src/ui/CheckList.tsx",
        "platforms/web/src/ui/RadioCards.tsx",
        "platforms/web/src/ui/Card.tsx",
        "platforms/web/src/ui/ConfirmDialog.tsx",
        "platforms/web/src/ui/Steps.tsx"
      ],
      "dependsOn": [],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "See plan row K-5 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-6",
      "files": [
        "platforms/web/src/ui/RingGraph.tsx",
        "platforms/web/src/ui/ringLayout.ts"
      ],
      "dependsOn": [],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "See plan row K-6 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-7",
      "files": [
        "platforms/web/src/features/session/project.ts",
        "platforms/web/src/features/session/shell.tsx",
        "platforms/web/src/features/session/session.tsx",
        "platforms/web/src/features/projects/projects.tsx",
        "platforms/web/src/features/projects/general.tsx",
        "platforms/web/src/features/projects/inactive.tsx",
        "platforms/web/src/features/projects/applications.tsx"
      ],
      "dependsOn": [],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "See plan row K-7 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-8",
      "files": [
        "platforms/web/src/features/applications/draftBody.ts",
        "platforms/web/src/features/applications/graph.ts",
        "platforms/web/src/features/applications/targets.ts",
        "platforms/web/src/features/applications/rules.ts"
      ],
      "dependsOn": [
        "K-1",
        "K-5"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/application/SPEC.md"
      ],
      "rules": "See plan row K-8 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-9",
      "files": [
        "platforms/web/src/features/applications/wizard.tsx",
        "platforms/web/src/features/applications/api.ts"
      ],
      "dependsOn": [
        "K-5",
        "K-7",
        "K-8"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/application/SPEC.md"
      ],
      "rules": "See plan row K-9 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-10",
      "files": [
        "platforms/web/src/features/applications/sourceFields.tsx",
        "platforms/web/src/features/applications/credentialForm.tsx",
        "platforms/web/src/features/applications/saveRepositories.ts"
      ],
      "dependsOn": [
        "K-5",
        "K-8",
        "K-9"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/repository/SPEC.md"
      ],
      "rules": "See plan row K-10 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-11",
      "files": [
        "platforms/web/src/features/applications/stepApplication.tsx",
        "platforms/web/src/features/applications/stepSources.tsx"
      ],
      "dependsOn": [
        "K-9",
        "K-10"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "See plan row K-11 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-12",
      "files": [
        "platforms/web/src/features/applications/stepLandscapes.tsx",
        "platforms/web/src/features/applications/stepGraph.tsx",
        "platforms/web/src/features/applications/stepReview.tsx"
      ],
      "dependsOn": [
        "K-6",
        "K-9"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/application/SPEC.md"
      ],
      "rules": "See plan row K-12 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-13",
      "files": [
        "platforms/web/src/features/applications/applications.tsx"
      ],
      "dependsOn": [
        "K-5",
        "K-7",
        "K-9"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "See plan row K-13 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-14",
      "files": [
        "platforms/web/src/features/applications/overview.tsx",
        "platforms/web/src/features/applications/settingsShell.tsx",
        "platforms/web/src/features/applications/settingsGeneral.tsx",
        "platforms/web/src/features/applications/settingsSources.tsx"
      ],
      "dependsOn": [
        "K-6",
        "K-7",
        "K-9",
        "K-10"
      ],
      "specs": [
        "platforms/web/SPEC.md",
        "controlplane/core/internal/application/SPEC.md"
      ],
      "rules": "See plan row K-14 and the sections \"The schema rules\" and \"The UI contracts\"."
    },
    {
      "id": "K-15",
      "files": [
        "platforms/web/src/routes/$slug/projects.$project.applications.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.index.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.new.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.new.index.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.new.application.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.new.sources.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.new.landscapes.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.new.rollout-graph.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.new.review.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.$application.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.$application.index.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.$application.settings.index.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.$application.settings.general.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.$application.settings.sources.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.$application.settings.values.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.$application.settings.landscapes.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.$application.settings.rings.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.$application.settings.rollout-rules.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.$application.settings.people.tsx",
        "platforms/web/src/routes/$slug/projects.$project.applications.$application.settings.danger-zone.tsx",
        "platforms/web/src/routeTree.gen.ts",
        "platforms/web/src/locales/"
      ],
      "dependsOn": [
        "K-11",
        "K-12",
        "K-13",
        "K-14"
      ],
      "specs": [
        "platforms/web/SPEC.md"
      ],
      "rules": "See plan row K-15 and the sections \"The schema rules\" and \"The UI contracts\"."
    }
  ]
}
```

## Open questions

None. Gate A answered every question on 2026-12-20.

- Public API §11 lists every check that stays in Go.
- `features/session` is the one feature that others import (D-940).
- The slice ends with a fast-forward of the local `v2` (D-941).

## Gate B leaves four follow-ups

- Every page notices an expired session through one interceptor of the transport. The build plan lists it after M1b.
- A token typed key by key into the repository field can reach a draft save before its `@` arrives. A pasted URL loses its login at once.
- Two rings can share a name while a person types. The step keeps their edges by position until the names differ again.
- The overview draws its zoom controls above the graph, not in the header of the Rings card as in frame A7.
