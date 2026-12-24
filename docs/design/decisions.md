# Decision log for the Konfidence redesign

This file records every settled design decision.
It is for engineers who take part in the design discussions.
If another file in this folder disagrees with this log, this log wins.

## Every entry uses the same six fields

| Field | Content |
|-------|---------|
| ID | `D-<NNN>`, assigned in order |
| Date | ISO date of the decision |
| Stage | Stage number from `README.md` |
| Decision | One sentence that states what holds from now on |
| Rejected | The alternatives and the reason each one lost |
| Replaces | ID of the decision this entry replaces, or `none` |

IDs of the form `D-<AREA>-<NN>` refer to the October 2026 design.
That log lives in the fork `nirnanaaa/konfidence` at `docs/design/decisions.md`.

## D-001 keeps trust on first use for landscape connections

- Date: 2026-12-10
- Stage: 5
- Decision: A landscape and the control plane pin each other's keys on first contact, and the keys rotate automatically.
- Rejected: SPIFFE for landscape connections. It costs too much to operate.
- Replaces: none

D-001 carries over October decisions D-TRUST-01 and D-TRUST-03.

## D-002 keeps offline landscapes in scope

- Date: 2026-12-10
- Stage: 0
- Decision: Konfidence delivers to landscapes with and without a network path to the control plane.
- Rejected: none discussed
- Replaces: none

D-002 answers Q-004.
It carries over the offline part of October decision D-PROD-05.

## D-003 makes Helm the only package format

- Date: 2026-12-10
- Stage: 0
- Decision: Konfidence deploys Helm charts only. Kustomize and plain manifests have no support at first.
- Rejected: none discussed
- Replaces: none

D-003 carries over October decision D-BUN-01 as far as the package format goes.

## D-004 limits Konfidence to Kubernetes

- Date: 2026-12-10
- Stage: 0
- Decision: Konfidence targets Kubernetes clusters and no other platform.
- Rejected: none discussed
- Replaces: none

## D-005 keeps the Vault integration for registry credentials

- Date: 2026-12-10
- Stage: 2
- Decision: Konfidence offers a Vault integration. The control plane reads registry pull and push credentials from it.
- Rejected: Dropping Vault because application secrets stay on the landscape. Deployments still need registry credentials.
- Replaces: none

The push credential belongs to a user's OCI registry that receives the built bundles.
D-005 narrows Q-007 and leaves Q-010 open.

## D-006 makes a user's OCI registry an opt-in bundle destination

- Date: 2026-12-10
- Stage: 6
- Decision: Konfidence stores built bundles in its own blob store by default. A project can opt in to its own OCI registry as a destination.
- Rejected: Refusing user registries. Some users need the bundles in a registry they control.
- Replaces: none

D-007 replaces D-006.

## D-007 gives each project exactly one bundle store

- Date: 2026-12-10
- Stage: 6
- Decision: One store holds a project's bundles: the built-in store, an admin-provided store, or the project's own OCI registry.
- Rejected: A project registry as a second copy next to the internal store. A project registry holds the only copy.
- Replaces: D-006

D-007 answers Q-021 and Q-024.
It conflicts with October decision D-XFER-02.

## D-008 keeps custom resources on the landscape

- Date: 2026-12-10
- Stage: 0
- Decision: R-007 covers the control plane only. The landscape keeps its custom resources, because the landscape operator needs local control.
- Rejected: Removing custom resources on the landscape as well.
- Replaces: none

D-008 answers Q-002 and keeps October decision D-LAND-02.

## D-009 lets the bridge run Helm directly

- Date: 2026-12-10
- Stage: 6
- Decision: The bridge installs and upgrades charts with Helm itself. Flux leaves the design.
- Rejected: Flux as the deployment engine, which is October decision D-LAND-01.
- Replaces: none

D-009 answers Q-030.
D-061 replaces D-009.
October decisions D-LAND-03, D-LAND-04, D-XFER-06, and D-PROMO-05 name Flux objects and need a new form.

## D-010 makes the redesign a clean break

- Date: 2026-12-10
- Stage: 0
- Decision: The redesign has no migration path from Konfidence 0.1.0 alpha.
- Rejected: none discussed
- Replaces: none

D-010 answers Q-031.

## D-011 makes Git the source of releases and the API the source of promotions

- Date: 2026-12-10
- Stage: 3
- Decision: A Git change produces a bundle. A promotion starts through the API, through the CLI, or automatically after a build.
- Rejected: Promotion through a Git commit.
- Replaces: none

A newer release supersedes a promotion that still runs.
D-011 answers Q-016.

## D-012 gives Konfidence its own OIDC token issuer

- Date: 2026-12-10
- Stage: 2
- Decision: Konfidence issues workload identity tokens that follow the OIDC standard. Every project has its own issuer and signing key.
- Rejected: A SPIFFE runtime. It costs too much to operate.
- Replaces: none

Konfidence generates the issuer settings, or the project customises them.
D-012 answers Q-006 and Q-009.

## D-013 lets the control plane run without a Vault integration

- Date: 2026-12-10
- Stage: 2
- Decision: Konfidence runs without Vault and then keeps credentials in a built-in store. "Vault" covers HashiCorp Vault and OpenBao.
- Rejected: Vault as a hard dependency.
- Replaces: none

D-013 answers Q-010 and Q-032.
It replaces the Kubernetes Secret of October decision D-SRC-03.

## D-014 keeps one Postgres database and drops the Kubernetes API dependency

- Date: 2026-12-10
- Stage: 4
- Decision: All projects share one Postgres database. The control plane does not depend on the Kubernetes API and handles high availability itself.
- Rejected: A database per project. High availability through Kubernetes leases.
- Replaces: none

D-014 answers Q-042, Q-056, and Q-057.
It keeps October decision D-TOPO-04 and replaces D-TOPO-07.

## D-015 limits landscape traffic to outbound HTTP on port 443

- Date: 2026-12-10
- Stage: 5
- Decision: The bridge always dials out on port 443 and speaks only gRPC or HTTP. The control plane never connects into a landscape.
- Rejected: none discussed
- Replaces: none

The intent links every file.
The bridge downloads each file as a resumable stream with a speed limit.
Landscapes sit behind proxies, TLS inspection, and port limits.
D-015 answers Q-061 and Q-063, and it keeps October decision D-PROD-05.

## D-016 models environments as named landscape groups

- Date: 2026-12-10
- Stage: 1
- Decision: A landscape group is a named label selector. Groups such as dev, test, or prod stand in for an environment entity.
- Rejected: Environments as an entity of their own.
- Replaces: none

D-016 answers Q-037 and Q-038.

## D-017 lets one application run several times on one landscape

- Date: 2026-12-10
- Stage: 1
- Decision: One application can run more than once on the same landscape, and on every landscape.
- Rejected: One copy per application and landscape.
- Replaces: none

D-017 answers Q-040.

## D-018 scans Git every 3 min

- Date: 2026-12-10
- Stage: 3
- Decision: Konfidence scans a repository every 3 min unless a webhook arrives first. The Git host does not matter.
- Rejected: `github.com` as the only host, which is October decision D-SRC-02.
- Replaces: none

D-018 answers Q-049 and Q-052, and it keeps October decision D-SRC-05.

## D-019 keeps application configuration in Konfidence

- Date: 2026-12-10
- Stage: 3
- Decision: Users set repositories, paths, and values files in Konfidence. The repository holds application code only, for now.
- Rejected: Konfidence configuration in the user's repository. That option stays open for later.
- Replaces: none

One application draws from several repositories.
One repository holds several applications.
D-019 answers Q-048, Q-053, and Q-092.

## D-020 runs the bridge with more than one replica

- Date: 2026-12-10
- Stage: 5
- Decision: A landscape runs more than one bridge replica.
- Rejected: The single replica of October decision D-TOPO-01.
- Replaces: none

D-020 answers Q-066.

## D-021 moves offline deliveries on a USB drive

- Date: 2026-12-10
- Stage: 5
- Decision: The landscape operator carries files on a USB drive at a time of their choice. An offline attestation has the same content as an online one.
- Rejected: none discussed
- Replaces: none

D-021 answers Q-064 and keeps October decision D-XFER-05.

## D-022 transfers charts and container images

- Date: 2026-12-10
- Stage: 6
- Decision: Konfidence transfers charts and container images to a landscape.
- Rejected: Charts only. An offline landscape cannot use a chart without its images.
- Replaces: none

A first version may transfer charts only.
D-022 answers Q-067 and keeps October decision D-XFER-04.

## D-023 reports every action on the landscape as a gate result

- Date: 2026-12-10
- Stage: 6
- Decision: The landscape operator can refuse, delay, or override a deployment. The attestation carries each such action as a gate result.
- Rejected: none discussed
- Replaces: none

Drift handling is configurable.
The attestation always reports drift and adjusts the gates.
D-023 answers Q-068 and Q-070.

## D-024 keeps application secrets on the landscape

- Date: 2026-12-10
- Stage: 6
- Decision: Application secrets stay on the landscape and bind to local stores.
- Rejected: none discussed
- Replaces: none

D-024 answers Q-071 and keeps October decision D-POL-03.
Q-116 holds the open point from Q-015.

## D-025 accepts OIDC tokens and API tokens from machine callers

- Date: 2026-12-10
- Stage: 2
- Decision: CI systems call Konfidence with short-lived OIDC tokens or with API tokens.
- Rejected: OIDC tokens only, which is October decision D-API-04.
- Replaces: none

D-025 answers Q-046.

## D-026 supports rotating keys and operator-provided keys for landscapes

- Date: 2026-12-10
- Stage: 5
- Decision: A landscape with internet access rotates its key often. Any other landscape uses a key that its operator provides and uploads.
- Rejected: none discussed
- Replaces: none

The customer certificate authority stays.
The common name of a client certificate can register a landscape automatically.
D-026 answers Q-012 and Q-062, and it keeps October decision D-TRUST-04.

## D-027 supports single sign-on and built-in users

- Date: 2026-12-10
- Stage: 2
- Decision: Konfidence supports SAML and OIDC for single sign-on. Without single sign-on, Konfidence manages users, groups, and roles itself.
- Rejected: Single sign-on as the only mode.
- Replaces: none

With single sign-on, group membership comes from the identity provider.
Users customise roles in the UI.
D-027 answers Q-043 and Q-044.

## D-028 leaves bridge upgrades to the landscape operator

- Date: 2026-12-10
- Stage: 5
- Decision: Konfidence does not upgrade bridges. An operator can deploy the bridge as a Konfidence application.
- Rejected: A bridge that updates itself.
- Replaces: none

D-028 answers Q-065.

## D-029 ends the design work in a pitch

- Date: 2026-12-10
- Stage: 10
- Decision: The design work ends in a pitch for the rough product. Development continues if the pitch finds agreement.
- Rejected: A memo.
- Replaces: none

D-029 answers Q-026 in part.
The pitch goes to a technical audience, and its form is open.

## D-030 removes the vector runtime completely

- Date: 2026-12-10
- Stage: 0
- Decision: Konfidence contains no part of the vector runtime.
- Rejected: none discussed
- Replaces: none

D-030 keeps October decision D-PROD-02.
D-031 rules on the three runtime contracts of D-PROD-03.

## D-031 drops the three runtime contracts

- Date: 2026-12-10
- Stage: 0
- Decision: Konfidence owns no contract that integrates the vector runtime.
- Rejected: Builders, gates, and signed statements as general extension points for other tools.
- Replaces: none

D-031 answers part L of Q-001 and drops October decision D-PROD-03.
Gate results stay in the attestation (D-023).
D-037 rules on signed statements, and D-044 rules on gate writes.

## D-032 identifies a release by the hash over its build inputs

- Date: 2026-12-10
- Stage: 3
- Decision: A release is the hash over its build inputs, and a counter per application is its human label.
- Rejected: The commit hash as release identity. It misses configuration that D-019 keeps outside the repository.
- Replaces: none

Decisions D-032 to D-044 rule on the last October blocks of Q-001.
The design owner accepted these recommendations in bulk on 2026-12-10.
The build inputs are the commits, the dependency digests, and the configuration that affects deployment.
A configuration change in Konfidence creates a new release without a commit.
A pinned version in R-009 is a release.
D-032 answers part A of Q-001 and Q-050.
It keeps October decisions D-REL-01, D-REL-02, and D-REL-03.

## D-033 packages a bundle as a signed OCM component version

- Date: 2026-12-10
- Stage: 3
- Decision: A bundle is a signed OCM component version, and no landscape reads Git.
- Rejected: Plain OCI artifacts with a separate signature. OCM already defines the archive format for offline transport.
- Replaces: none

The bundle holds Helm charts with their dependencies.
Every landscape receives bundles from its first deployment on.
Nobody has measured the cost of the OCM dependency yet.
D-033 answers part B of Q-001 and keeps October decisions D-BUN-01 and D-BUN-02.
D-109 replaces D-033.

## D-034 lets only the control plane read Git

- Date: 2026-12-10
- Stage: 3
- Decision: Only the control plane reads Git, and SSH access needs pinned host keys.
- Rejected: none discussed
- Replaces: none

No Git credential reaches a landscape or a bundle.
Q-112 asks whether build workers also run on infrastructure of a project.
D-034 answers part C of Q-001 and keeps October decisions D-SRC-01 and D-SRC-04.

## D-035 uses capabilities as the only compatibility mechanism

- Date: 2026-12-10
- Stage: 6
- Decision: Capabilities are the only compatibility mechanism between bundles and bridges.
- Rejected: A version handshake between bridge and control plane, which October already removed.
- Replaces: none

The bridge lists its capabilities in every attestation.
A bundle declares the capabilities it requires.
The bridge API only grows within one major version.
Operators upgrade bridges themselves (D-028), so old bridges stay in the fleet.
D-035 answers part D of Q-001 and keeps October decisions D-BUN-03 and D-API-02.

## D-036 gives each running copy one desired slot

- Date: 2026-12-10
- Stage: 6
- Decision: Each running copy of an application has one desired slot on its landscape. The intent is the signed list of all slots of one landscape.
- Rejected: One slot per application and landscape, because D-017 allows several copies. A queue of deployment commands per landscape, because it grows with the release rate of R-016.
- Replaces: none

October calls the intent a delivery.
A promotion writes a slot with one compare-and-set on the promotion sequence.
That comparison is the only rule for superseding (D-011).
Removal is a slot that points at nothing.
A slot that is missing from an intent never deletes anything.
An offline landscape receives only the newest content of each slot.
Rollback promotes an older release under a new sequence.
Q-100 asks for the name of a running copy.
D-036 answers part E of Q-001 and Q-117.
It keeps October decisions D-BUN-04 and D-PROMO-04, and it changes the slot key of D-PROMO-06.

## D-037 makes the signed attestation the only report of a bridge

- Date: 2026-12-10
- Stage: 6
- Decision: The signed attestation is the only report a bridge sends. Two counters that only rise stop replays.
- Rejected: A counter per bridge replica. The control plane could not order two attestations of one landscape.
- Replaces: none

October calls the attestation a statement.
The control plane numbers the intents.
The bridge rejects an intent at or below the last number it applied.
The bridge numbers its attestations, and the highest number counts.
One bridge replica at a time writes attestations (D-020).
A rotated key continues the attestation counter (D-026).
The attestation carries every gate result (D-023).
The signature proves the landscape's identity without help from the TLS session (D-015).
After a database restore, the intent counter restarts above the highest number any bridge reports.
Stage 5 defines how replicas choose the writer and how a new key takes over.
D-037 answers part F of Q-001.
It keeps October decisions D-ATT-01, D-ATT-02, D-ATT-04, and D-TRUST-05.

## D-038 gives the bridge three calls

- Date: 2026-12-10
- Stage: 5
- Decision: The bridge uses three calls: enrol, sync, and fetch file. Files are content-addressed and resume by offset.
- Rejected: A permanent stream per landscape, which October already retired.
- Replaces: none

Sync takes an attestation and returns the signed intent.
The control plane can hold a sync call until the intent changes.
The hold time is a setting, and a hold time of zero turns sync into polling.
The intent names each file by digest, so the bridge can verify a file from any source.
Q-114 asks whether the download link points at the control plane or at the store.
D-038 answers part G of Q-001 and Q-120.
It keeps October decisions D-XFER-03 and D-API-05.
It keeps D-XFER-01 except for the download source.

## D-039 rolls a promotion out in ordered waves

- Date: 2026-12-10
- Stage: 7
- Decision: A promotion carries ordered waves. A wave is a landscape selector with gates, a failure threshold, and a timeout.
- Rejected: none discussed
- Replaces: none

A promotion copies its waves when it starts.
A target is one running copy on one landscape in one wave.
The status of a target derives from its slot and the newest attestation.
A wave can select a landscape group (D-016).
One wave can hold every landscape of a project (R-017).
Waves are the only unit of concurrency.
Q-076 asks what happens after a failed wave.
D-039 answers part H of Q-001 and keeps October decisions D-PROMO-02 and D-PROMO-03.

## D-040 joins projects and landscapes through grants

- Date: 2026-12-10
- Stage: 2
- Decision: Projects and landscapes are independent. A grant joins one project to one landscape, and the landscape admin approves it on the landscape.
- Rejected: A landscape that belongs to one project. A cluster that serves two projects would then need two bridges.
- Replaces: none

The project requests the grant.
Until the approval, the bridge stores the project's slots and reports that it waits.
The bridge deploys for each project through an account with a restricted role.
That role excludes Konfidence resource types and the verbs `bind`, `escalate`, and `impersonate`.
Cluster-wide resources always need the admin's approval.
Landscape policies select by label, and two matching policies are an error.
Release and policy version together identify what runs.
The bridge recreates a deleted bundle unless the drift setting says otherwise (D-023).
The bridge CLI calls an admin endpoint that checks Kubernetes permissions.
Q-119 asks when namespaces per project arrive.
Q-099 asks whether a grant can cross organisations.
D-040 answers Q-101 and part `I` of Q-001.
It keeps October decisions D-TEN-01, D-TEN-02, D-TEN-03, D-POL-04, D-POL-06, and D-LAND-06.
It changes D-LAND-05, which always recreated a deleted bundle.

## D-041 runs one binary as API, worker, or signer

- Date: 2026-12-10
- Stage: 4
- Decision: One binary runs as API, worker, or signer. Only the signer holds the signing key.
- Rejected: none discussed
- Replaces: none

API replicas hold no state, and any replica answers any bridge.
Every job commits in the transaction that causes it.
One intent job per landscape merges the changes that arrive together.
The signer hashes every file again before it signs.
The controller part of October decision D-TOPO-05 left with D-014.
Stage 4 checks queue throughput and signing throughput against R-015.
D-041 answers part J of Q-001.
It keeps October decisions D-TOPO-03 and D-TRUST-06, and the rest of D-TOPO-05.
D-058 replaces D-041.

## D-042 serves one protobuf schema through Connect

- Date: 2026-12-10
- Stage: 4
- Decision: One protobuf schema serves bridges, the browser, and every other client through Connect.
- Rejected: none discussed
- Replaces: none

Bridges speak gRPC.
The UI, the CLI, CI systems, and the Terraform provider speak HTTP with JSON (R-024).
D-042 answers part K of Q-001 and keeps October decision D-API-01.

## D-043 separates dispatched, attested, and live state in the UI

- Date: 2026-12-10
- Stage: 8
- Decision: The UI separates dispatched, attested, and live state.
- Rejected: A UI plug-in system, at first.
- Replaces: none

The UI never shows an offline landscape as plainly healthy.
Every attested value shows the time of its attestation.
Links into other tools come only from URL templates on the landscape.
D-043 answers part M of Q-001 and keeps October decisions D-UI-02 and D-UI-03.

## D-044 writes every gate state through one call

- Date: 2026-12-10
- Stage: 7
- Decision: One API call writes every gate state.
- Rejected: A plug-in contract for gate types, which D-031 dropped.
- Replaces: none

Four writers exist: approval, external caller, audited override, and reject.
A rejected gate ends the promotion.
Gate types are a built-in set, and no other tool adds one.
Q-074 picks the gate types of the first release.
D-044 answers part N of Q-001 and keeps the write path of October decision D-PROMO-01.
It does not adopt ADR-0039 by reference, which D-PROMO-01 did.
D-051 replaces D-044.

## D-045 starts with hub and spoke

- Date: 2026-12-10
- Stage: 0
- Decision: The first release has one control plane and no chained control planes. The design keeps a tree of control planes possible.
- Rejected: A tree from the start. No usage pattern justifies it yet.
- Replaces: none

Large installations can need a tree later.
D-045 answers Q-094 and narrows R-008.

## D-046 lets a gate judge one release

- Date: 2026-12-10
- Stage: 7
- Decision: A gate judges one release.
- Rejected: Evidence that attaches to changes across several releases. That idea belongs to a different product.
- Replaces: none

Konfidence takes one part of that discussion over: the fast lane of R-035.
D-046 answers Q-123.

## D-047 separates organisations with a hard wall

- Date: 2026-12-10
- Stage: 1
- Decision: One installation holds several organisations, and no access crosses an organisation.
- Rejected: Exactly one organisation per installation. A database per organisation, because D-014 keeps one database.
- Replaces: none

The organisation is the top-level entity.
Every project and every landscape belongs to exactly one organisation.
Every database query carries the organisation as a filter.
Inside an organisation, roles limit what a user can do.
Each organisation configures its own single sign-on (D-027).
D-047 answers Q-036 and Q-099.

## D-048 makes a landscape available to projects

- Date: 2026-12-10
- Stage: 1
- Decision: A landscape belongs to an organisation and becomes available to projects. A project uses a landscape and is never a deployment target.
- Rejected: A project that owns its landscapes.
- Replaces: none

Many projects can share one landscape.
The grant of D-040 makes a landscape available to one project.
R-015 and R-032 together put about 200 projects on one landscape.
One landscape then holds 2000 to 10 000 slots.
Stage 6 sizes the intent of D-036 for that number.
D-048 answers Q-122.

## D-049 names one running copy an application instance

- Date: 2026-12-10
- Stage: 1
- Decision: One running copy of an application on a landscape is an application instance.
- Rejected: none discussed
- Replaces: none

The name is provisional.
D-036 to D-040 call it a running copy.
D-049 answers Q-100.

## D-050 gives a landscape group six settings

- Date: 2026-12-10
- Stage: 1
- Decision: A landscape group carries a selector, maintenance windows, a rollout cadence, owners, reviewers, and approval settings.
- Rejected: A production marker. Each setting takes its name from the behaviour it controls.
- Replaces: none

Landscapes have maintenance windows and freeze periods.
A logged-in landscape operator configures them.
D-050 answers Q-102 and Q-078, and it extends D-016.

## D-051 opens the set of gates to attached applications

- Date: 2026-12-10
- Stage: 7
- Decision: A gate is a named condition with a payload. Any authorised caller sets it through one API call.
- Rejected: A closed set of built-in gate types, which D-044 chose.
- Replaces: D-044

The model follows readiness gates in Kubernetes: an attached application adds its own condition.
Three gate types ship with Konfidence: manual approval, soak time, and application health.
A manual approval records who approved.
Two classes exist: central gates before dispatch, and landscape gates in the attestation.
Each gate states its effect on failure: it fails the change, or it only warns.
A rejected gate still ends the promotion.
D-051 reverses one rejection of D-031, because gates are an extension point again.
A verification outside Konfidence reports through such a gate, which settles Q-124.
Q-128 asks what "3PA support" means for approvals.
D-051 answers Q-020, Q-074, and Q-118.

## D-052 builds login into a separate identity service

- Date: 2026-12-10
- Stage: 2
- Decision: Konfidence implements login itself, in an identity service that runs as its own component.
- Rejected: An embedded identity broker.
- Replaces: none

An admin can give the identity service its own database access.
The identity service owns the trust.
Q-129 asks which keys that covers.
Q-130 asks how its database access fits D-058.
The first release has no SCIM.
D-052 answers Q-103 and Q-106.

## D-053 gives only the control plane a workload identity

- Date: 2026-12-10
- Stage: 2
- Decision: Only the control plane presents a workload identity to external systems. The bridge proves its identity to the control plane with mutual TLS.
- Rejected: A workload identity for the bridge. The bridge is one component with one peer.
- Replaces: none

A project can customise every issuer setting: URL, subject format, extra claims, and signing key.
A proxy that inspects TLS ends mutual TLS, and D-015 expects such proxies.
Q-135 asks what proves the bridge's identity on such a path.
D-053 answers Q-008 and Q-104, and it extends D-012.
D-071 replaces D-053.

## D-054 reads only registry credentials from Vault

- Date: 2026-12-10
- Stage: 2
- Decision: The control plane reads registry credentials from Vault and no other credential.
- Rejected: none discussed
- Replaces: none

Git credentials stay in the built-in credential store (D-013).
D-054 answers Q-007 and narrows D-005.

## D-055 starts automatic promotion from a build event

- Date: 2026-12-10
- Stage: 7
- Decision: A finished build emits an event. An asynchronous process reads it and lists every target that qualifies for automatic promotion.
- Rejected: none discussed
- Replaces: none

Automatic promotion can start at any stage of a rollout.
It starts once the stage before it meets its requirements.
A test stage can depend on a dev stage, for example.
A landscape must allow automatic promotion.
More controls can follow.
D-055 answers Q-107 and extends D-011.

## D-056 lets the fast lane skip signing and packaging

- Date: 2026-12-10
- Stage: 7
- Decision: The fast lane skips the bundle signature and the OCM packaging. It ends at the next wave, or at a landscape that does not support it.
- Rejected: none discussed
- Replaces: none

A landscape states whether it supports the fast lane.
Stage 6 defines how files reach a landscape without a package.
R-035 has no figure for "quickly" yet.
D-056 answers Q-125, Q-126, and Q-127.
D-109 removes the OCM packaging, so the fast lane skips only the signature.
D-494 replaces D-056.

## D-057 turns three rollout behaviours into settings

- Date: 2026-12-10
- Stage: 7
- Decision: Three behaviours are settings: superseding, the reaction to a failed wave, and the retention of older releases.
- Rejected: One fixed behaviour for each.
- Replaces: none

A superseded promotion stops at once or finishes its wave.
After a failed wave, Konfidence rolls back, pauses, or stops for a human.
Stage 7 defines where each setting lives.
D-057 answers Q-076, Q-108, and Q-113.

## D-058 puts a stateless core in front of the database

- Date: 2026-12-10
- Stage: 4
- Decision: A stateless core is the only component with database access. Every other component reaches data through one service that the core exposes.
- Rejected: Database access from workers, which D-041 allowed.
- Replaces: D-041

The core serves internal gRPC APIs.
The APIs are extensible, and a team can develop each component in isolation.
The promotion engine is a worker that scales out and runs a finite state machine.
Build workers run only inside the installation.
Stage 4 restates the job rules and the signer of D-041 for this layout.
Q-134 asks whether the components ship as separate services or as modes of one binary.
D-058 answers Q-112, and it answers Q-073 in part.
Stage 7 writes the rollout walkthrough from the decisions.

## D-059 accepts a control-plane outage that stops promotions

- Date: 2026-12-10
- Stage: 4
- Decision: A control-plane outage can stop new promotions, as long as the control plane recovers afterwards.
- Rejected: Availability figures that Konfidence sets for every installation.
- Replaces: none

After an outage, the control plane reads Git again and reconciles.
Running applications do not depend on the control plane.
Each installation sets its own availability figures.
D-059 answers Q-058 and Q-111.

## D-060 picks the download source by store type

- Date: 2026-12-10
- Stage: 5
- Decision: A store that offers signed links serves files directly. For any other store, the bridge downloads through the API.
- Rejected: One fixed download path for every store.
- Replaces: none

An S3 store is the example for signed links.
D-060 answers Q-114 and completes D-038.

## D-061 applies bundles through Flux or Argo CD

- Date: 2026-12-10
- Stage: 6
- Decision: Flux or Argo CD applies a bundle on the landscape. The intent names the engines that an application tolerates.
- Rejected: Helm inside the bridge, which D-009 chose.
- Replaces: D-009

A product manager sets the tolerated engines.
October decision D-LAND-01 returns in part, because Flux is one of two engines.
Q-136 asks who installs the engine.
Q-137 confirms the reading of "tolerates".
D-061 answers Q-121 and meets R-034.

## D-062 references secrets and never delivers a secret value

- Date: 2026-12-10
- Stage: 6
- Decision: Konfidence references application secrets by name and never delivers a secret value.
- Rejected: none discussed
- Replaces: none

A secret inside a user's chart is the user's business.
D-062 answers Q-116 and completes D-024.

## D-063 gives the landscape operator authority over outgoing data

- Date: 2026-12-10
- Stage: 6
- Decision: In a sovereign setup, the landscape operator holds the authority over all data that leaves the landscape.
- Rejected: none discussed
- Replaces: none

The source rules out any flow of information back, internal project names included.
The source doubts that a landscape operator needs any view of projects.
Q-132 asks which direction that rule covers.
Q-115 still asks who sets drift handling.
D-063 answers Q-115 in part and strengthens R-028.

## D-064 orders rollouts across applications from the first release

- Date: 2026-12-10
- Stage: 7
- Decision: The first release builds a graph across applications and orders rollouts by it.
- Rejected: Ordering across applications in a later release, which October decision D-LAND-03 chose.
- Replaces: none

Q-139 asks what an edge in that graph means.
D-064 answers Q-077.

## D-065 starts monitoring with Prometheus

- Date: 2026-12-10
- Stage: 7
- Decision: Prometheus is the first monitoring system, and it is a must.
- Rejected: none discussed
- Replaces: none

The source expects both directions: export of rollout data, and signals as gates.
Application names in exported data can leak project data.
Q-131 parks that point.
D-065 answers Q-019 and Q-075.

## D-066 gives landscape operators a minimal UI

- Date: 2026-12-10
- Stage: 8
- Decision: Landscape operators get a minimal UI, and deep links lead into it.
- Rejected: A CLI as the only tool for landscape operators.
- Replaces: none

R-036 to R-038 state what an operator does there.
An operator who enrols a landscape in the UI starts the enrolment.
Stage 5 defines how a bridge binds to that enrolment.
D-066 answers Q-084 and Q-011.

## D-067 stops project names and landscape data at the landscape border

- Date: 2026-12-10
- Stage: 2
- Decision: In a sovereign setup, no project name reaches the landscape. No landscape data reaches the control plane without the operator's consent.
- Rejected: A rule for one direction only.
- Replaces: none

The landscape holds an opaque identifier for each project.
The operator UI of D-066 and every bundle follow the same rule.
Application names still reach the landscape, because the landscape runs the applications.
D-067 answers Q-132 and sharpens D-063.

## D-068 approves a grant on the landscape

- Date: 2026-12-10
- Stage: 2
- Decision: The landscape operator approves a grant on the landscape. The configuration of the landscape can approve grants automatically.
- Rejected: Approval in the central UI.
- Replaces: none

D-068 answers Q-133 and confirms D-040.

## D-069 lets the identity service keep its own database

- Date: 2026-12-10
- Stage: 2
- Decision: The identity service reaches data through the core. An admin can give it a database of its own instead.
- Rejected: A separate identity database in every installation.
- Replaces: none

The separate database is the one exception to D-058.
D-069 answers Q-130.

## D-070 ships every component as a mode of one binary

- Date: 2026-12-10
- Stage: 4
- Decision: The core and the components around it are modes of one binary.
- Rejected: A separate service per component.
- Replaces: none

D-070 answers Q-134 and keeps the one-binary part of D-041.

## D-071 gives the bridge a signed token where mutual TLS fails

- Date: 2026-12-10
- Stage: 5
- Decision: The bridge proves its identity with mutual TLS. Behind a proxy that inspects TLS, it presents a short-lived signed token instead.
- Rejected: Mutual TLS as the only proof. A proxy that inspects TLS ends it.
- Replaces: D-053

The token follows the style of a JWT-SVID: subject, audience, and expiry.
D-282 ends bridge TLS at the gateway, so D-337 leaves the token as the only proof.
Only the control plane presents a workload identity to external systems, as D-053 said.
A project can still customise every issuer setting.
Q-142 asks who signs the token of the bridge.
D-071 answers Q-135.

## D-072 leaves the engine to the landscape operator

- Date: 2026-12-10
- Stage: 6
- Decision: The landscape operator installs Flux or Argo CD. An application lists the engines it tolerates, and the landscape provides one of them.
- Rejected: An engine that Konfidence installs.
- Replaces: none

A landscape without a tolerated engine lacks a capability (D-035).
Konfidence then holds the application back on that landscape.
D-072 answers Q-136 and Q-137, and it completes D-061.

## D-073 lets the landscape operator override drift handling

- Date: 2026-12-10
- Stage: 6
- Decision: The project and the landscape operator both set drift handling. The setting of the landscape operator wins.
- Rejected: One party as the only owner of the setting.
- Replaces: none

D-073 answers Q-115 and completes D-023.

## D-074 resolves a rollout as a graph of landscapes

- Date: 2026-12-10
- Stage: 7
- Decision: A rollout is a graph of landscapes. Konfidence resolves it breadth-first, and each level is one landscape group.
- Rejected: A flat list of waves as the basic model.
- Replaces: none

One level of the graph is one wave of D-039.
Gates, failure threshold, and timeout apply per level.
Q-143 asks who draws the edges, and Q-144 asks whether the graph is a tree.
D-074 answers Q-138 and restates D-039.

## D-075 reads an edge between applications as "deploy after"

- Date: 2026-12-10
- Stage: 7
- Decision: An edge between two applications means that one deploys after the other.
- Rejected: An edge that states a minimum version.
- Replaces: none

Q-145 asks what the later application waits for.
D-075 answers Q-139 and completes D-064.

## D-076 supports several approvers and a second factor

- Date: 2026-12-10
- Stage: 7
- Decision: A manual approval can require several approvers, and it can require a second factor.
- Rejected: none discussed
- Replaces: none

"3PA" stands for third-party approval.
D-076 answers Q-128 and completes D-051.

## D-077 ranks the four value sources

- Date: 2026-12-10
- Stage: 3
- Decision: Values win in this order: landscape policy, UI, separate repository, application repository.
- Rejected: none discussed
- Replaces: none

The landscape policy wins over every other source.
D-077 answers Q-109 and keeps October decision D-POL-02.

## D-078 places landscape groups in the organisation

- Date: 2026-12-10
- Stage: 1
- Decision: A landscape group belongs to the organisation.
- Rejected: A landscape group per project.
- Replaces: none

A project reaches only the landscapes of a group that a grant covers.
D-078 answers Q-141.

## D-079 gives each key an owner

- Date: 2026-12-10
- Stage: 2
- Decision: The identity service owns login secrets, tokens, issuer keys, and the registry of landscape keys. The signer owns the intent key and the bundle key.
- Rejected: Signing keys inside the identity service. That service parses input from outside.
- Replaces: none

A security review proposed the owners on 2026-12-10.
The worker that uses a Git or registry credential decrypts it, and the core stores ciphertext only.
Three rules hold for every key.
A signing key never shares a process with a component that parses input from outside.
Every purpose and every tenant scope has its own key.
The component that stores a secret cannot decrypt it.
`stages/02-tenancy-and-identity.md` lists every owner.
D-079 answers Q-129 and restates the signer of D-041.

## D-080 keeps every key usable without a KMS

- Date: 2026-12-10
- Stage: 2
- Decision: Every key works from the built-in store. An installation can plug in a KMS or an HSM, ideally through workload identity.
- Rejected: A KMS or an HSM as a requirement.
- Replaces: none

An issuer key cannot sit behind the workload identity that it signs.
Stage 4 defines that bootstrap.
D-080 answers Q-147 and extends D-013.

## D-081 scopes the signing keys to the organisation

- Date: 2026-12-10
- Stage: 2
- Decision: Each organisation has its own intent key and its own bundle key.
- Rejected: One key per installation, because a leak would cross the organisation wall. One key per landscape, because it adds keys and no wall.
- Replaces: none

The source stated no preference, so the design chose this scope.
A landscape belongs to one organisation, so a bridge pins exactly one intent key.
D-081 answers Q-146.

## D-082 hands a build worker its credentials when a build starts

- Date: 2026-12-10
- Stage: 3
- Decision: A build worker receives its credentials when a build starts, from the service that owns them.
- Rejected: Credentials that a build worker stores.
- Replaces: none

D-082 answers Q-149.

## D-083 puts the organisation switch in the user menu and settings at the bottom

- Date: 2026-12-10
- Stage: 8
- Decision: The user menu behind the avatar is the only place to switch the organisation. The sidebar starts with the "Deliver" group. One "Settings" entry with a gear icon sits fixed at the bottom of the sidebar.
- Rejected: An organisation switcher in the top bar. A "Configure" group with several sidebar entries.
- Replaces: none

## D-084 builds the UI drafts on the tokens of the Figma file, not on its October screens

- Date: 2026-12-10
- Stage: 8
- Decision: The drafts use the tokens and base components of the Figma file "Konfidence control plane – screens". The October screens in that file are no reference, because the redesign needs denser screens. New drafts live on the page "Drafts · redesign 2026-12".
- Rejected: Extending the October screens.
- Replaces: none

D-084 answers Q-093.

## D-085 gives the landscape operator a UI of their own

- Date: 2026-12-10
- Stage: 8
- Decision: The operator UI is a separate UI. "Offline transfers", "Enrolments", and "Grants" live there and leave the main navigation.
- Rejected: An "Operate" group in the main navigation.
- Replaces: none

D-085 answers Q-150 and extends D-066.

## D-086 lets a person with both roles switch between the two UIs

- Date: 2026-12-10
- Stage: 8
- Decision: A person with both roles switches between the main UI and the operator UI from the user menu.
- Rejected: Reaching the operator UI by deep link only.
- Replaces: none

D-086 answers Q-151.

## D-087 puts landscape group settings behind a cog icon on the groups page

- Date: 2026-12-10
- Stage: 8
- Decision: A user edits the settings of a landscape group on the "Landscape groups" page. A cog icon opens them.
- Rejected: Landscape group settings inside the global "Settings" entry.
- Replaces: none

D-087 answers Q-153.

## D-088 limits the rollout page to what runs now, what waits, and what needs the user

- Date: 2026-12-10
- Stage: 8
- Decision: The rollout page shows landscape groups by name in three lists: now, queued, and done. It never shows a level number. A slide-over for one group holds its gates and the approval action. The page lists only the landscapes that need attention.
- Rejected: A page with a summary strip, level columns, a gates table, a timeline, and a table of all targets.
- Replaces: none

D-088 answers Q-152.
The level of D-074 stays an internal term of the promotion engine.

## D-089 makes the rollout graph a directed acyclic graph

- Date: 2026-12-10
- Stage: 7
- Decision: A node of the rollout graph can wait for several others. The graph stays directed and acyclic.
- Rejected: A tree with one predecessor per node.
- Replaces: none

D-089 answers Q-144.
For D-074, breadth-first now means that a node enters after all its predecessors finish.

## D-090 opens a group only after its predecessors have attested

- Date: 2026-12-10
- Stage: 7
- Decision: A group receives a release only after every predecessor has attested it. An offline group waits for its ring like any other group.
- Rejected: Offline or sovereign groups that run beside the main order.
- Replaces: none

D-091 makes the wait for an attestation a setting.

## D-091 lets the user decide whether a rollout waits for feedback from a group

- Date: 2026-12-10
- Stage: 7
- Decision: The user sets whether a group requires feedback. With feedback required, the successor waits for the attestation. Without it, Konfidence makes the release available to the operator and proceeds after the other gates hold. Required approvals still apply.
- Rejected: A fixed rule that a silent group ends the graph.
- Replaces: none

D-091 answers Q-154 and narrows D-090: the wait for an attestation applies where the user requires feedback.

## D-092 attaches feedback and approvals to edges and to landscapes

- Date: 2026-12-10
- Stage: 7
- Decision: The "feedback required" setting of D-091 lives on an edge of the rollout graph and on a landscape. An edge and a landscape can each require approval by a special interest group.
- Rejected: One setting on the landscape group only.
- Replaces: none

D-092 answers the first part of Q-155.
Q-156 asks who the special interest groups are.

## D-093 shows single landscapes below five and one clickable group above

- Date: 2026-12-10
- Stage: 8
- Decision: A group with fewer than five landscapes shows each landscape as its own node. A larger group shows as one clickable node, and a slide-over lists its landscapes.
- Rejected: Always groups. Always single landscapes.
- Replaces: none

D-093 answers Q-143.
A node of the rollout graph is a landscape or a landscape group.

## D-094 takes special interest groups from the users of the organisation

- Date: 2026-12-10
- Stage: 7
- Decision: A special interest group is a group of users inside the organisation. The identity service holds it.
- Rejected: Outside parties as approvers.
- Replaces: none

D-094 answers Q-156.

## D-095 turns "feedback required" off by default and lets the stricter setting win

- Date: 2026-12-10
- Stage: 7
- Decision: "Feedback required" is off by default. Where the edge and the landscape differ, the stricter setting wins.
- Rejected: "Feedback required" on by default.
- Replaces: none

With the default, a new edge does not wait for the attestation of the group before it (D-090).

## D-096 layers approvals: the edge releases the group, the landscape adds its own

- Date: 2026-12-10
- Stage: 7
- Decision: An approval on an edge targets the group behind that edge. After it, a landscape can require an additional approval of its own.
- Rejected: One approval that covers the group and each of its landscapes.
- Replaces: none

The two approvals do not conflict, because they protect different things.

## D-097 reads "deploy after" as "after the ring completed with the accepted outcome"

- Date: 2026-12-10
- Stage: 7
- Decision: The rings are the vertices of the rollout graph. "Deploy after" means that the successor starts after the ring before it completed with the accepted outcome.
- Rejected: A wait for the health of the other application on each single landscape.
- Replaces: none

D-097 answers Q-145 and gives the edge of D-075 the same meaning as an edge of the rollout graph.
A ring is a vertex of D-093: one landscape or one landscape group.
Q-157 asks what makes an outcome accepted.

## D-098 lets the person who draws the graph set both approvals

- Date: 2026-12-10
- Stage: 7
- Decision: The person who draws the rollout graph sets both approvals. One sits on an edge, the other on a landscape.
- Rejected: A separate owner for the approval on a landscape.
- Replaces: none

D-098 answers the approval part of Q-155.
The authority of the landscape operator on the landscape stays as D-068 and D-073 state it.

## D-099 names a vertex of the rollout graph a ring

- Date: 2026-12-10
- Stage: 1
- Decision: A vertex of the rollout graph is a ring. The term replaces "wave".
- Rejected: "Wave", "level", and "stage" as names for the same thing.
- Replaces: none

D-099 answers one part of Q-140.
Q-158 asks whether "ring" also replaces "landscape group".

## D-100 makes the ring graph the landing page of an application

- Date: 2026-12-10
- Stage: 8
- Decision: The landing page of an application shows its rollout graph. At one glance, the user reads what runs, what waits, and what needs them.
- Rejected: A list of releases or of landscapes as the first view of an application.
- Replaces: none

The draft is `drafts/application.png`.


## D-101 gives every settings surface a page of its own

- Date: 2026-12-10
- Stage: 8
- Decision: Settings never open in a tab or a slide-over. Each object with settings has a full page with nested navigation: sections on the left, controls on the right.
- Rejected: A "Settings" tab inside the application page, and a slide-over for landscape group settings.
- Replaces: none

D-101 covers the application, the organisation, the project, and the landscape group.
The cog of D-087 stays and opens the settings page of the group.

## D-102 puts breadcrumbs on every page

- Date: 2026-12-10
- Stage: 8
- Decision: Every page shows breadcrumbs from its root to itself. Each crumb except the last is a link.
- Rejected: An eyebrow line above the title as the only location hint.
- Replaces: none

## D-103 moves the rollout graph editor into the application settings

- Date: 2026-12-11
- Stage: 8
- Decision: A user configures the rollout graph in the application settings, in the section "Rings". The application page keeps the tabs "Overview" and "Releases" and shows the graph without edit controls.
- Rejected: A "Rings" tab on the application page that holds the graph editor.
- Replaces: none

D-103 applies D-101 to the rollout graph.
The drafts keep the edge and ring panels beside the graph inside that section (Q-167).

## D-104 names the approvers of a rule by a role in Konfidence

- Date: 2026-12-11
- Stage: 7
- Decision: An approval rule on an edge or a landscape names a role and a count. A user holds a role on the organisation, on a project, or on an application.
- Rejected: A special interest group as an entity of its own. A group that only the identity provider holds. The owners of the object as approvers.
- Replaces: D-094

D-104 changes the wording of D-092: read "role" where it says "special interest group".
Q-168 to Q-171 ask which roles exist and how far a grant reaches.

## D-105 calls the people who approve "approvers"

- Date: 2026-12-11
- Stage: 8
- Decision: The UI says "approvers" for the people that a rule requires, as in "Approvers: Security, 2 of 3". The term "special interest group" leaves the UI.
- Rejected: "Approver group", "team", and "reviewers".
- Replaces: none

A page of a role lists the rules that name it and the approvals that wait for it.

## D-106 shows the deployed state in the CLI as a tree

- Date: 2026-12-11
- Stage: 8
- Decision: The CLI shows the deployed state of an application as a tree.
- Rejected: Flat tables of rings and of landscapes that need attention.
- Replaces: none

The developer journey draft roots the tree in the first ring and follows the rollout graph.
A landscape that needs attention hangs under its ring.
Q-182 asks whether the tree follows the rollout graph.

## D-107 lets a developer start a promotion and roll back

- Date: 2026-12-11
- Stage: 2
- Decision: A developer can start a promotion and can roll back.
- Rejected: A developer who only reads in Konfidence.
- Replaces: none

D-107 answers Q-183 and extends R-041.
A rollback is a promotion of an older release (D-036).
Q-184 asks whether a rollback passes the rings and approvals of a promotion.

## D-108 gives each landscape a registry that keeps the newest releases

- Date: 2026-12-14
- Stage: 6
- Decision: Each landscape runs a local registry. It keeps the most recent N releases of each application, and N is a setting.
- Rejected: none discussed
- Replaces: none

The design owner called this registry a clear choice on 2026-12-14.
The registry can be the place where the engine picks up a bundle (Q-174).
Q-191 asks who runs the registry.
Q-192 asks who sets N and what N counts.

## D-109 packages a bundle as plain OCI artifacts with a signed release manifest

- Date: 2026-12-14
- Stage: 3
- Decision: A bundle is a set of plain OCI artifacts. A signed release manifest lists every chart and image of the release by digest.
- Rejected: OCM as the bundle format. Its library is unstable, and the design uses none of its extras.
- Replaces: D-033

The design owner called D-033 a technical choice on 2026-12-14 (Q-200).
One release holds one component, and only Helm charts and container images (Q-201).
No landscape reads Git, as D-033 already ruled.
An offline delivery carries the same artifacts as an OCI image layout (D-021).
The OCM library calls itself work in progress, and its signing packages carry alpha versions.
Flux and Argo CD read plain OCI artifacts and no OCM component version.
The same blobs can produce an OCM component version later, if a consumer asks for one.
October decisions D-BUN-01 and D-BUN-02 no longer hold where they name OCM.
D-109 answers Q-200 and Q-201, and it retires Q-199.

## D-110 lets the engine verify the bundle signature

- Date: 2026-12-14
- Stage: 6
- Decision: The engine verifies the signature of a chart before it applies the chart. The bridge verifies the release manifest.
- Rejected: The bridge as the only verifier.
- Replaces: none

Each chart carries its own signature, in a format that the engine reads.
Flux verifies cosign and notation signatures on an OCI artifact.
Argo CD verifies neither of them.
Its documentation of 2026-12-14 covers only the PGP provenance file of a Helm chart.
Q-203 asks what holds on a landscape with Argo CD.
Q-204 asks for the signature format, and Q-205 asks who gives the engine the public key.
D-110 answers Q-202.

## D-111 puts the API into the core

- Date: 2026-12-14
- Stage: 4
- Decision: The core serves the API to clients and bridges. The API is no mode of its own.
- Rejected: An API mode of its own in front of the core.
- Replaces: none

The core serves two APIs: the outside API of D-042 and the internal gRPC API of D-058.
The core parses input from outside, and it holds the only database access.
For a store without signed links, the bytes of a bundle pass the core (D-060).
Q-210 asks whether that holds.
D-111 answers Q-172.

## D-112 fixes the format of an attestation and leaves the carrier open

- Date: 2026-12-14
- Stage: 6
- Decision: An attestation is one message in protobuf binary encoding, signed with the private key of its landscape. Any carrier may bring it to the control plane: a unary gRPC call, or a file from an offline landscape.
- Rejected: A format or a return path of its own for offline landscapes.
- Replaces: none

The control plane trusts the signature and the counters of D-037, and it trusts no carrier.
Sync is the unary call of an online bridge (D-038).
D-021 gave an offline attestation the same content, and D-112 gives it the same format.
A landscape operator gets the attestation with a command-line client (R-042).
The design owner stated on 2026-12-14 that the signature does not cover the encoded message.
It covers a digest over the chart digests, the values digests, and the image digests.
That statement answers Q-212.
Q-216 to Q-219 ask what else the signed input holds and how the digests combine.
The design owner also stated that the signature must prove the gate results.
Landscape gates travel in the attestation (D-023, D-051).
Q-220 and Q-221 ask which gates that covers and how much of each result.
D-112 answers Q-175.

## D-113 lets the operator read the stored attestation through the Kubernetes API

- Date: 2026-12-14
- Stage: 6
- Decision: The bridge stores its newest attestation on the landscape. The client of R-042 reads it through the Kubernetes API.
- Rejected: A fresh attestation that the bridge signs on request. An endpoint of the bridge for the client.
- Replaces: none

The design owner chose the stored attestation on one condition: the bridge writes attestations anyway.
D-037 meets that condition, because the attestation is the only report of a bridge.
The operator can add information and redact information before the attestation leaves the landscape (R-043).
A redaction must leave the signature valid, which bears on Q-217 and Q-218.
The etcd documentation of 2026-12-14 gives 1.5 MiB as the default limit of one request.
A landscape holds 2000 to 10 000 slots (D-048).
D-113 answers Q-211 and Q-213.

## D-114 makes the signer check proof before it signs an intent

- Date: 2026-12-14
- Stage: 9
- Decision: The signer signs an intent only with proof of the promotion behind each changed slot.
- Rejected: A signer that signs whatever the core asks.
- Replaces: none

R-045 puts a compromised control plane in scope.
Without the check, a compromised core gets valid intents, and the separate key only stops theft.
D-079 keeps a signing key out of every process that parses input from outside.
A proof comes from outside, so Q-233 asks how both rules hold.
Q-231 asks what counts as proof from a person, and Q-232 asks about changes to rollout rules.
The fast lane skips the bundle signature (D-056), so the check of D-114 guards it alone.
D-114 answers Q-227.

## D-115 lets the landscape refuse a downgrade

- Date: 2026-12-14
- Stage: 9
- Decision: An intent that moves a slot to an older release needs an approval on the landscape.
- Rejected: A downgrade that the control plane decides alone.
- Replaces: none

A release keeps its valid signature for good, so the signature cannot stop a downgrade.
D-107 lets a developer roll back, and that rollback now waits for the landscape.
D-068 lets the configuration of a landscape approve a grant automatically.
Q-234 asks for the same rule here, and Q-235 asks whether a removal needs the approval too.
D-115 answers Q-230.

## D-116 keeps an append-only Merkle log on the control plane

- Date: 2026-12-14
- Stage: 9
- Decision: The control plane keeps an append-only Merkle log of intents, approvals, and central gate results.
- Rejected: No log, which leaves a rewrite of history without a trace.
- Replaces: none

The log shows a rewrite of history, and it prevents none.
D-014 keeps all state in one Postgres, and that includes the log.
Central gate results get their proof through the log, which bears on Q-220.
Q-236 asks whether each sync returns the signed checkpoint of the log to the bridge.
D-116 answers Q-229.

## D-117 passes every hand-off between components through the core

- Date: 2026-12-14
- Stage: 4
- Decision: Every service that brokers data or work between components is part of the core. No component calls another component.
- Rejected: Direct calls between components.
- Replaces: none

D-058 ruled this for data, and D-117 extends it to work.
The core commits a job in the transaction that causes it, as D-041 already ruled.
A component holds a call to the core open, takes a job, and writes the result back.
That mechanism is a proposal of the design, and the design owner decided only the place of the broker.
Bundle bytes are no hand-off: a build worker writes to the store, and a bridge reads from it (D-060).
While the core is down, no component gets work, which D-059 accepts.
D-117 answers Q-251.

## D-118 lets a ring hold landscape groups and single landscapes

- Date: 2026-12-15
- Stage: 1
- Decision: A ring holds one or more landscape groups, single landscapes, or both. "Ring" does not replace "landscape group".
- Rejected: "Ring" as a new name for a landscape group.
- Replaces: none

D-099 named the vertex of the rollout graph, and D-118 says what it holds.
D-074 read one level of the graph as one landscape group, and D-118 widens that.
D-118 answers Q-158.

## D-119 models a region as a ring

- Date: 2026-12-15
- Stage: 1
- Decision: A region is a ring. Konfidence has no region entity of its own.
- Rejected: A region as a label on a landscape. A region as a landscape group.
- Replaces: none

The draft `drafts/application-grafana-regions.png` already shows one ring per region.
D-119 answers Q-241.

## D-120 lets the identity service sign the identity token of a bridge

- Date: 2026-12-15
- Stage: 2
- Decision: The identity service signs the identity token of a bridge.
- Rejected: A token that the bridge signs with its enrolled key, which a security review recommended.
- Replaces: none

The identity service owns the key that signs these tokens (D-079).
Q-254 asks how the request of a bridge reaches the identity service.
D-120 answers Q-142.

## D-121 lets a project bring its issuer key or keep it in its own KMS

- Date: 2026-12-15
- Stage: 2
- Decision: A project can upload its own issuer key, or keep the key in a KMS of the project.
- Rejected: Either way as the only option.
- Replaces: none

D-012 lets a project customise its issuer, and D-080 lets an installation plug in a KMS.
D-121 answers Q-148.

## D-122 takes the images of a release from the rendered chart

- Date: 2026-12-15
- Stage: 3
- Decision: The build renders the chart and parses every image from the result. A release also pins images that only a test hook uses.
- Rejected: A list of images that the user keeps.
- Replaces: none

The sample of 2026-12-14 found four images this way, and one of them runs only in a test hook.
The rendered result depends on values, which leads to Q-255.
D-122 answers Q-207 and Q-239.

## D-123 fails the build when it cannot pull an image

- Date: 2026-12-15
- Stage: 3
- Decision: The build fails if it cannot pull an image. An image that disappears later fails on the landscape as in plain Kubernetes, with `ImagePullBackOff`.
- Rejected: A promotion that waits for a lost image.
- Replaces: none

Pods that run keep running, and a new pod on a node without the image cannot start.
An offline landscape gets its images in the archive (D-021), so a later loss only matters before the export.
A first version of D-123 said that Konfidence keeps no copy, which the answer did not say.
D-154 lets images travel through the store, and the design corrected D-123 on 2026-12-15.
D-123 answers Q-208.

## D-124 ranks the levels that set values

- Date: 2026-12-15
- Stage: 3
- Decision: A later level wins over an earlier one: project, application, ring, landscape group, landscape.
- Rejected: none discussed
- Replaces: none

The design owner gave this order on 2026-12-15, from the weakest level to the strongest.
Projects get values of their own, which no earlier entry named.
D-077 ranks the sources of values, and D-124 ranks the levels inside Konfidence.
The design owner placed `values.yaml` above every level, and D-077 places the application repository last.
Q-256 asks which order holds, and where the landscape policy falls.
D-124 answers Q-242 except for that point.

## D-125 lets the bridge fill placeholders, including built-in ones

- Date: 2026-12-15
- Stage: 3
- Decision: The bridge fills each placeholder from values that the intent carries and signs. Users define placeholders, and the landscape fills a set of built-in ones. A ring can set any value, also one without a placeholder. A placeholder without a value fails the change at once.
- Rejected: A control plane that fills placeholders before it signs the intent.
- Replaces: none

Built-in placeholders keep landscape data on the landscape, as D-067 demands.
The design owner asked for "fail fast": Konfidence refuses the change before any ring starts.
A built-in placeholder that a landscape cannot fill fails on that landscape.
Q-257 asks which built-in placeholders exist, and Q-245 asks for the syntax.
D-125 answers Q-243, Q-244, Q-246, and Q-248.

## D-126 applies a change of ring values to new releases only

- Date: 2026-12-15
- Stage: 3
- Decision: A change to the values of a ring applies to new releases only. A running release keeps its values.
- Rejected: A change that alters the release that runs.
- Replaces: none

D-032 already makes a configuration change in Konfidence a new release.
D-126 answers Q-247.

## D-127 ranks the five threats and limits the damage of a compromised control plane

- Date: 2026-12-15
- Stage: 9
- Decision: The threats rank in this order: stolen Git credential, compromised bridge, tampered offline medium, hostile project, compromised control plane. A compromised control plane can do everything that its grants allow. The design limits that damage by keeping signing out of the core.
- Rejected: A design that claims to stop a compromised control plane.
- Replaces: none

The design owner gave the order and the realistic limit on 2026-12-15.
D-079 keeps the signing keys in the signer, and D-127 makes that the main defence.
D-127 answers Q-086 and Q-087.

## D-128 keeps the control plane and a bridge compatible across three versions

- Date: 2026-12-15
- Stage: 9
- Decision: The control plane and a bridge work together while they are at most three minor versions apart.
- Rejected: none discussed
- Replaces: none

D-028 leaves bridge upgrades to the landscape operator, so the gap grows without a push from Konfidence.
D-128 answers Q-088 and Q-259.

## D-129 takes a statement of the identity service as proof from a person

- Date: 2026-12-15
- Stage: 9
- Decision: Proof from a person is a statement that the identity service signs.
- Rejected: A signature from a key that the person holds, because the user experience suffers.
- Replaces: none

The signer needs the public key of the identity service to check such a statement, which bears on Q-253.
D-129 answers Q-231.

## D-130 treats a change to a rollout rule like a promotion

- Date: 2026-12-15
- Stage: 9
- Decision: A change to a rollout rule needs the same proof as a promotion. The change starts no rollout and applies from the next rollout on.
- Rejected: A change that takes effect in a running rollout.
- Replaces: none

The same answer settles Q-160 for the rollout graph, by the reading of the design.
D-130 answers Q-232 and Q-160.

## D-131 lets a landscape approve a downgrade automatically and treats a removal like a downgrade

- Date: 2026-12-15
- Stage: 9
- Decision: The configuration of a landscape can approve a downgrade automatically, as it can approve a grant. The removal of an application instance needs the same approval as a downgrade.
- Rejected: A downgrade that always waits for a person.
- Replaces: none

D-131 extends D-115 and follows D-068.
D-131 answers Q-234 and Q-235.

## D-132 lets the bridge check the log checkpoint on every sync

- Date: 2026-12-15
- Stage: 9
- Decision: Each sync returns the signed checkpoint of the Merkle log. The bridge checks it against the checkpoint that it kept.
- Rejected: A checkpoint that only auditors read.
- Replaces: none

A rewrite of history then shows on the next sync of any bridge (D-116).
The sample of 2026-12-14 already returns the checkpoint on each sync.
D-132 answers Q-236.

## D-133 ships all five DORA metrics per application and per project

- Date: 2026-12-15
- Stage: 8
- Decision: Konfidence shows all five DORA metrics. The view per application comes first, and the view per project follows.
- Rejected: A subset of the metrics in the first release.
- Replaces: none

D-133 answers Q-082.

## D-134 builds the rollout, promotion, application, and settings screens first

- Date: 2026-12-15
- Stage: 8
- Decision: The first screens cover rollouts, promotions, applications, and settings.
- Rejected: none discussed
- Replaces: none

The drafts in `drafts/` already cover these screens in a first version.
D-134 answers Q-085.

## D-135 shows project and application names to an operator outside a sovereign setup

- Date: 2026-12-15
- Stage: 8
- Decision: The UI shows the names of projects and applications to an operator outside a sovereign setup.
- Rejected: Hidden names in every setup.
- Replaces: none

D-067 still hides the names in a sovereign setup.
D-135 answers Q-162.

## D-136 gives a release no page of its own

- Date: 2026-12-15
- Stage: 8
- Decision: A release has no page of its own. The application page and the rollout page show the release.
- Rejected: A release page apart from its rollout.
- Replaces: none

The design owner asked for a tight integration on 2026-12-15.
D-136 answers Q-163.

## D-137 gives settings their own navigation with a page for each ring and each edge

- Date: 2026-12-15
- Stage: 8
- Decision: A settings page replaces the main sidebar, and the user returns through the back button and the breadcrumbs. The second factor belongs to the role, set once. Each ring and each edge gets a settings page of its own. The settings navigation lists it as a sub item.
- Rejected: Panels beside the graph, which the drafts showed for rings and edges.
- Replaces: none

The drafts `app-settings-rings-edge.png` and `app-settings-rings-ring.png` need that change.
D-137 answers Q-165, Q-166, and Q-167.

## D-138 names the CLI kden and shows the state by intent

- Date: 2026-12-15
- Stage: 8
- Decision: The CLI has the name `kden`, and a person logs in with `kden login`. Its view of the deployed state depends on what the user asks. Its tree follows the rollout graph.
- Rejected: One fixed view of the deployed state.
- Replaces: none

A ring with two predecessors appears twice in the tree, as the developer journey draft shows.
The developer journey draft still names the CLI `konfidence`.
D-142 fixes how `kden login` proves the person.
D-138 answers Q-178, Q-179, and Q-182.

## D-139 reaches developers in chat and by e-mail through the webhook mechanism

- Date: 2026-12-15
- Stage: 8
- Decision: Konfidence sends developers the state in chat and by e-mail. Both use the same mechanism as outgoing webhooks.
- Rejected: A channel of its own for each kind of message.
- Replaces: none

Q-173 asks which component sends webhooks, and so it also decides who sends these messages.
D-139 answers Q-180.

## D-140 shows the full diff that a landscape policy makes to the values

- Date: 2026-12-15
- Stage: 8
- Decision: The control plane shows exactly which values a landscape policy changed.
- Rejected: A view that shows only that the values differ.
- Replaces: none

The values draft shows that values differ but not how, and it needs that change.
D-063 and D-067 give the operator authority over data in a sovereign setup, so Q-260 asks.
D-140 answers Q-249.

## D-141 marks a placeholder with ${{ }} and fills it in the build worker too

- Date: 2026-12-15
- Stage: 3
- Decision: A placeholder has the form `${{ name }}`. The build worker fills placeholders before it renders the chart, so an image reference may contain a placeholder.
- Rejected: Helm syntax `{{ }}` for placeholders, because charts already use it in their values.
- Replaces: none

The build worker needs the filled image references to pin each image by digest (D-122).
The bridge still fills the placeholders on the landscape from the signed values (D-125).
The release manifest then lists every image that any value level can produce (D-109).
Q-255 asks how often the worker renders, and Q-262 asks about built-in placeholders in an image.
D-141 answers Q-245 and one part of Q-255.
D-143 replaces the part on the build worker and on image references.

## D-142 logs a person in to kden through the browser with PKCE

- Date: 2026-12-15
- Stage: 8
- Decision: `kden login` opens the browser and runs the authorisation code flow with PKCE against the identity service.
- Rejected: A device code flow.
- Replaces: none

Machine callers keep OIDC tokens and API tokens (D-025).
The flow needs a browser on the machine that runs `kden`.
D-142 answers Q-261.

## D-143 keeps placeholders out of image references

- Date: 2026-12-15
- Stage: 3
- Decision: An image reference takes no placeholder. The build worker renders the chart with standard Helm and pins the images it finds. Every landscape of a release gets the same images.
- Rejected: Placeholders in image references, which D-141 allowed. The design owner called them overengineering.
- Replaces: D-141, for image references

The source of an image stays the same, and only its destination differs.
The landscape registry of D-108 is that destination.
The build worker renders once, so Q-255 and Q-262 no longer apply.
A value level can still override an image value such as a tag, which leads to Q-263.
D-143 retires Q-255 and Q-262.

## D-144 passes values as plain Helm values and drops placeholders

- Date: 2026-12-15
- Stage: 3
- Decision: Each value level sets plain Helm values. The control plane merges the levels for each landscape and signs the result in the intent. The bridge hands the values to Flux or Argo CD without a layer of its own.
- Rejected: Placeholders that the bridge fills, which D-125 and D-141 chose. Built-in placeholders.
- Replaces: D-125 and D-141, except that a ring can still set any value

The intent already exists once per landscape (D-036), so values per landscape cost no extra build.
A value that combines parts works only where the chart builds it from separate values.
Otherwise the user sets the whole value on the level that needs it.
The landscape policy stays the override of the operator (D-077).
D-144 retires Q-257 and changes R-046.

## D-145 treats an image value on a ring or a landscape as user error

- Date: 2026-12-15
- Stage: 3
- Decision: A value level that changes an image value, such as a tag, makes a user error. Konfidence does not check for it.
- Rejected: A check in the build. A check on the bridge against the release manifest.
- Replaces: none

Such an image has no pinned digest and no pull check at build time (D-122, D-123).
The landscape then runs an image that the release manifest does not list.
D-145 answers Q-263.

## D-146 splits Git scans and webhooks across the core and the workers

- Date: 2026-12-15
- Stage: 4
- Decision: A worker scans Git. The core receives webhooks from Git hosts through the API. A worker sends outgoing webhooks.
- Rejected: One component for all three jobs.
- Replaces: none

The design owner named no specific worker for outgoing webhooks.
Chat and e-mail use the same mechanism (D-139), and the webhook secrets belong to the sender (D-079).
D-146 answers Q-173.

## D-147 lets each component export its own metrics

- Date: 2026-12-15
- Stage: 4
- Decision: Each component exports its own metrics to Prometheus. The core exports the rollout data, because it holds the data.
- Rejected: One component that exports for all others.
- Replaces: none

Q-264 asks which component reads the signals that gates use.
D-147 answers Q-176 in part.

## D-148 stores bundles in S3 and serves every file through a signed link

- Date: 2026-12-15
- Stage: 4
- Decision: The store of a project is an S3-compatible object store. Every download uses a signed link, so the core never streams bundle bytes.
- Rejected: A project registry as store. Downloads through the API.
- Replaces: D-060, and the store choice of D-007

D-007 still gives each project one store.
D-148 answers Q-185, Q-197, and Q-210.

## D-149 keeps a fixed count of releases and shares blobs across the projects of an organisation

- Date: 2026-12-15
- Stage: 4
- Decision: The store keeps the bundles of a fixed count of recent releases. That count sets how far a rollback reaches. All projects of an organisation share blobs, because each blob has a content digest.
- Rejected: Retention while deployed. Retention for an audit period. Deduplication only inside one project.
- Replaces: none

The organisation wall of D-047 still separates blobs of different organisations.
Q-192 asks who sets the count.
D-149 answers Q-188 and Q-189.

## D-150 lets the delivery of a release recover after an outage

- Date: 2026-12-15
- Stage: 4
- Decision: No outage needs to leave delivery running. After an outage of the API, the database, or the store, delivery recovers.
- Rejected: Delivery that keeps running through each outage.
- Replaces: none

D-059 already accepts an outage that stops promotions.
D-150 answers Q-190.

## D-151 uses plain gRPC for internal calls on a port of their own

- Date: 2026-12-15
- Stage: 4
- Decision: Components talk to the core with plain gRPC, on a port apart from the public API. The public API keeps Connect.
- Rejected: Plain gRPC for every client.
- Replaces: none

D-042 still holds for the UI, the CLI, CI systems, the Terraform provider, and bridges.
D-151 answers Q-250.

## D-152 hands out credentials and public keys through internal services

- Date: 2026-12-15
- Stage: 4
- Decision: An intermediate service decrypts a Git or registry credential and hands it to the build worker. The signer gets the public keys for a proof from the core, the identity service, or an internal KMS service.
- Rejected: A build worker that decrypts credentials itself.
- Replaces: none

A compromised core that supplies public keys can forge a proof.
D-127 accepts that risk, because it ranks a compromised control plane last.
Q-265 asks whether the intermediate and the internal KMS service are one component.
D-152 answers Q-252 and Q-253.

## D-153 lets the bridge hand a bundle to the engine through its custom resources

- Date: 2026-12-15
- Stage: 6
- Decision: The bridge writes the custom resources of Flux or Argo CD. Integration code in Go exists for each engine.
- Rejected: A file drop that the engine watches.
- Replaces: none

The engine pulls the bundle from the landscape registry (D-108).
D-345 moves the writing of engine resources from the bridge into the adapter.
D-153 answers Q-174.

## D-154 carries images through the store into the landscape registry

- Date: 2026-12-15
- Stage: 6
- Decision: Images that the build detects travel by value through the store. The landscape registry receives them, and Konfidence rewrites image references to it. An application can instead use standard OCI images from their source, without a copy.
- Rejected: Images that always come from their source registry.
- Replaces: none

The option per application lowers the operating effort for companies with a standard OCI setup.
The bridge ships the landscape registry, or the operator provides it, by setup configuration.
Q-206 and Q-209 still ask about credentials and limits for pulls from a source registry.
D-154 answers Q-187, Q-191, and Q-198.

## D-155 puts values in the intent and limits the one minute of R-018 to the intent

- Date: 2026-12-15
- Stage: 6
- Decision: The values of a landscape travel in the intent, because the bundle is the same for every landscape. The 1 min of R-018 covers the intent only. A bridge fetches no bundle before the promotion reaches its ring. An offline archive is complete in itself.
- Rejected: Values inside the bundle. A fetch before the ring opens. An archive that holds only what the landscape lacks.
- Replaces: none

D-144 already merges the values per landscape in the control plane.
D-155 answers Q-193, Q-194, Q-195, and Q-196.

## D-156 leaves verification on Argo CD landscapes to the bridge

- Date: 2026-12-15
- Stage: 6
- Decision: On a landscape with Argo CD, only the bridge verifies the bundle.
- Rejected: PGP provenance for each chart.
- Replaces: none

Flux landscapes keep the second check by the engine (D-110).
D-156 answers Q-203.

## D-157 fixes the mission statement of Konfidence

- Date: 2026-12-15
- Stage: 10
- Decision: The mission statement reads as the text below, word for word.
- Rejected: A promise of proof of what runs. The landscape operator controls the bridge and can redact its report (R-043). A promise of full control. The landscape operator can refuse a deployment (R-019).
- Replaces: none

```text
Our mission is to let organisations deliver software to every cluster they depend on, whoever operates it and wherever it runs.
```

The pitch opens with this statement (D-029).

## D-158 ships the CLI as a binary of its own

- Date: 2026-12-15
- Stage: 4
- Decision: The CLI ships as its own binary, apart from the binary of the control plane.
- Rejected: The CLI as a mode of the control-plane binary.
- Replaces: none

D-070 still covers the modes of the control plane.
D-176 names the CLI binary.

## D-159 keeps the core and the bridge in one repository

- Date: 2026-12-15
- Stage: 4
- Decision: The core and the bridge live in `konfidence-project/konfidence`, on the branch `v2`.
- Rejected: A repository of its own for the bridge.
- Replaces: none

Each end still builds without the other (build plan, phase 3).
The design owner discusses shared code separately.

## D-160 builds the mock bridge as a fake engine adapter

- Date: 2026-12-15
- Stage: 6
- Decision: The mock bridge is the bridge with a fake engine adapter. The adapter takes a deployment and produces one of several outcomes.
- Rejected: A separate program that only speaks the protocol.
- Replaces: none

The fake adapter sits next to the adapters for Flux and Argo CD (D-153).
At first, the adapter only produces outcomes.

## D-161 builds the UI with Vite and React, without server rendering

- Date: 2026-12-15
- Stage: 8
- Decision: The UI lives in `platforms/web`. It uses Vite and React and renders in the browser only, with the current React rendering settings.
- Rejected: Server-side rendering.
- Replaces: none

The October design picked Svelte, and D-161 replaces that choice.
D-161 answers Q-083.
Q-273 asks what the current rendering settings include.

## D-162 lets only the UI speak HTTP

- Date: 2026-12-15
- Stage: 4
- Decision: The UI speaks HTTP with types that buf generates from the protobuf schema. Every other client and component speaks gRPC.
- Rejected: HTTP with JSON for the CLI, CI systems, and the Terraform provider, which D-042 allowed.
- Replaces: D-042

One protobuf schema still serves every client.
R-024 still holds, and CI systems and the Terraform provider call the API through gRPC.
Q-272 asks which handler answers the HTTP calls of the UI.

## D-163 moves the design files into the v2 branch

- Date: 2026-12-15
- Stage: 10
- Decision: The design files move into `docs/design` on the branch `v2`. The pitch, the films, and the UI drafts stay outside the repository for now.
- Rejected: none discussed
- Replaces: none

The design owner kept the films and the pitch outside.
The path `docs/design` and the place of the drafts are proposals.
The drafts are exports from Figma, and the pitch uses them.

## D-164 fixes the toolchain and the place of specs

- Date: 2026-12-15
- Stage: 4
- Decision: The toolchain is mise, Cobra, Ginkgo, Task, Air, Vite, and buf. A spec lives in `docs/specs/<topic>/spec.md`.
- Rejected: The runner and the toolchain manager of v1, Make and Hermit.
- Replaces: none

Command files under `cmd/` hold no business logic, and each command has a file of its own.
`docs/specs/toolchain/spec.md` holds the requirements and their checks.
The path `docs/specs` is a proposal, and the folder per topic follows the design owner.
D-188 renames the file to `SPEC.md` and fixes its format.

## D-165 serves the UI and the public API through connect-go

- Date: 2026-12-15
- Stage: 4
- Decision: connect-go serves the UI and every public API service. The handlers answer the Connect protocol from the UI and gRPC from every other client.
- Rejected: grpc-gateway and a gRPC-Web proxy in front of grpc-go.
- Replaces: none

D-162 still holds, because the CLI, CI systems, and the Terraform provider call the same handlers through gRPC.
Q-280 asks which library serves the bridge API and the internal API of the core.
D-165 answers Q-272.

## D-166 completes the toolchain

- Date: 2026-12-15
- Stage: 4
- Decision: pnpm installs the UI packages, and Vitest tests the UI. The repository commits generated code. golangci-lint enforces the import rule of `cmd/`. buf plugins run locally.
- Rejected: npm. Generated code that every build creates again. Plugins that run remotely on the Buf Schema Registry.
- Replaces: none

D-166 answers Q-274, Q-275, Q-276, Q-277, and Q-278.

## D-167 runs local services as native processes, as pgx does

- Date: 2026-12-15
- Stage: 4
- Decision: Local development and tests run without Docker. process-compose supervises a native PostgreSQL 18, and each checkout gets its own ports and state.
- Rejected: Docker Compose. Containers fit badly into the workspaces of AI agents.
- Replaces: none

The setup follows `DEVELOPMENT.md` of `jackc/pgx`, which gives every git worktree its own clusters.
In pgx, the system package manager installs PostgreSQL, and mise installs everything else.
kind and k3d need Docker, so Q-281 asks for another local cluster.
PostgreSQL 18 matches pgx and is a proposal.
D-167 answers Q-279.
D-168 replaces D-167.

## D-168 runs Postgres in Docker Compose and the local cluster in kind

- Date: 2026-12-15
- Stage: 4
- Decision: Docker Compose runs the local Postgres. kind runs the local cluster for the engine adapters.
- Rejected: A native Postgres under process-compose, as in pgx (D-167).
- Replaces: D-167

kind needs Docker anyway, so a native Postgres saves no dependency.
Each checkout still runs its own Postgres, so worktrees run side by side.
D-168 answers Q-281.

## D-169 keeps the internal API on grpc-go

- Date: 2026-12-15
- Stage: 4
- Decision: grpc-go serves the internal API between the core and its components, without HTTP. Connect stays on the public side for its generated clients and its HTTP transport.
- Rejected: connect-go for the internal API. The design owner rates its handler stack poorly.
- Replaces: none

D-165 still holds for the UI and the public API.
The design owner dislikes the URLs of the Connect protocol, so Q-282 asks how public URLs look.
Q-280 now asks only about the bridge API.
D-170 replaces D-169.

## D-170 serves every API through connect-go v2 on two ports

- Date: 2026-12-15
- Stage: 4
- Decision: connect-go v2 serves the internal API and the public API. Each API listens on a port of its own.
- Rejected: grpc-go for the internal API (D-169). The concern about the handler stack applied to connect-go v1.
- Replaces: D-169

Version 2 registers services on a `connect.Server`, and `connecthttp.Mount` serves Connect, gRPC, and gRPC-Web.
Components still call the internal API through gRPC, as D-162 requires.
The public port serves the UI, the CLI, CI systems, and the Terraform provider (D-165).
Q-280 asks which port the bridge calls.
D-172 adds a third port for the bridge.

## D-171 adds REST paths to the public API through Vanguard

- Date: 2026-12-15
- Stage: 4
- Decision: Vanguard serves REST paths on the public port, from `google.api.http` annotations in the schema. Connect paths stay for the generated clients.
- Rejected: Connect paths as the only public URLs.
- Replaces: none

Vanguard runs inside the core and needs no generated gateway code.
Its README calls it alpha, and its newest release is v0.6.0 from 2026-12-03.
Q-283 asks where the annotation files come from.
D-171 answers Q-282.

## D-172 gives the bridge API a port of its own

- Date: 2026-12-15
- Stage: 4
- Decision: The bridge API listens on a third port, apart from the public API and the internal API.
- Rejected: Bridge traffic on the public port.
- Replaces: none

Bridge traffic needs load balancing of its own, because the core holds sync calls open (D-038).
The bridge still dials out on port 443 of its landscape (D-015).
D-172 answers Q-280.

## D-173 pins the Google annotations from the Buf Schema Registry

- Date: 2026-12-15
- Stage: 4
- Decision: `buf.yaml` depends on `buf.build/googleapis/googleapis`. `buf.lock` pins the commit and the digest of that module.
- Rejected: Copies of the annotation files in the repository.
- Replaces: none

Code generators still run locally (D-166).
A new commit of the module lands only through a reviewed change of `buf.lock`.
D-173 answers Q-283.

## D-174 gives each component a Go module of its own

- Date: 2026-12-15
- Stage: 4
- Decision: Each component is a Go module of its own. One `go.work` at the repository root joins all modules.
- Rejected: One module for the whole repository. One module per end.
- Replaces: none

The design owner asked for a new rule for `internal/` and `pkg/` folders.
Q-284 asks for the strict layout of a module.

## D-175 puts every Go module under git.konfidence.cloud

- Date: 2026-12-15
- Stage: 4
- Decision: Every Go module path starts with `git.konfidence.cloud`.
- Rejected: Module paths under `github.com/konfidence-project/konfidence`.
- Replaces: none

Go tools resolve the domain only if it serves `go-import` meta tags.
D-185 drops the `konfidence/` path segment.

## D-176 names the CLI binary kden

- Date: 2026-12-15
- Stage: 4
- Decision: The CLI binary is `kden`.
- Rejected: none discussed
- Replaces: none

## D-177 allows the signer next to the core in single-binary mode

- Date: 2026-12-15
- Stage: 9
- Decision: In single-binary mode, the signer runs in the same process as the core, without an extra flag.
- Rejected: A development flag that guards this combination.
- Replaces: none

D-079 keeps a signing key out of every process that parses input from outside.
Single-binary mode breaks that rule, so a compromised core reaches the signing keys there.
D-127 limits the damage of a compromised control plane through a separate signer. That limit needs separate processes.

## D-178 starts each component through a subcommand

- Date: 2026-12-15
- Stage: 4
- Decision: One image ships the control plane. A subcommand of the binary selects the components a process runs.
- Rejected: One image per component.
- Replaces: none

Single-binary mode runs every component in one process.
In production, each subcommand runs as a deployment of its own.

## D-179 always starts all three ports of the core

- Date: 2026-12-15
- Stage: 4
- Decision: The core always listens on the public port, the bridge port, and the internal port.
- Rejected: A core that starts only some of its ports.
- Replaces: none

## D-180 keeps the Helm charts and the generated TypeScript code in this repository

- Date: 2026-12-15
- Stage: 4
- Decision: The Helm charts live in this repository. The generated TypeScript code lives under `platforms/`.
- Rejected: A repository of its own for the charts.
- Replaces: none

## D-181 follows the standard Go module layout

- Date: 2026-12-15
- Stage: 4
- Decision: Every module follows the layout of `go.dev/doc/modules/layout`. Commands live in `cmd/`, private packages in `internal/`, and no module has a `pkg/` folder.
- Rejected: A layout of our own with extra rules for exported names.
- Replaces: none

D-181 answers Q-284 in part.

## D-182 builds a component registry of our own

- Date: 2026-12-15
- Stage: 4
- Decision: Konfidence builds its own registry for components, their dependencies, and their lifecycle. The design follows the module manager of Loki.
- Rejected: The packages `modules` and `services` of `grafana/dskit`.
- Replaces: none

## D-183 lets one process run a list of components

- Date: 2026-12-15
- Stage: 4
- Decision: The subcommand that starts components takes a list of names, or `all`.
- Rejected: One component or all components per process.
- Replaces: none

## D-184 runs each engine adapter as a binary of its own

- Date: 2026-12-15
- Stage: 6
- Decision: Each engine adapter is a binary of its own inside the bridge image. The bridge talks to it through gRPC over a Unix socket.
- Rejected: Adapters compiled into the bridge binary.
- Replaces: none

D-333 replaces D-184. Adapters now talk to the bridge through custom resources.
The fake adapter of D-160 and the adapters of D-153 follow this rule.
Q-285 asks which process starts an adapter.
D-190 answers Q-285.

## D-185 drops the project segment from module paths

- Date: 2026-12-15
- Stage: 4
- Decision: A module path is `git.konfidence.cloud/` followed by the module's directory, without a `konfidence/` segment.
- Rejected: `git.konfidence.cloud/konfidence/` as prefix.
- Replaces: none

## D-186 gives every process a fourth port for operations

- Date: 2026-12-15
- Stage: 4
- Decision: Every process listens on an operations port for health checks and metrics.
- Rejected: Health checks and metrics on the API ports.
- Replaces: none

## D-187 names the generated TypeScript package kden-api

- Date: 2026-12-15
- Stage: 8
- Decision: The generated TypeScript code forms the package `kden-api` under `platforms/`.
- Rejected: none discussed
- Replaces: none

## D-188 requires a SPEC.md for every core library and every generic concept

- Date: 2026-12-15
- Stage: 4
- Decision: Every core library and every generic concept has a `SPEC.md` next to its code. The format follows `platform/go/jobs/SPEC.md` of the Juratherm ERP.
- Rejected: Specs only in `docs/specs`, apart from the code.
- Replaces: none

A spec uses the key words of RFC 2119, numbered sections, and tables for fields, errors, and outcomes.
It ends with conformance tests, safe changes, open cases, and a real example.
`docs/specs/TEMPLATE.md` holds the skeleton.
A specification for the whole repository, such as the toolchain, stays in `docs/specs/<topic>/SPEC.md`.
The short form of each spec goes into the `CLAUDE.md` of its directory.
Q-286 asks which concepts need a spec first.

## D-189 fixes the top-level layout of the repository

- Date: 2026-12-15
- Stage: 4
- Decision: The repository has these top-level folders: `proto/`, `api/`, `internal/`, `controlplane/`, `bridge/`, `adapters/`, `kden/`, `cmd/`, `platforms/`, `helm/`, and `docs/`. All shared Go code forms one module in `internal/`.
- Rejected: One module per shared package. Protobuf files inside `api/`.
- Replaces: none

`controlplane/` holds one module per component (D-174).
`cmd/` holds one module per binary. An adapter binary is named `konfidence-adapter-<engine>`.
Go lets only modules under `git.konfidence.cloud/` import the `internal/` module.
The design owner finds the component names weak, so Q-287 asks for new ones.
D-189 answers Q-284 for the layout. The runtime spec settles the transports.

## D-190 lets the bridge start its adapters as child processes

- Date: 2026-12-15
- Stage: 6
- Decision: The bridge starts each adapter as a child process. It owns the Unix socket and restarts a failed adapter.
- Rejected: A supervisor apart from the bridge.
- Replaces: none

An adapter lives and dies with its bridge.
D-333 drops the Unix socket. Bridge and adapter talk through custom resources.

## D-191 names the control-plane components

- Date: 2026-12-15
- Stage: 4
- Decision: The components are `core`, `builder`, `promoter`, `signer`, `issuer`, `notifier`, `scanner`, and `keyring`. One lowercase word names a component everywhere: folder, `run` argument, Helm values, metrics, and glossary.
- Rejected: Names with suffixes such as worker, engine, or service.
- Replaces: none

The builder was the build worker, and the promoter was the promotion engine.
The issuer was the identity service.
The scanner reads Git (D-146), and the notifier sends webhooks, chat, and e-mail (D-139).
The keyring decrypts credentials and serves public keys (D-152).
If Q-264 creates a component for gate signals, its name is `observer`.
D-191 answers Q-265 and Q-287.

## D-192 orders every command as noun, then verb

- Date: 2026-12-15
- Stage: 4
- Decision: Every binary orders a command as noun, then verb, such as `kden promotion approve`.
- Rejected: Verb, then noun, as in `kubectl`.
- Replaces: none

## D-193 limits kden to user operations

- Date: 2026-12-15
- Stage: 8
- Decision: `kden` runs user operations and never changes configuration. Configuration changes go through the Terraform provider. `kden` shows configuration read-only, such as rings, landscape groups, and grants.
- Rejected: Commands in `kden` that create or edit configuration.
- Replaces: none

## D-194 nests command files as the Cobra user guide suggests

- Date: 2026-12-15
- Stage: 4
- Decision: A binary module keeps `main.go` at its root and its commands under `cmd/`. A command with subcommands is a package of its own, and each command has a file of its own.
- Rejected: Flat files in `package main`, which the layout spec allowed before.
- Replaces: none

A parent command adds only its immediate subcommands, as the Cobra user guide shows.
The layout spec follows from version 0.2.0 on.

## D-195 runs schema migrations as a separate job

- Date: 2026-12-15
- Stage: 4
- Decision: `konfidence migrate` changes the database schema as a job of its own, before the core starts. The core never migrates on start.
- Rejected: Migrations at the start of the core under a database lock.
- Replaces: none

Replicas that start together and wait on one lock can deadlock a scale-up.

## D-196 lets a bridge enrol on start or through a command

- Date: 2026-12-15
- Stage: 5
- Decision: `konfidence-bridge run` enrols on its first start. `konfidence-bridge enrol` enrols without a network path, for fully offline landscapes.
- Rejected: Only one of the two ways.
- Replaces: none

Phase 5 of the build plan fixes how an offline enrolment travels.

## D-197 puts offline transfers into kden on both sides

- Date: 2026-12-15
- Stage: 6
- Decision: `kden` exports and imports offline archives and attestations, on the control plane and on the landscape. A subcommand or a flag targets a landscape.
- Rejected: Offline commands in the bridge binary.
- Replaces: none

`kden` serves R-042 on the landscape.
Q-288 asks how `kden` reaches a bridge, and Q-289 asks for the form of the landscape target.

## D-198 gives the signer a command for its keys

- Date: 2026-12-15
- Stage: 9
- Decision: `konfidence signer keys init` creates the signing keys of an installation.
- Rejected: Keys only from Vault or a KMS.
- Replaces: none

## D-199 makes a landscape a kind of kden context

- Date: 2026-12-15
- Stage: 6
- Decision: A `kden` context points at a control plane or at the bridge of a landscape. A command runs against the current context.
- Rejected: A `landscape` subcommand, which clashes with `landscape list`. A `--landscape` flag on each command.
- Replaces: none

D-199 answers Q-289.

## D-200 lets kden reach a bridge through the Kubernetes API

- Date: 2026-12-15
- Stage: 6
- Decision: `kden` port-forwards through the Kubernetes API of the landscape to a bridge API. That API listens only on localhost inside the pod.
- Rejected: A Unix socket that needs `kden` inside the pod. A port that the landscape exposes.
- Replaces: none

The RBAC of the landscape decides who may export attestations or import archives, as R-019 asks.
The bridge API on localhost comes on top of the operations port of D-186.
D-200 answers Q-288.

## D-201 builds every command through a constructor

- Date: 2026-12-15
- Stage: 4
- Decision: Each command has a constructor `NewCommand`, and its parent calls it. No command uses `init()` or a package-level variable.
- Rejected: Registration through `init()`, as the Cobra user guide shows.
- Replaces: none

A test then builds a fresh command tree without shared state.
A leaf in the same package uses `new<Name>Command`, because Go allows one `NewCommand` per package.

## D-202 keeps configuration changes in protobuf services of their own

- Date: 2026-12-15
- Stage: 4
- Decision: Every RPC that changes configuration lives in a protobuf service of its own. A lint rule keeps the generated clients of those services out of `kden`.
- Rejected: Services that mix user operations with configuration changes.
- Replaces: none

The Terraform provider calls the configuration services (D-193).
Phase 5 of the build plan splits the public API along this line.
D-202 answers Q-290.

## D-203 checks structure with golangci-lint, never with tests

- Date: 2026-12-15
- Stage: 4
- Decision: No test checks the structure of code, such as a command tree. golangci-lint checks every structural rule of the specs.
- Rejected: Tree tests that walk the commands of a binary.
- Replaces: none

## D-204 keeps every test on the business outcome

- Date: 2026-12-15
- Stage: 4
- Decision: Every test checks an outcome of what Konfidence builds. A human understands each test without reading the code.
- Rejected: Tests of internals, of wiring, or of call counts.
- Replaces: none

The toolchain spec states the rules as TC-33 to TC-38.

## D-205 keeps one hand-written golangci-lint configuration

- Date: 2026-12-15
- Stage: 4
- Decision: One `.golangci.yml` at the repository root holds every lint rule, and people maintain it by hand. Each rule message names the spec section it enforces.
- Rejected: A configuration generated from the tables of the specs. One configuration per module.
- Replaces: none

## D-206 puts the Konfidence analyzers under tools

- Date: 2026-12-15
- Stage: 4
- Decision: The analyzers of Konfidence live in the module `tools/lint`. `golangci-lint custom` builds them into the linter binary as module plugins.
- Rejected: Analyzers inside `internal/`, which holds code that the binaries ship.
- Replaces: none

`tools/` becomes the twelfth top-level folder of the layout spec.
`tools/lint/SPEC.md` states each analyzer and its rules (D-188).

## D-207 lets golangci-lint check the layout too

- Date: 2026-12-15
- Stage: 4
- Decision: The analyzer `kdenlayout` checks folders, module paths, `go.work`, and SPEC.md presence. `.golangci.yml` stays the one lint configuration (D-205).
- Rejected: A separate layout tool behind `task lint:layout`, which needs a second configuration.
- Replaces: none

`kdenlayout` runs its whole-repository checks once, on the package `git.konfidence.cloud/tools/lint`.
`.custom-gcl.yml` remains, because `golangci-lint custom` reads it to build the linter binary.

## D-208 checks imports by lint and leaves the rest of the layout to review

- Date: 2026-12-15
- Stage: 4
- Decision: golangci-lint checks only the import rules of the layout spec. Reviewers check folders, module paths, `go.work`, and SPEC.md presence.
- Rejected: The analyzer `kdenlayout` of D-207, which guards rules that cost nothing when broken.
- Replaces: D-207

The import rules stay in lint, because a wrong import breaks the separation of components and keys (D-117, D-127).

## D-209 queues work in the core on River and lets workers stream to any core

- Date: 2026-12-15
- Stage: 4
- Decision: The core keeps a work queue on River in its database. A worker holds a stream to any core replica and receives jobs from the queue through it. It stores each result through the API of the core. A failed job goes to the next worker.
- Rejected: Jobs held in the memory of one core replica. A scaled core loses or strands them.
- Replaces: none

River v0.51.2 is MPL-2.0 and uses the pgx v5 driver. Only the core touches its tables, so D-058 holds.
`konfidence migrate up` applies the River migrations together with the schema of the core (D-195).
A replica without an idle worker of the right kind snoozes the job. A snooze adds no attempt, as `river.JobSnooze` states in v0.51.2.
A retried job may run twice, so storing a result accepts the same result again.
The job hand-off spec states the details. D-209 answers Q-293.

## D-210 stops the whole process when one component fails

- Date: 2026-12-15
- Stage: 4
- Decision: A component that fails stops every component of its process, and the process exits with a non-zero code.
- Rejected: A process that keeps its other components running.
- Replaces: none

Kubernetes restarts the process. D-210 answers Q-294.

## D-211 drains a process for at most 30 seconds

- Date: 2026-12-15
- Stage: 4
- Decision: On SIGTERM, a process drains for at most 30 s and then exits. Held sync calls end at once, so bridges reconnect to another replica.
- Rejected: A drain that waits for held sync calls.
- Replaces: none

The design owner set 30 s. Ending held calls at once was the proposal that came with Q-295.
D-211 answers Q-295.

## D-212 fixes the default ports

- Date: 2026-12-15
- Stage: 4
- Decision: The default ports are public 8443, bridge 8444, internal 8445, and operations 9090.
- Rejected: none discussed
- Replaces: none

D-212 answers Q-296.

## D-213 speaks TLS on every hop to the core and reloads certificates from files

- Date: 2026-12-15
- Stage: 9
- Decision: Every API port of the core and every client of the core supports TLS in both directions. Each process reloads its certificates from files through certwatcher. A gateway balances bridge traffic in front of the bridge port.
- Rejected: TLS only at an ingress.
- Replaces: none

certwatcher is the package `sigs.k8s.io/controller-runtime/pkg/certwatcher`. It reloads a certificate and key pair when the files change.
It offers `GetCertificate` for servers. A client wraps it as `GetClientCertificate`.
Q-302 asks whether the gateway passes TLS through, because D-001 pins keys. D-213 answers Q-297.

## D-214 reads one YAML file with a section per component

- Date: 2026-12-15
- Stage: 4
- Decision: One YAML file configures every process, with one section per component. A value may name an environment variable as `${NAME}` or `${NAME:-default}`.
- Rejected: One file per component, and environment variables that override keys.
- Replaces: none

The design owner asked for environment support. The `${NAME}` form is the proposal of the runtime spec, after the expansion of Loki.
D-214 answers Q-298.

## D-215 serves liveness, readiness, and metrics on the operations port

- Date: 2026-12-15
- Stage: 4
- Decision: The operations port serves `/livez`, `/readyz`, and `/metrics`. A process is ready when every component it runs is ready.
- Rejected: none discussed
- Replaces: none

D-215 answers Q-299.

## D-216 names every module under konfidence.cloud

- Date: 2026-12-15
- Stage: 4
- Decision: A module path is `konfidence.cloud/` plus its folder. Every page of the documentation site carries the tag `<meta name="go-import" content="konfidence.cloud git https://github.com/konfidence-project/konfidence">`.
- Rejected: `git.konfidence.cloud` without go-import tags (D-175), and `replace` lines in every `go.mod`.
- Replaces: D-175

The repository `konfidence-docs` builds the site with VitePress and publishes it on GitHub Pages under `konfidence.cloud`.
Pages ignores the query `?go-get=1`, so `404.html` carries the tag too.
The go command reads go-import tags from a response with any status code, as `cmd/go/internal/vcs/vcs.go` of Go 1.27.5 shows.
The tag claims every path under `konfidence.cloud` for this repository. Go rejects two tags whose prefixes match the same path.
`go mod tidy` resolves a sibling module only once its commit exists on GitHub. D-216 answers Q-300.

## D-217 builds each end alone inside the full repository

- Date: 2026-12-15
- Stage: 4
- Decision: Each Taskfile namespace builds and tests its end from a full checkout, without building another end. No end builds from a tree that lacks the other ends.
- Rejected: An end that builds from a partial tree, which needs `GOWORK=off` and `replace` lines.
- Replaces: none

The bootstrap showed that `task bridge:build` fails without `controlplane/`, because `go.work` lists its modules.
D-217 answers Q-301.

## D-218 keeps one queue per component and no generic worker

- Date: 2026-12-15
- Stage: 4
- Decision: No generic worker exists. The builder alone bundles. Each component takes its asynchronous work from its own queue in the core. It subscribes to no other queue.
- Rejected: A worker that runs jobs of every kind. It would mix privileges, such as signing keys beside chart parsing (D-079).
- Replaces: none

D-218 narrows D-209: "worker" there means any component that takes jobs, never a process that runs every kind.
The queues stay in the core. Only the core touches the database (D-058), and every hand-off passes through it (D-117).
The term "worker" now means only the build worker of earlier entries, which D-191 named the builder.

## D-219 designs the promoter as a state machine with a spec of its own

- Date: 2026-12-15
- Stage: 7
- Decision: The promoter is a state machine over promotions. It gets a spec of its own, designed from the ground up like the runtime. Konfidence has no event bus.
- Rejected: An event bus between components, for now. Eventing is a concept of its own.
- Replaces: none

The design owner expects sync to serve the promoter better than events. Q-303 asks what drives it.

## D-220 drives the promoter through its queue and an explicit ack

- Date: 2026-12-15
- Stage: 7
- Decision: The core inserts a promoter job in the same transaction as every change to a promotion. A timer inserts a scheduled job. The promoter acks each job explicitly after the core stored its transition.
- Rejected: A loop that re-reads every open promotion, and unique jobs per promotion.
- Replaces: none

River v0.51.2 must count running jobs for uniqueness, and by default completed ones too, as `insert_opts.go` states.
A unique job per promotion would therefore drop a change that arrives during a running step.
Every change gets its own job instead. The core serializes the steps of one promotion with a row lock. A step must be safe to run twice.
A job without an ack returns to the queue. A discarded promoter job raises an alert.
The transition and the ack are two steps, never one transaction. A lost ack reruns the step, which finds the transition stored and acks.
D-220 answers Q-303.

## D-221 lets the core call request-path components on an internal port

- Date: 2026-12-15
- Stage: 4
- Decision: A component that answers synchronous requests serves its own internal port. Only the core calls it, and the port requires the client certificate of the core. The issuer is the first such component.
- Rejected: A stream from the component to every core replica, and login endpoints on the issuer itself.
- Replaces: none

Login needs a signed token while `kden` waits, so a queue does not fit.
Secret operations for workers follow the same pattern later. A worker asks the core, and the core calls the component (D-117).
The core stays the only front door (D-111). It checks tokens with public keys and calls the issuer only to sign or to check a login secret.
D-221 answers Q-304.

## D-222 wires each component with plain constructors

- Date: 2026-12-16
- Stage: 4
- Decision: The root package of a component wires its `internal/` packages through plain constructors. No container exists.
- Rejected: `uber-go/fx`, `google/wire`, and `samber/do`.
- Replaces: none

The function `New` of the root package is the only code that knows the runtime.
Every package below it takes interfaces that the consumer declares.
D-222 answers Q-305.

## D-223 gives each component a typed configuration with defaults

- Date: 2026-12-16
- Stage: 4
- Decision: A component registers a configuration struct with its defaults through `runtime.Define`. The runtime decodes and checks every section before it calls `New`.
- Rejected: A raw section that `New` decodes itself.
- Replaces: none

A struct MAY implement `Validate() error`, and the runtime calls it after the strict decode.
The registry carries every struct, so `konfidence config validate` and `config defaults` need no start.
D-223 answers Q-306.

## D-224 drops dependencies between components from the registry

- Date: 2026-12-16
- Stage: 4
- Decision: A component declares no dependencies. The runtime builds every server first, then starts the core, then the other components.
- Rejected: `DependsOn` with a cycle check, after the module manager of Loki (D-182).
- Replaces: D-182, in part

D-182 still holds for the registry and the lifecycle. Its dependencies end here.

Across processes a dependency means nothing, and inside one process it always meant "core first".
D-224 answers Q-308.

## D-225 hands each component a client with the interceptors of the runtime

- Date: 2026-12-16
- Stage: 4
- Decision: The runtime hands a component a `*connect.Client` that carries the interceptors of the runtime. Code below `New` depends only on the generated client interfaces.
- Rejected: A bare `connect.Transport`, which lets a component skip the interceptors.
- Replaces: none

protoc-gen-connect-go v2.1.0 generates `<Service>Client` as an interface, and `New<Service>Client` takes a `*connect.Client`.
Tests replace the core through `runtimetest` or pass a fake of the generated interface.
D-225 answers Q-309.

## D-226 gives the core, request-path components, and workers an environment type each

- Date: 2026-12-16
- Stage: 4
- Decision: `runtime.Define`, `DefineRequestPath`, and `DefineCore` hand out `Env`, `RequestPathEnv`, and `CoreEnv`. Only `CoreEnv` can dial another component.
- Rejected: One environment type with fields that only some components fill.
- Replaces: none

The compiler then enforces D-117 and D-221: a worker cannot reach the issuer.
D-226 answers Q-310.

## D-227 runs a request-path component alone or in every core replica

- Date: 2026-12-16
- Stage: 4
- Decision: A request-path component runs in a process of its own, or beside the core in every core replica. The runtime rejects other placements.
- Rejected: A request-path component beside one core replica that other replicas dial.
- Replaces: none

A placement beside one replica gives one replica a local call and the others a network call.
D-227 answers Q-311.

## D-228 ships the runtime as one package plus a test harness

- Date: 2026-12-16
- Stage: 4
- Decision: The runtime is the package `internal/runtime`. The package `internal/runtime/runtimetest` runs a component against a fake core in the same process. Each has a SPEC.md.
- Rejected: Subpackages for configuration, TLS, and transports.
- Replaces: none

D-228 answers Q-312.

## D-229 hands each component a logger and an OpenTelemetry meter

- Date: 2026-12-16
- Stage: 4
- Decision: The environment carries a `*slog.Logger` and an OpenTelemetry `metric.Meter`, both scoped to the component. The runtime owns the meter provider.
- Rejected: A Prometheus registerer, and metrics only after the telemetry spec.
- Replaces: none

The design owner expects OpenTelemetry to replace the Prometheus client.
Q-317 asks how the metrics leave the process.
D-229 answers Q-313.

## D-230 parses the configuration with go.yaml.in/yaml/v4

- Date: 2026-12-16
- Stage: 4
- Decision: The runtime parses the configuration with `go.yaml.in/yaml/v4`.
- Rejected: `go.yaml.in/yaml/v3`, `sigs.k8s.io/yaml`, and `goccy/go-yaml`.
- Replaces: none

v4.0.0 appeared on 2026-11-04. Its `Node.Load` takes `WithKnownFields`, so one section decodes strictly after the expansion.
`Node.Decode` of v3 has no strict mode.
D-230 answers Q-314.

## D-231 expands and checks only the sections a process runs

- Date: 2026-12-16
- Stage: 4
- Decision: A process expands and checks the runtime sections and the sections of its own components. `konfidence config validate` checks every section.
- Rejected: A check of every section at each start.
- Replaces: none

A builder pod never needs `KONFIDENCE_DATABASE_URL`, so a check of the core section would stop it.
`config validate` reaches the checks of every component through the registry (D-223).
D-231 answers Q-315.

## D-232 lets each section say how its component listens and how callers reach it

- Date: 2026-12-16
- Stage: 4
- Decision: The section of a component holds its `address`, its `listen` block, and its own settings. The key `identity` names the certificate of the pod.
- Rejected: A top-level `servers` section, and an `upstream` section for the address of the core.
- Replaces: none

The runtime owns `address` and `listen`, and strips both before it decodes a section.
A worker has neither, because no one calls a worker.
The certificate under `identity` serves the internal port and goes with every call to the core or from it.
The public and the bridge port keep their own certificates, because outside clients trust another CA.
D-232 answers Q-316 and Q-307.

## D-233 exports metrics through the OpenTelemetry SDK, by pull and by push

- Date: 2026-12-16
- Stage: 4
- Decision: The OpenTelemetry SDK exports metrics in two ways. `/metrics` on the operations port always serves the Prometheus format, and OTLP pushes when the configuration names an endpoint.
- Rejected: The Prometheus client library, and one export path only.
- Replaces: none

The Prometheus exporter of OpenTelemetry is v0.64.0 in the module cache, so it has no stable API yet.
D-215 keeps its `/metrics` endpoint.
D-233 answers Q-317.

## D-234 groups the schema commands under the noun schema

- Date: 2026-12-16
- Stage: 4
- Decision: `konfidence schema migrate` changes the database schema, and `konfidence schema status` shows the migrations.
- Rejected: `migrate up` and `migrate status`, which use the verb `migrate` as a noun.
- Replaces: none

D-195 still holds: the schema changes in a job of its own, never on start.
D-234 answers Q-318.

## D-235 names the YAML file of a process the configuration file

- Date: 2026-12-16
- Stage: 4
- Decision: Projects, applications, rings, landscape groups, landscapes, grants, roles, and values are the project configuration. The YAML file of a process is the configuration file.
- Rejected: One word for both.
- Replaces: none

D-193 and D-202 speak of configuration. They mean the project configuration.
D-235 answers Q-319.

## D-236 makes every list, get, diff, and status verb a data verb

- Date: 2026-12-16
- Stage: 4
- Decision: A verb named `list`, `get`, `diff`, or `status` is a data verb in every binary. Each data verb takes `--output`.
- Rejected: Data verbs in `kden` only.
- Replaces: none

The name decides, so the lint analyzer needs no list of commands.
D-236 answers Q-320.

## D-237 lets a local process run without an identity on loopback only

- Date: 2026-12-16
- Stage: 4
- Decision: `identity: disabled` runs every internal hop without TLS. The internal port then binds to a loopback address, or the process refuses to start.
- Rejected: A development flag, and a self-signed certificate that `task dev` creates.
- Replaces: none

The process logs a warning for each disabled certificate, as for `tls: disabled`.
D-237 answers Q-321.
D-278 replaces D-237.

## D-238 lets a component own several queues

- Date: 2026-12-16
- Stage: 4
- Decision: A component MAY own several queues, such as one for expiry and one for processing. Each queue belongs to exactly one component.
- Rejected: Exactly one queue per component.
- Replaces: D-218, in part

D-218 still holds: no generic worker exists, and no component takes work from the queue of another.
A queue is the unit of concurrency, so a slow sweep never blocks the main work of a component.

## D-239 keeps the job hand-off in one spec under internal/jobs

- Date: 2026-12-16
- Stage: 4
- Decision: `internal/jobs/SPEC.md` covers the stream, the broker in the core, the client library, and the catalog of job kinds.
- Rejected: One spec for each side.
- Replaces: none

D-239 answers Q-322.

## D-240 ends every job with ack, fail, give up, or release

- Date: 2026-12-16
- Stage: 4
- Decision: A component acks a job after the core stored its result. It fails a job to retry it, gives up to discard it, and releases it on drain.
- Rejected: A job that ends when the handler returns, before the result is stored.
- Replaces: none

A release adds no attempt. River v0.51.2 documents `JobSnooze(0)` for this case.
D-240 answers Q-325.

## D-241 passes only IDs in job arguments

- Date: 2026-12-16
- Stage: 4
- Decision: Job arguments carry only IDs, as Protobuf binary. A component reads the data it needs through the API of the core.
- Rejected: Arguments that copy the data a job works on.
- Replaces: none

D-241 answers Q-326.

## D-242 sets a timeout, an attempt limit, and a backoff per job kind

- Date: 2026-12-16
- Stage: 4
- Decision: Each job kind declares its timeout and its attempt limit. Builds default to 15 min, and promoter and notifier steps to 30 s. Every kind defaults to 10 attempts with the backoff of River.
- Rejected: One timeout for every kind.
- Replaces: none

The design owner accepted these numbers for now. A load test may change them.
D-242 answers Q-327.

## D-243 treats discarded jobs as a dead-letter queue from day one

- Date: 2026-12-16
- Stage: 4
- Decision: The core keeps discarded jobs as a dead-letter queue, and its public API lists, shows, and retries them. The UI shows them on a page for background jobs.
- Rejected: Only a metric and an alert.
- Replaces: none

Each discarded job also raises a metric and an alert.
D-243 answers Q-328.

## D-244 shows queued and running jobs in the UI only

- Date: 2026-12-16
- Stage: 4
- Decision: The UI shows queued and running jobs per application. `kden` shows no jobs.
- Rejected: Job commands in `kden`, which would clutter it.
- Replaces: none

D-244 answers Q-329.

## D-245 lets no job kind merge changes

- Date: 2026-12-16
- Stage: 4
- Decision: No job kind merges the changes that arrive together. Each job reads the latest state, so a duplicate job does no harm.
- Rejected: One merged job per landscape, as D-041 proposed for intents.
- Replaces: none

D-245 answers Q-330.

## D-246 gives every job a priority from four named constants

- Date: 2026-12-16
- Stage: 4
- Decision: Every job has a priority from four named constants. Each kind declares a default, and the code that enqueues a job MAY override it.
- Rejected: First in, first out without priorities.
- Replaces: none

River v0.51.2 accepts the priorities 1 to 4 and always fetches a higher priority first.
Low priorities can starve under constant load, as `insert_opts.go` warns.
D-246 answers Q-331.

## D-247 keeps jobs in a lease table of the core instead of River

- Date: 2026-12-16
- Stage: 4
- Decision: The core keeps jobs in its own table. A worker leases a job only when it has a free slot. The core owns retries, backoff, schedules, and lease expiry.
- Rejected: River with one client per stream. River runs a job inside the replica that fetched it, so a core deploy restarts every running build.
- Replaces: D-209, in part

The rest of D-209 holds. The core holds the queue, and a worker stores each result through the API of the core.
The backoff keeps the formula of River v0.51.2: attempt⁴ seconds with 10 % jitter, as `internal/retrypolicy/default.go` states.
D-242 therefore keeps its meaning without River.
Hatchet, Temporal, and pgmq fit the model, but each adds a service or an extension beside the core.
D-247 answers Q-323.

## D-248 accepts the outcome of a job through any core replica

- Date: 2026-12-16
- Stage: 4
- Decision: A worker reports the outcome of a job with its lease token, through any core replica.
- Rejected: An outcome only through the replica that handed out the job.
- Replaces: none

A core deploy therefore never restarts a running job.
D-248 answers Q-324.

## D-249 hands out jobs through a long-poll claim, not a stream

- Date: 2026-12-16
- Stage: 4
- Decision: A worker claims jobs with a unary long-poll call. A heartbeat call extends its leases, and a third call reports each outcome.
- Rejected: A bidirectional stream that binds a worker to one core replica.
- Replaces: D-209, in part

Each call balances on its own, so a gateway spreads workers over the replicas.
The protocol follows the activity tasks of Temporal and AWS SWF.
D-249 answers Q-335.

## D-250 lets internal/ hold any code that a second module uses

- Date: 2026-12-16
- Stage: 4
- Decision: `internal/` holds code that more than one module uses, even when only one end uses it.
- Rejected: A ban on code of one end in `internal/`. The runtime and the jobs serve only the control plane, yet every component imports them.
- Replaces: none

Layout spec 0.7.0 held the ban in section 8. Version 0.8.0 drops it.
D-250 answers Q-332.

## D-251 names the four job priorities

- Date: 2026-12-16
- Stage: 4
- Decision: The priorities are Interactive (1), Rollout (2), Normal (3), and Background (4). Priority 1 runs first.
- Rejected: Bare numbers.
- Replaces: none

Interactive means a person waits. Rollout means a promotion in flight waits. Background covers expiry, sweeps, and cleanup.
D-251 answers Q-333.

## D-252 scopes every job and checks the right that starts its work

- Date: 2026-12-16
- Stage: 4
- Decision: Each job carries its organisation, project, and application, or none for work of the whole installation. A user sees and retries a job only with the right that starts its work, on that scope.
- Rejected: Jobs visible to every user of an organisation.
- Replaces: none

The UI shows jobs per application this way (D-244).
The rights model of D-104 names the rights. A retry needs the same right as the first start, such as starting a build.
D-252 answers Q-334.

## D-253 fixes the defaults of leases, claims, and retention

- Date: 2026-12-16
- Stage: 4
- Decision: A lease lasts 30 s, and a heartbeat comes each third of it. A claim waits 20 s, and a replica rechecks each second.
- Rejected: none
- Replaces: none

The sweep runs every 5 s. Completed jobs stay 24 h, and dead jobs stay 14 d.
A worker gets 20 s of its drain for running handlers, and an error message holds at most 2 KiB.
D-253 answers Q-336.

## D-254 lets every core replica enqueue periodic jobs without a leader

- Date: 2026-12-16
- Stage: 4
- Decision: The catalog declares periodic schedules. Every core replica tries to enqueue each schedule. A unique index on the kind and the start of the period admits one job per period.
- Rejected: A leader among the core replicas. Rejected too: a scheduler in the owning component, which may run zero or many replicas.
- Replaces: none

The clock of the database sets the start of a period. The clocks of the replicas do not matter.
A schedule skips a period while its last job still waits or runs. A stopped worker never piles up jobs.
D-254 answers Q-337.

## D-255 writes only tests whose failure someone would notice

- Date: 2026-12-16
- Stage: 4
- Decision: A spec lists only test cases whose failure a user, an operator, or a calling system would notice. Nobody implements any other case.
- Rejected: Test tables that cover every rule of a spec.
- Replaces: none

TC-39 of the toolchain spec holds the rule. Jobs spec 0.2.1 and runtimetest 0.1.0 dropped six cases under it.

## D-256 reports CI through one gate check

- Date: 2026-12-16
- Stage: 4
- Decision: CI ends with the job `CI Gate`, which calls the gate workflow of the organisation. The ruleset requires only its check.
- Rejected: A required check per job, which breaks each time the matrix changes.
- Replaces: none

The ruleset `pr-status-checks` of the default branch already requires `CI Gate / CI Gate` and merges through a merge queue.
CI therefore runs on `merge_group` too. TC-15 to TC-18 of the toolchain spec hold the rules.

## D-257 checks licenses outside the gate

- Date: 2026-12-16
- Stage: 4
- Decision: A workflow of its own runs `reuse lint`. CI Gate does not need it, and no task runs it.
- Rejected: `task reuse` inside `task lint` and CI Gate.
- Replaces: none

A missing license header does not block a merge.

## D-258 ties every call of a subscriber to its lease

- Date: 2026-12-16
- Stage: 4
- Decision: A call that a handler makes carries the lease of its job. The core checks the token and keeps the call inside the scope of the job.
- Rejected: Bare IDs, which let a subscriber read any organisation.
- Replaces: none

A result store checks the token in its own transaction, so a stale subscriber never overwrites a newer result.
The design owner accepted finding 2 of the spec review on 2026-12-16.

## D-259 accepts components with keys beside other components

- Date: 2026-12-16
- Stage: 4
- Decision: `konfidence run` accepts any list of components, such as `run core issuer keyring`. The operator owns that choice.
- Rejected: A placement rule that keeps the signer, the issuer, and the keyring apart.
- Replaces: none

D-079 and D-127 then do not hold for that process, as for `all` (D-177).

## D-260 sends lease times as durations

- Date: 2026-12-16
- Stage: 4
- Decision: The job calls carry the lease time and the time left until the deadline as durations. A subscriber counts them on its monotonic clock from receipt.
- Rejected: Absolute timestamps, which skewed clocks shift.
- Replaces: none

## D-261 checks breaking changes only for stable packages

- Date: 2026-12-16
- Stage: 4
- Decision: `buf breaking` ignores unstable packages, such as `v1alpha1`. New protos start unstable. A push compares with the commit before it.
- Rejected: A check against the tip of `v2` for every package.
- Replaces: none

buf 1.76.0 skipped a changed field type in `v1alpha1` and failed the same change in `v1`, tested on 2026-12-16.

## D-262 drains the subscribers before the core

- Date: 2026-12-16
- Stage: 4
- Decision: A drain cancels every component except the core at once, waits for them, then cancels the core. The runtime hands each service the drain deadline.
- Rejected: A drain grace in the core section, which a split subscriber never reads.
- Replaces: none

Handlers run until 5 s before the deadline, then the library releases their jobs.
The design owner accepts a drain beyond 30 s, but the default stays at 30 s (D-211).

## D-263 needs PostgreSQL 18 or later

- Date: 2026-12-16
- Stage: 4
- Decision: Konfidence supports PostgreSQL 18 and later.
- Rejected: Older versions, which lack `uuidv7()`.
- Replaces: none

## D-264 notifies only for interactive jobs

- Date: 2026-12-16
- Stage: 4
- Decision: `Enqueue` calls `pg_notify` only for a job of priority Interactive. Every other job waits for the claim recheck of 1 s.
- Rejected: A notification in every enqueuing transaction.
- Replaces: none

PostgreSQL 18 serializes every committing transaction that notified. `async.c` takes an exclusive lock on "database 0" until after commit, at lines 905 to 922.

## D-265 balances calls to the core in the client and backs off claims

- Date: 2026-12-16
- Stage: 4
- Decision: A client of the core resolves `core.address` to every replica and spreads calls round-robin. A failed or early empty claim backs off with jitter.
- Rejected: Balancing in a Kubernetes service. It balances connections, and HTTP/2 carries every call on one connection.
- Replaces: D-249, in part

D-249 said that each call balances on its own. That holds only with this client.

## D-266 names the addresses of request-path components in the core section

- Date: 2026-12-16
- Stage: 4
- Decision: The core section holds `upstreams.<component>.address` for every request-path component outside its process.
- Rejected: `address` in the section of each request-path component, which the core may not expand (D-231).
- Replaces: D-232, in part

Only the core dials a request-path component (D-117), so the address belongs to the core.

## D-267 shows only public messages of failed jobs

- Date: 2026-12-16
- Stage: 4
- Decision: Only a message that a handler marks public reaches the job API. Every other error shows a fixed text, and the subscriber logs the full error.
- Rejected: Raw handler errors in the API.
- Replaces: none

A public message never holds a secret.

## D-268 locks every tool and its dependencies

- Date: 2026-12-16
- Stage: 4
- Decision: The repository commits `mise.lock`, and CI installs in locked mode. The pnpm workspace installs `protoc-gen-es`, so its lockfile pins every dependency.
- Rejected: `protoc-gen-es` through mise, whose npm backend resolves dependencies afresh.
- Replaces: none

## D-269 allows one schedule per job kind

- Date: 2026-12-16
- Stage: 4
- Decision: Each kind has at most one schedule. A schedule skips a period only while its own last job waits or runs.
- Rejected: Several schedules per kind, which collide on the unique index.
- Replaces: none

## D-270 shares each priority fairly between organisations

- Date: 2026-12-16
- Stage: 4
- Decision: Within one priority, the broker hands out jobs round-robin across organisations. Jobs of the whole installation count as one organisation.
- Rejected: One global line per priority, which lets one tenant starve the rest.
- Replaces: none

## D-271 survives a database outage without failing running jobs

- Date: 2026-12-16
- Stage: 4
- Decision: A replica fails expired leases only after a full lease time with database access. A heartbeat extends a lease that expired but was never failed.
- Rejected: A sweep that fails every lease right after maintenance.
- Replaces: none

## D-272 keeps the right that a job was enqueued with

- Date: 2026-12-16
- Stage: 4
- Decision: A job keeps its stored right for its whole life, also after the right of its kind changes.
- Rejected: A check against the current right of the kind.
- Replaces: none

## D-273 binds a public or bridge port without TLS to loopback

- Date: 2026-12-16
- Stage: 4
- Decision: With `tls: disabled`, the public and the bridge port bind only to a loopback address.
- Rejected: Plain ports on any address.
- Replaces: none

Q-302 decides whether a gateway may end TLS in front of the bridge port.
D-280 replaces D-273.

## D-274 runs one conformance suite against the broker and the fake

- Date: 2026-12-16
- Stage: 4
- Decision: One suite runs the outcome table of the jobs spec against the broker and against the fake job queue.
- Rejected: Extra tests for the fake alone.
- Replaces: none

## D-275 asks only for the failing example of each lint finding

- Date: 2026-12-16
- Stage: 4
- Decision: Each finding of an analyzer has one testdata case that triggers it. The repository itself shows the passing case.
- Rejected: A passing testdata case per finding.
- Replaces: none

## D-276 issues component certificates through cert-manager by default

- Date: 2026-12-16
- Stage: 4
- Decision: The Helm chart creates a self-signed root, a CA issuer, and one certificate per component through cert-manager. The value `certManager.enabled: false` turns this off, and the chart then sets `identity: disabled`.
- Rejected: A CA inside the core, and certificates that the operator brings.
- Replaces: none

Each certificate names its component in the URI SAN `spiffe://konfidence/component/<name>`.
The CA of the chart bounds the trust, so the fixed trust domain needs no setting.
Without cert-manager, the internal hops run without TLS, as D-278 states.
D-276 answers the first half of Q-338.
D-281 replaces its rejection of certificates that the operator brings.

## D-277 lets the core authorize internal calls through a compiled table

- Date: 2026-12-16
- Stage: 4
- Decision: The core maps each component name to the internal procedures it may call. The catalog adds the queues each component owns. Only code review changes the table.
- Rejected: A table in the database, and a table in the configuration file.
- Replaces: none

The core reads the name of the caller from the URI SAN of the peer certificate.
In-process calls carry the name in the context, and only the runtime sets it.
A request-path component accepts only the name `core`.
D-277 answers the second half of Q-338.

## D-278 lets split mode run without identities

- Date: 2026-12-16
- Stage: 4
- Decision: `identity: disabled` runs every internal hop without TLS, on any address. Each client then names its component in the header `Konfidence-Component`, and the core authorizes by that header.
- Rejected: A loopback-only internal port without identities, and turning the access table off without identities.
- Replaces: D-237

Smaller installations run split mode without certificates.
A peer on the network can then claim any component, so the access table guards only against mistakes.
The core ignores the header whenever identities are on.

## D-279 offers a network policy for the internal port as an option

- Date: 2026-12-16
- Stage: 4
- Decision: The chart value `networkPolicy.enabled` adds a NetworkPolicy that admits only Konfidence pods to the internal port. It defaults to off.
- Rejected: A network policy that the chart always adds without identities.
- Replaces: none

The policy narrows who can pose as a component under D-278.
It holds only on clusters whose network plugin enforces NetworkPolicy.
D-279 answers Q-339.

## D-280 lets a public or bridge port without TLS listen on any address

- Date: 2026-12-16
- Stage: 4
- Decision: With `tls: disabled`, the public and the bridge port listen on the configured address.
- Rejected: A loopback-only port without TLS.
- Replaces: D-273

A gateway in front of the port then ends TLS.
A bridge port without TLS loses the key pinning of D-001 between the gateway and the core.
D-280 answers Q-340.

## D-281 accepts identity certificates that the operator brings

- Date: 2026-12-16
- Stage: 4
- Decision: The chart takes either a cert-manager issuer of the operator or one existing secret per component. Each certificate carries the URI SAN of D-276.
- Rejected: cert-manager with the chart's own CA as the only source.
- Replaces: D-276, for certificates that the operator brings

The value `certManager.issuerRef` names an issuer of the operator, such as a Vault issuer.
The values `identity.secrets.<component>` name secrets with `tls.crt`, `tls.key`, and `ca.crt`.
The runtime reads the files and never asks who issued them.
Every holder of a certificate with the URI SAN from that CA counts as the component.
A CA that the operator shares with other systems must therefore restrict that SAN.
D-281 answers Q-341.

## D-282 ends bridge TLS at the gateway

- Date: 2026-12-16
- Stage: 4
- Decision: The gateway of the bridge port ends the TLS of every bridge. It balances each request across the core replicas.
- Rejected: TLS passthrough. It balances only whole connections, and one bridge connection lives for hours.
- Replaces: none

The mutual TLS of D-071 then ends at the gateway.
D-001 holds above TLS: the bridge checks the signed intent and checkpoint against its pinned keys.
Q-342 asks how the core proves a bridge without its client certificate.
D-282 answers Q-302.

## D-283 lets the promoter read the gate signals

- Date: 2026-12-16
- Stage: 4
- Decision: The promoter reads the Prometheus signals that gates use.
- Rejected: A component of its own for gate signals, the `observer` of D-191.
- Replaces: none

D-283 answers Q-264.

## D-284 writes the bridge spec next, then the protocol spec

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge gets the next SPEC.md. The spec of the protocol between the core and the bridge follows.
- Rejected: The Helm chart spec first.
- Replaces: none

D-284 answers Q-286.

## D-285 splits the packages of a module by capability

- Date: 2026-12-16
- Stage: 4
- Decision: Each package under `internal/` of a module holds one capability, such as `release` or `landscape`. It holds the handler, the logic, and the queries of that capability.
- Rejected: Packages by layer, such as `handler`, `service`, or `store`.
- Replaces: none

D-285 answers Q-353.

## D-286 keeps packages flat where possible

- Date: 2026-12-16
- Stage: 4
- Decision: Packages sit one level below `internal/` where possible. A package MAY nest deeper when one level does not fit.
- Rejected: A hard limit of one level.
- Replaces: none

Q-364 asks whether a large capability splits into flat capabilities or nests.
D-286 answers Q-354.

## D-287 gives each table of the core one owning package

- Date: 2026-12-16
- Stage: 4
- Decision: Exactly one package of the core writes each table. Other packages join its tables through what the owner exports. The core keeps one migration folder and one sqlc setup.
- Rejected: A migration folder or an sqlc setup per package.
- Replaces: none

A test checks the ownership, as `tableowner` does in the Juratherm ERP.
The transaction spec of Q-365 decides the form of the exports.
D-287 answers Q-355.

## D-288 migrates the schema in a Helm hook

- Date: 2026-12-16
- Stage: 4
- Decision: The command `konfidence migrate` applies the migrations. The Helm chart runs it as a pre-install and pre-upgrade hook.
- Rejected: Migrations on the start of every core replica.
- Replaces: none

A core replica never starts against a schema that a migration left half done.
D-288 answers Q-357.

## D-289 lets exported write functions join the transaction of the caller

- Date: 2026-12-16
- Stage: 4
- Decision: A package exports its write functions, and each runs inside a transaction that the caller holds.
- Rejected: Write functions that open their own transaction.
- Replaces: none

The transaction spec of Q-365 decides how a caller hands the transaction over.
D-289 answers Q-358.

## D-290 keeps each handler in its capability package

- Date: 2026-12-16
- Stage: 4
- Decision: The package of a capability implements the Connect handler of its service, such as `release.Handler`.
- Rejected: One `api` package that calls into the capability packages.
- Replaces: none

D-290 answers Q-359.

## D-291 keeps queries in the owning package with one central sqlc.yaml

- Date: 2026-12-16
- Stage: 4
- Decision: Each package keeps its queries and the generated code beside them. One `sqlc.yaml` in `controlplane/core` lists every package.
- Rejected: One package that holds every query.
- Replaces: none

D-291 answers Q-360.

## D-292 picks the Go types of a component by its role

- Date: 2026-12-16
- Stage: 4
- Decision: Workers and request-path components use the Protobuf messages as their types. The core keeps its own types and converts them in its handlers.
- Rejected: Protobuf messages as the types of the core, and own types everywhere.
- Replaces: none

The schema of the database and the API then change apart in the core.
D-292 answers Q-361.

## D-293 applies the package rules to the bridge and the adapters

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge and each adapter follow D-285 to D-290 where they apply.
- Rejected: A layout of their own.
- Replaces: none

D-293 answers Q-362.

## D-294 checks the package rules by lint and by one test

- Date: 2026-12-16
- Stage: 4
- Decision: Lint rejects packages named after a layer, and pgx outside `controlplane/core`. A test checks the owner of each table.
- Rejected: Review alone.
- Replaces: none

D-286 allows nesting, so no rule checks the depth of a package.
D-294 answers Q-363.

## D-295 puts the transaction code into its own package of the core

- Date: 2026-12-16
- Stage: 4
- Decision: The package `controlplane/core/internal/db` holds the pool, the transactions, and their spec.
- Rejected: Transaction code inside each capability package.
- Replaces: none

The package serves every capability, so it is the one exception to D-285.
D-295 answers Q-374.

## D-296 passes a transaction as a typed parameter

- Date: 2026-12-16
- Stage: 4
- Decision: A write function takes a `db.Tx`, which only an open transaction satisfies. A read function takes a `db.Reader`, which the pool and a transaction both satisfy.
- Rejected: A transaction in the context.
- Replaces: none

The compiler then refuses a write outside a transaction.
D-296 answers Q-365.

## D-297 lets only the outermost caller open a transaction

- Date: 2026-12-16
- Stage: 4
- Decision: Only a Connect handler, a call of the broker, or a schedule opens a transaction. An exported function never opens one.
- Rejected: Transactions that any exported function opens.
- Replaces: none

D-297 answers Q-366.

## D-298 runs transactions in Read Committed and retries serializable ones

- Date: 2026-12-16
- Stage: 4
- Decision: A transaction runs in Read Committed by default. A caller MAY ask for Serializable. The opener then retries a serialization failure or a deadlock up to three times.
- Rejected: Serializable for every transaction.
- Replaces: none

A retried function runs again from the start, so it causes no effect outside the database.
D-298 answers Q-368.

## D-299 runs reads on the pool

- Date: 2026-12-16
- Stage: 4
- Decision: A read runs on the pool without a transaction. Several reads that must agree run in one read-only Repeatable Read transaction.
- Rejected: A transaction for every read.
- Replaces: none

D-299 answers Q-369.

## D-300 forbids calls to other components inside a transaction

- Date: 2026-12-16
- Stage: 4
- Decision: Code inside a transaction never calls another component. The opener marks the context, and the client of the runtime refuses a call with that mark.
- Rejected: A rule that only review checks.
- Replaces: none

Work that calls out goes into a job in the same transaction (D-041).
D-300 answers Q-370.

## D-301 limits statements and transactions in time

- Date: 2026-12-16
- Stage: 4
- Decision: Every connection of the core sets `statement_timeout` to 5 s, `idle_in_transaction_session_timeout` to 10 s, and `transaction_timeout` to 30 s.
- Rejected: No limits on the server side.
- Replaces: none

D-301 answers Q-371.

## D-302 gives every table four base columns

- Date: 2026-12-16
- Stage: 4
- Decision: Every table has `id uuid` from `uuidv7()`, `created_at`, and `updated_at`. A table whose rows change also has `version bigint` for optimistic locking.
- Rejected: Soft delete and `created_by` as base columns.
- Replaces: none

D-302 answers Q-372.

## D-303 isolates database tests by a cloned database per suite

- Date: 2026-12-16
- Stage: 4
- Decision: Each test suite gets its own database, cloned from a template that holds every migration.
- Rejected: A transaction per test that rolls back.
- Replaces: none

Code that opens its own transactions and concurrent claims of the broker then run as in production.
D-303 answers Q-373.

## D-304 applies migrations with goose

- Date: 2026-12-16
- Stage: 4
- Decision: goose applies the SQL migrations of the core, embedded in the binary.
- Rejected: tern and Atlas.
- Replaces: none

D-304 answers Q-356.

## D-305 splits a large capability into flat siblings

- Date: 2026-12-16
- Stage: 4
- Decision: A capability that grows large splits into sibling capabilities. It nests only parts that must stay private to it, under `<capability>/internal/`.
- Rejected: Nesting for size alone.
- Replaces: none

D-305 answers Q-364.

## D-306 gives each capability of the core its own PostgreSQL schema

- Date: 2026-12-16
- Stage: 4
- Decision: Each capability package of the core owns the schema of its name, such as `release`. `public` holds no table of the core. Every query and migration qualifies each table with its schema.
- Rejected: One shared schema with ownership recorded beside it.
- Replaces: none

A private part under `<capability>/internal/` uses the schema of its capability (D-305).
A capability name MUST work as an unquoted schema name, so `user` and `group` are not allowed.
D-306 and D-307 answer Q-367.

## D-307 lets the owner export columns through GRANT statements

- Date: 2026-12-16
- Stage: 4
- Decision: An owner lists the columns that others may read in `<capability>/exports.sql`. The file holds only `GRANT SELECT (<columns>) ON <schema>.<table> TO core_reader`. A reader joins those columns directly in its SQL.
- Rejected: SQL views, SQL functions, a Go variable of exports, and batch reads joined in Go.
- Replaces: none

Only the ownership test applies `exports.sql`, so production needs no roles.
Every `exports.sql` has a line in CODEOWNERS.
Readers see table names, but only those the owner chose.
D-307 answers Q-375.

## D-308 checks exports through PostgreSQL privileges in a test

- Date: 2026-12-16
- Stage: 4
- Decision: The ownership test gives each schema a role and applies every `exports.sql`. It runs each generated query as that role with an empty `search_path`, through `EXPLAIN (GENERIC_PLAN)`.
- Rejected: A check that walks the parse tree of each query, and roles in production.
- Replaces: none

Two reviews on PostgreSQL 18 found that a parse-tree walk misses shadowed aliases, `(r).col`, `USING`, and whole-row references.
The privilege check refused each of them.
It runs on the SQL that sqlc generates, so `sqlc.embed` shows every column it reads.
D-308 is the test of D-294.

## D-309 allows foreign keys across owners only to an id without cascades

- Date: 2026-12-16
- Stage: 4
- Decision: A foreign key into another schema MUST reference `id`, with `ON DELETE` and `ON UPDATE` set to `RESTRICT` or `NO ACTION`. The outermost caller deletes the rows of the reader before the row of the owner.
- Rejected: Cascades, which let an owner delete the rows of another package.
- Replaces: none

D-309 answers Q-376.

## D-310 allows CTEs, subqueries, and LATERAL over foreign tables

- Date: 2026-12-16
- Stage: 4
- Decision: A reader MAY read exported columns in CTEs, subqueries, and LATERAL joins.
- Rejected: Joins only at the top level of a query.
- Replaces: none

The privilege check of D-308 covers every form of a query.
D-310 answers Q-377.

## D-311 locks a foreign row only through its owner

- Date: 2026-12-16
- Stage: 4
- Decision: A package locks a row of another owner only through a lock function that the owner exports. Otherwise it runs its transaction as Serializable (D-298).
- Rejected: `FOR SHARE` or `FOR UPDATE` on foreign tables in the reader's SQL.
- Replaces: none

A slot could otherwise be assigned to a release that a concurrent transaction cancels.
D-311 answers Q-378.

## D-312 rejects SQL in tests that sqlc did not generate

- Date: 2026-12-16
- Stage: 4
- Decision: The test pool of the core installs a pgx `QueryTracer`. It fails a test on any statement that no generated query and no statement of `db` produced.
- Rejected: Trust that all SQL comes from `queries.sql`.
- Replaces: none

The tracer sees only statements that tests run.
D-312 answers Q-379.

## D-313 lets an owner export a read table

- Date: 2026-12-16
- Stage: 4
- Decision: An owner MAY export a read table instead of its own tables. It writes the read table in the same transaction.
- Rejected: Exports only of the tables that the owner works on.
- Replaces: none

Readers then join the read table, and the owner changes its other tables freely.
D-313 answers Q-380.

## D-314 copies foreign enum types into each reader

- Date: 2026-12-16
- Stage: 4
- Decision: sqlc generates a foreign enum type into each package that reads it.
- Rejected: sqlc overrides to the Go type of the owner, which add an import from reader to owner.
- Replaces: none

D-314 answers Q-381.

## D-315 names each migration after the schema it changes

- Date: 2026-12-16
- Stage: 4
- Decision: A migration file is named `NNNNN_<schema>_<what>.sql` and changes only that schema. An index belongs to the owner of its table.
- Rejected: Migrations that change several schemas.
- Replaces: none

A reader that needs an index asks the owner for it.
The comment on the index names the query it serves.

## D-316 treats a change to an exported column as a breaking change

- Date: 2026-12-16
- Stage: 4
- Decision: A change to the name, type, nullability, or meaning of an exported column breaks its readers. The change of the owner updates them in the same pull request. `task generate` runs sqlc, and CI fails on a diff in generated code.
- Rejected: Readers that adapt later.
- Replaces: none

A rename fails sqlc in every reader.
`DROP NOT NULL` passes sqlc and changes the type of a reader field to `pgtype.Text`, so only the diff shows it.

## D-317 sizes the pool by the pgxpool default

- Date: 2026-12-16
- Stage: 4
- Decision: Each core replica keeps the pgxpool defaults: at most the greater of 4 and the CPU count. `core.database.maxConns` overrides the maximum.
- Rejected: A fixed size of our own.
- Replaces: none

The operator keeps replicas times `maxConns` below `max_connections` of PostgreSQL.
The design owner asked for common values on 2026-12-16.

## D-318 waits with full jitter between retries

- Date: 2026-12-16
- Stage: 4
- Decision: Before retry n of a Serializable transaction, `InTx` waits a random time between 0 and 10 ms times 2^n.
- Rejected: Retries without a wait, and a fixed wait.
- Replaces: none

## D-319 sets updated_at and version in each update query

- Date: 2026-12-16
- Stage: 4
- Decision: Each update sets `updated_at = now()` and `version = version + 1`, and filters on the version the caller read.
- Rejected: Triggers, which hide the change from the query.
- Replaces: none

## D-320 answers aborted to a change on a stale version

- Date: 2026-12-16
- Stage: 4
- Decision: An update that matches no row because of its version returns `db.ErrStale`. The handler answers `aborted`.
- Rejected: `failed_precondition`, which AIP-154 replaced with `ABORTED` in 2021.
- Replaces: none

The jobs spec answers `aborted` to a stale lease as well.

## D-321 serializes concurrent migrations with an advisory lock

- Date: 2026-12-16
- Stage: 4
- Decision: `Migrate` holds the PostgreSQL session locker of goose while it runs. A second run waits, then finds nothing to apply.
- Rejected: A lock table, which only poolers in transaction mode need.
- Replaces: none

## D-322 runs the core with one database role in production

- Date: 2026-12-16
- Stage: 4
- Decision: The core and `konfidence migrate` connect with one role that owns every schema of the core. Roles per capability exist only in the ownership test.
- Rejected: A separate role for migrations and a role per capability in production.
- Replaces: none

## D-323 leaves backup, restore, and PostgreSQL upgrades to the operator

- Date: 2026-12-16
- Stage: 4
- Decision: Konfidence does not back up, restore, or upgrade PostgreSQL. The core supports PostgreSQL 18 and later.
- Rejected: Backup tooling in Konfidence.
- Replaces: none

The design owner put backup and restore out of scope on 2026-12-16.

## D-324 names three connection modes of a landscape

- Date: 2026-12-16
- Stage: 4
- Decision: An online landscape reaches the control plane at any time. An airgapped landscape MAY enrol through the control plane, but its deployments never travel that way. An offline landscape never connects.
- Rejected: Two modes, online and offline.
- Replaces: none

Deployments of airgapped and offline landscapes travel on a USB drive (D-021).
D-324 refines D-002.

## D-325 lets the landscape operator confirm the key of an online bridge

- Date: 2026-12-16
- Stage: 4
- Decision: An online bridge generates its key and enrols with a one-time code and its public key. The core trusts the key only after the landscape operator enters its fingerprint in the pairing screen.
- Rejected: A list of waiting enrolments, which would leak insights into the organisation.
- Replaces: none

The bridge pins the keys of the control plane on first contact (D-001).
D-325 answers Q-347.

## D-326 lets airgapped and offline landscapes bring their own PKI

- Date: 2026-12-16
- Stage: 4
- Decision: The landscape operator uploads the public key of the bridge, or a CA whose certificates may enrol. Trust on first use does not apply.
- Rejected: Trust on first use without a network path.
- Replaces: none

D-326 refines D-026.

## D-327 lets an administrator choose open or approved enrolment

- Date: 2026-12-16
- Stage: 4
- Decision: An administrator either lets landscape operators enrol bridges on their own, or approves each enrolment.
- Rejected: One fixed rule for every installation.
- Replaces: none

Q-386 asks which role administers it, and which rule applies by default.
D-327 answers Q-348.

## D-328 gets the token of a bridge through the core

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge signs a challenge of the core with its enrolled key. The core passes the proof to the issuer, which signs a short-lived token (D-120). The bridge sends the token on every call.
- Rejected: A bridge that reaches the issuer directly, and a signature on every request.
- Replaces: none

A signature per request would need one canonical form of each request.
D-328 answers Q-254 and Q-342.

## D-329 keeps the key, pins, and counters of a bridge in a Secret

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge keeps its key, its pins, and its counters in one Kubernetes Secret. Only the leader writes it.
- Rejected: A volume per replica.
- Replaces: none

D-329 answers Q-343.

## D-330 elects one bridge leader through a Kubernetes Lease

- Date: 2026-12-16
- Stage: 4
- Decision: The replicas of a bridge elect a leader through the leader election of controller-runtime, as kubebuilder sets it up. The leader syncs, applies, and writes attestations. The other replicas stand by.
- Rejected: Every replica syncs and applies.
- Replaces: none

D-330 settles how replicas choose the writer of D-037.
D-330 answers Q-344.

## D-331 configures the bridge like a control-plane process

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge reuses the configuration format, the telemetry, and the drain rules of `internal/runtime`. Every landscape setting lives in its configuration file. A key that a mode does not need stays empty.
- Rejected: Rules of its own, and custom resources for landscape settings.
- Replaces: none

D-331 answers Q-345 and Q-346.

## D-332 finishes the current step before a bridge exits

- Date: 2026-12-16
- Stage: 4
- Decision: On SIGTERM, the bridge finishes its current apply step, writes the attestation it owes, and releases the Lease.
- Rejected: An exit that leaves a step half done.
- Replaces: none

D-332 answers Q-349.

## D-333 lets the bridge and its adapters talk through custom resources

- Date: 2026-12-16
- Stage: 4
- Decision: The HTTP API of an adapter offers only health and metrics. The bridge and an adapter exchange everything else through custom resources.
- Rejected: gRPC over a Unix socket.
- Replaces: D-184

An adapter stays a binary of its own.
Q-385 asks whether an adapter still runs as a child process of the bridge (D-190).
D-333 answers Q-350.

## D-334 ships no landscape registry

- Date: 2026-12-16
- Stage: 4
- Decision: Konfidence ships no registry for landscapes. The Helm chart MAY offer one as an optional dependency.
- Rejected: A registry as part of Konfidence.
- Replaces: none

Q-392 asks who pushes images into the landscape registry (D-154).
D-334 answers Q-351 in part.

## D-335 lets version 0.1.0 of the bridge spec cover the whole bridge

- Date: 2026-12-16
- Stage: 4
- Decision: Version 0.1.0 of the bridge spec leaves no part of the bridge out.
- Rejected: A first version without rotation, several adapters, or registry copies.
- Replaces: none

D-335 answers Q-352.

## D-336 configures the fake adapter through its file and one flag

- Date: 2026-12-16
- Stage: 4
- Decision: The configuration file of the fake adapter sets its outcomes and its faults. Without a setting, every deployment succeeds. A flag sets the number of landscapes, one by default.
- Rejected: Faults that a test injects through an API.
- Replaces: none

D-336 settles three questions of phase 4 in the build plan.

## D-337 gives an online bridge a short-lived token and no certificate

- Date: 2026-12-16
- Stage: 4
- Decision: The short-lived token of D-328 is the only credential that an online bridge renews. The core issues no X.509 certificate to a bridge.
- Rejected: Short-lived client certificates, which nobody checks once the gateway ends TLS (D-282).
- Replaces: none

D-337 answers Q-382.

## D-338 lets the landscape operator pin the control plane in the configuration

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge configuration MAY hold the fingerprint of the control-plane key. Empty, the bridge pins the key on first contact (D-001).
- Rejected: A fingerprint that every bridge must carry.
- Replaces: none

D-338 answers Q-383.

## D-339 gives airgapped landscapes long-lived keys on a path of their own

- Date: 2026-12-16
- Stage: 4
- Decision: Keys of an airgapped landscape live much longer than online keys. They travel through a mechanism apart from deployments.
- Rejected: Keys that rotate with each delivery.
- Replaces: none

D-347 to D-352 answer Q-389: a signed chain, its own file on any carrier.
D-339 answers Q-384 in part.

## D-340 keeps adapters as child processes of the bridge

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge starts each adapter as a child process (D-190). They talk through custom resources (D-333).
- Rejected: An adapter as a controller in a Deployment of its own.
- Replaces: none

Q-390 asks which resources the bridge writes, and which replica runs the adapters.
D-340 answers Q-385 in part.

## D-341 makes the administrator a role of an organisation

- Date: 2026-12-16
- Stage: 4
- Decision: The administrator is a role inside one organisation of the control plane. A superadmin manages the organisations of an installation.
- Rejected: An administrator of the whole installation for enrolments.
- Replaces: none

Q-391 asks which enrolment rule a new organisation starts with.
D-341 answers Q-386 in part.

## D-342 gives an offline bridge the control-plane keys through its configuration

- Date: 2026-12-16
- Stage: 4
- Decision: The configuration of an offline bridge holds the public keys of the control plane.
- Rejected: Keys taken from the first archive, which would trust it on first use (D-326).
- Replaces: none

D-342 answers Q-387.
D-347 makes those keys the root of the keyset chain.

## D-343 sets the connection mode in the control plane and on the bridge

- Date: 2026-12-16
- Stage: 4
- Decision: The landscape in the control plane and the bridge configuration both name the connection mode. The core refuses an enrolment whose modes differ.
- Rejected: A mode in only one place.
- Replaces: none

The mode of the landscape decides whether the control plane offers online enrolment.
D-343 answers Q-388.

## D-344 starts a new organisation with approved enrolment

- Date: 2026-12-16
- Stage: 4
- Decision: A new organisation requires an administrator to approve each enrolment. An administrator MAY switch to open enrolment (D-327).
- Rejected: Open enrolment by default.
- Replaces: none

D-344 answers Q-391.

## D-345 defines the contract between bridge and adapter in Protobuf

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge and an adapter speak Protobuf. The custom resources between them take their schema from Protobuf messages. Each adapter decides which resources of its engine it writes.
- Rejected: Custom resources with a schema written by hand.
- Replaces: none

D-345 answers Q-390 in part.

## D-346 runs the adapters only in the leading bridge replica

- Date: 2026-12-16
- Stage: 4
- Decision: A bridge replica starts its adapters on taking the Lease and stops them on losing it (D-330, D-340).
- Rejected: Adapters in every replica, which would write the same engine resources twice.
- Replaces: none

D-346 answers Q-390.

## D-347 delivers the control-plane keys as a signed keyset chain

- Date: 2026-12-16
- Stage: 4
- Decision: A root key of the control plane signs a numbered keyset. The keyset holds the intent key and the bundle key, each with an expiry. Keyset N+1 after a root change carries signatures of root N and root N+1. The bridge walks the chain from its pinned root and checks the expiry of the newest root only. It stores the highest keyset number in its Secret and refuses a lower one.
- Rejected: Trust that depends on the carrier. Keys fixed for the life of a landscape.
- Replaces: none

The chain follows TUF, section 5.3, and works in all three connection modes (D-324).
An online bridge fetches it on sync. An airgapped bridge reads it from its own file on the drive, or renews through enrolment (D-351).
An offline bridge reads it from the archive, under the root from its configuration (D-342).
The chain needs a trusted first root: the pairing screen (D-325), an upload (D-326), or the configuration (D-342).
Whoever controls the carrier can withhold a keyset but cannot forge one.
A root compromised up to its threshold needs a new pin through the same first paths.
D-347 refines D-339 and answers Q-389 in part.

## D-348 rotates a bridge key through a statement signed by both keys

- Date: 2026-12-16
- Stage: 4
- Decision: A rotating bridge writes a statement with the new public key and the attestation counter at the switch. The old key and the new key both sign it. The statement travels with the attestations. The control plane walks the statements in order and accepts an old-key attestation only below the counter of the switch.
- Rejected: An operator confirmation for each rotation. Rotation only at a delivery.
- Replaces: none

The landscape operator confirms only the first enrolment.
A bridge rotates on its own schedule, so a long gap between deliveries leaves a chain of statements.
D-348 answers Q-389 in part.

## D-349 limits key lifetimes to the NIST recommendation

- Date: 2026-12-16
- Stage: 4
- Decision: A root key signs for 1 year, and a keyset trusts it for 3 years. An intent key and a bundle key live 180 days, and the signer ships the next one at half-life. An installation MAY raise that lifetime to 1 year. A bridge key lives 1 year and rotates after 6 months. The signer destroys a private key when its lifetime ends.
- Rejected: Lifetimes without an upper bound.
- Replaces: none

SOC 2 and US rules apply to the customers of Konfidence.
NIST SP 800-57 Part 1 Rev. 5, section 5.3.6, recommends at most one to three years for a private signature key.
The same section requires destruction at the end of that period.
D-349 answers Q-389 in part.

## D-350 refuses new intents after a key expires

- Date: 2026-12-16
- Stage: 4
- Decision: A bridge without a valid key for an intent refuses the intent. It keeps reconciling the state it has already applied. The bridge takes the later of its clock and the newest signed time it has seen.
- Rejected: A bridge that stops reconciling. A bridge that accepts intents under an expired key.
- Replaces: none

The newest signed time protects against a clock that runs backwards.
A clock that jumps forward makes valid keys look expired until an operator fixes it.
D-350 answers Q-389 in part.

## D-351 renews a bridge key through the enrolment call

- Date: 2026-12-16
- Stage: 4
- Decision: The core offers one call for enrolment and renewal. Its request holds a Protobuf `oneof` that selects enrolment or renewal.
- Rejected: An enrolment path for one use only. A second endpoint for renewal.
- Replaces: none

An airgapped bridge MAY renew through this call when its enrolment path is open.
D-351 answers Q-389 in part.

## D-352 lets the signer hold the root key in a KMS or in several keys

- Date: 2026-12-16
- Stage: 4
- Decision: The signer holds the root key. The key comes from a KMS through workload identity, or as several keys from the configuration or Kubernetes Secrets. A root names its keys and the threshold of signatures it needs. The default threshold is 1.
- Rejected: A root key outside the signer.
- Replaces: none

D-080 keeps every key usable without a KMS, so the default needs one key only.
D-352 answers Q-389.

## D-353 takes post-quantum cryptography as a guideline instead of FIPS 140-3

- Date: 2026-12-16
- Stage: 9
- Decision: Konfidence needs no FIPS 140-3 validated module. It prefers post-quantum algorithms where both ends belong to Konfidence. Each signed format names its algorithm, so a new algorithm needs no new format. TLS keeps the hybrid ML-KEM key exchange that Go offers by default.
- Rejected: A FIPS 140-3 validated module as a requirement. Classic algorithms without a path to replace them.
- Replaces: none

Go 1.27 ships `crypto/mldsa` with ML-DSA from FIPS 204.
An ML-DSA-65 signature takes 3309 bytes, and its public key takes 1952 bytes.
Go 1.24 and later offer `X25519MLKEM768` in TLS by default.
An engine verifies the bundle signature with its own tools, so that signature follows what the engine supports.
Q-399 asks whether Konfidence signs with ML-DSA alone or together with a classic algorithm.
D-353 answers Q-397.

## D-354 lets the bridge push images into the landscape registry

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge pushes each image into the landscape registry. It takes the image from a signed link or from the offline archive.
- Rejected: An operator who copies images by hand.
- Replaces: none

D-354 answers Q-392.

## D-355 keeps attestations in custom resources and collects old ones

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge stores each attestation in custom resources. It deletes the oldest attestations above a threshold in its configuration. An operator cannot export a deleted attestation again.
- Rejected: A ConfigMap with compressed chunks.
- Replaces: none

A landscape holds up to 10 000 slots (D-048), and each slot adds digests and a status.
Digests do not compress, so one resource for a whole attestation can pass the limit of etcd.
Q-401 asks how an attestation splits across resources.
D-355 answers Q-393 in part.

## D-356 takes the decisions of a landscape operator through custom resources

- Date: 2026-12-16
- Stage: 4
- Decision: A landscape operator grants, downgrades, refuses, delays, and overrides through custom resources. The local API of the bridge serves only import and export.
- Rejected: Operator decisions through the local API.
- Replaces: none

D-356 answers Q-394.

## D-357 prints the key of an offline bridge for upload

- Date: 2026-12-16
- Stage: 4
- Decision: `konfidence-bridge enrol` writes the Secret of the bridge (D-329). It prints the public key and its fingerprint, and the landscape operator uploads them (D-326).
- Rejected: A key that the operator generates outside the bridge.
- Replaces: none

D-357 answers Q-395.

## D-358 lets an online bridge report a heartbeat every minute

- Date: 2026-12-16
- Stage: 4
- Decision: An online bridge reports a heartbeat at a configurable interval, by default every 60 s. It rotates its key every 30 days (D-348).
- Rejected: A bridge that reports only when its state changes.
- Replaces: none

Q-400 asks whether the heartbeat is the sync call of D-038 or a call of its own.
D-358 answers Q-396.

## D-359 signs with ML-DSA-65 alone

- Date: 2026-12-16
- Stage: 9
- Decision: Keysets, intents, attestations, and rotation statements carry one ML-DSA-65 signature each.
- Rejected: A hybrid of ML-DSA-65 and Ed25519.
- Replaces: none

The bundle signature stays outside this rule, because the engine verifies it (D-353, D-361).
D-359 answers Q-399.

## D-360 keeps 10 releases in the store and 3 in the landscape registry

- Date: 2026-12-16
- Stage: 6
- Decision: The store keeps 10 releases per application, and an administrator of the organisation sets that number. The landscape registry keeps 3 releases, set in the bridge configuration.
- Rejected: One number for both.
- Replaces: none

D-360 answers Q-192.

## D-361 signs bundles with cosign and a plain key pair

- Date: 2026-12-16
- Stage: 6
- Decision: Konfidence signs each bundle with cosign and a plain key pair.
- Rejected: Notation with X.509 certificates.
- Replaces: none

D-361 answers Q-204.

## D-362 lets the landscape operator give the engine the bundle key

- Date: 2026-12-16
- Stage: 6
- Decision: The landscape operator configures the public bundle key in the engine.
- Rejected: A bridge that hands over the key, which a compromised bridge could swap.
- Replaces: none

D-362 answers Q-205.

## D-363 gives the bridge no credential for a source registry

- Date: 2026-12-16
- Stage: 6
- Decision: Every image of the store reaches the landscape from the control plane. An application with images from their source registry (D-154) brings its own pull credential on its service account.
- Rejected: A short-lived registry token from the control plane. A registry credential in the bridge.
- Replaces: none

D-363 answers Q-206.

## D-364 sets no rule for pulls from a source registry

- Date: 2026-12-16
- Stage: 6
- Decision: Konfidence does not decide which landscapes may pull from a source registry. The network and the operator of the landscape decide.
- Rejected: A rule per connection mode or for sovereign landscapes.
- Replaces: none

An offline landscape cannot pull, because it has no network path.
D-364 answers Q-209.

## D-365 defines the signed input of an attestation

- Date: 2026-12-16
- Stage: 6
- Decision: The signed input holds the landscape ID and the two counters of D-037. Per slot it holds the bundle digest, the digest of the delivered values, and the status. It holds the name, the outcome, and the payload digest of each landscape gate.
- Rejected: One digest per landscape. Values after the landscape policy. Signed central gates.
- Replaces: none

Central gates run in the control plane and need no signature of the landscape.
Q-218 still asks how the digests combine.
D-365 answers Q-216, Q-217, Q-219, Q-220, and Q-221.

## D-366 lets the landscape policy redact what identifies the landscape

- Date: 2026-12-16
- Stage: 6
- Decision: The landscape policy names what leaves the landscape redacted. It covers export and online sync alike. An operator MAY redact anything that reveals the inside of the landscape, such as node names, runtime state, and values. A redacted status counts as explicitly redacted. Information that an operator adds carries no signature.
- Rejected: Redaction as a manual step per export. Rejection of a redacted status.
- Replaces: none

Q-402 asks how a rollout that waits for feedback treats a redacted status (D-091).
D-366 answers Q-222 to Q-225.

## D-367 publishes attestations as JSON and as Protobuf binary

- Date: 2026-12-16
- Stage: 6
- Decision: An attestation has a Protobuf schema. The bridge exports it as JSON and as Protobuf binary.
- Rejected: A schema without a text form.
- Replaces: none

D-367 answers Q-226.

## D-368 names the Helm release and the namespace in the intent

- Date: 2026-12-16
- Stage: 6
- Decision: The signed intent names the Helm release and the namespace of each slot. The landscape policy MAY override or remap both.
- Rejected: Names that only the landscape chooses.
- Replaces: none

D-368 answers Q-237.

## D-369 returns the whole intent on each sync

- Date: 2026-12-16
- Stage: 6
- Decision: Each sync returns the whole intent, compressed.
- Rejected: Only the slots that changed.
- Replaces: none

Images and bundles travel outside sync, through signed links, so the intent stays small.
D-369 answers Q-238.

## D-370 resolves a file digest to a fresh signed link

- Date: 2026-12-16
- Stage: 6
- Decision: The intent names each file by digest only. The fetch call of D-038 resolves a digest to a fresh signed link of the store. A bridge whose link expires mid-download asks again and resumes at its offset.
- Rejected: Signed links inside the intent, which expire before the bridge downloads.
- Replaces: none

An S3 signed link expires, so the intent cannot carry one (D-148).
The lifetime of a link is a setting of the core, by default 15 minutes.
Airgapped and offline landscapes take files from the archive and never fetch a link.

## D-371 combines the slot digests in a Merkle tree

- Date: 2026-12-16
- Stage: 6
- Decision: Each slot gives one leaf, and the leaves sort by slot ID. The tree follows RFC 6962, section 2.1, with SHA-256. The attestation signs the root. Each field of a leaf carries a random salt of 16 bytes, and the leaf hashes the salted fields.
- Rejected: A hash over a sorted list, which needs every slot to verify one. Fields without salt.
- Replaces: none

A redacted field keeps its salted hash, so the signature stays valid.
Without the salt, the control plane could guess a redacted status from its few possible values.
SD-JWT redacts claims with salted hashes in the same way.
D-371 answers Q-218.

## D-372 sends the heartbeat of a bridge apart from sync

- Date: 2026-12-16
- Stage: 4
- Decision: An online bridge sends its heartbeat through a call of its own (D-358). The sync call stays held until the intent changes (D-038). A heartbeat reports that the bridge lives and nothing about slots.
- Rejected: A sync every 60 s as the heartbeat, which delays a new intent by up to a minute.
- Replaces: none

The attestation stays the only report about slots (D-037).
D-372 answers Q-400 and adds a fourth call to D-038.

## D-373 splits an attestation into a head and one resource per slot

- Date: 2026-12-16
- Stage: 4
- Decision: The head resource of an attestation holds the landscape ID, the counters, the Merkle root, and the signature. One resource per slot holds its leaf and its proof of inclusion. The head owns the slot resources, so collection deletes them together (D-355).
- Rejected: One resource for the whole attestation.
- Replaces: none

The head stays small at 10 000 slots, and one slot resource holds a proof of about 14 hashes.
D-373 answers Q-401.

## D-374 counts a redacted status as skipped

- Date: 2026-12-16
- Stage: 7
- Decision: A slot with a redacted status counts as skipped. A rollout that waits for feedback leaves a skipped slot out of its count (D-091). The control view shows the slot as skipped.
- Rejected: A redacted status that counts as healthy, as failed, or as a wait until the timeout.
- Replaces: none

A landscape operator can thus leave a slot out of the feedback of a rollout.
The landscape policy shows each redaction rule (D-366), so the skip stays visible.
D-374 answers Q-402.

## D-375 keeps the landscape policy in a custom resource that the bridge applies

- Date: 2026-12-16
- Stage: 4
- Decision: The landscape policy is a custom resource on the landscape. The bridge applies it after it verifies an intent.
- Rejected: A policy that the control plane merges before the signer signs.
- Replaces: none

The control plane sees the policy only through the attestation, and the policy can redact itself (D-366).
D-375 answers Q-403 and bears on Q-256 and Q-260.

## D-376 rewrites image references in the adapter once the feature exists

- Date: 2026-12-16
- Stage: 4
- Decision: The adapter rewrites image references to the landscape registry at render time. The rewrite comes with a later feature. Until then, image references stay unchanged.
- Rejected: A registry mirror on the nodes. Image references in the values from the control plane.
- Replaces: none

Version 0.1.0 of the bridge spec leaves the rewrite out, as an exception to D-335.
D-376 answers Q-404.

## D-377 recognises a downgrade by a release number

- Date: 2026-12-16
- Stage: 6
- Decision: Each slot carries a release number that only rises per application. A slot whose number falls below the applied one is a downgrade (D-115).
- Rejected: A comparison of release timestamps.
- Replaces: none

D-377 answers Q-405.

## D-378 uses four kinds of custom resources and puts the rest into status

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge defines four kinds in the group `konfidence.cloud`: `Slot`, `Attestation`, `SlotAttestation`, and `LandscapePolicy`. Grants live in the landscape policy. Approvals, holds, and overrides are fields of a `Slot`. The adapter reports the engine state in the status of a `Slot`. A landscape gate is a condition in that status.
- Rejected: A kind for each grant, approval, hold, override, and gate.
- Replaces: none

Server-side apply keeps the fields of the bridge, the adapter, and the operator apart.
D-378 answers Q-406.

## D-379 keeps a verified intent as one Slot per slot

- Date: 2026-12-16
- Stage: 4
- Decision: The bridge writes each slot of a verified intent into a `Slot` resource, with its values.
- Rejected: One resource for the whole intent.
- Replaces: none

Values hold no secrets, because secrets stay on the landscape (D-024).
D-379 answers Q-407.

## D-380 defines the heartbeat of a bridge

- Date: 2026-12-16
- Stage: 4
- Decision: A heartbeat carries the bridge version, the last applied intent number, and the newest keyset number. The control plane marks a landscape unreachable after 3 missed heartbeats.
- Rejected: The name of the leading pod in the heartbeat.
- Replaces: none

D-380 answers Q-408.

## D-381 lets an override pass a failed landscape gate

- Date: 2026-12-16
- Stage: 6
- Decision: An override of a landscape operator marks a failed landscape gate as passed. The attestation records who overrode it and when.
- Rejected: An override of the release or of the values.
- Replaces: none

D-381 answers Q-409.

## D-382 packs an offline archive as an OCI image layout

- Date: 2026-12-16
- Stage: 6
- Decision: An offline archive is one tar file in the OCI image layout. It holds the keyset chain, the signed intent, and every file by digest. `kden import` hands it to the local API of the bridge.
- Rejected: A format of its own.
- Replaces: none

The bridge pushes images from the archive into the landscape registry (D-354).
D-382 answers Q-410.

## D-383 signs the release manifest with an ML-DSA-65 key from the keyset

- Date: 2026-12-16
- Stage: 6
- Decision: The signer signs each release manifest with an ML-DSA-65 manifest key. The keyset carries that key next to the intent key and the bundle key. The cosign bundle key signs charts only.
- Rejected: The classic cosign key for the release manifest.
- Replaces: none

Only the bridge reads the release manifest, so both ends belong to Konfidence (D-353).
D-383 extends the keyset of D-347 and answers Q-411.

## D-384 gives an airgapped bridge its root keys through its configuration

- Date: 2026-12-16
- Stage: 4
- Decision: An airgapped bridge takes the root keys of the control plane from its configuration, like an offline bridge (D-342).
- Rejected: Root keys pinned on first contact, which D-326 rules out for airgapped landscapes.
- Replaces: none

D-384 answers Q-412.

## D-385 records the name of an override as the operator wrote it

- Date: 2026-12-16
- Stage: 6
- Decision: The attestation takes the name in an override as the operator wrote it. The audit log of the cluster holds the real user.
- Rejected: An admission webhook that stamps the Kubernetes user, for now.
- Replaces: none

Q-398 brings the webhook back together with the audit log of Konfidence.
D-385 answers Q-413.

## D-386 asks for the e-mail address first and picks the login method from the organisation

- Date: 2026-12-16
- Stage: 2
- Decision: The login page asks for the e-mail address first. It then fades in a password field or redirects to single sign-on. The settings of an organisation choose the method.
- Rejected: A login page that shows every method at once. A list of organisations.
- Replaces: none

The verified domain of the address names the organisation, so the answer never reveals whether a user exists.
An address without a verified domain always gets the password field.
D-386 answers Q-416.

## D-387 gives a person one account with a membership per organisation

- Date: 2026-12-16
- Stage: 2
- Decision: A person has one account in an installation. A membership joins the account to each organisation. The sign-in rules of an organisation apply when the person enters it.
- Rejected: One account per organisation.
- Replaces: none

An organisation that requires single sign-on sends a person with a password login to its identity provider first.
D-387 answers Q-415.

## D-388 adds a login address per organisation slug

- Date: 2026-12-16
- Stage: 2
- Decision: `/<slug>/login` opens the login of one organisation directly. It works as an alias next to the e-mail-first login (D-386).
- Rejected: The e-mail address as the only way to find an organisation.
- Replaces: none

D-388 answers Q-416 together with D-386.

## D-389 logs a built-in user in with a passkey, or a password and a second factor

- Date: 2026-12-16
- Stage: 2
- Decision: A built-in user logs in with a passkey, or with a password and a one-time code (TOTP). Every built-in login needs a second factor.
- Rejected: A password without a second factor.
- Replaces: none

A passkey counts as both factors.
D-389 answers Q-417.

## D-390 trusts the second factor of the identity provider

- Date: 2026-12-16
- Stage: 2
- Decision: A login through single sign-on needs no second factor from Konfidence. An approval that requires a second factor (D-076) sends the person to the identity provider for a fresh login.
- Rejected: A second factor from Konfidence on top of single sign-on.
- Replaces: none

D-390 answers Q-418.

## D-391 lets a session last 12 hours by default

- Date: 2026-12-16
- Stage: 2
- Decision: A UI session lasts at most 12 hours. The settings of an organisation can change that limit.
- Rejected: A fixed limit for every organisation.
- Replaces: none

D-391 answers Q-419.

## D-392 lets machine callers use service accounts and trusted issuers

- Date: 2026-12-16
- Stage: 2
- Decision: A machine caller acts as a service account of an organisation. It presents an API token, or an OIDC token from an issuer that the organisation trusts.
- Rejected: API tokens of a person.
- Replaces: none

An organisation lists its trusted issuers, such as a CI system, in its settings.
D-392 refines D-025 and answers Q-429.

## D-393 lets only superadmins create organisations

- Date: 2026-12-16
- Stage: 2
- Decision: Only a superadmin creates an organisation. The Helm install prints a one-time link for the first superadmin. A superadmin logs in with a passkey and never through the single sign-on of an organisation. A superadmin sees the name, the administrators, the status, and the usage of an organisation, and nothing inside it.
- Rejected: A sign-up for anyone. A superadmin who sees projects and landscapes.
- Replaces: none

D-393 keeps the hard wall of D-047.
D-393 answers Q-420, Q-421, and Q-422.

## D-394 invites a built-in user through a link

- Date: 2026-12-16
- Stage: 2
- Decision: An administrator invites a built-in user through a link that the administrator passes on. Konfidence also sends an e-mail when the installation has a mail server.
- Rejected: Invitations by e-mail only.
- Replaces: none

D-394 answers Q-423.

## D-395 keeps SCIM out of the first release and fixes its rules for later

- Date: 2026-12-16
- Stage: 2
- Decision: The first release has no SCIM. Once SCIM exists, only SCIM creates the users of an organisation that turns it on. A deactivation through SCIM ends the sessions and the API tokens of that user at once.
- Rejected: SCIM in the first release.
- Replaces: none

Approvals that the user gave stay in the log.
D-395 confirms D-052 and answers Q-414 and Q-427.

## D-396 connects one identity provider per organisation

- Date: 2026-12-16
- Stage: 2
- Decision: An organisation connects one identity provider, through SAML or through OIDC. The first release supports Microsoft Entra ID, Google, Keycloak, and Okta.
- Rejected: Several identity providers per organisation.
- Replaces: none

D-396 answers Q-424.

## D-397 keeps built-in logins only for administrators once single sign-on is on

- Date: 2026-12-16
- Stage: 2
- Decision: Once an organisation turns on single sign-on, built-in logins stop. An administrator who already had a password and a second factor keeps a built-in login.
- Rejected: Built-in logins for every member. No built-in login at all.
- Replaces: none

D-397 answers Q-425.

## D-398 lets single sign-on create users if the organisation allows it

- Date: 2026-12-16
- Stage: 2
- Decision: A first login through single sign-on creates the user when the organisation allows it. With SCIM on, only SCIM creates users (D-395).
- Rejected: Users that only an administrator creates.
- Replaces: none

D-398 answers Q-426.

## D-399 verifies an e-mail domain through a DNS TXT record

- Date: 2026-12-16
- Stage: 2
- Decision: An organisation proves that it owns an e-mail domain with a DNS TXT record.
- Rejected: Proof by e-mail to the domain.
- Replaces: none

D-399 answers Q-428.

## D-400 defines roles per organisation and lets them reach downward

- Date: 2026-12-16
- Stage: 7
- Decision: Konfidence ships built-in roles, and each organisation MAY define its own. A role on the organisation or on a project counts for everything below it. A group of the identity provider MAY hold a role. A person holds the role for an approval on a landscape on the organisation.
- Rejected: Only a fixed set of roles. Roles for single users only.
- Replaces: none

Landscapes belong to the organisation (D-048), so their approvals do too.
D-400 answers Q-168 to Q-171.

## D-401 splits settings between organisation and project as drafted

- Date: 2026-12-16
- Stage: 8
- Decision: The settings follow the draft proposal of Q-161. The organisation also holds sign-in, members, and trusted issuers.
- Rejected: Sign-in settings on the project.
- Replaces: none

D-401 answers Q-161.

## D-402 routes the UI with TanStack Router

- Date: 2026-12-16
- Stage: 8
- Decision: The UI routes with TanStack Router, in file-based routes with typed URL parameters. The slug of the organisation starts every path after login.
- Rejected: React Router.
- Replaces: none

D-402 answers Q-430.

## D-403 builds UI components on React Aria Components

- Date: 2026-12-16
- Stage: 8
- Decision: Shared UI components build on React Aria Components, styled with the tokens of the Figma file (D-084).
- Rejected: Radix. Components without a library of primitives.
- Replaces: none

D-403 answers Q-431.

## D-404 applies the Figma tokens as a Tailwind theme

- Date: 2026-12-16
- Stage: 8
- Decision: The UI styles with Tailwind 4. The tokens of the Figma file become its theme variables.
- Rejected: CSS variables with CSS Modules.
- Replaces: none

D-404 answers Q-432.

## D-405 builds forms with TanStack Form

- Date: 2026-12-16
- Stage: 8
- Decision: Every form of the UI uses TanStack Form.
- Rejected: React Hook Form.
- Replaces: none

D-405 answers Q-433.

## D-406 lints the UI with ESLint and formats it with Prettier

- Date: 2026-12-16
- Stage: 8
- Decision: ESLint lints the UI, with `eslint-plugin-react-hooks` and its React Compiler rules. Prettier formats it.
- Rejected: Biome.
- Replaces: none

`eslint-plugin-react-hooks` 7.1.1 carries the rules `purity`, `refs`, `immutability`, and `set-state-in-render`, and supports ESLint 10.
D-406 answers Q-434.

## D-407 ships the UI in English with translatable strings

- Date: 2026-12-16
- Stage: 8
- Decision: The first release of the UI speaks English only. Every string a person reads goes through a translation catalogue from the start.
- Rejected: English and German in the first release. Strings written into the components.
- Replaces: none

D-407 answers Q-435.

## D-408 keeps the login page in the UI

- Date: 2026-12-16
- Stage: 2
- Decision: The login page is a route of the UI. The identity service serves only the callbacks of SAML, OIDC, and `kden login`.
- Rejected: A login page that the identity service renders.
- Replaces: none

One login page serves the browser and `kden` (D-142).
D-408 answers Q-436.

## D-409 lets an organisation turn on an idle limit for sessions

- Date: 2026-12-16
- Stage: 2
- Decision: An organisation MAY turn on an idle limit for UI sessions in its settings. The limit is off by default.
- Rejected: A fixed idle limit for every organisation.
- Replaces: none

D-409 completes D-391.

## D-410 turns on single sign-on only with an administrator who can still log in

- Date: 2026-12-16
- Stage: 2
- Decision: The settings refuse to turn on single sign-on until one administrator has a password and a second factor. A superadmin MAY send a reset link to an administrator of an organisation.
- Rejected: Single sign-on that can lock every administrator out.
- Replaces: none

A reset link reaches an administrator only, so it keeps the wall of D-393.
D-410 completes D-397.

## D-411 tests no identity provider of a vendor

- Date: 2026-12-16
- Stage: 2
- Decision: No automated test covers Microsoft Entra ID, Google, Keycloak, or Okta. An OIDC test MAY run against a local Ory Hydra as a minimal provider.
- Rejected: Test tenants of each vendor in CI.
- Replaces: none

No automated test then covers SAML.
D-411 bears on D-396.

## D-412 runs the UI with the React Compiler and Strict Mode

- Date: 2026-12-16
- Stage: 8
- Decision: The UI builds with the React Compiler and renders inside Strict Mode.
- Rejected: Only one of the two.
- Replaces: none

`@vitejs/plugin-react` 6.3.1 accepts `babel-plugin-react-compiler` 1.0.0 as a peer.
D-412 answers Q-273 and completes D-161.

## D-413 keeps the translation catalogue of the UI in Lingui

- Date: 2026-12-16
- Stage: 8
- Decision: Lingui carries the translation catalogue of the UI. It compiles the catalogue at build time.
- Rejected: react-i18next. FormatJS.
- Replaces: none

D-413 answers Q-437 and completes D-407.

## D-414 ranks the defaults of a chart lowest and the landscape policy highest

- Date: 2026-12-16
- Stage: 3
- Decision: The `values.yaml` of a chart loses to every value level of D-124. The landscape policy wins over every level, because the bridge applies it last (D-375).
- Rejected: Chart defaults that win over a level.
- Replaces: none

D-414 answers Q-256.

## D-415 lets the operator redact the values diff

- Date: 2026-12-16
- Stage: 8
- Decision: The landscape policy MAY redact the values diff of D-140. The control plane shows the diff only where nothing is redacted.
- Rejected: A diff that always reaches the control plane.
- Replaces: none

D-415 follows D-366 and answers Q-260.

## D-416 lets the product manager draw the rollout graph

- Date: 2026-12-16
- Stage: 7
- Decision: The product manager draws the rollout graph and sets "feedback required" on its edges and landscapes.
- Rejected: Separate roles for the graph and for feedback.
- Replaces: none

D-416 answers Q-155.

## D-417 accepts a ring once every mandatory gate has passed

- Date: 2026-12-16
- Stage: 7
- Decision: A ring counts as accepted when every landscape has attested and every mandatory gate has passed. Failures MUST stay below the threshold of the wave (D-039). The person who draws the graph sets that bar.
- Rejected: A ring that waits for gates that only warn.
- Replaces: none

Mandatory gates work like required status checks on GitHub.
D-417 answers Q-157.

## D-418 gives each application its own rollout graph and lets it depend on other applications

- Date: 2026-12-16
- Stage: 7
- Decision: Each application owns its rollout graph. An application MAY depend on a release of another application that is installed and attested first.
- Rejected: One graph for all applications of a project.
- Replaces: none

Q-438 to Q-440 ask how a dependency is named, where it must hold, and who enforces it.
D-418 answers Q-159.

## D-419 sends a rollback through the same rings without soak times

- Date: 2026-12-16
- Stage: 7
- Decision: A rollback passes the same rings and approvals as a promotion. It skips soak times.
- Rejected: A rollback that skips rings or approvals.
- Replaces: none

Each landscape still approves the downgrade (D-115).
D-419 answers Q-184.

## D-420 lets the first screen answer three questions for every role

- Date: 2026-12-16
- Stage: 8
- Decision: The first screen of every role answers what runs now, what is queued, and what needs the person.
- Rejected: A different set of questions per role.
- Replaces: none

D-420 answers Q-080.

## D-421 sorts the fleet view by application

- Date: 2026-12-16
- Stage: 8
- Decision: The fleet view sorts by application. A switch sorts it by landscape.
- Rejected: A sort by rollout.
- Replaces: none

D-421 answers Q-081.

## D-422 keeps the proof check of the signer

- Date: 2026-12-16
- Stage: 9
- Decision: D-114 holds. The signer checks the proof before it signs an intent. The first release checks the log entry of the promotion.
- Rejected: An intent that nobody checks.
- Replaces: none

The check is the only defence against a compromised control plane (R-045).
D-422 answers Q-233.

## D-423 leaves ring membership out of the proof

- Date: 2026-12-16
- Stage: 9
- Decision: The proof behind an intent does not show that the landscape belongs to the ring of the promotion.
- Rejected: Ring membership in the proof, which the signer cannot verify on its own.
- Replaces: none

D-423 answers Q-240.

## D-424 draws the architecture diagram in Figma

- Date: 2026-12-16
- Stage: 10
- Decision: The architecture diagram looks exactly like the Figma renders, so the team draws it in Figma.
- Rejected: Mermaid, whose layout the team cannot control.
- Replaces: none

Q-090 still asks which views the diagram shows.
D-424 answers Q-090 in part.

## D-425 designs the journeys for a new and for a running application

- Date: 2026-12-16
- Stage: 10
- Decision: The developer journey covers the setup of a new application and a change to a running one. Both rank equally high, because each is a first contact with Konfidence.
- Rejected: One of the two as the only journey.
- Replaces: none

The draft of 2026-12-11 covers the change to a running application only.
D-425 answers Q-181.

## D-426 names a dependency by application and lowest release number

- Date: 2026-12-16
- Stage: 7
- Decision: A dependency names another application and the lowest release number it accepts. It MAY name an application of another project in the same organisation.
- Rejected: A range of releases. A dependency across organisations.
- Replaces: none

Release numbers only rise per application (D-377), so a lowest number is enough.
D-426 answers Q-438.

## D-427 requires a dependency on the same landscape

- Date: 2026-12-16
- Stage: 7
- Decision: A dependency holds only when its release is installed and attested on the same landscape.
- Rejected: A dependency that holds anywhere in the ring.
- Replaces: none

D-427 answers Q-439.

## D-428 lets the promoter enforce dependencies

- Date: 2026-12-16
- Stage: 7
- Decision: The promoter holds a slot behind the gate `dependencies` until each dependency holds. The settings refuse a cycle of dependencies.
- Rejected: A bridge that checks dependencies on the landscape.
- Replaces: none

D-428 answers Q-440.

## D-429 lets the UI change configuration

- Date: 2026-12-16
- Stage: 2
- Decision: The UI changes configuration, and settings pages save their changes. No setting turns that off.
- Rejected: A read-only UI. A setting that leaves configuration to Terraform alone.
- Replaces: none

D-193 still keeps `kden` read-only for configuration.
The UI and the Terraform provider change configuration through the same RPCs.
D-429 answers Q-448.

## D-430 lets configuration changes share a service with user operations

- Date: 2026-12-16
- Stage: 4
- Decision: An RPC that changes configuration MAY live in the same protobuf service as user operations.
- Rejected: A protobuf service of its own for every configuration change.
- Replaces: D-202

The `depguard` rule of D-202 then no longer keeps `kden` read-only.
Q-458 asks which check replaces it.
D-430 makes Q-291 obsolete.

## D-431 decides access by roles and scopes alone

- Date: 2026-12-16
- Stage: 2
- Decision: A role on a scope decides every access. No condition on attributes, such as labels, takes part.
- Rejected: Conditions on attributes in role bindings.
- Replaces: none

Landscape groups already select landscapes by attribute (D-050).
D-431 answers Q-441.

## D-432 binds roles on five scopes

- Date: 2026-12-16
- Stage: 2
- Decision: A role binding names an organisation, a project, an application, a landscape group, or a landscape. On a landscape group or a landscape, a binding carries only landscape permissions, such as approve, hold, and override.
- Rejected: Bindings on a ring or an edge.
- Replaces: none

A binding counts for everything below its scope (D-400).
D-432 answers Q-442.

## D-433 builds roles from a fixed catalogue of permissions

- Date: 2026-12-16
- Stage: 2
- Decision: Konfidence ships a fixed catalogue of permissions, each named `resource.verb` and declared in the protobuf. A custom role combines only permissions of that catalogue.
- Rejected: Permissions that an organisation defines itself.
- Replaces: none

D-433 answers Q-443.

## D-434 ships five built-in roles

- Date: 2026-12-16
- Stage: 2
- Decision: Konfidence ships the roles Administrator, Project owner, Product manager, Developer, and Viewer. Approval roles, such as Security or Release manager, are custom roles of an organisation.
- Rejected: Built-in approval roles. A built-in role for the landscape operator in the control plane.
- Replaces: none

The landscape operator decides on the landscape through Kubernetes (D-356).
Q-459 asks which permissions each built-in role holds.
D-434 answers Q-444 in part.

## D-435 lets roles only allow

- Date: 2026-12-16
- Stage: 2
- Decision: A role only allows permissions. No role denies one.
- Rejected: Deny rules.
- Replaces: none

The allowed permissions of a person are then the union of their bindings.
D-435 answers Q-445.

## D-436 gives service accounts roles like people

- Date: 2026-12-16
- Stage: 2
- Decision: A service account holds role bindings like a person. A claim rule maps each token of a trusted issuer to exactly one service account. The core refuses a token that matches no rule or several rules.
- Rejected: Roles carried inside the token of the issuer.
- Replaces: none

A claim rule matches the issuer and claims such as `sub` or `repository`.
D-436 refines D-392 and answers Q-447.

## D-437 declares the permission of each RPC in the protobuf

- Date: 2026-12-16
- Stage: 4
- Decision: Each RPC declares its permission and the request field that names its scope as a protobuf option. The core checks both on every request. A lint rule fails an RPC without the option.
- Rejected: Checks written by hand in each handler.
- Replaces: none

D-437 answers Q-449.

## D-438 keeps superadmin accounts apart from memberships

- Date: 2026-12-16
- Stage: 2
- Decision: A superadmin account never holds a membership in an organisation. A person who needs both uses two accounts.
- Rejected: One account that is superadmin and member.
- Replaces: none

D-438 keeps the separation of D-393 and answers Q-450.

## D-439 reads roles on every request

- Date: 2026-12-16
- Stage: 2
- Decision: The core reads the role bindings of the caller from the database on every request. A change of a binding applies to the next request. The session carries only the identity.
- Rejected: Roles inside the session or the token.
- Replaces: none

A short-lived cache MAY come later, once load demands it.
D-439 answers Q-451.

## D-440 refreshes identity-provider groups at login

- Date: 2026-12-16
- Stage: 2
- Decision: The core reads the groups of a person from the identity provider at each login only. An administrator MAY end all sessions of a person at once.
- Rejected: A periodic sync of groups without SCIM.
- Replaces: none

A removed group therefore keeps its access until the session ends, at most 12 h by default (D-391).
D-440 answers Q-452.

## D-441 lets a person grant only what they hold

- Date: 2026-12-16
- Stage: 2
- Decision: A person binds a role on a scope only when they hold all its permissions there.
- Rejected: Any holder of `role.bind` binding any role.
- Replaces: none

D-441 answers Q-453.

## D-442 shows a member only what their roles reach

- Date: 2026-12-16
- Stage: 2
- Decision: A member sees only projects where they hold a role. A member sees a landscape only when one of those projects holds a grant on it. An administrator sees everything in the organisation.
- Rejected: A list of all projects for every member.
- Replaces: none

A member without any role sees a designed empty page that says nothing is shared with them yet.
D-442 answers Q-454.

## D-443 lets the project owner request grants

- Date: 2026-12-16
- Stage: 2
- Decision: The Project owner requests a grant between their project and a landscape.
- Rejected: Any member of the project.
- Replaces: none

D-443 answers Q-455.

## D-444 limits overrides in the control plane to a permission with a second factor

- Date: 2026-12-16
- Stage: 7
- Decision: The permission `gate.override` passes a failed gate in the control plane. The Administrator holds it, and a custom role MAY hold it. Every override needs a second factor and enters the audit log.
- Rejected: An override without a second factor.
- Replaces: none

The second factor follows D-390.
D-444 answers Q-456.

## D-445 ships Kubernetes roles with the bridge chart

- Date: 2026-12-16
- Stage: 6
- Decision: The bridge chart ships the ClusterRoles `konfidence-operator` and `konfidence-viewer` for the four custom resources of D-378.
- Rejected: Roles that each operator writes.
- Replaces: none

Kubernetes RBAC stays the only check on the landscape.
D-445 answers Q-457.

## D-446 keeps kden read-only without a lint rule

- Date: 2026-12-16
- Stage: 4
- Decision: `kden` implements no configuration change, and no check enforces that. Any other API client MAY call the RPCs that change configuration.
- Rejected: A lint rule against configuration RPCs in `kden`.
- Replaces: none

The rule of D-193 stays a design rule that review keeps.
D-446 answers Q-458.

## D-447 lets the starter of a promotion approve it unless the organisation forbids it

- Date: 2026-12-16
- Stage: 7
- Decision: The person who starts a promotion MAY approve it. A setting of the organisation forbids that.
- Rejected: A fixed rule against approving your own promotion.
- Replaces: none

Q-446 now asks only whether several approvals need different people.
D-447 answers Q-446 in part.

## D-448 fixes the permissions of the built-in roles

- Date: 2026-12-16
- Stage: 2
- Decision: The built-in roles hold the permissions of the table below. "own" means the scope of the binding and everything below it.
- Rejected: Values edited only by developers and project owners.
- Replaces: none

| Permission | Covers | Administrator | Project owner | Product manager | Developer | Viewer |
|------------|--------|---------------|---------------|-----------------|-----------|--------|
| `organisation.edit` | settings, sign-in, trusted issuers | org | no | no | no | no |
| `role.edit` | custom roles | org | no | no | no | no |
| `role.bind` | role bindings (D-441) | org | own | no | no | no |
| `serviceaccount.edit` | service accounts, claim rules | org | no | no | no | no |
| `project.create` | new projects | org | no | no | no | no |
| `landscapegroup.edit` | landscape groups | org | no | no | no | no |
| `landscape.enrol` | enrolment approvals (D-327) | org | no | no | no | no |
| `key.edit` | signing keys | org | no | no | no | no |
| `gate.override` | a failed gate (D-444) | org | no | no | no | no |
| `project.edit` | settings, repositories, credentials, integrations | org | own | no | no | no |
| `grant.request` | landscape grants (D-443) | org | own | no | no | no |
| `application.edit` | applications, settings, dependencies | org | own | own | own | no |
| `rollout.edit` | rollout graph, feedback required (D-416) | org | own | own | no | no |
| `values.edit` | project and application values | org | own | own | own | no |
| `promotion.start` | promotions and rollbacks | org | own | own | own | no |
| `promotion.pause`, `promotion.cancel` | a running promotion | org | own | own | own | no |
| `*.read` | everything in scope | org | own | own | own | own |

An approval needs no permission, because the rule names a role and a count (D-104).
D-448 answers Q-459.

## D-449 counts one person as one approval

- Date: 2026-12-16
- Stage: 7
- Decision: A person counts once toward the approvals of a rule, even when they hold several matching roles. A rule that needs two approvals needs two people.
- Rejected: Several approvals from one person.
- Replaces: none

D-447 still lets the starter of a promotion count as one of them.
D-449 answers the rest of Q-446.

## D-450 lets an API token live 90 days by default

- Date: 2026-12-17
- Stage: 2
- Decision: An API token of a service account lives 90 days by default. An organisation MAY set up to one year. The Administrator rotates it, and two tokens MAY stay valid during the change.
- Rejected: Tokens without expiry.
- Replaces: none

D-450 answers Q-460.

## D-451 keeps a second factor valid for one hour

- Date: 2026-12-17
- Stage: 2
- Decision: After a second factor, a person stays in sudo mode for one hour. `gate.override` and approvals that need a second factor accept it during that hour. A superadmin sets the length for the installation.
- Rejected: A fresh second factor for every action.
- Replaces: none

D-451 answers Q-461.

## D-452 places the protocol spec and its protobuf packages

- Date: 2026-12-17
- Stage: 5
- Decision: The protocol spec lives in `docs/specs/bridge-protocol/SPEC.md`. The calls live in `proto/konfidence/bridge/v1alpha1`. The signed formats live in `konfidence.signed.v1alpha1`, and the access option in `konfidence.access.v1alpha1`.
- Rejected: Signed formats inside the package of the calls.
- Replaces: none

The wire and the offline archive share the signed formats.
D-452 answers Q-462.

## D-453 wraps every signed message in a DSSE envelope

- Date: 2026-12-17
- Stage: 5
- Decision: Every signed message travels in the DSSE envelope of the sample. The signature covers the pre-authentication encoding of type and bytes. A receiver verifies the bytes before it parses them.
- Rejected: Signatures over a re-encoded message.
- Replaces: none

Each kind of message has its own payload type, such as `application/vnd.konfidence.intent.v1+protobuf`.
D-453 answers Q-463.

## D-454 gives the token exchange two calls of its own

- Date: 2026-12-17
- Stage: 5
- Decision: The bridge asks `Challenge` for a nonce, which stays valid for 60 s. It signs the nonce and sends it to `Authenticate`, which returns the token. The bridge API then has six calls.
- Rejected: One call for challenge and token.
- Replaces: none

D-454 refines D-328 and answers Q-464.

## D-455 issues the bridge token as a signed envelope

- Date: 2026-12-17
- Stage: 5
- Decision: The bridge token is a DSSE envelope that the issuer signs with ML-DSA-65. It lives one hour, and the bridge renews it after 30 minutes.
- Rejected: A JWT, while JOSE has no settled ML-DSA algorithm.
- Replaces: none

The design owner accepted D-455 for now on 2026-12-17.
D-455 answers Q-465.

## D-456 sends the full attestation only when it changed

- Date: 2026-12-17
- Stage: 5
- Decision: Sync carries the full attestation only when its counter rose. Otherwise it carries only the counter. Both directions use the gzip compression of Connect.
- Rejected: A full attestation on every sync.
- Replaces: none

D-456 answers Q-466 and implements the compression of D-369.

## D-457 tells the bridge how to act on each error code

- Date: 2026-12-17
- Stage: 5
- Decision: `unauthenticated` makes the bridge authenticate again. `failed_precondition` during enrolment means a pending approval, with backoff from 5 s up to 5 min. `permission_denied` means a removed landscape (D-458). `resource_exhausted` and `unavailable` back off from 1 s up to 30 s. Every other code gets logged and backs off the same way.
- Rejected: One retry rule for every code.
- Replaces: none

D-457 answers Q-469.

## D-458 keeps a removed landscape running as it is

- Date: 2026-12-17
- Stage: 6
- Decision: A bridge whose landscape the control plane removed stops syncing. It keeps reconciling the slots it applied and retries every 5 minutes. It deletes nothing on the landscape.
- Rejected: A bridge that removes its slots.
- Replaces: none

The bridge behaves as with an expired intent key (D-350).
D-458 answers Q-470.

## D-459 sends the bridge version in a header of every call

- Date: 2026-12-17
- Stage: 5
- Decision: Every call of the bridge carries the header `Konfidence-Bridge-Version`. Beyond three minor versions apart, the core answers `failed_precondition` with its own version. The heartbeat drops the version.
- Rejected: The version only in the heartbeat.
- Replaces: none

D-459 changes D-380: the heartbeat carries the last applied intent number and the newest keyset number.
Capabilities still travel in the attestation (D-035).
D-459 answers Q-471.

## D-460 accepts a repeated attestation without effect

- Date: 2026-12-17
- Stage: 5
- Decision: The core answers an attestation at or below its stored counter with success and changes nothing.
- Rejected: An error for a repeated attestation.
- Replaces: none

D-460 answers Q-472.

## D-461 uses the RFC 6962 tree for intents and attestations

- Date: 2026-12-17
- Stage: 5
- Decision: Intent slots and attestation leaves both form the tree of RFC 6962, section 2.1.
- Rejected: The `konfidence.root.v1` hash of the sample.
- Replaces: none

The bridge then needs one tree implementation.
D-461 extends D-371 and answers Q-473.

## D-462 signs the log checkpoint with a log key of the keyset

- Date: 2026-12-17
- Stage: 5
- Decision: The checkpoint holds the fields of C2SP `tlog-checkpoint`: origin, size, and root hash. It travels as protobuf in a DSSE envelope. A log key of the keyset signs it. Consistency proofs follow RFC 9162.
- Rejected: A C2SP signed note. It defines ML-DSA-44 only, and only for cosignatures.
- Replaces: none

D-462 adds the log key to the keyset of D-347 and D-383.
D-462 answers Q-474.

## D-463 fixes every carrier in the protocol spec

- Date: 2026-12-17
- Stage: 5
- Decision: The protocol spec also fixes the offline archive and the exported attestation file.
- Rejected: A spec per carrier.
- Replaces: none

D-463 answers Q-475.

## D-464 guards the signed formats with golden test vectors

- Date: 2026-12-17
- Stage: 5
- Decision: Golden vectors of one intent, one attestation, and one keyset chain with a root change guard the signed formats. Tests of the core and of the bridge check them.
- Rejected: Formats guarded only by round-trip tests.
- Replaces: none

A broken format leaves landscapes without updates, so these vectors protect a business outcome (TC-39).
D-464 answers Q-476.

## D-465 holds a sync call for 5 minutes by default

- Date: 2026-12-17
- Stage: 5
- Decision: The core holds a sync call for 5 minutes by default, and a setting changes it. The bridge sets its deadline 30 s above the hold time. A bridge with a new attestation cancels its held call and syncs at once.
- Rejected: A hold time tied to the duration of a deployment.
- Replaces: none

The hold time only sets how often an idle bridge reconnects.
Every proxy on the path MUST allow an idle request longer than the hold time.
D-465 answers Q-468.

## D-466 lets a slot name its release manifest instead of its files

- Date: 2026-12-17
- Stage: 5
- Decision: A slot of an intent carries its IDs, its counters, the release manifest digest, and the values digest. The signed release manifest lists the charts and images. The bridge fetches each manifest once and caches it.
- Rejected: A file list in every slot.
- Replaces: none

A measurement on a model of the sample gave 306 B per slot with gzip.
Without the file list, a slot took 131 B.
The chain of proof stays whole: intent, manifest digest, manifest signature (D-383), and file digests.
D-466 changes the `SlotIntent` of the sample.

## D-467 limits a sync to 8 MiB in each direction

- Date: 2026-12-17
- Stage: 5
- Decision: A sync request and a sync response MUST stay below 8 MiB before compression. Above that, the core answers `resource_exhausted`.
- Rejected: 32 MiB, sized for slots with file lists.
- Replaces: none

10 000 slots of D-466 take about 2.2 MiB before compression and 1.3 MiB with gzip.
D-467 answers Q-467.

## D-468 ships the UI inside the core binary

- Date: 2026-12-17
- Stage: 4
- Decision: In production, the core serves the built UI from an `embed.FS` on its public port.
- Rejected: A separate web server or a CDN for the UI.
- Replaces: none

The UI, the API, and the login callbacks then share one origin, so the session cookie needs no cross-origin rules.
Q-496 asks which way the development servers forward, and Q-497 asks where the embedded files live.
D-468 completes D-165.

## D-469 lets the core forward UI paths to Vite during development

- Date: 2026-12-17
- Stage: 4
- Decision: During development, the browser opens the public port of the core. The core forwards every path outside the API and the login callbacks to the Vite dev server. Without a dev server configured, it serves the `embed.FS`.
- Rejected: A Vite dev server that forwards API calls to the core.
- Replaces: none

The session cookie, the redirects of identity providers, and the headers then match production.
D-469 changes TC-51 and answers Q-496.

## D-470 embeds the UI through the package webui of the core

- Date: 2026-12-17
- Stage: 4
- Decision: `controlplane/core/internal/webui` embeds the built UI. `task web:build` copies `platforms/web/dist` there, and git ignores the copy. A committed placeholder page lets the core build without the UI.
- Rejected: A Go module inside `platforms/`.
- Replaces: none

D-470 answers Q-497.

## D-471 gives the issuer and the issuer of each project separate specs

- Date: 2026-12-17
- Stage: 2
- Decision: The issuer spec covers logins, sessions, tokens, and signed statements of people. The issuer of each project (D-012) gets a spec of its own.
- Rejected: One spec for both.
- Replaces: none

D-471 answers Q-477.

## D-472 lets the issuer reach all data through the core

- Date: 2026-12-17
- Stage: 2
- Decision: The issuer reaches all data through the internal API of the core. A capability `account` of the core owns accounts, memberships, credentials, and sessions. The first release has no database of the issuer.
- Rejected: The own database of D-069 in the first release.
- Replaces: none

D-069 stays possible for a later release.
D-472 answers Q-478.

## D-473 keeps the session as an opaque cookie on the origin of the UI

- Date: 2026-12-17
- Stage: 2
- Decision: The session cookie holds an opaque ID that the core looks up. It is `HttpOnly` and `SameSite=Lax`. The issuer serves its callbacks under `/auth/` on the origin of the UI.
- Rejected: A signed token in the cookie.
- Replaces: none

A setting turns the `Secure` flag off for `task dev` on `http://localhost`. It is on by default.
With `Secure` on, the cookie carries the prefix `__Host-`, which needs `Secure`.
D-473 answers Q-479.

## D-474 follows RFC 6238 for one-time codes

- Date: 2026-12-17
- Stage: 2
- Decision: One-time codes follow RFC 6238 with 6 digits and 30 s steps. The issuer accepts one step before and after. Each account gets 10 recovery codes that work once.
- Rejected: Codes without recovery.
- Replaces: none

D-474 answers Q-481.

## D-475 requires user verification for passkeys

- Date: 2026-12-17
- Stage: 2
- Decision: A passkey login requires user verification. An account MAY hold several passkeys.
- Rejected: One passkey per account.
- Replaces: none

D-475 answers Q-482.

## D-476 resets a lost second factor through a link

- Date: 2026-12-17
- Stage: 2
- Decision: An administrator resets a member, and a superadmin resets an administrator (D-410). A reset link lives 24 hours and works once. Recovery codes cover the case without help.
- Rejected: A reset that the person starts alone by e-mail.
- Replaces: none

D-476 answers Q-483.

## D-477 lets an invite link live 7 days

- Date: 2026-12-17
- Stage: 2
- Decision: An invite link lives 7 days and works once.
- Rejected: Links without expiry.
- Replaces: none

D-477 answers Q-484.

## D-478 slows down guesses per account

- Date: 2026-12-17
- Stage: 2
- Decision: After 5 failed attempts, the issuer delays each further attempt on that account, with a growing delay. No attempt locks the account. The first release has no limit per IP address.
- Rejected: A lockout, which lets anyone lock out others. A limit per IP address in the first release.
- Replaces: none

D-478 answers Q-493.

## D-479 accepts only logins that Konfidence starts

- Date: 2026-12-17
- Stage: 2
- Decision: The issuer accepts a single sign-on login only when it started that login itself. A SAML assertion MUST carry a valid signature.
- Rejected: Logins that the identity provider starts, which allow login CSRF.
- Replaces: none

D-479 answers Q-485.

## D-480 links single sign-on to an account by issuer and subject

- Date: 2026-12-17
- Stage: 2
- Decision: On the first login, the issuer stores the issuer and the subject of the identity provider. Later logins link by them. The e-mail address links only on that first login, and only within a verified domain (D-399).
- Rejected: A link by e-mail address on every login.
- Replaces: none

D-480 answers Q-486.

## D-481 reads groups from a configurable claim

- Date: 2026-12-17
- Stage: 2
- Decision: The name of the groups claim or attribute is a setting, `groups` by default. Above the group limit of Entra ID, the issuer logs a warning and grants no group roles.
- Rejected: A fixed claim name.
- Replaces: none

A later release fetches the groups from Entra ID in that case.
D-481 answers Q-487.

## D-482 gives kden an access token and a refresh token

- Date: 2026-12-17
- Stage: 2
- Decision: After `kden login`, `kden` holds an access token for one hour and a refresh token that ends with the session (D-391). Both live in the keychain of the system.
- Rejected: One long-lived token.
- Replaces: none

D-482 answers Q-488.

## D-483 exchanges issuer tokens of service accounts at the issuer

- Date: 2026-12-17
- Stage: 2
- Decision: A service account exchanges a token of a trusted issuer at the issuer, by RFC 8693. It gets a token of Konfidence for one hour. An API token works on every call without exchange.
- Rejected: Issuer tokens on every call.
- Replaces: none

Only the issuer then talks to outside token issuers.
D-483 answers Q-489.

## D-484 uses one token format for people, service accounts, and bridges

- Date: 2026-12-17
- Stage: 2
- Decision: Tokens for people and service accounts use the signed envelope of the bridge token (D-455). The core checks them with the public keys of the issuer.
- Rejected: A JWT for people and an envelope for bridges.
- Replaces: none

D-484 answers Q-490.

## D-485 defines the signed statement of a person

- Date: 2026-12-17
- Stage: 2
- Decision: A statement holds the person, the action, the object digest, the time, and the last second factor. A statement key of its own signs it.
- Rejected: Statements signed with the token key.
- Replaces: none

D-079 gives each purpose its own key.
D-485 answers Q-492 and completes D-129.

## D-486 lets a superadmin invite another superadmin

- Date: 2026-12-17
- Stage: 2
- Decision: A superadmin MAY invite another superadmin. The setup link of the Helm install lives 24 hours and works once.
- Rejected: One superadmin per installation.
- Replaces: none

D-486 answers Q-494.

## D-487 sends invites and reset links through the notifier

- Date: 2026-12-17
- Stage: 2
- Decision: The notifier delivers invites and reset links by e-mail. Without a mail server, the sender passes the link on (D-394).
- Rejected: Mail delivery inside the issuer.
- Replaces: none

The e-mail delivery spec fixes the mails.
D-487 answers Q-495.

## D-488 keeps the token keys of the issuer outside its process

- Date: 2026-12-17
- Stage: 2
- Decision: The issuer holds no private key. It asks the keyring for each signature of a token or a statement, or the KMS when one is configured.
- Rejected: Token keys inside the issuer, which parses SAML and OIDC from outside.
- Replaces: none

D-488 keeps the rule of D-079 for the issuer and costs one internal call per signature.
The design owner accepted D-488 for now on 2026-12-17 and may revisit it.
D-488 answers Q-491.

## D-489 hashes passwords with Argon2id and a pepper

- Date: 2026-12-17
- Stage: 2
- Decision: The issuer hashes a password with Argon2id at 64 MiB, 3 passes, and 4 lanes. The salt has 16 bytes, and the output 32 bytes. The keyring then applies HMAC-SHA-256 with a pepper key of 256 bits. A password has 15 to 128 characters, meets no composition rule, and must miss an offline blocklist.
- Rejected: The OWASP minimum of 19 MiB. A minimum of 12 characters. A breach check through an outside service.
- Replaces: none

The parameters follow the second recommendation of RFC 9106, section 4.
The length rules follow NIST SP 800-63B-4, section 3.1.1.2.
The stored hash names its parameters and the pepper key, so a login rehashes after a change.
A limit on parallel hashing keeps 64 MiB per login from exhausting memory.
No authority sees a quantum threat to password hashing, so post-quantum guidance changes nothing here.
Argon2id is not FIPS-approved, which D-353 allows.
D-489 answers Q-480.

## D-490 gives the scanner and the builder a spec each

- Date: 2026-12-17
- Stage: 3
- Decision: The scanner and the builder each get a spec of their own.
- Rejected: One spec for both.
- Replaces: none

D-490 answers Q-498.

## D-491 takes charts from Git, OCI, and HTTP, and reads OCM descriptors there

- Date: 2026-12-17
- Stage: 3
- Decision: A chart comes from Git, from an OCI registry, or over HTTP. Each of the three can also hold an OCM component descriptor as the source.
- Rejected: none discussed
- Replaces: none

D-491 covers sources only. A bundle stays a set of plain OCI artifacts (D-109).
HTTP means a Helm repository with an `index.yaml`, or a direct link to a chart archive.
D-491 answers Q-501 and Q-530, and raises Q-529.

## D-492 builds only the newest of several commits

- Date: 2026-12-17
- Stage: 3
- Decision: If several commits arrive between two scans, only the newest one gets a release.
- Rejected: A release for each commit.
- Replaces: none

The UI draft `app-settings-repositories.png` still promises a release from every commit.
D-492 answers Q-505.

## D-493 accepts that a bundle misses images of ring or landscape values

- Date: 2026-12-17
- Stage: 3
- Decision: The builder renders with the values of the sources, the project, and the application. A bundle misses an image that only a value of a ring or a landscape enables, and Konfidence accepts that.
- Rejected: none discussed
- Replaces: none

D-493 extends D-145, which already treats a changed image value as user error.
D-493 answers Q-520.

## D-494 drops the fast lane

- Date: 2026-12-17
- Stage: 7
- Decision: Konfidence builds no fast lane. Every landscape receives signed bundles only.
- Rejected: A fast lane that skips the bundle signature.
- Replaces: D-056

Automatic promotion after a build stays (D-055).
D-494 withdraws R-035 and answers Q-528.
The UI draft `app-settings-new-releases.png` still shows unsigned releases.

## D-495 numbers a build at its start and hashes the release after the images are pinned

- Date: 2026-12-17
- Stage: 3
- Decision: The core gives a build its release number when the build starts. The release hash follows once the builder has pinned charts and images.
- Rejected: A number at the end of a build, because an older commit that finishes last would look newer (D-377).
- Replaces: none

A build that fails leaves a gap in the numbers.
The release exists once its manifest is signed.
If a release with the same hash exists, the build ends and points to it.
The example `BuildRelease` in the jobs spec then carries a build ID.
D-495 answers Q-515.

## D-496 starts a release automatically from Git only

- Date: 2026-12-17
- Stage: 3
- Decision: Only a change of manifests or values in Git starts a release automatically. An edit of values in Konfidence starts none. A user starts a release on demand to roll that edit out.
- Rejected: A release for every edit of project, application, or ring values.
- Replaces: D-032, for configuration changes in Konfidence

The design owner called this suboptimal, but enough for now.
D-511 replaces the release on demand with a values rollout.
D-496 answers Q-517.

## D-497 puts image digests into the release hash

- Date: 2026-12-17
- Stage: 3
- Decision: The digests of the pinned images are part of the release hash. A build after a moved tag, such as `latest`, gives a new release.
- Rejected: A hash that ignores images, because the new image would never ship.
- Replaces: none

D-497 extends D-032 and answers Q-518.

## D-498 takes charts, images, and digests from an OCM component

- Date: 2026-12-17
- Stage: 3
- Decision: Konfidence takes charts, images, and their digests from an OCM component. It does not verify the component signature for now. If the source is a descriptor in Git, the builder builds the component.
- Rejected: Charts only.
- Replaces: none

Q-532 and Q-533 ask how far that build goes.
D-498 answers Q-529.

## D-499 builds an OCM component without building images

- Date: 2026-12-17
- Stage: 3
- Decision: The builder accepts charts, files, and registry images as inputs of an OCM component. A Docker input or a reference to another component fails the build with a clear message. The component only fills the bundle, and Konfidence publishes it nowhere.
- Rejected: Container image builds in Konfidence.
- Replaces: none

D-499 answers Q-532.

## D-500 lets the digest of an OCM component win

- Date: 2026-12-17
- Stage: 3
- Decision: An OCM component may pin an image that the render also finds. Then the digest of the component wins.
- Rejected: The digest that the registry serves at build time.
- Replaces: none

D-500 answers Q-533.

## D-501 follows a branch or a tag pattern

- Date: 2026-12-17
- Stage: 3
- Decision: A source follows either one branch or one tag pattern, and the user configures which.
- Rejected: A source that follows both.
- Replaces: none

D-501 answers Q-503.

## D-502 starts a release only for a change in the configured paths

- Date: 2026-12-17
- Stage: 3
- Decision: A commit starts a release only if it changes a configured path of the application. With several repositories, a change in any of them starts a release with the newest commit of each. An application whose own content did not change gets no release.
- Rejected: A release for every commit of the repository.
- Replaces: D-032, for commits as build inputs

The design owner asked for this deduplication as an ideal.
The design derives one consequence: the release hash covers the content of the configured paths instead of the commit ID.
With commit IDs, two commits with equal content would never match.
D-502 answers Q-504 and Q-507.

## D-503 treats a webhook of GitHub as a request to scan

- Date: 2026-12-17
- Stage: 3
- Decision: The first release receives webhooks of GitHub only. A webhook triggers a scan of its repository, and Konfidence trusts nothing else in it. The keyring checks its signature.
- Rejected: A webhook whose content starts a build.
- Replaces: none

The core stores the webhook secret as ciphertext and cannot decrypt it (D-079).
D-503 answers Q-511 to Q-513.

## D-504 supports GitHub only in the first release

- Date: 2026-12-17
- Stage: 3
- Decision: The first release reads Git from GitHub only. It supports an HTTPS token, an SSH key, and a GitHub App. Konfidence ships the SSH host keys of GitHub.
- Rejected: Other Git hosts in the first release.
- Replaces: D-018, for the Git host

The scan every 3 min of D-018 stays.
D-504 answers Q-499 and Q-500.

## D-505 treats a force push as a normal change

- Date: 2026-12-17
- Stage: 3
- Decision: After a force push, the new tip of the branch counts as a normal change. Releases of removed commits keep working from the store.
- Rejected: none discussed
- Replaces: none

D-505 answers Q-506.

## D-506 gives an application exactly one chart

- Date: 2026-12-17
- Stage: 3
- Decision: An application has one chart. Several charts are several applications, and dependencies order them (D-418). If an OCM component holds several charts, the user picks one for each application.
- Rejected: Several charts in one application.
- Replaces: none

A slot names one Helm release (D-368).
D-506 answers Q-502.

## D-507 prefers Chart.lock and pins a range itself without one

- Date: 2026-12-17
- Stage: 3
- Decision: The builder uses `Chart.lock` if the chart has one. Otherwise it takes the newest version that matches the range and records the digest.
- Rejected: A build that fails without `Chart.lock`.
- Replaces: none

The digest is part of the release hash (D-032).
D-507 answers Q-516.

## D-508 lets a user create a release by hand

- Date: 2026-12-17
- Stage: 3
- Decision: A user creates a release on demand with the permission `release.create`. Every built-in role that holds `promotion.start` holds it too.
- Rejected: none discussed
- Replaces: none

D-508 extends the table of D-448.
D-508 answers Q-519.

## D-509 ingests images from image fields only

- Date: 2026-12-17
- Stage: 3
- Decision: The builder takes images only from the image fields of the rendered chart and from an OCM component (D-498). The landscape operator makes sure that the landscape reaches every other image.
- Rejected: A list of extra images that the user keeps.
- Replaces: none

An image in a command argument is such a case.
D-509 answers Q-522.

## D-510 copies every platform of an image

- Date: 2026-12-17
- Stage: 3
- Decision: A bundle holds every platform that an image was published with.
- Rejected: A choice of platforms, because a removed platform changes the digest of the image index.
- Replaces: none

D-510 answers Q-523.

## D-511 rolls an edit of values out without a new release

- Date: 2026-12-17
- Stage: 7
- Decision: An edit of values in Konfidence starts a values rollout. That promotion keeps the release of each landscape and changes only its values. It passes the rings, gates, and approvals of the application. It skips every landscape whose merged values stay the same.
- Rejected: A copy of the values in each release. An undone edit would recreate an old hash and look like a downgrade. An edit that reaches all landscapes at once, because no ring stops a bad value. Separate revisions of values, because two things would move through the same rings.
- Replaces: D-126. Also D-496, for the release on demand

The design owner accepted the recommendation of a review by an agent.
Project, application, ring, group, and landscape values stay out of the release hash.
Their effect on images stays in it (D-497).
Each affected application gets a values rollout of its own, because each has its own graph (D-418).
A ring without a changed landscape counts as completed (D-097).
An edit on one large ring reaches all its landscapes at once. Waves are the only unit of concurrency (D-039).
D-511 answers Q-531.

## D-512 starts a values rollout when the user saves

- Date: 2026-12-17
- Stage: 7
- Decision: Saving starts the values rollout at once. One save MAY hold several edits, and the user sees the diff and the affected landscapes first.
- Rejected: Drafts, because saved and running values drift apart.
- Replaces: none

The values rollout freezes the merged values of each landscape when it starts.

## D-513 orders values rollouts and promotions of one application

- Date: 2026-12-17
- Stage: 7
- Decision: A values rollout replaces a running promotion, takes over its release, and starts again at the first ring. A new release carries the newest saved values. It replaces a values rollout only in the slots that it writes.
- Rejected: A new release that stops the whole values rollout. Frequent releases that end at early rings (R-016) would then keep an edit from production.
- Replaces: D-011, for a values rollout that a new release meets

Approvals are collected again, because the content changed.

## D-514 keeps today's values when a release is rolled back

- Date: 2026-12-17
- Stage: 7
- Decision: A rollback of a release keeps the current values. The UI shows what changed since that release last ran. To undo an edit, a user saves the old values again.
- Rejected: A rollback that restores old values, because it would silently undo a later fix.
- Replaces: none

Undoing an edit skips soak times, as D-419 rules for a rollback.

## D-515 gives an urgent edit no way around approvals

- Date: 2026-12-17
- Stage: 7
- Decision: An edit for a single landscape passes the approvals of its ring and its landscape. An urgent case needs a lighter approval rule on that landscape.
- Rejected: An urgent edit that skips approvals.
- Replaces: none

D-515 belongs to the values rollout of D-511.

## D-516 asks for a new release when values change the images

- Date: 2026-12-17
- Stage: 3
- Decision: Before a values rollout starts, the builder renders the affected releases with the new project and application values. If the images differ from the release manifest, Konfidence asks for a new release instead.
- Rejected: A check for ring, group, and landscape values.
- Replaces: none

D-145 and D-493 still treat those levels as user error.

## D-517 logs the values digest of each landscape with a promotion

- Date: 2026-12-17
- Stage: 6
- Decision: The log entry of a promotion includes the values digest of each landscape. The signer checks it before it signs an intent.
- Rejected: A log entry without values, because a compromised core could then swap values under a valid promotion.
- Replaces: none

D-517 extends D-114 and D-422.
The intent already carries the values digest and the promotion ID.

## D-518 keeps every release that still runs

- Date: 2026-12-17
- Stage: 4
- Decision: The store keeps the newest releases up to the count of D-360. It also keeps every release that a slot names.
- Rejected: A fixed count alone, because the release in production can be older than the newest 10.
- Replaces: D-149 and D-360, for releases that still run

A values rollout needs the bundle of each release that runs (D-511).

## D-519 sweeps for due repositories every minute

- Date: 2026-12-17
- Stage: 3
- Decision: One periodic job runs every minute and finds the repositories without a scan in the last 3 min. It starts one scan job for each.
- Rejected: One schedule per repository, which D-269 does not allow.
- Replaces: none

D-519 answers Q-508.

## D-520 scans a shared repository once per project

- Date: 2026-12-17
- Stage: 3
- Decision: Konfidence scans a repository once per project, however many applications of that project use it. Each project scans on its own.
- Rejected: One scan across projects, because projects use different credentials.
- Replaces: none

D-520 answers Q-509.

## D-521 backs off from a failing repository

- Date: 2026-12-17
- Stage: 3
- Decision: After 3 failed scans in a row, Konfidence scans the repository less often, down to once per hour. The UI shows the error, and the notifier tells the project. A webhook or a scan by hand retries at once.
- Rejected: none discussed
- Replaces: none

D-521 answers Q-510.

## D-522 hands the scanner its Git credential per job

- Date: 2026-12-17
- Stage: 3
- Decision: The scanner gets its Git credential from the keyring for each job and stores none.
- Rejected: none discussed
- Replaces: none

D-522 extends D-082 and D-152 to the scanner, and answers Q-514.

## D-523 lets `values.edit` cover every value level

- Date: 2026-12-17
- Stage: 2
- Decision: Whoever holds `values.edit` on an application edits its values on every level: project, application, ring, landscape group, and landscape.
- Rejected: A permission per level.
- Replaces: D-448, for the scope of `values.edit`

The rings and approvals of the values rollout protect the landscapes (D-511).
D-523 answers Q-534.

## D-524 sets the Kubernetes version of the render per application

- Date: 2026-12-17
- Stage: 3
- Decision: An application has a setting for the Kubernetes version that the builder assumes. The default is a recent version.
- Rejected: none discussed
- Replaces: none

D-524 answers Q-521.

## D-525 reads Git through shallow clones

- Date: 2026-12-17
- Stage: 3
- Decision: The scanner and the builder make shallow clones only. The size limits for repositories, charts, and images are configurable.
- Rejected: Full clones.
- Replaces: none

D-525 answers Q-524 in part. The default limits wait for research on Argo CD.

## D-526 retries only build errors that can pass

- Date: 2026-12-17
- Stage: 3
- Decision: A build retries after a network error, a timeout, or a rate limit of a registry. It gives up at once on a broken chart, a missing image, denied access, or an exceeded size limit.
- Rejected: none discussed
- Replaces: none

D-526 applies D-240 and D-242, and answers Q-526.

## D-527 lets the signer check the digests of a build

- Date: 2026-12-17
- Stage: 3
- Decision: Before it signs, the signer recomputes the digests of the chart and the release manifest from the store. It also checks that both belong to the build. It downloads no image, because the manifest pins each digest.
- Rejected: A signer that downloads every image.
- Replaces: none

D-527 answers Q-527.

## D-528 connects compliance scanners through a webhook and a gate

- Date: 2026-12-17
- Stage: 7
- Decision: The event "bundle done" starts a compliance scanner outside Konfidence, such as Trivy. The scanner checks the image digests of the release manifest. It sets a gate with its result and a link to the report. Each ring decides whether that gate is mandatory or only warns.
- Rejected: A scanner that ships with Konfidence. A result that expires, for now.
- Replaces: none

One result counts for every ring, because every ring gets the same digests.
A values rollout needs no new scan, because the images stay the same (D-511, D-516).
The scanner pulls the images from their source registry with its own login. It may instead download the release archive from Konfidence.
D-528 applies D-051 and R-040, and answers Q-535.

## D-529 lists refs first and fetches one commit only on a change

- Date: 2026-12-17
- Stage: 3
- Decision: A scan lists the refs of the repository. Only if the followed commit changed, it fetches that one commit with depth 1 and without file contents. It compares the Git object IDs of the configured paths and deletes the clone afterwards.
- Rejected: Clones that stay between scans, because Argo CD reports stale locks and failed recovery for them.
- Replaces: none

D-529 refines D-525 and D-502.

## D-530 sets the default limits of ingest

- Date: 2026-12-17
- Stage: 3
- Decision: A fetch reads at most 500 MB per repository. The configured paths of an application hold at most 10 MB. A chart holds at most 20 MiB, and an image 10 GiB. Listing refs may take 15 s, and a fetch 60 s. A worker runs 10 fetches at once. Every limit is configurable.
- Rejected: none discussed
- Replaces: none

Argo CD has no limit on the size of a clone.
The numbers are starting values without a measurement.
D-530 answers Q-524.

## D-531 supports no Git submodules and no Git LFS at first

- Date: 2026-12-17
- Stage: 3
- Decision: The first release supports neither submodules nor LFS. A configured path that needs one of them fails with a clear message.
- Rejected: Support in the first release, because both fetch more than the shallow clone.
- Replaces: none

D-531 limits D-525.

## D-532 renders each chart in a sandboxed process of its own

- Date: 2026-12-17
- Stage: 3
- Decision: The worker fetches sources, pins digests, and uploads. A new child process renders each chart with Helm as a Go library. The child gets the chart through stdin and has no credentials, no network, and no file access. Landlock and seccomp enforce that, and the worker kills the child at its time or memory limit.
- Rejected: The `helm` command, which also loads plugins and local configuration. Rendering inside the worker.
- Replaces: none

A chart directory can hold symlinks that Helm follows anywhere.
The worker treats every output of the child as untrusted.
gVisor stays an option for stricter installations.
A kernel exploit still reaches the credentials of the worker.
D-532 answers Q-525.

## D-533 refuses to start a builder without its sandbox

- Date: 2026-12-17
- Stage: 3
- Decision: The builder refuses to start if the kernel cannot enforce the sandbox. It needs Linux 6.2 or newer. A development flag allows rendering without the sandbox, and `task dev` sets it, because the developers use macOS.
- Rejected: A silent fallback to an unsandboxed render.
- Replaces: none

macOS has neither Landlock nor seccomp.

## D-534 gives each area of the public API its own package

- Date: 2026-12-17
- Stage: 4
- Decision: Each area of the public API has its own protobuf package, such as `konfidence.project.v1alpha1`. Services carry the name `<Resource>Service`.
- Rejected: One package for the whole public API.
- Replaces: none

## D-535 follows a light form of the Google API guidelines

- Date: 2026-12-17
- Stage: 4
- Decision: Resources use the standard methods Get, List, Create, Update, and Delete. Other actions are named methods, such as `StartPromotion`. Every resource sits below its organisation.
- Rejected: Free-form methods per service. The full set of the Google guidelines.
- Replaces: none

## D-536 prefixes every ID with its type

- Date: 2026-12-17
- Stage: 4
- Decision: An ID of the public API is a type prefix plus the base32 form of the UUIDv7, such as `prj_01jf…`. The API takes IDs only. The UI resolves the slug of an organisation through one call.
- Rejected: Bare UUIDs. Slugs inside the API.
- Replaces: none

D-302 keeps UUIDv7 as the key of every row.

## D-537 pages lists by token and reports the total

- Date: 2026-12-17
- Stage: 4
- Decision: A list takes an opaque `page_token` and a `page_size` of 50 by default and 1000 at most. Each response carries `total_size`, which tables of the UI need.
- Rejected: Lists without a total.
- Replaces: none

## D-538 updates through field masks and an etag

- Date: 2026-12-17
- Stage: 4
- Decision: An update names its fields through a field mask. It carries the `etag` that the read returned, built from the row version. A stale etag ends in `aborted`.
- Rejected: Updates that replace the whole resource.
- Replaces: none

D-538 builds on D-320.

## D-539 reports errors through codes and stable reasons

- Date: 2026-12-17
- Stage: 4
- Decision: An error carries a Connect code and an `ErrorInfo` detail. Its `reason`, such as `SSO_NEEDS_ADMIN`, is part of the contract. Invalid input adds a `BadRequest` detail with field violations.
- Rejected: Error messages as the only detail.
- Replaces: none

## D-540 validates input through protovalidate

- Date: 2026-12-17
- Stage: 4
- Decision: The schema states input rules through `buf.validate`. The core checks them in an interceptor. The UI checks the same rules in its forms through `protovalidate-es`.
- Rejected: Checks written by hand in each handler.
- Replaces: none

## D-541 makes create and start calls safe to retry

- Date: 2026-12-17
- Stage: 4
- Decision: Every call that creates or starts something takes a `request_id`. A retry with the same ID returns the first result and creates nothing new.
- Rejected: Retries that create duplicates.
- Replaces: none

Terraform and CI systems retry calls, so they need this.

## D-542 lets the UI poll for changes in the first release

- Date: 2026-12-17
- Stage: 4
- Decision: The UI refreshes running work every 5 s through TanStack Query. Streaming calls for live changes come later.
- Rejected: Streaming calls in the first release.
- Replaces: none

## D-543 puts REST paths below /api/

- Date: 2026-12-17
- Stage: 4
- Decision: REST paths start with `/api/<version>/organisations/{organisation}/`, such as `/api/v1alpha1/…`.
- Rejected: REST paths without a common prefix.
- Replaces: none

One prefix lets the core tell API paths from paths of the UI (D-469).

## D-544 publishes an OpenAPI description

- Date: 2026-12-17
- Stage: 4
- Decision: `protoc-gen-connect-openapi` generates the OpenAPI description of the REST paths, and the core serves it.
- Rejected: An OpenAPI description written by hand.
- Replaces: none

## D-545 sets no rate limits on the public API

- Date: 2026-12-17
- Stage: 4
- Decision: The first release limits no rate and sets no quota on the public API.
- Rejected: Limits per organisation or per service account.
- Replaces: none

## D-546 supports clients three minor versions back

- Date: 2026-12-17
- Stage: 4
- Decision: The core serves `kden`, the Terraform provider, and other clients up to three minor versions older than itself.
- Rejected: Clients that must match the core.
- Replaces: none

D-546 extends D-128 from bridges to every client of the public API.

## D-547 removes a stable element only after three minor versions

- Date: 2026-12-17
- Stage: 4
- Decision: A stable package marks an element as deprecated, keeps it for three minor versions, and only then removes it. `buf breaking` blocks a faster removal.
- Rejected: Removals within a minor version.
- Replaces: none

## D-548 versions packages apart from the product

- Date: 2026-12-17
- Stage: 4
- Decision: The version of a package states the stability of its contract. It does not follow the version of the product.
- Rejected: Package versions that follow product releases.
- Replaces: none

## D-549 lists every internal service in one spec

- Date: 2026-12-17
- Stage: 4
- Decision: One internal API spec lists every internal service and its callers. The jobs spec keeps the hand-off of jobs.
- Rejected: Internal services spread across component specs.
- Replaces: none

## D-550 keeps internal APIs compatible across one minor version

- Date: 2026-12-17
- Stage: 4
- Decision: Internal APIs stay compatible across one minor version, for rolling upgrades in split mode.
- Rejected: The window of three minor versions of the public API.
- Replaces: none

Every component ships in one binary (D-070), so a longer window serves nobody.

## D-551 tests only rules that cross the whole API

- Date: 2026-12-17
- Stage: 4
- Decision: The public API spec tests stable pages under changing data, stale updates, and retried creates. It also tests equal answers over REST and Connect, and a client three minor versions old. Each feature keeps its tests in its own spec.
- Rejected: Tests per RPC in the API spec.
- Replaces: none

## D-552 versions internal packages as stable

- Date: 2026-12-17
- Stage: 4
- Decision: Internal packages use a stable version, such as `konfidence.internal.builder.v1`. `buf breaking` then guards the window of D-550.
- Rejected: Internal packages in `v1alpha1`, which `buf breaking` skips (D-261).
- Replaces: none

D-552 answers Q-536.

## D-553 gives each calling component its own internal service

- Date: 2026-12-17
- Stage: 4
- Decision: The core serves one internal service per calling component, such as `BuilderService` for the builder. A component calls only its own service and `JobService`.
- Rejected: Internal services per area that several components share.
- Replaces: none

The access table of D-277 then maps each component to one service.
D-553 answers Q-537.

## D-554 lets only the issuer and the keyring answer the core

- Date: 2026-12-17
- Stage: 4
- Decision: The issuer and the keyring are the request-path components. The builder, the promoter, the signer, the notifier, and the scanner take jobs.
- Rejected: A synchronous signer.
- Replaces: none

D-554 answers Q-538.

## D-555 completes a job with a result on the service of its component

- Date: 2026-12-17
- Stage: 4
- Decision: A job with a result completes through a method of the service of its component, such as `BuilderService.CompleteBuild`. That method writes the result and completes the job in one transaction. `JobService.Complete` serves outcomes without a result.
- Rejected: A result call apart from the completion, which can land without it.
- Replaces: none

The method takes the lease token, so the fence of the jobs spec still holds.
D-555 answers Q-539.

## D-556 fixes the calls of the keyring

- Date: 2026-12-17
- Stage: 4
- Decision: The keyring serves `Sign` by key purpose and tenant, `Hmac`, `Decrypt` for stored credentials, and `PublicKeys`.
- Rejected: A keyring that hands out private keys.
- Replaces: none

D-556 answers Q-540.

## D-557 gives a call to a request-path component 5 seconds

- Date: 2026-12-17
- Stage: 4
- Decision: A call from the core to the issuer or the keyring has a deadline of 5 s. The core does not retry it. The original caller retries.
- Rejected: Retries inside the core, which stack on retries of the caller.
- Replaces: none

D-557 answers Q-541.

## D-558 uses the error rules of the public API inside

- Date: 2026-12-17
- Stage: 4
- Decision: Internal errors use the codes and reasons of the public API (D-539).
- Rejected: A second error scheme.
- Replaces: none

D-558 answers Q-542.

## D-559 keeps the access table in the internal API spec

- Date: 2026-12-17
- Stage: 4
- Decision: The internal API spec holds the access table of D-277. The code mirrors it, and review keeps both equal.
- Rejected: A table that only the code holds.
- Replaces: none

D-559 answers Q-543.

## D-560 tests the access table and the upgrade window

- Date: 2026-12-17
- Stage: 4
- Decision: The internal API spec tests two outcomes. A call outside the access table gets `permission_denied`. A component one minor version older works during a rolling upgrade.
- Rejected: Tests per internal method.
- Replaces: none

D-560 answers Q-544.

## D-561 delivers each feature slice through one skill

- Date: 2026-12-17
- Stage: 4
- Decision: Each feature slice runs six steps, from a spec gate to a pull request. The skill `.claude/skills/feature-delivery/` holds the steps.
- Rejected: A skill in the home folder of one person, because every session and contributor needs the same steps.
- Replaces: none

## D-562 gives the operator two sign-offs per slice

- Date: 2026-12-17
- Stage: 4
- Decision: The operator signs off the reviewed plan before the build. The operator decides the final findings before the pull request.
- Rejected: A sign-off after every step. A build without a signed-off plan.
- Replaces: none

## D-563 merges each slice by rebase into v2

- Date: 2026-12-17
- Stage: 4
- Decision: A slice lives on `feat/<slice>`, branched from `v2` in the checkout where the operator starts the session. The operator merges by rebase after CI passes.
- Rejected: A worktree per slice. Squash merges, because they fold separate logical changes into one commit. Direct code commits to `v2`.
- Replaces: none

New specs and design records still go to `v2` directly.

## D-564 keeps each plan in docs/plans

- Date: 2026-12-17
- Stage: 4
- Decision: Each plan lives in `docs/plans/<NN>-<slice>.md`. The pull request of its slice commits it.
- Rejected: Plans in a scratch folder, because review then loses the contract of the slice.
- Replaces: none

## D-565 lets a feature workflow use up to 20 agents per pass

- Date: 2026-12-17
- Stage: 4
- Decision: A build workflow of a slice may use up to 20 agents per pass. It repeats its fix pass until the gate passes or the plan limit stops it.
- Rejected: The default of 10 agents and one pass, because a slice such as P4 needs more.
- Replaces: none

## D-566 starts with four slices in order

- Date: 2026-12-17
- Stage: 4
- Decision: P1 builds the core skeleton, and P2 the keyring and the superadmin setup. P3 builds the login, and P4 organisations, projects, and roles.
- Rejected: One slice for all four, because one plan and one review cannot cover it.
- Replaces: none

## D-567 ships TOTP with the first password login

- Date: 2026-12-17
- Stage: 2
- Decision: P2 and P3 ship TOTP together with the password. No flag allows a login with one factor.
- Rejected: A single-factor flag for development, because it tests a login that production refuses.
- Replaces: none

## D-568 shows the invite link until the notifier exists

- Date: 2026-12-17
- Stage: 2
- Decision: In P4, the inviting administrator copies the invite link from the UI. P5 adds the notifier, and D-487 applies from then on.
- Rejected: An SMTP notifier in P4, because it pulls the jobs broker into the slice.
- Replaces: none

## D-569 logs the superadmin setup link in local development

- Date: 2026-12-17
- Stage: 2
- Decision: In local development, the core logs the setup link to stderr at start while no superadmin exists. A Helm install keeps D-486.
- Rejected: none discussed
- Replaces: none

## D-570 reads the keyring keys from a file in local development

- Date: 2026-12-17
- Stage: 2
- Decision: In local development, the keyring reads its keys from a file. KMS and Vault follow in a later slice.
- Rejected: none discussed
- Replaces: none

## D-571 grants bindings at two scopes in P4

- Date: 2026-12-17
- Stage: 2
- Decision: P4 grants bindings at organisation and project scope only. Application and landscape scope follow with their resources.
- Rejected: All five scopes of D-432 in P4, because applications and landscapes do not exist yet.
- Replaces: none

## D-572 runs the first four slices in single-binary mode

- Date: 2026-12-17
- Stage: 4
- Decision: P1 to P4 run and test in single-binary mode only. A later slice tests split mode.
- Rejected: none discussed
- Replaces: none

## D-573 makes the setup state the first anonymous call

- Date: 2026-12-17
- Stage: 2
- Decision: P1 serves `konfidence.setup.v1alpha1.SetupService/GetSetupState` as `OPEN_ANONYMOUS`, also as `GET /api/v1alpha1/setup`.
- Rejected: A version call `GetInstallation`, because nobody needs it yet. A well-known document, because plain HTTP skips the Connect chain.
- Replaces: none

In P1 the call answers `SETUP_REQUIRED`, which holds because no superadmin can exist yet.
P2 adds the superadmin check and the other methods of the service.

## D-574 closes the setup service once a superadmin exists

- Date: 2026-12-17
- Stage: 2
- Decision: Every call of `SetupService` answers `not_found` once a superadmin exists, checked on each call.
- Rejected: Mounting the service only at start, because replicas then disagree until each restarts.
- Replaces: none

The UI reads `not_found` on `GetSetupState` as an installation that is set up.
The operator left the choice to the recommendation. The setup spec of P2 implements it.

## D-575 gives every public path of the core one owner

- Date: 2026-12-17
- Stage: 4
- Decision: `controlplane/core/SPEC.md` lists every path of the public port with its owner, and a path without a running owner answers 404.
- Rejected: Owners that claim paths in their own specs, because the UI catch-all could then answer an API path.
- Replaces: none

The core spec reserves the API, `/auth/`, `/.well-known/`, and `/mcp`.
The issuer spec defines the OIDC and MCP documents in P3. The setup spec defines the setup flow in P2.
The core spec also holds a full example of the configuration file.

## D-576 registers MCP clients through Client ID Metadata Documents

- Date: 2026-12-17
- Stage: 2
- Decision: The issuer accepts MCP clients through Client ID Metadata Documents and advertises no `registration_endpoint`.
- Rejected: Dynamic Client Registration of RFC 7591, because MCP deprecated it in protocol version 2026-07-28.
- Replaces: none

The MCP endpoint is `/mcp`, and its protected resource metadata of RFC 9728 lives at `/.well-known/oauth-protected-resource/mcp`.
A later slice builds the MCP server. An issue tracks it.

## D-577 proves the order of the request chain with a test service

- Date: 2026-12-17
- Stage: 4
- Decision: A test-only protobuf service of the core proves the chain order, and the binary never registers it.
- Rejected: Testing only a successful call in P1, because a wrong order then ships unnoticed until P2.
- Replaces: none

The service holds one validated field and one RPC per open kind.

## D-578 puts reasons of every area into konfidence.api.v1alpha1

- Date: 2026-12-17
- Stage: 4
- Decision: Reasons that no single area owns live in the enum `ApiErrorReason` of the package `konfidence.api.v1alpha1`.
- Rejected: A copy of each reason per area, because one cause then carries several names.
- Replaces: none

`STALE_ETAG`, `REQUEST_ID_REUSED`, and `CLIENT_TOO_OLD` belong there.
P1 adds `INVALID_REQUEST`, `UNAUTHENTICATED`, `PERMISSION_DENIED`, and `NOT_FOUND`.

## D-579 answers an anonymous call whatever credential it carries

- Date: 2026-12-17
- Stage: 2
- Decision: An `OPEN_ANONYMOUS` method answers even when the request carries an invalid or expired credential.
- Rejected: Refusing such a request, because a stale cookie would then block login discovery and the setup.
- Replaces: none

Before P3 builds sessions, authentication resolves every caller to anonymous.

## D-580 refuses to start with a public method that lacks an access rule

- Date: 2026-12-17
- Stage: 4
- Decision: The core stops at start when a public method has no access rule or has `OPEN_UNSPECIFIED`.
- Rejected: Relying on the lint alone, because a gap in the lint would open a method to everyone.
- Replaces: none

The interceptor also refuses a call of such a method.

## D-581 defers the protobuf lint of access rules

- Date: 2026-12-17
- Stage: 4
- Decision: The lint of access rules and of HTTP annotations follows in an issue, and D-580 guards P1 until then.
- Rejected: Building the lint in P1, because no linter of the toolchain checks protobuf options yet.
- Replaces: none

## D-582 commits a placeholder beside the ignored UI copy

- Date: 2026-12-17
- Stage: 4
- Decision: `webui` commits `dist/.gitkeep` and `placeholder/index.html`, git ignores `dist/*`, and the core serves `dist` when it holds an `index.html`.
- Rejected: A committed `dist/index.html` that `task web:build` overwrites, because every build would then change a tracked file.
- Replaces: none

The root `task build` runs `web:build` before the Go build, so the binary embeds the UI.

## D-583 runs migrations through konfidence schema migrate in development

- Date: 2026-12-17
- Stage: 4
- Decision: Air runs `konfidence schema migrate` before `konfidence run all`, and the core never migrates on start.
- Rejected: Migrating at start of the core in development only, because production then runs code that development never runs.
- Replaces: none

The database and layout specs still said `konfidence migrate`. D-234 and the commands spec name `schema migrate`.

## D-584 builds the database package without tables in P1

- Date: 2026-12-17
- Stage: 4
- Decision: P1 builds `Open`, `InTx`, `InReadTx`, `Migrate`, and `dbtest`, and P2 adds sqlc, the ownership test, the query tracer, and `ErrStale`.
- Rejected: The whole package in P1, because the ownership test and sqlc need a capability with tables.
- Replaces: none

The suite of `db` runs its own SQL, so it runs without the query tracer.

## D-585 gives Go tests their database through Task and CI services

- Date: 2026-12-17
- Stage: 4
- Decision: `task test` starts the Postgres of the checkout, and CI runs it as a GitHub Actions service.
- Rejected: A Postgres that each suite starts itself, because it adds a container per suite.
- Replaces: none

The service uses the image of `compose.yaml`, in the jobs of the control plane only.

Both hand the URL to the tests as `KONFIDENCE_TEST_DATABASE_URL`.

## D-586 commits konfidence.dev.yaml for task dev

- Date: 2026-12-17
- Stage: 4
- Decision: `konfidence.dev.yaml` at the repository root configures `task dev`, with ports from variables that Task derives from the checkout.
- Rejected: A configuration generated per checkout, because nobody can then read the file that runs.
- Replaces: none

D-586 closes the first open case of toolchain §16.

## D-587 lets the single binary serve TLS

- Date: 2026-12-17
- Stage: 4
- Decision: The single binary accepts certificates on all three ports, and P1 builds the server side of runtime §10.
- Rejected: Refusing every setting but `disabled` in single-binary mode, because an installation without an ingress needs TLS on the binary.
- Replaces: none

Network clients of the core and `Dial` follow with split mode, because the single binary makes no network hop.

## D-588 registers only the core in P1

- Date: 2026-12-17
- Stage: 4
- Decision: The registry of `cmd/konfidence` holds only `core` in P1, and each other component joins with its slice.
- Rejected: Empty services for every component, because they only block and prove nothing.
- Replaces: none

## D-589 builds the internal access table with the first internal service

- Date: 2026-12-17
- Stage: 4
- Decision: P1 opens the internal port without a service, and the keyring of P2 brings the access table.
- Rejected: An empty table in P1, because no call can show that it works.
- Replaces: none

## D-590 serves REST and OpenAPI from P1

- Date: 2026-12-17
- Stage: 4
- Decision: P1 serves REST through Vanguard and `/api/openapi.json`, generated by `protoc-gen-connect-openapi` v0.30.0.
- Rejected: Version v0.31.0, because it is younger than the 7 days of TC-03.
- Replaces: none

## D-591 keeps the P1 UI away from the API

- Date: 2026-12-17
- Stage: 4
- Decision: The UI of P1 calls no API.
- Rejected: A first page that calls `GetSetupState`, because it pulls connect-query and Lingui into P1.
- Replaces: none

Go tests prove the embedded UI, the forwarding to Vite, and the API call.

## D-592 writes specs in the checkout of v2

- Date: 2026-12-17
- Stage: 4
- Decision: Spec and design commits of a slice land in the checkout of `v2`, before the slice branch starts.
- Rejected: Committing specs on the slice branch, because D-563 sends them to `v2` directly.
- Replaces: none

## D-593 hands the core the mux of its public port

- Date: 2026-12-17
- Stage: 4
- Decision: `CoreEnv.Public` holds the mux of the public port, and the runtime mounts the public Connect server on it.
- Rejected: A second listener for REST and the UI, because D-468 puts them on one origin.
- Replaces: none

The runtime also exports `ValidateConfig`, `WriteDefaults`, and `LoadSection` for the commands that start no process.
The plan of P1 proposed it at gate A, because the core spec needs it.

## D-594 fixes the model of each role in a feature slice

- Date: 2026-12-17
- Stage: 4
- Decision: Fable orchestrates a slice, Opus writes tests and reviews, and Sonnet implements, fixes, and runs the gate.
- Rejected: Haiku for the gate and the test commit.
- Replaces: none

## D-595 answers questions of the build without the operator

- Date: 2026-12-17
- Stage: 4
- Decision: Between the two sign-offs, the orchestrator or one Opus agent answers a question, or it becomes an open question.
- Rejected: A build that waits for the operator on every question.
- Replaces: none

The operator sees every such answer at the final sign-off and can overturn it.
Sections 8 and 9 of the feature-delivery skill hold the rules.

## D-596 names internal errors without their cause

- Date: 2026-12-17
- Stage: 4
- Decision: An error without a reason reaches the client only as `internal` with `INTERNAL`. The core logs its cause.
- Rejected: Passing the text of the error on, because it can name a database, a user, or a query.
- Replaces: none

An unknown procedure answers `not_found`. Over gRPC, that is status 5 in an HTTP 200 answer.

## D-597 closes idle connections after two minutes

- Date: 2026-12-17
- Stage: 4
- Decision: Every port closes a connection that carries no call for 2 minutes.
- Rejected: No limit, because an anonymous client then holds connections until the process runs out of them.
- Replaces: none

A limit for slow request bodies stays open, because it must not end a stream.

## D-598 moves the keyring to P3

- Date: 2026-12-17
- Stage: 4
- Decision: The keyring, its key file, and the internal access table move from P2 to P3.
- Rejected: The keyring in P2, because a superadmin has only a passkey and nothing in P2 signs or applies a pepper.
- Replaces: D-566, D-570, and D-589 in part

P2 builds the superadmin setup only. The core serves no internal service in P2, so the access table has no caller either.

## D-599 applies TOTP to P3 only

- Date: 2026-12-17
- Stage: 2
- Decision: P2 ships no TOTP. Recovery codes belong only to accounts with a password.
- Rejected: Recovery codes for a superadmin, because they would be a second way in beside the passkey (D-393).
- Replaces: D-567 in part

## D-600 runs the passkey registration in the issuer

- Date: 2026-12-17
- Stage: 2
- Decision: The issuer creates the options of a passkey registration and verifies its response. The core calls it through an internal service of the issuer, and stores the challenge and the passkey.
- Rejected: The registration in the core, because two components would then implement passkeys.
- Replaces: D-588 in part

P2 therefore registers the issuer and builds `DefineRequestPath` and the in-process `Dial` of the runtime.
Network clients still wait for split mode (D-587).
The service holds no state and calls nothing, so the core calls it outside every transaction (D-300).

## D-601 gives the capability account every table of the setup

- Date: 2026-12-17
- Stage: 4
- Decision: `account` owns the tables `account`, `passkey`, `link`, and `passkey_challenge`. `setup` owns the service and the flow, and no table.
- Rejected: Links in `setup`, because invites and resets need the same links after the setup closed.
- Replaces: none

A migration drops the empty schema `setup`.

## D-602 names the public address in one top-level key

- Date: 2026-12-17
- Stage: 4
- Decision: The top-level key `publicURL` names the address of the installation. The runtime hands it to every component. Its host is the relying party ID, and its origin is the only origin that a passkey accepts.
- Rejected: A key in the core section, because the issuer needs it now and the notifier needs it for links in mails.
- Replaces: none

The URL uses `https`, or `http` with the host `localhost`. An IP address is refused, because WebAuthn Level 3 §5.1.3 refuses it.
The core and the issuer stop at start while the key is empty. `konfidence.dev.yaml` uses `http://localhost` and still listens on 127.0.0.1.

## D-603 keeps every setup link as a row of the database

- Date: 2026-12-17
- Stage: 2
- Decision: A setup link is a row that every replica accepts. `konfidence superadmin invite` creates one and prints it. With `core.setup.logLink`, each start of the core also creates and logs one while no superadmin exists.
- Rejected: One link per replica in a scaled installation. Reusing a link after a restart, because the core stores only its hash.
- Replaces: D-569 in part

`core.setup.logLink` is off by default, and only `konfidence.dev.yaml` turns it on.
A link lives 24 hours (D-486). Several links may be valid at once, and the first finished setup ends them all.
In P2, `superadmin invite` refuses once a superadmin exists.

## D-604 ends the setup on a page without a login

- Date: 2026-12-17
- Stage: 2
- Decision: After the setup, the UI says that the installation is set up. The setup creates no session. P3 adds the link to the login.
- Rejected: A session from the setup, because sessions arrive in P3.
- Replaces: none

## D-605 resets a superadmin through a link, like every other account

- Date: 2026-12-17
- Stage: 2
- Decision: A superadmin who lost the passkey gets a reset link and registers a new passkey on the same account. Another superadmin sends it, or `konfidence superadmin reset <email>` prints it.
- Rejected: Removing the account and running the setup again, because the account and its history would be lost.
- Replaces: none

A reset link lives 24 hours and works once, as in D-476. The setup stays closed. P3 builds the reset.

## D-606 carries the setup token in the URL fragment

- Date: 2026-12-17
- Stage: 2
- Decision: The setup page is `/setup#<token>`. It asks for a name and an e-mail address, then creates the passkey.
- Rejected: The token in the path or the query, because access logs and the `Referer` header would carry it.
- Replaces: D-591 in part

`/` leads to `/setup` while the setup is required. The page also covers a missing token, an invalid link, and a finished setup.
P2 adds TanStack Router and Form, connect-query, Lingui, React Aria, and Tailwind. The Figma tokens follow in P3.

## D-607 logs superadmins in on the same page as everyone

- Date: 2026-12-17
- Stage: 2
- Decision: The e-mail address of a superadmin is required, not verified, and unique among superadmins only. A superadmin logs in on `/login` with the passkey, which names the account without an address.
- Rejected: A login route for superadmins. One address for at most one account, because D-438 asks a person for two accounts.
- Replaces: none

The passkey of a superadmin carries a label that tells it apart from the passkey of a member.

## D-608 fixes the rules of a passkey registration

- Date: 2026-12-17
- Stage: 2
- Decision: A registration requires a discoverable credential and user verification, and requests no attestation. A challenge lives 5 minutes, works once, and lies in PostgreSQL.
- Rejected: Challenges in memory, because another replica may finish the registration.
- Replaces: none

## D-609 adds BeginSetup and FinishSetup

- Date: 2026-12-17
- Stage: 2
- Decision: `SetupService` gains `BeginSetup` and `FinishSetup`, both `OPEN_ANONYMOUS`, with the token in the body. WebAuthn options and responses travel as JSON strings. A wrong, used, or expired link answers `SETUP_LINK_INVALID`.
- Rejected: A reason per cause, because the remedy is the same: a new link.
- Replaces: none

Neither method takes a `request_id`. A retry after a success answers `SETUP_CLOSED`.

## D-610 lets the first finished setup win

- Date: 2026-12-17
- Stage: 2
- Decision: `FinishSetup` runs in a Serializable transaction. Of two setups at once, one creates the superadmin, and the other answers `SETUP_CLOSED`.
- Rejected: none discussed
- Replaces: none

## D-611 moves ErrStale to the first versioned update

- Date: 2026-12-17
- Stage: 4
- Decision: `ErrStale` follows with the first slice that updates a row from a version its caller read. P2 keeps sqlc, the ownership test, and the query tracer.
- Rejected: `ErrStale` in P2, because nothing there returns it.
- Replaces: D-584 in part

## D-612 proves the setup in a real browser

- Date: 2026-12-17
- Stage: 4
- Decision: Go tests with a virtual authenticator cover the API. One Playwright flow with the virtual authenticator of Chrome is the exit check, and CI runs it.
- Rejected: Go tests alone, because only a browser checks the relying party ID against the origin.
- Replaces: none

## D-613 builds P2 and its specs on one branch

- Date: 2026-12-17
- Stage: 4
- Decision: The specs, the plan, and the code of P2 live on `nirnanaaa/superadmin-feature`, started from `v2`.
- Rejected: Specs of P2 directly on `v2`.
- Replaces: D-563 and D-592 for P2

## D-614 generates internal packages outside a Go internal path

- Date: 2026-12-17
- Stage: 4
- Decision: The Go code of `konfidence.internal.<component>.v1` lives in `konfidence.cloud/api/konfidence/internalapi/<component>/v1`. The protobuf path and package stay.
- Rejected: The default path below `api/konfidence/internal/`, because Go then forbids the core and the issuer to import it.
- Replaces: none

An Opus agent proved it during the build of P2 (D-595). The internal API spec 0.2.1 holds the rule.

## D-615 gives the UI the schema of ErrorInfo through a template of its own

- Date: 2026-12-17
- Stage: 4
- Decision: `buf.gen.errordetails.yaml` generates `google/rpc/error_details.proto` for TypeScript only, at the commit of `buf.lock`.
- Rejected: A second input in `buf.gen.yaml`, because the Go and OpenAPI plugins would then run on it too.
- Replaces: none

An Opus agent proved it during the build of P2 (D-595).

## D-616 keeps one passkey challenge per setup link

- Date: 2026-12-17
- Stage: 4
- Decision: A unique constraint on `account.passkey_challenge.link_id` allows one challenge per link. `CreateChallenge` inserts or replaces it in one statement, with a new ID. Of two `BeginSetup` calls with one link at once, both succeed, the later commit wins, and its finish succeeds.
- Rejected: A delete followed by an insert under Read Committed, because two calls at once leave two challenges. A unique constraint with that pair, because the later call then fails.
- Replaces: none

Migration `00003` is not released yet, so the constraint goes into it in place. D-608 stays.

## D-617 leaves no live link and no other attempt after the setup

- Date: 2026-12-17
- Stage: 4
- Decision: `konfidence superadmin invite` and `core.setup.logLink` create a setup link in a Serializable transaction. `FinishSetup` deletes every challenge of every setup link in its own transaction.
- Rejected: Read Committed for a new link, because a link that commits beside a finishing setup outlives it. Deleting only the used challenge, because the names and addresses of other attempts then stay without a cleanup.
- Replaces: none

D-603 and D-610 stay.

## D-618 keeps the setup token out of the address bar

- Date: 2026-12-17
- Stage: 4
- Decision: The setup page reads the token once from the location of the router and keeps it in memory. It then replaces the history entry with `/setup` without a fragment. A reload needs the link again. The `setup link` line of a development start is the only log line with a token.
- Rejected: The token in the fragment for the whole visit, because the history and a shared screen show it.
- Replaces: none

D-606 stays. This entry adds to it.

## D-619 fits the test tools and the page rules of P2 to what they guard

- Date: 2026-12-17
- Stage: 4
- Decision: The query tracer collects violations and fails the spec at its end. It allows only `begin`, `commit`, and `rollback` as pgx v5 sends them, and it covers `InviteSuperadmin`. Runtimetest sets the caller on `Env.Core` once runtime §10 checks callers. Pages before login need no breadcrumbs. Web tests use helpers of their own instead of Testing Library.
- Rejected: A failure from the goroutine of the statement. It panics outside the spec and hangs the drain for 35 s. Every `SET` as an exception, because `db` sends none.
- Replaces: D-102 in part, for pages before login

The runtime refuses `listen` of a request-path section until split mode exists (runtime spec §8.1).

## D-620 builds the UI foundation in a slice before P3

- Date: 2026-12-17
- Stage: 8
- Decision: The slice `ui-foundation` brings the Figma tokens, the shared components, and both layouts. It also gives the setup page its final look. It takes plan number 03, and P3 takes 04.
- Rejected: The tokens inside P3, because the login would then wait for them.
- Replaces: D-606 in part, for the slice that adds the tokens

The slice lives on the branch `nirnanaaa/ui-skeleton`, and its specs land there too. D-563 and D-592 stay for every other slice.

## D-621 follows the theme of the system until a person chooses

- Date: 2026-12-17
- Stage: 8
- Decision: The UI offers System, Light, and Dark in the user menu, and System is the default. The browser keeps the choice in `localStorage`. The script `/theme.js` applies it before the first paint.
- Rejected: A choice on the pages before login. A choice stored with the account, because the login page knows no account. An inline script, because a later content security policy would have to allow it.
- Replaces: none

## D-622 generates the Tailwind theme from a committed export of the Figma variables

- Date: 2026-12-17
- Stage: 8
- Decision: `platforms/web/src/tokens/figma.json` holds the export of the variables and styles. `task web:tokens` writes `theme.css` from it. Each slice that changes the UI compares a fresh export with the file at gate B.
- Rejected: A theme file maintained by hand. A check against Figma in CI, because the account has no Enterprise plan.
- Replaces: none

D-622 completes D-404.

## D-623 ships the fonts with the binary

- Date: 2026-12-17
- Stage: 8
- Decision: The UI bundles Inter and Roboto Mono from the Fontsource packages. The build also ships the licence text of each font.
- Rejected: A font service, because the UI must work without outside requests. Font files in the repository, because they need a licence entry of their own.
- Replaces: none

## D-624 parses the UI with Babel for ESLint

- Date: 2026-12-17
- Stage: 8
- Decision: ESLint reads the UI through `@babel/eslint-parser`, and `tsc` of TypeScript 7 checks the types. Prettier breaks lines at 100 characters.
- Rejected: `typescript-eslint`, because version 8.76.0 accepts TypeScript only below 6.1. A second TypeScript for the linter.
- Replaces: none

D-624 completes D-406. A width of 100 leaves the existing tests unchanged.

## D-625 gives the pages before login one layout with a brand panel

- Date: 2026-12-17
- Stage: 8
- Decision: Setup and login share one layout: a brand panel with the logo, and the form beside it. Below 1024 px, the panel becomes a strip above the form. Every page works down to 320 px.
- Rejected: A centred card. A slogan on the panel. A theme choice on these pages.
- Replaces: none

## D-626 builds the app shell without a route

- Date: 2026-12-17
- Stage: 8
- Decision: The app shell holds the logo, breadcrumbs, navigation, Settings, and the user menu. No route renders it before P3. Its caller passes every entry, so it shows only pages that exist. Below 1024 px, a button opens the navigation.
- Rejected: A preview page. Search, a project switch, a health status, and an approval count without a feature behind them.
- Replaces: none

## D-627 hides in every login step whether an account exists

- Date: 2026-12-17
- Stage: 2
- Decision: A failed login shows one message, whatever failed. The wait after failed attempts counts per submitted address, whether or not an account exists.
- Rejected: A count per account, because an unknown address would then never wait.
- Replaces: D-478 in part, for what the count belongs to

## D-628 offers the passkey login as a button too

- Date: 2026-12-17
- Stage: 2
- Decision: The e-mail step shows a button that starts the passkey login, next to the passkey autofill.
- Rejected: Autofill alone. A superadmin has no password and would end at a password field that never works.
- Replaces: none

D-628 completes D-389 and D-607.

## D-629 keeps the Light colours below some contrast limits

- Date: 2026-12-17
- Stage: 8
- Decision: The Light values of the Figma file stay as they are. No check fails a build because of contrast.
- Rejected: Darker focus and field borders.
- Replaces: none

The focus ring reaches 2.64 on the sunken surface. The field border reaches 2.51 on the default surface. WCAG 2.2 AA asks for 3 in both cases.
White text on the teal accent reaches 3.04, and WCAG asks for 4.5.

## D-630 hides the existence of an account in the response time

- Date: 2026-12-17
- Stage: 2
- Decision: A password login does the same hashing work for every address. Without an account or a password, the issuer hashes against a fixed dummy hash.
- Rejected: A fixed delay for each answer, because load still changes the time. No rule, because one request per address would then reveal its accounts.
- Replaces: none

D-630 completes D-627.

## D-631 counts failed logins per normalised address and forgets them

- Date: 2026-12-17
- Stage: 2
- Decision: The count belongs to the normalised address that the account lookup uses. The core stores a keyed hash of that address. The count expires 24 hours after the last failed attempt.
- Rejected: A count per spelling, because each spelling would get free attempts. A count without an expiry, because anyone could fill the store with addresses.
- Replaces: none

D-631 completes D-627.

## D-632 logs the first superadmin in at the end of the setup

- Date: 2026-12-17
- Stage: 2
- Decision: A finished setup creates a session, and the browser opens `/admin/organisations`. An old setup link shows that the installation is set up, with a button to the login.
- Rejected: A second passkey dialog right after the first one. D-604 refused a session only because none existed yet.
- Replaces: D-604

## D-633 splits P3 and P4 by the person who uses them

- Date: 2026-12-17
- Stage: 4
- Decision: P3 builds what a superadmin does: passkey login, logout, passkey reset, organisations, settings, and the invite link. P4 builds what an administrator does: the invite, the login with password and TOTP, projects, and roles.
- Rejected: The password login in P3, because only an invite creates an account with a password.
- Replaces: D-566, D-567, and D-599 in part, for the slice that builds each item

The administrator creates projects and grants roles in P4. A superadmin reaches nothing inside an organisation (D-393, D-438).

## D-634 moves the keyring to P4

- Date: 2026-12-17
- Stage: 4
- Decision: The keyring, its key file, and the internal access table move from P3 to P4.
- Rejected: The keyring in P3. A passkey login needs no pepper, and its session is an opaque cookie, so nothing in P3 signs.
- Replaces: D-598 in part

## D-635 starts an installation without a wizard

- Date: 2026-12-17
- Stage: 8
- Decision: Each step after the setup is a normal page. Its empty state names the next action. The drafts live on the Figma page "Drafts · first run 2026-12".
- Rejected: A wizard, because a person who stops halfway would lose their place.
- Replaces: D-084 in part, for the page of these drafts

## D-636 gives a superadmin who runs an organisation a second account through the invite

- Date: 2026-12-17
- Stage: 2
- Decision: A superadmin who is also the first administrator opens the invite link and creates a second account. The invite page says that the new login ends the superadmin session in this browser.
- Rejected: A shortcut that turns the superadmin into an administrator.
- Replaces: none

D-636 completes D-438.

## D-637 keeps the address of an organisation forever

- Date: 2026-12-17
- Stage: 8
- Decision: The slug of an organisation never changes, and the form that creates it says so. The core refuses the reserved slugs `admin`, `api`, `assets`, `auth`, `invite`, `licenses`, `login`, `mcp`, `reset`, and `setup`.
- Rejected: A slug with an ID, because every URL would grow by 27 characters. An editable slug, because old links would break.
- Replaces: none

D-637 completes D-402. A new path at the root needs a reserved slug first.

## D-638 puts the name and the ID of a resource into its URL

- Date: 2026-12-17
- Stage: 8
- Decision: Below the organisation, a URL names a resource by its name and its ID, such as `/northwind-telecom/projects/payments-01jf…`. The ID finds the resource. It is the base32 form of D-536 without the type prefix.
- Rejected: Unique names, because a rename would break links. The ID alone, because nobody can read it.
- Replaces: none

Two projects of one organisation may share a name.

## D-639 checks the access before a deep link reveals anything

- Date: 2026-12-17
- Stage: 2
- Decision: The URL alone names the organisation of a page. A URL with an old name redirects to the current one, and only after the access check. A resource of another organisation than the one in the URL answers like a missing one.
- Rejected: The last used organisation as the context. A redirect before the check, because it would reveal the current name.
- Replaces: none

Without a session, the link opens the login of that organisation first and then returns to the page.

## D-640 gives superadmins a navigation of their own

- Date: 2026-12-17
- Stage: 8
- Decision: A superadmin sees the group "Installation" with "Organisations", and "Settings" at the bottom. An administrator sees "Projects" in the group "Deliver" until applications exist.
- Rejected: The group "Deliver" for a superadmin, because a superadmin delivers nothing.
- Replaces: D-083 in part, for superadmins

## D-641 shows no usage of an organisation yet

- Date: 2026-12-17
- Stage: 8
- Decision: The list of organisations shows the name, the administrators, and the status. The usage follows once the installation has something to count.
- Rejected: A column without a defined number.
- Replaces: D-393 in part

## D-642 lets a second setup wait for the commit of the first

- Date: 2026-12-17
- Stage: 4
- Decision: `FinishSetup` and `CreateLink` take one advisory lock of PostgreSQL before any other statement of their transaction. A second setup then waits until the first is visible, and its retry answers `SETUP_CLOSED`.
- Rejected: More retries or longer waits, because a slow commit can outlast any fixed number. The answer `SETUP_CLOSED` after the last failed retry, because the first setup may still fail.
- Replaces: none

D-610 and D-617 stay. The retry rule of the database spec stays too.
CI run 50044373836 failed because the commit of the first setup outlasted all three retries.

## D-643 gives organisations a capability of their own

- Date: 2026-12-17
- Stage: 2
- Decision: The capability `organisation` of the core owns organisations and their schema. A slug has 3 to 63 characters of `a-z`, `0-9`, and single hyphens, with no hyphen at an end. A taken and a reserved slug both answer `SLUG_UNAVAILABLE`.
- Rejected: Organisations in `account`, because projects and landscapes refer to them without an account.
- Replaces: none

D-637 stays, and its list gains the slug `new`. `/admin/organisations/new` is the form, so an organisation of that slug would have no page.
Two organisations may share a name.

## D-644 logs a superadmin in with a discoverable passkey

- Date: 2026-12-17
- Stage: 2
- Decision: `AuthService` offers `BeginPasskey`, `FinishPasskey`, `GetSession`, and `Logout`. A login challenge is a row of `account`, lives 5 minutes, and works once. Each new challenge deletes expired ones.
- Rejected: A signed challenge without a row, because it would work more than once and nothing signs before P4.
- Replaces: none

The browser sends the credential ID as its own field. Only the issuer then reads WebAuthn JSON.
A sign count that does not grow logs a warning, and the login passes. Synced passkeys keep it at 0.

## D-645 creates a session in the transaction of its cause

- Date: 2026-12-17
- Stage: 2
- Decision: `account` owns the sessions, and the core creates each one. A new login ends the old session of the same browser. `Secure` follows the scheme of `publicURL`. The runtime refuses cross-origin calls that change data, on the whole public port.
- Rejected: A session created by the issuer, because the setup needs it in its own transaction. A setting for `Secure`, because `publicURL` already allows `http` for `localhost` only.
- Replaces: D-473 in part, for the setting of `Secure`

The check is `http.CrossOriginProtection` of the Go standard library. A call without browser headers passes, such as one of `kden`.

## D-646 keeps the old passkeys and sessions after a reset

- Date: 2026-12-17
- Stage: 2
- Decision: A reset adds a passkey to the account. The passkeys and sessions from before keep working. The person is logged in afterwards.
- Rejected: A reset that ends them all.
- Replaces: none

D-646 completes D-605. Whoever holds a lost device that unlocks its passkey can still log in. No page or command removes a passkey yet.

## D-647 lets further superadmins join through a link of their own

- Date: 2026-12-17
- Stage: 2
- Decision: The link kind `superadmin` opens the same page `/setup#<token>`. A new `SuperadminService` creates these links and finishes them. The person is logged in afterwards. The link lives 24 hours.
- Rejected: Reopening `SetupService`, because D-574 closes it for good.
- Replaces: none

`konfidence superadmin invite` keeps refusing once a superadmin exists.

## D-648 ends the earlier link with each new one

- Date: 2026-12-17
- Stage: 2
- Decision: A new invite link ends the earlier one of the same organisation and address, and lives 7 days. A new reset link ends the earlier one of the same account. Several superadmin links may be live, because they name nobody.
- Rejected: Several live links for one person, because a lost link would stay usable.
- Replaces: none

D-477 already fixes the 7 days. Setup, superadmin, and reset links keep 24 hours (D-486, D-605).

## D-649 shows an empty page behind the invite link until P4

- Date: 2026-12-17
- Stage: 8
- Decision: `/invite` shows the entry layout without any content and calls nothing. P4 fills it.
- Rejected: A text that asks the person to wait.
- Replaces: none

## D-650 builds the e-mail step of the login before it works

- Date: 2026-12-17
- Stage: 8
- Decision: `/login` shows the address field, `Continue`, and `Use a passkey`, as drafted. In P3, only `Use a passkey` acts. `Continue` does nothing until P4 brings the discovery.
- Rejected: A page with the passkey button alone.
- Replaces: none

The passkey autofill of the address field waits for P4 too.

## D-651 removes no superadmin in P3

- Date: 2026-12-17
- Stage: 2
- Decision: No page, call, or command removes a superadmin.
- Rejected: A removal that refuses the last superadmin.
- Replaces: none

## D-652 logs each step of a superadmin without personal data

- Date: 2026-12-17
- Stage: 2
- Decision: The core logs each login, logout, new organisation, new link, and finished reset. The issuer logs each failed login. A line holds IDs only. It holds no name, e-mail address, IP address, link, token, cookie, or WebAuthn data.
- Rejected: An audit log in P3, because Q-398 is deferred.
- Replaces: none

The `setup link` line of D-618 stays the one exception for a token.

## D-653 builds the calls between the core and the issuer in P3

- Date: 2026-12-17
- Stage: 4
- Decision: The issuer serves `AuthService` in P3, and the core forwards it. The core serves `IssuerService` and checks it against the access table. The keyring stays in P4.
- Rejected: `AuthService` in the core until P4, because the code would then move.
- Replaces: D-634 in part, for the access table

## D-654 closes the internal port to the network until split mode

- Date: 2026-12-17
- Stage: 4
- Decision: The core refuses every call of an internal service that comes over the network. Only a component in the process of the core may call one.
- Rejected: Trust in the header `Konfidence-Component`, because anyone who reaches the port could then create a session.
- Replaces: none

`identity: disabled` is the setting of a single binary, so a certificate does not protect the port there.
P3 builds the half of the caller identity that one process needs: the runtime names the component of an in-process caller.
Split mode (D-587) builds the other half from certificates, and only then opens the port. The build plan holds that item.

## D-655 counts a superadmin as a logged-in caller

- Date: 2026-12-17
- Stage: 2
- Decision: `OPEN_AUTHENTICATED` admits every caller with a session, superadmins included. Such a method shows only what belongs to the caller.
- Rejected: `Logout` as an anonymous call.
- Replaces: none

A superadmin still reaches no method with a permission.

## D-656 creates organisations and links without a request ID

- Date: 2026-12-17
- Stage: 4
- Decision: `CreateOrganisation` and the calls that create a link take no `request_id`. A repeated `CreateOrganisation` answers `SLUG_UNAVAILABLE`. A new link replaces a lost one.
- Rejected: A stored response, because it would keep the token of the link for 24 hours.
- Replaces: D-541 in part, for these calls

## D-657 shows every new link in the same card

- Date: 2026-12-17
- Stage: 8
- Decision: The card of draft 1.3 also shows superadmin and reset links. It appears once, above the table of 1.6. Open superadmin links do not appear in the table. An organisation whose invite ran out shows `Invite expired`.
- Rejected: A page of its own for each link.
- Replaces: none

A superadmin address that is already taken answers `EMAIL_TAKEN`, and the form shows it at the field.

## D-658 prints a reset link on the server

- Date: 2026-12-17
- Stage: 2
- Decision: P3 builds `konfidence superadmin reset <email>`. It is the only way back for an installation with one superadmin.
- Rejected: The reset through the UI alone.
- Replaces: none

## D-659 accepts two gaps of P3

- Date: 2026-12-17
- Stage: 2
- Decision: Inviting and resetting a superadmin ask for no fresh passkey. A wrong address of the first administrator cannot be corrected.
- Rejected: A fresh passkey for each link. An address that a superadmin edits.
- Replaces: none

Plan 04 names both gaps.

## D-660 builds P3 and its specs on one branch

- Date: 2026-12-17
- Stage: 4
- Decision: The specs, the plan, and the code of P3 live on `nirnanaaa/p3`, started from `v2`.
- Rejected: Specs of P3 directly on `v2`, which another worktree holds.
- Replaces: D-563 and D-592 for P3

## D-661 builds the keyring in P3

- Date: 2026-12-17
- Stage: 4
- Decision: P3 builds the keyring with `Sign`, `Hmac` for the pepper, and `PublicKeys`. The core forwards `Sign` and `Hmac` for the issuer.
- Rejected: `Decrypt` and the webhook secrets in P3. Nothing stores a credential yet, and no spec says how the core encrypts one.
- Replaces: D-634, and D-653 in part, for the slice of the keyring

Nothing in P3 calls the keyring yet. P4 uses it for passwords and tokens.

## D-662 keeps the keys in a file for every kind of installation

- Date: 2026-12-17
- Stage: 2
- Decision: Until a KMS or Vault follows, the keyring keeps its keys in one file, in every kind of installation. The path defaults to `keyring.json` in the folder `konfidence` of the XDG config home. The keyring creates the file at its first start. The keys stay unencrypted.
- Rejected: A file for local development only. An encrypted file, because its key would sit on the same machine.
- Replaces: D-570 in part, for the installations that use the file

An installation that loses the file loses its keys. From P4 on, every stored password then stops working, so operators back the file up.

## D-663 gives each organisation its own signing keys

- Date: 2026-12-17
- Stage: 2
- Decision: Each organisation has its own token key and its own statement key. The keyring creates a key at the first signature that needs it. The installation has one key of each kind too, and the only pepper key.
- Rejected: Installation-wide keys only. A pepper per organisation, because a password belongs to an account, and an account can belong to several organisations.
- Replaces: none

D-663 applies D-079, which gives every purpose and every tenant scope its own key.

## D-664 opens the internal port to the network in P3

- Date: 2026-12-17
- Stage: 4
- Decision: The core accepts internal calls over the network. With a certificate, the certificate names the component. With `identity: disabled`, the header `Konfidence-Component` names it, as D-278 states. The access table checks both.
- Rejected: A port that stays closed until split mode. Konfidence is still in development, and split mode needs these calls.
- Replaces: D-654

With `identity: disabled`, anyone who reaches the port can claim to be the issuer. They can then create a session and get a signature.
The operator accepts that risk while Konfidence is in development. P5 MUST close it, and the build plan holds that item.

## D-665 answers the open cases of the P3 build

- Date: 2026-12-17
- Stage: 4
- Decision: `GetSession` answers `unauthenticated` once the session has ended. Of two people who finish one link at once, the loser gets `SUPERADMIN_LINK_INVALID`. A link that belongs to the other page shows the page for a dead link. `superadmin reset` exits with 1 for an unknown address and prints no link.
- Rejected: An answer of its own for each case. A caller could then tell a used link from a wrong one.
- Replaces: none

The build answered these cases between gate A and gate B, as D-595 allows.

## D-666 logs a reset link that the server creates

- Date: 2026-12-17
- Stage: 4
- Decision: `konfidence superadmin reset` logs `reset link created` with the account ID to stderr. The line has no `by_account_id`, because no superadmin calls the command.
- Rejected: No line until somebody uses the link. An operator could then not see that a link exists.
- Replaces: none

## D-667 keeps the stored sign count when a login does not raise it

- Date: 2026-12-17
- Stage: 4
- Decision: When the sign count of a login does not grow, the core keeps the stored count. The login passes with a warning, as D-644 states.
- Rejected: Storing the lower count. A cloned passkey could then log in without a further warning.
- Replaces: none

## D-668 lets the new key file stay when the folder sync fails

- Date: 2026-12-17
- Stage: 4
- Decision: After the rename, a failed sync of the folder fails the call. The new key file may stay, and the keyring does not use its new key.
- Rejected: Restoring the old file. That needs a second rename and sync in the same failing folder.
- Replaces: none

## D-669 confirms the open choices of P3

- Date: 2026-12-17
- Stage: 4
- Decision: One pepper serves all organisations. The group may access the key file. Until P4, a network error at login shows `Login failed. Try again.`, and `CheckLink` answers `SUPERADMIN_LINK_INVALID` for an invite of an organisation. Only the row lock keeps one live invite per address. The four answers of D-665 stand.
- Rejected: A unique index for the live invite. The lock on the organisation row already orders the calls.
- Replaces: none

The operator confirmed these choices at gate B.

## D-670 splits P4 into the login of an administrator and the work in projects

- Date: 2026-12-17
- Stage: 4
- Decision: P4a, the slice `member-login`, builds the account and the login of an administrator. P4b, the slice `projects-and-roles`, builds projects, permissions, role bindings, and inviting people.
- Rejected: One slice for both, because one plan and one review cannot cover it.
- Replaces: D-633 in part, for P4

P4a has plan 05, and P4b has plan 06.

## D-671 binds the internal port to loopback without identities

- Date: 2026-12-17
- Stage: 4
- Decision: With `identity: disabled`, the internal port listens on a loopback address only. The start fails for any other address. The default address is `127.0.0.1:8445`.
- Rejected: A port that trusts the header on every address. The issuer now reads password hashes and authenticator secrets.
- Replaces: D-278 and D-664 in part, for the address

Split mode across hosts then needs certificates.
A process on the same host can still claim to be the issuer. P5 MUST close that gap.

## D-672 accepts that a superadmin can take over an account through a reset

- Date: 2026-12-17
- Stage: 2
- Decision: A superadmin copies the reset link of an administrator by hand and could open it. Konfidence accepts that and logs the link with IDs. The person sees no notice.
- Rejected: A notice at the next login or on the reset page.
- Replaces: none

In P4b, an administrator MUST NOT reset a person who also belongs to another organisation. P4b decides who resets that person.
D-672 bears on D-393 and D-410.

## D-673 encrypts authenticator secrets in the keyring

- Date: 2026-12-17
- Stage: 2
- Decision: The keyring gets `Encrypt` and `Decrypt` and a key for authenticator secrets. It uses AES-256-GCM and binds each secret to its account ID. The database stores the ciphertext and the key ID.
- Rejected: A hash, because the issuer needs the secret at each login.
- Replaces: D-556 and D-661 in part, for the calls

AES-256 and HMAC-SHA-256 with 256-bit keys keep their strength against known quantum attacks, so D-353 holds.
The start adds the keys of new purposes to an existing key file and logs a warning. A missing pepper still stops the start.

## D-674 links single sign-on only to a verified address

- Date: 2026-12-17
- Stage: 2
- Decision: Every address counts as unverified until the owner proves it. Single sign-on never links to an account by an unverified address.
- Rejected: A column that always says unverified. The slice that verifies addresses adds it.
- Replaces: D-480 in part, for the first link

The slice of single sign-on decides what a person gets whose address an unverified account already holds.

## D-675 counts a login attempt before it checks it

- Date: 2026-12-17
- Stage: 2
- Decision: Passwords, one-time codes, and recovery codes share one count per address. The core adds an attempt before the check. A correct password or recovery code takes back only its own attempt. Only a complete login resets the count.
- Rejected: A count after the check, because parallel guesses would all pass first.
- Replaces: none

A waiting address answers `resource_exhausted` with the reason `LOGIN_DELAYED` and the remaining time.
The core normalises the address and lets the keyring hash it with a key of its own purpose.
D-675 completes D-627 and D-631.

## D-676 keeps an unfinished password setup in one row per link

- Date: 2026-12-17
- Stage: 2
- Decision: The row holds the name, the password hash, the encrypted authenticator secret, and the ID of the future account. It lives 1 hour, and a new start replaces it. One transaction then creates the account, the membership, the Administrator binding, and the session, and uses up the link.
- Rejected: An account before the second factor. A plain password in the database.
- Replaces: none

A person who closes the page before they save the recovery codes has lost them. The authenticator still works.

## D-677 lets a person with an account join after a login

- Date: 2026-12-17
- Stage: 2
- Decision: An invite for an address with an account asks for a login to that account first. The person then joins with one click. The link alone never changes an account.
- Rejected: Joining with any account, because whoever holds the link could then join.
- Replaces: none

A live link reveals whether its address has an account. Only superadmins create links in P4a. P4b MUST decide this again for administrators.
The token stays in the memory of the page during the login.

## D-678 gives memberships, bindings, and the flows of a member their owners

- Date: 2026-12-17
- Stage: 4
- Decision: `account` owns memberships. A new capability `binding` owns role bindings. A new capability `member` owns the flows of invite and reset, and no table. The built-in roles live in the code of `access`, and the database stores only the name of a role.
- Rejected: Bindings in `access`, because `access` is no capability with a schema.
- Replaces: none

D-678 applies D-472.

## D-679 ends every earlier login of a member with a finished reset

- Date: 2026-12-17
- Stage: 2
- Decision: One reset link covers every lost login of a member. The finished reset ends the old password, passkeys, authenticator, recovery codes, and sessions. The link has a kind of its own, `member_reset`.
- Rejected: An end at the creation of the link, because a link made by mistake would lock the person out.
- Replaces: none

D-646 stays for superadmins: their earlier passkeys keep working.

## D-680 asks for a new authenticator after a recovery code

- Date: 2026-12-17
- Stage: 2
- Decision: A recovery code opens no session. The person first adds a new authenticator and gets 10 new recovery codes. The old authenticator and the old codes end with that step.
- Rejected: A session right after the code, because only the page would then ask for the authenticator.
- Replaces: none

## D-681 opens the only organisation of a person directly

- Date: 2026-12-17
- Stage: 8
- Decision: After the login, a return path wins. One organisation opens directly. Several organisations show a list at `/`.
- Rejected: The last used organisation, as D-639 states. A path of its own for the list, because it would need another reserved slug.
- Replaces: none

## D-682 limits parallel password hashing to 4 by default

- Date: 2026-12-17
- Stage: 4
- Decision: The key `issuer.passwordHashing.maxParallel` limits parallel hashes. Its default is 4. A call waits up to 2 s for its turn and then answers `unavailable` with the reason `LOGIN_BUSY`.
- Rejected: No limit, because each hash takes 64 MiB.
- Replaces: none

## D-683 checks no blocklist of passwords yet

- Date: 2026-12-17
- Stage: 2
- Decision: Konfidence checks only the length of a password: 15 to 128 characters.
- Rejected: A list in the repository. The operator sees no need for it now.
- Replaces: D-489 in part, for the blocklist

NIST SP 800-63B-4, section 3.1.1.2, requires a blocklist. An installation that must meet it needs one first.
The text of draft S5 about common passwords has no use until then.

## D-684 protects recovery codes with a keyed hash

- Date: 2026-12-17
- Stage: 2
- Decision: A recovery code has 8 characters and works once. The keyring hashes it together with the account ID, with a key of its own purpose. An authenticator secret has 160 bits.
- Rejected: A plain hash, because about 40 bits are quickly guessed from a copy of the database. The 120 bits of draft 2.3, because RFC 4226 requires at least 128.
- Replaces: none

The one-time code that finished the setup MUST NOT work again for a login.

## D-685 leaves the discovery out until single sign-on exists

- Date: 2026-12-17
- Stage: 2
- Decision: `Continue` on `/login` shows the password field without a call. The slice of single sign-on builds `Discover`.
- Rejected: A call that always gives the same answer.
- Replaces: D-650 in part, for `Continue`

## D-686 renews the passkey autofill while the login page is visible

- Date: 2026-12-17
- Stage: 8
- Decision: The login page gets a challenge when it opens. It gets a new one every 4 minutes while its tab is visible. The button `Use a passkey` ends the waiting autofill.
- Rejected: One challenge per visit, because it expires after 5 minutes.
- Replaces: none

## D-687 settles the pages of P4a that no draft shows

- Date: 2026-12-17
- Stage: 8
- Decision: The empty Projects page says `No projects yet`. `Settings` stays in the navigation and opens a page that says `No settings yet`. A superadmin below an organisation sees draft S10 with the button `Go to organisations`.
- Rejected: A hidden entry `Settings`. A button `Create project` before P4b builds it.
- Replaces: none

An administrator who accepted shows as `Active`, and `New link` disappears for that organisation.
`uqr` draws the QR code. The passkey of a member carries the plain address as its label.

## D-688 logs the steps of a member with IDs only

- Date: 2026-12-17
- Stage: 2
- Decision: The core logs `invite accepted`, `member reset link created`, `member reset finished`, and `recovery code used`. The line `login failed` gains the causes `password`, `code`, `recovery_code`, and `delayed`.
- Rejected: A line with an address.
- Replaces: none

D-688 completes D-652.

## D-689 settles four details that the tests of P4a asked about

- Date: 2026-12-18
- Stage: 8
- Decision: The key of an authenticator shows in groups of 4 characters with a space between them.
  The QR code carries the accessible name `QR code for your authenticator app`.
  The WARN line of a new key names its purpose as the key file does, such as `login-address`.
  `FindMemberByEmail` ignores letter case, so an invite for `Lin.Chen@…` finds the member `lin.chen@…`.
- Rejected: A key without spaces, because people type it from the screen. A check of letter case only at the finish.
- Replaces: none

## D-700 lets the notifier only open connections

- Date: 2026-12-18
- Stage: 4
- Decision: The notifier opens connections to the core, the mail server, and endpoints. It serves nothing, and it reads no table.
- Rejected: A notifier that the core calls.
- Replaces: none

P5a checks the caller only on the port of the core, because only calls toward the core exist.
The notifier spec covers mails, webhooks, and chat, with chat outside version 0.1.0 (D-726).

## D-701 creates an event and its jobs in the transaction of the change

- Date: 2026-12-18
- Stage: 4
- Decision: The transaction of a change writes the event row. It also adds one job per matching endpoint and per recipient.
- Rejected: A dispatch job that fans out later.
- Replaces: none

## D-702 gives mails and webhooks a queue each

- Date: 2026-12-18
- Stage: 4
- Decision: The notifier owns the queues `mails` and `webhooks`. Link mails run as Interactive, and everything else as Normal.
- Rejected: One queue, where a slow endpoint delays an invite.
- Replaces: none

A webhook starts within the claim recheck of 1 s, which counts as quick (D-264).

## D-703 delivers each webhook at most once

- Date: 2026-12-18
- Stage: 4
- Decision: `DeliverWebhook` has one attempt. A failed delivery stays failed until an administrator presses "Redeliver".
- Rejected: Retries over several days, as Standard Webhooks and Stripe do. At least once, as first agreed.
- Replaces: D-242 in part, for `DeliverWebhook`

GitHub does not retry either. At the scale of Konfidence, a storm of retries costs more than a lost delivery.
D-715 covers the one delivery that blocks a rollout.

## D-704 sends events as CloudEvents

- Date: 2026-12-18
- Stage: 4
- Decision: Events follow CloudEvents 1.0 in structured JSON. A type reads `cloud.konfidence.<noun>.<verb in the past>`, without a version.
- Rejected: An envelope of our own. A version in the type.
- Replaces: none

## D-705 puts the public API message into an event

- Date: 2026-12-18
- Stage: 4
- Decision: `data` holds the public API message of the subject at the time of the event, and follows its compatibility rules.
- Rejected: Events with IDs only, which force the receiver to call back.
- Replaces: none

The compliance scanner of D-528 needs the image digests from `bundle.done`.

## D-706 ties every event to an organisation

- Date: 2026-12-18
- Stage: 4
- Decision: Every event belongs to one organisation. It may also belong to a project.
- Rejected: Events of the whole installation.
- Replaces: none

## D-707 keeps events for 2 days

- Date: 2026-12-18
- Stage: 4
- Decision: The core deletes an event after 2 days.
- Rejected: none discussed
- Replaces: none

"Redeliver" works for as long as the log shows the delivery (D-714).

## D-708 fixes the first catalogue of events

- Date: 2026-12-18
- Stage: 4
- Decision: The catalogue in notifier spec §5.1 lists 17 events of projects and 9 of organisations. The slice of each subject builds its event.
- Rejected: Only the two events of R-040.
- Replaces: none

D-708 completes R-040.

## D-709 keeps an event for every login

- Date: 2026-12-18
- Stage: 4
- Decision: `member.joined` marks the first login in an organisation, and `member.signed_in` every later one.
- Rejected: Only the first login, with the rest left to the audit log.
- Replaces: none

An endpoint gets `member.signed_in` only when it subscribes. The audit log (Q-398) stays open.

## D-710 puts endpoints on the organisation

- Date: 2026-12-18
- Stage: 2
- Decision: Endpoints and their log belong to the organisation. Only the new permission `webhook.edit` reaches them, and only Administrators hold it.
- Rejected: Endpoints on the project.
- Replaces: none

An endpoint picks event types and, optionally, projects.
Invites, logins, and changed settings happen at the level of the organisation.

## D-711 encrypts webhook secrets per organisation

- Date: 2026-12-18
- Stage: 2
- Decision: The keyring purpose `WEBHOOK_SECRET` encrypts the secret of an endpoint, with one key per organisation. The notifier decrypts it per job.
- Rejected: A key for the whole installation.
- Replaces: none

D-711 applies D-079: the core stores the secret and cannot decrypt it.

## D-712 signs webhooks by Standard Webhooks

- Date: 2026-12-18
- Stage: 4
- Decision: A delivery carries `webhook-id`, `webhook-timestamp`, and `webhook-signature` with HMAC-SHA-256, as Standard Webhooks 1.0 defines them.
- Rejected: Headers of our own. Asymmetric signatures, for now.
- Replaces: none

A token of the issuer may prove the sender later, per endpoint.

## D-713 waits 10 s for an endpoint

- Date: 2026-12-18
- Stage: 4
- Decision: The notifier waits at most 10 s for an answer. Only `2xx` counts as success, and a redirect counts as failure.
- Rejected: The 15 s to 30 s that Standard Webhooks suggests.
- Replaces: none

## D-714 shows deliveries like GitHub does

- Date: 2026-12-18
- Stage: 8
- Decision: The log keeps the headers and bodies of request and response for 2 days. It keeps at most 64 KiB per body.
- Rejected: Status codes only. Bodies without a limit.
- Replaces: none

The log hides the header `Authorization`.

## D-715 links a waiting gate to its failed delivery

- Date: 2026-12-18
- Stage: 7
- Decision: A gate that waits for an outside system links to the failed delivery of its event.
- Rejected: Retries for the events that gates depend on.
- Replaces: none

A lost `bundle.done` otherwise holds a ring forever (D-528).

## D-716 refuses internal addresses for webhooks

- Date: 2026-12-18
- Stage: 9
- Decision: The notifier refuses loopback, link-local, and metadata addresses. Private ranges work unless `refusePrivate` is set. It connects only to the address it checked.
- Rejected: Refusing private ranges by default, because on-premises targets live there.
- Replaces: none

`allowedCIDRs` opens loopback, but never link-local.

## D-717 configures the mail server in the configuration file

- Date: 2026-12-18
- Stage: 4
- Decision: The section `notifier.mail` names the mail server. A secret comes from the environment or from a file.
- Rejected: A mail server in the database.
- Replaces: none

The configuration file is the main way to configure an installation. The UI adds to it, never replaces it.

## D-718 requires neither TLS nor a login from the mail server

- Date: 2026-12-18
- Stage: 4
- Decision: `tls` defaults to `auto`, and the login is optional.
- Rejected: Required TLS, because many on-premises relays offer neither.
- Replaces: none

## D-719 mails a token of its own

- Date: 2026-12-18
- Stage: 2
- Decision: A link gets a second token for its mail. The core stores its hash and its ciphertext of the purpose `LINK_MAIL`. The ciphertext goes after the mail.
- Rejected: The token in the job arguments. One token for the UI and the mail.
- Replaces: none

The core keeps only hashes of tokens, so the mail needs a stored token of its own.
Either token ends the link.

## D-720 verifies an address through the mail token only

- Date: 2026-12-18
- Stage: 2
- Decision: A login through the mail token marks the address as verified. The token from the UI verifies nothing.
- Rejected: Verification through any token, because the creator of the link sees the UI token.
- Replaces: none

D-720 adds the column that D-674 left out.

## D-721 shows the link even when the mail went out

- Date: 2026-12-18
- Stage: 8
- Decision: The UI shows the link to its creator in every case. With a mail server, it adds "Also sent by e-mail to <address>".
- Rejected: Hiding the link once the mail went out.
- Replaces: none

## D-722 lets a superadmin send a test mail

- Date: 2026-12-18
- Stage: 8
- Decision: "Send test mail" sends a mail to the superadmin and shows the answer of the mail server.
- Rejected: none discussed
- Replaces: none

## D-723 sends mails in text and HTML with the logo inside

- Date: 2026-12-18
- Stage: 8
- Decision: A mail holds a text part and an HTML part with the logo as an inline PNG. It loads nothing remote and tracks nothing.
- Rejected: Remote images. Templates that an operator changes.
- Replaces: none

Version 0.1.0 sends English only. The Figma page "Mails" shows each mail.

## D-724 lets each person choose notices in the personal menu

- Date: 2026-12-18
- Stage: 8
- Decision: A person turns notices on or off per event type, mutes projects, and may turn off every notice. Link mails stay on.
- Rejected: Notices that a person cannot turn off. Digests.
- Replaces: none

The core checks the right of the person again before it sends a notice.

## D-725 splits P5 into three slices

- Date: 2026-12-18
- Stage: 4
- Decision: P5a checks the caller on the internal port. P5b builds the jobs broker. P5c sends the link mails.
- Rejected: One slice, which exceeds the limit of D-565.
- Replaces: none

P5a comes first, because D-664 leaves a security risk open.

## D-726 leaves chat outside version 0.1.0

- Date: 2026-12-18
- Stage: 4
- Decision: The notifier spec keeps chat as a channel and builds none. A team reaches chat through an endpoint and an adapter of its own.
- Rejected: Adapters for Slack and Teams now.
- Replaces: none

D-726 applies D-139.

## D-727 keeps a mail log without content

- Date: 2026-12-18
- Stage: 8
- Decision: The mail log keeps recipient, kind, outcome, and the answer of the mail server for 2 days. Administrators see the mails of their organisation. Superadmins see the mails without one.
- Rejected: The body in the log, because a link mail carries the token.
- Replaces: none

## D-728 sets no limit on mails per address

- Date: 2026-12-18
- Stage: 4
- Decision: The notifier sends every mail that the core asks for. After 10 failed attempts, the link shows "not delivered".
- Rejected: A limit per address and hour.
- Replaces: none

## D-729 tests mails with a mail sink in Go

- Date: 2026-12-18
- Stage: 4
- Decision: `tools/mailsink` takes mails over SMTP and lists them over HTTP. Go tests and Playwright read mails from it.
- Rejected: A Mailpit container.
- Replaces: none

## D-730 wraps every key of the keyring with one key-encryption key

- Date: 2026-12-18
- Stage: 4
- Decision: The keyring holds one key-encryption key (KEK) from a file or a Secret. Every other key lives wrapped in the database.
  The core passes the wrapped key with each call. The wrapping binds a key to its purpose, scope, and key ID.
- Rejected: One key file per installation, which allows one keyring process only. A volume that many pods write. Vault as a requirement.
- Replaces: D-662 in part. Only the KEK stays in a file.

The keyring runs in every core replica (D-227), so one key file limited the core to one replica.
The core cannot unwrap a key, and it cannot move a key to another organisation (D-079).
D-730 answers KR-1.

## D-731 backs up an installation as the database plus the KEK

- Date: 2026-12-18
- Stage: 4
- Decision: An operator backs up the database and the KEK. The start refuses a KEK that does not unwrap the stored keys.
- Rejected: A backup of every key outside the database.
- Replaces: none

Losing the KEK loses every key. D-731 answers KR-2.

## D-732 moves the keys of the key file into the database at the first start

- Date: 2026-12-18
- Stage: 4
- Decision: The first start with D-730 wraps every key of `keyring.json` and stores it in the database. It keeps every key ID.
  The keyring reads the old file for one minor version.
- Rejected: New keys for every installation, which would end every password and authenticator.
- Replaces: none

D-732 answers KR-3.

## D-733 rotates the keys of the keyring by purpose

- Date: 2026-12-18
- Stage: 4
- Decision: Token and statement keys rotate every 180 days. Old keys verify until their last token expires.
  A new pepper hashes new passwords, and a login rehashes an old one. `LOGIN_ADDRESS` and `RECOVERY_CODE` keep their keys in 0.x.
  An encryption key encrypts new data only. A command and a button of superadmins rotate first, a schedule later.
- Rejected: One lifetime for every purpose.
- Replaces: none

D-733 applies D-349 to the keys of the keyring and answers KR-4.

## D-734 computes a MAC with a stored secret inside the keyring

- Date: 2026-12-18
- Stage: 4
- Decision: The keyring call `HmacWithSecret` takes a wrapped secret and data. It returns the MAC, or compares it with a given MAC.
  The secret never leaves the keyring.
- Rejected: A forwarded `Decrypt` of the secret to the caller.
- Replaces: D-711 in part. The notifier gets the signature, not the secret.

It checks webhooks of GitHub (scanner spec §8) and signs outgoing webhooks (notifier spec §7). D-734 answers KR-5.

## D-735 hands a credential to a worker through a key pair per job

- Date: 2026-12-18
- Stage: 4
- Decision: A worker creates a throwaway key pair per job. The keyring encrypts the credential to its public key with HPKE (RFC 9180).
  The core forwards only ciphertext.
- Rejected: Plaintext credentials in the memory of the core.
- Replaces: none

D-735 keeps D-079 in practice and answers KR-6.

## D-736 keeps the KEK local and adds AWS, Google, and Vault later

- Date: 2026-12-18
- Stage: 4
- Decision: The KEK comes from a local file or Secret for now. The first KMS is AWS KMS, then Google Cloud KMS, then Vault.
- Rejected: A KMS in the first slice of D-730.
- Replaces: none

D-736 answers KR-7.

## D-737 gives the keyring a scope for projects

- Date: 2026-12-18
- Stage: 2
- Decision: The keyring holds keys of a project, for the issuer of a project. Such a key MAY live in a KMS of the project.
- Rejected: Project keys outside the keyring.
- Replaces: none

The slice of project issuers builds it (D-121). D-737 answers KR-8.

## D-738 signs tokens for outside verifiers with ES256

- Date: 2026-12-18
- Stage: 2
- Decision: The purpose `OIDC` signs with ECDSA P-256, and only tokens that systems outside Konfidence verify. Everything inside stays ML-DSA-65.
- Rejected: ML-DSA-65 for every token, which Kubernetes, Vault, and most CI systems cannot verify today.
- Replaces: D-359 in part, for tokens that leave Konfidence

D-738 answers KR-9.

## D-739 deletes the keys of an organisation after 14 days

- Date: 2026-12-18
- Stage: 2
- Decision: A deleted organisation stays restorable for 14 days. Afterwards the core deletes its wrapped keys with its data.
- Rejected: Keys kept until their last signature expires.
- Replaces: none

Nobody verifies a signature of an organisation that no longer exists. D-739 answers KR-10.

## D-740 logs every change of a key

- Date: 2026-12-18
- Stage: 4
- Decision: The keyring logs a created, rotated, or deleted key at WARN. The audit log takes these lines later (Q-398).
- Rejected: none discussed
- Replaces: none

D-740 answers KR-11.

## D-741 builds the envelope of the keyring in a slice of its own

- Date: 2026-12-18
- Stage: 4
- Decision: The slice `keyring-envelope` builds D-730 to D-732 and D-734. Its plan is 07. It merges after P4a.
- Rejected: The keyring work inside P5b.
- Replaces: none

Rotation, HPKE, the KMS, project keys, ES256, and deletion follow with the slices that need them.
D-741 answers KR-12.

## D-742 closes the internal port without identities to web pages

- Date: 2026-12-18
- Stage: 4
- Decision: With `identity: disabled`, the internal port answers 403 unless `Host` is a loopback IP address. It also answers 403 to a request with `Origin` or `Sec-Fetch-Site`.
- Rejected: A check of the peer address alone. A rebound page connects from loopback too.
- Replaces: none

The final review of P4a found the gap. A web page can rebind its name to 127.0.0.1 and send the component header.
D-671 accepts a process on the same host, not a web page.

## D-743 counts only loopback IP addresses as loopback

- Date: 2026-12-18
- Stage: 4
- Decision: The internal port without identities listens only on an IP address of `127.0.0.0/8` or `::1`. The name `localhost` stops the start.
- Rejected: `localhost`. The resolver decides its address, and a host file can map it to a routable one.
- Replaces: D-671 in part, for the name `localhost`

## D-744 ties a password login to the rows that it read

- Date: 2026-12-18
- Stage: 4
- Decision: `StartPasswordLogin` and `StartCodeLogin` return the ID and version of the password or authenticator row. `AcceptPassword` and `FinishCodeLogin` act only while that row is unchanged.
- Rejected: A lock across the hashing. It would hold a row lock for up to 2 s.
- Replaces: none

A reset during the hashing then ends the login, as D-679 requires.
A code of an authenticator that a recovery replaced then opens no session (D-680).

## D-745 percent-encodes the whole address in the authenticator URI

- Date: 2026-12-18
- Stage: 4
- Decision: The label of `otpauth_uri` percent-encodes every byte of the address except the unreserved characters of RFC 3986.
- Rejected: Path escaping. It leaves `+`, and some apps read `+` as a space.
- Replaces: none

## D-746 never checks passwords against a blocklist

- Date: 2026-12-18
- Stage: 2
- Decision: Konfidence checks only the length of a password, also in later slices. No slice of this project adds a blocklist.
- Rejected: A blocklist before the first installation outside development.
- Replaces: D-683 in part, for "yet"

An installation that must meet NIST SP 800-63B-4, section 3.1.1.2, needs another identity provider.
D-746 answers Q-546.

## D-747 adds the slice P4c, in which a person manages their own login

- Date: 2026-12-18
- Stage: 4
- Decision: P4c follows P4b. It builds the account settings, sudo mode, and the session limits of an organisation.
- Rejected: Sudo mode and the session limits in a later quarter.
- Replaces: none

The design owner set the order on 2026-12-18.
Figma drafts come before the plan of P4c.

## D-748 lets a person reset only their password by mail

- Date: 2026-12-18
- Stage: 2
- Decision: The login page offers "Forgot password?" when the installation has a mail server. The mail link resets the password only. The second factor stays.
- Rejected: A mail reset of every login. Access to the mailbox would then suffice to take over the account.
- Replaces: D-476 in part, for "recovery codes cover the case without help"

Without a mail server, the login page shows no such link, and no UI shows the reset link.
A lost second factor still needs recovery codes or a reset by an administrator (D-476, D-679).

## D-749 places the account settings at /account with sections on the left

- Date: 2026-12-18
- Stage: 4
- Decision: The user menu opens "Account settings" at `/account/<section>`, outside any organisation. Sections: Overview, Personal info, Security, Sessions, Notifications, Organisations, and Keys.
- Rejected: Account settings inside the pages of one organisation.
- Replaces: web spec §4 in part, for "the user menu holds the only theme choice"

The theme moves into Personal info.
A superadmin gets the same page with Personal info, Security with passkeys only, and Sessions.
A link "Back to <organisation>" leads back to the organisation that the person came from.

## D-750 shows an overview of the login without warnings

- Date: 2026-12-18
- Stage: 4
- Decision: The overview lists the passkeys, the password, the authenticator, the recovery codes, and the open sessions. It shows no warnings.
- Rejected: Warnings such as "only one passkey".
- Replaces: none

## D-751 lets a person edit their name and address unless SCIM provisioned them

- Date: 2026-12-18
- Stage: 2
- Decision: A person edits their name and address. When SCIM provisioned the account, both fields stay read-only.
- Rejected: An address that only an administrator changes.
- Replaces: none

The first release has no SCIM (D-395), so every account edits both fields until then.

## D-752 changes every login in sudo mode and keeps one complete login

- Date: 2026-12-18
- Stage: 2
- Decision: A change of the password, a passkey, the authenticator, or the recovery codes needs sudo mode. At least one passkey, or one password with an authenticator, MUST remain.
- Rejected: A field for the current password next to sudo mode.
- Replaces: none

A person MAY add a password to a passkey, or a passkey to a password.
The passkey list shows a name to edit, the date of creation, and the last use.
A new authenticator replaces the old one after the first correct code.
The page shows only that recovery codes exist, and offers new ones. New codes end the old ones.
A password change offers "Log out everywhere else", off by default.

## D-753 lists the sessions of a person and lets them end any of them

- Date: 2026-12-18
- Stage: 2
- Decision: The session list shows browser, system, IP address at login, login time, and last activity. A person ends one session, or every other session, without sudo mode.
- Rejected: A location from a GeoIP database. A write of the last activity on every request.
- Replaces: login spec §9 in part, for "a page that lists or ends the other sessions"

The core writes the last activity of a session at most once a minute.
A `kden` login appears as "kden on <host>", because its refresh token ends with the session (D-482).
The list marks the session of the current browser.

## D-754 groups notice settings by organisation and event type

- Date: 2026-12-18
- Stage: 4
- Decision: Notifications lists each organisation, then each event type with a mail switch. A list holds the muted projects, and "Turn off all" sits on top.
- Rejected: One flat list across organisations.
- Replaces: none

The page states that link mails cannot be turned off (D-724).

## D-755 lets a person leave an organisation after an explicit confirmation

- Date: 2026-12-18
- Stage: 2
- Decision: Organisations lists each organisation with roles and the date of joining. A person leaves one in sudo mode, after an explicit confirmation.
- Rejected: Leaving without confirmation.
- Replaces: none

The last Administrator of an organisation cannot leave it.
A membership that SCIM provisioned cannot be left from this page.
Leaving needs the end of a membership, which P4b builds.

## D-756 shows Git signing keys and signed actions under Keys

- Date: 2026-12-18
- Stage: 2
- Decision: Keys holds the public SSH and GPG keys of a person. It also lists the actions that the issuer signed for them.
- Rejected: Personal API tokens. A key that the person holds to sign approvals.
- Replaces: none

The signed actions come from the statements of issuer spec §12.
The use of the Git signing keys is still open.

## D-757 confirms sudo mode in a dialog in place

- Date: 2026-12-18
- Stage: 4
- Decision: A protected action without sudo mode opens the dialog "Confirm it's you". After the check, the action continues on the same page.
- Rejected: A separate page for sudo mode.
- Replaces: none

The top bar shows "Confirmed · 42 min" with "End now" while sudo mode lasts.
An action that meets an expired sudo mode asks again and saves nothing.
"Sudo mode" stays the term of the specs.

## D-758 lets an organisation limit its sessions, and the strictest limit wins

- Date: 2026-12-18
- Stage: 2
- Decision: An Administrator sets the session length from 1 h to 24 h. The idle limit runs from 15 min to 8 h, or stays off. The setting sits in Settings, Security, and needs sudo mode.
- Rejected: Limits per project.
- Replaces: none

A new limit applies from the next login. Open sessions keep their expiry.
For a member of several organisations, the strictest limit of these organisations applies to the session.
The defaults stay 12 h and no idle limit (D-391, D-409).

## D-759 enters sudo mode with a passkey or an authenticator code

- Date: 2026-12-18
- Stage: 2
- Decision: The dialog "Confirm it's you" accepts a passkey or a code of the authenticator app. It accepts no password and no recovery code.
- Rejected: The password alone. A person at an unlocked browser who knows the password could replace the authenticator.
- Replaces: none

D-759 keeps the second factor of D-451, so `second_factor_at` of a statement stays true.

## D-760 proves a new address with a mail link

- Date: 2026-12-18
- Stage: 2
- Decision: A changed address takes effect only after its owner opens a link mailed to the new address. The old address works until then.
- Rejected: A change without proof. A typo would lock the person out.
- Replaces: none

Without a mail server, the address stays read-only.
D-760 refines D-751.

## D-761 marks releases from signed commits and later lets a project require them

- Date: 2026-12-18
- Stage: 2
- Decision: A release built from a commit with a valid signature shows "Signed by <person>". A later rule of a project builds signed commits only.
- Rejected: Keys synced from GitHub.
- Replaces: none

A person uploads their public SSH and GPG keys under Keys (D-756).
The mark comes with the builder of slice M2. The project rule comes later.

## D-762 confirms leaving an organisation by its typed name

- Date: 2026-12-18
- Stage: 4
- Decision: The leave dialog asks for the name of the organisation. Sudo mode follows only without a confirmation in the last hour.
- Rejected: A plain confirmation button.
- Replaces: none

D-762 refines D-755.

## D-763 warns the old address when an address change starts and when it ends

- Date: 2026-12-18
- Stage: 2
- Decision: The old address gets a mail when a person asks for a new address. It gets a second mail when the new address takes effect. Neither mail carries a link.
- Rejected: A silent change.
- Replaces: none

A person who did not ask for the change then learns of it at once.
D-763 refines D-760.

## D-764 reads the KEK from one file and names it by a hash

- Date: 2026-12-18
- Stage: 4
- Decision: The KEK is 32 random bytes in base64, in the file `keyring.kek.file`. Its ID is `kek_` plus 8 bytes of a SHA-256 over a fixed text and the KEK.
  The keyring creates the file only when the core reports a database without keys.
- Rejected: A KEK in a configuration value, which would hold the KEK in the configuration struct. A KEK ID stored beside the KEK.
- Replaces: none

A Kubernetes Secret mounts as a file. D-764 applies D-730.

## D-765 checks the KEK against the keys of the installation at each start

- Date: 2026-12-18
- Stage: 4
- Decision: At its start, the core sends every stored key of the installation to the keyring, which unwraps each. One failure stops the start.
  A key of an organisation fails at its first use instead.
- Rejected: A check of every stored key, which grows the start with the number of organisations.
- Replaces: none

D-765 applies D-731.

## D-766 stores the wrapped keys in the table keyring.key

- Date: 2026-12-18
- Stage: 4
- Decision: `controlplane/core/internal/keyring` owns the table `keyring.key`, with one row per purpose and scope.
  The keyring creates a key through `CreateKey` and returns it wrapped. The core stores it, reads the stored row, and uses only that row.
- Rejected: A table `keyring_keys` in `public`, which the database spec forbids. A lock around the creation.
- Replaces: D-663 in part. The core asks for a key, and the keyring keeps none.

Two replicas that create a key at the same time end with the row of one of them.

## D-767 imports the key file without a lock and refuses to replace a pepper

- Date: 2026-12-18
- Stage: 4
- Decision: The keyring returns every key of the key file wrapped. The core stores them in one transaction, and stores none when a key exists.
  The start fails when the database holds no key, an account exists, and the keyring finds no key file.
- Rejected: An advisory lock, which needs a transaction around the call of the keyring (D-300).
- Replaces: none

Without the second rule, a replica without the file creates a new pepper, and every stored password stops working. D-767 applies D-732.

## D-768 removes PublicKeys from the keyring

- Date: 2026-12-18
- Stage: 4
- Decision: The table `keyring.key` holds the public key of each signing key. The core reads it there. `KeyringService` loses `PublicKeys` at once (D-773).
- Rejected: A call to the keyring for data that the core already stores.
- Replaces: D-556 in part, for `PublicKeys`

## D-769 lets the core log a created key

- Date: 2026-12-18
- Stage: 4
- Decision: The core logs `keyring key created` at WARN after it stored the key. The keyring logs only the created KEK.
- Rejected: A line of the keyring at creation. It also names a key that lost against another replica.
- Replaces: D-740 in part, for the component that logs a created key

## D-770 adds the purpose WEBHOOK_SECRET with HmacWithSecret

- Date: 2026-12-18
- Stage: 4
- Decision: The slice `keyring-envelope` adds the purpose `WEBHOOK_SECRET` to the keyring, with one key per organisation.
  `HmacWithSecret` takes at most 1 MiB of data. The access table allows the call to nobody until its first caller arrives.
- Rejected: `HmacWithSecret` without a purpose that encrypts its secret, which no test could call.
- Replaces: none

D-770 applies D-711 and D-734.

## D-771 passes the wrapped key in the messages of each call

- Date: 2026-12-18
- Stage: 4
- Decision: Each request of `KeyringService` gains the field `key`. The core fills it, and refuses a request of a component that carries one.
  The keyring keeps at most 1024 unwrapped keys in memory.
- Rejected: A second service between the core and the keyring.
- Replaces: none

The change breaks the calls between the core and the keyring. Both run in one process until split mode exists (runtime spec §8.1).

## D-772 commits the spec changes of keyring-envelope on its branch

- Date: 2026-12-18
- Stage: 4
- Decision: The spec changes and decisions of the slice `keyring-envelope` go to its branch, each as a commit of its own.
  The slice works in a worktree on the branch `nirnanaaa/keyring-envelope`.
- Rejected: Commits on `v2`, which the session of P4a changes at the same time.
- Replaces: D-563 in part, for this slice only

## D-773 keeps nothing compatible before the first released version

- Date: 2026-12-18
- Stage: 4
- Decision: Until the first released version, nothing keeps compatibility: no API, schema, file format, or configuration key.
  `buf breaking` skips the internal packages until then. An upgrade path exists only where a decision names one, such as D-732.
- Rejected: A deprecated `PublicKeys` for one minor version, while no version has shipped.
- Replaces: D-550 in part, until the first released version

The operator decided D-773 at gate A of the slice `keyring-envelope`.

## D-774 lets the tests of the binary import a Postgres driver

- Date: 2026-12-18
- Stage: 4
- Decision: A `_test.go` file of `cmd/konfidence` MAY import a Postgres driver. Every other rule of D-058 stays.
- Rejected: Tests of two replicas inside the core, which MUST NOT import the keyring.
- Replaces: none

The tests of the binary create a database, and read the rows of `keyring.key`.

## D-775 closes the findings of gate B of keyring-envelope

- Date: 2026-12-18
- Stage: 4
- Decision: The core refuses every keyring call until its start steps passed. The import stores all keys or none.
  A start never creates a pepper while an account exists. `Sign` and `Unlock` refuse a key whose stored public key was replaced.
  `VerifyWithSecret` compares a MAC, and `HmacWithSecret` only computes one.
- Rejected: One call that computes or compares, which hands a MAC to a caller that forgets the expected one.
- Replaces: D-734 in part, for the comparison

A verifier still trusts the public key of the table. The check of the keyring shows a replaced key at its next use.

## D-776 lists projects by name and description

- Date: 2026-12-18
- Stage: 2
- Decision: A project MAY carry a description. The project list shows the name and, when present, the description.
  The project page shows the applications. Without applications, the page shows "No applications" in its centre, with a button below.
- Rejected: Columns for role, people, and creation date. A note that applications come in a later slice.
- Replaces: none

The design owner chose this on 2026-12-18 for P4b.

## D-777 gives the project settings the sections of D-401

- Date: 2026-12-18
- Stage: 2
- Decision: The project settings hold General and People in P4b. The later slices add Repositories and credentials, Values, Registries, Bundle store, and Workload identity.
  General renames the project. Old links redirect after the access check (D-639). P4b deletes no project.
- Rejected: A delete in P4b, before the page can name what goes with the project.
- Replaces: none

D-777 applies D-401.

## D-778 shows the members of an organisation under Access

- Date: 2026-12-18
- Stage: 2
- Decision: The organisation settings show Members under Access, beside Roles, Sign-in, and Security. The list shows name, address, organisation role, number of projects, last login, and a SCIM mark.
  It has a search and a filter. A tab lists open invites with address, role, scope, inviter, and expiry. An invite gets a new link or ends.
  A page per member at `/<slug>/settings/members/<name>-<id>` shows the roles, the sessions, the SCIM data, and the actions.
  The button that removes the last Administrator stays disabled.
- Rejected: Members on the project only.
- Replaces: none

A new link ends the earlier one (issuer §8).

## D-779 lets a project owner invite people only when the organisation allows it

- Date: 2026-12-18
- Stage: 4
- Decision: An Administrator invites with an organisation role or with a role on one project. A Project owner invites to their project only when a setting of the organisation allows it.
  Administrator exists only at organisation scope. A lower role MAY hold at organisation scope and then counts on every project.
  The role picker shows the roles a person cannot grant as disabled, with the reason. A read-only page lists the permissions of each role (D-448).
  The UI hides actions without permission and shows the role of the person in the header.
- Rejected: Invites by every holder of `role.bind`. Hidden roles in the picker.
- Replaces: none

Custom roles, group bindings, and service accounts stay outside P4b.
D-779 refines D-441 and D-571.

## D-780 lets only a superadmin reset a person with several memberships

- Date: 2026-12-18
- Stage: 4
- Decision: An Administrator resets a member who belongs to their organisation only. A person with several memberships gets a reset from a superadmin only.
  The reset dialog names what the finished reset ends and shows the link. It needs sudo mode. A member from SCIM or single sign-on gets no reset offer.
- Rejected: A reset by any Administrator of the person. A home organisation that owns the reset.
- Replaces: none

A reset ends every login of the person (D-679). An Administrator of one organisation would otherwise take over the access to another.
D-780 answers the open point of D-672.

## D-781 lets an Administrator log a member out everywhere

- Date: 2026-12-18
- Stage: 4
- Decision: An Administrator ends all sessions of a member without sudo mode, also for a person with several memberships. The audit log records it.
  Removing a member ends their sessions only when it was their last membership. Removing a member and granting or removing Administrator need sudo mode.
- Rejected: Sudo mode for every role change.
- Replaces: none

Sessions belong to the person. The access check reads bindings on every request (D-439), so a removed membership loses access at once.
D-781 applies D-440.

## D-782 accepts that an Administrator learns whether an address has an account

- Date: 2026-12-18
- Stage: 4
- Decision: The invite link page of an Administrator reveals whether its address has an account, as in D-677. The invite dialog shows the same text for every address.
  An invite for an address that already holds a membership ends in "Already a member".
- Rejected: A neutral link page with both a login and a new account.
- Replaces: none

The design owner accepts that an Administrator knows this.
D-782 answers the open point of D-677.

## D-783 keeps the form when another person changed the data first

- Date: 2026-12-18
- Stage: 2
- Decision: A save with a stale etag (D-538) shows a banner "Changed by someone else" with a reload. The form keeps its input.
- Rejected: A silent overwrite. A reload that drops the input.
- Replaces: none

## D-784 lets one switch decide whether project owners add people

- Date: 2026-12-18
- Stage: 4
- Decision: The switch "Project owners may add people to their projects" sits on the Invites tab.
  It is off by default.
  It covers new addresses and existing members of the organisation alike. Both use the invite dialog of the project.
  An existing member joins the project at once, without a link.
- Rejected: A switch for new addresses only, while project owners add existing members freely.
- Replaces: none

D-784 refines D-779.

## D-785 sends SCIM removals to the identity provider and own changes to the account

- Date: 2026-12-18
- Stage: 2
- Decision: The page of a SCIM member disables the removal. It says "Remove Jonas in your identity provider."
  Role changes stay possible.
  The member page of the viewer offers no reset and no logout. It links to the account settings instead.
- Rejected: A removal here that SCIM undoes at its next sync.
- Replaces: none

D-785 refines D-778.

## D-786 builds the empty project pages in P4b

- Date: 2026-12-18
- Stage: 2
- Decision: P4b builds the empty state "No applications". Its button comes with M1.
  The project settings list every section of D-777. A section without its slice shows an empty page.
- Rejected: A navigation that grows with each slice.
- Replaces: D-776 in part, for the button in P4b

D-786 refines D-777.

## D-787 fills the top bar in P4b and keeps the organisation switch in the user menu

- Date: 2026-12-18
- Stage: 2
- Decision: The top bar holds the logo, the project switcher, the search, the approvals, and the avatar.
  P4b draws all of them, even those that do nothing yet. The user menu switches the organisation.
  It also holds "Organisation settings" for Administrators.
- Rejected: An organisation part in the project switcher. A top bar that grows with each slice.
  The state of the control plane in the top bar, because no member acts on it.
- Replaces: none

## D-788 picks a project from a menu with a search and a separate "New project"

- Date: 2026-12-18
- Stage: 2
- Decision: The project switcher opens a menu with a search field and the list of projects. "New project" sits apart below the list.
  No page lists all projects.
- Rejected: A page "All projects". A projects entry in the sidebar.
- Replaces: D-776 in part, for the project list as a page

## D-789 lands on the last project and offers a project choice at the organisation address

- Date: 2026-12-18
- Stage: 2
- Decision: A login lands on the Applications page of the last project of the person in that organisation.
  Without a last project, it lands on the first project by name. The address `/<slug>` shows the screen "Select project".
  That screen shows the projects as separate tiles, not as a settings list.
- Rejected: The last organisation as the context of an address (D-639 stays).
- Replaces: none

## D-790 gives a project Applications, Fleet, and Insights, and pins its settings to the bottom

- Date: 2026-12-18
- Stage: 2
- Decision: The sidebar of a project starts with the entry Applications. Releases and rollouts live inside each application.
  The section Fleet holds Overview, Landscapes, and Landscape groups. The section Insights holds Metrics and Audit.
  "Project settings" sits at the bottom. An entry without its slice shows an empty page, as in D-786.
  Settings of the organisation, the project, and the account keep the settings layout with a back link.
- Rejected: A sidebar with Projects only. Approvals in the sidebar, because the top bar leads to them.
  Releases and rollouts as entries of their own.
- Replaces: none

## D-791 shows a full screen when a person has no project

- Date: 2026-12-18
- Stage: 2
- Decision: Without any project, an Administrator sees no sidebar, and the switcher says "No project".
  The canvas centres "Create the first project of Northwind Telecom" with a form for name and description.
  A member without any role sees "Nothing is shared with you yet" in the centre of the page.
  The name of the organisation sits above it.
- Rejected: An empty page inside the normal layout. A list of the Administrators. A brand panel beside the text.
- Replaces: none

## D-792 reuses one table and puts empty states on the canvas

- Date: 2026-12-18
- Stage: 2
- Decision: People, Members, Invites, and Roles use one table with header, rows, a row menu, and pagination. A page MAY hide columns.
  A page shows 25 rows with "1–25 of 132" and buttons for the previous and the next page. Roles change through the row menu.
  Every empty state sits on the canvas, without a card.
- Rejected: Inline role selects in the table. Empty states in a card.
- Replaces: none

## D-805 opens the internal port only with an identity certificate

- Date: 2026-12-18
- Stage: 4
- Decision: The core opens the internal port only when `identity` names a certificate, a key, and a CA.
  Without `identity`, every internal call stays in the process, and no internal port opens.
- Rejected: A secret file per installation or component, which any process of the same user reads.
  A Unix socket with a check of the peer user, which proves a user and not a component.
  Development certificates from the core, which add machinery and stay files of the same user.
- Replaces: D-664 in part, for the header, and D-671

P5a closes the gap of D-664 and D-671 this way.
Until split mode, every process runs the core and the issuer together, so no call needs the port without a certificate.
A process of the same user still reads the KEK file and the database URL. No proof on the port closes that.

## D-806 drops `identity: disabled` and the header `Konfidence-Component`

- Date: 2026-12-18
- Stage: 4
- Decision: A configuration without `identity` runs as a single binary. The value `identity: disabled` and the header `Konfidence-Component` no longer exist.
  The runtime names a network caller only by the URI SAN of its client certificate.
  `core.listen.internal` without `identity` stops the start, and the error names both keys.
  The default address of the internal port is `:8445` again.
- Rejected: A flag that selects the mode. An operator would have to choose a setting without a reason to choose it.
- Replaces: D-278, D-742, D-743

The checks of D-742 and D-743 guarded a port that no longer opens without a certificate.

## D-807 tests only that the internal port stays closed without a certificate

- Date: 2026-12-18
- Stage: 4
- Decision: P5a adds one conformance test: a process without `identity` opens no internal port.
  Tests that named their caller by the header call with a certificate of a test CA instead, and keep their outcomes.
- Rejected: New tests of the mTLS port with forged certificates. The TLS stack of the Go standard library checks the chain.
- Replaces: none

## D-808 prints the defaults of a single binary

- Date: 2026-12-18
- Stage: 4
- Decision: `konfidence config defaults` leaves out `identity` and `core.listen.internal`. Both need certificates, so the printed file describes a single binary.
- Rejected: Empty certificate paths under `identity`, which stop every start that copies them.
## D-793 builds sudo mode in P4b

- Date: 2026-12-18
- Stage: 4
- Decision: P4b builds sudo mode with the dialog "Confirm it's you" (D-757, D-759).
  A reset, a removal, and Administrator changes need it (D-780, D-781).
  A login starts sudo mode. The dialog renews it with a passkey or an authenticator code, and "End now" ends it.
  The configuration file sets its length for the installation, 1 h by default (D-451).
- Rejected: A fresh login in place of sudo mode until P4c, because P4c would replace it.
- Replaces: D-747 in part, for sudo mode in P4c

P4b protects three actions: the reset of a member, the removal of a member, and changes of Administrator.
P4c uses the same sudo mode for the changes of the own login (D-752) and for leaving an organisation (D-762).

## D-794 keeps the audit log out of P4b

- Date: 2026-12-18
- Stage: 4
- Decision: P4b writes no audit log. The audit entry of D-781 follows with the audit log of Q-398.
- Rejected: Log lines as a stand-in for the audit log.
- Replaces: D-781 in part, for the audit log in P4b

## D-795 records the data of the session list in P4b

- Date: 2026-12-18
- Stage: 4
- Decision: P4b stores what the session list of D-753 shows. That is browser and system from the user agent, and the IP address at login.
  It also stores the login time and the last activity.
  The core writes the last activity at most once a minute. The account stores the time of its last login for the member list (D-778).
  The member page shows the live sessions of a member. The own Sessions page stays in P4c.
- Rejected: The last login and the sessions as empty columns until P4c.
## D-855 ships the job catalog empty in P5b

- Date: 2026-12-18
- Stage: 4
- Decision: P5b ships `internal/jobs/catalog` without a queue, a kind, or a schedule.
  `jobstest` declares its own test kinds. Their arguments are well-known wrapper messages, such as `google.protobuf.StringValue`.
- Rejected: One real schedule now. No component handles a kind before the scanner (M1), and the core owns no queue.
- Replaces: none

The retention of the job table runs inside the broker and needs no kind.

## D-856 counts a superadmin as holding the right on the whole installation

- Date: 2026-12-18
- Stage: 4
- Decision: A job with an empty scope is visible to every superadmin, and to nobody else.
  A superadmin sees only such jobs. A member sees only jobs whose stored right they hold on the scope of the job.
  `BackgroundJobService` carries the access rule `OPEN_AUTHENTICATED`. Its handler filters each job.
- Rejected: A new permission `installation.operate`. A superadmin holds no binding (D-438), so nobody could hold it.
- Replaces: none

The handler check needs `access.Allowed` of P4b. The access spec lists `BackgroundJobService` among the RPCs whose handler checks its own permission, once P4b is on `v2`.

## D-857 moves the job metrics to M1

- Date: 2026-12-18
- Stage: 4
- Decision: Two job metrics come with M1: the dead jobs, and the age of the oldest available job.
  They arrive beside the alert of D-243 and the job screens.
- Rejected: Both metrics in P5b. Without a kind, they always read zero, and no test row covers them.
- Replaces: none

The core can export them through `CoreEnv.Meter` today. The runtime serves `/metrics` and pushes OTLP.

## D-858 tests the scope of a lease with the first component service

- Date: 2026-12-18
- Stage: 4
- Decision: P5b builds the lease check of the core.
  It leaves out the test row "a builder cannot read a release of another organisation".
  The first component service that reads scoped data adds that row, in M1 or M2.
- Rejected: A test service that exists only for this row.
- Replaces: none

A task in the backlog tracks the row.

## D-859 shortens three test rows of the job suite

- Date: 2026-12-18
- Stage: 4
- Decision: The row on database maintenance cuts a proxy in front of Postgres.
  The cut lasts longer than one lease of 2 s.
  The rows on schedules use periods of 1 s. The row on a retry without the right uses a Viewer.
- Rejected: Stopping the shared Postgres of the checkout for 45 s. Periods of 1 min, which stretch a run to minutes.
- Replaces: none

A Developer holds `release.create` (access spec §6), so a Developer could retry a dead build.

## D-860 answers aborted only for a token that no longer matches

- Date: 2026-12-18
- Stage: 4
- Decision: `Complete` answers `aborted` when the token no longer matches the job.
  It answers `failed_precondition` when the job holds another outcome under that token.
- Rejected: `aborted` for both. Jobs spec 0.5.0 said so in section 14, against its own section 8.
- Replaces: none

## D-861 carries the lease in the header Konfidence-Lease

- Date: 2026-12-18
- Stage: 4
- Decision: Every call of a handler to the core carries the header `Konfidence-Lease` with `<job ID>:<token>`.
  The jobs library puts the lease into the context of the handler. An interceptor of the runtime client sends it.
  An interceptor of the broker on the internal port checks the token.
  It puts the scope of the job into the context.
- Rejected: A lease field in every request message of every component service.
- Replaces: none

D-861 fills the gap of D-258, which named no carrier.

## D-862 hands the queues and schedules to the broker and the fake

- Date: 2026-12-18
- Stage: 4
- Decision: The broker and the fake job queue take their queues and schedules as input.
  Both default to `catalog.Queues()` and `catalog.Schedules()`.
  Both take the backoff of a failed attempt as an option for tests. Production keeps the backoff of D-247.
- Rejected: Test queues in the catalog of production.
- Replaces: none

The catalog is empty in P5b (D-855), so the suite needs queues of its own.
A row that fails a job 10 times would wait hours with the backoff of D-247.

## D-863 fixes the messages of a missed deadline and of an expired lease

- Date: 2026-12-18
- Stage: 4
- Decision: A handler past its deadline fails with "the handler ran past its deadline of <timeout>".
  The sweep fails an expired lease with "the lease expired; see the log of <owner>".
- Rejected: The general text "the handler failed" for both. It hides that the handler hung.
- Replaces: none

## D-864 checks the minimum period of a schedule in the catalog

- Date: 2026-12-18
- Stage: 4
- Decision: `jobs.Every` panics on a period below 1 s. `catalog.Schedules()` panics on a period below 1 min.
- Rejected: A floor of 1 min in `jobs.Every`. It forces the suite to run for minutes.
- Replaces: none

A bad schedule of the catalog still stops the program at start.

## D-865 runs the job suite through one driver

- Date: 2026-12-18
- Stage: 4
- Decision: `jobstest` defines a driver interface. The broker and the fake job queue each implement it.
  The suite of jobs spec section 15 runs only through that interface.
- Rejected: Two copies of the table.
- Replaces: none

## D-866 stops the scope of a job at the project in P5b

- Date: 2026-12-18
- Stage: 4
- Decision: `Enqueue` refuses a draft whose scope names an application, until the core stores applications.
- Rejected: An application ID that no scope chain resolves.
- Replaces: none

The scope chain of P4b runs from the project to the organisation.

## D-867 ends waiting claims at the next recheck after a drain starts

- Date: 2026-12-18
- Stage: 4
- Decision: A claim reads `runtime.DrainDeadline` on each claim recheck. Once a drain started, it answers empty.
  A waiting claim therefore ends at most one recheck, 1 s, after the start.
  A claim that arrives during the drain answers empty at once.
- Rejected: A new drain channel in the runtime.
- Replaces: none

## D-868 names the keys of the jobs section

- Date: 2026-12-18
- Stage: 4
- Decision: The core section holds `jobs.leaseTime`, `jobs.claimWait`, `jobs.claimRecheck`, and `jobs.sweep`.
  It also holds `jobs.retention.completed`, `jobs.retention.dead`, and `jobs.errorLength`.
  Every key is optional, with the default of D-253. A value MAY come from the environment through `${NAME}`.
- Rejected: Environment variables apart from the file. The file stays the one place that configures an installation (D-214).
- Replaces: none

No job setting is secret, so no key reads a file of its own.

## D-869 builds the API for background jobs after P4b

- Date: 2026-12-18
- Stage: 4
- Decision: P5b builds the broker, the library, the fake, and the suite first.
  `BackgroundJobService` and its two rows on rights come last, against the permission check of P4b on `v2`.
- Rejected: A check of its own in the broker, which P4b would replace.
- Replaces: none

Without P4b on `v2` at that point, the slice stops and asks the operator.

## D-870 ships no job screens in P5b

- Date: 2026-12-18
- Stage: 4
- Decision: P5b ships the API for background jobs, without a screen.
  The screens of D-243 and D-244 come with M1, from the Figma drafts of the MVP.
- Rejected: Screens in P5b. No real kind exists before the scanner (M1) and the builder (M2).
- Replaces: none

The SCIM mark and the SCIM rules of D-778, D-780, and D-785 wait for SCIM (D-395) and single sign-on (D-685).
A Todoist task tracks them.

## D-796 makes an invite carry its role, its scope, and its inviter

- Date: 2026-12-18
- Stage: 4
- Decision: An invite names one role, the organisation or one project as its scope, and the account that sent it. Accepting it writes the membership and the binding in one transaction.
  A project invite for an existing member adds the binding at once and creates no link (D-784).
  An invite on the organisation for an address with a membership ends in "Already a member" (D-782).
- Rejected: A binding that an Administrator grants after the person joined.
- Replaces: none

## D-797 keeps request IDs in a capability of their own

- Date: 2026-12-18
- Stage: 4
- Decision: The capability `request` of the core stores each request ID for 24 hours (public API spec §9).
  It keeps the caller, the method, a hash of the request, and the response.
  The handler writes the record in the transaction of its change.
- Rejected: Creates in P4b without a request ID.
- Replaces: none

## D-798 filters lists with one small expression language

- Date: 2026-12-18
- Stage: 4
- Decision: A list method MAY take a `filter` string. It joins terms with `AND`. A term is `field = "value"` for an exact match or `field : "text"` for a substring without regard to case.
  Each list method names its fields in its spec. An unknown field or a broken expression ends in `invalid_argument`.
- Rejected: Search and filter fields of their own per method. The full grammar of AIP-160 with `OR`, `NOT`, and comparisons.
- Replaces: none

The members list of D-778 is the first user: `text : "jonas" AND role = "developer"`.
Ordering stays fixed per method.

## D-799 names the spec of each new state of P4b

- Date: 2026-12-18
- Stage: 4
- Decision: The new spec `project` holds the projects, their description, and the last project of a person per organisation (D-776, D-789).
  The organisation spec holds the switch of D-784. The member spec holds invites, the member list, resets, removals, and "log out everywhere" (D-778, D-780, D-781).
  The account spec holds the end of a membership, the session data, and the invite columns. The binding and access specs hold the roles and the check.
- Rejected: The last project on the membership of the account spec, because `account` would then depend on `project`.
- Replaces: none

## D-800 lets inactive parts of the shell send no request

- Date: 2026-12-18
- Stage: 2
- Decision: Search and Approvals in the top bar show as disabled controls. Fleet, Insights, and the later sections of the project settings open an empty canvas.
  "Account settings" and the link on the own member page open `/account/overview`.
  That page is empty and uses the settings layout with a back link (D-749).
  None of these pages sends a request beyond the shell.
- Rejected: Hidden entries, because D-787 and D-790 draw them all. A note that names a later slice (D-776).
- Replaces: none

## D-801 offers fixed steps for the session length and the idle limit

- Date: 2026-12-18
- Stage: 2
- Decision: The session length offers 1, 2, 4, 8, 12, and 24 h. The idle limit offers off, 15 min, 30 min, 1 h, 2 h, 4 h, and 8 h.
- Rejected: Free input of a duration.
- Replaces: none

D-801 refines D-758 and answers R3-1 of the P4c drafts.

## D-802 restores each notice setting when "Turn off all" ends

- Date: 2026-12-18
- Stage: 2
- Decision: When a person turns "Turn off all" off again, each event type returns to the setting it had before.
- Rejected: Every event type on after "Turn off all" ends.
- Replaces: none

D-802 refines D-754 and answers R3-2.

## D-803 shows the new address partly hidden in the mail to the old address

- Date: 2026-12-18
- Stage: 2
- Decision: The mail "Address change started" shows the new address partly hidden.
- Rejected: The full new address. No new address at all.
- Replaces: none

D-803 refines D-763 and answers R3-3.

## D-804 offers no cancel for a pending address change

- Date: 2026-12-18
- Stage: 2
- Decision: The page of a pending address change has no button "Cancel change".
- Rejected: A button "Cancel change", which the operator found not needed.
- Replaces: none

D-804 refines D-760 and answers R3-4.

## D-809 closes the gaps of invites, resets, and own actions

- Date: 2026-12-18
- Stage: 4
- Decision: A new invite ends the earlier invite of the same organisation, address, and scope. An invite with the role Administrator needs sudo mode.
  A new membership ends every live member reset link of the account. Nobody removes, resets, or logs out themself through the member calls.
  A Project owner lists the open invites of their project.
- Rejected: One live invite per organisation and address, because two projects may invite the same person.
  A reset link that a later membership leaves usable, because it would bypass D-780.
- Replaces: D-648 in part, for invites per scope

The own member page links to the account settings instead (D-785). Leaving an organisation is P4c (D-755).
D-809 refines D-778, D-780, D-781, and D-796.

## D-810 ends P4b with a fast-forward of the local v2

- Date: 2026-12-18
- Stage: 4
- Decision: P4b runs on the branch of its worktree and ends with a fast-forward of the local `v2`. It opens no pull request. A push waits for the word of the operator.
- Rejected: The branch `feat/projects-and-roles` and a pull request of D-561 for this slice.
- Replaces: D-561 in part, for P4b

The operator chose this on 2026-12-18.

## D-811 lets a superadmin reset a member by address

- Date: 2026-12-18
- Stage: 4
- Decision: The organisation page of a superadmin offers "Reset a member" with an address field. The reset of D-780 then reaches a member of several organisations.
- Rejected: A reset of such a member through the API only. A member list for superadmins, because they see organisations from the outside (D-393).
- Replaces: none

An address without a membership in that organisation answers like a missing member.
The operator approved this at gate A of P4b on 2026-12-18.

## D-812 applies the switch for project owners to role changes too

- Date: 2026-12-18
- Stage: 4
- Decision: A Project owner changes the roles of their project only while the switch of D-784 is on. The switch holds for the binding calls as for invites.
- Rejected: Binding calls that bypass the switch, because D-784 covers existing members of the organisation.
- Replaces: none

D-812 answers a question of the test agents of P4b. D-812 refines D-784.

## D-813 shows an Administrator every live session of a member

- Date: 2026-12-18
- Stage: 4
- Decision: The member page lists every live session of the person, also the sessions of other organisations.
- Rejected: Only a count and the last activity, because ending sessions acts on every organisation too (D-781).
- Replaces: none

D-813 answers a finding of the final review of P4b. D-813 refines D-795.

## D-814 checks the switch and the inviter again when a person accepts an invite

- Date: 2026-12-18
- Stage: 4
- Decision: Accepting an invite to a project grants its role only while the inviter still may grant it.
- Rejected: A role fixed when the invite was created, because a demoted inviter keeps the power for seven days.
- Replaces: none

D-814 answers a finding of the final review of P4b. The code follows in a later slice.

## D-815 opens the full screen when no landing project exists

- Date: 2026-12-18
- Stage: 4
- Decision: `/<slug>` without a landing project shows the full screen of D-791. The project switcher chooses among projects.
- Rejected: A tile page "Select project", because an empty landing already means no readable project.
- Replaces: none

D-815 answers a finding of the final review of P4b. D-815 refines D-789.

## D-816 makes the Figma frame the visual spec of a page

- Date: 2026-12-18
- Stage: 4
- Decision: The web spec names the Figma frame of each layout and control. Gate B of a slice compares a screenshot of each built page with its frame.
- Rejected: Specs that list controls and behaviour only, which let P4b ship a shell unlike its drafts.
- Replaces: none

D-816 follows a review of the shell after P4b. The skill `feature-delivery` carries the check.

## D-817 gives every navigation entry its icon from one Figma set

- Date: 2026-12-18
- Stage: 4
- Decision: Every entry of a sidebar, a settings section list, and the user menu shows its 16 px icon. The icons come from the Figma components "Icon/…". One `Icon` component in the UI holds them.
- Rejected: Icons drawn per component, and entries without icons.
- Replaces: none

## D-818 draws the top bar of frame P2 with disabled search and approvals

- Date: 2026-12-18
- Stage: 4
- Decision: The search is a wide disabled field "Search applications, landscapes, releases" with the hint ⌘K. The disabled "Approvals" button sits on the right beside the avatar and shows no count until approvals exist.
- Rejected: A count on the disabled button, which would count nothing.
- Replaces: none

D-818 refines D-787 and D-800.

## D-819 shows the description of each project in the project menu

- Date: 2026-12-18
- Stage: 4
- Decision: Each row of the project menu shows the name and, when set, the description. The current project carries the selection colour and a check mark. "New project" carries a plus.
- Rejected: Names only.
- Replaces: none

D-819 follows frame P2a and refines D-788.

## D-820 shows the Roles page as the permission matrix of frame P13

- Date: 2026-12-18
- Stage: 4
- Decision: The Roles page is a table with one row per permission group and one column per built-in role. A cell reads "Organisation", "Own projects", or "—". The UI computes the cells from `ListRoles` and a fixed map from group to permissions.
- Rejected: One row per role with the raw permission names, which a person cannot read.
- Replaces: none

D-820 follows frame P13 `213:877` and refines D-779.

## D-821 gives applications, landscapes, and grants a core spec each

- Date: 2026-12-18
- Stage: 3
- Decision: `controlplane/core/internal/application/SPEC.md` holds applications, their sources, and the value levels. `landscape/SPEC.md` holds landscapes and the approval of their enrolment. `grant/SPEC.md` holds grants.
- Rejected: One spec for all three, because one package writes each table.
- Replaces: none

The specs and the Figma page of the application flow grow together, before any plan.

## D-822 creates an application through a wizard

- Date: 2026-12-18
- Stage: 8
- Decision: A person creates an application in a wizard. Its steps cover the repositories, the values, the target landscapes, and the rollout graph.
- Rejected: Normal pages with empty states, as D-635 chose for the installation. One application needs several repositories, values, landscapes, and a graph before it works.
- Replaces: none

D-635 keeps holding for the steps after the setup of an installation.
D-829 keeps a draft when a person leaves the wizard halfway. D-830 drops the values step.

## D-823 shows every source kind and enables Git only

- Date: 2026-12-18
- Stage: 3
- Decision: A source picks its kind from Git, OCI, and HTTP from the first version. Version 0.1.0 enables Git only and shows OCI and HTTP disabled.
- Rejected: A Git-only form that gains a kind field later.
- Replaces: none

D-823 refines D-491 and D-504.

## D-824 gives an application one chart source and ranked values sources

- Date: 2026-12-18
- Stage: 3
- Decision: An application has exactly one chart source and zero or more values sources. Each source names a repository, a branch or a tag pattern, and its configured paths.
- Rejected: Sources without a role, which leave the chart ambiguous.
- Replaces: none

D-824 applies D-506 and D-501. D-077 ranks the values sources.

## D-825 creates a credential inside the wizard

- Date: 2026-12-18
- Stage: 8
- Decision: The source step of the wizard creates a new credential in place. It also offers the existing credentials of the project.
- Rejected: A link to the project settings, which breaks the wizard.
- Replaces: none

## D-826 shows the whole rollout graph from the first moment

- Date: 2026-12-18
- Stage: 8
- Decision: The wizard defines the rings, so the overview of a new application shows its whole graph. Each ring that no rollout has reached shows the state "never used".
- Rejected: An overview that hides the graph until the first release.
- Replaces: none

D-826 refines D-100. D-103 keeps the editor of the graph in the settings.

## D-827 lets every project deploy to a landscape in open-deploy mode

- Date: 2026-12-18
- Stage: 2
- Decision: A landscape runs in open-deploy mode by default. Every project of its organisation then deploys to it without a grant. A landscape admin MAY switch to grant mode, where D-040 and D-443 apply.
- Rejected: A grant for every pair of project and landscape. The approval of the enrolment already admitted the landscape to the organisation (D-344).
- Replaces: D-040 in part, for landscapes in open-deploy mode

D-827 also narrows D-078: a grant limits a project only on a landscape in grant mode.

## D-828 draws the application flow on the Figma page "Applications · 2026-12"

- Date: 2026-12-18
- Stage: 8
- Decision: The frames of the flow carry the IDs A1 and up, and their states AT1 and up. Each frame has a caption with its decisions, as on the page "Projects and roles · 2026-12".
- Rejected: Continuing the P series of the projects slice.
- Replaces: none

The section list of the application settings is a first draft for a joint review.

## D-829 keeps a draft of the application wizard for its author

- Date: 2026-12-18
- Stage: 8
- Decision: The application wizard keeps a draft for the person who started it. The Applications page lists the draft until that person finishes or discards it.
- Rejected: A wizard that loses its input when the person leaves, which D-635 feared.
- Replaces: none

D-829 answers Q-547.

## D-830 leaves the values out of the wizard of version 0.1.0

- Date: 2026-12-18
- Stage: 8
- Decision: The wizard has five steps: application, sources, landscapes, rollout graph, and review. A person sets values in the application settings after the create.
- Rejected: A values step with a preview of the merged values. The preview needs the chart and the values sources, which no scan has read yet.
- Replaces: D-822 in part, for the values step

## D-831 sends the approval request of a grant-mode landscape on the first deploy

- Date: 2026-12-18
- Stage: 2
- Decision: The wizard lets a person pick a landscape or group in grant mode. Its landscape administrator receives a request to approve the application on its first deploy there. Nobody requests it by hand.
- Rejected: A "Request grant" button that a Project owner presses before the wizard can go on.
- Replaces: D-443 in part, for landscapes that an application targets

D-831 refines D-827. D-833 lets the approval cover the whole project.

## D-832 names the HTTPS token a Personal Access Token in the UI

- Date: 2026-12-18
- Stage: 8
- Decision: The credential form offers GitHub App, Personal Access Token, and SSH key.
- Rejected: "HTTPS token", which GitHub users do not recognise.
- Replaces: none

D-832 names the credential of D-504.

## D-833 lets one approval of a grant-mode landscape cover the whole project

- Date: 2026-12-18
- Stage: 2
- Decision: The approval that D-831 requests creates the grant between the project and the landscape. Every later application of that project deploys there without a new request.
- Rejected: One approval per application.
- Replaces: none

D-833 answers Q-548. D-040 keeps one grant per project and landscape.

## D-834 gives project repositories and credentials a spec of their own

- Date: 2026-12-18
- Stage: 3
- Decision: `controlplane/core/internal/repository/SPEC.md` holds the repositories of a project and the metadata of their credentials. The keyring keeps every secret. A source names a repository by its ID.
- Rejected: Repositories inside the application spec. The scanner scans a repository once per project (D-520).
- Replaces: D-821 in part, for repositories and credentials

## D-835 puts the rollout graph into the application spec

- Date: 2026-12-18
- Stage: 3
- Decision: The package `application` writes the rings and the edges of each application. The promoter only reads them.
- Rejected: A spec of its own for the graph. The wizard would then need a second call besides the create.
- Replaces: D-821 in part, for rings and edges

D-835 applies D-418.

## D-836 creates an application with its whole body in one transaction

- Date: 2026-12-18
- Stage: 3
- Decision: The wizard keeps its draft as one JSON document per author and project. `CreateApplication` takes the application, its sources, its rings, and its edges. It carries a `request_id`, writes everything in one transaction, and deletes the draft.
- Rejected: One call per part, which leaves half an application after a failure.
- Replaces: none

D-836 implements D-829 and applies D-541.

## D-837 keeps every secret out of a draft

- Date: 2026-12-18
- Stage: 3
- Decision: "Create credential" in the wizard hands the secret to the keyring at once. The draft keeps only the ID of the credential.
- Rejected: A secret inside the draft until the create.
- Replaces: none

D-837 applies D-825 and D-079.

## D-838 counts open-deploy mode as a grant to every project

- Date: 2026-12-18
- Stage: 2
- Decision: A landscape in open-deploy mode counts as granted to every project of its organisation. A landscape in grant mode counts as granted only after an approval (D-833). Only an Administrator switches the mode.
- Rejected: A rule for open deploy beside the grant, which would change the access spec in two places.
- Replaces: none

D-838 keeps rule 9 of the access spec unchanged, and implements D-827.

## D-839 stores no landscape selection apart from the rings

- Date: 2026-12-18
- Stage: 3
- Decision: The rings of an application hold its landscape groups and single landscapes (D-118). The draft keeps the landscapes that no ring holds yet. A create fails while one is left over.
- Rejected: A stored selection beside the rings, which could disagree with them.
- Replaces: none

## D-840 keeps values as immutable versions per level and scope

- Date: 2026-12-18
- Stage: 3
- Decision: Each save of values on a level and scope adds a version and changes no earlier one. The package `application` owns them.
- Rejected: Values that change in place. A change of values makes a release (D-032), and the values rollout needs history (D-511, D-513).
- Replaces: none

## D-841 keeps the name of an application unique in its project

- Date: 2026-12-18
- Stage: 3
- Decision: Two applications of one project MUST NOT share a name. `kden` names an application by its name.
- Rejected: Free names as for projects (D-638), which would make a name in `kden` ambiguous.
- Replaces: none

D-841 answers Q-549.

## D-842 lets whoever manages landscapes create them and set their labels

- Date: 2026-12-18
- Stage: 2
- Decision: The permission `landscape.manage` creates a landscape, opens its pairing screen, sets its labels, and switches its deploy mode. An Administrator holds it. The landscape operator on the cluster needs none of it.
- Rejected: Labels that the bridge reports. A landscape operator role in the control plane.
- Replaces: D-838 in part, for who switches the deploy mode. `landscape.manage` replaces `landscape.enrol` of the access spec

D-842 answers Q-550 and Q-552. Q-555 asks which bindings besides the Administrator may carry it.

## D-843 puts each landscape and group into one ring of an application at most

- Date: 2026-12-18
- Stage: 3
- Decision: One landscape or landscape group appears in at most one ring of one application. A create or a graph change that breaks this fails.
- Rejected: A landscape in two rings, which would deploy it twice in one rollout.
- Replaces: none

D-843 answers Q-551.

## D-844 keeps projects running when a landscape switches to grant mode

- Date: 2026-12-18
- Stage: 2
- Decision: A switch to grant mode approves a grant for every project with a slot on the landscape. Nothing that runs stops.
- Rejected: Requests for every project, which would hold back their next deploy.
- Replaces: none

D-844 answers Q-553.

## D-845 lists every landscape in the wizard and marks grant-mode ones inactive

- Date: 2026-12-18
- Stage: 8
- Decision: The wizard lists every landscape and group of the organisation with name and labels. A landscape in grant mode without an approved grant shows as inactive and stays selectable (D-831).
- Rejected: A wizard that hides landscapes without a grant.
- Replaces: none

D-845 answers Q-554. Rule 9 of the access spec needs a change for it.

## D-846 gives landscape.manage to Administrators and custom roles only

- Date: 2026-12-18
- Stage: 2
- Decision: Only the Administrator role carries `landscape.manage` among the built-in roles. A custom role on the organisation MAY carry it too.
- Rejected: A built-in role "Landscape manager". A binding on a project that reaches landscapes.
- Replaces: none

D-846 answers Q-555 and refines D-842.
## D-871 lets a finishing method complete its job through broker.Finish

- Date: 2026-12-18
- Stage: 4
- Decision: The broker offers `Finish(ctx, tx)` for the finishing methods of component services.
  It reads the lease from the context, locks the job in the transaction of the result, and completes it.
  It answers `aborted` when the token no longer holds the lease. It succeeds again for a job that it already completed under that token.
- Rejected: A token check in each component service, which a new service could forget.
- Replaces: none

Jobs spec section 7.1 asks for the check in the transaction that stores the result. No function offered it.

## D-872 lets the API for background jobs filter each job in its handler

- Date: 2026-12-18
- Stage: 4
- Decision: `ListJobs`, `GetJob`, and `RetryJob` carry `OPEN_AUTHENTICATED`, and their handlers check each job with `access.Allowed`.
  `ListJobs` names no scope of its own. It lists only the jobs that the caller may see.
  A job that the caller may not see answers `not_found`, also when the caller can read its project.
- Rejected: A `Member` rule, which answers `not_found` to a superadmin. A required organisation, which hides the jobs of the installation.
- Replaces: none

The access spec of P4b allows a handler check only beside a `Member` rule. Its next version adds these three RPCs as a second exception.

## D-873 returns the IDs of enqueued jobs and lets the core read one job

- Date: 2026-12-18
- Stage: 4
- Decision: `broker.Enqueue` returns the IDs of its jobs, in the order of the drafts.
  `broker.Get` reads one job with every field of jobs spec section 9 except `args` and `lease_token`.
- Rejected: A test that reads `broker.job` with its own SQL. The query tracer of the database spec forbids it.
- Replaces: none

The suite of D-865 needs both. `GetJob` of the API for background jobs reuses `Get`.

## D-874 fails a hung handler at its deadline and keeps its slot

- Date: 2026-12-18
- Stage: 4
- Decision: At the deadline of an attempt, the library reports the fail at once.
  It does so also when the handler ignores its context.
  The slot of that handler stays taken until the handler returns.
  The message writes the timeout in the form of Go, such as "the handler ran past its deadline of 1s".
- Rejected: Waiting for the handler to return. The sweep would then fail the job with another message.
- Replaces: none

A hung build therefore never exceeds the capacity of its subscriber.

## D-875 lets the database package hold one listening connection

- Date: 2026-12-18
- Stage: 4
- Decision: `db.Pool.Listen` holds one connection that runs `LISTEN <channel>`, and `Listener.Wait` returns each notification.
  The query tracer of the tests allows `LISTEN` of a channel of lowercase letters.
  `pg_notify` runs as a generated query of the broker.
- Rejected: A connection of the broker outside the pool. It would bypass the time limits and the tracer of the database spec.
- Replaces: none

The broker holds one `LISTEN jobs` connection per replica (jobs spec section 9). The database package offered none.

## D-876 lets a test start the drain of a context

- Date: 2026-12-18
- Stage: 4
- Decision: `runtime.WithDrain` returns a context and a function that starts its drain with a deadline.
  `runtime.DrainDeadline` of that context then returns the deadline.
- Rejected: A drain that only the process of the runtime can start. Runtimetest must set the deadline on `stop` (runtimetest spec section 5).
- Replaces: none

## D-877 breaks equal turns by the organisation served least recently

- Date: 2026-12-18
- Stage: 4
- Decision: Within one priority, the jobs of each organisation take turns in `run_at` order.
  Equal turns go first to the organisation that the broker served least recently in that queue and priority.
  The table `broker.turn` records that time. A claim round updates it in the transaction of its leases.
- Rejected: Turns counted inside one claim round only. A subscriber that claims one job at a time then starves every other organisation.
  Rejected too: the last lease time read from the job table, which loses it once a job ends.
- Replaces: none

D-877 makes D-270 hold across claim rounds and across replicas. A fresh review answered the question during the build of jobs-broker.

## D-878 binds a lease to its token, its deadline, and the owner of its queue

- Date: 2026-12-18
- Stage: 4
- Decision: The lease interceptor answers `aborted` only when the token differs from the token of the job.
  `Finish` and `Complete` judge the state, so a retried finishing method succeeds after a lost answer.
  A call with a lease, other than `JobService`, answers `aborted` once the deadline of the job has passed.
  A lease, `Heartbeat`, and `Complete` answer `permission_denied` to a component that does not own the queue of the job.
  The broker stores the outcome of each token, so another outcome under the same token answers `failed_precondition`.
- Rejected: `aborted` for every job that is not leased. A lost answer of a finishing method then fails a stored result.
- Replaces: none

The final review of jobs-broker found these gaps. The operator accepted the fixes at gate B.

## D-879 shows a job under a public ID and hides jobs of an application

- Date: 2026-12-18
- Stage: 4
- Decision: The public API names a job by a public ID with the prefix `job`.
  A job with an application stays hidden from everyone until the core stores applications.
  `ListJobs` checks rights only on the scopes of organisations that the caller belongs to.
  The core stores the message of a fail or a give-up as the component sends it.
  It trusts the component to keep that message public.
- Rejected: A check of every scope of the installation on each `ListJobs`. Its cost then grows with every tenant.
- Replaces: none

The final review of jobs-broker found these gaps. The operator accepted the fixes at gate B.

## D-880 keeps one bundle store per installation

- Date: 2026-12-18
- Stage: 4
- Decision: An installation has one S3 bucket as its bundle store, and the configuration file names it. Every object lies under the prefix of its organisation, which keeps the organisation wall.
- Rejected: One store per project. It breaks the sharing of blobs across projects (D-149).
- Replaces: D-148 and D-007, where they name the store of a project

D-880 answers ST-1.

## D-881 names every object by its content digest

- Date: 2026-12-18
- Stage: 4
- Decision: The key of an object is `orgs/<organisation ID>/blobs/sha256/<hex digest>`. The database records which release names which blob.
- Rejected: Keys by project, application, or release. A shared blob then needs several copies.
- Replaces: none

The organisation ID is its public ID (public API spec §6).
D-881 answers ST-2.

## D-882 lets only the core hold the credentials of the store

- Date: 2026-12-18
- Stage: 4
- Decision: The core hands out a presigned PUT link per digest for each upload. It hands out a signed GET link for each download. No other component holds credentials of the store.
- Rejected: Credentials of the store in the builder, which runs foreign charts.
- Replaces: none

The core never streams bundle bytes (D-148).
D-882 answers ST-3.

## D-883 makes the store refuse a body that does not match its digest

- Date: 2026-12-18
- Stage: 4
- Decision: A presigned PUT link signs the header `x-amz-checksum-sha256` with the expected digest. The store refuses a body with another checksum, with a changed header, or without the header.
- Rejected: A check after the upload alone. A worker could poison a shared blob of its organisation before the check runs.
- Replaces: none

Tests show the refusal on AWS S3 and on MinIO before the first release.
D-883 answers ST-4.

## D-884 lets the signer read the store only through signed links

- Date: 2026-12-18
- Stage: 4
- Decision: The signer reads the chart and the source values through signed GET links that `SignerService` returns. It holds no credentials of the store.
- Rejected: A second set of credentials of the store in the signer.
- Replaces: none

D-884 answers ST-5.

## D-885 tracks blobs in PostgreSQL with a numeric ID and a collection time

- Date: 2026-12-18
- Stage: 4
- Decision: The table `blob` holds one row per organisation and digest. Each row has a numeric ID, a size, a state, and a collection time. The state is pending, live, or deleting. The table `release_blob` links a release to the numeric IDs of its blobs.
- Rejected: The digest in every reference row. It needs 5.3 GB instead of 2.9 GB for 31 M references. Partitions or shards below about 300 M references.
- Replaces: none

A sizing run on PostgreSQL 18.7 modelled 50 organisations with 300 applications each.
Each application had 12 releases of 171 blobs, and releases shared 75 % of their blobs.
That gave 9.7 M blobs and 31 M references.
An existence check of 171 digests took 2.4 ms. An orphan scan of the whole installation took 2.1 s.
The threshold of 300 M references is an estimate, not a measurement.

A build claims the blobs it reuses until its deadline, so a collection cannot take them.
`FinishBuild` checks each new blob with a HEAD call, then marks every blob of the release live in one transaction.
A blob in the state deleting fails the build, and the build retries.
D-885 answers ST-6.

## D-886 deletes an unused blob in two steps after a grace period

- Date: 2026-12-18
- Stage: 4
- Decision: A daily job collects blobs. A blob goes 7 days after its last kept release dropped it. An upload of an unfinished build goes 24 h after its claim. The job marks a batch as deleting, deletes the objects, and then deletes the rows. A weekly scan finds blobs that no release names and no mark reached.
- Rejected: Deletion at the moment a release leaves the store. A build that reuses a blob at that moment loses it.
- Replaces: none

The core runs both jobs, because only the core holds credentials of the store (D-882).
A crash between the steps leaves rows in the state deleting, and the next run finishes them first.
D-886 answers ST-7.

## D-887 lets a project set the lifecycle rules of its releases

- Date: 2026-12-18
- Stage: 4
- Decision: The store keeps the newest N releases of each application, 10 by default, from 3 to 50. A maximum age MAY remove older releases, and it is off by default. Every release that a slot names stays, and so does every release that a person keeps by hand. The installation default lives in the configuration file. A project MAY override it on the page Bundle store, which also offers a cleanup with a preview.
- Rejected: A count that an administrator of the organisation sets (D-360). A read-only page Bundle store.
- Replaces: D-360, where an administrator of the organisation sets the count

The newest release of an application always stays.
A removal deletes the bundle of a release. The release stays in the history, and nobody can promote it again.
D-887 answers ST-8, ST-13, and ST-17.

## D-888 supports AWS S3 and MinIO with two ways to sign in

- Date: 2026-12-18
- Stage: 4
- Decision: The store works with AWS S3 and MinIO. It signs in through the ambient identity of its platform, or with a static key and secret. The configuration names neither product. The web identity of Konfidence follows with its own slice.
- Rejected: Other S3 implementations as supported targets. They stay best effort.
- Replaces: none

The ambient mode uses the default credential chain of the SDK, which covers EKS Pod Identity and IRSA.
MinIO runs in `task dev`, in the e2e tests, and in CI.
D-888 answers ST-9 and ST-15.

## D-889 uses one endpoint, and a second one only for links

- Date: 2026-12-18
- Stage: 4
- Decision: The store has one `endpoint`. An optional `presignEndpoint` serves the links for landscapes and defaults to `endpoint`.
- Rejected: Two required endpoints.
- Replaces: none

The control traffic of the core goes through the SDK to `endpoint`.
D-889 answers ST-10 and ST-16.

## D-890 leaves the encryption of stored values to the bucket

- Date: 2026-12-18
- Stage: 4
- Decision: Source values lie in the store as plain blobs. The bucket encrypts them at rest. Values are no secret store.
- Rejected: Encryption of value blobs with a key of the keyring.
- Replaces: none

D-890 answers ST-11.

## D-891 sets no quota on the store

- Date: 2026-12-18
- Stage: 4
- Decision: The MVP sets no quota. The page Bundle store shows the space that a project uses.
- Rejected: Quotas per organisation or per project in the MVP.
- Replaces: none

D-891 answers ST-12.

## D-892 places the store in the capability `blob` of the core

- Date: 2026-12-18
- Stage: 4
- Decision: The package `controlplane/core/internal/blob` implements the store, and its spec lies beside it.
- Rejected: The package name `store`, which the layout spec bans.
- Replaces: none

D-892 answers ST-14.

## D-893 builds the signer inside the core first

- Date: 2026-12-18
- Stage: 9
- Decision: The first slice runs the signer in the process of the core (D-177). The spec also defines the signer as its own process for split mode.
- Rejected: The separate process first.
- Replaces: none

D-893 answers SG-1.

## D-894 gives the signer its own KEK and reads the root from files

- Date: 2026-12-18
- Stage: 4
- Decision: The signer wraps the keys of every keyset with its own KEK. The core stores the wrapped keys and cannot unwrap them. Root keys come from files, such as a mounted Kubernetes Secret. The MVP reads no key from a KMS.
- Rejected: The KEK of the keyring, which lives in the core and parses outside input (D-079). A KMS for the root in the MVP.
- Replaces: D-352 for the MVP, where it names a KMS

A KMS follows in the order of D-736.
D-894 answers SG-2, SG-5, and SG-18.

## D-895 makes `konfidence signer keys init` create the root and the KEK

- Date: 2026-12-18
- Stage: 4
- Decision: The command creates the KEK file of the signer. It also creates the root key file, or N root files with a threshold. It never overwrites a file. Jobs create the keysets of the organisations.
- Rejected: A command that also creates the keyset of each organisation. It runs before setup, when no organisation exists.
- Replaces: none

D-895 refines D-198 and answers SG-3 and SG-17.

## D-896 gives each organisation one keyset chain under one root

- Date: 2026-12-18
- Stage: 4
- Decision: One root signs for the whole installation. Each organisation has its own numbered keyset chain. A keyset holds the intent key, the manifest key, and the log key of its organisation.
- Rejected: One root per organisation.
- Replaces: none

D-896 refines D-081 and D-347, and D-899 removes the bundle key.
D-896 answers SG-4.

## D-897 rotates the keys of a keyset with a daily job

- Date: 2026-12-18
- Stage: 4
- Decision: A daily schedule finds every organisation whose newest keyset reached half-life. A job per organisation then creates new keys and the next keyset.
- Rejected: Rotation by hand.
- Replaces: none

D-897 answers SG-6.

## D-898 destroys a private key by deleting its wrapped copy

- Date: 2026-12-18
- Stage: 4
- Decision: At the end of its lifetime, the core deletes the wrapped private key. The public key stays in the older keysets.
- Rejected: Expired private keys kept for an audit.
- Replaces: none

D-898 fills in the destruction of D-349 and answers SG-7.

## D-899 ends signature verification at the bridge

- Date: 2026-12-18
- Stage: 6
- Decision: The bridge verifies the release manifest and the digest of every file before it hands anything to the engine. The engine verifies no signature. Konfidence signs no chart with cosign, and the keyset holds no bundle key.
- Rejected: Verification by Flux with a cosign key that an operator configures (D-110, D-362). A bridge that keeps that key current in Flux.
- Replaces: D-110, D-361, and D-362. It removes the bundle key from D-079, D-081, D-347, D-349, and D-383.

The engine pulls each chart by digest from the landscape registry, so a changed chart fails the pull.
Argo CD already worked that way (D-156).
D-899 answers SG-8, SG-9, SG-10, and SG-16.

## D-900 writes no signature to Rekor

- Date: 2026-12-18
- Stage: 6
- Decision: The signer writes no entry to Rekor or to another transparency service of Sigstore.
- Rejected: Rekor entries for every signature.
- Replaces: none

D-900 answers SG-11 and SG-18.

## D-901 specifies release signing first and intent signing after the log spec

- Date: 2026-12-18
- Stage: 9
- Decision: Version 0.1.0 of the signer spec covers keys, keysets, and release signing. Intent and checkpoint signing follow the spec of the transparency log.
- Rejected: One spec that waits for the log spec.
- Replaces: none

D-901 answers SG-12.

## D-902 gives the signer four queues

- Date: 2026-12-18
- Stage: 4
- Decision: The signer owns the queues `sign-release`, `sign-intent`, `sign-checkpoint`, and `keysets`. `SignerService` on the core finishes each job (D-555).
- Rejected: One queue, where a rotation of many organisations delays every release.
- Replaces: none

D-902 answers SG-13. The queue `keysets` carries the jobs of D-897 and D-903.

## D-903 creates the first keyset of an organisation by a job

- Date: 2026-12-18
- Stage: 4
- Decision: Creating an organisation enqueues its first keyset job in the same transaction. The daily schedule of D-897 also runs at each start of the core, and it catches organisations without a keyset.
- Rejected: A keyset that `konfidence signer keys init` creates.
- Replaces: none

D-903 answers SG-14 and SG-17.

## D-904 lets the signer spec own the vector of the keyset chain

- Date: 2026-12-18
- Stage: 5
- Decision: The signer spec owns the golden vector `keyset-chain` (D-464). Its signatures use deterministic ML-DSA.
- Rejected: Vectors that only the bridge spec owns.
- Replaces: none

D-904 answers SG-15.

## D-905 lets the signer compose the release manifest

- Date: 2026-12-18
- Stage: 3
- Decision: The signer composes the release manifest from the build record of the core. First it recomputes the digests of the chart and the source values, and the release hash. It returns the signed manifest, and the core writes it into the bundle store.
- Rejected: A manifest that the core or the builder writes, and that the signer only checks.
- Replaces: D-527, where the signer recomputes the digest of a stored manifest

D-905 answers SG-19.

## D-906 names a manifest by its payload and signs it again at each rotation

- Date: 2026-12-18
- Stage: 6
- Decision: A slot names the SHA-256 of the manifest payload, not of its signed envelope. A rotation signs the manifest of every kept release again with the new manifest key. The core publishes the new keyset only after it stored every new envelope. FetchFile returns the newest envelope.
- Rejected: Keysets that carry every older manifest key. Those keys would outlive the lifetimes of D-349.
- Replaces: none

A release can run for years (D-518), and a manifest key lives 180 days.
D-906 answers SG-20.

## D-907 rotates the intent, manifest, and log keys together

- Date: 2026-12-18
- Stage: 4
- Decision: Each rotation creates all three keys and one new keyset. An organisation gets a new keyset every 90 days.
- Rejected: A rotation per key, which numbers more keysets.
- Replaces: none

D-907 answers SG-21.

## D-908 ships a command that rotates the root

- Date: 2026-12-18
- Stage: 4
- Decision: `konfidence signer keys rotate-root` creates the next root files. The next keyset of each organisation then carries signatures of both roots. The signer warns from 60 days before the root stops signing.
- Rejected: An MVP without root rotation. Every installation would stop rotating keysets one year after its setup.
- Replaces: none

A scheduled job of the installation takes over the rotation later.
D-908 answers SG-22.

## D-909 gives each organisation its own transparency log

- Date: 2026-12-18
- Stage: 5
- Decision: Each organisation has one transparency log. The log key of its keyset signs its checkpoints, and the origin names the organisation.
- Rejected: One log per installation, whose checkpoint no organisation keyset could sign.
- Replaces: none

D-909 refines D-462 and answers SG-23.

## D-910 gives a signing job the priority of its build

- Date: 2026-12-18
- Stage: 4
- Decision: The job `SignRelease` takes the priority of its build. A release that a person started signs with the priority Interactive.
- Rejected: One fixed priority for every signing job.
- Replaces: none

D-910 answers SG-24 and extends D-508.

## D-847 builds the landscape tables in slice M1

- Date: 2026-12-18
- Stage: 9
- Decision: Slice M1 builds the landscapes and groups of the landscape spec, with `CreateLandscape` against a mocked enrolment. Slice M3 keeps bridge enrolment, the approval, deploy mode, and grants.
- Rejected: An application without rings until M3, which would break D-839 and the minimum of one ring.
- Replaces: none

The wizard of M1 needs landscapes for its rings (D-826).

## D-911 builds the capabilities `release` and `slot` with the bundle store

- Date: 2026-12-18
- Stage: 4
- Decision: The slice of the bundle store also builds two sibling capabilities of the core, `release` and `slot`. Each owns its schema and has its own spec. The capability `blob` reads both through their exports. It marks a removed bundle through a write function of `release`.
- Rejected: Release and slot tables inside the capability `blob`, which breaks one capability per package (D-285).
- Replaces: none

The layout spec already names the capability `release`.
D-911 answers the open owners of blob spec §15.

## D-912 fills the capabilities and engines of a manifest with constants for now

- Date: 2026-12-18
- Stage: 6
- Decision: The signer fills `capabilities` with the capability set of the newest bridge version. It fills `engines` with every engine that version supports. Both lists are constants of the repository.
- Rejected: A source per release now, such as the chart or a setting of the application.
- Replaces: none

A release then needs a bridge of the newest version, which the first landscapes run anyway.
A later decision gives each release its own lists (D-035, D-061).

## D-848 splits slice M1 into the API, the wizard, and the scanner

- Date: 2026-12-18
- Stage: 9
- Decision: M1 runs as three slices: `applications-api` (plan 10), `application-wizard` (plan 11), and `scanner` (plan 12). Plan 11 builds on plan 10. Plan 12 runs beside both.
- Rejected: One slice for M1. The graph editor of frame A5 matches the three capabilities in size. Gate B would hold the API back.
- Replaces: none

The API slice tests every rule through the public API before a page exists.

## D-913 encrypts Git credentials with an organisation key of the purpose GIT_CREDENTIAL

- Date: 2026-12-20
- Stage: 4
- Decision: The keyring encrypts the secret of a Git credential with a key of the purpose `GIT_CREDENTIAL`. Each organisation has one, with AES-256-GCM. The core creates it at the first `Encrypt` of the organisation. `Encrypt` takes up to 8 KiB for this purpose, and `Decrypt` never serves it.
- Rejected: One key of the installation, which lets a ciphertext move to another organisation (D-079). The limit of 1 KiB, which refuses a GitHub App key and an RSA SSH key.
- Replaces: none

The scanner slice adds the hand-over to a worker (D-735).

## D-914 creates a landscape without a bridge in slice M1a

- Date: 2026-12-20
- Stage: 9
- Decision: In M1a, `CreateLandscape` writes a landscape in the state `PENDING` and calls no bridge. The landscape has no fingerprint and no one-time code. M3 builds the enrolment over the bridge port. Its tests enrol through a mock bridge that runs as a binary of its own.
- Rejected: A mocked enrolment inside the core. The mock bridge in M1a, which pulls the bridge port into the API slice.
- Replaces: D-847 in part, for the mocked enrolment

Until M3 no landscape is enrolled, so every group counts zero members. The test "a group follows its labels" moves to M3.
M3 also decides how the create returns the one-time code. The request spec stores no answer that holds a secret.

## D-915 extends the scope chain to applications and landscapes

- Date: 2026-12-20
- Stage: 2
- Decision: The scope chain of an application is the application, its project, and its organisation. The chain of a landscape is the landscape and its organisation. A method on one landscape names `landscape_id` as its scope field.
- Rejected: An `organisation_id` in every request on one landscape, which a client repeats and the core checks against the landscape.
- Replaces: none

Landscape groups join the chain of a landscape together with bindings on groups (D-432).

## D-916 checks the permission of SaveValues in its handler

- Date: 2026-12-20
- Stage: 2
- Decision: `SaveValues` carries `Member{project_id}`. Its handler checks `values.edit` with `access.Allowed` before any write: on the application, or on the project for the level `PROJECT`.
- Rejected: `values.edit` on the project for every level, which ignores a later binding on an application. Two methods for one save.
- Replaces: none

## D-917 lets a handler find a stored answer before it calls another component

- Date: 2026-12-20
- Stage: 3
- Decision: `request.Find` reads the live record of a key and fills the response, without a lock. A handler that calls another component before its transaction calls `Find` first, then the component, then `Do`. `CreateCredential` works this way.
- Rejected: The keyring call inside `run`, which the request spec forbids. A credential ID derived from the request ID.
- Replaces: none

Two retries at the same moment can both call the keyring. `Do` keeps the first, and the second ciphertext is dropped.

## D-918 creates a repository without a request ID and a landscape group with one

- Date: 2026-12-20
- Stage: 3
- Decision: `CreateRepository` takes no `request_id`, because a known URL already returns the first repository. `CreateLandscapeGroup` takes a `request_id` and calls `request.Do`.
- Rejected: A request ID on `CreateRepository`, whose record would change nothing.
- Replaces: none

## D-919 counts an open-deploy landscape as granted until grants exist

- Date: 2026-12-20
- Stage: 2
- Decision: Until slice M3 builds grants, every landscape runs in open-deploy mode. "Granted to a project" then means `deploy_mode` is `OPEN_DEPLOY`. `landscape.read` on any project of the organisation reads the full state of every landscape.
- Rejected: Hiding the full state of every landscape until grants exist.
- Replaces: none

D-919 applies D-838. M3 adds approved grants.

## D-920 keeps the organisation in the request of a method on one landscape

- Date: 2026-12-20
- Stage: 2
- Decision: A method on one landscape names `landscape_id` as its scope field. Its request also carries `organisation_id`, which the REST path needs (D-543). A landscape of another organisation ends in `not_found`.
- Rejected: An exception from D-543 for landscapes, which gives one resource another path form.
- Replaces: D-915 in part, where it rejects the `organisation_id`

## D-921 lets a Developer draw the first rollout graph only

- Date: 2026-12-20
- Stage: 2
- Decision: `ReplaceGraph` needs `rollout.edit`. `CreateApplication` needs only `application.edit`, although it writes the first graph.
- Rejected: `application.edit` on `ReplaceGraph`, which lets a Developer redraw the graph against D-416. `rollout.edit` on the create, which stops a Developer in the wizard.
- Replaces: none

## D-922 lets SetLabels replace every label of a landscape

- Date: 2026-12-20
- Stage: 3
- Decision: `SetLabels` takes the whole set of labels and replaces the stored one. A label that the request leaves out goes away.
- Rejected: Merging into the stored labels, which needs a second way to remove one.
- Replaces: none

D-922 answers Q-556.

## D-923 keeps a ring and its values as long as its name stays

- Date: 2026-12-20
- Stage: 3
- Decision: `ReplaceGraph` matches rings by name. A ring whose name stays keeps its ID and its values. Values of a removed ring stay stored, and no list shows them. A new name is a new ring.
- Rejected: New rings on each change of the graph, which detaches every value of a ring. Deleting the values of a removed ring, against D-840.
- Replaces: none

## D-924 takes only YAML files as paths of a values source

- Date: 2026-12-20
- Stage: 3
- Decision: Each path of a values source ends in `.yaml` or `.yml`.
- Rejected: Any path, whose mistake shows only in a later scan.
- Replaces: none

## D-925 gives the wizard, the overview, and the settings of an application their own paths

- Date: 2026-12-20
- Stage: 8
- Decision: Below `…/applications`, the wizard lives at `new/<step>`, the overview at `<a>`, and the settings at `<a>/settings/<section>`. A step beyond the one a person reached leads back to the reached one.
- Rejected: One path for the whole wizard, which breaks the back button of the browser.
- Replaces: none

D-925 applies D-402 and D-638.

## D-926 lets the wizard slice build the General and Sources settings

- Date: 2026-12-20
- Stage: 8
- Decision: The slice `application-wizard` builds the settings of an application for name, description, and sources. General follows frame P3 `211:158`, and Sources follows A9 `249:950`. Every other section is an inactive page.
- Rejected: A wizard without any way to edit the application afterwards. The graph editor of D-103 in the same slice.
- Replaces: none

## D-927 keeps step A4 usable without a landscape

- Date: 2026-12-20
- Stage: 8
- Decision: Without a landscape and a group, the step shows "No landscapes yet". It names the Administrators as the people who add them. `Continue` stays disabled, and the draft stays.
- Rejected: A link to a page that no slice has built yet.
- Replaces: none

## D-928 draws the rollout graph with its own SVG

- Date: 2026-12-20
- Stage: 8
- Decision: The UI draws the graph with its own SVG and React Aria controls, and places the rings itself. Every edit has a control outside the drawing. The API stores no position, so "Arrange" of frame A5 goes away.
- Rejected: A graph library, which adds a dependency and its own keyboard model for at most 50 rings.
- Replaces: none

## D-929 gives the draft of the wizard version 1

- Date: 2026-12-20
- Stage: 8
- Decision: The body of a draft is `{version, application, sources, landscapes, graph}`. The wizard saves it on each change of the step and after each create in place. It also saves 2 s after the last edit. Saves run one at a time, and the create waits for them. A draft that the UI cannot read can only be discarded.
- Rejected: A save on every key. Parallel saves, where a late one brings the draft back after the create.
- Replaces: none

D-929 applies D-829 and D-836.

## D-930 moves the input rules of applications and repositories into the schema

- Date: 2026-12-20
- Stage: 3
- Decision: CEL holds every rule that it can express at a bounded cost. The check for a cycle, the parse of YAML, and the shape of a secret stay in Go. So does the rule that a landscape or group sits in one ring only, because CEL compares every pair. A rule on the number of sources sits on the create and on the replace, not on `Application`.
- Rejected: A rule on `Application` itself, which refuses every partial update.
- Replaces: none

D-930 answers finding F-3 of plan 10 and refines D-540.

## D-931 refuses a NUL character in every request

- Date: 2026-12-20
- Stage: 3
- Decision: The validation step of the core refuses a request that holds U+0000 in any string. Map keys and JSON documents count too. It answers `INVALID_REQUEST`.
- Rejected: A rule per field, which the next field forgets. PostgreSQL stores no NUL in `text` or `jsonb`, so each such request ended in `internal`.
- Replaces: none

D-931 answers finding F-4 of plan 10.

## D-932 lets an update leave out every field outside its mask

- Date: 2026-12-20
- Stage: 3
- Decision: An update needs no value in a field outside its mask. A value that it carries there still obeys the rule of the field. A create still needs the name.
- Rejected: A full resource in every update.
- Replaces: none

D-932 answers finding F-4 of plan 10 and refines D-538.

## D-933 shows the wizard and the graph in one column on a narrow screen

- Date: 2026-12-20
- Stage: 8
- Decision: Below 1024 px, the line "Step 2 of 5" replaces the list of steps. The fields stack. Below 640 px, the graph becomes a list of rings in rollout order. Each ring names the rings it deploys after.
- Rejected: Frames at 320 px for each page. A drawing that needs scrolling in two directions.
- Replaces: none

The design check compares the pages at 320 px with this rule.

## D-934 shows only data that the API holds

- Date: 2026-12-20
- Stage: 8
- Decision: The list and the overview leave out what no API returns yet. Frames A7 and A10 also show a state, a release, a scan time, an author, and the last change. The overview shows the time of the create and "No releases yet". The Releases tab is inactive, and "Edit rings" stays hidden until the graph editor exists.
- Rejected: Sample data, or fields that the API gains before a slice fills them.
- Replaces: none

## D-935 promises no release in the review

- Date: 2026-12-20
- Stage: 8
- Decision: The review says that Konfidence creates the application, and that its rings stay unused until the first release. The text of frame A6 returns with the slice that builds the release.
- Rejected: The text "perform its initial release" of frame A6, which nothing fulfils yet.
- Replaces: none

## D-936 leaves the soak time out of the wizard

- Date: 2026-12-20
- Stage: 8
- Decision: The panel of a ring holds its name, what it holds, and the rings it deploys after. The last two take several values.
- Rejected: The field "Soak time" of frame A5. The application spec excludes soak times.
- Replaces: none

## D-937 counts landscapes by their labels in the UI

- Date: 2026-12-20
- Stage: 8
- Decision: The UI reads every landscape of the organisation and counts those whose labels match a group. Each landscape counts once, also in two groups and while its enrolment is pending.
- Rejected: The count of enrolled members, which is 0 until M3. A sum of the groups, which counts a shared landscape twice.
- Replaces: none

## D-938 shows and changes the credential of a known repository

- Date: 2026-12-20
- Stage: 8
- Decision: The source form shows the stored credential of a repository that the project already knows. Another choice changes the repository through `UpdateRepository`. A note says first that this affects every application with that repository.
- Rejected: A choice that `CreateRepository` ignores without a word.
- Replaces: none

## D-939 starts the graph with one ring per picked target

- Date: 2026-12-20
- Stage: 8
- Decision: Picking a landscape group or a landscape creates a ring with its name and no edge. The review warns how many rings start at the same time.
- Rejected: Guessed edges. An empty graph, which a person fills by hand.
- Replaces: none

D-939 applies D-839.

## D-940 lets every feature import the session feature

- Date: 2026-12-20
- Stage: 8
- Decision: `features/session` is the one feature that other features import. It holds the guard of every page, the current project, and the breadcrumbs of a project.
- Rejected: Moving the guard to `ui/`, because a component in `ui/` never calls the API.
- Replaces: none

The operator chose this at gate A of plan 11.

## D-941 ends every slice with a fast-forward of the local v2

- Date: 2026-12-20
- Stage: 8
- Decision: Every slice ends with a fast-forward of the local `v2`. It opens no pull request. A push waits for the word of the operator.
- Rejected: A pull request for each slice, as D-561 asks.
- Replaces: D-561 in part, and extends D-810 to every slice

The operator chose this at gate A of plan 11.

## D-942 bounds the cost of a request before its handler runs

- Date: 2026-12-21
- Stage: 8
- Decision: The authenticate step refuses a caller without a session before validation, unless the method is open to anonymous callers. The core reads at most 4 MiB per request message. The validation step refuses a message nested deeper than 32 levels. A CEL rule that compares the items of a list passes while the list exceeds its `max_items`.
- Rejected: Rate limits, which stay out of scope (D-545). A validation that runs on any size and depth.
- Replaces: none

D-942 answers finding 4 of gate B of plan 11.

## D-943 changes the credential of a repository once for every source

- Date: 2026-12-21
- Stage: 8
- Decision: A credential choice applies to every source of the wizard with the same repository. A resumed draft shows the stored credential of a known repository, not the choice of the draft.
- Rejected: A choice per source, which lets the last source overwrite the others without a word.
- Replaces: none

D-943 refines D-938.

## D-944 saves the draft again after a failed create

- Date: 2026-12-21
- Stage: 8
- Decision: After a refusal of the core, the wizard saves the draft at once. After a lost answer, it saves with the next edit.
- Rejected: A save after a lost answer, which can bring back a draft that the create deleted.
- Replaces: none

D-944 answers Q-557.

## D-945 names the file endings of a values source

- Date: 2026-12-21
- Stage: 8
- Decision: A wrong file of a values source shows "Enter files that end in .yaml or .yml."
- Rejected: A message that names the rule of the schema.
- Replaces: none

D-945 answers Q-558.

## D-946 lists every ring of the review in rollout order

- Date: 2026-12-21
- Stage: 8
- Decision: The review shows a row "Order" below the summary. It lists every ring in rollout order.
- Rejected: A review that counts the rings only.
- Replaces: none

D-946 answers Q-559.

## D-947 names a left-over target in one sentence

- Date: 2026-12-21
- Stage: 8
- Decision: The alert of the rollout graph step reads "<names> sit in no ring", with no hint sentence after it.
- Rejected: A second sentence that tells the person what to do.
- Replaces: none

D-947 answers Q-560.

## D-948 makes the scanner the first worker

- Date: 2026-12-21
- Stage: 8
- Decision: Plan 12 builds the scanner as the first component that claims jobs. It also builds the worker start, the claim loop, the lease scope check, and the credential hand-over (D-735).
- Rejected: A slice for a generic worker host without a job kind.
- Replaces: none

D-948 answers W-1 of the planning round on 2026-12-21.

## D-949 gives each checkout its own S3 server

- Date: 2026-12-21
- Stage: 8
- Decision: `compose.yaml` starts an S3-compatible server in a container (MinIO) beside Postgres. Its port derives from the checkout ID, like the port of Postgres.
- Rejected: A fake store in the process, which never checks the signed checksum headers. A shared bucket in a cloud account.
- Replaces: none

D-949 answers W-2 of the planning round on 2026-12-21.

## D-950 keeps slot spec 0.1.0 to the table and one export

- Date: 2026-12-21
- Stage: 8
- Decision: Slot spec 0.1.0 holds the table of slots and the export of the releases that slots name. The lifecycle job reads that export (D-518). Nothing writes a slot before M4, so the export answers an empty set until then.
- Rejected: The promotion sequence and the writes of a slot now. They come with M3 and M4.
- Replaces: none

D-950 answers R-1 of the planning round on 2026-12-21.

## D-951 lets the builder pull from public registries and the GitHub registry

- Date: 2026-12-21
- Stage: 8
- Decision: In the MVP the builder pulls images from public registries without a credential. It pulls from the GitHub container registry with the credential of the repository. A registries spec defines both.
- Rejected: Credentials per registry in the MVP.
- Replaces: none

D-951 answers B-2 of the planning round on 2026-12-21.

## D-952 cuts M2 into seven slices

- Date: 2026-12-21
- Stage: 8
- Decision: M2 builds in seven slices: M2a store, M2b keysets, M2c chart to release, and M2d images. Then M2e sandbox, M2f sign release, and M2g pages. M2a and M2b run in parallel after plan 12. M2c follows M2a. M2d, M2e, and M2f follow M2c. M2g comes last.
- Rejected: Three slices for store, signer, and builder. The builder alone outgrows the largest merged slice.
- Replaces: none

D-952 answers SZ-1 of the planning round on 2026-12-21.

## D-953 moves three parts out of M2

- Date: 2026-12-21
- Stage: 8
- Decision: OCM components get a slice of their own after M2. `CheckValues` moves to the values rollout of M3 and M4. The values pages ride along with M2g.
- Rejected: All three inside M2.
- Replaces: none

D-953 answers SZ-2 of the planning round on 2026-12-21.

## D-954 tests the store against a real S3 server from the start

- Date: 2026-12-21
- Stage: 8
- Decision: Every test of the store runs against MinIO from M2a on, the refused uploads included. No test fakes S3. Tests of a running release and of a bridge fetch move to M4. M4 writes slots and runs a bridge.
- Rejected: A manual check against S3 before M5.
- Replaces: none

D-954 answers SZ-3 of the planning round on 2026-12-21.

## D-955 keeps the lifecycle override in a table and the preview in a token

- Date: 2026-12-21
- Stage: 8
- Decision: A table of the capability `blob` holds the lifecycle override of a project. The cleanup preview travels as a signed token, and nothing stores it.
- Rejected: Columns on the project row. A stored preview.
- Replaces: none

D-955 answers RC-10 of the planning round on 2026-12-21.

## D-956 takes the render inputs from the config file

- Date: 2026-12-21
- Stage: 8
- Decision: The installation config file sets the Kubernetes version, the release name, and the namespace of a render. Each key has a default.
- Rejected: Fields on the application for now.
- Replaces: none

D-956 answers RC-11 of the planning round on 2026-12-21.

## D-957 builds grants in M3 without deploys

- Date: 2026-12-21
- Stage: 8
- Decision: M3 builds the grant table, `Decide`, `ListGrants`, `SetDeployMode`, and the report of the bridge. Tests seed grant requests through `RequestIfMissing`. Tests that need a deploy move to M4.
- Rejected: A minimal slot write in M3.
- Replaces: none

D-957 answers LS-1 of the planning round on 2026-12-21.

## D-958 builds the pages of M3 with its API

- Date: 2026-12-21
- Stage: 8
- Decision: M3 builds the pairing screen, the approval, the switch of the deploy mode, and the list of grants. Figma frames come first (D-816).
- Rejected: An API without pages.
- Replaces: none

D-958 answers LS-2 of the planning round on 2026-12-21.

## D-959 builds the bridge login in M3

- Date: 2026-12-21
- Stage: 8
- Decision: M3 builds `Challenge`, `Authenticate`, and the bridge tokens of the issuer.
- Rejected: An unauthenticated grant report.
- Replaces: none

D-959 answers LS-3 of the planning round on 2026-12-21.

## D-960 adds a protocol fake of the bridge for control-plane tests

- Date: 2026-12-21
- Stage: 8
- Decision: The package `bridge/bridgefake` speaks the bridge protocol without a cluster. A thin binary wraps it, so tests drive it as a black box. One instance is one landscape. Tests orchestrate every step. In M3 it fakes `Enrol`, `Challenge`, `Authenticate`, and the grant report. Later slices extend it. Bridge and end-to-end tests keep the real bridge with the fake adapter.
- Rejected: Only the real bridge with the fake adapter. A fake under `internal/`. The whole protocol at once.
- Replaces: D-160 for tests of the control plane

D-960 answers LS-4 to LS-8 of the planning round on 2026-12-21.

## D-961 lets the operator approve or refuse a project, or approve every project

- Date: 2026-12-21
- Stage: 8
- Decision: Each entry of `spec.grants` carries `decision: approved` or `decision: refused`. One entry approves every project, now and later. The landscape policy holds that entry by default.
- Rejected: A separate list of refusals. Refusals per slot only. A default that waits for each project.
- Replaces: none

D-961 answers LS-9 and LS-12 of the planning round on 2026-12-21.

## D-962 sends the decisions of the operator as one signed set

- Date: 2026-12-21
- Stage: 8
- Decision: The bridge sends the full set of decisions on each change. A new call `ReportGrants` carries it in an envelope that the bridge key signs. `Decide` inserts a grant for a project without a request, so `requested_by_application_id` turns nullable. The core ignores a project of another organisation or an unknown project, logs its ID, and answers success. A project missing from a later set keeps its grant.
- Rejected: Single events. An unsigned field of `SyncRequest`. A refusal of the whole report.
- Replaces: none

D-962 answers LS-10 to LS-14 of the planning round on 2026-12-21.

## D-963 drops the permission grant.request

- Date: 2026-12-21
- Stage: 8
- Decision: The access spec, `roles.go`, and the web drop `grant.request`. The first deploy requests a grant (D-831), and nothing else does (D-773).
- Rejected: A request by a person for a landscape that no application targets.
- Replaces: D-443

D-963 answers LS-15 and LS-16 of the planning round on 2026-12-21.

## D-964 issues the one-time code through its own call

- Date: 2026-12-21
- Stage: 8
- Decision: `IssueEnrolmentCode` returns a code for a pending landscape and drops a key that arrived earlier. A code holds at least 128 bits, and the core stores its hash only. It lasts 24 h by default, set in the config file. `Enrol` may repeat with the same code and key. It answers `failed_precondition` while it waits, and the landscape ID once enrolled. Another key gets `permission_denied`. `EnrolState.PENDING` goes away.
- Rejected: The code in the answer of `CreateLandscape`. A code that dies on its first use.
- Replaces: none

D-964 answers LS-17 to LS-20 of the planning round on 2026-12-21.

## D-965 stops a bridge whose connection mode differs

- Date: 2026-12-21
- Stage: 8
- Decision: The core answers `invalid_argument` with the reason `CONNECTION_MODE_MISMATCH` and both modes. The code stays unused. The bridge exits with a non-zero code.
- Rejected: `failed_precondition`, which the bridge retries forever.
- Replaces: none

D-965 answers LS-21 of the planning round on 2026-12-21.

## D-966 leaves the approval of an enrolment to Administrators

- Date: 2026-12-21
- Stage: 8
- Decision: Only an Administrator approves an enrolment. The confirmation of an Administrator approves it at once. A confirmation before `Enrol` gets `failed_precondition`. An approval under open enrolment gets `failed_precondition`. An approval may come before the confirmation, and the landscape enrols once both exist.
- Rejected: Two steps on one permission. A second person who must differ from the first.
- Replaces: none

D-966 answers LS-22 and LS-23 of the planning round on 2026-12-21.

## D-967 builds approved enrolment only, and shows each wait

- Date: 2026-12-21
- Stage: 8
- Decision: M3 builds approved enrolment only. Open enrolment gets a slice of its own. A pending landscape shows three derived fields: key received, confirmed, and approved.
- Rejected: An RPC for the enrolment rule now. More values of the state enum.
- Replaces: none

D-967 answers LS-24 and LS-25 of the planning round on 2026-12-21.

## D-968 returns the keysets at enrolment from M3 on

- Date: 2026-12-21
- Stage: 8
- Decision: `EnrolResponse` carries the keyset chain of the organisation from M3 on, so the bridge pins it at enrolment. M3 therefore follows M2b.
- Rejected: No keysets until the slice "trust on both ends".
- Replaces: none

D-968 answers LS-26 of the planning round on 2026-12-21.

## D-969 takes a fingerprint as 64 hex characters

- Date: 2026-12-21
- Stage: 8
- Decision: The pairing screen takes a fingerprint as 64 hex characters, in any case.
- Rejected: A `sha256:` prefix.
- Replaces: none

D-969 answers LS-27 of the planning round on 2026-12-21.

## D-970 lets a refusal win over the every-project entry

- Date: 2026-12-21
- Stage: 8
- Decision: A refusal of one project wins over the entry that approves every project. An operator can say "everyone except X".
- Rejected: The every-project entry wins. A schema that refuses the combination.
- Replaces: none

D-970 answers LS-28 of the planning round on 2026-12-21.

## D-971 ends the grants of the every-project entry when it goes

- Date: 2026-12-21
- Stage: 8
- Decision: When a later report lacks the every-project entry, each project that only this entry approved falls back to `REQUESTED`. Grants of named entries stay (D-962).
- Rejected: Grants that outlive the entry, so the default approves every project for good.
- Replaces: none

D-971 answers LS-29 of the planning round on 2026-12-21.

## D-972 keeps the fingerprint of the control plane out of the landscape

- Date: 2026-12-21
- Stage: 8
- Decision: The configuration of a bridge holds no fingerprint of the control plane. The bridge verifies the keyset chain at enrolment and pins it (D-001, D-968). Only the control plane takes a fingerprint, the one of the bridge (D-325). Data never flows from the control plane into the deployment of a landscape.
- Rejected: An optional fingerprint in the bridge configuration, matched against keyset 1 or the newest keyset.
- Replaces: D-338

D-972 answers LS-30 of the planning round on 2026-12-21.

## D-973 makes the bridge enforce its grants in every deploy mode

- Date: 2026-12-21
- Stage: 8
- Decision: The bridge enforces `spec.grants` whatever the deploy mode of the control plane. Open deploy affects only the control plane. With the default entry (D-961), both sides agree.
- Rejected: A bridge that learns the deploy mode and skips its list.
- Replaces: none

D-973 answers LS-31 of the planning round on 2026-12-21.

## D-974 keeps a build and its release in one row of the capability release

- Date: 2026-12-21
- Stage: 8
- Decision: The capability `release` owns builds and releases. One row per release number carries a state: `building`, `signing`, `released`, or `failed`. History and promotion see only `released` rows.
- Rejected: A build table of the builder. A release row that appears only after the signature.
- Replaces: none

D-974 answers RC-1 and RC-2 of the planning round on 2026-12-21.

## D-975 marks a release kept by hand on its own row

- Date: 2026-12-21
- Stage: 8
- Decision: A column of the release row holds the mark "kept by hand". The capability `blob` writes it through a function of `release`. The page and the RPC stay in `BundleStoreService`.
- Rejected: A table of the capability `blob`.
- Replaces: none

D-975 answers RC-3 of the planning round on 2026-12-21.

## D-976 keeps the current envelope of a release only

- Date: 2026-12-21
- Stage: 8
- Decision: The release row holds the manifest digest and points to its current envelope blob and keyset. An envelope that a rotation replaced goes to collection.
- Rejected: Every envelope a release ever had.
- Replaces: none

D-976 answers RC-4 of the planning round on 2026-12-21.

## D-977 records every commit that gave a release

- Date: 2026-12-21
- Stage: 8
- Decision: A commit table of `release` holds the repository, the ref, the commit SHA, and the signed-commit mark (D-761). A later commit with the same hash adds its row to the existing release (D-502).
- Rejected: The first commit only.
- Replaces: none

D-977 answers RC-5 of the planning round on 2026-12-21.

## D-978 offers three public calls for releases

- Date: 2026-12-21
- Stage: 8
- Decision: Version 0.1.0 offers `ListReleases` and `GetRelease` under `application.read`, and a build on demand under `release.create` (D-508). `GetRelease` shows the build state and the public message of a failed attempt. A retry happens on the jobs page.
- Rejected: A retry call of its own.
- Replaces: none

D-978 answers RC-6 of the planning round on 2026-12-21.

## D-979 names a release in a URL by its number

- Date: 2026-12-21
- Stage: 8
- Decision: A release URL reads `/<org>/projects/<p>/applications/<a>/releases/<n>`.
- Rejected: A public ID.
- Replaces: none

D-979 answers RC-7 of the planning round on 2026-12-21.

## D-980 keeps the newest failed builds per application

- Date: 2026-12-21
- Stage: 8
- Decision: The config file sets how many failed builds an application keeps, 20 by default. Released rows stay forever. Lifecycle rules remove only their bundle.
- Rejected: Failed builds forever.
- Replaces: none

D-980 answers RC-8 of the planning round on 2026-12-21.

## D-981 gives slot 0.1.0 only the columns of its export

- Date: 2026-12-21
- Stage: 8
- Decision: A slot row holds the organisation, the application, the landscape, and the release. It stays unique per application and landscape. The values digest and the promotion sequence come with M3 and M4.
- Rejected: Columns that nothing reads yet.
- Replaces: none

D-981 answers RC-9 of the planning round on 2026-12-21.

## D-982 applies the registry rules to every OCI pull of the builder

- Date: 2026-12-21
- Stage: 8
- Decision: The rules cover images, `oci://` chart dependencies, and OCM images.
- Rejected: Images only.
- Replaces: none

D-982 answers RG-1 of the planning round on 2026-12-21.

## D-983 sets the network rules of registries in the config file

- Date: 2026-12-21
- Stage: 8
- Decision: The installation config file holds `builder.registries`. It lists private hosts the builder may reach, each with an optional CA file. It maps a host to a mirror, without a credential. The manifest keeps the original reference. No list limits the public hosts.
- Rejected: An allow-list of public hosts. Private addresses without an entry.
- Replaces: none

D-983 answers RG-2, RG-3, RG-4, and RG-10 of the planning round on 2026-12-21.

## D-984 lets a project configure registries with patterns and credentials

- Date: 2026-12-21
- Stage: 8
- Decision: A project lists registries. Each entry holds a host pattern and a credential. The page Project settings › Registries manages them. A pull uses the credential of the entry that matches its host. Without a match, a pull from `ghcr.io` uses the credential of the chart repository. Every other pull goes without a credential. A credential reaches only hosts its pattern matches, and never a redirect target.
- Rejected: Public registries and the GitHub registry only. A fallback from a credential to an anonymous pull.
- Replaces: D-951 in part

D-984 answers RG-6 to RG-9 and RG-15 of the planning round on 2026-12-21.

## D-985 reads an image reference by the standard grammar

- Date: 2026-12-21
- Stage: 8
- Decision: A bare `nginx` means `docker.io/library/nginx`. The aliases of Docker Hub count as one host. The builder refuses `localhost`.
- Rejected: A grammar of its own.
- Replaces: none

D-985 answers RG-5 of the planning round on 2026-12-21.

## D-986 resumes a pull with what the store holds

- Date: 2026-12-21
- Stage: 8
- Decision: A rate limit ends the attempt, and the jobs backoff retries it. The next attempt checks what the store already holds and downloads only the missing blobs. The last failure names the registry and its reset time.
- Rejected: A wait inside the attempt. A retry that downloads everything again.
- Replaces: none

D-986 answers RG-11 of the planning round on 2026-12-21.

## D-987 names both causes of a denied pull

- Date: 2026-12-21
- Stage: 8
- Decision: A denied pull ends at once. Its message reads "does not exist or needs a credential", plus the next step.
- Rejected: "does not exist".
- Replaces: none

D-987 answers RG-12 of the planning round on 2026-12-21.

## D-988 lets a project choose to copy images or use them from the source

- Date: 2026-12-21
- Stage: 8
- Decision: A project setting `images: copy | source` holds the choice of D-154, `copy` by default. M2 copies images into the store.
- Rejected: A field per application. A pin without a copy until references get rewritten.
- Replaces: none

D-988 answers RG-13 and RG-14 of the planning round on 2026-12-21.

## D-989 places the registries spec beside the builder

- Date: 2026-12-21
- Stage: 8
- Decision: The term is "source registry". The glossary entry "Registry" becomes "Component registry". The spec lives at `controlplane/builder/internal/registry/SPEC.md`. It covers the pulls of the builder. One line says that landscapes pull with their own pull secret (D-363, D-364). Vault for credentials comes later (D-005, D-054).
- Rejected: A spec of the whole repository.
- Replaces: none

D-989 answers RG-16 to RG-18 of the planning round on 2026-12-21.

## D-990 lets plan 12 build the start of a release

- Date: 2026-12-21
- Stage: 8
- Decision: Plan 12 builds part of `release`: the row in `building`, a number counter, the commit table, and `StartBuild`. Each application gets one counter row, which starts at 1. The scanner enqueues `BuildRelease` before a builder exists. The jobs wait for M2c and use up no attempts. Plan 12 writes the commit rows with the signed-commit mark unset. M2c checks the signature and writes the mark (D-761). M2a adds the rest of `release`.
- Rejected: The whole capability in M2a, which blocks the scanner. The highest number plus one, which hands out a number again (D-495, D-980).
- Replaces: D-952 in part

D-990 answers RL-1 to RL-3 and RL-13 of the planning round on 2026-12-21.

## D-991 sends a build with a known hash to the existing release

- Date: 2026-12-21
- Stage: 8
- Decision: A build that matches a released hash deletes its own row and leaves a gap. Its commits move to the matched release. Its number answers `not_found`. A match on a row in `building` or `signing` fails the attempt. The attempt retries until that row ends. A release without its bundle never matches, so a revert to old content builds again.
- Rejected: A pointer to a running build, which loses the commits if that build fails.
- Replaces: none

D-991 answers RL-4 to RL-6 of the planning round on 2026-12-21.

## D-992 marks a failed build through a hook of the broker

- Date: 2026-12-21
- Stage: 8
- Decision: The broker calls a hook per job kind in the transaction that kills a job. It calls the hook in `RetryJob` too. The hook of `BuildRelease` sets the row to `failed`, or back to `building`. It copies the public failure message onto the row.
- Rejected: Failure messages read from dead jobs, which go after 14 days.
- Replaces: none

D-992 answers RL-7 and RL-8 of the planning round on 2026-12-21.

## D-993 shapes the release API

- Date: 2026-12-21
- Stage: 8
- Decision: `ListReleases` returns released rows by default. A `state` filter shows running and failed builds. A `number` filter resolves the URL of D-979. `GetRelease` takes the ID. `CreateRelease(application_id, request_id)` builds from the last scanned commits. Without a scan, it answers `failed_precondition`.
- Rejected: A number as the key of the API.
- Replaces: none

D-993 answers RL-9 to RL-11 of the planning round on 2026-12-21.

## D-994 fills the release row

- Date: 2026-12-21
- Stage: 8
- Decision: One protobuf column holds the build record. The row records whether a scan or a person started the build, plus the account ID. The manifest field `created_at` holds the build start. A separate `released_at` serves the display. A removed bundle keeps its envelope, because the envelope pointer counts as a reference. A key rotation signs again only releases that keep their bundle.
- Rejected: Tables for chart, images, and digests. The release time in the manifest.
- Replaces: none

D-994 answers RL-12 and RL-14 to RL-16 of the planning round on 2026-12-21.

## D-995 cleans up failed builds through the bundle store

- Date: 2026-12-21
- Stage: 8
- Decision: `ApplyLifecycle` in `blob` deletes failed rows beyond the limit of D-980. The key reads `core.builder.keepFailed`, default 20, from 1 to 100. The cleanup preview token is an unsigned SHA-256 over the project, the rules version, and the release list. A forged token can only match the real list. A slot always names a release in slot 0.1.0.
- Rejected: `core.release.keepFailedBuilds`. A signed token. A slot without a release before M4.
- Replaces: D-955 in part

D-995 answers RL-17, RL-18, RL-20, and RL-21 of the planning round on 2026-12-21.

## D-996 keeps the full log of every build for 14 days

- Date: 2026-12-21
- Stage: 8
- Decision: Every build keeps its full log for 14 days. The release spec defines the place, the rights, and how secrets stay out.
- Rejected: The failure message alone.
- Replaces: none

D-996 answers a request of the operator in the planning round on 2026-12-21.

## D-997 matches registry entries by host and path

- Date: 2026-12-21
- Stage: 8
- Decision: A core spec at `controlplane/core/internal/registry/SPEC.md` covers entries, API, rights, matching, and hand-over. The builder spec of D-989 covers pulls. A pattern holds a host, an optional leading `*.` label, and an optional path prefix. The longest match wins, and a pattern is unique per project. The Docker Hub host set includes `auth.docker.io`.
- Rejected: An order set by the user. Refused overlaps.
- Replaces: none

D-997 answers RG-20 to RG-23 of the planning round on 2026-12-21.

## D-998 gives each registry entry its own secret

- Date: 2026-12-21
- Stage: 8
- Decision: An entry holds a username plus a token, in its own table. The keyring encrypts it under a new purpose `REGISTRY_CREDENTIAL`. Cloud workload identity comes later, so Amazon's registry stays unusable in the MVP. The `ghcr.io` fallback tries a GitHub App token first, then pulls anonymously. A PAT shows `classic` or `fine-grained`, read from its prefix at create. An entry for `ghcr.io` refuses a `github_pat_` secret at save. Saving tests nothing; the first build reports.
- Rejected: An entry that points at a repository credential. `GIT_CREDENTIAL` as the purpose. A login test at save.
- Replaces: none

D-998 answers RG-24 to RG-30 of the planning round on 2026-12-21.

## D-999 hands the worker only the credentials its references need

- Date: 2026-12-21
- Stage: 8
- Decision: The worker calls `GetPullCredentials(references)` before the pulls. The core matches the patterns and returns ciphertext for matching entries only. An entry wins over a mirror. `project.read` views entries without secrets, and `project.edit` changes them. The public API offers List, Create, Update, and Delete, at most 50 entries, and secrets up to 8 KiB. The Registries page gets a Figma frame first. It also holds the `images` setting of D-988.
- Rejected: Every entry in `GetBuild`. The mirror first. Edit through `application.edit`.
- Replaces: none

D-999 answers RG-31 to RG-36 of the planning round on 2026-12-21.

## D-1000 confirms each uploaded blob before the build finishes

- Date: 2026-12-21
- Stage: 8
- Decision: The worker confirms its blobs after each image upload. The core checks each blob in the bucket and sets it `live`. The blob keeps the collection time of its claim until `FinishBuild` links it. A retry sees `live` blobs and skips them. A failed build leaves unlinked blobs to the normal collection. Resume covers whole blobs and reads manifests again. The jobs backoff stays; a mirror answers the Docker Hub window.
- Rejected: `PrepareUpload` checks every `pending` blob in the bucket on each retry. Resume inside a blob. A retry at the reset time of a registry.
- Replaces: none

D-1000 answers RG-37 to RG-39 of the planning round on 2026-12-21.

## D-1001 aborts a signature whose keyset went out of date

- Date: 2026-12-21
- Stage: 8
- Decision: `FinishRelease` answers `aborted` when the keyset of its signature is no longer current. The signer then retries with the current keyset.
- Rejected: A release signed by a key that bridges no longer carry.
- Replaces: none

D-1001 answers RL-19 of the planning round on 2026-12-21.

## D-1002 pins the root keys of an offline bridge from its first import file

- Date: 2026-12-21
- Stage: 8
- Decision: Airgapped and offline bridges take no root keys from their configuration. The first import file carries the keyset chain. The bridge verifies the chain and pins it, like an online bridge at enrolment (D-968, D-972). The control plane still trusts the bridge only through an uploaded key or CA (D-326).
- Rejected: `controlPlane.roots` in the bridge configuration, which moves data from the control plane into the deployment of a landscape.
- Replaces: D-342, D-384

D-1002 answers LS-32 of the planning round on 2026-12-21.

## D-1003 accepts trust on first contact for the bridge

- Date: 2026-12-21
- Stage: 8
- Decision: Online, a bridge trusts its first contact through TLS plus the one-time code. Offline, it trusts the first import file. Whoever controls that channel can plant a keyset chain. Konfidence accepts this risk. The landscape operator controls the channel, and every later keyset must chain to the pinned one.
- Rejected: A fingerprint of the control plane in the landscape (D-972).
- Replaces: none

D-1003 answers the risk of D-972 in the planning round on 2026-12-21.

## D-1004 puts the keyset chain into every archive

- Date: 2026-12-21
- Stage: 8
- Decision: Every archive for an airgapped or offline bridge carries the keyset chain from keyset 1.
- Rejected: The chain in the first archive only. The control plane can't know which archive a landscape imports first.
- Replaces: none

D-1004 answers LS-33 of the planning round on 2026-12-21.

## D-1005 lets the kind of a GitHub credential pick one path to `ghcr.io`

- Date: 2026-12-21
- Stage: 8
- Decision: For the `ghcr.io` fallback, the kind of the repository credential picks one path. A GitHub App pulls with its installation token. A classic token pulls as it is. A fine-grained token or an SSH key pulls anonymously. A denied pull never retries anonymously. A classic token without `read:packages` fails even public pulls. The build reports that as an error and names the scope. A GitHub token without the prefix `ghp_` or `github_pat_` fails at save. A check before M2d settles whether `ghcr.io` takes App installation tokens, and with which username.
- Rejected: An anonymous retry after a denial (D-984). A token of unknown kind.
- Replaces: none

D-1005 answers RG-40 to RG-42 of the planning round on 2026-12-21.

## D-1006 settles the patterns and login hosts of registry entries

- Date: 2026-12-21
- Stage: 8
- Decision: An entry MAY name a login host, for registries such as GitLab that log in elsewhere. A pattern MAY name an IPv4 address. A `*.` label needs two labels after it. A pattern without a port matches only addresses without a port. A path prefix matches whole segments. More path segments win, then an exact host wins over `*.`.
- Rejected: Login hosts outside the MVP.
- Replaces: none

D-1006 answers RG-43 and RG-45 of the planning round on 2026-12-21.

## D-1007 seals worker credentials with hybrid post-quantum HPKE

- Date: 2026-12-21
- Stage: 8
- Decision: `SealForWorker` uses HPKE with ML-KEM-768 plus X25519, HKDF-SHA256, and AES-256-GCM. Go's `crypto/hpke` provides all of them.
- Rejected: X25519 alone.
- Replaces: none

D-1007 answers RG-44 of the planning round on 2026-12-21.

## D-1008 lets the image mode change the release hash

- Date: 2026-12-21
- Stage: 8
- Decision: The release hash covers the image mode of the project. A switch between `copy` and `source` then builds a new release for unchanged content.
- Rejected: A switch that waits for new content.
- Replaces: none

D-1008 answers RG-46 of the planning round on 2026-12-21.

## D-1009 specifies the App installation token in plan 12

- Date: 2026-12-21
- Stage: 8
- Decision: Plan 12 specifies the call that gets a GitHub App installation token. The scanner and the `ghcr.io` fallback both use it.
- Rejected: Anonymous pulls until a later slice.
- Replaces: none

D-1009 answers RG-47 of the planning round on 2026-12-21.

## D-1010 lets a job name an application in its scope

- Date: 2026-12-21
- Stage: 8
- Decision: `Enqueue` accepts a draft whose scope names an application. The core stores applications now, so the condition of D-866 holds. The scope chain resolves the application, then its project.
- Rejected: Builds scoped to the project.
- Replaces: D-866

D-1010 answers RL-35 of the planning round on 2026-12-21.

## D-1011 builds on demand from the last scanned commits only

- Date: 2026-12-21
- Stage: 8
- Decision: `CreateRelease` takes no commit. It builds from the last scanned commit of each repository.
- Rejected: A commit per repository, reachable from the tracked branch. The scanner fetches depth 1, so Git can't check reachability. An old commit would also take a new, higher number. A later slice MAY check reachability through the GitHub compare call.
- Replaces: none

D-1011 answers RL-22 of the planning round on 2026-12-21.

## D-1012 marks a failed signature and refuses a retry without its row

- Date: 2026-12-21
- Stage: 8
- Decision: The hook of `SignRelease` sets the row to `failed` when the job dies. A retry sets it back to `signing`. A retry of a job whose failed row the cleanup removed fails in its hook. `RetryJob` then answers `failed_precondition`.
- Rejected: A row in `signing` forever, which makes each build with the same content retry forever (D-991).
- Replaces: none

D-1012 answers RL-23 and RL-30 of the planning round on 2026-12-21.

## D-1013 keeps staged envelopes in the keyset capability and locks releases through their owner

- Date: 2026-12-21
- Stage: 8
- Decision: A table in `keyset` holds the envelopes that a rotation stages before `PublishKeyset`. Each staged envelope counts as a reference for the collection. `release` exports the functions that lock its rows for the lifecycle job and a promotion.
- Rejected: Staged columns on the release row. An exception in db spec §8.
- Replaces: none

D-1013 answers RL-31 and RL-32 of the planning round on 2026-12-21.

## D-1014 confirms the release message and the scope of ConfirmUpload

- Date: 2026-12-21
- Stage: 8
- Decision: The public `Release` carries commits with their mark, chart, images, hash, manifest digest, kept and removed flags, and times. `ConfirmUpload` also confirms the chart and the source values. A digest without a claim goes to `retry`.
- Rejected: A chart that no call checks in the bucket.
- Replaces: none

D-1014 answers RL-33 and RL-34 of the planning round on 2026-12-21.

## D-1015 stores the log of each build attempt in PostgreSQL

- Date: 2026-12-21
- Stage: 8
- Decision: The table `release.build_log` holds one log per attempt and drops it after 14 days. A holder of `release.create` reads it on the job page, linked from the release page. The worker replaces every credential it holds, raw and encoded, before it sends. It never logs headers or URLs that carry a credential. An attempt keeps at most 1 MiB: its first and last 512 KiB. A line counts the dropped bytes. The worker sends batches through `AppendLog` every 2 s or 64 KiB, idempotent by offset.
- Rejected: Bucket objects with a lifecycle rule. One log per build. Redaction in the core. One upload at the end.
- Replaces: none

D-1015 answers RL-24 to RL-29 of the planning round on 2026-12-21. It completes D-996.

## D-1016 lets the owner of the core data serve each worker service

- Date: 2026-12-21
- Stage: 8
- Decision: `release` serves `BuilderService` and `SignerService`. `repository` serves `ScannerService`. For calls whose data another capability owns, the server calls that owner's export. `blob` answers `PrepareUpload` and `ConfirmUpload`, and `registry` answers `GetPullCredentials`.
- Rejected: One thin package per worker service that checks the lease and delegates.
- Replaces: none

D-1016 answers RL-36 of the planning round on 2026-12-21.

## D-1017 shows build logs on a job page and settles the log details

- Date: 2026-12-21
- Stage: 8
- Decision: A job page shows the build log. A Figma frame comes first, then a web spec section (D-816). `Release` carries `build_job_id` and `sign_job_id`, so the release page links to its jobs. A log belongs to its job and attempt, and outlives a deleted release row. The worker redacts raw, base64, base64url, and URL-encoded forms of each credential. An `AppendLog` that answers `unavailable` keeps its batch for the next send until the lease ends. The core hands `blob`, `registry`, and `keyset` to `release` as interfaces at construction.
- Rejected: The log on the release page. A failed attempt for a log outage. A Go import cycle.
- Replaces: none

D-1017 answers RL-37 to RL-42 of the planning round on 2026-12-21.

## D-1018 lets the keyring get a GitHub App installation token and seal it for one job

- Date: 2026-12-21
- Stage: 8
- Decision: A keyring call `SealGitHubAppToken` runs in the keyring, in the process of the core. It decrypts the App key under `GIT_CREDENTIAL` and signs a JWT with RS256. The JWT lives 60 s, with `iat` 60 s in the past and `iss` set to the App ID. The keyring calls `POST /app/installations/{id}/access_tokens` on `api.github.com`. It narrows the token to the named repositories and to one permission: `contents: read` for the scanner, `packages: read` for `registry`. It seals the token to the job key with the suite of D-1007 and returns only the seal. GitHub fixes the lifetime of the token at 1 h. Every job gets a new token, and nobody caches one.
- Rejected: A JWT sealed to the worker. Within its lifetime it gets a token for every installation of the App. A call from the core, which then holds the token in plain text (D-735).
- Replaces: none

D-1018 answers SG-1 of the spec gate of plan 12 on 2026-12-21. GitHub documents the call in "Create an installation access token for an app". The JWT follows "Generating a JSON Web Token (JWT) for a GitHub App".

## D-1019 keeps the scan state of a repository on its row

- Date: 2026-12-21
- Stage: 8
- Decision: `repository.repository` gets the columns `scan_started_at`, `scanned_at`, `failures`, `next_scan_at`, `last_error`, `last_error_param`, and `failure_notified`. Only `repository` writes them. `Repository` and each source of `GetApplication` carry them as `ScanState`. The core sends a code and its parameter, never a text. The UI writes the text of scanner spec §10.
- Rejected: A table of its own for scans. A free error text from the scanner.
- Replaces: none

D-1019 answers SG-2 of the spec gate of plan 12 on 2026-12-21.

## D-1020 moves webhooks to a slice of their own

- Date: 2026-12-21
- Stage: 8
- Decision: Plan 12 builds the sweep and "Scan now". A later slice builds webhooks: the secret of each project, its public URL, and its page. Plan 12 leaves out the two webhook tests of scanner spec §12.
- Rejected: Webhooks in plan 12. No spec holds the secret, and no Figma frame shows it.
- Replaces: none

D-1020 answers SG-3 of the spec gate of plan 12 on 2026-12-21.

## D-1021 records the third failure and sends no message until P5c

- Date: 2026-12-21
- Stage: 8
- Decision: The third failed scan in a row sets `failure_notified`. Plan 12 enqueues no job for the notifier. P5c enqueues it at that point.
- Rejected: A notifier job without a notifier, which waits in its queue forever.
- Replaces: none

D-1021 answers SG-4 of the spec gate of plan 12 on 2026-12-21.

## D-1022 tests the scanner against a Git server inside the test process

- Date: 2026-12-21
- Stage: 8
- Decision: `internal/gittest` serves HTTPS through `git http-backend` behind `net/http/cgi`, with Basic auth and protocol version 2. It allows `--filter`. It also serves SSH through `golang.org/x/crypto/ssh`, which runs `git-upload-pack` with a host key per test. `scanner.ComponentWith` takes a Go option that points the scanner at it. The option sets the address of `github.com`, the CA, and the host keys. `keyring.ComponentWith` takes the same kind of option for the GitHub API. The registry of `cmd/konfidence` passes none. No YAML key changes them.
- Rejected: Gitea or Soft Serve in a container. A YAML key, which lets an installation redirect `github.com`. A package under `controlplane/scanner/internal`, which the end-to-end test of `cmd/konfidence` cannot import.
- Replaces: none

D-1022 answers SG-6 of the spec gate of plan 12 on 2026-12-21.

## D-1023 keeps F-1 of plan 10 out of plan 12

- Date: 2026-12-21
- Stage: 8
- Decision: The keyed MAC of the request hash gets a small slice of its own right after plan 12. It stays due before the first released version.
- Rejected: F-1 inside plan 12. It changes the request spec and the keyring, and plan 12 is near its agent limit.
- Replaces: none

D-1023 answers SG-7 of the spec gate of plan 12 on 2026-12-21.

## D-1024 adds M2a to M2g to the build plan with plan 12

- Date: 2026-12-21
- Stage: 8
- Decision: The build plan lists M2a to M2g in the order of D-952, D-990 included. The spec commit of plan 12 adds them.
- Rejected: Entries after plan 12.
- Replaces: none

D-1024 answers SG-8 of the spec gate of plan 12 on 2026-12-21.

## D-1025 lets repository own the recorded tips and path states

- Date: 2026-12-21
- Stage: 8
- Decision: `repository.ref_tip` holds the tip of each repository and ref. `repository.path_state` holds the object ID of each application, repository, ref, and path, or "missing". A new application therefore has no state, even on a path that another application reads. `RecordScan` reads the configured paths of each application from the exported columns of `application.source`, in its own SQL, and compares them. `application` already imports `repository`, so a call of `application.Sources` would close a cycle. `GetScan` names no recorded tip for a ref with an unrecorded path, so the scanner fetches it.
- Rejected: Path states in `application`, which `RecordScan` would then write across the boundary of D-1016.
- Replaces: none

D-1025 answers SG-9 of the spec gate of plan 12 on 2026-12-21.

## D-1026 fixes the messages of ScannerService

- Date: 2026-12-21
- Stage: 8
- Decision: `StartDueScans` takes the lease of the sweep. `GetScan` takes the lease of the scan and the public job key. It returns the sources, the recorded tips, the kind of the credential, and the seal. `RecordScan` takes the lease and either the tips with the path states, or a failure code with its parameter. The access table allows all three to `scanner` only.
- Rejected: The credential in a call of its own, which needs a second lease check.
- Replaces: none

D-1026 answers SG-10 of the spec gate of plan 12 on 2026-12-21.

## D-1027 starts "Scan now" through RepositoryService and lets a Developer see scans

- Date: 2026-12-21
- Stage: 8
- Decision: `RepositoryService.ScanRepository` needs `Permission{application.edit, project_id}` and enqueues with the priority Interactive. The kind `ScanRepository` carries the right `application.edit`, so a Developer sees the scans they start.
- Rejected: The right `project.edit` on the kind. A Developer does not hold it (access spec §5).
- Replaces: none

D-1027 answers SG-11 of the spec gate of plan 12 on 2026-12-21.

## D-1028 raises a waiting scan to Interactive

- Date: 2026-12-21
- Stage: 8
- Decision: "Scan now" for a repository whose scan waits raises that job to the priority Interactive in place. The broker gets one function for it, and the jobs spec one rule.
- Rejected: A second job, which breaks the rule of one waiting scan. A press that changes nothing.
- Replaces: none

D-1028 answers SG-12 of the spec gate of plan 12 on 2026-12-21.

## D-1029 checks release 1 of plan 12 through ListJobs and the database

- Date: 2026-12-21
- Stage: 8
- Decision: The exit check of plan 12 finds the job `BuildRelease` through the public `ListJobs`, scoped to the application. It reads the number and the commit rows with SQL, as a stated exception. The exception covers the test of the core and the end-to-end test of `cmd/konfidence`, which already may import a driver. M2a moves these checks to `GetRelease` and `ListReleases` and drops the exception.
- Rejected: `GetRelease` in plan 12.
- Replaces: none

D-1029 answers SG-13 of the spec gate of plan 12 on 2026-12-21.

## D-1030 declares the first queues and kinds in the catalog

- Date: 2026-12-21
- Stage: 8
- Decision: Plan 12 adds the queues `scan-sweeps`, `scans`, and `builds`, and the kinds `SweepRepositories`, `ScanRepository`, and `BuildRelease`. No component subscribes to `builds` before M2c, so `BuildRelease` waits and uses no attempt. `SweepRepositories` keeps the right `installation.operate` as a mark of a job with an empty scope (D-856).
- Rejected: A broker rule that parks jobs without a subscriber.
- Replaces: none

D-1030 answers SG-14 and SG-15 of the spec gate of plan 12 on 2026-12-21.

## D-1031 plans the scanner as one slice

- Date: 2026-12-21
- Stage: 8
- Decision: Plan 12 stays one slice. The UI moves to a slice M1c-2 only if one pass of the plan needs more than 20 agents (D-565).
- Rejected: A split before the plan.
- Replaces: none

D-1031 answers SG-16 of the spec gate of plan 12 on 2026-12-21.

## D-1100 lists background jobs per scope, and the project list comes first

- Date: 2026-12-21
- Stage: 8
- Decision: One list of background jobs exists per scope. Project › Insights › Background jobs lists the jobs of the project and its applications. The organisation settings list the jobs of the organisation, and the admin shell lists the jobs with an empty scope. M2 builds the project list first. Frame J4 `260:264` shows it.
- Rejected: One list in the organisation settings. One list for superadmins only.
- Replaces: none

D-1100 answers FR-2 of the Figma round of M2 on 2026-12-21. It settles the placement that D-243 left open.

## D-1101 opens a job on its own page in the project layout

- Date: 2026-12-21
- Stage: 8
- Decision: A job page reads `/<slug>/projects/<p>/jobs/<job>`. It uses the project layout. Opened from a release, its breadcrumbs run through that release.
- Rejected: A drawer on the release page, as in draft `108:2422`. A path below the application.
- Replaces: none

D-1101 answers FR-3 of the Figma round of M2 on 2026-12-21.

## D-1102 shows a build log like GitHub Actions

- Date: 2026-12-21
- Stage: 8
- Decision: The job page shows the log of one attempt in a dark panel. It has line numbers, search, and a download as text. A menu in the title row picks the attempt, grouped by run, with the public message of each. The line "<n> bytes dropped" sits between head and tail. While an attempt runs, the page polls `GetBuildLog` every 2 s, and "Follow" keeps the last line in view. The panel keeps its dark colours in both themes. Frames J1 to J3 show it.
- Rejected: Steps parsed from the log, as in draft `108:2422`. The builder writes no step markers. A stream from the core.
- Replaces: none

D-1102 answers FR-4 and FR-5 of the Figma round of M2 on 2026-12-21.

## D-1103 counts the attempts of a job on across a retry

- Date: 2026-12-21
- Stage: 8
- Decision: `RetryJob` keeps `attempt` and adds the attempts of the kind to `max_attempts`. Attempt numbers never repeat within one job, so each attempt keeps its own build log. The attempt menu groups attempts by run. The jobs spec and the release spec change before M2a builds the page.
- Rejected: An attempt that starts at 0 again. With it, `release.build_log` would find the old row of attempt 1, and `AppendLog` would drop the new bytes as stored.
- Replaces: none

D-1103 answers FR-1 of the Figma round of M2 on 2026-12-21.

## D-1104 retries a dead job without a dialog and shows jobs without a log

- Date: 2026-12-21
- Stage: 8
- Decision: "Retry" shows only on a dead job, for holders of its `required_right`, and asks no confirmation. A refused retry of a build whose row is gone says "The build no longer exists". A job without a log, such as `SignRelease`, shows a table of its attempts with their messages. Frame J5 `260:452` shows it.
- Rejected: A confirmation dialog. A separate page per kind.
- Replaces: none

D-1104 answers FR-6 and FR-7 of the Figma round of M2 on 2026-12-21.
## D-1032 shows the scan state on the overview and on Sources

- Date: 2026-12-21
- Stage: 8
- Decision: Figma frames A7a to A7e and A9a to A9c show the scan state of each source as a pill. A failing source gets its cause on a line below it. One "Scan now" per card scans every repository of the application. The status `SCANNING` comes from the job that the repository row names in `scan_job_id`. The page polls every 5 s while a source scans.
- Rejected: "Scan now" per source row. The scan state on Sources only. A text from the API.
- Replaces: none

D-1032 answers SG-5 of the spec gate of plan 12 on 2026-12-21.

## D-1105 shows the size of a release and of each pin

- Date: 2026-12-21
- Stage: 8
- Decision: The build record holds the bytes of the chart and of each image. It also holds the platform count of each image. `ChartPin` and `ImagePin` carry `size_bytes`, and `ImagePin` carries `platforms`. `Release` carries `bundle_bytes`: the distinct blobs that the release names, envelope included, counted as the page Bundle store counts them. A release without its bundle answers 0. Frame R2 `264:128` shows the sizes on top.
- Rejected: Sizes only on the page Bundle store. A sum of the pins, which counts shared layers twice.
- Replaces: none

D-1105 answers an annotation on frame R2 in the Figma round of M2 on 2026-12-21.

## D-1106 lays out the releases of an application as now, needs you, and released

- Date: 2026-12-21
- Stage: 8
- Decision: The tab Releases of an application shows three cards. Now lists the rows in `building` and `signing`. Needs you lists the rows in `failed` with their messages. Released lists the released rows, newest first. A chip beside the number names the person who started a build. A build of a scan shows no chip. The list shows no bundle, no attempts, and no mark for a gap in the numbers. A release opens on its own page at `…/releases/<n>` (D-979). That page shows the size, the commits with their signature marks, the pins, the hashes, and links to both jobs. "Build now" sits in the header of the application, beside Settings. The project sidebar gets no Releases entry. Frames R1 to R5 show it.
- Rejected: The rollout strip of draft `63:606`, which waits for rollouts. A drawer for a build, as in draft `108:2422`. A column "Started by". A column for the signature mark.
- Replaces: none

D-1106 answers FR-8 to FR-13 and the annotations on R1 to R3 in the Figma round of M2.
## D-1033 binds a sealed scan credential to the ID of its job

- Date: 2026-12-21
- Stage: 8
- Decision: The `info` of a seal for a scan holds the bytes `konfidence.scan.v1:` followed by the job ID as text. The core takes the job ID from the lease of `GetScan`. The scanner takes it from the job it runs. Both sides build `info` without a field of the protocol.
- Rejected: `info` as a field of `GetScanResponse`, which lets a core bind a seal to another job.
- Replaces: none

D-1033 answers finding 8 of the plan adversary of plan 12 on 2026-12-21.

## D-1034 limits the GitHub call of the keyring to 4 s

- Date: 2026-12-21
- Stage: 8
- Decision: The call of `SealGitHubAppToken` to GitHub times out after 4 s. A keyring call of the core carries a deadline of 5 s (D-557), so a slow GitHub ends as `unavailable` and not as a deadline of the core.
- Rejected: A deadline of 15 s for this one call, which adds an exception to D-557.
- Replaces: the 10 s timeout of D-1018

D-1034 answers finding 13 of the plan adversary of plan 12 on 2026-12-21.

## D-1035 makes a repository due when a source names an unrecorded path

- Date: 2026-12-21
- Stage: 8
- Decision: `StartDueScans` selects a repository when its `next_scan_at` has passed, or when a source names a path of it without a recorded path state. A new application on a repository that another application already scans therefore gets its first build within one sweep, as scanner §12 states.
- Rejected: A call from `application` into `repository` that moves `next_scan_at` on create. It writes a table of another package from a third.
- Replaces: none

D-1035 answers a question of the test agents of plan 12 on 2026-12-21.

## D-1036 fixes the details of the scanner protocol that the specs left open

- Date: 2026-12-21
- Stage: 8
- Decision: A repository ID in the job argument, in `GetScan`, and in `RecordScan` holds the UUID as text. A result of an older scan answers OK, changes nothing, and finishes the job. The end of a scan is the time at which the core records `RecordScan`. `GetScanResponse` uses `CredentialKind` of the repository package, and `UNSPECIFIED` marks a public repository. The parameter of a limit names its setting. `limits.repositorySize` counts bytes, and 500 MB means 500 × 10^6.
- Rejected: The public ID `rep_…` on the internal API, which the core would decode on every call. An error for an older scan, which makes the scanner retry a result nobody needs.
- Replaces: none

D-1036 answers questions of the test agents of plan 12 on 2026-12-21.

## D-1107 lays out Registries as images, pull order, and entries

- Date: 2026-12-21
- Stage: 8
- Decision: Project settings › Registries shows three blocks in this order. The card Images picks copy or source through `UpdateProject`, with a hint that a change counts from the next build. A fixed note states the pull order: the longest matching entry, then the GitHub fallback for `ghcr.io`, then no credential. The table lists pattern, login host, username, and the time of the last change, with a row menu. One dialog adds and edits an entry. Its token field stays empty and write-only. Delete sits in that dialog and asks once in place. A `ghcr.io` pattern refuses a token without `ghp_` before the call. The header counts the entries against the limit of 50. Frames G1 to G4, GM1, and GM2 show it.
- Rejected: A column for the person of the last change, which the API does not record. Mirrors in the note, which the installation configures. A list of the chart repositories that serve the GitHub fallback.
- Replaces: none

D-1107 answers the Registries round of the Figma round of M2 on 2026-12-21.
## D-1037 words the cause of an internal scan failure

- Date: 2026-12-21
- Stage: 8
- Decision: The UI shows `INTERNAL` as "the scan failed, and the log of the scanner names the cause". The text keeps the lowercase style of the other causes in scanner §10. D-267 names a fixed text but gives no wording.
- Rejected: "Something went wrong. Try again.", which reads as an alert and asks for an action that does not help.
- Replaces: none

D-1037 answers a question of K-17 of plan 12 on 2026-12-21.

## D-1108 lays out the Bundle store as space, rules, and releases with a bundle

- Date: 2026-12-21
- Stage: 8
- Decision: Project settings › Bundle store shows three cards. Space shows `used_bytes` and the count of releases with a bundle. Lifecycle rules sets `keep` and a maximum age in whole days, from 1 to 3650, behind a switch. It names its source and offers "Use the installation defaults" for an override. Releases with a bundle lists each release with its size and the reasons that keep it. Each row offers Keep or Stop keeping. "Clean up now" opens a preview that names each release, the freed bytes, and the grace period. A stale preview shows the new list in place. After the cleanup, the page links the `ApplyLifecycle` job. The API adds `StoredRelease` with its reasons, the grace period in the preview, and the job ID. Frames B1 to B4, BM1, and BM2 show it.
- Rejected: A preview on every load of the page. A list of releases without a bundle, which the release page already marks. A maximum age as a free duration.
- Replaces: none

D-1108 answers the Bundle store round of the Figma round of M2 on 2026-12-21.

## D-1109 keeps the token of a registry entry when its pattern or login host changes

- Date: 2026-12-21
- Stage: 8
- Decision: An edit of the pattern or the login host of a registry entry keeps its stored token. Konfidence accepts the risk of this. A member with `project.edit` can point the token of another member at a host they control. The builder then sends that token there, and no allow-list stops it (D-983).
- Rejected: A new token on each change of the pattern or the login host.
- Replaces: none

D-1109 answers RG-48 of the planning round on 2026-12-21.

## D-1200 splits keysets from the re-signing of kept releases

- Date: 2026-12-21
- Stage: 8
- Decision: M2b builds keysets, staging, publication, the chain, `CheckKeys`, and the read API. The re-signing of kept releases lands in M2f. It needs the release and blob columns of M2a. M2b ships the migration of `keyset.keyset` first, and M2a rebases on it for its foreign key.
- Rejected: M2b after M2a merges. A foreign key of M2a to a table that does not exist yet.
- Replaces: D-952 in part

D-1200 answers KS-1 of the planning round on 2026-12-21.

## D-1201 adds the right key.read for signing keys

- Date: 2026-12-21
- Stage: 8
- Decision: A new right `key.read` reads keysets, keys, fingerprints, and the rotation state. Administrators hold it. A custom role can hold it without the rights that read members.
- Rejected: `organisation.read`. Any member of the organisation. Reading with `key.edit`.
- Replaces: none

D-1201 answers KS-2 of the planning round on 2026-12-21.

## D-1202 lets an administrator start a keyset rotation

- Date: 2026-12-21
- Stage: 8
- Decision: The public call `StartKeysetRotation` enqueues the rotation job of the organisation. It needs `key.edit`, sudo mode, and a `request_id`. While a rotation is staged, a second call changes nothing. It adds to the daily job of D-897 and replaces nothing of it.
- Rejected: Rotation only through the CLI. No manual rotation.
- Replaces: none

D-1202 answers KS-3 of the planning round on 2026-12-21.

## D-1203 shows the root warning to superadmins and in metrics

- Date: 2026-12-21
- Stage: 8
- Decision: The signer reports each configured root with its ID, `sign_until`, and whether it is current or next. It reports them in `CheckKeys` and in `EnqueueDueKeysets`. The core stores them in `keyset.root`. Superadmins see the warning and the count of organisations on the old root. Metrics on the operations port carry the time left per root and the organisations per rotation state. Organisation admins see only the effect: a blocked rotation and the expiry of their keys.
- Rejected: The root warning for organisation admins. Logs only.
- Replaces: none

D-1203 answers KS-4 of the planning round on 2026-12-21.

## D-1204 keeps one rotation row per organisation

- Date: 2026-12-21
- Stage: 8
- Decision: `keyset.rotation` holds one row per organisation with the ID of its last rotation job. The core reads that job through the broker. The page shows five states. Idle shows the next due time. Running shows the staged number and the releases re-signed out of all. Waiting means the job is not claimed. Failed shows the message of the dead job. Blocked means the rotation is due, but the root no longer signs.
- Rejected: A hook on a dead job. A search of the broker by kind and scope.
- Replaces: none

D-1204 answers KS-5 of the planning round on 2026-12-21.

## D-1205 serves keysets by number through KeysetService

- Date: 2026-12-21
- Stage: 8
- Decision: The public area `keyset` holds `KeysetService` with `ListKeysets`, `GetKeysetRotation`, and `StartKeysetRotation`. `ListKeysets` includes staged keysets and flags the current one. A keyset goes by its number within the organisation and has no public ID. A key carries the prefix `key_`. A fingerprint is the SHA-256 of the encoded public key in lowercase hex, as the bridge prints it. The page also shows the key ID and the root ID.
- Rejected: A public ID per keyset. Key IDs without fingerprints.
- Replaces: none

D-1205 answers KS-6 and KS-7 of the planning round on 2026-12-21.

## D-1206 stops only the affected organisations on a root mismatch

- Date: 2026-12-21
- Stage: 8
- Decision: `CheckKeys` stops every job only on a KEK mismatch, or when no current keyset names a configured root. A partial mismatch fails the jobs of those organisations, and the message names them. `CheckKeysets` runs once per period, and at the first start of the core in a period. It runs with the right `installation.operate`. A method of an installation job serves every organisation.
- Rejected: One stop of every job for any mismatch. A `CheckKeysets` at every start.
- Replaces: D-903 in part, the run "at each start of the core"

D-1206 answers KS-8 to KS-11 of the planning round on 2026-12-21.

## D-1207 settles races of keysets and releases

- Date: 2026-12-21
- Stage: 8
- Decision: Keyset 1 names the newest configured root, so a new organisation is not due at once. Two rotation jobs of one organisation may run, and they converge. `StageKeyset` answers `aborted` when another staged keyset of that number exists. `PublishKeyset` of a published number completes the job. Publication drops the staged envelopes of releases whose bundle is removed, and their blobs get a collection time. `keyset` exports `LockCurrent`. `FinishRelease` locks the current keyset `FOR SHARE`. `PublishKeyset` locks it `FOR UPDATE` before its check.
- Rejected: Keyset 1 on the old root. A skip of organisations with an open job. A release signed by the old key after publication.
- Replaces: none

D-1207 answers KS-12 to KS-15 of the planning round on 2026-12-21.

## D-1208 keeps the keyset spec free of new config and public chains

- Date: 2026-12-21
- Stage: 8
- Decision: The keyset spec adds no config key. Lifetimes and the root warning stay under `signer.*`, and the period stays a code constant. Only a Go export serves the chain to Enrol, Sync, and the archive builder. The keyset spec defines the messages of the seven keyset methods, and the signer spec refers to them. The audit of rotations waits for Q-398.
- Rejected: A config key for the period. The chain in the public API.
- Replaces: none

D-1208 answers KS-16 to KS-18 and KS-21 of the planning round on 2026-12-21.

## D-1250 defers the transparency log past the MVP

- Date: 2026-12-21
- Stage: 8
- Decision: The MVP ships without the transparency log. In the MVP, the signer signs an intent without a proof check. The intent spec of M4 defines `SignIntent`. The protocol drops the checkpoint rules and reserves their field numbers. The bridge keeps no checkpoint. Each keyset keeps its log key, so the keyset format stays stable. D-1251 to D-1255 hold the design for the later build. No log spec gets written before then. TL-10 stays open: the log must keep working after a database restore.
- Rejected: The log in the MVP. Nobody outside the core reads it without witnesses or an auditor API. In single-binary mode the core reaches the intent key. A restore and a rewrite look the same to a bridge.
- Replaces: D-114 and D-422 for the MVP. D-901: the intent spec of M4 defines `SignIntent`. D-902 in part: the MVP has no queue `sign-checkpoint`. D-116 and D-132 hold after the MVP.

D-1250 answers LOG-1 to LOG-3 of the planning round on 2026-12-21.

## D-1251 lets the log spec add the proof check and three entry kinds

- Date: 2026-12-21
- Stage: 8
- Decision: When the log is built, its spec adds the proof check to `SignIntent`. It defines `SignCheckpoint`, the SignerService methods, and the entry formats. Version 0.1.0 holds promotion, intent, and keyset entries. Approval and gate result entries stay reserved until their own specs exist.
- Rejected: `SignIntent` left to the promoter spec. All five entry kinds at once. Grant reports and bridge key events as entries.
- Replaces: none

D-1251 answers TL-1 and TL-2 of the planning round on 2026-12-21.

## D-1252 makes the bridge check that its intent is in the log

- Date: 2026-12-21
- Stage: 8
- Decision: When the log is built, the core logs each signed intent. A sync carries an inclusion proof, and the bridge refuses an intent outside the checkpoint. For each changed slot, the signer checks the promotion entry against the slot. A checkpoint signed by the log key must include that entry. The order is promotion entry, checkpoint, intent, intent entry, checkpoint, sync. Checkpoint jobs merge to one pending job per organisation. Before it signs a checkpoint, the signer checks the previous signature and a consistency proof. A checkpoint gets signed when the log grew, or when a new keyset carries a newer log key.
- Rejected: Consistency checks only. A content check without inclusion. A fixed interval of checkpoints.
- Replaces: none

D-1252 answers TL-3 to TL-7 of the planning round on 2026-12-21.

## D-1253 names the log and its checkpoint key

- Date: 2026-12-21
- Stage: 8
- Decision: When the log is built, `Checkpoint` carries `keyset_number`. The bridge verifies with the log key of that keyset. It accepts numbers from its stored keyset up to its newest one, with an unexpired key. The origin is `konfidence.cloud/log/<org public ID>`. A bridge without a stored checkpoint pins the first one it receives, online or offline.
- Rejected: Trying the log keys of two keysets. An origin from `publicURL` or the slug. A checkpoint in `EnrolResponse`.
- Replaces: none

D-1253 answers TL-8, TL-9, and TL-14 of the planning round on 2026-12-21.

## D-1254 reports a refused checkpoint and carries proofs offline

- Date: 2026-12-21
- Stage: 8
- Decision: When the log is built, a bridge that refuses a checkpoint logs it. It also raises a Kubernetes Event and a status condition. Its `Heartbeat` carries the reason and both sizes, and offline bridges put it in the attestation. The attestation head carries the checkpoint size and root of the bridge. An archive carries one consistency proof from each size the landscape may hold.
- Rejected: Reports on the landscape only. One proof from the newest attested size. No log check offline.
- Replaces: none

D-1254 answers TL-11 to TL-13 of the planning round on 2026-12-21.

## D-1255 stores the log insert-only and accepts the split view

- Date: 2026-12-21
- Stage: 8
- Decision: When the log is built, it lives in `controlplane/core/internal/translog`, schema `translog`. Core, signer, and bridge use `golang.org/x/mod/sumdb/tlog`. Rows are insert-only, and a trigger refuses UPDATE, DELETE, and TRUNCATE. The log keeps every entry, with no config key. The fake bridge gets its sync in the round on trust. Witnesses, an auditor API, approval and gate content, and personal data stay out. Without witnesses, a compromised core can show different logs to different bridges. Konfidence accepts this risk. Bridges sign the size and root they hold, so a comparison of signed views reveals the split.
- Rejected: Tiles in rows. Merkle code of our own. A review in place of the trigger. Pruning before growth is measured.
- Replaces: none

D-1255 answers TL-15 to TL-20 of the planning round on 2026-12-21.

## D-1256 keeps the audit log out of the MVP

- Date: 2026-12-21
- Stage: 8
- Decision: The audit log comes after the MVP, together with the transparency log. In the MVP, the domain rows record who acted. A release records whether a person or a scan started it, and a promotion records its author. Q-398 stays open.
- Rejected: An audit log in the MVP as the replacement for the transparency log.
- Replaces: D-444 in part: the audit entry of an override comes after the MVP

D-1256 answers LOG-4 of the planning round on 2026-12-21.

## D-1257 keeps the path states of an application with a restricting foreign key

- Date: 2026-12-21
- Stage: 8
- Decision: `repository.path_state.application_id` references `application.application (id)` with `ON DELETE RESTRICT`. A foreign key across owners never cascades (db spec §9). The slice that deletes applications deletes their path states first, through a function of `repository`.
- Rejected: `ON DELETE CASCADE`, which repository spec 0.5.3 named and the ownership test refuses.
- Replaces: the `ON DELETE CASCADE` of `path_state.application_id` in repository spec 0.5.3

D-1257 answers a failure of the ownership test in plan 12 on 2026-12-21.

## D-1258 keeps the interval of a failing repository

- Date: 2026-12-21
- Stage: 8
- Decision: A repository with a failed last scan is due only by its `next_scan_at`. The rule of D-1035 for an unrecorded path applies only while the last scan succeeded. Otherwise the sweep scanned a failing repository every minute, because only a success records path states.
- Rejected: Recording path states on a failure, which a failure does not know.
- Replaces: the scope of D-1035

D-1258 answers finding 1 of gate B of plan 12 on 2026-12-21.

## D-1259 binds a scan lease to its repository

- Date: 2026-12-21
- Stage: 8
- Decision: `GetScan` and `RecordScan` accept only the lease of the job `ScanRepository` whose argument names the requested repository. A lease of the same project for another repository gets `permission_denied`.
- Rejected: A check of the project alone, which let one scan job read the credential of another repository.
- Replaces: none

D-1259 answers finding 4 of gate B of plan 12 on 2026-12-21.

## D-1260 lets the core record a failed hand-over of a credential

- Date: 2026-12-21
- Stage: 8
- Decision: When `GetScan` cannot seal the credential, the core records the failure with its own time and finishes the job. `GITHUB_REFUSED` records `CREDENTIAL_REFUSED`. Every other cause records `INTERNAL`. The core answers `failed_precondition` with the reason `SCAN_FAILED`, and the scanner returns nil.
- Rejected: A failure that the scanner records with its own clock, which drops a later success when the clocks differ.
- Replaces: none

D-1260 answers findings 2 and 3 of gate B of plan 12 on 2026-12-21.

## D-1261 limits the listing of refs

- Date: 2026-12-21
- Stage: 8
- Decision: A listing above `limits.listSize`, 10 MB by default, fails the scan with `LIMIT_EXCEEDED` and that name. The scanner keeps the `git ls-remote` of a tag pattern. `git ls-remote` sends no ref prefix for a pattern, so the server lists every tag anyway, and only the limit protects the memory.
- Rejected: An unlimited listing, which a repository with a million tags turns into a memory exhaustion of the core process. A listing through `git fetch` with a refspec, which sends a prefix but adds a second code path for one saving.
- Replaces: none

D-1261 answers finding 5 of gate B of plan 12 on 2026-12-21.

## D-1262 starts the cause line with a capital letter

- Date: 2026-12-21
- Stage: 8
- Decision: The UI starts the cause line of a failing source with a capital letter, as the Figma frames show. Scanner spec §10 keeps its texts in lowercase, as parts of a sentence.
- Rejected: Lowercase in the UI, which D-1037 implied and Figma does not show.
- Replaces: the display style of D-1037

D-1262 answers finding 10 of gate B of plan 12 on 2026-12-21.

## D-1209 puts the signing job in the catalog before its subscriber

- Date: 2026-12-21
- Stage: 8
- Decision: M2a adds the queue `sign-release` and the kind `SignRelease` to the jobs catalog. The kind takes the values of signer spec §9, with the default priority Normal. `FinishBuild` sets the priority of its build on each draft (D-910). No component subscribes to `sign-release` before M2f. A `SignRelease` waits there and uses no attempt, as a `BuildRelease` does before M2c (D-990).
- Rejected: The kind in M2f only. `FinishBuild` of M2a would then have nothing to enqueue.
- Replaces: none

D-1209 answers KS-22 of the planning round on 2026-12-21.

## D-1210 locks the rotation row for releases and publication

- Date: 2026-12-21
- Stage: 8
- Decision: `LockCurrent` locks the rotation row of the organisation, not the current keyset row. `FinishRelease` takes it `FOR SHARE`, and `PublishKeyset` takes it `FOR UPDATE`. Each publication changes which keyset row is current. The rotation row stays the same row.
- Rejected: A lock on the current keyset row.
- Replaces: D-1207 in part: the row that `FinishRelease` and `PublishKeyset` lock

D-1210 answers KS-23 of the planning round on 2026-12-21.

## D-1211 shares the keyset check in internal/keysetverify

- Date: 2026-12-21
- Stage: 8
- Decision: `StageKeyset` checks the signatures of a keyset against the chain rules of protocol spec §6. The bridge runs the same check. The code lives in `internal/keysetverify`, which core and bridge share. The package gets its `SPEC.md` before its code (layout spec §8).
- Rejected: A check in the bridge only. Two copies of the check.
- Replaces: none

D-1211 answers KS-25 of the planning round on 2026-12-21.

## D-1212 accepts the root API and the rotation details of keyset spec 0.1.1

- Date: 2026-12-21
- Stage: 8
- Decision: `SigningRootService.ListSigningRoots` shows the root warning to superadmins at `/api/v1alpha1/signingRoots`. The metrics are `konfidence.signer.root.sign_remaining` and `konfidence.keyset.organisations` with the attribute `state`. A rotation that a person starts runs with the priority Interactive. The rotation row stores the time of the request in `requested_at`.
- Rejected: Roots in an organisation API, where organisation admins would see them (D-1203).
- Replaces: none

D-1212 answers KS-24 and KS-26 of the planning round on 2026-12-21.

## D-1213 keeps the statements and the Audit entry, and gives override records to the gate spec

- Date: 2026-12-21
- Stage: 8
- Decision: The issuer statements, the statement key, and `KEY_PURPOSE_STATEMENT` stay in the specs. The MVP builds nothing new on them. They return with the proof check of the signer (D-1251). The gate spec makes a gate override row record its actor and the second factor. Until Q-398, no row records enrolments, key changes, or binding changes. The audit log spec covers these events. The MVP navigation keeps "Audit" as an inactive entry.
- Rejected: Statements removed from the specs. An override row without its actor. A hidden "Audit" entry.
- Replaces: none

D-1213 answers SW-1 to SW-4 of the planning round on 2026-12-21.

## D-1263 names every instruction file AGENTS.md

- Date: 2026-12-22
- Stage: 8
- Decision: The instruction file of the repository and of each directory is `AGENTS.md`. Claude Code, Codex, Copilot, Cursor, Amp, OpenCode, and Zed read it. The repository keeps no `CLAUDE.md`. Entries above that name `CLAUDE.md` (D-188) stay as written. Read them as `AGENTS.md`.
- Rejected: A `CLAUDE.md` symlink to `AGENTS.md`, because Windows checkouts break symlinks and the Edit tool of Claude Code refuses to write through one. Both files side by side, because they drift.
- Replaces: D-188 in part: the file name of the short form of a spec

## D-1264 permits a direct bridge-port test driver before the fake exists

- Date: 2026-12-24
- Stage: 8
- Decision: The initial `Enrol` key-binding slice tests the real bridge port through a direct gRPC caller while `bridge/bridgefake` is not yet implemented. Once the fake exists, tests of the complete enrolment flow drive it through the ordinary bridge port. The temporary driver is test-only and changes no production bridge behavior.
- Rejected: Build the complete fake, including signed-chain verification and persistent identity, as a prerequisite to the first key-binding tests.
- Replaces: D-960 in part, only for the initial key-binding tests before the fake exists

## D-1265 fixes the initial bridge service shape without guessing later fields

- Date: 2026-12-24
- Stage: 8
- Decision: The first bridge-port slice declares all seven methods of `BridgeService` in protobuf. It fully defines `Enrol` and the signed envelope, signature, and public-key messages. Later calls return `unimplemented` until their slices. Their messages may carry the fields already fixed by the bridge-protocol spec; messages whose fields or field numbers are not yet fixed stay empty until their slice settles them. No production handler may infer meaning from an empty placeholder.
- Rejected: A service with only `Enrol`. Invent field numbers for the later calls before their contracts are settled.
- Replaces: none

## D-1266 matches bridge mode wire numbers to landscape modes

- Date: 2026-12-24
- Stage: 8
- Decision: The bridge `Mode` enum uses `MODE_UNSPECIFIED = 0`, `MODE_ONLINE = 1`, `MODE_AIRGAPPED = 2`, and `MODE_OFFLINE = 3`, matching the public landscape connection mode. An omitted or unspecified mode gets `invalid_argument` without binding a code.
- Rejected: Interpret the protobuf zero value as online, or assign independent numbers to the bridge mode.
- Replaces: none
