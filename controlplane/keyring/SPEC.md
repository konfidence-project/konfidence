# Keyring specification

**Version:** 0.6.1 · **Status:** draft · **Decisions:** D-079, D-152, D-191, D-353, D-453, D-488, D-489, D-554, D-556, D-557. Also D-661 to D-663, D-669, D-673, D-675, D-684, D-711, D-730 to D-732, D-734, D-735, D-741, D-764 to D-771, D-773, D-913. Also D-998, D-999, D-1007, D-1018, D-1022, D-1034
**Implementation plan:** `docs/plans/07-keyring-envelope.md`

The keyring uses every secret key of an installation for the core, and holds only the key that wraps them.
Engineers and AI agents read it before they change a key, the KEK file, the key table, or a call.
The package `konfidence.cloud/controlplane/keyring` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The keyring" means `konfidence.cloud/controlplane/keyring`. "A caller" means the core.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Key-encryption key (KEK) | The one key of the keyring outside the database. It wraps every other key (D-730). |
| KEK file | The file that holds the KEK. |
| KEK ID | The public name of a KEK. Section 5 derives it from the KEK. |
| Wrapped key | A key that the KEK encrypted. The core stores it and cannot read it. |
| Key file | The file that held every key up to version 0.2.0. The keyring reads it once (section 5.4). |
| Purpose | What a key may do, such as sign tokens. Section 4 lists every purpose. |
| Scope | The owner of a key: the installation, or one organisation. |
| Pepper | The secret HMAC key that the keyring applies to every password hash (D-489). |
| Authenticator secret | The secret that a person shares with their authenticator app (issuer spec §5). |
| Context | The text that binds a ciphertext to its owner, such as an account ID. Another context cannot decrypt it. |
| Key ID | The public name of one key. A verifier picks the key by it. |
| Job key | The throwaway HPKE key pair that a worker creates for one job (D-735). |
| Seal | A secret encrypted to the public job key with HPKE of RFC 9180. Only the worker opens it. |

## 3. Every call reaches the keyring through the core

```text
issuer ── Sign, Hmac, Encrypt, Decrypt ──► core ── access table, wrapped key of keyring.key ──► keyring ──► KEK file
                                            │                                                     │
                                            ◄──── signature, MAC, ciphertext, or plaintext ───────┘
```

- The keyring MUST be a request-path component with the name `keyring` (D-554).
- The keyring MUST accept calls only from the core, and MUST call nothing on the core.
- The keyring MUST NOT open a connection to the database (D-058).
- The keyring MUST NOT return the KEK, a private key, a seed, or a symmetric key (D-556).
- It MUST NOT log one of them, or put one into an error.
- The keyring MUST NOT log a payload, a MAC, a signature, a plaintext, a ciphertext, or a wrapped key.
- The keyring runs in every core replica (D-227). Every replica MUST read the same KEK.

## 4. Each purpose and each scope has its own key

| Purpose | Scopes | Algorithm | The core creates it |
| --- | --- | --- | --- |
| `TOKEN` | the installation, each organisation | ML-DSA-65 | at the first `Sign` of the scope |
| `STATEMENT` | the installation, each organisation | ML-DSA-65 | at the first `Sign` of the scope |
| `PEPPER` | the installation | HMAC-SHA-256, 256 bits | at the first start |
| `LOGIN_ADDRESS` | the installation | HMAC-SHA-256, 256 bits | at the first start that knows the purpose |
| `RECOVERY_CODE` | the installation | HMAC-SHA-256, 256 bits | at the first start that knows the purpose |
| `AUTHENTICATOR` | the installation | AES-256-GCM | at the first start that knows the purpose |
| `WEBHOOK_SECRET` | each organisation | AES-256-GCM | not yet: section 10 |
| `GIT_CREDENTIAL` | each organisation | AES-256-GCM | at the first `Encrypt` of the scope |
| `REGISTRY_CREDENTIAL` | each organisation | AES-256-GCM | at the first `Encrypt` of the scope |

`LOGIN_ADDRESS` hashes the addresses behind the count of failed logins (D-675). `RECOVERY_CODE` hashes recovery codes (D-684).
`AUTHENTICATOR` encrypts authenticator secrets (D-673). `WEBHOOK_SECRET` encrypts the secret of a webhook endpoint (D-711, D-770).
`GIT_CREDENTIAL` encrypts the secret of a Git credential of a project (D-913, repository spec §3).
`REGISTRY_CREDENTIAL` encrypts the token of a registry entry of a project (D-998, registry entry spec §3).

- Two scopes MUST NOT share a key, and two purposes MUST NOT share one (D-079, D-663).
- A key MUST come from `crypto/rand`.
- The database MUST hold a wrapped key before any call uses it. Otherwise a restart loses a key that already signed.
- Two first calls of one scope at the same time MUST end with one key (section 7.2).
- Only `Sign` MUST create a `TOKEN` or `STATEMENT` key of an organisation.
- Only `Encrypt` MUST create a `GIT_CREDENTIAL` or `REGISTRY_CREDENTIAL` key of an organisation.
- A key ID MUST be `key_` plus a UUIDv7, in the encoding of public API spec §6.

## 5. One file holds the KEK, and the database holds every other key

```yaml
keyring:
  kek:
    file: ""      # empty: $XDG_CONFIG_HOME/konfidence/keyring.kek
  file: ""        # the key file of version 0.2.0. Empty: $XDG_CONFIG_HOME/konfidence/keyring.json
```

- `kek.file` and `file` MUST each be an absolute path or empty.
- An empty value MUST mean the file of the comment above under `XDG_CONFIG_HOME`, on every operating system.
- Without `XDG_CONFIG_HOME`, or with a relative value, the folder MUST be `$HOME/.config`, as the XDG specification states.
- Without both variables and with an empty `kek.file`, the start MUST fail. The error names the key `keyring.kek.file`.
- An empty `file` whose folder has no answer MUST count as a missing key file. It never stops the start.
- `konfidence config defaults` MUST print both keys as empty, never the path of the person who runs it.
- The KEK file MUST hold 32 bytes in standard base64 with padding, on one line. A line break at the end MAY follow.
- The KEK ID MUST be `kek_` plus 16 lowercase hexadecimal digits.
- The digits MUST be the first 8 bytes of a SHA-256 hash.
- The hash MUST cover the text `konfidence.keyring.kek-id.v1`, followed by the 32 bytes of the KEK.

### 5.1 The keyring creates the KEK only for a database without keys

- With a KEK file, the start MUST read it, and log `keyring kek opened` at INFO with the attributes `path` and `kek_id`.
- Without a KEK file, the keyring MUST start without a KEK. Only `Unlock` creates one, as section 6.1 states.
- A keyring without a KEK MUST look for the KEK file again in each `Unlock`. It MUST read a file that exists by then.
- The keyring MUST create the KEK file with the mode `0600`, and missing folders with `0700`.
- It MUST write a new file in the same folder and sync it.
- It MUST then link the new file to the name of the KEK file, and sync the folder.
- The keyring MUST NOT replace a KEK file. When another process created the file first, the keyring MUST read that file.
- A failed write MUST fail the call, and MUST leave no file behind. That holds for a failed sync of the folder too.
- The start MUST remove the new files that an earlier creation left behind in the folder of the KEK file.
- After the creation, the keyring MUST log `keyring kek created` at WARN with the attributes `path` and `kek_id`.
  The operator has to back the file up (D-731).

### 5.2 A doubtful KEK file stops the start

| The KEK file | The start |
| --- | --- |
| does not hold 32 bytes in base64 | fails |
| is readable or writable by others | fails, and the error names the mode |
| cannot be read | fails |

- The keyring MUST NOT change or replace the file in any of these cases.
- The error MUST name the path and the reason, and no content of the file.
- The keyring MUST accept access of the group. Kubernetes adds it to the files of a volume with `fsGroup` (D-669).
- The keyring MUST NOT lock the KEK file. Several keyring processes MAY read one file.

### 5.3 The KEK wraps each key for one purpose, one scope, and one key ID

- The keyring MUST wrap the 32 bytes of a key with AES-256-GCM and the KEK.
- Each wrapping MUST use a random nonce of 12 bytes.
- The 32 bytes MUST be the seed of ML-DSA-65, or the symmetric key.
- The wrapped key MUST be the nonce, then the encrypted bytes, then the tag of 16 bytes. That makes 60 bytes.
- The additional data MUST be five lines of text, joined with one line feed each:

| Line | Content |
| --- | --- |
| 1 | `konfidence.keyring.wrap.v1` |
| 2 | the purpose in the form of section 5.4, such as `login-address` |
| 3 | the ID of the organisation, such as `org_01jfz…`, or nothing for the installation |
| 4 | the key ID |
| 5 | the KEK ID |

- The keyring MUST use a wrapped key only for the purpose, the scope, and the key ID of its wrapping.
  So the core cannot move a key to another organisation or another purpose (D-079, D-730).
- The keyring MAY keep unwrapped keys in memory. It MUST keep at most 1024, and drop the one that it used least recently (D-771).
- A key in memory MUST serve only a request that equals its wrapping. Purpose, scope, key ID, KEK ID, and wrapped bytes count.

### 5.4 The keyring reads the key file of version 0.2.0 once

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

| `purpose` | `algorithm` |
| --- | --- |
| `token` | `ML-DSA-65` |
| `statement` | `ML-DSA-65` |
| `pepper` | `HMAC-SHA-256` |
| `login-address` | `HMAC-SHA-256` |
| `recovery-code` | `HMAC-SHA-256` |
| `authenticator` | `AES-256-GCM` |
| `webhook-secret` | `AES-256-GCM` |
| `git-credential` | `AES-256-GCM` |
| `registry-credential` | `AES-256-GCM` |

- `Unlock` for a database without keys MUST return every key of the key file as a wrapped key (D-732).
- Each returned key MUST keep its key ID, its purpose, its scope, and its creation time.
- The keyring MUST only read the key file. It MUST NOT write, lock, rename, or delete it.
- `secret` MUST hold 32 bytes in standard base64 with padding. A key of the installation MUST have no `organisation_id`.
- The key file MUST hold version 1, valid pairs of the table, and one pepper key. It never holds a `webhook-secret`, a `git-credential`, or a `registry-credential` key.
- The key file MUST hold at most one key per purpose and scope.
- The keyring MUST read the key file only in an `Unlock` without keys. A database with keys never needs the file.
- A key file that breaks one of these rules, or cannot be read, MUST fail that `Unlock`. The error names the path and the reason.
- The keyring MUST check the key file before it creates a KEK. A failed check MUST create no KEK file.
- The version after the next minor version drops the key `file` and this section.

## 6. Ten calls use the keys

```proto
package konfidence.internal.keyring.v1;

// proto/konfidence/internal/keyring/v1/keyring_service.proto
service KeyringService {
  rpc Unlock(UnlockRequest) returns (UnlockResponse);
  rpc CreateKey(CreateKeyRequest) returns (CreateKeyResponse);
  rpc Sign(SignRequest) returns (SignResponse);
  rpc Hmac(HmacRequest) returns (HmacResponse);
  rpc Encrypt(EncryptRequest) returns (EncryptResponse);
  rpc Decrypt(DecryptRequest) returns (DecryptResponse);
  rpc HmacWithSecret(HmacWithSecretRequest) returns (HmacWithSecretResponse);
  rpc VerifyWithSecret(VerifyWithSecretRequest) returns (VerifyWithSecretResponse);
  rpc SealForWorker(SealForWorkerRequest) returns (SealForWorkerResponse);
  rpc SealGitHubAppToken(SealGitHubAppTokenRequest) returns (SealGitHubAppTokenResponse);
}

enum KeyPurpose {
  KEY_PURPOSE_UNSPECIFIED = 0;
  KEY_PURPOSE_TOKEN = 1;
  KEY_PURPOSE_STATEMENT = 2;
  KEY_PURPOSE_PEPPER = 3;
  KEY_PURPOSE_LOGIN_ADDRESS = 4;
  KEY_PURPOSE_RECOVERY_CODE = 5;
  KEY_PURPOSE_AUTHENTICATOR = 6;
  KEY_PURPOSE_WEBHOOK_SECRET = 7;
  KEY_PURPOSE_GIT_CREDENTIAL = 8;
  KEY_PURPOSE_REGISTRY_CREDENTIAL = 9;
}

message WrappedKey {
  string key_id = 1;               // key_…
  string kek_id = 2;               // kek_…
  bytes wrapped = 3;               // 60 bytes, section 5.3
}

// StoredKey is one row of the table keyring.key.
message StoredKey {
  WrappedKey key = 1;
  KeyPurpose purpose = 2;
  string organisation_id = 3;      // org_…, empty for the installation
  string algorithm = 4;            // section 5.4
  bytes public_key = 5;            // ML-DSA-65 only: the encoding of FIPS 204, 1952 bytes
  google.protobuf.Timestamp created_at = 6;
}

message UnlockRequest {
  repeated StoredKey keys = 1;     // every stored key of the installation, at most 64
  bool accounts_exist = 2;         // the database holds an account
}
message UnlockResponse {
  string kek_id = 1;
  repeated StoredKey imported = 2; // the keys of the key file, only for a request without keys
}

message CreateKeyRequest {
  KeyPurpose purpose = 1;
  string organisation_id = 2;      // org_…, empty for the installation
}
message CreateKeyResponse { StoredKey key = 1; }

message SignRequest {
  KeyPurpose purpose = 1;          // TOKEN or STATEMENT
  string organisation_id = 2;      // org_…, empty for the installation
  string payload_type = 3;
  bytes payload = 4;               // 1 byte to 64 KiB
  WrappedKey key = 5;
  bytes public_key = 6;            // the stored public key of the key
}
message SignResponse { bytes signature = 1; string key_id = 2; }

message HmacRequest {
  KeyPurpose purpose = 1;          // PEPPER, LOGIN_ADDRESS, or RECOVERY_CODE
  string key_id = 2;               // for the core: empty for the current key (section 7.3)
  bytes data = 3;                  // 1 byte to 1 KiB
  WrappedKey key = 4;
}
message HmacResponse { bytes mac = 1; string key_id = 2; }

message EncryptRequest {
  KeyPurpose purpose = 1;          // AUTHENTICATOR, WEBHOOK_SECRET, GIT_CREDENTIAL, or REGISTRY_CREDENTIAL
  string context = 2;              // 1 to 256 bytes, such as acc_…
  bytes plaintext = 3;             // 1 byte to 1 KiB, to 8 KiB for GIT_CREDENTIAL and REGISTRY_CREDENTIAL
  string organisation_id = 4;      // org_… for every purpose but AUTHENTICATOR, otherwise empty
  WrappedKey key = 5;
}
message EncryptResponse { bytes ciphertext = 1; string key_id = 2; }

message DecryptRequest {
  KeyPurpose purpose = 1;          // AUTHENTICATOR
  string key_id = 2;               // for the core: required (section 7.3)
  string context = 3;              // the context of Encrypt
  bytes ciphertext = 4;            // 29 bytes to 2 KiB
  string organisation_id = 5;      // empty
  WrappedKey key = 6;
}
message DecryptResponse { bytes plaintext = 1; }

message HmacWithSecretRequest {
  KeyPurpose purpose = 1;          // WEBHOOK_SECRET
  string organisation_id = 2;      // org_…
  WrappedKey key = 3;
  string context = 4;              // the context of Encrypt
  bytes ciphertext = 5;            // the secret, as Encrypt returned it
  bytes data = 6;                  // 1 byte to 1 MiB
}
message HmacWithSecretResponse { bytes mac = 1; }

message VerifyWithSecretRequest {
  KeyPurpose purpose = 1;          // WEBHOOK_SECRET
  string organisation_id = 2;      // org_…
  WrappedKey key = 3;
  string context = 4;              // the context of Encrypt
  bytes ciphertext = 5;            // the secret, as Encrypt returned it
  bytes data = 6;                  // 1 byte to 1 MiB
  bytes expected_mac = 7;          // 32 bytes
}
message VerifyWithSecretResponse { bool matches = 1; }

message SealForWorkerRequest {
  KeyPurpose purpose = 1;          // GIT_CREDENTIAL or REGISTRY_CREDENTIAL
  string organisation_id = 2;      // org_…
  WrappedKey key = 3;
  string context = 4;              // the context of Encrypt
  bytes ciphertext = 5;            // the secret, as Encrypt returned it, 29 bytes to 8 KiB and 28 bytes
  bytes recipient_key = 6;         // the public job key, section 6.5
  bytes info = 7;                  // 1 to 256 bytes, binds the seal to its job
}
message SealForWorkerResponse { bytes sealed = 1; }   // the encapsulated key, then the ciphertext

message SealGitHubAppTokenRequest {
  string organisation_id = 1;      // org_…
  WrappedKey key = 2;              // the GIT_CREDENTIAL key of the organisation
  string context = 3;              // the context of Encrypt: the ID of the credential
  bytes ciphertext = 4;            // the PEM key of the App, as Encrypt returned it
  int64 app_id = 5;                // at least 1
  int64 installation_id = 6;       // at least 1
  repeated string repositories = 7; // 1 to 500 repository names, without the owner
  GitHubPermission permission = 8;
  bytes recipient_key = 9;         // the public job key, section 6.5
  bytes info = 10;                 // 1 to 256 bytes, binds the seal to its job
}
enum GitHubPermission {
  GIT_HUB_PERMISSION_UNSPECIFIED = 0;
  GIT_HUB_PERMISSION_CONTENTS_READ = 1;  // the scanner, and the builder for its sources
  GIT_HUB_PERMISSION_PACKAGES_READ = 2;  // the ghcr.io fallback of registry
}
message SealGitHubAppTokenResponse {
  bytes sealed = 1;                // the installation token, sealed as in section 6.5
  google.protobuf.Timestamp expires_at = 2;  // as GitHub returned it
}
```

- `Sign`, `Hmac`, `Encrypt`, `Decrypt`, `HmacWithSecret`, `VerifyWithSecret`, `SealForWorker`, and `SealGitHubAppToken` MUST require `key`.
- These eight calls MUST use only that key, and MUST fail before the keyring holds a KEK.
- `Sign` MUST refuse a key whose `public_key` is not the public key of the unwrapped key.
  A public key that someone replaced in the table then shows at the next signature.
- `Sign` MUST sign the pre-authentication encoding of DSSE over `payload_type` and `payload` (D-453).
- `Sign` MUST use ML-DSA-65 with an empty context.
- `Sign` MUST accept only a payload type of its purpose:

| Purpose | Payload types |
| --- | --- |
| `TOKEN` | `application/vnd.konfidence.access-token.v1+protobuf` |
| `STATEMENT` | `application/vnd.konfidence.statement.v1+protobuf` |

- `Hmac` MUST return HMAC-SHA-256 over `data` with the key of the request, and the ID of the key.
- `Hmac` and `Decrypt` MUST refuse a `key_id` that is set and differs from the ID of `key`.
- `Encrypt` MUST use AES-256-GCM with a random nonce of 12 bytes and the context as additional data.
- The ciphertext MUST be the nonce, then the encrypted bytes, then the tag of 16 bytes.
- `Decrypt` MUST return the plaintext only when the purpose, the key, and the context match those of `Encrypt`.
- `Decrypt` MUST serve only `AUTHENTICATOR`. The secret of a webhook never leaves the keyring (D-734).
  The secret of a Git credential or a registry entry leaves it only sealed, through `SealForWorker` (D-735, D-913).
- The keyring MUST check each field itself, because no interceptor validates an internal call.
- The protobuf file MUST NOT hold `PublicKeys` or its messages. Nothing calls them (D-768, D-773).

### 6.1 Unlock checks the KEK against the stored keys

| KEK file | `keys` | Key file | `accounts_exist` | `Unlock` |
| --- | --- | --- | --- | --- |
| exists | some | any | any | unwraps each key. It fails when one key does not unwrap. |
| missing | some | any | any | fails, and creates nothing |
| any | none | exists | any | creates a missing KEK, and returns the keys of the key file in `imported` |
| any | none | missing | false | creates a missing KEK |
| any | none | missing | true | fails, and creates nothing |

- `Unlock` MUST unwrap every key of `keys` with the purpose and the scope that the request names (D-731, D-765).
- An error for a key that does not unwrap MUST name the key ID.
- It MUST also name the KEK ID of the key, and the KEK ID of the keyring.
- An error for a missing KEK file MUST name the path of the file.
- For a keyring without a KEK, the column "KEK file" means the file at the time of the call.
- A keyring that holds a KEK MUST use that KEK, and reads the file no more.
- `Unlock` MUST refuse an ML-DSA-65 key whose `public_key` is not the public key of the unwrapped key.
- `Unlock` MUST check the form of a key ID and a KEK ID before it names one in an error.
- The last row keeps a replica without the key file from a new pepper. A new pepper ends every stored password (D-767).
- `Unlock` MAY run again. It MUST then name the same KEK ID and the same keys. The wrapped bytes differ, because each wrapping has a new nonce.
- `Unlock` MUST refuse more than 64 keys.

### 6.2 CreateKey returns a new key wrapped

- `CreateKey` MUST create a key of the purpose, with the algorithm of section 4.
- It MUST return the key wrapped for the scope of the request.
- `CreateKey` MUST return the public key of an ML-DSA-65 key, and none for another key.
- `CreateKey` MUST accept an `organisation_id` only for a purpose that section 4 gives to organisations.
- `CreateKey` MUST require an `organisation_id` for `WEBHOOK_SECRET`, `GIT_CREDENTIAL`, and `REGISTRY_CREDENTIAL`.
- `CreateKey` MUST keep no state. The key exists only when the core stores it (section 7.2).

### 6.3 Two calls compute a MAC with a secret that stays in the keyring

- `HmacWithSecret` and `VerifyWithSecret` MUST decrypt `ciphertext` with the key and the context, as `Decrypt` does.
- It MUST compute HMAC-SHA-256 over `data`, with the decrypted secret as the key (D-734).
- `HmacWithSecret` MUST return the MAC.
- `VerifyWithSecret` MUST require `expected_mac`, compare in constant time, and return only `matches`.
  A caller that checks a signature therefore never gets a MAC.
- It MUST NOT return, log, or put into an error the secret.

### 6.4 Each failure has one code

| Failure | Code | Reason |
| --- | --- | --- |
| a purpose that the call does not serve, a wrong payload type, a missing `key`, or a field that breaks its rule | `invalid_argument` | `INVALID_REQUEST` |
| a ciphertext that does not fit the key and the context | `invalid_argument` | `INVALID_REQUEST` |
| a wrapped key that does not unwrap for the purpose, the scope, and the key ID of the request | `failed_precondition` | none |
| a call before the keyring holds a KEK | `failed_precondition` | none |
| an `Unlock` that fails by section 6.1, or by a key file that breaks section 5.4 | `failed_precondition` | none |
| the KEK file cannot be created | `internal` | none |
| GitHub refuses the JWT or the installation, or a repository is outside it (`401`, `403`, `404`, `422`) | `failed_precondition` | `GITHUB_REFUSED` |
| GitHub does not answer within 4 s, or answers `5xx` or `429` | `unavailable` | none |

### 6.5 SealForWorker hands a secret to one job, never to the core

- `SealForWorker` MUST decrypt `ciphertext` with the key and the context, as `Decrypt` does.
- It MUST then seal the secret to `recipient_key` with `info`, in the base mode of HPKE (RFC 9180, D-735).
- `sealed` MUST be the encapsulated key, then the ciphertext, as `Seal` of `crypto/hpke` returns them.
- The seal MUST use no additional data. `info` binds it to its job.
- It MUST NOT return, log, or put into an error the secret.
- A `recipient_key` that is no public key of the KEM MUST answer `invalid_argument`.

| Part of the suite | Value | Source |
| --- | --- | --- |
| KEM | ML-KEM-768 with X25519 (X-Wing), `MLKEM768X25519` of `crypto/hpke` | D-1007 |
| KDF | HKDF-SHA256 | D-1007 |
| AEAD | AES-256-GCM | D-1007 |

- The suite MUST be the same in the keyring and in every worker. A worker opens a seal only with this suite.

### 6.6 SealGitHubAppToken gets an installation token and seals it for one job

The keyring holds the key of a GitHub App. A worker receives only a token for one installation, its repositories, and one permission (D-1018).

```text
core ── SealGitHubAppToken(ciphertext, App ID, installation, repositories, permission, job key) ──► keyring
keyring: decrypt the App key ── sign a JWT, RS256 ── POST api.github.com/app/installations/{id}/access_tokens
keyring ◄── token, expires_at ── GitHub
core ◄── sealed token, expires_at
```

- `SealGitHubAppToken` MUST decrypt `ciphertext` with the key and the context, as `Decrypt` does.
- It MUST sign a JWT with RS256 and the App key. `iat` MUST lie 60 s in the past, `exp` 60 s in the future, and `iss` MUST hold the App ID.
- It MUST call `POST https://api.github.com/app/installations/{installation_id}/access_tokens` with `Authorization: Bearer <JWT>`.
- The call MUST send `Accept: application/vnd.github+json` and a fixed `X-GitHub-Api-Version` of the GitHub REST API.
- The body MUST name `repositories` and exactly one permission: `{"contents": "read"}` or `{"packages": "read"}`.
- The call MUST time out after 4 s (D-1034), refuse a redirect, and verify TLS against the roots of the system.
- The keyring MUST seal the token as `SealForWorker` does, and return the seal with `expires_at`.
- It MUST NOT cache a token. Every call gets a new token, which GitHub limits to 1 h.
- It MUST NOT return, log, or put into an error the App key, the JWT, or the token. A GitHub answer body MUST stay out of errors.
- This call is the only one that leaves the process of the core. The keyring reaches no host but `api.github.com`.
- Tests MAY point the call at another address and CA through an option of `keyring.ComponentWith` (D-1022). No configuration key sets them.

GitHub documents the call in "Create an installation access token for an app" (REST API, Apps).
The JWT follows "Generating a JSON Web Token (JWT) for a GitHub App".

## 7. The core stores the wrapped keys and passes one with each call

```sql
-- controlplane/core/migrations/00010_keyring_create_tables.sql
CREATE TABLE keyring.key (
    id              uuid PRIMARY KEY DEFAULT uuidv7(),
    key_id          text NOT NULL UNIQUE,
    purpose         text NOT NULL,
    organisation_id uuid REFERENCES organisation.organisation (id),
    algorithm       text NOT NULL,
    kek_id          text NOT NULL,
    wrapped_key     bytea NOT NULL,
    public_key      bytea,
    created_at      timestamptz NOT NULL DEFAULT now(),
    updated_at      timestamptz NOT NULL DEFAULT now(),
    UNIQUE NULLS NOT DISTINCT (purpose, organisation_id)
);
```

- Only `konfidence.cloud/controlplane/core/internal/keyring` MUST write the table `keyring.key` (D-766).
- A row never changes, so the table has no `version` (database spec §7).
- `purpose` and `algorithm` MUST hold the texts of section 5.4.
- The core MUST reach the keyring only through `CoreEnv.Dial("keyring")`, outside every transaction (D-300).
- Every call of the core to the keyring MUST go through the package `keyring` of the core, which fills `key`.
- Until the start steps of section 7.1 passed, that package MUST refuse every other call with `unavailable`.
  A replica with a wrong KEK then stores no key.
- A call to the keyring MUST carry a deadline of 5 s, and the core MUST NOT retry it (D-557).
- The package MUST offer the public keys of a scope from the table. The core never asks the keyring for them (D-768).
- It MUST return an empty list for a scope without a key.

### 7.1 The start of the core unlocks the keyring

The core MUST run these steps at each start, before it turns ready:

1. Read every key of the installation from the table, and whether an account exists.
2. Call `Unlock` with both.
3. Store the keys of `imported` in one transaction, each with its creation time.
   Store none of them when the table refuses one (D-767).
4. Create each missing key of the installation that section 4 creates at a start, through `CreateKey`.
   Store these keys in one transaction, and store none of them when the table refuses one.
   Never create a pepper while an account exists. The start fails instead.
5. Read the keys of the installation again, and call `Unlock` with them.

- A failed step MUST stop the start. The error MUST name the reason that the keyring gave.
- A failed `Unlock` MUST leave the table as it was.
- After step 3 stored a key, the core MUST log `keyring file imported` at WARN with the attribute `keys`, the count.
  The operator keeps the key file until the next minor version (D-732).
- Step 5 MUST run at every start. It stops a replica whose KEK differs from the KEK of the replica that stored the keys first.
- The table refuses a key in step 4 when another replica stored that purpose first. The replica then stores nothing and goes on with step 5.
  The keys of the installation therefore never mix two KEKs.

### 7.2 The core creates a key through one insert that only one replica wins

- For a scope without a key, the core MUST call `CreateKey`, and insert the answer with `ON CONFLICT DO NOTHING`.
- It MUST then read the row of the purpose and the scope, and use only that row.
- Two replicas that create a key of one scope at the same time therefore end with one key (D-766).
- The replica whose row the table took MUST log `keyring key created` at WARN, with the attributes `purpose` and `key_id` (D-740, D-769).
  `purpose` holds the text of section 5.4, such as `login-address` (D-689).
- The core MUST NOT log a wrapped key.

### 7.3 The core forwards four calls for the issuer

- The core MUST serve `KeyringService` on the internal port and forward `Sign`, `Hmac`, `Encrypt`, and `Decrypt`, after the access table.
- The table MUST allow these four calls to `issuer`. It allows `Unlock`, `CreateKey`, `HmacWithSecret`, `VerifyWithSecret`, `SealForWorker`, and `SealGitHubAppToken` to nobody.
- The forwarder MUST answer `invalid_argument` to a request of a component that carries `key` (D-771).
- The forwarder MUST fill `key` from the table: the key of the purpose and the scope, or the key of `key_id`.
- `Hmac` or `Decrypt` with a `key_id` that the purpose does not have MUST answer `not_found`, before any call to the keyring.
- The forwarder MUST pass `Hmac` on only for `PEPPER` and `RECOVERY_CODE`. It answers `invalid_argument` for `LOGIN_ADDRESS`.
- The forwarder MUST pass `Encrypt` and `Decrypt` on only for `AUTHENTICATOR`, and only without an `organisation_id`.
- The core MUST compute the hash of a login address itself (login spec §4.2).
- An `organisation_id` that is no public ID MUST answer `invalid_argument`, before any lookup.
- A `Sign` for an organisation that does not exist MUST end in `not_found`, and MUST create no key.
- An error of the keyring MUST reach the issuer through `apierror.Forward` (login spec §4.1).

## 8. Conformance is tested through the calls and through two replicas

Component tests run the keyring in `runtimetest` with a KEK file in a temporary folder. A test MUST never touch the home folder of a person.
A component test plays the core: it keeps the wrapped keys that `CreateKey` and `Unlock` return, and passes them back.

| Outcome | Test |
| --- | --- |
| the first start creates the KEK | start without a KEK file, call `Unlock` without keys, expect a file with the mode `0600`, the WARN line, and a signature that the returned public key verifies |
| an operator finds the KEK at the documented place | start with an empty `kek.file` and a temporary `XDG_CONFIG_HOME`, unlock, expect `konfidence/keyring.kek` there |
| a restart keeps the keys | create keys, sign, and compute a MAC. Restart with the same KEK file. Expect the old signature to verify and the MAC to be the same |
| two keyrings share one KEK | start two keyrings on one KEK file, create a key at the first, expect the second to sign with it |
| an organisation cannot pass as another one | sign for two organisations, expect each signature to fail with the public key of the other |
| a key that moved to another organisation signs nothing | create a key for one organisation, sign with it for another, expect `failed_precondition` |
| a token key signs no statement | sign a statement with a `TOKEN` key. Expect `invalid_argument` with the purpose `TOKEN`, and `failed_precondition` with the purpose `STATEMENT` |
| a database without its KEK is useless | create keys, restart with another KEK, expect `Unlock` and `Sign` to fail, and the error of `Unlock` to name both KEK IDs |
| a missing KEK stops the start and creates nothing | start without a KEK file, call `Unlock` with stored keys, expect an error and no KEK file |
| a doubtful KEK file stops the start and stays as it is | start with broken content, and with a file that others can read, expect an error that names the path, and the same bytes |
| an installation of version 0.2.0 keeps its keys | unlock with a key file, expect the same key IDs. Expect the MAC, the signature, and the plaintext that the keys of the file give. Expect the same bytes in the key file |
| a replica without the key file never replaces the pepper | unlock without keys and without a key file while accounts exist, expect an error and no KEK file |
| a broken key file stops the upgrade | unlock with a key file without a pepper, expect an error that names the path, and no KEK file |
| a secret of one account is useless for another | encrypt with one context, decrypt with another, expect `invalid_argument` |
| the keyring signs a webhook without showing the secret | encrypt a secret, call `HmacWithSecret`, expect the HMAC-SHA-256 that the secret gives |
| a right webhook signature passes, and a wrong one fails | call `VerifyWithSecret` with the right MAC and with a wrong one, expect `matches` only for the right one |
| a webhook secret of one organisation signs nothing for another | call `HmacWithSecret` with the key and the ciphertext of another organisation, expect `failed_precondition` |
| a replaced public key signs nothing | create a signing key, call `Sign` and `Unlock` with the public key of another key, expect `failed_precondition` |
| a key file with two peppers stops the upgrade | unlock with a key file that holds two pepper keys, expect an error that names the path, and no KEK file |
| a keyring with a KEK file starts without a home folder | start with a set `kek.file`, an empty `file`, and neither `HOME` nor `XDG_CONFIG_HOME`. Expect a start and a signature |
| a GitHub App key and a registry token fit | encrypt 8 KiB with `GIT_CREDENTIAL` and with `REGISTRY_CREDENTIAL`, expect a ciphertext. Encrypt 8 KiB and one byte, expect `invalid_argument` |
| a Git secret and a registry token never come back | encrypt with each purpose, call `Decrypt` with the ciphertext, expect `invalid_argument` |
| a sealed token opens only for its job | seal a registry token. Open it with the job key and `info`, expect the token. Open it with another key or another `info`, expect a failure |
| a token of one organisation seals nothing for another | call `SealForWorker` with the key of another organisation, expect `failed_precondition` |
| a worker gets an App token only for its repositories | seal a token against a fake GitHub API. Expect one request with a valid RS256 JWT, the repositories, and one permission. Open the seal with the job key, expect the token |
| a refused App shows its cause | let the fake GitHub API answer `401`, expect `failed_precondition` with `GITHUB_REFUSED` and no answer body in the error |
| the log holds no key | start, unlock, create, sign, compute both MACs, and encrypt. Expect no KEK, no key, no wrapped key, no secret, and no plaintext in the log |

The tests of the core run a test keyring that answers as section 6 states (layout spec).

| Outcome | Test |
| --- | --- |
| the issuer gets a signature through the core | call `Sign` as the issuer for an existing organisation, expect a signature |
| an unknown organisation gets no key | call `Sign` as the issuer for an unknown organisation, expect `not_found`, and no key of it afterwards |
| two first signatures of an organisation end with one key | call `Sign` as the issuer for a new organisation 8 times at once, expect one key ID in every answer |
| a replica without the key file stops while accounts exist | finish the setup, stop, delete the stored keys, and start. Expect an exit that names the reason, and no stored key |
| the issuer cannot bring a key of its own | call `Sign` as the issuer with a `key`, expect `invalid_argument` |
| a component cannot create a key, call `Unlock`, or seal a secret | call `Unlock`, `CreateKey`, `HmacWithSecret`, `VerifyWithSecret`, `SealForWorker`, and `SealGitHubAppToken` as the issuer, expect `permission_denied` |
| an installation with many organisations starts | sign for 40 organisations, restart, expect a ready core |
| the core signs nothing before its start passed | hold `Unlock` of the test keyring, call `Sign` as the issuer, expect `unavailable` and no stored key |
| a missing pepper is never replaced while accounts exist | finish the setup, stop, delete the stored pepper, and start. Expect an exit, and no new pepper |
| a component that signs nothing gets no signature | call `Sign` on the internal port as `builder`, expect `permission_denied` |

The tests of `cmd/konfidence` start `konfidence run all` as two processes on one database, with the real keyring.

| Outcome | Test |
| --- | --- |
| a token that one replica signs verifies at the other | call `Sign` as the issuer at both replicas, expect one key ID, and both signatures to verify with the stored public key |
| a password that one replica hashed passes at the other | compute the `PEPPER` MAC of one value as the issuer at both replicas, expect the same MAC and key ID |
| two replicas that sign first at the same time end with one key | start both replicas, call `Sign` for the installation at both at once, expect one stored key that verifies both signatures |
| an upgraded installation keeps passwords, recovery codes, and authenticators | start on an empty database with a key file. Expect the stored key IDs of the file. Expect the MACs of the pepper and the recovery code key of the file. Expect `Decrypt` to return a secret that the authenticator key of the file encrypted. Expect the creation times of the file in `keyring.key` |
| a wrong or missing KEK stops the start and changes nothing | start once, stop, then start with another KEK and without one. Expect an exit that names both KEK IDs, or the path of the missing file. Expect the same rows in `keyring.key` |
| the printed defaults name no folder of a person | run `config defaults`, expect `keyring` with an empty `kek.file` and an empty `file` |

## 9. The keyring changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Back up an installation | yes | Copy the database and the KEK file (D-731). |
| Run a second replica | yes | Give every replica the same KEK file, such as one Secret with a mode that excludes others, like `0440`. |
| Upgrade from version 0.2.0 | no | Stop the keyring of version 0.2.0. Start one replica that reads the key file. Start the others with its KEK file. Keep the key file until the next minor version. |
| Move the KEK file | no | Stop every replica, copy the file with its mode, change `keyring.kek.file`, and start them. |
| Add a purpose or a payload type | yes | Change sections 4, 5.4, and 6 and the code in one commit. |
| Go back to version 0.2.0 | no | The key file lacks every key that the database got later. Restore the backup from before the upgrade. |
| Change the wrapping | no | Use a new first line of the additional data, and read the old one for one minor version. |

## 10. Version 0.6.0 does not cover these cases

- The caller of `WEBHOOK_SECRET`, `HmacWithSecret`, and `VerifyWithSecret` in the core, and their rows of the access table.
  The slice of webhook endpoints and the scanner add them (notifier spec §12, scanner spec §8).
- The caller of `SealGitHubAppToken` for the `ghcr.io` fallback. M2d adds it (registry entry spec §8).
- GitHub Enterprise Server, whose API lives at another address.
- A KEK in a KMS (D-736).
- The rotation of a key and of the KEK (D-733). Each row already names its KEK, so a second KEK can follow.
- Keys of a project (D-737), and ES256 for the purpose `OIDC` (D-738).
- Removing the keys of a deleted organisation (D-739).
- The payload type of the bridge token. The slice that issues it adds its row.
- Helm values for the Secret of the KEK.
- The audit log of key changes (Q-398).
- A check of a public key by a verifier. A verifier trusts the public key of the table.
  A replaced public key shows only at the next `Sign` or `Unlock` of its key.
