# Requirements for the Konfidence redesign

This file lists what Konfidence must do after the redesign.
It is for engineers who take part in the design discussions.
Check a design proposal against these entries before you record a decision.

Each entry names its source.
An entry without a stage discussion behind it is a starting position, not a settled requirement.

## The kickoff on 2026-12-10 set seven starting requirements

| ID | Requirement | Stage |
|----|-------------|-------|
| R-001 | Konfidence deploys to thousands of clusters. | 0 |
| R-002 | One central control view covers everything related to rollouts. | 8 |
| R-003 | The first supported workflow is Git-centred. | 3 |
| R-004 | Konfidence connects to user repositories, and users set up that connection themselves. | 3 |
| R-005 | Konfidence supports multiple projects and isolates each project from the others. | 2 |
| R-006 | Konfidence proves its identity to external systems with workload identity. Vault is one such system. SPIFFE support is optional. | 2 |
| R-007 | A database holds all Konfidence state. Kubernetes objects do not. | 4 |

Source for all seven entries: kickoff conversation, 2026-12-10.
A follow-up on the same day reworded R-006.
The first wording required SPIFFE for the Vault integration.

## The stage 0 discussion on 2026-12-10 added three requirements

| ID | Requirement | Stage |
|----|-------------|-------|
| R-008 | Konfidence supports flat setups first. The design keeps tree-shaped setups possible. | 0 |
| R-009 | Konfidence promotes pinned versions to online and offline landscapes. | 7 |
| R-010 | The control plane states intent, and each landscape attests what it runs. | 6 |

Source for these three entries: stage 0 conversation, 2026-12-10.
D-045 narrowed R-008 on the same day.
The first wording required nested setups from the start.

## A stage 0 follow-up on 2026-12-10 added four requirements

| ID | Requirement | Stage |
|----|-------------|-------|
| R-011 | Konfidence reads registry credentials from Vault. | 2 |
| R-012 | Konfidence has first-party support for webhooks. | 4 |
| R-013 | Konfidence integrates with monitoring systems. Prometheus comes first. | 7 |
| R-014 | Konfidence shows DORA metrics. | 8 |

Source for these four entries: stage 0 follow-up, 2026-12-10.

## The first answer round on 2026-12-10 added 14 requirements

| ID | Requirement | Stage |
|----|-------------|-------|
| R-015 | One installation handles about 1000 projects. Each project has about 1000 landscapes and 10 to 50 applications. | 4 |
| R-016 | Most applications release about once per hour. Some release more than 30 times per hour, and those releases end at early waves. | 4 |
| R-017 | One promotion can target every landscape of a project, and each of them can be offline. | 7 |
| R-018 | A promotion reaches an online landscape within 1 min. | 6 |
| R-019 | Other parties than the control plane's operator run the landscapes. Their admins can refuse a deployment. | 0 |
| R-020 | Konfidence builds bundles from Git sources and from OCI sources. An OCI source is a packaged chart in a registry. | 3 |
| R-021 | Change detection works on Git. OCI change detection can follow later. | 3 |
| R-022 | Per-landscape values come from the application repository, a separate repository, the UI, or landscape policy. | 3 |
| R-023 | Image transfer, value overrides per landscape, namespaces per project, and health reporting are in scope. Quota per project follows later. | 0 |
| R-024 | The API serves the UI, the CLI, CI systems, and a Terraform provider. | 4 |
| R-025 | Konfidence aims for SOC 2 compliance in security, availability, and confidentiality. Konfidence itself blocks none of them. | 9 |
| R-026 | Konfidence reports GitHub deployment statuses and status checks. The priority is low. | 3 |
| R-027 | The first demonstration follows seven steps: Git, worker, store, promote, transfer, apply, attest. | 0 |
| R-028 | A setting decides which status leaves a landscape. | 6 |

Source for these 14 entries: answers to the question catalogue, 2026-12-10.
R-015 and R-016 state the end goal, not the first release.
A follow-up on the same day reworded R-016.
The first wording gave every application the rate of 30 releases per hour.

## The second answer round on 2026-12-10 added six requirements

| ID | Requirement | Stage |
|----|-------------|-------|
| R-029 | IT professionals, service operators, and product managers use Konfidence to roll out approved software. | 0 |
| R-030 | These users work at telcos, service providers, and enterprises. | 0 |
| R-031 | Landscapes sit in separate high-security network zones and under different legal requirements, such as sovereign clouds. | 0 |
| R-032 | One installation holds more than 5000 distinct landscapes. | 4 |
| R-033 | Konfidence measures which share of releases reaches each wave of a rollout. | 8 |
| R-034 | Argo CD can apply a bundle on a landscape. | 6 |

Source for these six entries: answers to the stage 0 questions, 2026-12-10.
R-032 states the end goal, not the first release.
At the peak rate of R-016, more than 95 percent of releases stop before the second wave.
That figure comes from the source's experience.

## A discussion of release rates on 2026-12-10 added one requirement

| ID | Requirement | Stage |
|----|-------------|-------|
| R-035 | Before approval, a fast lane promotes releases automatically to early environments and deploys them quickly. | 7 |

Source for this entry: discussion of release rates, 2026-12-10.
No figure stands behind "quickly" yet (D-056).

## The third answer round on 2026-12-10 added five requirements

| ID | Requirement | Stage |
|----|-------------|-------|
| R-036 | A landscape operator logs in to their organisation and acts within a role. | 2 |
| R-037 | A landscape operator downloads bundles for offline deployment from a minimal UI. | 8 |
| R-038 | A landscape operator can enrol a landscape through the UI or the API. Owners can require an approval. | 5 |
| R-039 | Some project data stays in one region or country. This mode follows after the first release. | 4 |
| R-040 | The first webhook events are "new release" and "bundle done". The list grows over time. | 4 |

Source for these five entries: answers to the question catalogue, 2026-12-10.
After a "new release" event, an operator feeds an offline landscape.
A "bundle done" event lets a compliance scanner hook in.
The same round reworded R-013, R-020, R-023, and R-025.
On some criteria of R-025, the installation decides the result.

## An answer on 2026-12-11 added one requirement

| ID | Requirement | Stage |
|----|-------------|-------|
| R-041 | A developer pushes changes to their repository and monitors the rollout of their applications. | 0 |

Source for this entry: answer to Q-177, 2026-12-11.
The developer joins the three kinds of users of R-029.
D-107 lets a developer start a promotion and roll back.

## The answer to Q-175 gave the landscape operator a command-line client

| ID | Requirement | Stage |
|----|-------------|-------|
| R-042 | A landscape operator gets the signed attestation of a landscape with a command-line client. | 6 |

Source for this entry: answer to Q-175, 2026-12-14.
D-112 fixes the format of the attestation.
D-113 lets the client read the stored attestation through the Kubernetes API.

## The answer to Q-211 lets the operator change what leaves the landscape

| ID | Requirement | Stage |
|----|-------------|-------|
| R-043 | A landscape operator can add information to an attestation and redact information from it before it leaves the landscape. | 6 |
| R-044 | The format of an attestation is open. | 6 |

Source for these entries: answer to Q-211, 2026-12-14.
The operator redacts what they do not want to expose.
Q-222 to Q-226 ask what the two entries cover.

## The design owner put five threats in scope on 2026-12-14

| ID | Requirement | Stage |
|----|-------------|-------|
| R-045 | The design considers five threats: a compromised control plane, a compromised bridge, a hostile project, a stolen Git credential, and a tampered offline medium. | 9 |

Source for this entry: statement of the design owner on Q-086, 2026-12-14.
The statement gives no order, so Q-086 stays open for the ranking.
The stolen Git credential covers two cases: the read credential of Konfidence, and a push credential of a developer.
That reading comes from the answer to Q-228 on 2026-12-14.
D-114, D-115, and D-116 follow from this entry.
D-127 ranks the five threats on 2026-12-15 and answers Q-086.

## The design owner asked for values per ring on 2026-12-14

| ID | Requirement | Stage |
|----|-------------|-------|
| R-046 | A user customises the values of an application per ring. | 3 |

Source for this entry: request of the design owner for a UI draft, 2026-12-14.
The request spoke of regions, and Q-241 asks what a region is.
Q-242 to Q-248 ask how ring values and placeholders work.
D-119 and D-124 to D-126 answered them on 2026-12-15, and Q-256 remains.
The design owner dropped placeholders on 2026-12-15 (D-144), and R-046 lost its second sentence.
