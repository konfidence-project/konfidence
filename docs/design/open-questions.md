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

## Stage 2 has no open question

The design owner opened the UI basics on 2026-12-16: login, organisations, single sign-on, and SCIM.
Q-161, Q-168, Q-169, Q-170, and Q-171 bear on the same screens.
D-386 answered Q-416 on 2026-12-16, and the question for the stack raised Q-430 to Q-436.
D-387 to D-401 answered Q-414, Q-415, Q-417 to Q-429, Q-161, and Q-168 to Q-171 on the same day.
D-402 to D-408 answered Q-430 to Q-436 on the same day.
D-328 answered Q-254 on 2026-12-16.
D-120 and D-121 answered Q-142 and Q-148 on 2026-12-15.
D-015 lets a bridge dial out to the control plane only, and D-038 gives it three calls.

## Stage 3 has no open question

D-414 answered Q-256 on 2026-12-16.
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
| Q-292 | Does an analyzer reject Go identifiers in test descriptions (TC-35), or does review keep that rule? | pick |

D-146 to D-152 answered eleven questions of this stage on 2026-12-15.
The design owner gave no figure for Q-186, because sizes differ widely between applications.
Stage 4 therefore sizes the store without a typical image size.
D-165 to D-173 answered Q-272, Q-280, Q-282, and Q-283 on 2026-12-15.
D-189 and D-190 answered Q-284 and Q-285 on 2026-12-15.
D-191 answered Q-265 and Q-287 on 2026-12-15.
D-199 and D-200 answered Q-288 and Q-289 on 2026-12-15.
D-202 answered Q-290 on 2026-12-15.
The design owner deferred Q-291 and Q-292 on 2026-12-15.
D-430 made Q-291 obsolete on 2026-12-16.
D-216 and D-217 answered Q-300 and Q-301 on 2026-12-15.
D-220 and D-221 answered Q-303 and Q-304 on 2026-12-15.
D-209 to D-215 answered Q-293 to Q-299 on 2026-12-15.
D-222 to D-231 answered Q-305, Q-306, and Q-308 to Q-315 on 2026-12-16.
D-232 and D-233 answered Q-307, Q-316, and Q-317 on 2026-12-16.
D-234 to D-237 answered Q-318 to Q-321 on 2026-12-16.
D-239 to D-246 answered Q-322 and Q-325 to Q-331 on 2026-12-16.
D-247 to D-249 answered Q-323, Q-324, and Q-335 on 2026-12-16.
D-250 to D-254 answered Q-332 to Q-334, Q-336, and Q-337 on 2026-12-16.
D-258 to D-275 settled findings of the spec review on 2026-12-16.
D-276 and D-277 answered Q-338 on 2026-12-16.
D-278 settled split mode without identities on 2026-12-16.
D-279 to D-281 answered Q-339 to Q-341 on 2026-12-16.
D-282 to D-284 answered Q-302, Q-264, and Q-286 on 2026-12-16.
D-285 to D-294 answered Q-353 to Q-355 and Q-357 to Q-363 on 2026-12-16.
D-295 to D-305 answered Q-356, Q-364 to Q-366, and Q-368 to Q-374 on 2026-12-16.
D-306 to D-316 answered Q-367 and Q-375 to Q-381 on 2026-12-16.
D-324 to D-336 answered Q-342 to Q-352 and three questions of phase 4 on 2026-12-16.
D-337 to D-343 answered Q-382 to Q-388 on 2026-12-16, three of them in part.
D-344 and D-345 answered Q-391 and part of Q-390 on 2026-12-16.
D-346 answered Q-390 on 2026-12-16.
D-347 to D-352 answered Q-389 after research on 2026-12-16.
The draft of the bridge spec raised Q-392 to Q-396 on 2026-12-16.
D-354 to D-358 answered Q-392 to Q-396 on 2026-12-16, and raised Q-400 and Q-401.
D-372 and D-373 answered Q-400 and Q-401 on 2026-12-16.
The analysis for the bridge spec raised Q-403 to Q-410 on 2026-12-16.
D-375 to D-382 answered them on the same day.
The draft of the bridge spec 0.1.0 raised Q-411 to Q-413 on 2026-12-16.
D-383 to D-385 answered them on the same day.
D-317 to D-323 settled the open cases of the database spec 0.1.0 on 2026-12-16.
Two agents reviewed Q-367 first, one against the design and one against large projects such as GitLab and Shopify.

## Stage 5 has no open question

The design position for this stage comes next, as a stage note.

## Stage 6 has no open question

The architecture draft of 2026-12-11 raised Q-172 to Q-176, and D-111 answered Q-172.
The storage discussion of 2026-12-14 raised Q-185 to Q-198.
D-153 to D-156 answered eleven questions of this stage on 2026-12-15.
D-110 raised Q-203 to Q-205.
Argo CD verifies no cosign and no notation signature, which leads to Q-203.
If the bridge hands over the key, a compromised bridge defeats the check of the engine (Q-205).
D-112 and R-042 answered Q-175 on 2026-12-14 and raised Q-211 to Q-215.
D-197 answered Q-214 and Q-215: `kden` serves R-042 and loads offline archives on the landscape.
The design owner answered Q-212 on 2026-12-14: the signature covers digests and not the encoded message.
That answer raised Q-216 to Q-219.
The design owner asked on 2026-12-14 for signed gate results, which raised Q-220 and Q-221.
D-113 answered Q-211 and Q-213, and R-043 and R-044 raised Q-222 to Q-226.
The sample in `samples/pingpong` raised Q-237 and Q-238 on 2026-12-14.
Its intent names no Helm release and no namespace, and its second sync returns the whole intent again.
D-360 to D-370 answered all questions of this stage except Q-218 on 2026-12-16.
D-366 raised Q-402.
D-371 and D-374 answered Q-218 and Q-402 on 2026-12-16.

## Stage 7 asks how a change moves across the fleet

| ID | Question | Answer as |
|----|----------|-----------|
| Q-131 | Which names can exported monitoring data carry without a leak of project data? | list |

Q-131 waits until later, by decision on 2026-12-10.
D-416 to D-419 answered Q-155, Q-157, Q-159, and Q-184 on 2026-12-16. D-418 raised Q-438 to Q-440, and D-426 to D-428 answered them.
Q-155 matters for D-092: it decides which role gets these settings in the UI.
D-130 answered Q-160 on 2026-12-15.
The drafts place the graph editor in the section "Rings" of the application settings (D-103).
They assume the first option of Q-159.
They also assume roles that the organisation defines (Q-168) and "yes" for Q-169.

## Stage 8 has no open question

D-415, D-420, and D-421 answered Q-260, Q-080, and Q-081 on 2026-12-16.
D-133 to D-140 answered twelve questions of this stage on 2026-12-15.
D-161 answered Q-083 on 2026-12-15.
D-412 answered Q-273 on 2026-12-16.
The web UI spec 0.1.0 raised Q-437 on 2026-12-16, and D-413 answered it.
The drafts in `drafts/` show one proposal for Q-081 and Q-161.
The design owner asked on 2026-12-15 for a proposal for Q-161 instead of a list.
The proposal puts roles, the second factor, single sign-on, and landscape groups on the organisation.
It also puts landscapes, grants, signing keys, Vault or KMS, and the hooks for chat and e-mail there.
It puts members, the issuer, registries, the store, Git credentials, and project values on the project.
Q-161 asks which of these entries move.

## Stage 9 asks what breaks and who attacks

| ID | Question | Answer as |
|----|----------|-----------|
| Q-398 | Which events go into an audit log for SOC 2, such as key rotations, enrolments, and overrides, and where does the log live (D-349)? | prose |

D-127 to D-132 answered eight questions of this stage on 2026-12-15.
The design owner answered Q-233 with "right now no one checks".
That answer conflicts with D-114, so Q-233 now asks whether D-114 holds.
D-422 and D-423 answered Q-233 and Q-240 on 2026-12-16: D-114 holds.
The design owner doubts for Q-240 that the proof should carry ring membership.
In the design so far, only the signer reads a proof, and no landscape receives it.
D-353 answered Q-397 on 2026-12-16.
D-359 answered Q-399 on 2026-12-16.
The design owner deferred Q-398 on 2026-12-16.

## Stage 10 asks what the pitch and the diagram look like

| ID | Question | Answer as |
|----|----------|-----------|
| Q-090 | Which views does the architecture diagram in Figma show (D-424)? | list |

A rough draft exists since 2026-12-11 in the Figma file, on the page "Architecture · redesign 2026-12".
It shows one view: the components, and the seven steps of a change (R-027).
`drafts/architecture.png` holds a copy.
D-424 picked Figma on 2026-12-16, so Q-090 asks only for the views.
D-425 answered Q-181 on 2026-12-16: the journey covers a new and a running application.
A developer journey draft exists since 2026-12-11 on the page "Developer journey · redesign 2026-12".
It follows one change to a running application, and `drafts/developer-journey.png` holds a copy.

## The access model has no open question

The design owner opened this topic on 2026-12-16.
D-040, D-047, D-104, D-341, D-392, D-393, and D-400 already decide parts of it.
D-429 and D-430 answered Q-448 on 2026-12-16 and raised Q-458.
D-431 to D-435 answered Q-441 to Q-445 on 2026-12-16, and D-434 raised Q-459.
D-436 to D-446 answered Q-447 and Q-449 to Q-458 on the same day.
D-447 answered the first half of Q-446 on the same day.
D-448 answered Q-459 on the same day and added `values.edit` for the Product manager.
D-449 answered the rest of Q-446 on the same day.
The access spec 0.1.0 raised Q-460 and Q-461 on 2026-12-17.
D-450 and D-451 answered them on the same day.

## The bridge protocol has no open question

The design owner opened this topic on 2026-12-17, as D-284 planned.
D-148 replaced the fallback of D-060, so FetchFile returns a signed link only.
The sample of 2026-12-14 in `samples/pingpong` already sketches the envelope, the intent, and the attestation.
D-450 to D-464 answered every other question of this topic on 2026-12-17.
The design owner asked back on Q-467 and Q-468, so both now state their subject.
D-465 answered Q-468 on the same day.
D-466 and D-467 answered Q-467 on the same day.

## The identity service asks what later slices need

| ID | Question | Answer as |
|----|----------|-----------|
| Q-545 | What does a person get whose address an unverified account already holds, when they first use single sign-on (D-674)? Recommendation: refuse the login, and let an administrator reset or remove that account. | prose |

The design owner opened this topic on 2026-12-17.
D-746 answered Q-546 on 2026-12-18.
D-012, D-025, D-027, D-052, D-069, D-079, D-120, D-129, D-142, and D-386 to D-410 already decide parts of it.
The stage file `stages/02-tenancy-and-identity.md` lists the owners of keys.
D-469 to D-487 answered every other question of this topic on 2026-12-17.
D-488 answered Q-491 for now on the same day.
D-489 answered Q-480 on the same day.

## Ingest has no open question

Ingest covers the scanner and the builder. It ends with the bundle and its signed release manifest.

The design owner opened this topic on 2026-12-17.
D-490 to D-498 answered Q-498, Q-501, Q-505, Q-515, Q-517, Q-518, Q-520, and Q-528 to Q-530 on the same day.
D-499 to D-504 answered Q-499, Q-500, Q-503, Q-504, Q-507, Q-511 to Q-513, Q-532, and Q-533 on the same day.
D-505 to D-518 answered Q-502, Q-506, Q-516, Q-519, Q-522, Q-523, and Q-531 on the same day.
D-519 to D-527 answered Q-508 to Q-510, Q-514, Q-521, Q-526, Q-527, Q-534, and part of Q-524 on the same day.
D-528 answered Q-535 on the same day.
D-529 to D-533 answered Q-524 and Q-525 on the same day.
D-011, D-018, D-019, D-032, D-034, D-109, D-122, D-123, D-143, D-146, D-148, D-152, and D-383 already decide parts of it.

## The public API has no open question

The design owner asked for the spec of the public API and the internal API on 2026-12-17.
The questions ran in the session as API-1 to API-18, and D-534 to D-551 answered them on the same day.

## The internal API has no open question

The design owner opened this topic on 2026-12-17 (D-549).
D-117, D-170, D-218, D-221, D-277, D-472, D-488, and the jobs spec already decide parts of it.
D-552 to D-560 answered Q-536 to Q-544 on the same day.

## The toolchain spec has no open question

D-166 answered Q-274 to Q-278 on 2026-12-15.
D-167 answered Q-279 on 2026-12-15.
D-168 replaced D-167 and answered Q-281 on 2026-12-15.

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

## The application wizard has no open question

The design owner opened this topic on 2026-12-18.
D-829 answered Q-547 on the same day, and D-833 answered Q-548.

## The core specs of applications, landscapes, and grants have no open question

The design owner opened this topic on 2026-12-18.
D-841 to D-846 answered Q-549 to Q-555 on the same day.

D-922 answered Q-556 on 2026-12-20.

## The application wizard has four open questions

The test agents of plan 11 raised them on 2026-12-20. The build uses each recommendation, and gate B asks the design owner.

| ID | Question | Answer as | Recommendation |
|----|----------|-----------|----------------|
| Q-557 | When does the wizard save the draft again after a create that failed? | pick | After a refusal of the core, at once. After a lost answer, with the next edit. |
| Q-558 | What does the error at the files of a values source say? | prose | "Enter files that end in .yaml or .yml." |
| Q-559 | Does the review name every ring in its order? | yes/no | Yes. A row "Order" below the summary lists every ring in rollout order. |
| Q-560 | What does the rollout graph step say about a target that is left over? | prose | An alert: "<names> sit in no ring. Put each one into a ring, or remove it in step 3." |
