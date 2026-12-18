# Keyring specification

**Version:** 0.2.0 · **Status:** draft · **Decisions:** D-079, D-152, D-191, D-353, D-453, D-488, D-489, D-554, D-556, D-557. Also D-661 to D-663, D-668, D-669, D-673, D-675, D-684
**Implementation plan:** `docs/plans/05-member-login.md`

The keyring holds every secret key of an installation, and uses them for the core.
Engineers and AI agents read it before they change a key, the key file, or a call.
The package `konfidence.cloud/controlplane/keyring` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The keyring" means `konfidence.cloud/controlplane/keyring`. "A caller" means the core.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Key file | The one file that holds every key of the keyring. |
| Purpose | What a key may do, such as sign tokens or encrypt authenticator secrets. Section 4 lists every purpose. |
| Scope | The owner of a key: the installation, or one organisation. |
| Pepper | The secret HMAC key that the keyring applies to every password hash (D-489). |
| Authenticator secret | The secret that a person shares with their authenticator app (issuer spec §5). |
| Context | The text that binds a ciphertext to its owner, such as an account ID. Another context cannot decrypt it. |
| Key ID | The public name of one key. It tells a verifier which key to use. |

## 3. Every call reaches the keyring through the core

```text
issuer ── Sign, Hmac, Encrypt, Decrypt ──► core ── access table, organisation exists ──► keyring ──► key file
                                            │                                              │
                                            ◄── signature, MAC, ciphertext, or plaintext ──┘
```

- The keyring MUST be a request-path component with the name `keyring` (D-554).
- The keyring MUST accept calls only from the core, and MUST call nothing on the core.
- The keyring MUST NOT return, log, or put into an error a private key, a seed, or a symmetric key (D-556).
- The keyring MUST NOT log a payload, a MAC, a signature, a plaintext, or a ciphertext.

## 4. Each purpose and each scope has its own key

| Purpose | Scopes | Algorithm | Created |
| --- | --- | --- | --- |
| `TOKEN` | the installation, each organisation | ML-DSA-65 | at the first `Sign` of the scope |
| `STATEMENT` | the installation, each organisation | ML-DSA-65 | at the first `Sign` of the scope |
| `PEPPER` | the installation | HMAC-SHA-256, 256 bits | at the first start |
| `LOGIN_ADDRESS` | the installation | HMAC-SHA-256, 256 bits | at the first start that knows the purpose |
| `RECOVERY_CODE` | the installation | HMAC-SHA-256, 256 bits | at the first start that knows the purpose |
| `AUTHENTICATOR` | the installation | AES-256-GCM | at the first start that knows the purpose |

`LOGIN_ADDRESS` hashes the addresses behind the count of failed logins (D-675). `RECOVERY_CODE` hashes recovery codes (D-684).
`AUTHENTICATOR` encrypts authenticator secrets (D-673).

- Two scopes MUST NOT share a key, and two purposes MUST NOT share one (D-079, D-663).
- A key MUST come from `crypto/rand`.
- The key file MUST hold a new key on disk before the keyring uses it. Otherwise a restart loses a key that already signed.
- Two first calls of one scope at the same time MUST end with one key.
- Only `Sign` MUST create a key of an organisation. `PublicKeys` creates none.
- A key ID MUST be `key_` plus a UUIDv7, in the encoding of public API spec §6.

## 5. One file holds the keys

```yaml
keyring:
  file: ""        # empty: $XDG_CONFIG_HOME/konfidence/keyring.json
```

```json
{
  "version": 1,
  "keys": [
    {
      "id": "key_01jfz…",
      "purpose": "token",
      "organisation_id": "org_01jfz…",
      "algorithm": "ML-DSA-65",
      "created_at": "2026-12-17T15:04:05Z",
      "secret": "<base64>"
    }
  ]
}
```

- `file` MUST be an absolute path or empty.
- An empty `file` MUST mean `konfidence/keyring.json` under `XDG_CONFIG_HOME`, on every operating system.
- Without `XDG_CONFIG_HOME`, or with a relative value, the folder MUST be `$HOME/.config`, as the XDG specification states.
- Without both variables, the start MUST fail with an error that names the key `keyring.file`.
- `konfidence config defaults` MUST print `file` as empty, never the path of the person who runs it.
- `secret` MUST hold 32 bytes in standard base64 with padding: the seed of ML-DSA-65, or the symmetric key.
- `purpose` and `algorithm` MUST hold one of these pairs:

| `purpose` | `algorithm` |
| --- | --- |
| `token` | `ML-DSA-65` |
| `statement` | `ML-DSA-65` |
| `pepper` | `HMAC-SHA-256` |
| `login-address` | `HMAC-SHA-256` |
| `recovery-code` | `HMAC-SHA-256` |
| `authenticator` | `AES-256-GCM` |

- A key of the installation MUST have no `organisation_id`.

### 5.1 The first start creates the file

- Without a file, the start MUST create it with the mode `0600`, and missing folders with `0700`.
- It MUST then log `keyring file created` at WARN with the attribute `path`, because the operator has to back the file up.
- The start MUST add a missing `login-address`, `recovery-code`, or `authenticator` key to an existing file (D-673).
  It MUST log `keyring key created` at WARN with the attributes `purpose` and `key_id` for each, because the backup is then out of date.
  `purpose` holds the name of the file, such as `login-address` (D-689).
- A start that cannot store such a key MUST fail.
- The start MUST log `keyring file opened` at INFO with the attribute `path` for an existing file.
- Every write MUST go to a new file in the same folder and sync it. The new file MUST have the mode `0600` from its creation.
- It MUST then rename the new file over the old one and sync the folder.
- A failed write MUST fail the call. Up to the rename, it MUST also leave the old file as it was.
- When only the sync of the folder fails, the new file MAY stay. The call MUST fail, and the keyring MUST NOT use the new key (D-668).
- A failed write and the next start MUST remove the new files that a write left behind.

### 5.2 A doubtful file stops the start

| The file | The start |
| --- | --- |
| is no valid JSON, or breaks a rule of this section | fails |
| has another `version` | fails |
| has no pepper key | fails |
| is readable or writable by others | fails, and the error names the mode |
| lies in a folder that others can write | fails, because they could replace the file |
| cannot be read | fails |
| belongs to another running keyring | fails |

- The keyring MUST NOT change or replace the file in any of these cases.
- The error MUST name the path and the reason, and no content of the file.
- The keyring MUST accept access of the group. Kubernetes adds it to the files of a volume with `fsGroup` (D-669).
- The keyring MUST hold an exclusive `flock` on `<file>.lock` from its start to its end.
- It MUST create the lock file with the mode `0600` and MUST NOT delete it. Two processes could otherwise lock two different files. The kernel releases the lock when the process dies.
- One keyring process MUST own a key file. Several replicas need the KMS or Vault, which a later version adds.

## 6. Five calls use the keys

```proto
package konfidence.internal.keyring.v1;

// proto/konfidence/internal/keyring/v1/keyring_service.proto
service KeyringService {
  rpc Sign(SignRequest) returns (SignResponse);
  rpc Hmac(HmacRequest) returns (HmacResponse);
  rpc Encrypt(EncryptRequest) returns (EncryptResponse);
  rpc Decrypt(DecryptRequest) returns (DecryptResponse);
  rpc PublicKeys(PublicKeysRequest) returns (PublicKeysResponse);
}

enum KeyPurpose {
  KEY_PURPOSE_UNSPECIFIED = 0;
  KEY_PURPOSE_TOKEN = 1;
  KEY_PURPOSE_STATEMENT = 2;
  KEY_PURPOSE_PEPPER = 3;
  KEY_PURPOSE_LOGIN_ADDRESS = 4;
  KEY_PURPOSE_RECOVERY_CODE = 5;
  KEY_PURPOSE_AUTHENTICATOR = 6;
}

message SignRequest {
  KeyPurpose purpose = 1;          // TOKEN or STATEMENT
  string organisation_id = 2;      // org_…, empty for the installation
  string payload_type = 3;
  bytes payload = 4;               // 1 byte to 64 KiB
}
message SignResponse { bytes signature = 1; string key_id = 2; }

message HmacRequest {
  KeyPurpose purpose = 1;          // PEPPER, LOGIN_ADDRESS, or RECOVERY_CODE
  string key_id = 2;               // empty for the current key
  bytes data = 3;                  // 1 byte to 1 KiB
}
message HmacResponse { bytes mac = 1; string key_id = 2; }

message EncryptRequest {
  KeyPurpose purpose = 1;          // AUTHENTICATOR
  string context = 2;              // 1 to 256 bytes, such as acc_…
  bytes plaintext = 3;             // 1 byte to 1 KiB
}
message EncryptResponse { bytes ciphertext = 1; string key_id = 2; }

message DecryptRequest {
  KeyPurpose purpose = 1;          // AUTHENTICATOR
  string key_id = 2;               // required
  string context = 3;              // the context of Encrypt
  bytes ciphertext = 4;            // 29 bytes to 2 KiB
}
message DecryptResponse { bytes plaintext = 1; }

message PublicKeysRequest {
  KeyPurpose purpose = 1;          // TOKEN or STATEMENT
  string organisation_id = 2;      // org_…, empty for the installation
}
message PublicKeysResponse { repeated PublicKey keys = 1; }
message PublicKey {
  string key_id = 1;
  string algorithm = 2;            // "ML-DSA-65"
  bytes key = 3;                   // the encoding of FIPS 204, 1952 bytes
}
```

- `Sign` MUST sign the pre-authentication encoding of DSSE over `payload_type` and `payload` (D-453).
- `Sign` MUST use ML-DSA-65 with an empty context.
- `Sign` MUST accept only a payload type of its purpose:

| Purpose | Payload types |
| --- | --- |
| `TOKEN` | `application/vnd.konfidence.access-token.v1+protobuf` |
| `STATEMENT` | `application/vnd.konfidence.statement.v1+protobuf` |

- `Hmac` MUST return HMAC-SHA-256 over `data` with the key of the purpose, and the ID of the key.
- `Hmac` MUST answer `not_found` for a `key_id` that belongs to another purpose.
- `Encrypt` MUST use AES-256-GCM with a random nonce of 12 bytes and the context as additional data.
- The ciphertext MUST be the nonce, then the encrypted bytes, then the tag of 16 bytes.
- `Decrypt` MUST return the plaintext only when the purpose, the key, and the context match those of `Encrypt`.
- `PublicKeys` MUST return an empty list for a scope without a key.
- The keyring MUST check each field itself, because no interceptor validates an internal call.

| Failure | Code | Reason |
| --- | --- | --- |
| a purpose that the call does not serve, a wrong payload type, or a field that breaks its rule | `invalid_argument` | `INVALID_REQUEST` |
| `Hmac` or `Decrypt` with a `key_id` that the purpose does not have | `not_found` | `NOT_FOUND` |
| a ciphertext that does not fit the key and the context | `invalid_argument` | `INVALID_REQUEST` |
| the file cannot take a new key | `internal` | none |

## 7. The core forwards four calls for the issuer

```go
// Package keyring of the core: konfidence.cloud/controlplane/core/internal/keyring
func NewForwarder(r db.Reader, c keyringv1connect.KeyringServiceClient) *Forwarder // KeyringServiceHandler
```

- The core MUST reach the keyring only through `CoreEnv.Dial("keyring")`, outside every transaction (D-300).
- The core MUST serve `KeyringService` on the internal port and forward `Sign`, `Hmac`, `Encrypt`, and `Decrypt`, after the access table.
- The table MUST allow these four calls to `issuer`, and `PublicKeys` to nobody. The core reads public keys itself.
- The forwarder MUST pass `Hmac` on only for `PEPPER` and `RECOVERY_CODE`. It answers `invalid_argument` for `LOGIN_ADDRESS`.
- The core MUST compute the hash of a login address itself (login spec §4.2).
- An `organisation_id` that is no public ID MUST answer `invalid_argument`, before any lookup.
- A `Sign` for an organisation that does not exist MUST end in `not_found` before it reaches the keyring. Otherwise a wrong ID would fill the key file.
- A forwarded call MUST carry a deadline of 5 s, and the core MUST NOT retry it (D-557).
- An error of the keyring MUST reach the issuer through `apierror.Forward` (login spec §4.1).

## 8. Conformance is tested through the calls of the core

Component tests run the keyring in `runtimetest` with a key file in a temporary folder. A test MUST never touch the home folder of a person.

| Outcome | Test |
| --- | --- |
| the first start creates the keys | start without a file, expect a file with the mode `0600`, and a signature that the public key verifies |
| an operator finds the file at the documented place | start with an empty `file` and a temporary `XDG_CONFIG_HOME`, expect `konfidence/keyring.json` there |
| a restart keeps the keys | sign and compute a MAC, restart, expect the old signature to verify and the MAC to be the same |
| an organisation cannot pass as another one | sign for two organisations, expect each signature to fail with the public key of the other |
| a doubtful file stops the start and stays as it is | start with broken content, and with a file that others can read, expect an error that names the path, and the same bytes |
| two processes never share a file | start a second keyring on the file, expect an error, and the first one still signs |
| a key that cannot be stored signs nothing | make the folder read-only, sign for a new organisation, expect an error, and no key of it after a restart |
| an installation of the version before keeps its keys and gets the new ones | start with a file that holds only a pepper, expect the old MAC, a working `Encrypt`, and the WARN line |
| a secret of one account is useless for another | encrypt with one context, decrypt with another, expect `invalid_argument` |
| a secret survives a restart | encrypt, restart, decrypt, expect the same plaintext |
| a token key signs no statement | sign a statement with the purpose `TOKEN`, expect `invalid_argument` |
| the log holds no key | start, sign, compute a MAC, and encrypt, expect no secret of the file and no plaintext in the log |
| the issuer gets a signature through the core | call `Sign` as the issuer for an existing organisation, expect a signature |
| an unknown organisation gets no key | call `Sign` as the issuer for an unknown organisation, expect `not_found`, and no call at the keyring |
| an operator sees the setting without the folder of a person | run `config defaults`, expect `keyring` with an empty `file` |
| a component that signs nothing gets no signature | call `Sign` on the internal port as `builder`, expect `permission_denied` |

## 9. The keyring changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Move the key file | no | Stop the keyring, copy the file with its mode, change `keyring.file`, and start it. |
| Add a purpose or a payload type | yes | Change sections 4 and 6 and the code in one commit. |
| Go back to a version that lacks a purpose | no | That version refuses the file. Restore the backup from before the upgrade. |
| Change the format of the file | no | Raise `version`, and read the old version for one minor version. |
| Run a second replica | no | Use the KMS or Vault first. |

## 10. Version 0.2.0 does not cover these cases

- `Encrypt` and `Decrypt` for Git and registry credentials, and the webhook secrets. D-556 lists them, and the slice that stores the first credential adds them.
- The KMS and Vault (D-488, D-570).
- Key rotation. The file and every answer already name the key, so a scope can hold several keys later.
- Removing the keys of a deleted organisation.
- The payload type of the bridge token. The slice that issues it adds its row.
- Helm values for the volume of the key file, and the backup of the file.
