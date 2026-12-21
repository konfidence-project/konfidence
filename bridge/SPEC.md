# Bridge specification

**Version:** 0.8.0 · **Status:** draft · **Decisions:** D-001, D-020–D-040, D-061, D-068, D-073, D-112–D-116. Also D-128–D-132, D-144, D-154–D-156, D-196–D-200, D-211. Also D-324–D-337, D-339–D-341, D-343–D-383, D-385, D-445, D-454 to D-466, D-899. Also D-960 to D-962, D-964, D-965, D-968, D-970, D-972, D-973. Also D-1002, D-1003
**Implementation plan:** `docs/design/build-plan.md`, phase 6

The bridge runs on a landscape. It verifies the signed intent of the control plane, hands each slot to an engine adapter, and signs attestations back.
Engineers and AI agents read this spec before they change the bridge, an adapter, or a bridge resource.
The module `konfidence.cloud/bridge` implements the bridge, and `konfidence.cloud/adapters/<engine>` implements each adapter.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/bridge` and `cmd/konfidence-bridge`.
"An adapter" means `konfidence.cloud/adapters/<engine>` and `cmd/konfidence-adapter-<engine>`.
"The core" means the core of the control plane, behind the gateway of its bridge port (D-282).

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Bridge | The process `konfidence-bridge` on one landscape. Several replicas run (D-020). |
| Leader | The replica that holds the Lease. Only it syncs, applies, attests, and runs adapters (D-330, D-346). |
| Adapter | A child process of the leader that turns slots into resources of one engine (D-340, D-345). |
| Engine | Flux or Argo CD, installed by the landscape operator (D-072). |
| Connection mode | Online, airgapped, or offline (D-324). |
| Intent | The signed list of all slots of one landscape (D-036). |
| Slot | The desired state of one application instance. Also the custom resource `Slot` (D-379). |
| Release number | A number per application that only rises. A lower number marks a downgrade (D-377). |
| Root key | A control-plane key that signs keysets. The bridge pins it first (D-347). |
| Keyset | A numbered, signed list of the intent, manifest, and log keys, each with an expiry (D-347, D-383, D-462, D-899). |
| Bridge key | The ML-DSA-65 key that signs attestations and rotation statements (D-359). |
| Rotation statement | A record of a new bridge key, signed by the old key and by the new key (D-348). |
| Attestation | The signed report of a bridge about every slot (D-037, D-365). |
| Head | The custom resource `Attestation`: counters, Merkle root, and signature (D-373). |
| Leaf | The salted record of one slot in the Merkle tree of an attestation (D-371). |
| Landscape policy | The custom resource `LandscapePolicy`, written by the landscape operator (D-375). |
| Landscape gate | A named result about one slot, reported in the attestation (D-051, D-378). |
| Offline archive | One tar file in the OCI image layout (D-382). |
| Checkpoint | The signed head of the Merkle log of the organisation of the landscape (D-116, D-132, D-909). |

## 3. The intent flows down, and attestations flow up

```text
                    core (bridge port, behind the gateway)
        Enrol/Renew ▲   Sync ▲│ intent, keyset, checkpoint   Heartbeat ▲   FetchFile ▲│ signed link
                    │        │▼                                         │             │▼
┌─ landscape ───────┴────────┴────────────────────────────────────────┴─────────────┴──────────┐
│  konfidence-bridge (leader)                                                                   │
│    verify intent ──► apply LandscapePolicy ──► write Slot ──────────────┐                     │
│    read Slot status ──► build Merkle tree ──► write Attestation + SlotAttestation              │
│    push images ──► landscape registry                    child process  ▼                     │
│                                                     konfidence-adapter-<engine>                │
│  kden ── port-forward ──► local API (import, export)     │ writes engine resources            │
│  landscape operator ──► LandscapePolicy, Slot fields     ▼                                    │
│                                                     Flux or Argo CD ──► workloads             │
└───────────────────────────────────────────────────────────────────────────────────────────────┘
```

An offline or airgapped landscape replaces the four calls with archives and exports through `kden` (D-197).

## 4. The bridge runs as one component of the runtime

```go
package bridge // konfidence.cloud/bridge

// Component registers the bridge with internal/runtime under the name "bridge".
func Component() runtime.Component
```

```yaml
operations: { address: ":9090" }
telemetry:
  otlp: { endpoint: "${OTEL_COLLECTOR:-}" }

bridge:
  landscape: "${KONFIDENCE_LANDSCAPE}"
  mode: online                 # online, airgapped, or offline
  namespace: konfidence-system # Secret, Lease, and custom resources
  controlPlane:
    address: bridge.konfidence.example.com:443
  enrolment:
    code: "${KONFIDENCE_ENROLMENT_CODE:-}"
  heartbeat: 60s               # D-358
  adapters: [flux]
  registry:
    address: registry.landscape.svc:5000
    keep: 3                    # D-360
  attestations:
    keep: 10                   # D-355
  localAPI:
    address: 127.0.0.1:8446    # D-200

flux:
  operations: { address: 127.0.0.1:9091 }
```

- The bridge MUST reuse the configuration format, the telemetry, and the drain of `internal/runtime` (D-331).
- `cmd/konfidence-bridge` MUST register the component `bridge` and no other.
- Each adapter MUST read its own top-level section, named after its engine.
- A key that the mode does not use MUST stay empty. `Validate` MUST reject a filled one.
- The configuration MUST hold no fingerprint and no root key of the control plane (D-972, D-1002).
- The keyset chain alone names the roots and their threshold (section 7).
- The local API MUST listen on a loopback address only (D-200).
- The local API MUST serve import and export only (D-356).

## 5. Each connection mode fixes its paths

| Path | Online | Airgapped | Offline |
| --- | --- | --- | --- |
| Enrolment | Enrol call with a one-time code. The operator confirms the fingerprint (D-325). | The operator uploads the bridge key or a CA (D-326). | `konfidence-bridge enrol`, then upload (D-357). |
| First root key | Pinned at enrolment from keyset 1 (D-001, D-968, D-972). | Pinned from the first import file (D-1002) | Pinned from the first import file (D-1002) |
| Intent and files | Sync and FetchFile | Offline archive | Offline archive |
| Keyset | Sync | Offline archive, or the renewal call (D-351) | Offline archive |
| Attestation | Sync | `kden` export | `kden` export |
| Heartbeat | Every 60 s (D-372) | none | none |
| Bridge key rotation | Every 30 days (D-358) | After 6 months, lifetime 1 year (D-349) | After 6 months, lifetime 1 year (D-349) |

- On `CONNECTION_MODE_MISMATCH` from `Enrol`, the bridge MUST log both modes and exit with a non-zero code (D-343, D-965).
- An airgapped bridge MAY call Enrol and Renew. It MUST NOT call Sync, Heartbeat, or FetchFile (D-324).
- An offline bridge MUST NOT dial any address.

## 6. A bridge enrols once and renews through the same call

- `konfidence-bridge run` MUST enrol on its first start when the Secret holds no bridge key (D-196).
- `konfidence-bridge enrol` MUST write the Secret and print the public key and its fingerprint (D-357).
- A fingerprint MUST be the SHA-256 digest of the encoded public key, in lowercase hex.
- The bridge MUST generate the bridge key itself. The private key MUST NOT leave the Secret.
- The enrolment request MUST hold a `oneof` of enrolment and renewal (D-351).
- An enrolment MUST carry the one-time code, the public key, and the mode.
- A renewal MUST carry a rotation statement (section 8).
- The core answers `failed_precondition` while the enrolment waits (D-327, D-344, D-964).
- The bridge MUST then repeat `Enrol` with the same code and key, with backoff from 5 s up to 5 min.
- On `permission_denied` from `Enrol`, the bridge MUST log it and exit with a non-zero code. The operator sets a new code.
- On success, the bridge MUST verify and pin the keyset chain of the response, as section 7 states (D-968).
- The bridge MUST get its token through `Challenge` and `Authenticate` (D-328, D-454).
- The bridge MUST send the token on every call. The token is its only credential (D-337).
- The bridge MUST renew the token before half its lifetime has passed.

## 7. The bridge trusts control-plane keys only through the keyset chain

- At enrolment, the bridge MUST verify the keyset chain of the response from keyset 1 upward (D-968).
- Keyset 1 MUST carry signatures of its own roots. The bridge pins those roots, and no fingerprint (D-001, D-972).
- An airgapped or offline bridge MUST verify and pin the chain of its first import file the same way (D-1002).
- After the walk, the bridge MUST store the roots of the newest keyset, its number, and the newest signed time.
- A chain that fails at enrolment MUST stop the enrolment. The bridge stores no landscape ID, logs the check, and exits.
- The bridge MUST accept a keyset only with signatures of at least `threshold` keys of its current root (D-347, D-352).
- A keyset that changes the root MUST carry signatures of the old root and of the new root.
- The bridge MUST walk the chain one keyset number at a time, from its stored number upward.
- The bridge MUST check the expiry of the newest root only (TUF, section 5.3).
- The bridge MUST store the highest keyset number in its Secret and MUST refuse a lower one.
- The bridge MUST use the later of its clock and the newest signed time it has seen (D-350).
- The bridge MUST store that newest signed time in its Secret.
- Without a valid intent key, the bridge MUST refuse every new intent (D-350).
- Without a valid intent key, the bridge MUST keep reconciling the slots it has applied.
- Every signature of the bridge and of the control plane MUST use ML-DSA-65 (D-359).

## 8. The bridge key rotates through signed statements

```text
statement = { landscape, old fingerprint, new public key, attestation counter at the switch, signed time }
signatures = [ old bridge key, new bridge key ]
```

- The bridge MUST write a rotation statement before it signs anything with a new key (D-348).
- The bridge MUST send each statement with the next attestation, or put it into the next export.
- The bridge MUST continue the attestation counter across a rotation (D-037).
- The bridge MUST delete the old private key once the statement is in the Secret (D-349).
- An online bridge MUST rotate every 30 days (D-358).
- An airgapped or offline bridge MUST rotate 6 months after the key was created, on its own schedule.
- A rotation MUST NOT wait for a delivery, so a long gap yields a chain of statements.
- The bridge MUST NOT ask the landscape operator to confirm a rotation.

## 9. One leader works, and the other replicas stand by

- The replicas MUST elect the leader through a Lease with the leader election of controller-runtime (D-330).
- Only the leader MUST sync, send heartbeats, apply, write attestations, and serve the local API.
- Only the leader MUST write the Secret (D-329).
- The Secret MUST hold the bridge key, the pins, the keyset number, and the newest signed time.
- The Secret MUST also hold the checkpoint and both counters.
- The leader MUST start its adapters on taking the Lease and stop them on losing it (D-346).
- A standby replica MUST answer the local API with `failed_precondition`. `kden` forwards to the holder of the Lease.
- On SIGTERM the leader MUST finish its current apply step, write the attestation it owes, and release the Lease (D-332).
- The bridge MUST exit within 30 s of SIGTERM (D-211).

## 10. An online bridge talks to the core through seven calls

| Call | Request | Response |
| --- | --- | --- |
| Enrol | Enrolment or renewal (`oneof`) | Landscape ID and the keyset chain, or `failed_precondition` while it waits |
| Challenge | Landscape ID | Nonce, valid 60 s |
| Authenticate | Envelope over the nonce | Token, valid 1 h |
| Sync | Attestation counter, the attestation if it rose, rotation statements | Intent, keysets above the stored number, checkpoint, consistency proof |
| Heartbeat | Last applied intent number, newest keyset number (D-380, D-459) | Empty |
| FetchFile | File digest | Fresh signed link of the store (D-370) |
| ReportGrants | The signed set of operator decisions (D-962) | Empty |

- The core holds a sync call until the intent changes, 5 minutes by default (D-465). The bridge MUST set its deadline 30 s above the hold time.
- A bridge with a new attestation MUST cancel its held call and sync at once.
- The bridge MUST send a heartbeat every `heartbeat`, apart from sync (D-372).
- The core marks a landscape unreachable after 3 missed heartbeats (D-380).
- On `unavailable`, the bridge MUST reconnect with jittered backoff from 1 s up to 30 s. A drain of the core ends held calls this way (D-211).
- Each attestation MUST list the capabilities of the bridge (D-035).
- The bridge MUST work with a core up to three minor versions apart (D-128).
- Every call MUST carry the header `Konfidence-Bridge-Version` (D-459).
- The protocol spec in `docs/specs/bridge-protocol/SPEC.md` fixes the messages and the error codes.

## 11. The bridge applies an intent only after it verifies it

The bridge runs these checks in order. A failed check refuses the whole intent, except checks 6 to 9, which hold one slot.

| Step | Check | On failure |
| --- | --- | --- |
| 1 | An intent key of the current keyset signed the intent (section 7). | Refuse the intent. |
| 2 | The intent names this landscape. | Refuse the intent. |
| 3 | The intent number lies above the last applied number (D-037). | Refuse the intent. |
| 4 | The checkpoint extends the stored checkpoint, by its consistency proof (D-132). | Refuse the intent and report the rewrite. |
| 5 | The manifest key of the keyset signed the release manifest of each changed slot (D-383, D-466). | Refuse the intent. |
| 6 | The bridge offers every capability that the slot requires (D-035). | Hold the slot, gate `capabilities` failed. |
| 7 | The slot tolerates the engine of this landscape (D-061). | Hold the slot, gate `engine` failed. |
| 8 | The landscape policy approves the project of the slot (section 12, D-040, D-961). | Hold the slot until an approval. |
| 9 | A downgrade or a removal carries an approval (D-115, D-131, D-377). | Hold the slot until an approval. |

- A slot that is missing from an intent MUST NOT delete anything (D-036).
- A slot that points at nothing MUST count as a removal.
- The bridge MUST write each slot of a verified intent into a `Slot` resource (D-379).
- The bridge MUST fetch files only for slots in the intent, so no bundle arrives before its ring opens (D-155).

## 12. The landscape policy changes the intent on the landscape

```yaml
apiVersion: konfidence.cloud/v1alpha1
kind: LandscapePolicy
metadata: { name: landscape, namespace: konfidence-system }
spec:
  grants:
    - everyProject: true          # approves every project, now and later (D-961)
      decision: approved
    - project: prj_7f3k2          # an opaque ID, never a name (D-067)
      decision: refused           # approved or refused (D-961)
      clusterScoped: false
  autoApprove: { downgrades: false }  # D-131. The every-project entry approves grants (D-068, D-961)
  values:                          # plain Helm values, highest rank (D-077)
    - selector: { application: app_9q2w }
      set: { replicaCount: 2 }
  remap:                           # D-368
    - selector: { application: app_9q2w }
      namespace: payments
  drift: correct                   # correct or report (D-073)
  redact: [nodeNames, runtimeState, values]  # D-366
```

- The bridge MUST read exactly one `LandscapePolicy`, named `landscape`, in its namespace (D-375).
- Each entry of `spec.grants` MUST name one project or `everyProject: true`, and a decision (D-961).
- A decision MUST read `approved` or `refused`. An every-project entry MUST read `approved`.
- The schema of `LandscapePolicy` MUST reject a second entry for one project and a second every-project entry.
- The bridge chart MUST create the policy `landscape` with the every-project entry (D-961).
- A refusal of one project MUST win over the every-project entry (D-970).
- The bridge MUST enforce `spec.grants` in every deploy mode of the control plane. It never learns that mode (D-973).
- The bridge MUST send the full set of entries through `ReportGrants` after each change of `spec.grants` (D-962).
- The bridge MUST also send the set once after it enrolled.
- The bridge MUST apply the policy after step 5 of section 11 and before it writes a `Slot`.
- Policy values MUST win over the values of the intent (D-077).
- A remap MAY change the Helm release and the namespace of a slot (D-368).
- The drift setting of the policy MUST win over the setting of the project (D-073).
- The attestation MUST carry the digest of the policy (D-375).
- The values digest of a leaf MUST cover the delivered values, before the policy (D-365).
- The bridge MUST create, for each granted project, a service account with a restricted role.
- That role MUST exclude the kinds of `konfidence.cloud` and the verbs `bind`, `escalate`, and `impersonate`.
- A grant with `clusterScoped: false` MUST NOT allow cluster-wide resources.

## 13. The landscape operator decides through fields of a Slot

```yaml
apiVersion: konfidence.cloud/v1alpha1
kind: Slot
metadata: { name: slt-4c1e, namespace: konfidence-system }
spec:
  desired: { ... }               # written by the bridge only
  approval: { releaseNumber: 41 } # approves this downgrade or removal only
  hold: { until: "2026-12-20T06:00:00Z" }  # delay
  refusal: { releaseNumber: 42, reason: "change freeze" }
  overrides:
    - { gate: health, by: "j.doe", at: "2026-12-16T10:00:00Z" }
status:
  engine: { ... }                # written by the adapter only
  gates:
    - { name: health, outcome: failed, effect: fail, payloadDigest: "sha256:…" }
```

- Server-side apply MUST keep the fields of the bridge, the adapter, and the operator apart (D-378).
- The bridge MUST own `spec.desired`. The operator owns `approval`, `hold`, `refusal`, and `overrides`.
- An approval MUST apply only to the release number it names.
- A hold MUST delay the slot until its time, then the slot proceeds.
- A refusal MUST stop the named release on this landscape.
- An override MUST mark the named failed gate as passed (D-381).
- The bridge MUST report each approval, hold, refusal, and override as a landscape gate (D-023).
- The bridge MUST copy `by` and `at` of an override into the attestation as the operator wrote them (D-385).
- A local tool MAY set a landscape gate in `status.gates`, if the RBAC of the landscape lets it.
- The adapter MUST set the gate `health` from the state of the engine (D-051).

The bridge chart ships two ClusterRoles for people on the landscape (D-445):

| ClusterRole | `Slot` | `LandscapePolicy` | `Attestation`, `SlotAttestation` |
| --- | --- | --- | --- |
| `konfidence-operator` | get, list, watch, patch | get, list, watch, create, update, patch, delete | get, list, watch |
| `konfidence-viewer` | get, list, watch | get, list, watch | get, list, watch |

- The chart MUST NOT bind either ClusterRole. The operator binds them.
- RBAC cannot limit fields. The bridge and the adapter MUST apply their fields with force, so an operator write there does not last.

## 14. The adapter turns a Slot into engine resources

- The leader MUST start each adapter in `bridge.adapters` as `konfidence-adapter-<engine> run --config <file>` (D-340).
- The leader MUST restart a failed adapter with backoff from 1 s up to 60 s.
- An adapter MUST serve only health and metrics over HTTP (D-333).
- An adapter MUST read `Slot` resources and decide which resources of its engine it writes (D-345).
- An adapter MUST deploy each slot through the service account of its project (section 12).
- An adapter MUST pass the values to the engine as plain Helm values, without a layer of its own (D-144).
- An adapter MUST delete the engine resources of a slot that points at nothing, once approved.
- An adapter MUST write the engine state into `status.engine` of the `Slot`.
- The bridge alone MUST verify the bundle, on every engine (D-156, D-899).
- An adapter MUST NOT turn on signature verification in its engine. It points the engine at each chart by digest.
- An adapter MUST NOT rewrite image references in version 0.1.0 (D-376).
- The fake adapter MUST take its outcomes and faults from its section, and succeed without one (D-336).
- A flag of the fake adapter MUST set the number of landscapes, 1 by default.
- The Protobuf messages of the adapter contract MUST define the schema of `Slot` (D-345).

## 15. Files and images reach the landscape by digest

- The intent MUST name each file by digest only (D-370).
- An online bridge MUST resolve each digest through FetchFile just before it downloads.
- A slot MUST name only its release manifest and values. The bridge MUST cache each manifest by digest (D-466).
- A bridge whose link expires mid-download MUST ask again and resume at its offset (D-038).
- The bridge MUST verify the digest of every file before it uses the file.
- The bridge MUST push each image of the store into the landscape registry (D-354).
- The landscape registry MUST keep the newest `registry.keep` releases of each application (D-360).
- The bridge MUST hold no credential for a source registry (D-363).
- An application with images from their source brings its pull credential on its service account.
- `kden import` MUST hand an offline archive to the local API of the leader (D-382).
- The bridge MUST verify the keyset chain of an archive first, then its intent, then its files.
- A bridge without a pin MUST pin the chain of its first archive from keyset 1 (section 7, D-1002).
- The bridge MUST push images from the archive without a network path.

## 16. The attestation reports every slot in a Merkle tree

```text
field hash = SHA-256(salt ‖ encoded field)          salt: 16 random bytes per field
leaf       = slot ID, bundle digest, values digest, status, landscape gates, each as a field hash
tree       = RFC 6962, section 2.1, SHA-256, leaves sorted by slot ID
head       = landscape ID, intent number, attestation number, Merkle root, policy digest, capabilities
signature  = ML-DSA-65 over the head, with the bridge key
```

- The bridge MUST write a new attestation after each apply step that changes a slot status.
- The attestation number MUST rise by one with each attestation (D-037).
- The bridge MUST store the head as an `Attestation` and each leaf with its proof as a `SlotAttestation` (D-373).
- The `Attestation` MUST own its `SlotAttestation` resources.
- The bridge MUST delete the oldest attestations above `attestations.keep` (D-355).
- A deleted attestation MUST NOT be exportable again.
- A field that the policy redacts MUST keep its field hash and lose its salt and value (D-371).
- A redacted status MUST count as skipped (D-374).
- Information that the operator adds MUST stay outside the signed head and carry a mark (D-366).
- `kden` MUST export an attestation as JSON and as Protobuf binary (D-367).
- An online bridge MUST send the full attestation only when its counter rose (D-456).

## 16a. The bridge accepts trust on first contact

- An online bridge trusts its first contact through TLS and the one-time code (D-1003).
- An airgapped or offline bridge trusts its first import file (D-1002, D-1003).
- Whoever controls that channel can plant a keyset chain. Konfidence accepts this risk.
- The landscape operator controls that channel, and no control-plane data enters the configuration (D-972).
- After the pin, the bridge MUST accept only keysets that chain to the pinned roots (section 7, D-1003).
- The pin limits the risk to the first contact. A later channel cannot swap the chain.

## 17. Conformance is tested through the binary and envtest

Each row guards an outcome that a landscape operator or the control plane notices (TC-39).

| Test | Outcome |
| --- | --- |
| An intent signed by a key outside the keyset | The bridge refuses it, and no `Slot` changes. |
| An intent at or below the applied number | The bridge refuses the replay. |
| A keyset below the stored number | The bridge refuses the rollback. |
| A landscape that missed three root changes | The bridge walks the chain and applies the next intent. |
| An expired intent key | New intents fail, and applied slots keep reconciling. |
| A checkpoint that does not extend the stored one | The bridge refuses the intent and reports the rewrite. |
| A downgrade without an approval | The slot waits. With an approval for its release number, it proceeds. |
| A slot missing from an intent | Nothing gets deleted. |
| A redacted field | The control plane still verifies the signature. The status counts as skipped. |
| 10 000 slots | Every `Slot` and `SlotAttestation` stays below the etcd request limit. |
| Leader loss | A standby takes over and continues both counters. |
| SIGTERM during an apply step | The attestation it owes reaches the Secret and the resources before exit. |
| A link that expires mid-download | The download resumes at its offset. |
| A bridge key rotation | The control plane accepts attestations of the new key and refuses the old key above the switch. |
| An offline archive | The bridge applies it without a network path. |
| The first archive of an offline bridge | The bridge pins its keyset chain and applies the intent. |
| A keyset chain that does not extend the pinned roots | The bridge refuses it, and applied slots keep reconciling. |
| An enrolment response whose keyset chain fails | The bridge stores no landscape and exits. |
| A bridge whose mode differs from its landscape | The bridge exits, and its log names both modes. |
| An operator refuses a project in the landscape policy | The slots of that project wait, and the control plane shows the refusal. |
| An operator refuses one project beside the every-project entry | The slots of that project wait. Every other project applies. |
| A landscape in open-deploy mode whose policy refuses a project | The slots of that project still wait (D-973). |

- The suite MUST run the bridge with the fake adapter against envtest.
- Tests of the control plane MUST use the protocol fake `bridge/bridgefake` instead (D-960, bridgefake spec).
- The package `bridgetest` MUST offer a fake core that signs keysets and intents with test keys.
- The Flux and Argo CD adapters MUST run their suites against kind (TC-73).

## 18. The bridge changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a field to a custom resource | Yes | Add it as optional in `v1alpha1`. |
| Rename or remove a field | No | Serve a new version next to the old one, then drop the old one. |
| Add a capability | Yes | List it in the attestation. Bundles may require it afterwards (D-035). |
| Change a counter or the Secret layout | No | Read the old layout and write the new one, then drop the old reader. |
| Rotate the root key | Yes | Ship a keyset with signatures of both roots. |
| Upgrade the bridge | Yes | The landscape operator upgrades it, within three minor versions (D-028, D-128). |

## 19. Version 0.8.0 does not cover these cases

- The rewrite of image references to the landscape registry (D-376).
- An audit log of key events and operator decisions (Q-398).
