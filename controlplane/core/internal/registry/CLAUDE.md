# controlplane/core/internal/registry

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `registry` owns `registry.entry` and `RegistryEntryService`. It exports nothing.
- An entry holds a pattern, a username, and a token. The keyring encrypts the token under `REGISTRY_CREDENTIAL`, before the transaction.
- Never return, log, or store a plaintext token. Log IDs only. Never log a pattern or a username.
- `project.read` lists entries, and `project.edit` creates, updates, and deletes them. A project holds at most 50.
- A pattern is a host, an optional leading `*.` label, an optional port, and an optional path. Store it in lowercase, with Docker Hub as `docker.io`.
- The longest match wins: more path segments first, then an exact host over `*.`. A `*` stands for one label.
- A `ghcr.io` entry refuses a `github_pat_` token. A move of the pattern to `ghcr.io` needs a new token.
- `GetPullCredentials` takes the lease of a `BuildRelease` job and seals only matched tokens to the job key.
- Without a match, `ghcr.io` uses a classic token or the App of the chart repository. Everything else pulls without a credential.
- A denied pull with a credential never retries without one.
- Test outcomes through the public API and the builder service, as section 10 lists.
