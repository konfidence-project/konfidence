# Open questions in the Konfidence redesign

This file lists every piece of information the design still needs.
It is for engineers who take part in the design discussions.
Answer a question by its ID, then move the result to `decisions.md` or `requirements.md`.

## Each question names the form of its answer

| Answer as | Meaning |
|-----------|---------|
| yes/no | One word is enough |
| pick | Choose from the options in the question |
| list | Name the items |
| number | Give a figure, with a unit |
| prose | Describe it in a few sentences |

IDs of the form `D-<AREA>-<NN>` refer to the October 2026 design.
An answered question leaves this file, and its ID stays retired.

## Stage 1 has no open question

D-118 and D-119 answered Q-158 and Q-241 on 2026-12-15.
The glossary follows the decisions up to D-126, which answered Q-140 on the same day.

## Stage 2 asks how a bridge reaches the identity service

| ID | Question | Answer as |
|----|----------|-----------|
| Q-254 | How does a bridge ask the identity service for its token: through the core (D-117), or directly? | pick |

D-120 and D-121 answered Q-142 and Q-148 on 2026-12-15.
D-015 lets a bridge dial out to the control plane only, and D-038 gives it three calls.

## Stage 3 asks how values reach a chart

| ID | Question | Answer as |
|----|----------|-----------|
| Q-256 | Does `values.yaml` win over every level of D-124, or lose to all of them as D-077 says? Where does the landscape policy rank? | pick |

D-122 to D-126 answered Q-207, Q-208, Q-239, Q-242 to Q-244, and Q-246 to Q-248 on 2026-12-15.
The design owner proposed Helm values that Konfidence fills when it parses them.
Helm itself does not render templates inside a values file.
The Grafana chart 15.0.0 puts `{{ .Chart.AppVersion }}` into its own `values.yaml`.
Its templates call `tpl` 122 times, so a value may hold a template on purpose.
A parser that fills every `{{ }}` breaks such charts, so D-141 chose `${{ }}` on 2026-12-15.
D-143 keeps placeholders out of image references, and it retired Q-255 and Q-262 on 2026-12-15.
D-144 drops placeholders and retired Q-257 on the same day.
D-145 answered Q-263 on the same day: an image value on a ring is user error.
The draft `drafts/app-settings-values.png` still shows placeholders.

## Stage 4 asks which component reads gate signals

| ID | Question | Answer as |
|----|----------|-----------|
| Q-264 | Which component reads the Prometheus signals that gates use: the promotion engine, or a worker (D-065, D-147)? | pick |
| Q-265 | Are the intermediate that decrypts credentials and the internal KMS service of D-152 one component? | yes/no |
| Q-272 | Which handler answers the HTTP calls of the UI: connect-go next to grpc-go, grpc-gateway, or a gRPC-Web proxy (D-162)? | pick |

D-146 to D-152 answered eleven questions of this stage on 2026-12-15.
The design owner gave no figure for Q-186, because sizes differ widely between applications.
Stage 4 therefore sizes the store without a typical image size.

## Stage 5 has no open question

The design position for this stage comes next, as a stage note.

## Stage 6 asks what an attestation signs and what an operator may change

| ID | Question | Answer as |
|----|----------|-----------|
| Q-192 | How many releases do the store (D-149) and the landscape registry (D-108) keep, and who sets each number? | prose |
| Q-204 | Does the bundle signature use cosign with a plain key pair, or notation with X.509 certificates? | pick |
| Q-205 | Who gives the engine the public bundle key: the bridge, or the landscape operator (D-072)? | pick |
| Q-206 | Who gives a bridge the credential for a source registry: the control plane as a short-lived token, or the operator? | pick |
| Q-209 | Which landscapes may not pull from a source registry: only offline ones, or sovereign ones too? | pick |
| Q-214 | Is the client of R-042 the Konfidence CLI of R-024, or a tool of its own for landscape operators? | pick |
| Q-215 | Does the same client also load a bundle archive into an offline landscape (D-021, R-037)? | yes/no |
| Q-216 | Does the signed input of an attestation also hold the landscape ID and the two counters of D-037? | yes/no |
| Q-217 | Does the signed input bind each digest to its slot and to the status of that slot, or is it one digest per landscape? | pick |
| Q-218 | How do the digests combine: as a hash over a sorted list, or as an arithmetic sum? | pick |
| Q-219 | Does the values digest cover the values that Konfidence delivered, or the values after the landscape policy (D-077)? | pick |
| Q-220 | Which gate results need a signature: only landscape gates in the attestation, or central gates too (D-051)? | pick |
| Q-221 | Does the signed input cover the payload of a gate result, or only the gate name and its outcome? | pick |
| Q-222 | What does an operator redact from an attestation (R-043)? | list |
| Q-223 | The operator redacted the status of a slot: does the control plane treat it as no feedback (D-091), or reject it? | pick |
| Q-224 | Is a redaction a manual step per export, or a standing rule in the landscape policy that also covers online sync? | pick |
| Q-225 | Who vouches for information that an operator adds: nobody, or the operator with a key of their own? | pick |
| Q-226 | What does an open format require (R-044): a published schema, or also a text form that the operator edits? | pick |
| Q-237 | Who names the Helm release and the namespace of a slot: the signed intent, or the landscape (D-036)? | pick |
| Q-238 | Does a sync without a change return the whole intent again, or only the slots that changed? | pick |

The architecture draft of 2026-12-11 raised Q-172 to Q-176, and D-111 answered Q-172.
The storage discussion of 2026-12-14 raised Q-185 to Q-198.
D-153 to D-156 answered eleven questions of this stage on 2026-12-15.
D-110 raised Q-203 to Q-205.
Argo CD verifies no cosign and no notation signature, which leads to Q-203.
If the bridge hands over the key, a compromised bridge defeats the check of the engine (Q-205).
D-112 and R-042 answered Q-175 on 2026-12-14 and raised Q-211 to Q-215.
The design owner answered Q-212 on 2026-12-14: the signature covers digests and not the encoded message.
That answer raised Q-216 to Q-219.
The design owner asked on 2026-12-14 for signed gate results, which raised Q-220 and Q-221.
D-113 answered Q-211 and Q-213, and R-043 and R-044 raised Q-222 to Q-226.
The sample in `samples/pingpong` raised Q-237 and Q-238 on 2026-12-14.
Its intent names no Helm release and no namespace, and its second sync returns the whole intent again.

## Stage 7 asks how a change moves across the fleet

| ID | Question | Answer as |
|----|----------|-----------|
| Q-155 | Which role draws the rollout graph, and does that person also set "feedback required"? | prose |
| Q-157 | What makes the outcome of a ring accepted (D-097), and who sets that bar? | prose |
| Q-159 | Does each application own its rollout graph, or do the applications of a project share one? | pick |
| Q-168 | Which roles exist: a fixed set, or roles that each organisation defines? | pick |
| Q-169 | Does a role granted on the organisation or on a project count for everything below it? | yes/no |
| Q-170 | Can a group of the identity provider hold a role, or only a single user? | pick |
| Q-171 | On which level does a user hold the role for an approval on a landscape (D-096)? | pick |
| Q-184 | Does a rollback pass the same rings and approvals as a promotion, or does it skip them (D-107)? | pick |
| Q-131 | Which names can exported monitoring data carry without a leak of project data? | list |

Q-131 waits until later, by decision on 2026-12-10.
Q-155 matters for D-092: it decides which role gets these settings in the UI.
D-130 answered Q-160 on 2026-12-15.
The drafts place the graph editor in the section "Rings" of the application settings (D-103).
They assume the first option of Q-159.
They also assume roles that the organisation defines (Q-168) and "yes" for Q-169.

## Stage 8 asks what the control view shows an operator

| ID | Question | Answer as |
|----|----------|-----------|
| Q-080 | Which three questions does the first screen answer for each role? | prose |
| Q-081 | Does the fleet view sort by application, by landscape, or by rollout? | pick |
| Q-161 | Which settings belong to the organisation, and which to a project? | list |
| Q-260 | Does the full diff of D-140 also reach the control plane in a sovereign setup, or may the operator redact it (D-063, R-043)? | pick |
| Q-273 | Do the current React rendering settings of D-161 mean the React Compiler, Strict Mode, or both? | pick |

D-133 to D-140 answered twelve questions of this stage on 2026-12-15.
D-161 answered Q-083 on 2026-12-15.
The drafts in `drafts/` show one proposal for Q-081 and Q-161.
The design owner asked on 2026-12-15 for a proposal for Q-161 instead of a list.
The proposal puts roles, the second factor, single sign-on, and landscape groups on the organisation.
It also puts landscapes, grants, signing keys, Vault or KMS, and the hooks for chat and e-mail there.
It puts members, the issuer, registries, the store, Git credentials, and project values on the project.
Q-161 asks which of these entries move.

## Stage 9 asks what breaks and who attacks

| ID | Question | Answer as |
|----|----------|-----------|
| Q-233 | Does D-114 still hold: does the signer check the proof before it signs, or does nobody check it for now? | pick |
| Q-240 | Does the proof behind an intent also show that the landscape belongs to the ring of the promotion (D-114)? | yes/no |

D-127 to D-132 answered eight questions of this stage on 2026-12-15.
The design owner answered Q-233 with "right now no one checks".
That answer conflicts with D-114, so Q-233 now asks whether D-114 holds.
The design owner doubts for Q-240 that the proof should carry ring membership.
In the design so far, only the signer reads a proof, and no landscape receives it.

## Stage 10 asks what the pitch and the diagram look like

| ID | Question | Answer as |
|----|----------|-----------|
| Q-090 | Does the diagram use draw.io as in October, FigJam, or Mermaid, and which views does it show? | pick |
| Q-181 | Does the developer journey start at the first setup of an application, or at a change to a running one? | pick |

A rough draft exists since 2026-12-11 in the Figma file, on the page "Architecture · redesign 2026-12".
It shows one view: the components, and the seven steps of a change (R-027).
`drafts/architecture.png` holds a copy.
Q-090 stays open for the final tool and the list of views.
A developer journey draft exists since 2026-12-11 on the page "Developer journey · redesign 2026-12".
It follows one change to a running application, and `drafts/developer-journey.png` holds a copy.

## The toolchain spec asks how the tools fit together

| ID | Question | Answer as |
|----|----------|-----------|
| Q-274 | Does the UI use pnpm or npm? | pick |
| Q-275 | Ginkgo runs Go only. Which tool tests the UI? | pick |
| Q-276 | Does the repository commit generated code, or does every build generate it? | pick |
| Q-277 | Does golangci-lint enforce the import rule of TC-23 in the toolchain spec? | yes/no |
| Q-278 | Do buf plugins run locally through mise, or remotely on the Buf Schema Registry? | pick |
| Q-279 | Which tool starts the local Postgres and the local cluster for `task dev`? | pick |

## Fourteen October decisions changed on 2026-12-10

The October 2026 design lives in the fork `nirnanaaa/konfidence` under `docs/design/`.
The rows below refer to `docs/design/decisions.md` at commit `56e0c67`.

| October decision | What it said | Replaced by |
|------------------|--------------|-------------|
| D-PROD-03 | The vector runtime integrates through builders, gates, and signed statements | D-031 |
| D-TOPO-01 | One bridge replica per landscape | D-020 |
| D-TOPO-02 | 500 to 1000 connected landscapes | R-015 |
| D-TOPO-05 | One binary runs in three modes, and workers reach the database | D-014, D-058 |
| D-TOPO-07 | Six custom resource types hold intent | R-007, D-014 |
| D-SRC-02 | `github.com` only | D-018 |
| D-SRC-03 | Git key material stays in a Kubernetes Secret | D-013 |
| D-LAND-01 | Flux is the only deployment engine | D-061 |
| D-LAND-03 | No ordering across applications in the first version | D-064 |
| D-LAND-05 | The bridge always recreates a locally deleted bundle | D-023, D-040 |
| D-XFER-02 | The blob store is the only control-plane storage for bytes | D-007 |
| D-PROMO-06 | One desired slot per application and landscape | D-036 |
| D-API-03 | The API writes intent custom resources | R-007 |
| D-API-04 | Machine callers use OIDC tokens only | D-025 |

D-061 brings Flux back.
D-LAND-03, D-LAND-04, D-XFER-06, and D-PROMO-05 name Flux objects and need a second form for Argo CD.
