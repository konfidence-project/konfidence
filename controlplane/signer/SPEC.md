# Signer specification

**Version:** 0.4.0 · **Status:** draft · **Decisions:** D-079 to D-081, D-114, D-177, D-198, D-347, D-349, D-352, D-353, D-359, D-383. Also D-422, D-462, D-464, D-466, D-555, D-884, D-893 to D-910, D-912. Also D-974, D-976, D-994, D-1001, D-1012, D-1013, D-1016, D-1200 to D-1208, D-1250
**Implementation plan:** none yet

The signer holds the root key of an installation and the keysets of every organisation, and signs releases with them.
Engineers and AI agents read it before they change a key, a keyset, a rotation, or a signed format.
The package `konfidence.cloud/controlplane/signer` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The signer" means `konfidence.cloud/controlplane/signer`. "The core" means `konfidence.cloud/controlplane/core`.
"The protocol spec" means `docs/specs/bridge-protocol/SPEC.md`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Root | The ML-DSA-65 keys of the installation that sign keysets, with a threshold (D-352). |
| Root file | One file that holds the seed of one root key. |
| Signer KEK | The key of the signer that wraps every keyset key. Only the signer reads it (D-894). |
| Keyset | The numbered, signed list of the intent, manifest, and log keys of one organisation (D-896). |
| Keyset key | The intent, manifest, or log key of a keyset. |
| Staged keyset | A keyset that the core stores but no bridge receives yet (section 8). |
| Published keyset | A keyset that the core hands to bridges. The newest one is current. |
| Build record | What the core knows about a finished build: IDs, digests, images, settings, and the release hash. The release row holds it (release spec §4). |
| Kept release | A release in the state `released` that keeps its bundle (blob spec §9, D-994). |
| Release manifest | The signed list of the chart and the images of a release (protocol spec §10). |
| Manifest digest | The SHA-256 of the payload of a release manifest, not of its envelope (D-906). |

## 3. The signer works through jobs, and the core stores everything

```text
core ── enqueue SignRelease, RotateKeyset, CheckKeysets ──► jobs
signer ── claim ──► jobs
signer ── SignerService: build record, links, wrapped keys ──► core
signer ── GET chart and values ──► bundle store
signer ── unwrap with the signer KEK, check, compose, sign ──► envelope
signer ── PUT envelope through an upload link ──► bundle store
signer ── finishing method ──► core: release exists, or keyset published
```

- The signer MUST NOT open a connection to the database (D-058).
- The signer MUST reach the core only through `JobService` on its queues and `SignerService` (internal API spec §5).
- The signer MUST NOT return the signer KEK, a seed, or an unwrapped key in any message, log, or error.
- The core MUST store every keyset key wrapped, and it MUST NOT hold the signer KEK.
- In single-binary mode, the signer runs in the process of the core (D-177, D-893). A compromised core then reaches the keys.
- In split mode, only the pod of the signer MUST mount the signer KEK and the root files.

## 4. The configuration file names the KEK and the root

```yaml
signer:
  kek:
    file: ""                   # empty: $XDG_CONFIG_HOME/konfidence/signer.kek
  root:
    files: []                  # empty: [$XDG_CONFIG_HOME/konfidence/signer-root.key]
    threshold: 1
    nextFiles: []              # the root that rotate-root created, until every keyset names it
  lifetimes:
    keys: 4320h                # 180 days, at most 8760h (D-349)
  rootWarning: 1440h           # 60 days (D-908)
```

| Key | Rule |
| --- | --- |
| `kek.file` | absolute path or empty. Empty follows the rules of keyring spec §5 for `XDG_CONFIG_HOME`. |
| `root.files` | absolute paths, or empty for the one default file |
| `root.threshold` | from 1 to the count of `root.files`. Default 1 (D-352). |
| `root.nextFiles` | empty, or the files of the next root. Section 7 uses them. |
| `lifetimes.keys` | lifetime of a keyset key, from `720h` to `8760h`. Default `4320h`. |
| `rootWarning` | time before the end of a root at which the signer warns. Default `1440h`. |

- The configuration file is the main way to configure the signer. No page of the UI changes these keys.
- `konfidence config validate` MUST check this section like every other one.
- `konfidence config defaults` MUST print the paths as empty, never the paths of the person who runs it.
- The configuration of `task dev` MUST run `konfidence signer keys init` once, when the files do not exist yet.

## 5. The signer KEK wraps every keyset key

- The KEK file MUST follow keyring spec §5 and §5.2: 32 bytes in base64, mode `0600`, and the same refusals.
- The KEK ID MUST be `kek_` plus 16 hex digits of SHA-256 over `konfidence.signer.kek-id.v1` and the 32 bytes.
- The signer MUST wrap the 32-byte ML-DSA-65 seed with AES-256-GCM and a random nonce of 12 bytes.
- The wrapped key MUST be the nonce, the encrypted seed, and the tag. That makes 60 bytes.

The additional data is five lines, joined with one line feed each:

| Line | Content |
| --- | --- |
| 1 | `konfidence.signer.wrap.v1` |
| 2 | `intent`, `manifest`, or `log` |
| 3 | the public ID of the organisation |
| 4 | the key ID |
| 5 | the KEK ID |

- The signer MUST use a wrapped key only for the purpose, the organisation, and the key ID of its wrapping.
- A key ID MUST be `key_` plus a UUIDv7, in the encoding of public API spec §6.
- The signer MUST NOT create a signer KEK at start. Only `konfidence signer keys init` creates one (D-895).

### 5.1 A missing or wrong file stops the signing, not the core

- Without the KEK file or a root file, the signer MUST NOT claim jobs. Its readiness MUST name the missing file.
- The jobs then wait, and they run once the files exist and the signer restarts.
- At start, the signer MUST call `CheckKeys` with its KEK ID and the root report of keyset spec §6 (D-1203).
- The root report names each root of `root.files` and `root.nextFiles`, with `sign_until` and its warning time.
- The core answers as keyset spec §6.1 states.
- On a KEK mismatch, the signer MUST NOT claim jobs. Its readiness MUST name the mismatch.
- The same holds when no current keyset names a root of the signer (D-1206).
- When only some current keysets name no root of the signer, the signer MUST still claim jobs.
  It MUST log `signer roots missing` at WARN with the count and the named organisations.
  The jobs of those organisations then fail, and their messages name the organisation.
- The signer MUST log `signer keys checked` at INFO with `kek_id` and `root_ids`.

## 6. One root signs the keysets of every organisation

```json
{
  "version": 1,
  "algorithm": "ML-DSA-65",
  "created_at": "2026-12-18T10:00:00Z",
  "sign_until": "2027-12-18T10:00:00Z",
  "seed": "<base64 of 32 bytes>"
}
```

- A root file MUST hold this JSON, with mode `0600` and the refusals of keyring spec §5.2.
- A root key ID MUST be `root_` plus 16 hex digits of SHA-256 over `konfidence.signer.root-id.v1` and the public key.
- A root MUST sign keysets until `sign_until`, 1 year after its creation (D-349).
- A keyset MUST set `roots_expire_at` to 3 years after the creation of its root (D-349).
- The signer MUST sign each keyset with `root.threshold` keys of the root that the previous keyset names.
- Keyset 1 MUST name the newest configured root: `root.nextFiles` when set, else `root.files` (D-1207).
  It carries signatures of that root only, so a new organisation is not due at once.
- A root never signs anything but keysets.
- From `rootWarning` before `sign_until`, the signer MUST log `signer root expires soon` at WARN once a day.
- The signer MUST expose the time until `sign_until` as the gauge `konfidence.signer.root.sign_remaining` (keyset spec §11).
  Its unit is `s`, and its attributes are `root_id` and `role`, `current` or `next` (D-1203).

### 6.1 Two commands create the files

| Command | Creates | Refuses |
| --- | --- | --- |
| `konfidence signer keys init [--keys N --threshold M]` | the signer KEK and N root files | any existing file |
| `konfidence signer keys rotate-root [--keys N --threshold M]` | N files of the next root | a missing current root, and any existing file |

- Both commands MUST write each file as keyring spec §5.1 states. That means a new file, a sync, a link, and a folder sync.
- Both MUST print the paths and the key IDs, and never a seed.
- `rotate-root` MUST NOT change the configuration file. The operator adds the new files to `root.nextFiles`.
- `init` creates no keyset. Jobs create the keysets of the organisations (D-895, D-903).

## 7. A rotation of the root moves every organisation to the next root

- With `root.nextFiles` set, every organisation whose current keyset names the old root MUST count as due.
- The next keyset of such an organisation MUST name the next root and its threshold.
- It MUST carry signatures of the old root and of the next root, each up to its threshold (D-347).
- `CheckKeysets` MUST log `on_old_root` of `EnqueueDueKeysets`, the count of organisations on the old root.
- Once that count is zero, the operator moves `nextFiles` into `files`, and the signer drops the old root.
- When an operator removes the old root too early, the signer MUST refuse the keysets that still need it.
- It MUST then log each organisation that waits.

## 8. A rotation stages a keyset, signs every manifest again, and then publishes

| Kind | Queue | Schedule | Timeout | Attempts | Priority | Right |
| --- | --- | --- | --- | --- | --- | --- |
| `CheckKeysets` | `keysets` | every 24 h | 5 min | 3 | Background | `installation.operate` |
| `RotateKeyset` | `keysets` | none | 30 min | 10 | Background | `key.edit` |

- `RotateKeyset` MUST carry only the ID of its organisation. Its scope is the organisation.
- `CheckKeysets` carries an empty scope. Its right `installation.operate` marks that (jobs spec §5, D-1206).
- Creating an organisation MUST enqueue `RotateKeyset` in the same transaction (D-903).
- An Administrator MAY enqueue `RotateKeyset` through `StartKeysetRotation` (keyset spec §10, D-1202).
- `CheckKeysets` runs once per period. It runs at the first start of the core in a period (D-1206).
- `CheckKeysets` MUST call `EnqueueDueKeysets` with the root report. The core enqueues `RotateKeyset` for each due organisation.
- Keyset spec §7 defines when an organisation is due. The core decides it, and `GetKeysetWork` returns it.

`RotateKeyset` runs these steps:

1. `GetKeysetWork` returns the current keyset, a staged keyset if an earlier attempt left one, and whether the organisation is due.
   Without a staged keyset and without `due`, the signer calls `PublishKeyset` with the current number, which completes the job.
2. Without a staged keyset, the signer creates an intent, a manifest, and a log key with `crypto/rand` (D-907).
3. It builds the next keyset, signs it with the roots of section 6 and 7, and calls `StageKeyset`.
   On `aborted`, another attempt staged that number first. The signer starts again at step 1 (D-1207).
4. `ListManifests` returns download links for each kept release whose envelope the staged manifest key has not signed.
   A removed bundle keeps its old envelope and gets no new one (D-994).
5. For each one, the signer verifies the old envelope with the manifest key of a keyset that it verified itself.
6. It signs the same payload bytes with the staged manifest key, uploads the envelope, and calls `StoreManifests`.
7. It repeats steps 4 to 6 until the list is empty, then calls `PublishKeyset`.

- The signer MUST verify every keyset against its own root keys before it uses a key of that keyset.
- The signer MUST NOT sign a payload whose old envelope fails its check. The job gives up and names the release.
- `StageKeyset` MUST be idempotent for one organisation and one number. A second attempt continues the staged keyset.
- Two jobs of one organisation MAY run at once. They converge on one keyset (D-1207).
- `PublishKeyset` of a published number MUST complete the job and change nothing else.
- Steps 4 to 6 come with M2f. Until then, `PublishKeyset` publishes without them (D-1200).
- `PublishKeyset` MUST refuse with `failed_precondition` while a kept release lacks an envelope of the staged key.
- On that refusal, the signer MUST return to step 4. A release that someone signed meanwhile then gets its new envelope.
- `PublishKeyset` MUST publish the keyset and switch every release to its new envelope in one transaction (D-906).
- It switches each envelope through `SwitchEnvelope` of `release`. Each replaced envelope gets a collection time (D-976).
- It is the finishing method of `RotateKeyset` (D-555).
- A keyset number MUST rise by one per publication. No number repeats, and none is skipped.
- Keyset 1 of a new organisation has no manifests, so steps 4 to 6 do nothing.

### 8.1 The core deletes a private key at the end of its lifetime

- `EnqueueDueKeysets` MUST delete each wrapped key whose `expires_at` has passed, in its transaction (D-898).
- The public key MUST stay in the older keysets.
- The core MUST NOT delete a wrapped key of the current keyset.

## 9. The signer signs a release only after it checked the bytes

| Kind | Queue | Timeout | Attempts | Priority | Right |
| --- | --- | --- | --- | --- | --- |
| `SignRelease` | `sign-release` | 5 min | 10 | the priority of its build (D-910) | `release.create` |

- `FinishBuild` MUST enqueue `SignRelease` with the ID of the release row in `signing` (release spec §6).
- `GetRelease` MUST return the build record of that row, links for the chart and the source values, and the current keyset.
- It MUST also return the wrapped manifest key of that keyset and its key ID.

The signer then runs these checks, in this order:

| Check | On failure |
| --- | --- |
| The current keyset verifies against the roots of the signer. | give up, and name the organisation |
| The SHA-256 of the downloaded chart equals the digest of the record. | give up, and name the chart |
| The SHA-256 of the downloaded source values equals the digest of the record. | give up, and name the values |
| The release hash of builder spec §9 over the record equals the hash of the record. | give up, and name the release |

- The signer MUST NOT download an image. The manifest pins each image by digest (D-527).
- A failed download MUST count as a retry, never as a failed check.
- After the checks, the signer MUST compose a `ReleaseManifest` from the record (protocol spec §10, D-905).
- It MUST encode the manifest with deterministic protobuf encoding.
- `capabilities` and `engines` MUST hold the constants of the newest bridge version (D-912).
- `created_at` MUST be the `created_at` of the release row, the build start (D-994). Every signing then gives the same payload.
- The signer MUST sign the payload in a DSSE envelope with the type `application/vnd.konfidence.manifest.v1+protobuf`.
- It MUST call `PrepareManifest` for an upload link, and upload the envelope through it (blob spec §7).
- `FinishRelease` MUST confirm the upload with HEAD before its transaction.
- `FinishRelease` MUST answer `aborted` when the keyset of the signature is no longer the current published keyset (D-1001).
- On `aborted`, the signer MUST call `GetRelease` again and sign with the keyset that it returns.
- One transaction MUST move the row to `released`, and store the manifest digest, the envelope, and the keyset (release spec §6).
- The same transaction MUST complete the job `SignRelease`.
- The release exists once `FinishRelease` committed. Only then MUST the core send "bundle done" (D-528).
- When `SignRelease` dies, a hook of the broker sets the release row to `failed` (release spec §7, D-1012).
- A retry on the jobs page sets it back to `signing`.

## 10. The intent spec of M4 defines intent signing, and the log comes after the MVP

| Kind | Queue | Settled now |
| --- | --- | --- |
| `SignIntent` | `sign-intent` | the queue. The intent spec of M4 defines the kind and its methods (D-1250). |
| `SignCheckpoint` | `sign-checkpoint` | the queue name only. It comes with the log after the MVP (D-1250 to D-1255). |

- In the MVP, the signer MUST sign an intent without a proof check (D-1250).
- The proof check before each signature comes with the log after the MVP (D-1251).
- D-114 and D-422 hold only after the MVP (D-1250).
- Version 0.4.0 MUST NOT declare these kinds in the catalog.
- Every keyset MUST still hold the intent key and the log key, so the keyset format stays stable (D-1250).

## 11. SignerService serves the signer only

```proto
package konfidence.internal.signer.v1;

service SignerService {
  rpc CheckKeys(CheckKeysRequest) returns (CheckKeysResponse);
  rpc GetRelease(GetReleaseRequest) returns (GetReleaseResponse);
  rpc PrepareManifest(PrepareManifestRequest) returns (PrepareManifestResponse);
  rpc FinishRelease(FinishReleaseRequest) returns (FinishReleaseResponse);
  rpc EnqueueDueKeysets(EnqueueDueKeysetsRequest) returns (EnqueueDueKeysetsResponse);
  rpc GetKeysetWork(GetKeysetWorkRequest) returns (GetKeysetWorkResponse);
  rpc StageKeyset(StageKeysetRequest) returns (StageKeysetResponse);
  rpc ListManifests(ListManifestsRequest) returns (ListManifestsResponse);
  rpc StoreManifests(StoreManifestsRequest) returns (StoreManifestsResponse);
  rpc PublishKeyset(PublishKeysetRequest) returns (PublishKeysetResponse);
}
```

- `release` MUST serve `SignerService` (release spec §7a, D-1016).
- It answers `PrepareManifest` through `blob`, and the keyset methods through `keyset`.
- Every method except `CheckKeys` MUST take the lease token of the job (internal API spec §6).
- A method of `RotateKeyset` or `SignRelease` MUST serve only the organisation of its job. Another one MUST get `permission_denied`.
- A method of `CheckKeysets` MUST serve every organisation, because its job has an empty scope (D-1206).
- Keyset spec §6 defines the messages of the keyset methods (D-1208).
- `ListManifests` MUST return at most 500 releases per call, with a page token.

| Component service | Finishing method | Job kind |
| --- | --- | --- |
| `SignerService` | `FinishRelease` | `SignRelease` |
| `SignerService` | `EnqueueDueKeysets` | `CheckKeysets` |
| `SignerService` | `PublishKeyset` | `RotateKeyset` |

The core stores the keysets in the capability `keyset`. Its [spec](../core/internal/keyset/SPEC.md) holds the tables (D-1013).

- A staged envelope MUST count as a reference for the collection of blob spec §10 (D-1013).
- `PublishKeyset` MUST switch each release to its staged envelope, and then drop the staged rows.
- A bridge sync MUST return only published keysets (protocol spec §6).
- The internal API spec holds the rows of finishing methods. The catalog holds the kinds of sections 8 and 9.

## 12. Conformance is tested by golden vectors and outcomes

- The signer spec owns the vector `keyset-chain` of protocol spec §15 (D-904).
- The vector MUST use `SignDeterministic` of `crypto/mldsa`, so that a rebuild gives the same bytes.
- Production signatures MUST use the hedged `Sign`.
- The signer MUST add a vector `release-manifest`: one payload with envelopes of two manifest keys.
- Tests of the signer, the core, and the bridge MUST verify both vectors.

Each test guards an outcome that a person or an operator notices (TC-39).

| Test | Outcome |
| --- | --- |
| a build finishes | the release exists, and a bridge verifies its manifest |
| the chart in the store differs from the digest of the build | the release never exists, and the message names the chart |
| the core reports a release hash that its record does not give | the release never exists, and the message names the release |
| a rotation runs while one release runs on a landscape | after the rotation, a bridge with only the new keyset still deploys that release |
| a person starts a build during a rotation | after the publication, a bridge verifies that release with the new key |
| a keyset gets published while the signer signs a release | the release carries an envelope of the new keyset |
| the signer crashes in the middle of a rotation | the next attempt continues, and the keyset numbers have no gap |
| a stored manifest envelope carries a forged signature | the rotation stops and names the release, and no new key signs the payload |
| a key passes its lifetime | its private key is gone, and older keysets still verify |
| an operator rotates the root | a bridge pinned to the old root accepts the next keysets |
| an operator drops the old root while some organisations still name it | the other organisations still get releases, and the log names the waiting ones |
| the root ends within 60 days | the signer warns once a day |
| the signer starts without its KEK file | no release gets signed, readiness names the file, and the jobs run after `init` |
| the signer starts with the KEK of another installation | it claims no job, and readiness names the mismatch |
| a person creates an organisation | its first keyset exists before its first build finishes |

The package `signertest` MUST offer a signer with test keys, for tests of the core and of the bridge.

## 13. The signer changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| raise `lifetimes.keys` up to 1 year | yes | The next rotation uses it. Current keys keep their expiry. |
| rotate the root | no | Run `rotate-root`, set `nextFiles`, wait for the count of zero, then move the files. |
| replace the signer KEK | no | Not covered: section 14. |
| add a field to `ReleaseManifest` | no | Add a payload type version. Bridges accept both for three minor versions (D-128). |
| move the signer into its own pod | yes | Mount the KEK and the root files only there, and remove them from the core. |

## 14. Version 0.4.0 does not cover these cases

- Intent signing. The intent spec of M4 adds `SignIntent` (D-1250).
- Checkpoint signing and the proof check. They come with the log after the MVP (D-1250 to D-1255).
- A root or a KEK in a KMS. They follow the order of D-736 (D-894).
- A scheduled job that rotates the root without an operator (D-908).
- The replacement of the signer KEK.
- A source of capabilities and engines per release. Version 0.4.0 uses constants (D-912).
- Keysets of an organisation after its deletion (KR-10).
