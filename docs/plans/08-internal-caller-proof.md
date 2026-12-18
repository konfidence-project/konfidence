# Plan 08: a local process without a certificate cannot act as the issuer

**Slice:** internal-caller-proof · **Branch:** `nirnanaaa/security-fix-open-ports` · **Status:** approved
**Specs:** the six of the table below. **Decisions:** D-277, D-700, D-725, D-805 to D-807

Status values: draft, approved, built, merged.

## The slice ends when the exit check passes

- Outcome: an installation without certificates opens no internal port, so no local process can call the core as the issuer.
- With certificates, only the URI SAN of the client certificate names the caller. No header names a caller.
- Exit check: test case T-1, run by `mise exec -C <CHECKOUT> -- task lint test`.
- `mise exec -C <CHECKOUT> -- task web:e2e` MUST pass too. It proves that the single binary works without the port.

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `internal/runtime/SPEC.md` | 0.12.0 | §7, §10, §16 |
| `controlplane/core/SPEC.md` | 0.7.0 | §7, Appendix A, and Appendix B |
| `docs/specs/internal-api/SPEC.md` | 0.7.0 | §3 |
| `docs/specs/toolchain/SPEC.md` | 0.12.3 | TC-41b |
| `controlplane/keyring/SPEC.md` | 0.3.0 | §8, unchanged |
| `controlplane/core/internal/access/SPEC.md` | 0.5.0 | §14 and §16, unchanged |

## The slice leaves these cases out

- Network clients of the core and request-path components outside the core process. Split mode covers them (D-587).
- The proof of a process of the same user that reads the KEK file. No proof on the port closes that (D-805).

## These test cases prove the slice

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| T-1 | an installation without certificates opens no internal port | `internal/runtime/SPEC.md` §16 | G-1 |
| T-2 | an installation without certificates refuses an internal address | `internal/runtime/SPEC.md` §16 | G-1 |
| T-3 | a caller that names no component calls `IssuerService` on the internal port | `controlplane/core/internal/access/SPEC.md` §16 | G-2 |
| T-4 | a component that signs nothing gets no signature | `controlplane/keyring/SPEC.md` §8, tests of the core | G-2 |
| T-5 | the other rows of the tests of the core that call as the issuer | `controlplane/keyring/SPEC.md` §8, tests of the core | G-2 |
| T-6 | the rows of two replicas that call as the issuer | `controlplane/keyring/SPEC.md` §8, tests of `cmd/konfidence` | G-3 |

- T-1 and T-2 replace the header, rebinding, browser, and loopback cases of `internal/runtime/caller_test.go` and `internal/runtime/runtime_test.go` (D-807).
- T-3 to T-6 keep their outcomes. Only the way the test names its caller changes: a certificate of a test CA replaces the header.

## The tasks run in waves of their dependencies

| ID | Files | Depends on | Spec rules |
| --- | --- | --- | --- |
| K-1 | `internal/runtime/config.go`, `internal/runtime/caller.go`, `internal/runtime/listen.go` | none | runtime §7, §10, §11 |
| K-2 | `konfidence.dev.yaml`, `platforms/web/e2e/konfidence.e2e.yaml`, `Taskfile.yml` | none | toolchain TC-41b, core Appendix B |

- K-1 holds the three files of the runtime, because removing `identity: disabled` breaks the build of each until all three change.
- K-1 and K-2 form one wave.

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "internal-caller-proof",
  "checkout": "/Users/fkasper/orca/workspaces/konfidence-v2/security-fix-open-ports",
  "plan": "/Users/fkasper/orca/workspaces/konfidence-v2/security-fix-open-ports/docs/plans/08-internal-caller-proof.md",
  "scope": "runtime",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-1",
      "cases": ["T-1", "T-2"],
      "files": ["internal/runtime/runtime_test.go", "internal/runtime/caller_test.go"],
      "specs": ["internal/runtime/SPEC.md"],
      "notes": "Write configs without `identity: disabled`. A config without certificates leaves out `identity` and `core.listen.internal`. T-1: before the start, check that 127.0.0.1:8445 accepts no connection, and fail with that reason otherwise. Start a core without identity and without core.listen.internal, wait for /readyz 200, dial 127.0.0.1:8445, expect a refused connection. T-2: one It, no table: a config without identity that sets core.listen.internal stops with an error that names core.listen.internal and identity. Keep the builder-certificate case of caller_test.go without the header, as the check that a certificate names its component. Delete every case about the header Konfidence-Component, Host, Origin, Sec-Fetch-Site, and loopback addresses."
    },
    {
      "id": "G-2",
      "cases": ["T-3", "T-4", "T-5"],
      "files": ["controlplane/core/helpers_test.go", "controlplane/core/keyring_test.go", "controlplane/core/login_test.go"],
      "specs": ["internal/runtime/SPEC.md", "controlplane/core/internal/access/SPEC.md", "controlplane/keyring/SPEC.md"],
      "notes": "helpers_test.go creates one test CA per process and writes identity {cert, key, ca} into the config, with a server certificate that names core and 127.0.0.1. Callers on the internal port use https and a client certificate with the URI SAN spiffe://konfidence/component/<name>. T-3 in login_test.go uses a CA certificate without a component URI. T-4 uses a builder certificate. Keep every It and its expectations otherwise."
    },
    {
      "id": "G-3",
      "cases": ["T-6"],
      "files": ["cmd/konfidence/cmd/replicas_test.go"],
      "specs": ["internal/runtime/SPEC.md", "controlplane/keyring/SPEC.md"],
      "notes": "Both replicas share one test CA. Replace asComponent with a TLS client that presents an issuer certificate. Keep every It and its expectations otherwise."
    }
  ],
  "tasks": [
    {
      "id": "K-1",
      "files": ["internal/runtime/config.go", "internal/runtime/caller.go", "internal/runtime/listen.go"],
      "dependsOn": [],
      "specs": ["internal/runtime/SPEC.md"],
      "rules": "§7, §10, D-805, D-806. config.go: identity is optional. Remove identityConfig.Disabled and the value `disabled`. A set identity without cert, key, or ca stops the start. Without identity, a core section that sets listen.internal stops the start, and the error names core.listen.internal and identity; detect the key in the YAML, not by comparing with the default. The default internal address is \":8445\". Remove isLoopbackAddress. Leave WriteDefaults as it is. listen.go: open the internal port only when identity is set, always with identityTLS; without identity open no internal listener. Drop the warning about disabled identity. caller.go: remove componentHeader and sameHostRequest. nameNetworkCaller reads names only from the URI SANs of the peer certificate and always replaces the caller of the context."
    },
    {
      "id": "K-2",
      "files": ["konfidence.dev.yaml", "platforms/web/e2e/konfidence.e2e.yaml", "Taskfile.yml"],
      "dependsOn": [],
      "specs": ["docs/specs/toolchain/SPEC.md", "controlplane/core/SPEC.md"],
      "rules": "TC-41b, core Appendix B, D-806: drop `identity: disabled` and the line `internal:` from both configs. Drop INTERNAL_PORT, E2E_INTERNAL_PORT, KONFIDENCE_INTERNAL_PORT, and KONFIDENCE_E2E_INTERNAL_PORT from Taskfile.yml."
    }
  ]
}
```

## Open questions

1. The three test packages each need a test CA. Recommendation: a helper in each `_test.go` package. A shared helper in `runtimetest` needs a spec change for a test-only need.
