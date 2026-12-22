# controlplane/builder

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- The worker fetches, pins, and uploads. The renderer runs Helm and has no credentials, no network, and no files.
- Hand a chart to the renderer as an archive through stdin, never as a path. Treat its output as untrusted.
- Never run the `helm` command, and never use a sandbox mode that skips a missing layer. Refuse to start without the sandbox.
- Only `task dev` sets `sandbox.mode: off`.
- Pin every image by digest and copy every platform. The digest of an OCM component wins.
- The release hash covers the chart, the source values, the image digests, the Kubernetes version, and the image mode. It never covers commit IDs or values of Konfidence.
- Confirm the blobs after each image, the chart, and the source values. A retry skips every confirmed blob.
- Send the log of each attempt through `AppendLog` every 2 s or 64 KiB. Redact every credential, raw and encoded, before a batch leaves.
- `release` serves `BuilderService`. `blob` answers the uploads, and `registry` answers `GetPullCredentials`.
- Give up at once on an error that cannot pass, with a public message that names the cause.
- Send a credential only to the hosts its pattern matches, never across a redirect (registries spec §7). Refuse loopback and link-local addresses.
- Ask `GetPullCredentials` only for the references of the build. The image mode `source` pins an image and never copies it.
