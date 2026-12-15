# Stage 2 isolates organisations and gives every key an owner

These are the working notes for stage 2 of the Konfidence redesign.
They are for engineers who take part in the design discussions.
Read them to see how tenants stay apart, how each actor proves its identity, and which points stay open.

## The organisation is the wall, and roles work inside it

- One installation holds several organisations, and no access crosses an organisation (D-047).
- Every database query carries the organisation as a filter (D-047).
- Projects, landscapes, and landscape groups belong to exactly one organisation (D-047, D-078).
- Inside an organisation, roles limit what a user can do. Users define roles in the UI (D-027).
- Each organisation configures its own single sign-on with SAML or OIDC (D-027).
- Without single sign-on, Konfidence manages users, groups, and roles itself (D-027).
- A landscape operator logs in to the organisation and acts within a role (R-036).
- The first release has no SCIM (D-052).

## The landscape border hides projects and holds data back

- A grant makes one landscape available to one project (D-040, D-048).
- The landscape operator approves a grant on the landscape, by hand or by configuration (D-068).
- No project name reaches the landscape, which holds an opaque identifier instead (D-067).
- No landscape data reaches the control plane without the operator's consent (D-063, D-067).
- The bridge creates namespaces per project from the first release, and quota follows later (R-023).

Stage 6 defines how a namespace gets its name without a project name.

## Each actor proves its identity in its own way

| Actor | Proof | Source |
|-------|-------|--------|
| Human user | Single sign-on, or the built-in login | D-027, D-052 |
| CI system that calls the API | Short-lived OIDC token, or API token | D-025 |
| Control plane towards an external system | OIDC token from the issuer of the project | D-012, D-071 |
| Bridge towards the control plane | Mutual TLS, or a short-lived signed token behind a proxy that inspects TLS | D-071 |

Each project has one issuer and one signing key, and it can customise every issuer setting (D-012, D-071).
The control plane reads only registry credentials from Vault (D-054).
Konfidence implements login in an identity service of its own (D-052).

## D-079 gives each key an owner

A security review proposed the owners on 2026-12-10, and D-079 accepts them.

| Trust material | Owner | Reason |
|----------------|----------------|--------|
| Login secrets, single sign-on settings, user sessions | Identity service | Login secrets stay behind the tenant wall |
| API tokens, and the check of CI tokens | Identity service | The service stores token hashes only |
| Issuer keys, one per project | Identity service | Issuing identity is its job, and one key per project limits damage |
| Intent signing key, one per organisation (D-081) | Signer | It is the most valuable key, and the identity service parses input from outside |
| Bundle signing key, one per organisation (D-081) | Signer, with a separate key | Build workers handle untrusted input |
| Landscape keys, deny list, approval of enrolments | Identity service | The material is public, so integrity counts and secrecy does not |
| Identity token of a bridge | Identity service (D-120) | The review recommended the enrolled key of the bridge, and the design owner chose the identity service |
| Git and registry credentials | The worker that uses them | The core stores ciphertext only, and a build worker gets them when a build starts (D-082) |
| Webhook secrets | The component that sends webhooks | One symmetric secret per endpoint |
| Proof of a component towards the core | Not the identity service | The identity service is itself a client of the core |

## The review sets three separation rules

1. A signing key never shares a process with a component that parses input from outside.
2. Every purpose and every tenant scope has its own key.
3. The component that stores a secret cannot decrypt it.

Rule 1 keeps a flaw in login or in a build from signing an intent.
Rule 2 keeps a token for an external system from passing as an intent.
Rule 3 keeps a database dump from exposing every credential.

## Every key works without a KMS

- Every key works from the built-in store (D-080).
- An installation can plug in a KMS or an HSM, ideally through workload identity (D-080).
- An issuer key cannot sit behind the workload identity that it signs. Stage 4 defines that bootstrap.
- Issuers exist per project only (D-012). Stage 4 defines which identity reaches a KMS for the keys of an organisation.
- The review takes component certificates from the deployment platform. D-014 drops the dependency on Kubernetes, so stage 4 needs another source.

## One question stays open in this stage

- D-120 lets the identity service sign the token of a bridge.
- D-121 lets a project bring its issuer key or keep it in a KMS.
- Q-254 asks how a bridge asks the identity service for its token.
