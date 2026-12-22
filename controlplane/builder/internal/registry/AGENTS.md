# controlplane/builder/internal/registry

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- The rules cover images, `oci://` chart dependencies, and OCM images.
- Parse a reference by the standard grammar: `nginx` means `docker.io/library/nginx`. Refuse `localhost`.
- Call `GetPullCredentials` before the pulls of steps 4 and 6, with one job key pair per job.
- A reference with a credential goes to its source. Without one, it goes to the mirror of its host, else to its source.
- Send a credential only to hosts its pattern matches, and to the login host of its entry. `docker.io` covers `auth.docker.io`. Never send it across a redirect.
- After a denial with a credential, never try again without one.
- HTTPS only. Check every address after the lookup and on every redirect. Private addresses need `builder.registries.privateHosts`.
- Resolve the digest on every build. Mode `copy` copies every platform, and mode `source` pins only.
- Read manifests again on every attempt, and stream only the blobs that the store lacks.
- A denial ends the build with "does not exist or needs a credential" and the next step. A 429 fails the attempt and names the reset time.
- Keep tokens in memory only. Never log a token or a username.
