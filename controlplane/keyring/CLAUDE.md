# controlplane/keyring

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Only the core calls the keyring. The keyring calls nothing.
- Never return, log, or put into an error a private key, a seed, or a symmetric key.
- Each purpose and each organisation has its own key. The pepper, the login address key, the recovery code key, and the authenticator key exist once per installation.
- A new key reaches the disk before the first signature with it.
- One file holds every key: `keyring.file`, or `konfidence/keyring.json` in the XDG config home.
- The first start creates the file with the mode `0600`. Never change or replace a file that is broken or open to others.
- One process owns a key file and locks it. Write through a new file and a rename.
- `Sign` covers the DSSE encoding, and only the payload types of its purpose.
- The start adds missing keys of new purposes to an existing file. A missing pepper stops it.
- `Encrypt` binds a ciphertext to its context, such as an account ID.
- Tests set `keyring.file` or `XDG_CONFIG_HOME` to a temporary folder, never the home folder.
