# Runtime specification

**Version:** 0.2.0 · **Status:** draft · **Decisions:** D-170, D-177 to D-179, D-182, D-183, D-186, D-209 to D-215, D-218, D-221
**Implementation plan:** `docs/design/build-plan.md`, phase 1

The runtime starts the components of one control-plane process, connects them to the core, and stops them.
Engineers and AI agents read it before they add a component, a port, or a configuration section.
The package `konfidence.cloud/internal/runtime` implements it, and `konfidence run` calls it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/internal/runtime`. "A component" means one entry of the registry, such as `core` or `builder`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Process | One running `konfidence run <component>...` command. |
| Component | A named part of the control plane that the registry starts, such as `builder` (D-191). |
| Registry | The list of components a binary knows, with their start order (D-182). |
| Single-binary mode | A process that runs `all` components (D-177). |
| Split mode | A deployment where each process runs some components, and the core runs apart from them. |
| API port | The public, the bridge, or the internal port of the core (D-179). |
| Operations port | The port of every process for liveness, readiness, and metrics (D-186). |
| Core transport | The `connect.Transport` that a component uses for every call to the core. |
| Request-path component | A component that answers synchronous calls of the core, such as the issuer (D-221). |
| Drain | The steps between SIGTERM and the exit of a process. |

## 3. A component reaches the core through one transport

```text
single-binary mode                          split mode

┌─ process: run all ─────────────┐          ┌─ process: run builder ─┐
│ builder ─┐                     │          │ builder                │
│ signer  ─┼─ connectinprocess ─►│ core     │   │ core transport      │
│ …       ─┘                     │  │       │   │ TLS, gRPC           │
│                                │  ▼       └───┼────────────────────┘
│                  :8443 :8444 :8445 :9090      ▼
└────────────────────────────────┘          :8445 of any core replica
```

The component code is the same in both modes. Only the core transport differs.

## 4. Each component registers a name, its dependencies, and a constructor

```go
type Component struct {
	Name      string
	DependsOn []string
	New       func(ctx context.Context, env Env) (Service, error)
}

type Service interface {
	Run(ctx context.Context) error
	Ready() error
}

type Env struct {
	Config  Section
	Core    connect.Transport
	Servers *Servers // non-nil only for the core
	Logger  *slog.Logger
}

func NewRegistry(components ...Component) (*Registry, error)
func (r *Registry) Run(ctx context.Context, names []string, cfg *Config) error
```

- A component name MUST be one lowercase word, and the registry MUST reject a duplicate.
- `NewRegistry` MUST reject a dependency cycle and a dependency on an unknown name.
- `Run` MUST accept a list of names, or the single name `all` (D-183).
- `Run` MUST start only the named components. A dependency outside the list is reached through the core transport.
- `Run` MUST reject a name twice in one list.
- `Service.Run` MUST block until its context ends or the service fails.
- `Service.Ready` MUST return nil only when the service can take work.

## 5. The core owns the three API ports

```go
type Servers struct {
	Public   *connect.Server
	Bridge   *connect.Server
	Internal *connect.Server
}
```

| Port | Default | Serves | Behind |
| --- | --- | --- | --- |
| public | 8443 | UI, `kden`, CI, Terraform, REST through Vanguard (D-165, D-171) | ingress |
| bridge | 8444 | bridges (D-172) | gateway that balances held sync calls (D-213) |
| internal | 8445 | every other component (D-170) | cluster service |
| operations | 9090 | `/livez`, `/readyz`, `/metrics` (D-215) | cluster only |

- A process that runs `core` MUST open all three API ports (D-179).
- A process without `core` MUST NOT open the public or the bridge port.
- A process that runs a request-path component MUST open the internal port for it (D-221).
- Every process MUST open the operations port (D-186).
- Only the core MAY register handlers on `Servers.Public` and `Servers.Bridge`.
- A request-path component MAY register handlers on `Servers.Internal`, for its own service only.
- `connecthttp.Mount` MUST serve each server, so each API port speaks Connect, gRPC, and gRPC-Web (D-170).

## 6. A component listens only for the core

- A component other than the core MUST reach the core only through `Env.Core`.
- A component MUST NOT accept a call from any caller but the core (D-117).
- Only a request-path component MAY accept calls, and only on the internal port (D-221).
- A component that needs a synchronous answer from another component MUST ask the core.
- A component with asynchronous work MUST receive its jobs through a stream that it opens to the core (D-209).
- A component MUST subscribe only to its own queue. No generic worker exists (D-218).
- The job hand-off spec states the stream, the queue, and the retry rules.

## 7. Every transport is in-process or TLS

| The process runs `core` | `Env.Core` is |
| --- | --- |
| yes | `connectinprocess.New(servers.Internal)` |
| no | a gRPC client to `core.address`, with TLS |

- In-process calls MUST pass the same server interceptors as network calls. connect-go v2.1.0 does so through `Server.Call`.
- In-process calls MUST NOT share message memory. The default `ProtoCopy` of `connectinprocess` deep-copies every message.
- The core MUST reach a request-path component the same way: in-process in one process, otherwise through `<component>.address` with TLS.
- A component MUST NOT detect which transport it holds.
- In single-binary mode the signer runs beside the core (D-177). D-079 and D-127 then do not hold.

## 8. Every hop to the core speaks TLS in production

- Each API port MUST serve TLS when its section names a certificate and a key.
- Each client of the core MUST present a client certificate when its section names one.
- The internal port of a request-path component MUST require a client certificate of the core.
- A process MUST reload every certificate and key through `certwatcher` from `sigs.k8s.io/controller-runtime` (D-213).
- A client MUST wrap `CertWatcher.GetCertificate` as `tls.Config.GetClientCertificate`.
- A port without TLS MUST say so in the configuration with `tls: disabled`, and the process MUST log a warning.
- The operations port MAY run without TLS. It serves no data of a project.

## 9. One YAML file configures every process

```yaml
core:
  address: core-internal.konfidence.svc:8445
  tls: { cert: /tls/client.crt, key: /tls/client.key, ca: /tls/ca.crt }
servers:
  public:     { address: ":8443", tls: { cert: /tls/public.crt, key: /tls/public.key } }
  bridge:     { address: ":8444", tls: { cert: /tls/bridge.crt, key: /tls/bridge.key } }
  internal:   { address: ":8445", tls: { cert: /tls/internal.crt, key: /tls/internal.key, clientCA: /tls/ca.crt } }
  operations: { address: ":9090" }
database:
  url: ${KONFIDENCE_DATABASE_URL}
builder:
  concurrency: ${BUILDER_CONCURRENCY:-4}
```

- One file MUST configure every process. Each component reads only its own section (D-214).
- The sections `core`, `servers`, and `database` belong to the runtime. A component MUST NOT use these names.
- The runtime MUST reject an unknown key anywhere in the file, so a typo fails at start.
- A scalar value MAY hold `${NAME}` or `${NAME:-default}`. The runtime replaces it with the environment variable `NAME`.
- The runtime MUST expand variables after it parses the YAML, and only in scalar values.
- An unset variable without a default MUST stop the start, with the key and the variable name.
- `$${` MUST yield a literal `${`.
- `konfidence config validate` MUST run the same parse, expansion, and checks as `konfidence run`.
- `konfidence config defaults` MUST print every key with its default.

## 10. A process starts in dependency order and reports ready once

1. Parse, expand, and check the configuration.
2. Open the operations port. `/livez` answers 200, and `/readyz` answers 503.
3. Build the core transport.
4. Call `New` of each named component, dependencies first.
5. Open the API ports, when the process runs `core`.
6. Call `Run` of each service.
7. Answer 200 on `/readyz` once `Ready` of every service returns nil (D-215).

- A failure in steps 1 to 5 MUST stop the process with a non-zero exit code before it reports ready.
- `/readyz` MUST answer 503 again when one service stops being ready.
- `/livez` MUST answer 200 while the process runs and has not started to drain.

## 11. One failed component stops the process

- `Service.Run` that returns while its context still runs counts as a failure, even with a nil error.
- On a failure, the runtime MUST cancel every other service and drain the process (D-210).
- The process MUST then exit with a non-zero code and log the component and its error.

## 12. A process drains within 30 seconds

| Step | Action |
| --- | --- |
| 1 | SIGTERM or SIGINT arrives, or a component fails. `/readyz` answers 503. |
| 2 | Held sync calls on the bridge port end at once with `unavailable`, so bridges reconnect elsewhere (D-211). |
| 3 | The API ports stop accepting calls. Unary calls in flight finish. |
| 4 | The runtime cancels the services in the reverse start order. |
| 5 | The process exits with 0 after a signal, or with 1 after a failure. |

- The drain MUST end within 30 s from step 1 (D-211). After 30 s the process MUST exit with 1.
- A component MUST hand an unfinished job back to its queue in step 4. The job hand-off spec states how.
- The Helm chart MUST set `terminationGracePeriodSeconds` above 30, so Kubernetes never kills a drain.

## 13. Conformance is tested through the binary and the registry

- Tests MUST start `konfidence run` or `Registry.Run` and assert what an operator sees: ports, status codes, exit codes, and logs.
- Tests MUST use realistic components, such as a builder that takes one job from a core in the same process.

| Outcome | Test |
| --- | --- |
| `run all` answers a public call and reports ready | start, call the public port, read `/readyz` |
| `run builder` without a core opens no API port | start, dial 8443 to 8445, expect refusal |
| the issuer refuses a caller without the certificate of the core | start `run issuer`, call 8445 with another certificate, expect refusal |
| a failed component stops the process | a component that fails after start, expect exit 1 |
| SIGTERM ends a held sync call and exits within 30 s | hold a sync call, send SIGTERM, time the exit |
| a typo in the configuration stops the start | unknown key, expect exit 1 and the key in the log |
| an unset variable stops the start | `${MISSING}`, expect exit 1 and the variable name |
| a renewed certificate reaches new connections | replace the files, open a call, read the peer certificate |

## 14. The runtime changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a component | yes | Register it, then add its section and its Helm deployment. |
| Add a configuration key with a default | yes | Add it with the default, then document it in `config defaults`. |
| Drop a configuration key | no | Ignore it with a warning for one release, then reject it. |
| Change a default port | no | Set the old port in Helm first, then change the default. |
| Rename a component | no | Register both names for one release, then drop the old one. |

## 15. Version 0.2.0 does not cover these cases

- How a component proves its identity to the core. Protocol design (phase 5) decides it.
- The stream, the queue kinds, and the retry rules of jobs. The job hand-off spec decides them (D-209).
- Reloading the CA bundle. `certwatcher` reloads only a certificate and its key.
- Whether the gateway passes TLS through on the bridge port (Q-302).
- The runtime of `konfidence-bridge` and of the adapters.
- Logs and metrics names. The telemetry spec decides them.

## Appendix A. Example: one builder in split mode

The repository has no component code yet. This example shows the intended call, not real code.

```text
$ konfidence run builder --config /etc/konfidence/config.yaml
level=INFO msg="operations port open" address=:9090
level=INFO msg="core transport ready" address=core-internal.konfidence.svc:8445 tls=true
level=INFO msg="component started" component=builder
level=INFO msg="process ready" components=builder
```
