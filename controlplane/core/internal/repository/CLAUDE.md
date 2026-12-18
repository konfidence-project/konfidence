# controlplane/core/internal/repository

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `repository` owns the repositories of a project and their credentials, in the schema `repository`.
- A repository lives on `github.com`. Store the canonical URL, and keep one row per URL and project (D-520).
- `CreateRepository` returns the existing row for a known URL and changes nothing.
- `CreateCredential` encrypts the secret through the keyring before its transaction. Store only the ciphertext.
- No answer and no log line holds a secret, a ciphertext, a URL, or a credential name.
- A Developer creates repositories and credentials, because the wizard creates them in place (D-825).
- The keyring purpose `GIT_CREDENTIAL` and the ID prefixes `rep_` and `crd_` come first, each as a spec change of its own.
- Test outcomes through the public API, as section 8 lists.
