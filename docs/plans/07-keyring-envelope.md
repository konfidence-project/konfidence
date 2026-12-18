# Plan 07: two core replicas use the same keys, and a backup is the database plus one KEK

**Slice:** keyring-envelope · **Branch:** `nirnanaaa/keyring-envelope` (D-772) · **Status:** merged
**Specs:** the five of the table below. **Decisions:** D-730 to D-732, D-734, D-740, D-741, D-764 to D-774

Status values: draft, approved, built, merged.

## The slice ends when the exit check passes

- Outcome: an operator runs two core replicas on one database, and both sign, hash, and encrypt with the same keys.
- An installation of version 0.2.0 keeps every key ID through the upgrade.
- Exit check: test case T-R1, run by `mise exec -C <CHECKOUT> -- task lint test`. It starts two `konfidence run all` processes on one Postgres.
- `mise exec -C <CHECKOUT> -- task web:e2e` MUST pass too. It proves that a start without a KEK file still works.

## The build starts on a branch that holds P4a

- P4a (`member-login`, plan 05) changes the keyring, its protobuf file, and the test keyring of the core.
- This branch sits on `v2` at `012fcbed`, which holds every commit of `feat/member-login`.
- A decision number that P4a takes later gets a new number on this branch.

## The slice implements these spec sections

| Spec | Version | Sections |
| --- | --- | --- |
| `controlplane/keyring/SPEC.md` | 0.3.0 | all |
| `docs/specs/internal-api/SPEC.md` | 0.6.0 | §7 |
| `controlplane/core/SPEC.md` | 0.6.0 | §9: the call of `Unlock` at the start, and the schema `keyring` |
| `docs/specs/toolchain/SPEC.md` | 0.12.2 | TC-41c, TC-41d, TC-63a |
| `docs/specs/layout/SPEC.md` | 0.11.5 | §7: the driver in the tests of `cmd/konfidence` |
| `controlplane/core/internal/db/SPEC.md` | 0.4.1 | §7, §9, §10, §12 for the new table |

## The slice leaves these cases out

- The rotation of a key and of the KEK, which the slice of D-733 covers.
- HPKE for credentials (D-735), a KMS (D-736), keys of a project (D-737), and ES256 (D-738).
- Removing the keys of a deleted organisation (D-739).
- The callers of `HmacWithSecret` in the core, which the slice of webhook endpoints and the scanner cover.
- Helm values for the Secret of the KEK.

## These test cases prove the slice

Each case is one row of keyring spec §8, in the order of the spec.

| ID | Case | Spec section | Test group |
| --- | --- | --- | --- |
| T-K1 | the first start creates the KEK | keyring §8, table 1 | G-keyring |
| T-K2 | an operator finds the KEK at the documented place | keyring §8, table 1 | G-keyring |
| T-K3 | a restart keeps the keys | keyring §8, table 1 | G-keyring |
| T-K4 | two keyrings share one KEK | keyring §8, table 1 | G-keyring |
| T-K5 | an organisation cannot pass as another one | keyring §8, table 1 | G-keyring |
| T-K6 | a key that moved to another organisation signs nothing | keyring §8, table 1 | G-keyring |
| T-K7 | a token key signs no statement | keyring §8, table 1 | G-keyring |
| T-K8 | a database without its KEK is useless | keyring §8, table 1 | G-keyring |
| T-K9 | a missing KEK stops the start and creates nothing | keyring §8, table 1 | G-keyring |
| T-K10 | a doubtful KEK file stops the start and stays as it is | keyring §8, table 1 | G-keyring |
| T-K11 | an installation of version 0.2.0 keeps its keys | keyring §8, table 1 | G-keyring |
| T-K12 | a replica without the key file never replaces the pepper | keyring §8, table 1 | G-keyring |
| T-K13 | a broken key file stops the upgrade | keyring §8, table 1 | G-keyring |
| T-K14 | a secret of one account is useless for another | keyring §8, table 1 | G-keyring |
| T-K15 | the keyring signs a webhook without showing the secret | keyring §8, table 1 | G-keyring |
| T-K16 | a right webhook signature passes, and a wrong one fails | keyring §8, table 1 | G-keyring |
| T-K17 | a webhook secret of one organisation signs nothing for another | keyring §8, table 1 | G-keyring |
| T-K18 | the log holds no key | keyring §8, table 1 | G-keyring |
| T-K19 | a replaced public key signs nothing | keyring §8, table 1 | gate B |
| T-K20 | a key file with two peppers stops the upgrade | keyring §8, table 1 | gate B |
| T-K21 | a keyring with a KEK file starts without a home folder | keyring §8, table 1 | gate B |
| T-C1 | the issuer gets a signature through the core | keyring §8, table 2 | G-core |
| T-C2 | an unknown organisation gets no key | keyring §8, table 2 | G-core |
| T-C3 | two first signatures of an organisation end with one key | keyring §8, table 2 | G-core |
| T-C7 | a replica without the key file stops while accounts exist | keyring §8, table 2 | G-core |
| T-C4 | the issuer cannot bring a key of its own | keyring §8, table 2 | G-core |
| T-C5 | a component cannot create a key or call `Unlock` | keyring §8, table 2 | G-core |
| T-C6 | a component that signs nothing gets no signature | keyring §8, table 2 | G-core |
| T-C8 | an installation with many organisations starts | keyring §8, table 2 | gate B |
| T-C9 | the core signs nothing before its start passed | keyring §8, table 2 | gate B |
| T-C10 | a missing pepper is never replaced while accounts exist | keyring §8, table 2 | gate B |
| T-R1 | a token that one replica signs verifies at the other | keyring §8, table 3 | G-replicas |
| T-R2 | a password that one replica hashed passes at the other | keyring §8, table 3 | G-replicas |
| T-R3 | two replicas that sign first at the same time end with one key | keyring §8, table 3 | G-replicas |
| T-R4 | an upgraded installation keeps passwords, recovery codes, and authenticators | keyring §8, table 3 | G-replicas |
| T-R5 | a wrong or missing KEK stops the start and changes nothing | keyring §8, table 3 | G-replicas |
| T-R6 | the printed defaults name no folder of a person | keyring §8, table 3 | G-replicas |

- G-keyring plays the core. It keeps the wrapped keys that `CreateKey` and `Unlock` return, and passes them back.
- G-core extends the test keyring of the core with `Unlock`, `CreateKey`, and the field `key`. It answers as keyring spec §6 states.
- T-C7 deletes the stored keys with SQL, as a database of version 0.2.0 holds accounts and no keys.
- G-replicas starts each replica as a process of its own: the test binary runs itself as `konfidence`.
- G-replicas creates its database through `konfidence schema migrate`, and calls the internal port with the header `Konfidence-Component: issuer`.
- The tests that P4a added to these three files stay. A test agent changes one only where version 0.3.0 changes its outcome.

## The tasks run in waves of their dependencies

Two tasks never share a file. K-1 owns the protobuf file and runs `task generate`. K-5 runs it again for sqlc, after K-1.

| ID | Files | Depends on | Spec rules |
| --- | --- | --- | --- |
| K-1 | `proto/konfidence/internal/keyring/v1/keyring_service.proto`, `api/konfidence/internalapi/keyring/v1/**`, `buf.yaml` | none | keyring §6: the service, the enum, and every message. TC-63a |
| K-2 | `controlplane/keyring/internal/kek/**` | none | keyring §5, §5.1, §5.2, §5.3 |
| K-3 | `controlplane/keyring/internal/keyfile/**` | none | keyring §5.4, and the key ID of §4 |
| K-4 | `controlplane/keyring/keyring.go`, `controlplane/keyring/internal/signing/**` | K-1, K-2, K-3 | keyring §3, §4, §6, §6.1 to §6.4 |
| K-5 | `controlplane/core/migrations/00010_keyring_create_tables.sql`, `controlplane/core/sqlc.yaml`, `controlplane/core/internal/keyring/queries.sql`, `queries.sql.go`, `queries_db.go`, `queries_models.go` of that package | K-1 | keyring §7: the table. Database spec §7, §9, §10 |
| K-6 | `controlplane/core/internal/keyring/keyring.go`, `store.go`, `start.go`, `client.go` of that package | K-1, K-5 | keyring §7, §7.1, §7.2, §7.3 |
| K-7 | `controlplane/core/core.go`, `controlplane/core/ready.go`, `controlplane/core/internal/access/internal.go`, `controlplane/core/internal/login/**`, and in `controlplane/core/internal/account`: `account.go`, `queries.sql`, `queries.sql.go`, `queries_models.go` | K-6 | core §9: `Unlock` before ready. Keyring §7: every call goes through the package `keyring` |
| K-8 | `Taskfile.yml`, `konfidence.dev.yaml`, `platforms/web/e2e/konfidence.e2e.yaml` | K-4 | TC-41c, TC-41d |
| K-9 | `cmd/konfidence/go.mod`, `cmd/konfidence/go.sum`, `.golangci.yml` | none | layout §7: the driver for the tests of the binary |

- K-2 builds the path of the KEK file, its checks, its creation, and the KEK ID.
- K-2 also builds the wrapping, and the memory of unwrapped keys.
- K-3 reduces the package to a reader of the key file, and keeps the key ID. It removes the lock, the writes, and the folder check.
- K-1 removes `PublicKeys` and its messages, and lets `buf breaking` skip `proto/konfidence/internal` (D-773).
- K-4 takes the key of each call from the request.
- K-4 adds `Unlock`, `CreateKey`, and `HmacWithSecret`. It reads the key file only in an `Unlock` without keys.
- K-5 creates `keyring.key` as keyring spec §7 shows, in migration 00010.
- K-6 runs the five start steps, and creates a key through one insert.
- K-6 also fills `key`, and offers the public keys of a scope.
- K-7 runs the start steps once the database holds every migration, and before the core turns ready. A failed step stops the process.
- K-7 moves the MAC of a login address to the client of K-6.
- K-7 adds the query whether an account exists to the package `account`, and runs `task generate` for it.
- K-8 gives `task dev` the file `tmp/keyring.kek`, and `task web:e2e` the file `tmp/keyring-e2e.kek`, which it removes before each run.
- K-8 keeps `keyring.file` in both configuration files, so a checkout of today imports its keys.

## Workflow input

Step 4 passes this JSON to the workflow verbatim.

```json
{
  "slice": "keyring-envelope",
  "checkout": "/Users/fkasper/orca/workspaces/konfidence-v2/keyring-envelope",
  "plan": "/Users/fkasper/orca/workspaces/konfidence-v2/keyring-envelope/docs/plans/07-keyring-envelope.md",
  "scope": "keyring",
  "maxPasses": 5,
  "testGroups": [
    {
      "id": "G-keyring",
      "cases": ["T-K1", "T-K2", "T-K3", "T-K4", "T-K5", "T-K6", "T-K7", "T-K8", "T-K9", "T-K10", "T-K11", "T-K12", "T-K13", "T-K14", "T-K15", "T-K16", "T-K17", "T-K18"],
      "files": ["controlplane/keyring/keyring_test.go"],
      "specs": ["controlplane/keyring/SPEC.md", "internal/runtime/runtimetest/SPEC.md", "docs/specs/toolchain/SPEC.md"]
    },
    {
      "id": "G-core",
      "cases": ["T-C1", "T-C2", "T-C3", "T-C4", "T-C5", "T-C6", "T-C7"],
      "files": ["controlplane/core/keyring_test.go", "controlplane/core/keyring_fake_test.go"],
      "specs": ["controlplane/keyring/SPEC.md", "controlplane/core/SPEC.md", "docs/specs/internal-api/SPEC.md", "docs/specs/toolchain/SPEC.md"]
    },
    {
      "id": "G-replicas",
      "cases": ["T-R1", "T-R2", "T-R3", "T-R4", "T-R5", "T-R6"],
      "files": ["cmd/konfidence/cmd/replicas_test.go", "cmd/konfidence/cmd/cmd_suite_test.go", "cmd/konfidence/cmd/config_test.go"],
      "specs": ["controlplane/keyring/SPEC.md", "controlplane/core/SPEC.md", "internal/runtime/SPEC.md", "docs/specs/toolchain/SPEC.md"]
    }
  ],
  "tasks": [
    {
      "id": "K-1",
      "files": ["proto/konfidence/internal/keyring/v1/keyring_service.proto", "api/konfidence/internalapi/keyring/v1/**", "buf.yaml"],
      "dependsOn": [],
      "specs": ["controlplane/keyring/SPEC.md", "docs/specs/internal-api/SPEC.md"],
      "rules": "Keyring spec §6: write the service with its seven calls, the enum with WEBHOOK_SECRET, and every message with the field numbers of the spec. Remove PublicKeys and its messages. TC-63a: let `breaking` in buf.yaml skip proto/konfidence/internal. Run `mise exec -- task generate`."
    },
    {
      "id": "K-2",
      "files": ["controlplane/keyring/internal/kek/**"],
      "dependsOn": [],
      "specs": ["controlplane/keyring/SPEC.md"],
      "rules": "Keyring spec §5 to §5.3: resolve the path of the KEK file, read and check it, create it without replacing a file, derive the KEK ID, wrap and unwrap a key with the additional data of §5.3, and keep at most 1024 unwrapped keys. A key in memory serves only a request that equals its wrapping. Never log or return the KEK or a key."
    },
    {
      "id": "K-3",
      "files": ["controlplane/keyring/internal/keyfile/**"],
      "dependsOn": [],
      "specs": ["controlplane/keyring/SPEC.md"],
      "rules": "Keyring spec §5.4 and §4: reduce the package to a reader of the key file of version 0.2.0, with the checks of §5.4. Keep the creation of a key ID. Remove the lock, every write, the mode check, and the folder check. Never write, lock, rename, or delete the key file."
    },
    {
      "id": "K-4",
      "files": ["controlplane/keyring/keyring.go", "controlplane/keyring/internal/signing/**"],
      "dependsOn": ["K-1", "K-2", "K-3"],
      "specs": ["controlplane/keyring/SPEC.md"],
      "rules": "Keyring spec §3, §4, §6, §6.1 to §6.4: add `kek.file` to the configuration, start without a KEK when the file is missing, and serve Unlock, CreateKey, Sign, Hmac, Encrypt, Decrypt, and HmacWithSecret. Read the key file only in an Unlock without keys. Each call takes its key from the request and unwraps it for the purpose and the scope of the request. Unlock follows the table of §6.1 and checks the key file before it creates a KEK. Use the codes of §6.4. Log only the lines of §5.1."
    },
    {
      "id": "K-5",
      "files": ["controlplane/core/migrations/00010_keyring_create_tables.sql", "controlplane/core/sqlc.yaml", "controlplane/core/internal/keyring/queries.sql", "controlplane/core/internal/keyring/queries.sql.go", "controlplane/core/internal/keyring/queries_db.go", "controlplane/core/internal/keyring/queries_models.go"],
      "dependsOn": ["K-1"],
      "specs": ["controlplane/keyring/SPEC.md", "controlplane/core/internal/db/SPEC.md"],
      "rules": "Keyring spec §7 and database spec §7, §9, §10: create the schema `keyring` and the table `keyring.key` as the spec shows, in migration 00010. Write the queries: the keys of the installation, the key of a purpose and a scope, the key of a key ID, the public keys of a scope, and an insert with ON CONFLICT DO NOTHING that reports whether the table took the row. Add the package to sqlc.yaml and run `mise exec -- task generate`."
    },
    {
      "id": "K-6",
      "files": ["controlplane/core/internal/keyring/keyring.go", "controlplane/core/internal/keyring/store.go", "controlplane/core/internal/keyring/start.go", "controlplane/core/internal/keyring/client.go"],
      "dependsOn": ["K-1", "K-5"],
      "specs": ["controlplane/keyring/SPEC.md", "controlplane/core/internal/db/SPEC.md", "docs/specs/internal-api/SPEC.md"],
      "rules": "Keyring spec §7 to §7.3: run the five start steps of §7.1, with the keys of step 4 in one transaction that stores all or none, and step 5 at every start. Create a key through CreateKey and one insert as §7.2 states, and log `keyring key created` and `keyring file imported` at WARN. The forwarder refuses a request that carries `key`, fills `key` from the table, answers not_found for an unknown key_id, and refuses Unlock, CreateKey, and HmacWithSecret. Offer one client that fills `key` for a call of the core itself, and the public keys of a scope. No call to the keyring runs inside a transaction. Each call has a deadline of 5 s and no retry."
    },
    {
      "id": "K-7",
      "files": ["controlplane/core/core.go", "controlplane/core/ready.go", "controlplane/core/internal/access/internal.go", "controlplane/core/internal/login/**", "controlplane/core/internal/account/account.go", "controlplane/core/internal/account/queries.sql", "controlplane/core/internal/account/queries.sql.go", "controlplane/core/internal/account/queries_models.go"],
      "dependsOn": ["K-6"],
      "specs": ["controlplane/core/SPEC.md", "controlplane/keyring/SPEC.md", "controlplane/core/internal/login/SPEC.md"],
      "rules": "Core spec §9 and keyring spec §7, §7.1: run the start steps once the database holds every migration, and before the core turns ready. A failed step stops the process, and the error names the reason of the keyring. Add the query whether an account exists to the package `account`, run `mise exec -- task generate`, and pass its answer to the start steps. Route the MAC of a login address through the client of K-6. Keep the access table as internal API spec §5 states: the four calls for the issuer, and no row for Unlock, CreateKey, or HmacWithSecret."
    },
    {
      "id": "K-8",
      "files": ["Taskfile.yml", "konfidence.dev.yaml", "platforms/web/e2e/konfidence.e2e.yaml"],
      "dependsOn": ["K-4"],
      "specs": ["docs/specs/toolchain/SPEC.md"],
      "rules": "TC-41c and TC-41d: set `keyring.kek.file` from KONFIDENCE_KEYRING_KEK_FILE in both configuration files. `task dev` uses tmp/keyring.kek. `task web:e2e` uses tmp/keyring-e2e.kek and removes it and tmp/keyring-e2e.json before each run. Keep `keyring.file` in both files."
    },
    {
      "id": "K-9",
      "files": ["cmd/konfidence/go.mod", "cmd/konfidence/go.sum", ".golangci.yml"],
      "dependsOn": [],
      "specs": ["docs/specs/layout/SPEC.md"],
      "rules": "Layout spec §7 and D-774: let only the `_test.go` files of cmd/konfidence import the Postgres driver, and add the driver to the module. Change no other import rule."
    }
  ]
}
```

## The operator decided the open questions at gate A

1. The `_test.go` files of `cmd/konfidence` MAY import a Postgres driver (D-774, layout spec 0.11.5 §7).
2. T-R2 compares the `PEPPER` MAC of both replicas. No Go test can set a password as a member without a passkey ceremony.
3. `PublicKeys` leaves the protobuf file at once. Nothing stays compatible before the first released version (D-773).
4. A Secret of Kubernetes mounts with the mode `0644` by default, which keyring spec §5.2 refuses.
   The slice of the Helm chart sets `defaultMode: 0440`. No issue exists for it yet.

## The operator accepted the findings of gate B

- The three final reviews found 20 defects. The operator had all of them fixed (D-775).
- Three fixes have no test. They are the import that stores all keys or none, and two cleanups around the KEK file.
- A verifier still trusts the public key of the table. Keyring spec §10 names that case.
