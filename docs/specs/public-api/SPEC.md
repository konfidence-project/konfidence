# Public API specification

**Version:** 0.10.0 · **Status:** draft · **Decisions:** D-128, D-162, D-165, D-170, D-171, D-173, D-261, D-302, D-320. Also D-430, D-437, D-446, D-469, D-534 to D-548, D-551, D-573, D-578, D-596, D-609, D-656, D-675, D-678, D-682. Also D-757, D-793, D-797, D-798, D-834, D-930 to D-932, D-942, D-979, D-993, D-997, D-999, D-1205
**Implementation plan:** `docs/plans/06-projects-and-roles.md`

The public API is the one contract that the UI, `kden`, the Terraform provider, and CI systems call.
This spec fixes the shape that every service of it shares: packages, methods, IDs, pages, errors, and compatibility.
Engineers and AI agents read it before they add or change a service of the public API.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The core" means the handlers of `konfidence.cloud/controlplane/core` on the public port.
"A client" means the UI, `kden`, the Terraform provider, a CI system, or any other caller of the public port.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Area | One part of the domain with its own protobuf package, such as `project` (D-534). |
| Resource | An object that a client reads or changes, such as a promotion. |
| Standard method | `Get`, `List`, `Create`, `Update`, or `Delete` of one resource (D-535). |
| Named method | Any other action on a resource, such as `StartPromotion`. |
| ID | A type prefix plus the base32 form of a UUIDv7, such as `prj_01jfz…` (D-536). |
| Etag | The version of a resource as the read returned it (D-538). |
| Request ID | The value that makes a retried create or start return its first result (D-541). |
| Reason | The stable name of an error, such as `STALE_ETAG` (D-539). |
| Stable package | A package without `alpha` or `beta` in its version, such as `v1` (D-261). |

## 3. Every call passes the same chain before its handler

```text
client
  │ Connect (UI) or gRPC (kden, Terraform, CI)     REST under /api/ (D-171, D-543)
  │                                                   │ Vanguard transcodes
  ▼                                                   ▼
core, public port ── authenticate ── validate ── access ── handler
                     session or token   buf.validate   access rule (access spec)
```

- REST, Connect, and gRPC MUST reach the same handler with the same chain (D-171).
- The chain MUST authenticate first, then validate the request, then check the access rule (D-437, D-540).
- A handler MUST receive only requests that passed all three.
- The authenticate step MUST refuse a caller without a session or token with `unauthenticated`, before validation (D-942).
  A method open to anonymous callers is the exception.
- The core MUST read at most 4 MiB per request message, and refuse a larger one with `INVALID_REQUEST` (D-942).

## 4. Each area has a package, and each resource a service

```text
proto/konfidence/<area>/v1alpha1/<resource>_service.proto
package konfidence.<area>.v1alpha1;
service <Resource>Service { … }
```

| Area | Holds | Spec |
| --- | --- | --- |
| `organisation` | organisations, sign-in settings, verified domains | organisation spec, web spec, issuer spec |
| `superadmin` | superadmins, their links, and the flows behind these links | superadmin spec |
| `member` | invites, resets, and memberships | member spec |
| `access` | roles, bindings, service accounts, claim rules. `RoleService` and `BindingService` | access spec, binding spec |
| `auth` | discovery, built-in login, and the session of the caller | issuer spec |
| `setup` | the state of the setup and the first superadmin | setup spec |
| `api` | reasons that no single area owns | this spec, §10 |
| `project` | projects, the last project of a person, later repositories and credentials | [project spec](../../../controlplane/core/internal/project/SPEC.md) |
| `application` | applications, values, dependencies, rollout graphs | to come |
| `release` | releases, builds, and their commits | [release spec](../../../controlplane/core/internal/release/SPEC.md) |
| `registry` | the registry entries of a project. `RegistryEntryService` | [registry entry spec](../../../controlplane/core/internal/registry/SPEC.md) |
| `promotion` | promotions, gates, approvals | to come |
| `landscape` | landscapes, landscape groups, enrolments | bridge spec |
| `jobs` | background jobs | jobs spec |
| `keyset` | keysets, keys, the rotation state, and the signing roots. `KeysetService` and `SigningRootService` | [keyset spec](../../../controlplane/core/internal/keyset/SPEC.md) |

- Each area MUST have its own package (D-534).
- Each service MUST carry the name of one resource and the suffix `Service`.
- Configuration methods MAY share a service with user operations (D-430). `kden` calls none of them (D-446).
- Every method MUST carry the access rule of the access spec (D-437).
- Every package MUST start as `v1alpha1` and turn stable only when it ships (D-261, TC-69b).

## 5. Standard methods follow one form

| Method | Request | Response | REST |
| --- | --- | --- | --- |
| `Get<R>` | the ID | the resource | `GET /api/<v>/…/<rs>/{id}` |
| `List<R>s` | the parent IDs, `page_size`, `page_token` | the resources, `next_page_token`, `total_size` | `GET /api/<v>/…/<rs>` |
| `Create<R>` | the parent IDs, the resource, `request_id` | the resource | `POST /api/<v>/…/<rs>` |
| `Update<R>` | the resource with its `etag`, `update_mask` | the resource | `PATCH /api/<v>/…/<rs>/{id}` |
| `Delete<R>` | the ID, the `etag` | empty | `DELETE /api/<v>/…/<rs>/{id}` |
| named method | the ID and its inputs, `request_id` for a start | the changed resource | `POST /api/<v>/…/<rs>/{id}:<verb>` |

- Each method MUST have its own `<Method>Request` and `<Method>Response`, as the `STANDARD` lint of buf requires.
- A response MUST carry the resource in a field of its own, so the response can grow.
- A named method MUST start with a verb, such as `StartPromotion` or `RetryJob` (D-535).
- Every REST path MUST start with `/api/<version>/organisations/{organisation_id}/`, except paths that sit above an organisation (D-543).
- Every method MUST carry a `google.api.http` annotation (TC-66).
- The OpenAPI description MUST come from `protoc-gen-connect-openapi`, and the core MUST serve it at `/api/openapi.json` (D-544).
- REST bodies MUST use the JSON mapping of protobuf: field names in lowerCamelCase, enums as names, 64-bit integers as strings.
- `AuthService` acts on the session of the caller. Its methods take no ID and use `/api/v1alpha1/session:<verb>`.
- `SuperadminService` and `MemberService` find their link through a token in the body, never through an ID in the path.
- `SetupService` acts on no resource. Its named methods take no ID, return no resource, and use `/api/v1alpha1/setup:<verb>` (setup spec).

## 6. IDs carry their type

| Resource | Prefix |
| --- | --- |
| organisation | `org_` |
| project | `prj_` |
| application | `app_` |
| release | `rel_` |
| promotion | `pro_` |
| landscape | `lsc_` |
| landscape group | `lsg_` |
| repository | `rep_` |
| credential | `crd_` |
| registry entry | `rge_` |
| slot | `slt_` |
| account | `acc_` |
| service account | `sva_` |
| role | `rol_` |
| binding | `bnd_` |
| invite | `inv_` |
| keyset key | `key_` |

- An invite ID MUST carry the UUID of its link row in `account.link`.
- An ID MUST be its prefix plus the UUIDv7 of the row, in 26 lowercase Crockford base32 characters (D-302, D-536).
- The core MUST answer `invalid_argument` for an ID with a wrong prefix, before any lookup.
- The API MUST take IDs only. `GetOrganisationBySlug` is the one call that takes a slug.
- A keyset MUST go by its number within its organisation. It has no public ID (D-1205).
- A page URL MAY name a release by its number (D-979). The page resolves it through the filter `number` of `ListReleases` (D-993).
- A Kubernetes object that carries an ID in its name MUST replace `_` with `-`, because names allow no underscore.

## 7. Lists page by token and report the total

- `page_size` MUST default to 50. A value above 1000 MUST shrink to 1000 (D-537).
- `page_token` MUST stay opaque to the client and MUST work only with the same request otherwise.
- A page MUST continue after the sort key and the ID of its last row. Unchanged rows then never repeat or vanish.
- `total_size` MUST count every match at the time of the call (D-537).
- An empty `next_page_token` MUST mean the last page.
- `ListMyOrganisations` MAY answer without pages, because a person belongs to few organisations (member spec §4).
- `ListRoles` MAY answer without pages, because it returns the five built-in roles.

## 7a. Lists filter with one expression language

```text
filter = term { "AND" term }
term   = field ( "=" | ":" ) string
```

- A list method MAY take a `filter` string (D-798). Its spec MUST name its fields and the operator of each.
- `=` MUST match exactly. `:` MUST match a substring without regard to case.
- An expression MUST hold at most 8 terms and 512 bytes.
- An unknown field, a wrong operator, or a broken expression MUST end in `invalid_argument` with `INVALID_REQUEST`.
  Its `BadRequest` detail names the field `filter`.
- A page token MUST bind the filter, as §7 states for every input.
- The package `listfilter` MUST be the only parser. No package builds SQL from the text.
- Ordering MUST stay fixed per method. A client cannot choose it.

The grammar and its edge cases live in the [listfilter spec](../../../controlplane/core/internal/listfilter/SPEC.md).

## 8. Updates name their fields and prove their version

- `update_mask` MUST name each field that changes. An empty mask MUST end in `invalid_argument` (D-538).
- A field that the mask leaves out MAY be empty, also one that a create requires (D-932).
- A value in such a field MUST still obey the rules of the field, and MUST change nothing.
- `etag` MUST carry the row version (D-320) as an opaque string.
- An update or a delete with a stale etag MUST end in `aborted` with the reason `STALE_ETAG`.
- A delete without an etag MUST delete whatever version is current.

## 9. A retried create or start returns its first result

- Every `Create<R>` and every named method that starts something MUST take a `request_id` (D-541).
- A `request_id` MUST be a UUID that the client generates.
- The core MUST keep each request ID with its caller, its method, and its response for 24 hours.
  The capability `request` of the core stores them in the transaction of the change (D-797).
- A repeated request ID with the same request MUST return the first response and change nothing.
- A repeated request ID with a different request MUST end in `failed_precondition` with the reason `REQUEST_ID_REUSED`.
- `BeginSetup` and `FinishSetup` MUST NOT take a `request_id` (D-609). A retry after a success answers `SETUP_CLOSED`.
- `AuthService`, `SuperadminService`, `MemberService`, `CreateOrganisation`, and `CreateInviteLink` MUST NOT take a `request_id` (D-656).
  A stored response would keep the token of a link. A repeated `CreateOrganisation` answers `SLUG_UNAVAILABLE`.

## 10. Each error carries a code and a stable reason

| Code | When |
| --- | --- |
| `invalid_argument` | The request breaks a validation rule, with a `BadRequest` detail. |
| `unauthenticated` | No valid session or token. |
| `not_found` | The resource does not exist, or the caller cannot read it (access spec). |
| `permission_denied` | The caller reads the resource but lacks the permission. |
| `already_exists` | A unique value, such as a slug, is taken. |
| `aborted` | A stale etag. |
| `failed_precondition` | The state of the resource forbids the call, such as a retry of a live job or an expired setup link. |
| `resource_exhausted` | A message above its size limit, or a login that has to wait. The wait comes in a `RetryInfo` detail (D-675). |
| `unavailable` | The core drains, lost its database, or hashes too many passwords at once (D-682). A client retries with backoff. |
| `internal` | A bug. The `ErrorInfo` holds the reason `INTERNAL` and, once traces exist, a trace ID. |

- Every error MUST carry an `ErrorInfo` detail with the domain `konfidence.cloud` and a reason (D-539).
- Each area MUST declare its reasons as an enum `<Area>ErrorReason`. The reason string is the name of the value.
- A reason that no single area owns MUST live in the enum `ApiErrorReason` of `konfidence.api.v1alpha1` (D-578).
- `ApiErrorReason` holds `INVALID_REQUEST`, `UNAUTHENTICATED`, `PERMISSION_DENIED`, `NOT_FOUND`, `STALE_ETAG`, `REQUEST_ID_REUSED`, `CLIENT_TOO_OLD`, `SUDO_REQUIRED`, and `INTERNAL`.
- A protected action outside sudo mode MUST end in `failed_precondition` with `SUDO_REQUIRED` (D-757, D-793).
  Members, bindings, and later approvals share the reason, so no single area owns it.
- An `internal` error MUST NOT show its cause to the client. The core MUST log the cause with the procedure (D-596).
- An area MUST NOT declare a reason that `ApiErrorReason` already holds.
- A reason MUST NOT change its meaning or its name once its package is stable.
- The message MUST be English and helps developers only. The UI shows the text that its catalogue holds for the reason.

## 11. The schema holds every input rule

- Every input rule MUST live in the schema as a `buf.validate` annotation (D-540).
- The core MUST check the rules in its chain through `protovalidate-go`.
- The UI MUST check the same rules in its forms through `protovalidate-es`.
- A rule over several fields MUST be a CEL rule of the message (D-930).
- A rule that only a create needs MUST sit on the create request, such as a required name (D-932).
- `buf.lock` MUST pin `buf.build/bufbuild/protovalidate` by commit and digest, as for the Google annotations (D-173).

These rules live in Go, because the schema cannot express them at a bounded cost (D-930, D-931):

| Rule | Place |
| --- | --- |
| No string holds U+0000 | the validation step of the chain |
| The edges of a rollout graph form no cycle | `application` |
| A landscape or landscape group sits in one ring only | `application` |
| Values are one YAML document with a mapping | `application` |
| A secret has the shape of its credential kind | `repository` |
| A draft holds at most 256 KiB | `application` |
| An etag or a page token has the form that the core returned | the capability that owns the rows |
| A filter follows the grammar of its spec | `listfilter` |

- The validation step MUST refuse a request with U+0000 in any string, with `INVALID_REQUEST`, before any handler runs (D-931).
  Map keys and the strings inside a `google.protobuf.Struct` count too.
- The validation step MUST refuse a message nested deeper than 32 levels with `INVALID_REQUEST` (D-942).
- A CEL rule that compares the items of a list MUST pass while the list exceeds its `max_items` (D-942).
  The rule `max_items` reports the error, and the cost of the check stays bounded.
- A check against stored rows is no input rule. It stays with the capability that owns the rows.
- Another rule outside the schema MUST go into this table first.

## 12. The UI polls running work

- The UI MUST refresh the queries of running work every 5 s through TanStack Query (D-542).
- The UI MUST stop that refresh while its tab is hidden.
- The public API holds no streaming method in the first release.

## 13. Old clients keep working for three minor versions

- The core MUST serve clients up to three minor versions older than itself, for stable packages (D-546).
- A client from the same release as the core is the only promise for an unstable package.
- Every client MUST send the header `Konfidence-Client-Version` with its name and semantic version.
- Beyond three minor versions, the core MUST answer `failed_precondition` with the reason `CLIENT_TOO_OLD`.
- A stable package MUST mark an element `deprecated` and keep it for three minor versions before it removes it (D-547).
- `buf breaking` MUST fail every faster removal (TC-63).
- The version of a package MUST follow the stability of its contract, never the version of the product (D-548).

## 14. Conformance is tested by lint and cross-cutting outcomes

| Violation | Fails in |
| --- | --- |
| a method without a `google.api.http` annotation | lint of the protobuf (TC-66) |
| a method without an access rule | lint of the protobuf (access spec) |
| request or response names outside the `STANDARD` rules | `buf lint` |
| a breaking change in a stable package | `buf breaking` (TC-63) |
| a call of a configuration method in `kden` | review (D-446) |

These tests guard outcomes that a client notices (D-551, TC-39):

| Test | Outcome |
| --- | --- |
| A client pages through a list while rows get added | no row of the first state repeats or vanishes |
| A list of 120 projects with a page size of 50 | three pages, and each carries a total of 120 |
| Two people update one resource from the same etag | the second gets `aborted` with `STALE_ETAG` |
| Terraform retries a create with the same request ID | one resource exists, and both answers match |
| The same read over REST and over Connect | both answers carry the same data |
| `kden` three minor versions older lists promotions | the call works |
| `kden` four minor versions older calls | `failed_precondition` with `CLIENT_TOO_OLD` |
| A request that breaks a validation rule | `invalid_argument` names the field, and no handler runs |
| An update names an ID with the prefix of another type | `invalid_argument`, not `not_found` |
| A client updates only the description of a resource | the update works without the name, and the name stays |
| A request with a NUL character in a name, a description, or a draft | `invalid_argument` with `INVALID_REQUEST`, and nothing is stored |
| A caller without a session sends a graph of 5,000 rings | `unauthenticated`, not `invalid_argument` |
| A member sends a graph of 5,000 rings | `invalid_argument` names `rings` within a second |
| A draft body nested 40 levels deep | `invalid_argument` with `INVALID_REQUEST`, and nothing is stored |
| A list call with a filter on an unknown field | `invalid_argument` names `filter`, and no row returns |

Each area tests its own features in its own spec.

## 15. The API changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a service or a method | yes | Add its access rule and its HTTP annotation in the same change. |
| Add a field | yes | Clients ignore unknown fields. |
| Add an error reason | yes | Add it to the enum of the area. Old clients treat it as unknown. |
| Rename or remove an element of a stable package | no | Deprecate it, wait three minor versions, then remove it. |
| Turn a package stable | no | Copy it to `v1`, serve both, then deprecate `v1alpha1`. |
| Tighten a validation rule | no | Accept old values on read, refuse them on write, and announce the change first. |

## 16. Version 0.10.0 does not cover these cases

- Orderings that a client chooses for lists.
- Streaming methods for live changes (D-542).
- Rate limits and quotas (D-545).
- Bulk methods that change many resources in one call.
- The internal API. Its own spec lists every internal service (D-549, D-550).
- Outgoing webhooks and events. The notifier spec fixes them.
