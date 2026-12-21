# controlplane/keyring

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Only the core calls the keyring. The keyring opens no database connection. It calls only `api.github.com`, for `SealGitHubAppToken`.
- Never return or log the KEK, a private key, a seed, a symmetric key, or a decrypted secret. Keep them out of errors.
- Each purpose and each organisation has its own key. The pepper, the login address key, the recovery code key, and the authenticator key exist once per installation.
- One file holds the KEK: `keyring.kek.file`, or `konfidence/keyring.kek` in the XDG config home. Every other key lives wrapped in the table `keyring.key` of the core.
- The keyring creates the KEK only in `Unlock`, and only for a database without keys. Never replace a KEK file.
- A KEK file with broken content, or one that others can read, stops the start. Several keyrings may read one KEK file, and none locks it.
- A wrapped key works only for the purpose, the scope, and the key ID of its wrapping.
- Every call but `Unlock` and `CreateKey` takes its key from the request. `CreateKey` keeps no state.
- `Unlock` returns the keys of the key file of version 0.2.0 once. Only read that file.
- `Sign` covers the DSSE encoding, and only the payload types of its purpose.
- `Encrypt` binds a ciphertext to its context, such as an account ID.
- A Git credential key and a registry credential key exist once per organisation. `Encrypt` takes up to 8 KiB for them, and `Decrypt` never serves them.
- `SealForWorker` decrypts a Git or registry secret and seals it with HPKE to the job key of a worker. The core never holds the secret.
- `SealGitHubAppToken` signs a 60 s JWT with the App key and gets an installation token. The token covers named repositories and one read permission.
- It seals the token like `SealForWorker`, and caches nothing.
- The HPKE suite is ML-KEM-768 plus X25519, HKDF-SHA256, and AES-256-GCM.
- `HmacWithSecret` computes a MAC with a decrypted secret, and `VerifyWithSecret` compares one. Neither returns the secret.
- `Sign` and `Unlock` refuse a key whose stored public key differs from its own.
- Tests set `keyring.kek.file`, `keyring.file`, or `XDG_CONFIG_HOME` to a temporary folder, never the home folder.
