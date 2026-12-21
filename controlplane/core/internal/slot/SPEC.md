# Slot specification

**Version:** 0.1.0 · **Status:** draft · **Decisions:** D-036, D-466, D-518, D-911, D-950, D-954, D-981, D-995
**Implementation plan:** none yet. Slice M2a builds it (D-952).

A slot names the release that one application should run on one landscape.
Engineers and AI agents read this spec before they read slots or add a column to them.
The package `konfidence.cloud/controlplane/core/internal/slot` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/slot`.
"A caller" means another package of the core. The lifecycle job of `blob` is the first caller.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Slot | The release that one application should run on one landscape (D-036). |
| Named release | A release that at least one slot names. The store keeps its bundle (D-518). |

## 3. Slots protect releases from the lifecycle job

```text
promotion (M4) ── FOR SHARE on the release row ──► writes the slot
lifecycle job ── FOR UPDATE on the release row ──► reads the export of slot ──► named: keep the bundle
```

- Nothing writes a slot before M4. The export answers an empty set until then (D-950).

## 4. One table holds the slots

`slot.slot` carries the common columns of db spec §7, `version` included.

| Column | Type | Constraint |
| --- | --- | --- |
| `organisation_id` | `uuid` | `NOT NULL`, references `organisation.organisation (id)` |
| `application_id` | `uuid` | `NOT NULL`, references `application.application (id)` `ON DELETE RESTRICT` |
| `landscape_id` | `uuid` | `NOT NULL`, references `landscape.landscape (id)` `ON DELETE RESTRICT` |
| `release_id` | `uuid` | `NOT NULL`, references `release.release (id)` `ON DELETE RESTRICT` |

- `(application_id, landscape_id)` MUST be unique (D-981).
- A slot MUST always name a release in version 0.1.0 (D-995).
- The release of a slot MUST belong to the application of the slot. M4 checks it in the promotion.
- An index on `release_id` MUST serve the lifecycle job.
- The values digest and the promotion sequence MUST NOT appear before M3 and M4 add them (D-981).

## 5. The export names the releases that slots name

`exports.sql` MUST grant these columns:

| Table | Columns | Reader |
| --- | --- | --- |
| `slot.slot` | `organisation_id`, `application_id`, `landscape_id`, `release_id` | `blob` |

- The lifecycle job MUST check the export after it locked the release row with `FOR UPDATE` (blob spec §9).
- A release that the export names MUST keep its bundle (D-518).

## 6. Conformance is tested with the writes of M4

- The ownership test of db spec §8 guards the export.
- The test "a release runs on a landscape and falls out of `keep`" moves to M4, which writes slots (D-954).

## 7. A slot changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| add the values digest or the promotion sequence | yes | Add the column with its writer in M3 or M4. |
| allow a slot without a release | no | Teach the lifecycle job and the bridge sync first. |

## 8. Version 0.1.0 does not cover these cases

- Every write of a slot, and the promotion sequence (D-950).
- The values digest of a slot (D-981).
- A slot without a release, which means removal (glossary).
- The public API of slots, and the access rule that counts both chains (access spec §7).
- Deleting a landscape or an application that a slot names.
