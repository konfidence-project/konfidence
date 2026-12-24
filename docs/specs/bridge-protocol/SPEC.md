# Bridge protocol specification

**Version:** 0.7.3 · **Status:** draft · **Decisions:** D-035 to D-038, D-112, D-116, D-128, D-132, D-148, D-170, D-172, D-282, D-328, D-337. Also D-347 to D-383, D-452 to D-467, D-494, D-899, D-905, D-906, D-909. Also D-959 to D-962, D-964, D-965, D-968, D-970, D-971, D-973. Also D-1002, D-1003, D-1250 to D-1255, D-1264 to D-1266
**Implementation plan:** `docs/design/build-plan.md`: phase 5

This spec fixes how the core and a bridge talk, and the signed formats that every carrier moves.
Engineers and AI agents read it before they change a call, a signed message, or the offline archive.
The bridge spec fixes what the bridge does with these messages.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The core" means `konfidence.cloud/controlplane/core` on its bridge port (D-172).
"The bridge" means the leader of `konfidence-bridge` on one landscape.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Envelope | A DSSE envelope: payload bytes, payload type, and signatures (D-453). |
| Payload type | The media type that names the kind of a signed payload. |
| Keyset | The numbered set of control-plane keys that a root signs (D-347). |
| Intent | The signed list of all slots of one landscape (D-036). |
| Slot | One copy of an application on one landscape. In an intent, it names a release manifest (D-466). |
| Release manifest | The signed list of charts and images of one release (D-383). |
| Attestation | The signed head and the leaves that report every slot (D-365, D-371). |
| Token | The signed envelope that authenticates a bridge for one hour (D-455). |
| Hold time | How long the core keeps a sync call open while nothing changes (D-465). |
| Archive | One tar file in the OCI image layout for an airgapped or offline landscape (D-382). |
| Fingerprint | The SHA-256 digest of an encoded public key, in lowercase hex. |

## 3. A bridge enrols, authenticates, and then syncs

```text
bridge                                   core (bridge port, behind the gateway)
  │ Enrol(code, public key, mode) ─────────►  failed_precondition until the landscape enrols
  │ Enrol again, same code and key ────────►
  │ ◄──────────── landscape ID, keyset chain from keyset 1
  │ Challenge(landscape ID) ───────────────►
  │ ◄─────────────────────────────── nonce, valid 60 s
  │ Authenticate(envelope over nonce) ─────►  issuer signs the token
  │ ◄──────────────────────────── token, valid 1 h
  │
  │ Sync(attestation counter, …) ──────────►  held up to the hold time
  │ ◄──── intent, slots, keysets
  │ FetchFile(digest) ─────────────────────►
  │ ◄───────────────────────── signed link of the store
  │ GET signed link ───────────────────────►  S3 store (D-148)
  │ Heartbeat(intent number, keyset number) every 60 s
  │ ReportGrants(envelope over the decisions) ► after each change of the landscape policy
```

An airgapped or offline landscape gets the same signed messages from an archive instead (section 13).

## 4. The bridge API has seven calls

```proto
package konfidence.bridge.v1alpha1;

service BridgeService {
  rpc Enrol(EnrolRequest) returns (EnrolResponse);
  rpc Challenge(ChallengeRequest) returns (ChallengeResponse);
  rpc Authenticate(AuthenticateRequest) returns (AuthenticateResponse);
  rpc Sync(SyncRequest) returns (SyncResponse);
  rpc Heartbeat(HeartbeatRequest) returns (HeartbeatResponse);
  rpc FetchFile(FetchFileRequest) returns (FetchFileResponse);
  rpc ReportGrants(ReportGrantsRequest) returns (ReportGrantsResponse);
}
```

| Call | Authenticated by | Request | Response |
| --- | --- | --- | --- |
| Enrol | one-time code, or a rotation statement | `oneof` enrolment or renewal (D-351) | landscape ID, keysets |
| Challenge | nothing | landscape ID | nonce, expiry |
| Authenticate | the signature over the nonce | envelope over `AuthProof` | token, expiry |
| Sync | token | attestation counter, attestation if it rose, statements | intent, slots, keysets |
| Heartbeat | token | last applied intent number, newest keyset number (D-459) | empty |
| FetchFile | token | file digest | signed link, expiry, size |
| ReportGrants | token | envelope over `GrantReport` (D-962) | empty |

- The protobuf of the calls MUST live in `proto/konfidence/bridge/v1alpha1` (D-452).
- The signed formats MUST live in `konfidence.signed.v1alpha1`, which the archive shares.
- The core MUST serve the calls through connect-go v2 on the bridge port (D-170, D-172).
- The bridge MUST call through the gRPC protocol.
- The access rules of the access spec MUST NOT apply here. The token decides, and it reaches one landscape.
- The initial-binding slice MUST declare all seven service methods in protobuf. Only `Enrol` handles a request; the other six MUST answer `unimplemented` until their slices (D-1265). Their messages MAY contain fields whose wire contract this spec already fixes. Messages whose fields or numbers are not fixed yet MUST remain empty placeholders until that contract is decided. A placeholder MUST NOT cause the core to accept or act on a later call.

## 5. Every signed message travels in an envelope

```proto
package konfidence.signed.v1alpha1;

message Envelope {
  bytes payload = 1;
  string payload_type = 2;
  repeated Signature signatures = 3;
}

message Signature {
  bytes sig = 1;
  string keyid = 2;   // fingerprint of the key; a hint, not signed
}
```

```text
PAE(type, body) = "DSSEv1" SP LEN(type) SP type SP LEN(body) SP body
LEN(s)          = the byte length of s, as ASCII decimal without leading zeros
sig             = ML-DSA-65 over PAE(payload_type, payload), empty context
```

- Every signature MUST use ML-DSA-65 (D-359, D-899).
- A public key MUST travel in the encoding of FIPS 204, 1952 bytes for ML-DSA-65.
- A receiver MUST verify a signature over the payload bytes it received, before it parses them (D-453).
- A receiver MUST check `payload_type` against the kind it expects, before it parses the payload.
- A receiver MUST NOT trust `keyid`. It MAY use it to pick a key.
- A signer MAY use deterministic signing. The golden vectors of section 15 need it.

| Payload type | Message | Signed by |
| --- | --- | --- |
| `application/vnd.konfidence.keyset.v1+protobuf` | `Keyset` | root keys, up to the threshold (D-352) |
| `application/vnd.konfidence.intent.v1+protobuf` | `IntentHeader` | intent key |
| `application/vnd.konfidence.manifest.v1+protobuf` | `ReleaseManifest` | manifest key (D-383) |
| `application/vnd.konfidence.attestation.v1+protobuf` | `AttestationHead` | bridge key |
| `application/vnd.konfidence.rotation.v1+protobuf` | `RotationStatement` | old and new bridge key (D-348) |
| `application/vnd.konfidence.auth-proof.v1+protobuf` | `AuthProof` | bridge key |
| `application/vnd.konfidence.token.v1+protobuf` | `BridgeToken` | issuer key (D-455) |
| `application/vnd.konfidence.grant-report.v1+protobuf` | `GrantReport` | bridge key (D-962) |

- The payload type `application/vnd.konfidence.checkpoint.v1+protobuf` stays reserved for the transparency log (D-1250).
- A message of the MVP MUST NOT use it. The log spec defines it after the MVP (D-1253).

## 6. A keyset carries every key that a bridge checks

```proto
message Keyset {
  uint64 number = 1;
  repeated PublicKey roots = 2;      // the root keys of this keyset
  uint32 threshold = 3;              // 1 by default (D-352)
  google.protobuf.Timestamp roots_expire_at = 4;
  PublicKey intent_key = 5;
  reserved 6;                        // the bundle key, dropped by D-899
  PublicKey manifest_key = 7;        // D-383
  PublicKey log_key = 8;             // D-462. No checkpoint uses it in the MVP (D-1250)
  google.protobuf.Timestamp signed_at = 9;
}

message PublicKey {
  string algorithm = 1;              // "ML-DSA-65" (D-353)
  bytes encoding = 2;
  google.protobuf.Timestamp expires_at = 3;
}
```

- Keyset N MUST carry signatures of at least `threshold` roots of keyset N−1 (D-347).
- Keyset 1 MUST carry signatures of its own roots, up to its threshold. It anchors the chain (D-968).
- A keyset that changes the roots MUST also carry signatures of its own roots, up to its threshold.
- Each key MUST name its algorithm, so a later algorithm can follow (D-353).
- A sync MUST return every keyset above the number that the bridge sent, in ascending order.
- Every keyset MUST carry its log key, although the MVP signs no checkpoint. The format then stays stable (D-1250).

## 7. Enrol and renewal share one call

```proto
message EnrolRequest {
  oneof kind {
    Enrolment enrolment = 1;
    signed.v1alpha1.Envelope renewal = 2;  // a RotationStatement (D-348)
  }
}

message Enrolment {
  string code = 1;                 // the one-time code of the pairing screen (D-325)
  signed.v1alpha1.PublicKey bridge_key = 2;
  Mode mode = 3;                   // online, airgapped, offline (D-324)
}

enum Mode {
  MODE_UNSPECIFIED = 0;
  MODE_ONLINE = 1;
  MODE_AIRGAPPED = 2;
  MODE_OFFLINE = 3;
}

message EnrolResponse {
  string landscape_id = 1;
  reserved 2;                      // the state, dropped by D-964
  repeated signed.v1alpha1.Envelope keysets = 3;   // the chain of the organisation, from keyset 1 (D-968)
}
```

- A one-time code MUST hold at least 128 random bits. The core MUST store only its hash (D-964).
- The first `Enrol` with a valid code MUST store the bridge key and bind the code to that key.
- A code MUST reach its first use within its lifetime, 24 h by default (landscape spec §3).
- The lifetime limits only the first use. A bound code keeps working for its key.
- A bridge MAY repeat `Enrol` with the same code and the same key (D-964).
- While the enrolment waits, the core MUST answer `failed_precondition` (D-457).
- Once the landscape is enrolled, the core MUST answer with the landscape ID and the keyset chain.
- The core MUST answer `permission_denied` to an unknown, expired, or replaced code.
- It MUST also answer `permission_denied` to a code that is bound to another key.
- A mode that differs from the landscape MUST end in `invalid_argument` with the reason `CONNECTION_MODE_MISMATCH` (D-965).
- That error MUST carry both modes in its details. The code MUST stay unbound.
- The response MUST carry every published keyset of the organisation, from keyset 1 upward (D-968, signer spec §8).
- While the organisation has no published keyset, the core MUST answer `failed_precondition`, as for a waiting enrolment.
- An `EnrolRequest` without an enrolment or renewal, or an enrolment without a code or bridge key, MUST get `invalid_argument`. A bridge key whose algorithm is not `ML-DSA-65`, or whose encoding is not a valid 1952-byte FIPS 204 ML-DSA-65 public key, MUST also get `invalid_argument`. The core MUST reject these requests before binding a code. Errors and logs MUST NOT include the code or key.
- An omitted mode or `MODE_UNSPECIFIED` MUST get `invalid_argument` before any binding (D-1266). The other mode numbers match the public landscape connection-mode numbers.
- The initial-binding implementation MUST keep the `renewal` arm in the wire format but answer `unimplemented` to it without reading or changing landscape state. A later renewal slice implements the rules below; it MUST NOT treat a renewal as an initial enrolment.
- A renewal MUST carry a rotation statement signed by the enrolled key and the new key.
- An airgapped bridge MAY renew its keysets through a renewal without a key change (D-347).

## 8. Two calls turn the bridge key into a token

```proto
message ChallengeRequest { string landscape_id = 1; }
message ChallengeResponse { bytes nonce = 1; google.protobuf.Timestamp expires_at = 2; }

message AuthProof {               // signed by the bridge key
  string landscape_id = 1;
  bytes nonce = 2;
  string audience = 3;            // the address of the bridge port
}

message AuthenticateRequest { signed.v1alpha1.Envelope proof = 1; }
message AuthenticateResponse { signed.v1alpha1.Envelope token = 1; google.protobuf.Timestamp expires_at = 2; }

message BridgeToken {             // signed by the issuer
  string token_id = 1;
  string landscape_id = 2;
  string organisation_id = 3;
  string key_fingerprint = 4;
  google.protobuf.Timestamp issued_at = 5;
  google.protobuf.Timestamp expires_at = 6;
}
```

- A nonce MUST hold 32 random bytes and MUST stay valid for 60 s (D-454).
- The core MUST accept each nonce once.
- The core MUST issue a nonce and accept a proof only for an enrolled landscape.
- The core MUST pass the proof and the enrolled bridge key to the issuer (D-328, D-959).
- The issuer MUST verify the proof before it signs the token (issuer spec §10.1).
- A token MUST stay valid for one hour. The bridge MUST renew it after 30 minutes (D-455).
- The bridge MUST send the token on every authenticated call, as `Authorization: Bearer <base64url of the envelope>`.
- The core MUST check the issuer signature, the expiry, and the landscape of every token.
- The core MUST refuse a token whose key fingerprint no longer matches the enrolled key.

## 9. Sync returns the whole intent when it changed

```proto
message SyncRequest {
  uint64 attestation_number = 1;
  signed.v1alpha1.Envelope attestation = 2;   // only when the number rose (D-456)
  repeated signed.v1alpha1.Leaf leaves = 3;   // with the attestation, sorted by slot ID
  repeated signed.v1alpha1.Envelope rotation_statements = 4;
  repeated signed.v1alpha1.Annotation annotations = 5;  // unsigned (D-366)
  uint64 intent_number = 6;      // the newest intent the bridge holds
  uint64 keyset_number = 7;
  reserved 8;                    // checkpoint_size, until the transparency log (D-1250)
  reserved "checkpoint_size";
}

message SyncResponse {
  signed.v1alpha1.Envelope intent = 1;        // absent: no change
  repeated bytes slots = 2;                   // serialized SlotIntent, sorted by slot ID
  repeated signed.v1alpha1.Envelope keysets = 3;
  reserved 4, 5;                              // checkpoint and consistency proof, until the transparency log (D-1250)
  reserved "checkpoint", "consistency_proof";
}
```

- The core MUST hold a sync call while nothing changes, up to the hold time, 5 minutes by default (D-465).
- The core MUST answer at once when a newer intent or a newer keyset exists.
- After the hold time, the core MUST answer without an intent. The bridge then calls again at once.
- The bridge MUST set its deadline 30 s above the hold time.
- A bridge with a new attestation MUST cancel its held call and sync at once.
- Each response with an intent MUST hold the whole intent (D-369).
- The core MUST answer an attestation at or below its stored counter with success and no effect (D-460).
- Requests and responses MUST stay below 8 MiB before compression. Above that, the core answers `resource_exhausted` (D-467).
- Both directions MUST use the gzip compression of Connect (D-456).

## 9a. ReportGrants carries the decisions of the landscape operator

```proto
package konfidence.bridge.v1alpha1;

message ReportGrantsRequest { signed.v1alpha1.Envelope report = 1; }
message ReportGrantsResponse {}
```

```proto
package konfidence.signed.v1alpha1;

message GrantReport {              // signed by the bridge key
  string landscape_id = 1;
  uint64 number = 2;               // rises by one with each report of this landscape
  bool every_project = 3;          // the entry that approves every project (D-961)
  repeated GrantDecision decisions = 4;   // one per project, sorted by project ID
  google.protobuf.Timestamp signed_at = 5;
}

message GrantDecision {
  string project_id = 1;
  Decision decision = 2;
}

enum Decision {
  DECISION_UNSPECIFIED = 0;
  DECISION_APPROVED = 1;
  DECISION_REFUSED = 2;
}
```

- The bridge MUST send the full set of decisions of its landscape policy after each change of the policy (D-962).
- The bridge MUST also send the set once after it enrolled, so the core learns the default policy (D-961).
- The bridge MUST repeat a failed report with the backoff of section 14 until the core answers success.
- The core MUST verify the signature against the enrolled bridge key before it parses the report (section 5).
- The landscape of the report MUST match the landscape of the token. Otherwise the core answers `invalid_argument`.
- A decision `DECISION_UNSPECIFIED` MUST end in `invalid_argument`, and the report changes nothing.
- The core MUST answer a report at or below its stored number with success and no effect (D-460).
- For each project of the organisation of the landscape, the core MUST record the decision (grant spec §4).
- The core MUST ignore a project of another organisation and an unknown project (D-962).
- It logs the ID of each ignored project and answers success.
- A project missing from a later report MUST keep its grant (D-962).
- A refusal of one project MUST win over `every_project` (D-970).
- A report without `every_project`, after one with it, ends the grants that only the entry gave (D-971, grant spec §4).
- The bridge MUST send and enforce its decisions in every deploy mode. It never learns that mode (D-973).

## 10. An intent names slots, and the manifest names files

```proto
message IntentHeader {
  string landscape_id = 1;
  uint64 number = 2;               // rises by the control plane (D-037)
  uint64 keyset_number = 3;
  uint32 slot_count = 4;
  bytes slots_root = 5;            // RFC 6962 root over the slots (D-461)
  google.protobuf.Timestamp signed_at = 6;   // a signed time for D-350
}

message SlotIntent {
  string slot_id = 1;
  string project_id = 2;
  string application_id = 3;
  uint64 promotion_sequence = 4;   // compare-and-set counter (D-036)
  string release_manifest_digest = 5;   // SHA-256 of the manifest payload (D-906). Empty: a removal
  uint64 release_number = 6;       // detects downgrades (D-377)
  string values_digest = 7;
  string release_name = 8;         // D-368
  string namespace = 9;
  string promotion_id = 10;        // the promotion behind the slot. After the MVP, its log entry (D-1251)
  reserved 11;                     // the fast lane, dropped by D-494
}
```

```proto
message ReleaseManifest {          // composed and signed by the signer (D-905)
  string organisation_id = 1;
  string project_id = 2;
  string application_id = 3;
  uint64 release_number = 4;
  string release_hash = 5;         // builder spec §9
  Chart chart = 6;
  repeated Image images = 7;
  string source_values_digest = 8;
  string kubernetes_version = 9;   // D-524
  repeated string capabilities = 10;   // D-035
  repeated string engines = 11;        // D-061
  google.protobuf.Timestamp created_at = 12;   // the creation of the release, never the signing
}

message Chart { string name = 1; string version = 2; Blob archive = 3; }
message Image {
  string reference = 1;            // as the chart names it
  string digest = 2;               // of its index or manifest (D-497)
  bool from_source = 3;            // pulled from its source registry, not copied (D-154)
  repeated Blob blobs = 4;         // index, manifests, configs, and layers. Empty with from_source
}
message Blob { string digest = 1; int64 size = 2; string media_type = 3; }
```

- A slot MUST name its release manifest and values by digest only (D-466).
- The manifest digest MUST be the SHA-256 of the payload bytes of the envelope, not of the envelope (D-906).
- Every slot MUST name a signed release manifest. No slot skips a signature (D-494).
- The bridge MUST fetch each release manifest once through FetchFile and cache it by digest.
- FetchFile MUST return the newest envelope of a manifest. A rotation signs it again with a new key (D-906).
- The bridge MUST verify the manifest signature before it uses any file that the manifest lists.
- After the signature, the bridge MUST check the SHA-256 of the payload against the digest of the slot.
- The release manifest MUST list every chart and image of the release by digest.
- The release manifest MUST also list the capabilities and engines that its release requires (D-035, D-061).
- Two signings of one release MUST carry the same payload bytes, so its digest never changes.
- A digest MUST read `sha256:` followed by 64 lowercase hex digits.

## 11. Two trees use RFC 6962 with SHA-256

```text
leaf hash  = SHA-256(0x00 ‖ leaf bytes)
node hash  = SHA-256(0x01 ‖ left ‖ right)
intent     leaf bytes = one serialized SlotIntent, as the core sent it
attestation leaf bytes = field hash 1 ‖ … ‖ field hash 5
field hash = SHA-256(salt ‖ field bytes), with a salt of 16 random bytes per field
```

| Field | Field bytes |
| --- | --- |
| 1 | the slot ID, UTF-8 |
| 2 | the release manifest digest, UTF-8 |
| 3 | the digest of the delivered values, UTF-8 (D-365) |
| 4 | a serialized `SlotStatus` message |
| 5 | a serialized `LandscapeGates` message: name, outcome, and payload digest per gate |

- Both trees MUST follow RFC 6962, section 2.1, with leaves sorted by slot ID (D-371, D-461).
- The bridge MUST hash the slot bytes it received and MUST NOT re-encode them.
- A disclosed field MUST carry its salt and its bytes. A redacted field MUST carry only its field hash (D-371).
- The attestation head MUST carry the landscape ID, both counters, the root, and the leaf count.
- The head MUST also carry the policy digest, the capabilities of the bridge, and a signed time (D-035, D-375).

## 12. Heartbeat and FetchFile stay small

- The bridge MUST send a heartbeat every 60 s by default, apart from sync (D-372).
- The core MUST mark a landscape unreachable after 3 missed heartbeats (D-380).
- FetchFile MUST return a fresh signed link of the store, valid 15 minutes by default (D-370).
- The core MUST answer `not_found` for a digest that no slot of this landscape needs.
- The bridge MUST resume an interrupted download with an HTTP range request at its offset (D-038).
- The bridge MUST verify the digest of every downloaded file.

## 13. The archive and the attestation file carry the same messages

```text
archive.tar
  oci-layout
  index.json              one manifest per image, plus the archive manifest
  blobs/sha256/…          every file by digest

archive manifest          artifactType application/vnd.konfidence.archive.v1
  layers                  keyset envelopes, intent envelope, slots, release manifests, values, charts
```

- An archive MUST follow the OCI image layout (D-382).
- The archive manifest MUST list each blob with the payload type of section 5 as its media type.
- Each image MUST keep its own OCI manifest in `index.json`, so OCI tools copy the archive unchanged.
- The bridge MUST verify an archive in this order: keyset chain, intent, release manifests, files.
- Every archive MUST carry the keyset chain from keyset 1, so any archive can serve as the first import (D-1002).
- A bridge without a pin MUST pin the chain of its first archive. An online bridge does so at enrolment (D-968, D-1002).
- An exported attestation MUST hold the head envelope, the leaves, the rotation statements, and the annotations (D-463).
- `kden` MUST write it as Protobuf binary and as JSON (D-367). Both forms MUST carry the same bytes in the envelopes.
- The core MUST verify an imported attestation exactly as one that arrives through sync.

## 14. Each error code tells the bridge what to do

| Code | Meaning | The bridge |
| --- | --- | --- |
| `unauthenticated` | token missing, expired, or invalid | authenticates again, then repeats the call |
| `failed_precondition` on Enrol | enrolment waits for its confirmation, its approval, or a keyset | repeats the call from 5 s up to 5 min |
| `invalid_argument` with `CONNECTION_MODE_MISMATCH` on Enrol | the modes of landscape and bridge differ (D-965) | logs both modes and exits with a non-zero code |
| `permission_denied` on Enrol | the code is unknown, expired, replaced, or bound to another key | logs it and exits with a non-zero code |
| `failed_precondition` with a version | versions lie more than three minor versions apart (D-459) | logs both versions and retries every 5 min |
| `permission_denied` on any other call | the landscape was removed (D-458) | stops syncing, keeps reconciling, retries every 5 min |
| `resource_exhausted` | a message above 8 MiB, or load | backs off from 1 s up to 30 s |
| `unavailable` | a drain or a lost connection | backs off from 1 s up to 30 s, with jitter |
| any other code | unexpected | logs it and backs off from 1 s up to 30 s |

- Every call of the bridge MUST carry the header `Konfidence-Bridge-Version` with its semantic version (D-459).
- The core MUST check that version on every call. Beyond three minor versions apart, it answers `failed_precondition`.
- That error MUST carry the version of the core in its details.

## 14a. Both ends accept trust on first contact

| End | First contact | What it trusts |
| --- | --- | --- |
| Online bridge | `Enrol` over TLS with the one-time code | the keyset chain of the answer (D-968) |
| Airgapped or offline bridge | the first import file | the keyset chain of the archive (D-1002) |
| Core | the confirmation of the fingerprint, or the uploaded key or CA | the bridge key (D-325, D-326) |

- Whoever controls the first channel of a bridge can plant a keyset chain. Konfidence accepts this risk (D-1003).
- The landscape operator controls that channel. No fingerprint or root key of the control plane enters the bridge (D-972, D-1002).
- After the pin, every keyset MUST chain to the pinned roots (section 6). A later channel cannot swap the chain.

## 15. Conformance is tested by golden vectors and outcomes

The folder `proto/konfidence/signed/v1alpha1/testdata/` holds the golden vectors (D-464):

| Vector | Holds |
| --- | --- |
| `keyset-chain` | keysets 1 to 3, with a root change at keyset 3 |
| `intent` | an intent of three slots, one of them a removal, with its slots root |
| `attestation` | an attestation of three leaves, one field redacted, with its root |
| `release-manifest` | one manifest payload with envelopes of two manifest keys, and its digest (D-906) |

Each vector holds the test keys as seeds, the envelopes, and the expected roots and digests.
Tests of the core and of the bridge MUST both verify every vector.
A change of a vector MUST go with a new payload type version.

These tests guard outcomes that an operator or a person in the control plane notices:

| Test | Outcome |
| --- | --- |
| The core publishes a new intent while a sync call waits | the bridge receives it within one second |
| The bridge finishes an apply step during a held call | the control plane shows the new status within one second |
| A token expires during a sync | the bridge authenticates again and loses no intent |
| A nonce arrives a second time | the core refuses it |
| A landscape gets removed | the bridge stops syncing, and its applications keep running |
| A bridge four minor versions behind calls | the core refuses it, and both versions show in the log |
| An intent of 10 000 slots | it stays below 8 MiB and arrives in one sync |
| An archive copied with a standard OCI tool | the bridge still imports it |
| The first archive of an offline bridge | the bridge pins its keyset chain and applies the intent |
| A sync or an archive whose keyset does not chain to the pin | the bridge refuses it and keeps what it applied |
| An exported attestation imported in the control plane | the control plane shows the same state as after a sync |
| A bridge repeats Enrol until its landscape enrols | it then receives the landscape ID and a keyset chain that it verifies |
| A bridge with another mode enrols | the core refuses it with both modes, and the code still enrols a bridge with the right mode |
| A second bridge enrols with a bound code | the core refuses it, and the first bridge still enrols |
| A bridge sends an incomplete enrolment or a malformed public key | the core refuses it without binding the code, which still works with a valid key |
| A bridge requests renewal before the renewal slice ships | the core answers `unimplemented` and leaves the landscape unchanged |
| A bridge reports a decision on a grant | the control plane shows the decision in the grants of the project |
| A report names a project of another organisation | that organisation gets no grant, and the other decisions count |
| A report drops the every-project entry | projects that only the entry approved need an approval again |

- Until `bridge/bridgefake` exists, initial `Enrol` key-binding tests MAY use a test-only direct gRPC caller against the real bridge port (D-1264). Tests of the complete enrolment flow MUST drive the calls through the bridge fake of `bridge/bridgefake` (D-960).
- Tests of the bridge keep the real bridge with the fake adapter (bridge spec §17).

## 16. The protocol changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a field to a request or a response | yes | Add it as optional. Old peers ignore it. |
| Add a field to a signed message | no | Add a payload type version. Verifiers accept both for three minor versions (D-128). |
| Add a call | yes | Bridges older than the call never use it. |
| Remove a call or a field | no | Stop using it, wait three minor versions, then remove it. |
| Change the hold time | yes | Raise the idle timeout of every proxy on the path first. |
| Add a signature algorithm | no | Add it to `PublicKey.algorithm`, ship verifiers, then sign with it. |

## 17. Version 0.7.3 does not cover these cases

- The transparency log, its checkpoints, and its consistency and inclusion proofs. They come after the MVP (D-1250).
- D-1251 to D-1255 hold the design of the log. D-116 and D-132 hold after the MVP.
- The `Checkpoint` message. The log spec adds it with a keyset number (D-1253).
- A list of revoked tokens. A token ends with its hour.
- Compression other than gzip.
- The RPC of the public API that imports an attestation file. The public API spec fixes it.
- How the core computes the hold time per replica during a drain (D-211).
- How an airgapped or offline landscape carries its grant report.
