# Test your deployer

Run `kden-conformance` against the [deployer specification](specs/deployer.md).
Provide a working OCM artifact and DeploymentTarget; the suite copies the preset
into isolated test namespaces and requests cleanup afterward.

## Prerequisites

- A dedicated test cluster with the Konfidence CRDs and your deployer running.
- A kubeconfig with permission to manage test namespaces and their resources.
- A small, working artifact matching the deployer's artifact type.
- A reachable, disposable destination with working deployment and cleanup credentials.

A complete Konfidence control plane is not required. Use a disposable destination:
the suite deploys the sample and exercises recovery by default. Dummy credentials
are not a complete conformance preset. Test copies must not overwrite each other's
runtime resources.

## Build

From the repository root, with [Hermit](https://cashapp.github.io/hermit/) installed:

```sh
source ./bin/activate-hermit
make build-conformance
```

## Prepare a preset

Create a namespace containing exactly one annotated artifact ConfigMap and one
annotated DeploymentTarget:

```yaml
apiVersion: v1
kind: Namespace
metadata:
  name: conformance-helm
---
apiVersion: v1
kind: ConfigMap
metadata:
  name: conformance-artifact
  namespace: conformance-helm
  annotations:
    konfidence.cloud/conformance: artifact
data:
  artifactReference: ghcr.io/konfidence-project/example-app/component-descriptors/github.com/konfidence-project/example-app/interviews:0.1.0-9c3afb4
---
apiVersion: konfidence.cloud/v1alpha1
kind: DeploymentTarget
metadata:
  name: conformance-target
  namespace: conformance-helm
  annotations:
    konfidence.cloud/conformance: deployment-target
spec:
  artifactType: helm.konfidence.cloud
```

Replace the artifact reference and target configuration for your deployer. The
artifact must contain exactly one `konfidence-manifest`; OCI tags and digests are
supported. The sample must run without tasks; task manifests are ignored.
Run each supported artifact type separately.

If the target needs parameters, reference a Secret or ConfigMap in the same
namespace:

```yaml
spec:
  artifactType: app.example.com
  parameters:
    kind: Secret
    name: target-credentials
```

For private registries, add a Secret containing `.dockerconfigjson` or `.ocmconfig`.
Local Docker credentials are not loaded. All preset Secrets and ConfigMaps are
copied per test; the source resources remain unchanged.

## Run

```sh
./bin/kden-conformance run \
  --preset-namespace conformance-helm \
  --report-dir ./conformance-results
```

The runner uses the current kubeconfig context. Override it with `--kubeconfig`.
Use `--timeout` (default `2m`) and `--cleanup-timeout` (default `1m`) to adjust
timeouts. See `run --help` for all options.

`--timeout` must exceed 20 seconds to accommodate two fixed 10-second observation
windows, regardless of the label filter. Shorter or equal values are rejected
before setup; allow additional time for setup, deployment, and recovery.

Select tests with `--label-filter '0026'`, a set with
`--label-filter '0026 || 0027'`, or the whole target group with
`--label-filter 'DeploymentTarget'`. Use `--label-filter 'ArtifactDeployment'`
for artifact scenarios. Omit the flag to run all tests.

## Results

Read the console summary, `conformance-results/junit.xml`, or
`conformance-results/report.json`. Failures return a non-zero exit status.
Reusing a report directory overwrites its reports.

Tests requiring a parameter reference skip when none is configured. A passing run
does not establish coverage of the entire specification; runtime preservation and
adoption checks are not included. Reports may contain sensitive environment details.
The suite deletes ArtifactDeployments and waits for completion before deleting
their namespace, target, or credentials. If artifact cleanup fails, it retains the
namespace and access configuration for investigation. Reported readiness is not
independent verification of runtime health.

## Development

```sh
make test-conformance-impl
```

These tests validate the runner, not an installed deployer. Scenarios live in
[`internal/conformance/suite`](../internal/conformance/suite).
