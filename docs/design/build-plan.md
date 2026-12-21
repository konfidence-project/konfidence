# Build plan for the v2 branch

This plan tracks how the v2 branch of `konfidence-project/konfidence` grows from an empty tree to the first transactions.
It is for the engineers who build v2.
Each phase settles one question, records its results in `decisions.md`, and ends with a check that ran.

## The v2 branch starts from four files

The branch `v2` starts at commit `5df2f027`, which removed the v1 tree.
It keeps `LICENSE`, `LICENSES/Apache-2.0.txt`, `REUSE.toml`, and `.github/CODEOWNERS`.
The v1 tree stays on `main` at `bf49a0a7`.
The local worktree is `konfidence-v2/`, next to `konfidence/`.

## Six phases run in order

| Phase | Question | Status |
|-------|----------|--------|
| 1 | Which deployables exist, and what does each own? | active |
| 2 | How do the directories, modules, binaries, and commands look? | done |
| 3 | Which tools build, test, and run each end on its own? | done |
| 4 | What does the mock bridge simulate? | open |
| 5 | Which messages cross each boundary? | active |
| 6 | Do the first interactions and transactions work end to end? | active |

Status values: open, active, done.
A phase ends when its exit check ran and passed.

## Phase 1 settles the system structure

- [x] List every deployable: control plane modes (D-070), bridge, UI (D-161), and CLI (D-158).
- [ ] Name the data, keys, and jobs each deployable owns (D-058, D-079, D-117).
- [ ] Draw every boundary between deployables. Mark the caller and the direction of each.
- [ ] Decide which code the control plane and the bridge share.

Exit check: the design owner signs off one table of deployables and one boundary diagram.

## Phase 2 settles the directory and command structure

- [x] Decide the number of Go modules and where each lives (`docs/specs/layout/SPEC.md`).
- [x] Decide the binaries (D-176, D-184, D-189).
- [x] Decide the command tree of each binary (`docs/specs/commands/SPEC.md`).
- [x] Decide where protobuf files and generated code live (D-180, D-187, D-189).
- [x] Rewrite `.github/CODEOWNERS` for the new paths.
- [x] Commit a skeleton whose binaries build and print their version.
- [x] Specify how a control-plane process starts its components (`internal/runtime/SPEC.md`).

Exit check: the repository runner builds every binary from a clean clone.
CI run 49983543619 on `ccd4eac8` built every end from a clean clone and passed.

## Phase 3 settles local development and tooling

- [x] Pick the repository runner and the toolchain manager (D-164).
- [x] Answer the open questions of `docs/specs/toolchain/SPEC.md` (D-166 to D-173).
- [x] Add lint, test, and generate targets for each end.
- [x] Start a local Postgres in Docker Compose with one command (D-168).
- [x] Reload the control plane and the bridge under Air (TC-40).
- [x] Pick the local cluster for the real engine adapters: kind (D-168).
- [x] Add CI that builds and tests each end in its own job. Run 49757580501 passed every job on `v2`.

Exit check: CI passes on `v2`, and each end builds alone from the full repository (D-217).

## Phase 4 plans the mock bridge

- [x] Decide the form of the mock: the protocol fake `bridge/bridgefake` and its binary, for tests of the control plane (D-960).
- [x] Decide how tests drive it: one step per call, one landscape per state folder, faults through steps (D-960).
- [x] Keep the real bridge with the fake adapter for tests of the bridge and end-to-end tests (D-160, D-960).
- [x] Decide which outcomes the fake adapter produces first: its configuration file sets them, success by default (D-336).
- [x] Decide how many landscapes one fake adapter runs: a flag sets it, one by default (D-336).
- [x] Decide how a test injects faults into the fake adapter: through its configuration file (D-336).

Exit check: the design owner signs off the mock's behaviour list.
The mock gets built in phase 6, once the protocol of phase 5 exists.

## Phase 5 designs the protocol

- [x] Write the bridge SPEC.md: keys and pins on disk, configuration, enrolment states, drain, and adapters (D-284).
- [x] Define the bridge API: enrolment, sync, attestation, and download, in a spec of its own (D-284, D-452).
- [x] Define the internal API of the core for job hand-off (D-117).
- [x] Define the outside API for the UI, the CLI, and CI (D-162, D-534 to D-551).
- [x] Pick the handler for the HTTP calls of the UI (D-165).
- [x] Pick the library for the bridge API and the internal API: connect-go v2 (D-170).
- [x] Settle compatibility rules and breaking-change checks (D-128, D-546 to D-550).
- [x] Name the component in its certificate, and decide who issues it and who authorizes (D-276, D-277).
- [x] Write the access SPEC.md for people, service accounts, and components (D-429 to D-449).
- [x] Write the scanner and builder SPEC.md: change detection, release hash, and sandbox (D-490 to D-533).
- [x] Write the access table of the core beside the internal API (D-277).
- [ ] Write the Helm chart spec: certificate sources and the network policy (D-276, D-279, D-281).

Exit check: the protobuf files lint, and the breaking-change check runs in CI.

## Phase 6 runs the first interactions and transactions

- [ ] A mock bridge enrols and pins keys with the core (D-001).
- [ ] Build `controlplane/core/internal/db` and the ownership test from their spec (D-295 to D-316).
- [ ] Add CODEOWNERS lines for `exports.sql` and for migrations by schema (D-307, D-315).
- [ ] The core commits a job in the transaction that causes it (D-041).
- [ ] The builder takes the job from its queue and writes the result back (D-117, D-218).
- [ ] A mock bridge sends an attestation, and the core stores it (D-112).
- [ ] A person logs in e-mail first and reaches an organisation, from `platforms/web/SPEC.md` (D-386, D-408).

The login runs as five feature slices, in order (D-566, D-670). P5 follows them. The slice `ui-foundation` runs between P2 and P3 (D-620).
Each slice follows the skill `.claude/skills/feature-delivery/` (D-561).

- [ ] Write the keyring, account, and tenancy specs before the plans that need them.
- [x] P1: the core skeleton serves the UI and answers one call through the access chain.
- [x] P2: the first superadmin finishes the setup from a one-time link (D-598 to D-619).
- [x] ui-foundation: the UI has one theme in light and dark, and the setup page uses it (D-620 to D-629). Plan 03.
- [x] P3: a superadmin logs in with a passkey, creates an organisation, and copies the invite link (D-632 to D-669). The issuer serves the login, and the access table guards its calls (D-653). The keyring signs and applies the pepper with a key file (D-661 to D-663). The internal port takes calls over the network (D-664). Plan 04.
- [x] P4a: an administrator accepts the invite and logs in (D-568, D-670 to D-688). They use a passkey, or a password and a code. The slice is `member-login`. Plan 05.
- [x] P4b: an administrator creates a project, grants a role, and invites people (D-571, D-670, D-776 to D-792). It also builds sudo mode and the session data (D-793, D-795). The slice is `projects-and-roles`. Plan 06.
  - [x] Decide who resets a person who belongs to several organisations (D-672): only a superadmin (D-780).
  - [x] Decide what an invite reveals about an address that has an account (D-677): whether it has one (D-782).
- [ ] P4c: a person manages their own login and sessions. An organisation limits its sessions (D-747 to D-763, D-801 to D-804). P4b builds sudo mode (D-793). The slice is `account-settings`. Its plan follows the Figma drafts.
- [ ] P5 runs as three slices (D-725). The notifier spec covers them, from `controlplane/notifier/SPEC.md`.
  - [x] P5a: the internal port proves who calls it (D-277). It checks only calls toward the core (D-700). It opens only with an identity certificate (D-805 to D-808). Plan 08.
  - [x] P5b: the jobs broker hands out jobs, from `internal/jobs/SPEC.md` (D-855 to D-879). The slice is `jobs-broker`. Plan 09.
  - [ ] P5c: the notifier mails the links (D-568, D-719 to D-723), and `tools/mailsink` receives them (D-729).
  - [x] **Security risk, closed in P5a (D-805, D-806):** without `identity`, the core opens no internal port. No header names a caller.
- [x] keyring-envelope: the keyring wraps every key with one KEK and runs in every core replica (D-730 to D-732, D-734, D-741). Plan 07. It merges after P4a.
- [ ] M1 runs as three slices (D-848). The specs of application, repository, landscape, and grant cover them (D-821 to D-847).
  - [x] M1a: a client creates an application with its sources and rings over the public API. Repositories, credentials, landscapes, and groups come with it (D-847). The slice is `applications-api`. Plan 10. Its findings F-1 to F-4 are open.
  - [x] M1b: a Developer creates an application in the wizard A1 to A6 and keeps a draft (A10). The overview A7 shows it. Its settings change the name and the sources (D-926). The slice is `application-wizard`. Plan 11.
  - [ ] Follow-up of M1b: every page notices an expired session through one interceptor of the transport, and leads to the login. An old tab then overwrites no draft of another person.
  - [ ] M1c: the scanner sweeps and scans the repositories, and a credential reaches the worker through HPKE (D-735). The slice is `scanner`. Plan 12.
    It also starts release builds through `StartBuild` (D-990). Webhooks get a slice of their own (D-1020).
  - [ ] Follow-up of M1c: F-1 of plan 10, the keyed MAC of the request hash. A small slice builds it before the first release (D-1023).
  - [ ] Follow-up of M1c: webhooks, with the secret of each project, its public URL, and its page (D-1020).
- [ ] M2 runs as seven slices (D-952, D-990). M2a and M2b wait for M1c.
  - [ ] M2a: the store and the rest of `release`. Move the release checks of plan 12 to `GetRelease` and `ListReleases`, and drop its SQL exception (D-1029).
  - [ ] M2b: keysets. It runs in parallel with M2a.
  - [ ] M2c: chart to release. The builder subscribes to `builds` and checks commit signatures (D-761). It follows M2a.
  - [ ] M2d: images, with the `ghcr.io` fallback through `SealGitHubAppToken` (D-1018). It follows M2c.
  - [ ] M2e: the sandbox of the builder. It follows M2c.
  - [ ] M2f: the signature of a release. It follows M2c.
  - [ ] M2g: the pages of releases and values (D-953). It comes last.
- [ ] Split mode: components run in processes of their own and call over the network (D-587). It has no slice yet.

Exit check: one end-to-end test runs these steps against a local Postgres in CI.
