# Internal API specification

**Version:** 0.2.1 · **Status:** draft · **Decisions:** D-070, D-117, D-170, D-218, D-221, D-277, D-472, D-488. Also D-539, D-549, D-550, D-552 to D-560, D-598, D-600
**Implementation plan:** `docs/design/build-plan.md`: phase 5

The internal API joins the core and the other components of the control plane on the internal port.
This spec lists every internal service, who calls it, and the access table that guards it.
Engineers and AI agents read it before they add an internal method or let a component call one.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The core" means `konfidence.cloud/controlplane/core` on its internal port.
"A component" means one of `builder`, `scanner`, `promoter`, `signer`, `notifier`, `issuer`, and `keyring` (D-191).

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Worker | A component that takes jobs and calls only the core (D-218). |
| Request-path component | A component that answers synchronous calls of the core: the issuer and the keyring (D-221, D-554). |
| Component service | The internal service that the core serves for one calling component, such as `BuilderService` (D-553). |
| Access table | The compiled map from each component to the services it may call (D-277). |
| Finishing method | A method of a component service that writes the result of a job and completes it (D-555). |
| Lease token | The proof that a worker holds the lease of one job attempt (jobs spec). |

## 3. Every call between components passes the core

```text
builder ─┐
scanner ─┤  JobService + own component service   ┌─ core ─┐   KeyringService   ┌─ keyring
promoter ┼──────────────────────────────────────►│        ├───────────────────►│
signer  ─┤                                       │        │   AuthService, /auth/
notifier ┘                                       │        ├───────────────────►── issuer
issuer ─────── IssuerService ───────────────────►│        │
                                                 └────────┘
```

- A component MUST NOT call another component. It asks the core, and the core calls on (D-117).
- A worker MUST call only `JobService` and its own component service (D-553).
- A request-path component MUST accept calls only from the core (D-221).
- Every internal service MUST listen on the internal port, through connect-go v2 (D-170).

## 4. Each package carries a stable version

```text
proto/konfidence/internal/<component>/v1/<service>_service.proto
package konfidence.internal.<component>.v1;
```

- The package of a component MUST hold the services it serves and the services the core serves for it.
- Each service MUST live in a file named after it, such as `passkey_service.proto` for `PasskeyService`.
- The Go code of an internal package MUST use the import path `konfidence.cloud/api/konfidence/internalapi/<component>/v1`, with the Go package `<component>v1`.
  Go lets only the parent tree of an `internal` element import it. The path `konfidence.cloud/api/konfidence/internal/…` stays closed to the core and the components.
  `buf.gen.yaml` sets this path through a managed `go_package` override and writes both Go plugins with `module=konfidence.cloud/api`.

- An internal package MUST use a stable version, such as `v1` (D-552).
- `buf breaking` MUST guard every internal package, as for a stable public package (TC-63).
- An internal method MUST stay compatible for one minor version, for rolling upgrades in split mode (D-550).
- A removal MUST wait one minor version after the release that stopped every call of it.
- An internal package MUST NOT import a package of the public API. It MAY import `konfidence.signed.v1alpha1`.

## 5. The access table names every allowed call

| Component | Calls on the core | Serves for the core |
| --- | --- | --- |
| `builder` | `JobService` on its queues, `BuilderService` | none |
| `scanner` | `JobService` on its queues, `ScannerService` | none |
| `promoter` | `JobService` on its queues, `PromoterService` | none |
| `signer` | `JobService` on its queues, `SignerService` | none |
| `notifier` | `JobService` on its queues, `NotifierService` | none |
| `issuer` | `IssuerService` | `konfidence.auth.v1alpha1.AuthService`, `/auth/`, `PasskeyService` |
| `keyring` | none | `KeyringService` |

- The code of `controlplane/core/internal/access` MUST mirror this table (D-559).
- A change of the table MUST change this section and the code in one commit. Review keeps both equal.
- The core MUST answer `permission_denied` to a call that the table does not allow for the caller (D-277).
- The jobs spec names the queues of each component in its catalog.
- The access table and its code arrive in P3 with the keyring (D-598). The core serves no internal service before then.
- A request-path component checks its caller itself (runtime spec §10). The access table plays no part in that check.

## 6. A finishing method writes the result and completes the job at once

- A job with a result MUST complete through the finishing method of its component service (D-555).
- A finishing method MUST take the lease token of the job.
- It MUST write the result and complete the job in one transaction.
- It MUST refuse a lease token that no longer holds the lease, like `JobService.Complete` (jobs spec).
- It MUST return the same answer when it runs again for the same token and result.
- `JobService.Complete` MUST serve the outcomes without a result: ack, fail, give up, and release.
- Every other method that serves one job MUST take its lease token, too.

| Component service | Finishing method | Job kind |
| --- | --- | --- |
| `BuilderService` | `FinishBuild` | `BuildRelease` (builder spec) |
| `ScannerService` | `RecordScan` | `ScanRepository` (scanner spec) |

The specs of the promoter, the signer, and the notifier add their rows.

## 7. The keyring signs, computes MACs, and decrypts

```proto
package konfidence.internal.keyring.v1;

service KeyringService {
  rpc Sign(SignRequest) returns (SignResponse);
  rpc Hmac(HmacRequest) returns (HmacResponse);
  rpc Decrypt(DecryptRequest) returns (DecryptResponse);
  rpc PublicKeys(PublicKeysRequest) returns (PublicKeysResponse);
}

message SignRequest {
  KeyPurpose purpose = 1;          // TOKEN or STATEMENT
  string organisation_id = 2;      // the tenant of the key, empty for the installation
  string payload_type = 3;         // checked against the purpose
  bytes payload = 4;
}
message SignResponse { bytes signature = 1; string key_id = 2; }
```

| Operation | Purpose | The core forwards it for |
| --- | --- | --- |
| `Sign` | token key, statement key | the issuer (D-488) |
| `Hmac` | pepper key | the issuer (D-489) |
| `Hmac` | webhook secret of a project | the core itself (scanner spec) |
| `Decrypt` | Git and registry credentials | the builder and the scanner, for the credential of their job |
| `PublicKeys` | token key, statement key | the core itself |

- The keyring MUST serve these four calls and nothing else (D-556).
- The keyring MUST NOT return a private key or a pepper key.
- The keyring MUST refuse a `Sign` whose payload type does not belong to the purpose.
- The core MUST forward an operation only for the callers of this table.
- `Decrypt` MUST return a credential only to the worker whose job names it.
- The keyring MUST use the KMS when one is configured (D-488).

## 7a. The issuer registers passkeys for the core

```proto
package konfidence.internal.issuer.v1;

service PasskeyService {
  rpc BeginRegistration(BeginRegistrationRequest) returns (BeginRegistrationResponse);
  rpc FinishRegistration(FinishRegistrationRequest) returns (FinishRegistrationResponse);
}
```

| Method | The core calls it for |
| --- | --- |
| `BeginRegistration` | `SetupService.BeginSetup` (setup spec) |
| `FinishRegistration` | `SetupService.FinishSetup` (setup spec) |

- The issuer spec §5.1 fixes the messages and the rules of both methods (D-600).
- `PasskeyService` MUST hold no state. The core stores the ceremony and the passkey.
- The core MUST call `PasskeyService` outside every transaction (D-300).
- In P2 the issuer calls nothing on the core. `IssuerService` stays without methods.

## 8. Calls to request-path components end after 5 seconds

- A call from the core to the issuer or the keyring MUST carry a deadline of 5 s (D-557).
- The core MUST NOT retry such a call. The caller of the core retries.
- An internal error MUST use the codes and the reasons of the public API (D-539, D-558).
- An internal message MUST NOT carry a secret in an error, a log line, or a metric.

## 9. Conformance is tested by lint and two outcomes

| Violation | Fails in |
| --- | --- |
| a breaking change in an internal package | `buf breaking` (TC-63) |
| an internal package in `v1alpha1` | `buf lint` with a rule on `proto/konfidence/internal/` |
| a component that imports the client of another component | golangci-lint import rules (layout spec) |

These tests guard outcomes that an operator notices (D-560, TC-39b):

| Test | Outcome |
| --- | --- |
| The builder calls `ScannerService` | `permission_denied`, and nothing changes |
| A builder one minor version older finishes a build against a newer core | the release exists, and the job completes |

## 10. The internal API changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a method or a field | yes | Add it, then let callers use it in the next release. |
| Let a component call one more service | yes | Change section 5 and the access table in one commit. |
| Remove a method or a field | no | Stop every call, ship that release, then remove it one minor version later. |
| Move a component between worker and request path | no | Change this spec and the runtime spec first. |

## 11. Version 0.2.1 does not cover these cases

- The code of the access table. P3 builds it with the keyring and `IssuerService` (D-598).

- The methods of `PromoterService`, `SignerService`, `NotifierService`, and `IssuerService`. Their component specs add them.
- The passkey login. P3 adds its methods to `PasskeyService` or to another service of the issuer.
- How the keyring stores keys without a KMS, and how keys rotate.
- The queues of each component. The jobs spec holds them in its catalog.
