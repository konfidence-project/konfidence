# Setup specification

**Version:** 0.1.0 · **Status:** draft · **Decisions:** D-486, D-569, D-573, D-574, D-579
**Implementation plan:** `docs/plans/01-core-skeleton.md`

The capability `setup` answers whether an installation still lacks its first superadmin.
Engineers and AI agents read this spec before they change the setup flow.
The package `konfidence.cloud/controlplane/core/internal/setup` implements it. P2 adds the creation of the superadmin.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/setup`.
"A client" means the UI or any other caller of the public port. A credential is optional.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Setup | The time before the first superadmin exists. |
| Setup state | The answer of `GetSetupState`: the phase of the setup. |
| Closed | The state after the first superadmin exists. The service then answers `not_found`. |

## 3. A client asks for the setup state before anything else

```text
UI ── GetSetupState (anonymous) ──► core
        │
        ├── SETUP_REQUIRED ─► the UI shows the setup page
        └── not_found ──────► the UI shows the login
```

## 4. GetSetupState answers anonymously

```proto
package konfidence.setup.v1alpha1;

service SetupService {
  rpc GetSetupState(GetSetupStateRequest) returns (GetSetupStateResponse) {
    option (konfidence.access.v1alpha1.access).open = OPEN_ANONYMOUS;
    option (google.api.http) = { get: "/api/v1alpha1/setup" };
  }
}

message GetSetupStateRequest {}

message GetSetupStateResponse {
  SetupState setup_state = 1;
}

message SetupState {
  SetupPhase phase = 1;
}

enum SetupPhase {
  SETUP_PHASE_UNSPECIFIED = 0;
  SETUP_PHASE_REQUIRED = 1;
}

enum SetupErrorReason {
  SETUP_ERROR_REASON_UNSPECIFIED = 0;
  SETUP_CLOSED = 1;
}
```

- `GetSetupState` MUST carry the access rule `OPEN_ANONYMOUS` (D-573).
- It MUST answer even when the request carries an invalid or expired credential (D-579).
- It MUST answer `SETUP_PHASE_REQUIRED` while no superadmin exists.
- Version 0.1.0 has no superadmin, so the answer is always `SETUP_PHASE_REQUIRED`.

## 5. The service closes once a superadmin exists

- Every method of `SetupService` MUST answer `not_found` with the reason `SETUP_CLOSED` once a superadmin exists (D-574).
- The check MUST run on each call, so every replica closes at the same time without a restart.
- Over REST, a closed service MUST answer HTTP 404.
- The UI MUST read `not_found` on `GetSetupState` as an installation that is set up.

## 6. Conformance is tested through the public API

These tests run against the core and a clone of the template database.

| Outcome | Test |
| --- | --- |
| A new installation asks for its setup | call `GetSetupState` without a credential, expect `SETUP_PHASE_REQUIRED` |
| A browser with a stale cookie still reaches the setup | send an invalid session cookie, expect `SETUP_PHASE_REQUIRED` |
| The setup page reads the state over REST | GET `/api/v1alpha1/setup`, expect `"phase": "SETUP_PHASE_REQUIRED"` |

P2 adds the outcome "an installation with a superadmin answers `not_found`".

## 7. Setup changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a phase | yes | Add it to `SetupPhase`. An old UI treats it as unknown and shows the setup page. |
| Add a method | yes | Give it an access rule and the check of section 5. |

## 8. Version 0.1.0 does not cover these cases

- The creation of the first superadmin and the setup link of D-486 and D-569. P2 adds them.
- The table that records the superadmin. Its capability names it.
