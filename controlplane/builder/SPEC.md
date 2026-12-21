# Builder specification

**Version:** 0.7.0 · **Status:** draft · **Decisions:** D-032, D-082, D-109, D-122, D-123, D-143, D-148, D-154. Also D-383, D-490, D-491, D-493, D-495 to D-500, D-506 to D-510, D-516, D-524 to D-527, D-530 to D-533, D-553, D-555. Also D-880 to D-887, D-899, D-905. Also D-974, D-977, D-982 to D-991, D-994, D-997 to D-1000, D-1008, D-1014 to D-1016, D-1105
**Implementation plan:** `docs/design/build-plan.md`: phase 6

The builder turns the commits of one build into a bundle: one chart and its images, each pinned by digest.
The signer then signs the bundle, and the release exists.
Engineers and AI agents read this spec before they change a build step, the release hash, or the sandbox.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/builder`.
"The core" means `konfidence.cloud/controlplane/core`. It owns every table that this spec names.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Build | A release row in the state `building` (release spec §2). It carries its release number from its start (D-495). |
| Worker | The process of the builder. It holds credentials and reaches the network. |
| Renderer | The sandboxed child process of the worker. It runs Helm and reaches nothing (D-532). |
| Source values | The values files of the sources, merged. They include no value that a user set in Konfidence. |
| Render values | The source values, then the project values, then the application values (D-493). |
| Pin | An image reference together with the digest that the build found for it. |
| Release manifest | The signed list of the chart and the images of a release (D-383). |

## 3. A build runs eight steps

```text
      worker: credentials, network                     renderer: none of both
 1  read the build from the core
 2  fetch the chart and the values files
 3  hand over the chart ─────────────────────────────► list its dependencies
 4  fetch and pin the dependencies
 5  hand over the chart and the render values ───────► render, list the images
 6  pin every image
 7  report the pins ──► core computes the release hash
        known hash: the build ends and points to that release
 8  claim blobs, upload the missing ones, confirm after each image ──► bundle store
        core commits the result and the signing job ──► signer ──► release exists
```

- A step that fails MUST leave nothing in the core except the failure of the build.
- The builder MUST NOT build a container image (D-499).

## 4. The catalog declares two kinds on two queues

| Kind | Queue | Timeout | Attempts | Priority | Right |
| --- | --- | --- | --- | --- | --- |
| `BuildRelease` | `builds` | 15 min | 10 | Normal | `release.create` |
| `CheckValues` | `value-checks` | 2 min | 3 | Interactive | `values.edit` |

- `BuildRelease` MUST carry only the ID of its release row, and `CheckValues` only the ID of its check.
- The scope of both kinds is the application.
- A build that a person starts MUST have the priority Interactive (D-508).
- Every attempt of a build MUST keep its release number. A failed build leaves a gap (D-495).

```proto
// proto/konfidence/internal/builder/v1/builder_service.proto (D-552, D-553)
// The caller holds the lease of its job (D-258).
service BuilderService {
  rpc GetBuild(GetBuildRequest) returns (GetBuildResponse);       // commits, sources, values, credentials
  rpc GetPullCredentials(GetPullCredentialsRequest) returns (GetPullCredentialsResponse); // references in, sealed tokens out
  rpc ResolveBuild(ResolveBuildRequest) returns (ResolveBuildResponse); // pins in, hash or known release out
  rpc PrepareUpload(PrepareUploadRequest) returns (PrepareUploadResponse); // blobs in, upload links out
  rpc ConfirmUpload(ConfirmUploadRequest) returns (ConfirmUploadResponse); // uploaded digests in, digests to redo out
  rpc AppendLog(AppendLogRequest) returns (AppendLogResponse);             // log bytes by offset in, bytes stored out
  rpc FinishBuild(FinishBuildRequest) returns (FinishBuildResponse);    // digests in, job done, signing job out
}
```

- The registry entry spec §8 defines the messages of `GetPullCredentials` (D-999). Release spec §10 defines `AppendLog`.
- `release` serves `BuilderService` in the core (release spec §7a, D-1016).
- `blob` answers `PrepareUpload` and `ConfirmUpload`, and `registry` answers `GetPullCredentials`.

## 5. A chart comes from Git, OCI, or HTTP

| Source | What the builder fetches |
| --- | --- |
| Git | the configured paths at the commit of the build, with depth 1 |
| OCI | a Helm chart by tag or digest |
| HTTP | a chart from a Helm repository with an `index.yaml`, or a direct link to an archive |
| an OCM component in any of the three | its charts, images, and digests (D-491, D-498) |

- An application MUST have exactly one chart. If a component holds several, the source names one (D-506).
- The worker MUST fetch from Git with the rules of the scanner spec, sections 6 and 9. It fetches the contents of the configured paths only.
- If the commit of the build no longer exists, the build MUST give up. The next scan finds the new tip.
- A configured path that is a pointer to an LFS object MUST fail the build (D-531).
- The worker MUST get each credential from the keyring through the core, for this job only (D-082, D-152).
- It MUST send a credential only to the host that it names, and never across a redirect to another host.
- An OCI pull follows the credential rules of the registries spec §7 (D-984, D-997).
- It MUST refuse loopback and link-local addresses, after it resolved the name and on every redirect.
- It MUST stop a download that exceeds its limit while it runs, not after it.

A descriptor for an OCM component in Git gets built first (D-499):

- The builder MUST accept charts, files, and registry images as inputs.
- It MUST give up on a Docker input, on every other input type, and on a reference to another component. The message names the resource.
- It MUST NOT publish the component, and it does not verify component signatures for now (D-498).

## 6. The worker builds one clean chart archive

- The worker MUST hand a chart to the renderer as one archive, never as a path.
- It MUST reject a symlink that leaves the source, and every entry that is no regular file, folder, or symlink.
- It MUST read a values file only from inside its source.
- If the chart has a `Chart.lock`, the worker MUST use its versions, and fail if it does not match `Chart.yaml` (D-507).
- Otherwise it MUST take the newest version that matches each range, and record the digest.
- A `file://` dependency MUST lie inside the configured paths. Otherwise a change to it would start no build.
- The worker MUST place every dependency into the archive, so that no landscape fetches one.
- The same inputs MUST give an archive with the same digest: sorted entries, fixed times, and fixed owners.

## 7. The renderer sees one chart and nothing else

The worker starts its own binary again as the renderer, once per call.

| Call | Stdin | Stdout |
| --- | --- | --- |
| `inspect` | the chart archive | name, version, and dependencies |
| `render` | the archive, the render values, release name, namespace, Kubernetes version | image references, or an error |

- The renderer MUST use Helm as a Go library, on an archive in memory. It MUST NOT run the `helm` command.
- It MUST render without a cluster connection and with DNS lookups off.
- It MUST include test hooks (D-122), and the Kubernetes version MUST come from the setting of the application (D-524).
- The worker MUST treat every byte of the renderer as untrusted: it limits the size and validates each reference.

### 7.1 The kernel enforces the sandbox

Before it reads its input, the renderer MUST have all of these layers:

| Layer | What it stops |
| --- | --- |
| empty environment, only stdin, stdout, and stderr open | inherited credentials and files |
| Landlock without any allowed path | opening files |
| seccomp | sockets, new programs, new processes, and tracing |
| resource limits | unlimited memory and processor time |
| a kill by the worker at the timeout | endless templates |

- The worker MUST check at its start that the kernel enforces Landlock ABI 3 and seccomp. That needs Linux 6.2 or newer.
- If a layer is missing, the builder MUST refuse to start and name that layer (D-533).
- The implementation MUST NOT use a "best effort" mode of a sandbox library, because it skips a missing layer silently.
- `sandbox.mode: off` MUST turn off Landlock and seccomp only. Every other layer stays on.
- With `off`, the builder MUST log a warning at each start.
- The configuration file of `task dev` MUST set `off`, because the developers use macOS. The Helm chart MUST NOT offer the setting.
- CI MUST run the sandbox tests on Linux with the sandbox on.

Two risks remain:

- A kernel exploit reaches the credentials of the worker. An operator MAY run the pod under gVisor.
- On Kubernetes, one process above the memory limit of the pod can end the whole container. The pod therefore needs memory for `concurrency` times `sandbox.memory`, plus the worker.

## 8. Every image gets a digest

- The renderer MUST take images from the `image` fields of containers, init containers, and image volumes of every rendered resource (D-509).
- An image anywhere else, such as in an argument, is the responsibility of the landscape operator.
- The worker MUST resolve each reference to the digest of its index or manifest, on every build (D-497).
- If an OCM component pins the same reference, the digest of the component MUST win (D-500).
- The build MUST fail when it cannot read an image (D-123).
- The worker MUST copy every platform of an image (D-510). Removing one would change the digest.
- With the image mode `source` of the project, the worker MUST pin the image and MUST NOT copy it (D-154, D-988).

## 9. The release hash covers content, never commit IDs

The release hash is the SHA-256 over one canonical list:

| Entry | Content |
| --- | --- |
| chart | the digest of the archive of section 6, with its dependencies |
| source values | the SHA-256 of the merged source values |
| images | each reference with its digest, sorted |
| settings | the Kubernetes version of the render |
| image mode | `copy` or `source`, as the build used it (project spec, D-988, D-1008) |

- The core MUST compute the hash from the report of the builder.
- The worker MUST report the image mode that `GetBuild` gave it. The build record keeps it, so the signer recomputes the same hash.
- A switch of the image mode gives a new release at the next build, also for unchanged content (D-1008).
- The switch itself starts no build. It counts from the next build on (project spec).
- The core MUST match the hash as release spec §6 states (D-991).
- A released match with its bundle ends the build, and its commits join that release.
- A match on a row in `building` or `signing` fails the attempt with `aborted`. The jobs backoff retries it.
- A release without its bundle never matches. A revert to old content builds a new release.
- The hash MUST NOT cover commit IDs. Two commits with the same content give one release (D-502).
- The hash MUST NOT cover values that a user set in Konfidence. Only their effect on images counts (D-511).
- The core MUST store the commits as commit rows of the release (release spec §4, D-977).
- The UI then shows where a release came from.

## 10. The signer ends the build

- The worker MUST upload the chart and every blob of each image to the bundle store (blob spec §7).
- `PrepareUpload` MUST return a link only for blobs that the organisation lacks. The worker skips the rest (D-149).
- It MUST store the source values as a blob too. The core merges them with the values of Konfidence for each landscape (D-144).
- The worker MUST call `ConfirmUpload` after each image, the chart, and the source values (blob spec §8.1, D-1000).
- It MUST claim, upload, and confirm again each digest that `ConfirmUpload` returns in `retry`.
- A later attempt of the build MUST NOT upload a blob that an earlier attempt confirmed. `PrepareUpload` answers `live` for it.
- `FinishBuild` MUST link the confirmed blobs as blob spec §8.2 states. It checks no object in the bucket.
- It MUST store the build record and move the release row to `signing` (release spec §6).
- The worker MUST report the bytes of the chart and of each image, and the platform count of each image.
  The build record keeps them for the release page (D-1105). An image from its source counts its manifests too.
- The same transaction MUST complete `BuildRelease` and enqueue the signing job (D-555).
- The ack that the jobs library sends after `FinishBuild` MUST succeed without a change (jobs spec).
- The signer MUST read the chart and the source values through download links, and recompute their digests (D-884).
- It MUST recompute the release hash, and then compose and sign the release manifest (signer spec §9, D-905).
- The signer signs the release manifest with the manifest key (D-383). No key signs the chart itself (D-899).
- The release exists once the core has stored the signature of the manifest. Only then MUST the core send "bundle done" (D-528).

## 11. A values rollout asks the builder about images

- `CheckValues` MUST render each affected release with the new render values, from the chart in the store (D-516).
- It MUST compare image references with the release manifest. It MUST NOT resolve digests, because a moved tag is no effect of the edit.
- A new reference MUST stop the values rollout, and the UI asks for a new release.
- An image that disappears from the render MUST NOT stop it.

## 12. Only errors that can pass are retried

| Retry | Give up at once |
| --- | --- |
| network error | the chart does not load or render |
| timeout of an outside system | the image, chart, or commit does not exist |
| rate limit of a registry | an outside system denies access |
| the store or the core is not available | a limit of section 13 is exceeded, also by the renderer |

- A give-up MUST carry a public message that names the source, chart, or image and the next step (D-267).
- An error message of Helm MAY reach the UI. It comes from the renderer, which holds no secret. The worker cuts it at the limit of the jobs spec.

## 12a. The worker sends a redacted log of each attempt

- The worker MUST send the log of each attempt through `AppendLog` (release spec §10, D-1015).
- It MUST send a batch every 2 s, or as soon as 64 KiB wait, whichever comes first.
- It MUST send its last batch before it reports the outcome or calls the finishing method.
- On `failed_precondition`, it MUST resend from the offset that `received` names.
- Before a batch leaves, the worker MUST replace every credential that it holds with `[redacted]`.
- That covers the Git credential, each registry token, and each token that a registry issued for a pull.
- It MUST replace each one raw, and in base64, base64url, and URL encoding.
- It MUST redact before it cuts batches, so a credential never splits across two batches.
- It MUST NOT log a header, and it MUST NOT log a URL that carries a credential (D-1015).
- The output of the renderer MUST pass the same redaction. Helm errors may quote values.
- The core MUST NOT redact. It never holds the plain credentials (D-1015).

## 13. Every limit is a setting

| Setting in the section `builder` | Default | Source |
| --- | --- | --- |
| `limits.repositorySize` | 500 MB | D-530 |
| `limits.pathSize` | 10 MB | D-530 |
| `limits.chartSize` | 20 MiB | D-530 |
| `limits.imageSize`, all platforms together | 10 GiB | D-530 |
| `limits.fetchTimeout` | 60 s | D-530 |
| `concurrency` | 4 builds per process | proposal |
| `sandbox.memory` | 1 GiB | proposal |
| `sandbox.timeout` | 60 s | proposal |
| `sandbox.outputSize` | 32 MiB | proposal |
| `sandbox.mode` | `enforce` | D-533 |

- A proposal MUST be checked against real charts before the first release.
- `registries.privateHosts` and `registries.mirrors` live in the section `builder` too (registries spec §5, D-983).

## 14. Conformance is tested through outcomes

Each test guards an outcome that a user or an operator notices (TC-39).

| Test | Outcome |
| --- | --- |
| build the Grafana sample chart | the release lists its four images, including the one of the test hook |
| build two commits with the same content | one release exists |
| rebuild after the tag `latest` moved | a new release exists with the new digest |
| build twice without any change | the second build points to the first release |
| two builds run, and the older commit finishes last | the older commit keeps the lower number |
| a chart without `Chart.lock` and with a range | the bundle holds the newest match, and the release names its digest |
| an image does not exist | the build ends after one attempt, and the message names the image |
| a registry echoes the token of the pull in its error | the log of the attempt shows `[redacted]` in its place |
| a registry answers with a rate limit | the build succeeds on a later attempt |
| a build fails after it uploaded half its images | the next attempt uploads only the other half |
| an OCM component pins an image whose tag moved | the release uses the digest of the component |
| an OCM descriptor with a Docker input | the build ends, and the message names the resource |
| a chart with a symlink to a file of the builder | the build ends, and the content of that file appears nowhere |
| a template that never ends | the build ends at the timeout, and a build beside it succeeds |
| a template that fills the memory | the build ends at the limit, and a build beside it succeeds |
| the renderer tries to open a file or a socket | the kernel denies both |
| start the builder on a kernel without Landlock | it exits and names the missing layer |
| an application value adds a new image to a running release | the values rollout stops and asks for a new release |

## 15. The builder changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| update the Helm library | yes | Run the sample charts first. A changed image list gives a new release. |
| change the archive format or the entries of the hash | no | Version the hash. The next build of every application then gives a new release, also for unchanged content. Existing releases keep their stored hash and their signature. Nothing signs them again. |
| accept one more OCM input type | yes | Add it to section 5 with a test. |
| tighten the seccomp filter | yes | Run the sandbox tests on every supported kernel. |

- The image mode joins the hash before the first builder of M2c (D-1008). No stored hash lacks it, so 0.5.0 needs no hash version.

## 16. Version 0.7.0 does not cover these cases


- The check of OCM component signatures (D-498).
- References between OCM components (D-499).
- Whether an older build that finishes last starts an automatic promotion. The promoter spec decides that.
- A pod per build, or a limit of memory per build through cgroups.
- The format of chart and image blobs in the bundle store.
- How the worker checks commit signatures, and which keys it reads (D-756, D-761). `FinishBuild` writes the mark (D-990).
