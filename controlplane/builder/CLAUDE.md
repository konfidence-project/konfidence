# controlplane/builder

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- The worker fetches, pins, and uploads. The renderer runs Helm and has no credentials, no network, and no files.
- Hand a chart to the renderer as an archive through stdin, never as a path. Treat its output as untrusted.
- Never run the `helm` command, and never use a best-effort sandbox mode. Refuse to start without the sandbox.
- Only `task dev` sets `sandbox.mode: off`.
- Pin every image by digest and copy every platform. The digest of an OCM component wins.
- The release hash covers the chart, the source values, the image digests, and the Kubernetes version. It never covers commit IDs or values of Konfidence.
- Give up at once on an error that cannot pass, with a public message that names the cause.
- Send a credential only to its own host. Refuse loopback and link-local addresses.
