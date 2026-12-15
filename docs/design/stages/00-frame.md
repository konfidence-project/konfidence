# Stage 0 frames what Konfidence is

These are the working notes for stage 0 of the Konfidence redesign.
They are for engineers who take part in the design discussions.
Read them to see the current positioning, the scope line, and the points that still block the stage.

## Konfidence promotes releases to landscapes that other parties run

Position after the answers of 2026-12-10:

- One global control plane serves many landscapes. The first release has no chained control planes (D-045).
- One installation holds several organisations with a hard wall between them (D-047).
- A landscape is one Kubernetes cluster with one bridge, and it belongs to one organisation (D-048).
- A project reaches a landscape through a grant that the landscape admin approves (D-040).
- Other parties than the control plane's operator run the landscapes, and their admins can refuse a deployment (R-019).
- People compare Konfidence with Kargo at a larger scale. Argo CD can apply bundles on a landscape (R-034).
- IT professionals, service operators, and product managers use it to roll out approved software (R-029).
- They work at telcos, service providers, and enterprises (R-030).
- Landscapes sit in separate security zones and under different legal requirements (R-031).

## A release travels seven steps from Git to attestation

1. Git: a change in a user repository starts a build (D-011, D-018).
2. Worker: a worker builds a bundle from Git sources and OCI sources (R-020).
3. Store: exactly one store per project holds the bundle (D-007).
4. Promote: the API, the CLI, or an automatic rule starts a promotion (D-011).
5. Transfer: the bridge downloads over port 443, or the operator carries a USB drive (D-015, D-021, D-038).
6. Apply: Flux or Argo CD applies the bundle on the landscape (D-061).
7. Attest: the bridge reports what runs, with every gate result (D-023, D-037).

R-027 makes these seven steps the first demonstration.

## Konfidence deploys Helm charts to Kubernetes and nothing else

In scope:

- Kubernetes as the only target platform (D-004).
- Helm charts as the only package format (D-003).
- Landscapes with and without a network path to the control plane (D-002).
- Image transfer, value overrides per landscape, namespaces per project, and health reporting (R-023).
- Vault, webhooks, monitoring systems, and DORA metrics as integrations (R-011 to R-014).

Out of scope:

- Every platform other than Kubernetes.
- Kustomize and plain manifests, at first.
- Anything inside the application itself.
- A migration path from Konfidence 0.1.0 alpha (D-010).
- The vector runtime, in every part (D-030).
- Bridge upgrades (D-028).

Quota per project follows later.
Konfidence never delivers a secret value (D-062).

## The end goal implies up to 50 million application placements

The figures below follow by arithmetic from R-015 and R-016.

| Quantity | Derivation | Result |
|----------|------------|--------|
| Applications | 1000 projects times 10 to 50 | 10 000 to 50 000 |
| Releases, at the usual rate | Applications times 1 per hour | 3 to 14 per second |
| Releases, if every application ran at the peak rate | Applications times 30 per hour | 83 to 417 per second |
| Application placements | 1000 projects times 1000 landscapes times 10 to 50 applications | 10 million to 50 million |
| Placement changes, if every release reaches every landscape | Releases at the usual rate times 1000 landscapes | about 2 800 to 13 900 per second |
| Repository scans, at one repository per application | Applications divided by 180 s | 56 to 278 per second |

R-016 names two rates: about one release per hour for most applications, and more than 30 for some.
Releases at the peak rate end at early waves.
Experience says that more than 95 percent of them stop before the second wave.
R-033 asks Konfidence to measure that share.
A fast lane deploys to early environments before approval (R-035).
R-032 sets more than 5000 distinct landscapes as the end goal.
R-015 and R-032 together put about 200 projects on one landscape, and D-048 accepts that sharing.

## Stage 0 closed on 2026-12-10

D-047 answered Q-036, the last question that blocked the stage.
D-032 to D-044 closed Q-001 on the same day.
`open-questions.md` lists what the later stages still need.
