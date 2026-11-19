# Test your deployer

Use `kden-conformance` to check your deployer against the
[Konfidence deployer specification](specs/deployer.md). You provide a working
application artifact and deployment-target configuration; the suite derives its
test cases from those inputs and manages test namespaces and cleanup.

The guide below walks through a local run using the Kubernetes Landscape
Orchestrator's Helm support. For another deployer, use its artifact type, artifact
and target configuration. Test each supported artifact type in a separate invocation.
A complete Konfidence control plane is not required.

## 1. Build the runner

Run these commands from the root of your `konfidence` checkout, with
[Hermit](https://cashapp.github.io/hermit/) installed:

```sh
source ./bin/activate-hermit
make build-conformance
./bin/kden-conformance version
```

The binary is written to `bin/kden-conformance`. The `version` command prints its
build metadata as JSON.

## 2. Prepare your test cluster and deployer

Use a dedicated test cluster: conformance checks create, modify and delete
resources, and the deployer may also change resources in its target runtime.

Before running the suite:

- Install the Konfidence CRDs matching the runner version.
- Install or start the deployer you want to test.
- Prepare the deployer's dependencies and any runtime dependencies of your test
  application.
- Use a kubeconfig that permits namespace creation/deletion, Secret
  creation/reading, and the operations required by the scenarios.

Check which cluster your commands will use:

```sh
kubectl config current-context
kubectl cluster-info
```

The runner uses `KUBECONFIG`, if set, otherwise `~/.kube/config`, and selects its
`current-context`. To use a different file for a run, pass
`--kubeconfig ./conformance.kubeconfig`.

### Example: run your local Kubernetes Landscape Orchestrator

With a sibling `../kubernetes-landscape-orchestrator` checkout, prepare Gateway API,
Flux and the Konfidence CRDs:

```sh
make -C ../kubernetes-landscape-orchestrator install-deps install-konfidence-crds
```

Those targets do **not** start the deployer. In a separate terminal, run your local
deployer code against the same cluster:

```sh
cd ../kubernetes-landscape-orchestrator
source ./bin/activate-hermit
make run
```

Keep that process running while you execute the suite. If you already installed
the deployer in the cluster, use that instance instead of starting another copy.

## 3. Prepare a preset namespace

Create these resources in your test cluster:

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

Provide exactly one annotated artifact ConfigMap and DeploymentTarget, regardless
of their names. Choose a small OCM artifact with exactly one `konfidence-manifest`
and the resources required by your deployer. Task manifests are not required.
Use an OCI tag or digest; the artifact type must match the target's `artifactType`.

The suite copies the DeploymentTarget and every preset Secret and ConfigMap into
a fresh namespace for each test. Source resources remain unchanged; cluster-assigned
metadata and status are not copied.

## 4. Run the suite

From your `konfidence` checkout:

```sh
./bin/kden-conformance run \
  --preset-namespace conformance-helm \
  --report-dir ./conformance-results
```

Replace the example image with your own artifact when testing another application
or deployer. To run directly from source, replace `./bin/kden-conformance` with
`go run ./cmd/kden-conformance`.

Use `./bin/kden-conformance run --help` to see the available inputs. Calling the
binary without a subcommand shows help and does not execute tests.

### If your target needs configuration or credentials

Add the deployer-specific `parameters` to your DeploymentTarget. For example:

```yaml
spec:
  artifactType: app.example.com
  parameters:
    kind: Secret
    name: target-credentials
```

Create the referenced Secret or ConfigMap in the preset namespace using the
format expected by your deployer. Supporting resources need no annotations or
separate reference lists.

### If your OCM registry requires authentication

Create a Secret in the preset namespace containing `.dockerconfigjson` or
`.ocmconfig` data. For example:

```yaml
apiVersion: v1
kind: Secret
metadata:
  name: conformance-registry
  namespace: conformance-helm
type: kubernetes.io/dockerconfigjson
stringData:
  .dockerconfigjson: |
    {"auths":{"registry.example.com":{"auth":"<base64-encoded-username:password>"}}}
```

Replace the registry and credential placeholder, then apply the Secret to your
cluster. Registry credentials are resolved from each test namespace's copies.
Without registry Secrets, access is anonymous; local Docker configuration is
not loaded implicitly.

Keep Secret manifests out of version control. Use only trusted kubeconfigs:
exec authentication can run external programs.

## 5. Inspect the results and iterate

Read the console summary and the files in your report directory:

| File | Use |
| --- | --- |
| `junit.xml` | Open structured results in a JUnit-compatible test-report viewer |
| `report.json` | Inspect detailed Ginkgo scenario results and failures |

Failed checks, suite setup/cleanup failures and report-writing failures return a
non-zero exit status. Invalid arguments or preset discovery failures occur before the
suite starts and do not produce suite reports. Check the executed-scenario count:
a run without executed checks does not establish conformance.

After changing your deployer, restart or redeploy it and repeat the same command.
Use a new `--report-dir` to retain earlier results; reusing a directory overwrites
the report files. Treat reports as potentially sensitive because they may contain
assertion output or environment details.

The suite requests deletion of its namespaces after use, including after failed
checks. Kubernetes completes deletion asynchronously. If cleanup fails, inspect
the namespace named in the error before removing any remaining test resources.

## If you are changing the conformance tool itself

Run its implementation tests from the `konfidence` repository root:

```sh
make test-conformance-impl
```

These are Ginkgo/Gomega tests of the CLI, input handling and runner. They do
**not** test your installed deployer. Use `kden-conformance run` for that.

Scenario definitions live in [`internal/conformance/suite`](../internal/conformance/suite).
The normative contract remains in [`specs/deployer.md`](specs/deployer.md).
