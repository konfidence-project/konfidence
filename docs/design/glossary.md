# Terms of the Konfidence redesign

This file fixes one term for each thing in the Konfidence redesign.
It is for engineers who take part in the design discussions.
Use these terms in every file of this folder, and change a definition only here.

The glossary follows the decisions up to D-560.

## The last column names the files that use a term

| Letter | File |
|--------|------|
| D | `decisions.md` |
| R | `requirements.md` |
| Q | `open-questions.md` |
| F | `stages/00-frame.md` |
| S | the `SPEC.md` files |

## Tenancy has three levels

| Term | Definition | Source | Used in |
|------|------------|--------|---------|
| Installation | One control plane with one database. | D-014 | D, R, Q |
| Organisation | The hard boundary between tenants. No access crosses it. | D-047 | D, R, Q, F |
| Project | A set of applications inside one organisation. It uses landscapes and owns none. | R-005, D-048 | D, R, Q, F |

## Five roles have a name so far

| Term | Definition | Source | Used in |
|------|------------|--------|---------|
| Landscape operator | A person who runs a landscape and logs in to its organisation. | R-019, R-036 | D, R, Q |
| Product manager | A person who rolls out approved software and sets the engines an application tolerates. | R-029, D-061 | D, R, F |
| Developer | A person who pushes changes to a repository and monitors the rollout of their applications. A developer can promote and roll back. | R-041, D-107 | D, R, Q |
| Administrator | A person who administers one organisation in the control plane, such as its enrolment rule. | D-327, D-341, D-434 | D, Q, S |
| Superadmin | A person who manages the organisations of an installation. The account never holds a membership. | D-341, D-438 | D, S |

D-050 also names owners and reviewers.
Stage 2 defines both.

## An approval rule names a role

| Term | Definition | Source | Used in |
|------|------------|--------|---------|
| Role | A named set of permissions. A binding gives it to a subject on a scope. | D-104, D-433 | D, Q, S |
| Permission | One entry of a fixed catalogue, named `resource.verb`, such as `promotion.start`. | D-433 | D, Q, S |
| Binding | One subject, one role, and one scope. It counts on its scope and everything below. | D-400, D-432 | D, S |
| Scope | An organisation, a project, an application, a landscape group, or a landscape. | D-432 | D, S |
| Service account | A machine caller of one organisation. It holds bindings like a person. | D-392, D-436 | D, Q, S |
| Claim rule | A rule that maps a token of a trusted issuer to one service account. | D-436 | D, S |
| Approver | A user who holds the role that an approval rule names. | D-105 | D, Q |

## Konfidence builds a release from an application

| Term | Definition | Source | Used in |
|------|------------|--------|---------|
| Application | A unit of software that Konfidence deploys. Its configuration lives in Konfidence. | D-019 | D, R, Q, F |
| Release | One fixed version of an application: the hash over its build inputs. | D-032 | D, R, F |
| Bundle | The signed set of OCI artifacts that Konfidence builds for one release: a release manifest, Helm charts, and container images. | D-109 | D, R, Q, F |
| Release manifest | The signed list of every chart and image of one release, each with its digest. | D-109 | D, Q |
| Store | The one place per project that holds its bundles. | D-007 | D, R, Q, F |
| Source registry | An OCI registry that the builder pulls images and charts from. | D-154, D-982, D-989 | D, S |
| Registry entry | A host pattern, a username, and a token of one project. The builder sends the token only to hosts the pattern matches. | D-984, D-997, D-998 | D, S |
| Registry mirror | A host from the configuration file that serves the pulls of a source registry, without a credential. | D-983, D-999 | D, S |
| Image mode | The setting of a project: `copy` brings images into the store, and `source` only pins them. | D-154, D-988 | D, S |

## Applications run on landscapes

| Term | Definition | Source | Used in |
|------|------------|--------|---------|
| Landscape | One Kubernetes cluster with a bridge. It belongs to one organisation. | D-048 | D, R, Q, F |
| Bridge | The Konfidence component on a landscape. It dials out to the control plane. | D-015, D-020 | D, Q, F |
| Engine | The tool that applies a bundle on a landscape: Flux or Argo CD. | D-061 | D, Q |
| Landscape registry | The registry on a landscape. It keeps the most recent releases of each application. | D-108 | D, Q |
| Capability | A feature that a bridge reports and a bundle can require. | D-035 | D |
| Landscape group | A named selector over landscapes, with settings such as maintenance windows. It belongs to the organisation. | D-016, D-050, D-078 | D, Q |
| Grant | The link that makes one landscape available to one project. | D-040, D-048 | D, Q, F |
| Deploy mode | Open deploy or grant mode of a landscape. Open deploy counts as a grant to every project. | D-827, D-838 | D, S |
| Grant request | A grant that waits for the landscape operator. The first deploy of a project creates it. | D-831, D-963 | D, S |
| Every-project entry | The default entry of a landscape policy. It approves every project of today and of tomorrow. | D-961 | D, S |
| Grant report | The full set of decisions of a landscape operator, which the bridge signs and sends to the core. | D-962 | D, S |
| Application instance | One running copy of an application on one landscape. The name is provisional. | D-017, D-049 | D |

An environment such as dev or prod is a landscape group (D-016).
A ring holds landscape groups and single landscapes, and it does not replace a landscape group (D-118).
D-036 to D-040 say "running copy" for an application instance.

## Intent goes down, and attestations come up

| Term | Definition | Source | Used in |
|------|------------|--------|---------|
| Slot | The desired release of one application instance. An empty slot means removal. | D-036 | D, Q |
| Intent | The signed list of all slots of one landscape. | D-036 | D, R, Q |
| Attestation | The signed report of a bridge about what runs on its landscape. It is a protobuf message, and the landscape key signs a digest of what runs. | D-037, D-112 | D, R, Q, F |
| Transparency log | The append-only Merkle log of one organisation. It comes after the MVP. | D-909, D-1250 | D, Q, S |
| Landscape key | The key pair of one landscape. Its private key signs each attestation. | D-079, D-112 | D |
| Connection mode | How a landscape reaches the control plane: online, airgapped, or offline. | D-324 | D, Q |
| Pairing screen | The page where a person with `landscape.manage` gets the one-time code and enters the key fingerprint of a new online bridge. | D-325, D-842, D-958 | D, S |
| One-time code | The secret that lets one bridge enrol with one landscape. The core stores only its hash. | D-325, D-964 | D, S |
| Enrolment | The way of a bridge from its first call to an enrolled landscape: key received, confirmed, and approved. | D-325, D-966, D-967 | D, S |
| Bridge fake | A program that speaks the bridge protocol as one bridge, without a cluster. Tests of the control plane drive it. | D-960 | D, S |
| Root key | The key of the signer that signs each keyset. A bridge pins it first. | D-347, D-352 | D, S |
| Keyset | A numbered, signed list of the intent, manifest, and log keys of one organisation, each with an expiry. | D-347, D-896, D-899 | D, S |
| Staged keyset | A keyset that the core stores but hands to no bridge yet. A rotation publishes it. | D-906, D-1013 | S |
| Keyset chain | Every published keyset of one organisation, from keyset 1 upward. A bridge pins it on first contact. | D-968, D-1002, D-1004 | D, S |
| Keyset rotation | The job that stages the next keyset, signs kept releases again, and publishes it. | D-897, D-906, D-1204 | D, S |
| Rotation statement | A record of a new bridge key that carries signatures of both the old key and the new key. | D-348 | D, S |

## A promotion moves a release across landscapes

| Term | Definition | Source | Used in |
|------|------------|--------|---------|
| Promotion | The act that brings one release to a set of landscapes, ring by ring. | D-011, D-039 | D, R, F |
| Values rollout | A promotion that keeps the release of each landscape and changes only its values. | D-511 | D, Q |
| Ring | A vertex of the rollout graph. It holds landscape groups, single landscapes, or both, with gates, a failure threshold, and a timeout. A region is a ring. | D-039, D-099, D-118, D-119 | D, Q |
| Gate | A named condition with a payload. An authorised caller sets it. | D-051 | D, Q, F |

A rollout is a directed acyclic graph of rings (D-089).
A ring starts after every ring before it completed with the accepted outcome (D-097).
Entries before D-099 say "wave" or "stage" for a ring.

## The control plane has a core and components around it

| Term | Definition | Source | Used in |
|------|------------|--------|---------|
| Control plane | The central part of an installation. | D-014 | D, R, Q, F |
| Core | The stateless component that alone reaches the database. It serves the API to clients and bridges, and it passes data and work between components. | D-058, D-111, D-117 | D, Q |
| Component | A unit of the control plane with its own Go module. A process runs a list of components (D-183). | D-174, D-183, D-191 | D |
| Issuer | The component that handles login and owns the trust. | D-052, D-191 | D, Q |
| Promoter | The component that walks the rollout graph, checks gates, and writes slots. | D-058, D-191 | D, Q |
| Builder | The component that reads sources and builds a release. | D-058, D-082, D-191 | D, Q |
| Signer | The component that alone holds the root key, and the intent, manifest, and log keys of each organisation. | D-041, D-079, D-896, D-899 | D, Q |
| Notifier | The component that sends webhooks, chat messages, and e-mail. | D-139, D-146, D-191 | D, S |
| Scanner | The component that reads Git. | D-146, D-191 | D |
| Keyring | The component that holds the signing keys and the pepper, decrypts credentials, and serves public keys. | D-152, D-191, D-661 | D |
| Key-encryption key (KEK) | The one key of the keyring outside the database. It wraps every other key. | D-730 | D |
| Single-binary mode | One process that runs every component, started with `run all`. | D-177, D-183 | D, S |
| Split mode | A deployment where each process runs some components, and the core runs apart from them. | D-177, D-183 | S |
| Component registry | The list of components that `konfidence run` hands to the runtime. | D-182, D-224, D-989 | D, S |
| Worker | A component that only calls the core, such as the builder. No generic worker exists. | D-218, D-226 | D, S |
| Request-path component | A component that answers synchronous calls of the core, such as the issuer. | D-221, D-226 | D, S |
| Environment | The value that the runtime hands to the constructor of a component. | D-226 | D, S |
| Identity | The certificate of a pod. It names each component of the pod, serves the internal port, and goes with every internal call. | D-232, D-276, D-281, D-805, D-806 | D, S |
| Access table | The compiled list of internal procedures that each component may call on the core. | D-277 | D, S |
| Table owner | The one capability package of the core that writes a table. Its schema carries its name. | D-287, D-306 | D, S |
| Export | A column that its table owner lets other packages read, listed in `exports.sql`. | D-307 | D, S |
| Read table | A table that an owner writes only so that other packages can read it. | D-313 | D, S |
| Ownership test | The test that runs every generated query as the role of its package and fails on a missing privilege. | D-308 | D, S |
| Configuration file | The YAML file of a `konfidence` process, with one section per component. | D-214, D-235 | D, S |
| Project configuration | Projects, applications, rings, landscape groups, landscapes, grants, roles, and values. Terraform changes it. | D-193, D-235 | D, S |
| Data verb | A command verb named `list`, `get`, `diff`, or `status`. It takes `--output`. | D-236 | D, S |
| Queue | A named line of jobs. Exactly one component owns it. | D-218, D-238 | D, S |
| Job kind | A type of job, named after its Protobuf argument message. | D-239, D-241 | D, S |
| Lease | The right of one subscriber to run one attempt of a job, for a limited time. Any core replica accepts its token. | D-247, D-248, D-258 | D, S |
| Subscriber | A component that claims jobs from its queues. The builder and the issuer are subscribers. | D-238, D-249 | S |
| Capacity | How many jobs of one queue a subscriber runs at once. A slot means something else (D-036). | D-249 | S |
| Claim | The long-poll call in which a subscriber asks the core for jobs, up to its free capacity. | D-249 | D, S |
| Dead job | A job that gave up or used its last attempt. The UI shows it, and an operator retries it. | D-243 | D, S |

Entries before D-191 say identity service, promotion engine, and build worker.
Entries before D-174 say mode for a component.

## The notifier sends what the core records

| Term | Definition | Source | Used in |
|------|------------|--------|---------|
| Event | A fact that the core records when something changes, such as a new release. It belongs to one organisation. | D-704, D-706 | D, S |
| Endpoint | A URL of an organisation that receives webhooks. It has a secret and a filter. | D-710 | D, S |
| Webhook delivery | One attempt to send one event to one endpoint. An October "delivery" means an intent instead. | D-703 | D, S |
| Link mail | A mail that carries an invite link or a reset link. | D-487, D-719 | D, S |
| Notice | A mail to one person about one event. The person turns it on or off per event type. | D-724 | D, S |

## Values differ per level

| Term | Definition | Source | Used in |
|------|------------|--------|---------|
| Value level | A scope that sets plain Helm values: project, application, ring, landscape group, or landscape. A later level wins. | D-124, D-144 | D, Q |

## Three October terms have a new name

| October term | Term in this folder |
|--------------|---------------------|
| Delivery | Intent |
| Statement | Attestation |
| `LandscapeGrant` | Grant |
