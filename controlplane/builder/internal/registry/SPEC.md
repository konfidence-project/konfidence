# Registries specification

**Version:** 0.2.0 · **Status:** draft · **Decisions:** D-123, D-154, D-363, D-364, D-497, D-510, D-526, D-735. Also D-982 to D-989, D-997 to D-1000, D-1005, D-1006
**Implementation plan:** none yet

The worker pulls images and charts from source registries. This spec decides where each pull goes, and with which credential.
Engineers and AI agents read it before they change a pull, a mirror, a private host, or a retry.
The package `konfidence.cloud/controlplane/builder/internal/registry` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/builder/internal/registry`.
"The worker" means the process of the builder (builder spec §2).
"The entry spec" means the [registry entry spec](../../../core/internal/registry/SPEC.md) of the core.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Source registry | An OCI registry that the builder pulls images and charts from (D-989). |
| Pull | Every request of the worker for one reference: the digest, the manifests, and the blobs. |
| Host | The registry part of a reference, read by the grammar of D-985. |
| Docker Hub host set | `docker.io`, `index.docker.io`, `registry-1.docker.io`, and `auth.docker.io`, which count as one host (D-997). |
| Login host | The host of the `realm` that a registry names in its `WWW-Authenticate` answer. An entry MAY name it (D-1006). |
| Mirror | A host that serves the pulls of another host, without a credential (D-983). |
| Private host | A host on a private address that the configuration file lets the worker reach (D-983). |
| Pull credential | A username and a sealed token from `GetPullCredentials` (entry spec §8). |

## 3. Each reference goes to its source or to a mirror

```text
reference ── grammar of D-985 ──► host, path
   │
   ├─ GetPullCredentials(references, public job key) ──► core ──► credential or none
   │
   ├─ credential ────────────► source host, with the credential ──────────────┐
   ├─ none, and a mirror ────► mirror host, without a credential ─────────────┤
   └─ none, and no mirror ───► source host, without a credential ─────────────┤
                                                                              ▼
   address check ─► resolve the digest ─► mode copy: manifests, missing blobs ─► bundle store
                                       └► mode source: pin only
```

- The rules MUST hold for images, `oci://` chart dependencies, and the images of an OCM component (D-982).
- The worker MUST call `GetPullCredentials` before the pulls of step 4 and of step 6 of builder spec §3 (D-999).
- The worker MUST create one job key pair per job, and use it for both calls (D-735).
- A reference with a credential MUST go to its source host, also when a mirror exists for it (D-999).
- A reference without a credential MUST go to the mirror of its host, when one exists.
- The release manifest MUST keep the reference as the chart names it, also after a mirror served it (D-983).

## 4. A reference reads by the standard grammar

- The worker MUST parse a reference by the grammar of the OCI distribution reference (D-985).
- A first segment without a `.` or a `:` MUST mean Docker Hub, so `nginx` reads `docker.io/library/nginx`.
- The hosts of the Docker Hub host set MUST count as one host.
- The worker MUST refuse the host `localhost`. The message names the reference.
- A reference that does not parse MUST end the build. The message names the reference and the chart.

## 5. The configuration file holds private hosts and mirrors

```yaml
builder:
  registries:
    privateHosts:
      - host: registry.internal:5000     # host and optional port, as in a reference
        caFile: /etc/konfidence/registry-ca.pem   # optional, PEM
    mirrors:
      - host: docker.io                  # the host of the reference
        mirror: mirror.internal          # host and optional port
```

| Setting in the section `builder` | Default | Source |
| --- | --- | --- |
| `registries.privateHosts` | empty | D-983 |
| `registries.mirrors` | empty | D-983 |

- No list MUST limit the public hosts. The worker pulls from every public host (D-983).
- `caFile` MUST add its certificates to the system roots for that host only.
- A missing or unreadable `caFile` MUST stop the start. The error names the key and the path.
- A mirror MUST replace the host and keep the path of the reference.
- A mirror on a private address MUST also appear in `privateHosts`.
- `mirrors` MUST hold each host once. `docker.io` stands for the whole Docker Hub host set.
- `konfidence config validate` MUST refuse a host with a scheme, a path, or `localhost`.

## 6. Every connection passes the address check

- The worker MUST use HTTPS for every pull.
- It MUST check every address after it resolved the name, and again on every redirect.
- It MUST refuse a loopback, a link-local, an unspecified, or a multicast address, for every host (builder spec §5).
- It MUST refuse a private address unless the host is a private host. Private means the ranges of the table.

| Range | Source |
| --- | --- |
| `10.0.0.0/8`, `172.16.0.0/12`, `192.168.0.0/16` | RFC 1918 |
| `100.64.0.0/10` | RFC 6598 |
| `fc00::/7` | RFC 4193 |

- A refused address MUST end the build. The message names the host and says that the configuration file lacks it.
- The worker MUST NOT name the resolved address in a public message.

## 7. A credential reaches only the hosts of its pattern

- The worker MUST send a credential only to a host that its pattern matches (entry spec §6, D-984).
- A credential of `docker.io` MAY reach every host of the Docker Hub host set, `auth.docker.io` included (D-997).
- A credential MUST reach a login host only when its pattern matches it, or its entry names it (D-1006).
- Otherwise the pull MUST end with a message that names the login host and the pattern.
- The worker MUST follow a redirect, such as a blob link to a CDN, without the credential.
- A redirect to the host of the credential MUST also go without it.
- After a denial with a credential, the worker MUST NOT try again without one (D-984).
- The worker MUST keep the opened token in memory only. It never writes the token to disk, a log, or an error.

## 8. Each pull resolves a digest, then copies or pins

- The worker MUST resolve each reference to the digest of its index or manifest on every build (D-497).
- With the project setting `images: copy`, the worker MUST copy every platform of the image (D-510, D-988).
- With `images: source`, the worker MUST pin the image and MUST NOT copy it (D-154, D-988).
- Resume MUST cover whole blobs, and every attempt MUST read the index, the manifests, and the configs again (D-1000).
- The worker MUST download only the blobs that the store lacks.
  `ConfirmUpload` sets them live after each image (builder spec 0.3.0 §10, blob spec 0.2.0 §8).
- The worker MUST stream a blob from the registry into its upload link, without a copy on disk.
- The upload MUST carry the digest of the blob as its signed checksum. The bucket refuses a body that differs.
- A resumed attempt MUST start a blob from its first byte. No attempt resumes inside a blob (D-1000).
- In mode `source`, a landscape pulls the image with its own pull secret (D-363, D-364). The bridge pulls nothing from a source registry.

## 9. A denial ends the build, and a rate limit ends the attempt

| Answer of the registry | Outcome |
| --- | --- |
| 401, 403, or 404 for the index or the manifest | the build ends at once (D-526, D-987) |
| 429 | the attempt fails, and the jobs backoff retries it (D-986) |
| 5xx, a timeout, or a network error | the attempt fails, and the jobs backoff retries it (D-526) |

A denial MUST name both causes: "does not exist or needs a credential" (D-987). The next step depends on the credential:

| Credential of the pull | Next step in the message |
| --- | --- |
| none | Add a registry entry for the host on Project settings › Registries. |
| a registry entry | Check the token of the entry with its pattern. |
| the GitHub fallback | Give the classic token of the chart repository the scope `read:packages`, or add an entry for `ghcr.io`. |

- A message MUST name the reference and the host. It MUST NOT name the token or the username.
- A 429 MUST fail the attempt with a message that names the host and the reset time (D-986).
- The reset time MUST come from `Retry-After`. Without that header, the message says that the reset time is unknown.
- A mirror relieves Docker Hub, whose window of 6 hours outlasts the 10 attempts of a build (D-1000).

## 10. Conformance is tested through outcomes

Each test guards an outcome that a user or an operator notices (TC-39).

| Test | Outcome |
| --- | --- |
| a public image without any entry | the build succeeds without a credential |
| a private image on `ghcr.io`, the chart repository with a classic token | the build succeeds with the GitHub fallback |
| the same image, the chart repository with an SSH key | the build ends at once, and the message names Project settings › Registries |
| a private image on Docker Hub without an entry | the build ends after one attempt with "does not exist or needs a credential" |
| a private image on Docker Hub with an entry for `docker.io` | the build succeeds, and the login at `auth.docker.io` carries the credential |
| a mirror for `docker.io` | the mirror serves the pull, and the release manifest keeps the original reference |
| a mirror for `docker.io` and an entry for `docker.io/acme` | an image of `acme` comes from Docker Hub with the credential |
| an image on a private address without a private host | the build ends, and the message names the host |
| an image whose blob redirects to another host | the redirect carries no credential, and the build succeeds |
| an `oci://` dependency on `ghcr.io`, the chart repository with a classic token | the build succeeds with the GitHub fallback |
| a public image on `ghcr.io`, the chart repository with a classic token without `read:packages` | the build ends, and the message names `read:packages` (D-1005) |
| a private image on `registry.gitlab.com`, an entry with the login host `gitlab.com` | the build succeeds, and the credential reaches only these two hosts |

## 11. The pulls change safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a private range | no | A host on it stops working until the configuration file lists it. Announce it first. |
| Add a host to the Docker Hub host set | yes | Change sections 2 and 7 and the entry spec in one commit. |
| Accept another manifest media type | yes | Add a test with a real image of that type. |

## 12. Version 0.2.0 does not cover these cases

- Cloud workload identity, so Amazon's registry stays unusable (D-998).
- Plain HTTP to a registry.
- A pull through a pull-through cache of the core.
- The rewrite of image references on a landscape (D-376). Until then, a landscape pulls copied images from their source too.
