# Runtime specification

**Version:** 0.11.0 · **Status:** draft · **Decisions:** D-170, D-177–D-179, D-183, D-186, D-209–D-215, D-218, D-221–D-281. Also D-300, D-587, D-593, D-597, D-600, D-602, D-645, D-653, D-664, D-671, D-742, D-743
**Implementation plan:** `docs/design/build-plan.md`, phase 2

The runtime starts the components of one control-plane process, connects them, and stops them.
Engineers and AI agents read it before they add a component, a port, or a configuration key.
The package `konfidence.cloud/internal/runtime` implements it, and `konfidence run` calls it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/internal/runtime`. "A component" means one entry of the registry, such as `core` or `builder`.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Process | One running `konfidence run <component>...` command. |
| Component | A named part of the control plane that the runtime starts, such as `builder` (D-191). |
| Registry | The list of components that `konfidence run` passes to the runtime. |
| Worker | A component that only calls the core, such as the builder. |
| Request-path component | A component that answers synchronous calls of the core, such as the issuer (D-221). |
| Environment | The value that the runtime hands to the constructor of a component (D-226). |
| Identity | The certificate of a pod. It serves the internal port and goes with every internal call (D-232). |
| Single-binary mode | A process that runs `all` components (D-177). |
| Split mode | A deployment where each process runs some components, and the core runs apart from them. |
| Operations port | The port of every process for liveness, readiness, and metrics (D-186). |
| Drain | The steps between SIGTERM and the exit of a process. |
| Public URL | The address of the installation in the top-level key `publicURL`, such as `https://konfidence.example.com` (D-602). |

## 3. A component reaches the core through one client

```text
single-binary mode                          split mode

┌─ process: run all ─────────────┐          ┌─ process: run builder ─┐
│ builder ─┐                     │          │ builder                │
│ signer  ─┼─ connectinprocess ─►│ core     │   │ Env.Core            │
│ …       ─┘                     │  │       │   │ TLS with identity   │
│ issuer ◄── connectinprocess ───┤  │       └───┼────────────────────┘
│                  :8443 :8444 :8445 :9090      ▼
└────────────────────────────────┘          core.address: any core replica
```

The component code is the same in both modes. Only the transport inside the client differs.

## 4. Each component registers a typed configuration and a constructor

```go
type Component struct{ /* unexported */ }

func Define[C any](name string, defaults C, fn func(context.Context, Env, C) (Service, error)) Component
func DefineRequestPath[C any](name string, defaults C, fn func(context.Context, RequestPathEnv, C) (Service, error)) Component
func DefineCore[C any](defaults C, fn func(context.Context, CoreEnv, C) (Service, error)) Component

type Service interface {
	Run(ctx context.Context) error
	Ready() error
}

// HandlersOnly returns a Service for a component whose work is only its handlers.
func HandlersOnly() Service

func Run(ctx context.Context, configPath string, names []string, registry []Component) error

// DrainDeadline returns the time of the hard exit once the drain has started.
func DrainDeadline(ctx context.Context) (time.Time, bool)
```

- The root package of each component MUST export `func Component() runtime.Component`.
- `cmd/konfidence` MUST list every component in one function and pass the list as the registry.
- A component name MUST be one lowercase word. `DefineCore` names its component `core`.
- `Run` MUST accept any list of components. Keys beside other components are the operator's choice (D-259).
- `Run` MUST reject a duplicate name in the registry, an unknown name, and a name twice in one list.
- `Run` MUST accept a list of names, or the single name `all` (D-183).
- Components declare no dependencies (D-224).
- `Service.Run` MUST block until its context ends or the service fails.
- `Service.Ready` MUST return nil only when the service can take work.
- A component MUST wire its `internal/` packages through plain constructors in its function `New` (D-222).
- Code below `New` MUST depend on interfaces, such as the generated `<Service>Client`, never on the runtime.

## 5. Each kind of component gets its own environment

```go
type Env struct {
	Name      string          // the name of the component, such as "builder"
	Core      *connect.Client // interceptors of the runtime applied
	PublicURL *url.URL        // publicURL, nil while the key is empty
	Logger    *slog.Logger    // carries component=<name>
	Meter     metric.Meter    // go.opentelemetry.io/otel/metric, scoped to the component
}

type RequestPathEnv struct {
	Env
	Internal *connect.Server // the services of this component only
}

type CoreEnv struct {
	Servers   *Servers
	Public    *http.ServeMux // the mux of the public port, for routes that are no Connect service
	Dial      func(component string) (*connect.Client, error)
	PublicURL *url.URL // publicURL, nil while the key is empty
	Logger    *slog.Logger
	Meter     metric.Meter
}

type Servers struct {
	Public   *connect.Server
	Bridge   *connect.Server
	Internal *connect.Server
}
```

- The runtime MUST hand `Env` to a worker, `RequestPathEnv` to a request-path component, and `CoreEnv` to the core (D-226).
- `Env.Name` MUST hold the registered name of the component. `internal/jobs` checks queue owners with it.
- `Env.Core` MUST carry the client interceptors of the runtime (D-225).
- `Env.PublicURL` and `CoreEnv.PublicURL` MUST hold the checked value of `publicURL`, or nil while it is empty (section 11.3).
- A component that needs the public URL MUST fail its constructor while it is nil, with an error that names `publicURL`.
- `CoreEnv.Dial` MUST return an error for a name that is not a request-path component.
- Only the core MAY register handlers on `Servers.Public` and `Servers.Bridge`.
- The core MAY register plain HTTP handlers on `CoreEnv.Public`, such as REST, the UI, and reserved routes (D-593).
- The runtime MUST mount `Servers.Public` on `CoreEnv.Public` with `connecthttp.Mount`, and serve that mux on the public port.
- A path that no Connect service claims MUST fall through to the handlers of `CoreEnv.Public`.
- A request-path component MUST register only its own services on `RequestPathEnv.Internal`.
- A generated client MUST wrap `Env.Core` or a client from `Dial`. A component MUST NOT build a transport itself.

```go
func MarkTransaction(ctx context.Context) context.Context
func InTransaction(ctx context.Context) bool
```

- `db.InTx` of the core MUST mark its context with `MarkTransaction` (D-300).
- A client from `Dial` MUST refuse a call with a marked context, with `failed_precondition`, before it sends anything.

```go
// CallerComponents returns the components that the caller of an internal service of the core names.
// It returns none for a caller that names no component.
func CallerComponents(ctx context.Context) []string

// CallAs returns the interceptor that names the caller on an in-process client.
func CallAs(name string) connect.ClientInterceptor
```

- `CallerComponents` MUST return the registered name for a call through `Env.Core` in the same process (D-653).
- For a call over the network, it MUST return the names of section 10 (D-664).
- No header MUST change its answer for a call in the same process, or for a caller with a certificate.
- Only the runtime and runtimetest MUST call `CallAs`. A component receives its client with the name already set.

## 6. A component listens only for the core

- A component MUST NOT accept a call from any caller but the core (D-117).
- Only a request-path component MAY accept calls (D-221).
- A component that needs a synchronous answer from another component MUST ask the core.
- A component with asynchronous work MUST claim its jobs from the core through `internal/jobs` (D-249).
- A component MUST claim only from its own queues. No generic worker exists (D-218, D-238).
- [`internal/jobs/SPEC.md`](../jobs/SPEC.md) states the calls, the queues, and the retry rules.

## 7. Each process opens only the ports of its components

| Port | Default | Opened by | Configured in |
| --- | --- | --- | --- |
| public | 8443 | the core | `core.listen.public` |
| bridge | 8444 | the core | `core.listen.bridge` |
| internal | 8445 | the core | `core.listen.internal` |
| internal | 8445 | a request-path component without the core in its process | `<component>.listen` |
| operations | 9090 | every process | `operations` |

- A process that runs `core` MUST open the public, the bridge, and the internal port (D-179).
- A process without `core` MUST NOT open the public or the bridge port.
- A request-path component beside the core MUST NOT open a port. The core reaches it in the process.
- Two request-path components in one process without the core MUST NOT share a listen address.
- `connecthttp.Mount` MUST serve each server, so each port speaks Connect, gRPC, and gRPC-Web (D-170).
- The public port MUST pass every request through `http.CrossOriginProtection` of the Go standard library (D-645).
- The origin of `publicURL` MUST be its only trusted origin, when the key is set.
- A refused request MUST answer 403 and reach no handler.
- Every port MUST close a connection that carries no call for 2 minutes (D-597).
- Every port MUST close a connection whose request headers take longer than 10 s.

## 8. A request-path component runs alone or in every core replica

- The core section MUST name each request-path component outside its process under `upstreams.<component>.address` (D-266).
- A process that runs the core MUST reject an upstream for a request-path component in the same process.
- A process that runs the core MUST require an upstream for each request-path component outside it.
- One shared file then forbids a request-path component beside one core replica only (D-227).

### 8.1 Version 0.11.0 runs request-path components in the process of the core only

P2 builds the issuer as the first request-path component (D-600).
Network clients and `Dial` over the network follow with split mode (D-587).

- The runtime MUST build `DefineRequestPath` and `RequestPathEnv` of section 4 and 5.
- `CoreEnv.Dial` MUST return an in-process client for a request-path component in the process of the core.
- That client MUST refuse a call inside a transaction, as section 5 states (D-300).
- The runtime MUST stop a process that runs a request-path component without the core. The error MUST name split mode.
- The runtime MUST stop a process that runs the core without a request-path component of the registry. The error MUST name the component.
- `run all` therefore remains the only way to start the core with the issuer.
- The check of section 10 that a request-path component accepts only a caller that names `core` arrives with split mode.
  In one process only the core holds `Dial`, so no other component can call a request-path component.
- The runtime MUST refuse `core.upstreams` and `<component>.listen` until split mode exists.

## 9. Every client is in-process or TLS

| Client | The target runs in this process | The target runs elsewhere |
| --- | --- | --- |
| `Env.Core` | `connectinprocess.New(Servers.Internal)` | gRPC to `core.address`, with TLS |
| `CoreEnv.Dial(name)` | `connectinprocess.New` on the server of `name` | gRPC to `core.upstreams.<name>.address`, with TLS |

- In-process calls MUST pass the same server interceptors as network calls. connect-go v2.1.0 does so through `Server.Call`.
- In-process calls MUST NOT share message memory. The default `ProtoCopy` of `connectinprocess` deep-copies every message.
- A component MUST NOT detect which transport its client holds.
- A network client of the core MUST resolve the host of `core.address` to every address and spread calls round-robin (D-265).
- It MUST resolve again every 30 s, and drop an address that refuses connections until the next resolve.
- `core.address` therefore names a headless service in Kubernetes.
- Every client of the core MUST send the lease from its context (D-258).
- In single-binary mode the signer runs beside the core (D-177). D-079 and D-127 then do not hold.

## 10. Internal hops speak TLS with the identity of the pod unless identities are off

- The internal port MUST serve the certificate under `identity`, and MUST require a client certificate from `identity.ca`.
- Every internal client MUST present the certificate under `identity`.
- The identity certificate MUST allow both server and client use.
- The Helm chart issues identity certificates through cert-manager, or takes those of the operator (D-276, D-281).
- The runtime MUST NOT depend on who issued a certificate. It reads only the files under `identity`.
- The identity certificate MUST name each component of its process in a URI SAN `spiffe://konfidence/component/<name>`.
- A client of the core MUST refuse a server certificate that does not name `core`.
- In split mode, a request-path component MUST accept only a caller that names `core`, by certificate or by header (section 8.1).
- The public and the bridge port MUST serve their own certificates, because outside clients trust another CA (D-232).
- A process MUST reload every certificate and key through `certwatcher` from `sigs.k8s.io/controller-runtime` (D-213).
- A client MUST wrap `CertWatcher.GetCertificate` as `tls.Config.GetClientCertificate`.
- A public or a bridge port without TLS MUST say so with `tls: disabled`.
- With `tls: disabled`, the port MUST listen on the configured address (D-280).
- A process without an identity certificate MUST say so with `identity: disabled` (D-278).
- With `identity: disabled`, every internal hop MUST run without TLS.
- With `identity: disabled`, the internal port MUST listen on a loopback address only (D-671).
  A loopback address is an IP address of `127.0.0.0/8` or `::1`. A name such as `localhost` does not count (D-743).
- The runtime MUST stop at start for any other address, also for an empty host such as `:8445`.
  The error MUST name the key of the address and `identity`.
- The default address of the internal port MUST be `127.0.0.1:8445`. A process with a certificate sets its own address.
- The process MUST log a warning for each disabled certificate.
- The operations port MAY run without TLS. It serves no data of a project.

The core authorizes each internal call by the component of its caller (D-277).
Version 0.11.0 builds these rules for callers in the process and over the network (D-664):

- The runtime MUST read the components of a network caller from the URI SANs of its peer certificate.
- The runtime MUST put the component of an in-process caller into the context of the call.
- With `identity: disabled`, a client MUST send its component in the header `Konfidence-Component`.
- The runtime MUST read that header only on the internal port, only under `identity: disabled`, and MUST ignore it otherwise.
- With `identity: disabled`, the internal port MUST answer 403 to a request whose `Host` is not a loopback IP address (D-742).
- With `identity: disabled`, the internal port MUST answer 403 to a request with `Origin` or `Sec-Fetch-Site`.
  A web page then cannot reach the port through DNS rebinding.
- The core MUST check every internal call against the access table in `controlplane/core/internal/access`.
- The core MUST answer `permission_denied` to a call that the table does not allow for any component of the caller.
- Only code review changes the access table. No configuration key extends it.

## 11. One YAML file configures every process

```yaml
publicURL:  https://konfidence.example.com
identity:   { cert: /tls/tls.crt, key: /tls/tls.key, ca: /tls/ca.crt }
operations: { address: ":9090" }
telemetry:
  otlp: { endpoint: "${OTEL_COLLECTOR:-}" }

core:
  address: core-internal-headless.konfidence.svc:8445
  listen:
    public:   { address: ":8443", tls: { cert: /tls/public.crt, key: /tls/public.key } }
    bridge:   { address: ":8444", tls: { cert: /tls/bridge.crt, key: /tls/bridge.key } }
    internal: { address: ":8445" }
  database: { url: "${KONFIDENCE_DATABASE_URL}" }
  upstreams:
    issuer: { address: "${ISSUER_ADDRESS:-issuer.konfidence.svc:8445}" }

issuer:
  listen: { address: ":8445" }
  tokenTTL: 15m

builder:
  concurrency: ${BUILDER_CONCURRENCY:-4}
```

- One file MUST configure every process (D-214).
- The top-level keys MUST be `publicURL`, `identity`, `operations`, `telemetry`, and the sections of components of the registry.
- A component MAY have no section. It then runs with its defaults.
- The runtime MUST own `address`, `listen`, and `upstreams` in the core section, and `listen` in a request-path section (D-232, D-266).
- The runtime MUST strip these keys before it decodes a section into the struct of the component.
- The section of a worker MUST NOT hold `address` or `listen`.
- The runtime MUST decode a section into a copy of the defaults with `go.yaml.in/yaml/v4` and `WithKnownFields` (D-230).
- An unknown key anywhere MUST stop the start, with its path.
- After the decode, the runtime MUST call `Validate() error` when the struct implements it (D-223).

### 11.1 Variables expand only in the sections a process uses

- A scalar value MAY hold `${NAME}` or `${NAME:-default}`. The runtime replaces it with the environment variable `NAME`.
- The runtime MUST expand variables after it parses the YAML, and only in scalar values.
- `$${` MUST yield a literal `${`.
- A process MUST expand and check only the top-level keys and the sections of its own components (D-231).
- A process that dials the core MUST expand `core.address` too, but no other key of the core section.
- An unset variable without a default MUST stop the start, with the key and the variable name.

### 11.2 Two commands check the file without a start

```go
// ValidateConfig expands, decodes, and validates every section of the registry.
func ValidateConfig(configPath string, registry []Component) error

// WriteDefaults writes every section of the registry with its defaults, as YAML.
func WriteDefaults(w io.Writer, registry []Component) error

// LoadSection expands, decodes, and validates one section, for a command that starts no process.
func LoadSection[C any](configPath, name string, defaults C) (C, error)

// LoadPublicURL expands and checks publicURL, for a command that starts no process.
// It returns nil while the key is empty.
func LoadPublicURL(configPath string) (*url.URL, error)
```

- `konfidence config validate --config <file>` MUST run the expansion, the decode, and `Validate` for every section of the registry.
- `konfidence config validate` MUST report every unset variable, not only the first.
- `konfidence config defaults` MUST print every section of the registry with its defaults.
- `LoadSection` MUST apply the rules of section 11 to its section, and strip the keys that the runtime owns.
- `konfidence schema migrate` MUST read `core.database.url` through `LoadSection` (D-593).
- `LoadPublicURL` MUST apply the rules of section 11.3.
- A command that prints a link MUST read the public URL through `LoadPublicURL`, such as `konfidence superadmin invite`.

### 11.3 publicURL names the one address of the installation

The runtime owns `publicURL` and hands it to every component (D-602).
Its host is the relying party ID of every passkey. Its origin is the only origin that a passkey accepts.

| Part | Rule |
| --- | --- |
| Scheme | `https`, or `http` with the host `localhost` |
| Host | a DNS name. An IP address is refused, because WebAuthn Level 3 §5.1.3 refuses it. |
| Port | optional |
| Path | empty or `/` |
| User info, query, fragment | refused |

- The runtime MUST expand `publicURL` in every process, as a top-level key (section 11.1).
- A set `publicURL` that breaks a rule of the table MUST stop the start. The error names the key and the rule.
- An empty `publicURL` MUST NOT stop the runtime. The components that need it stop instead (section 5).
- The runtime MUST hand components the URL without a trailing `/`, so a component appends a path directly.
- `konfidence config validate` MUST check `publicURL` by the same rules.

## 12. Each process exports logs and metrics through OpenTelemetry

- The runtime MUST own the OpenTelemetry meter provider, and hand each component a meter scoped to its name (D-229).
- `/metrics` on the operations port MUST serve every meter in the Prometheus format (D-233).
- The runtime MUST also push metrics through OTLP when `telemetry.otlp.endpoint` is not empty.
- The logger of a component MUST carry the attribute `component` with its name.

## 13. A process starts in a fixed order and reports ready once

1. Parse, expand, decode, and check the configuration, including section 8.
2. Open the operations port. `/livez` answers 200, and `/readyz` answers 503.
3. Create the servers: the three of the core, and one per request-path component in the process.
4. Create `Env.Core` and the clients behind `CoreEnv.Dial`.
5. Call the constructor of the core, then of the other named components in registry order (D-224).
6. Open the listeners of section 7.
7. Call `Run` of each service.
8. Answer 200 on `/readyz` once `Ready` of every service returns nil (D-215).

- A failure in steps 1 to 6 MUST stop the process with a non-zero exit code before it reports ready.
- `/readyz` MUST answer 503 again when one service stops being ready.
- `/livez` MUST answer 200 while the process runs and has not started to drain.

## 14. One failed component stops the process

- `Service.Run` that returns while its context still runs counts as a failure, even with a nil error.
- On a failure, the runtime MUST cancel every other service and drain the process (D-210).
- The process MUST then exit with a non-zero code and log the component and its error.

## 15. A process drains within 30 seconds

| Step | Action |
| --- | --- |
| 1 | SIGTERM or SIGINT arrives, or a component fails. `/readyz` answers 503. |
| 2 | Held sync calls on the bridge port end at once with `unavailable`, so bridges reconnect elsewhere (D-211). Every job claim answers empty. |
| 3 | The listeners stop accepting calls. Unary calls in flight finish. |
| 4 | The runtime cancels every service except the core at once, and waits until each `Run` returns (D-262). |
| 4a | The runtime then cancels the core. In-process releases of step 4 still reach it. |
| 5 | The process exits with 0 after a signal, or with 1 after a failure. |

- The drain MUST end within 30 s from step 1 (D-211). After 30 s the process MUST exit with 1.
- `DrainDeadline` MUST return the time of that exit from step 1 on, for every service context.
- A component MUST release an unfinished job in step 4. Section 13 of the jobs spec states how.
- The Helm chart MUST set `terminationGracePeriodSeconds` above 30, so Kubernetes never kills a drain.

## 16. Conformance is tested through the binary and runtimetest

- Tests MUST start `konfidence run` or `runtime.Run` and assert what an operator sees: ports, status codes, exit codes, and logs.
- Rows that start a request-path component apart from the core wait for split mode (section 8.1).
- A component test MUST run the component against the fake core of [`runtimetest`](runtimetest/SPEC.md) (D-228).
- The compiler enforces section 5. No test checks that a worker cannot dial.

| Outcome | Test |
| --- | --- |
| `run all` answers a public call and reports ready | start, call the public port, read `/readyz` |
| `run builder` opens no API port | start, dial 8443 to 8445, expect refusal |
| `run builder` starts without the database variable | unset `KONFIDENCE_DATABASE_URL`, start, expect ready |
| a split installation on one host without certificates builds a release | `run core` and `run builder` with `identity: disabled`, enqueue a build, expect it done |
| the core refuses a builder that calls a procedure of the issuer | call `core` with a builder certificate on a procedure outside its table, expect `permission_denied` |
| a builder with a certificate cannot pose as the issuer | call with a builder certificate and the header `Konfidence-Component: issuer`, expect `permission_denied` |
| the issuer refuses a caller without the certificate of the core | start `run issuer`, call 8445 with another certificate, expect refusal |
| the core refuses an upstream for an issuer in its own process | `run core issuer` with `core.upstreams.issuer`, expect exit 1 |
| a failed component stops the process | a component that fails after start, expect exit 1 |
| SIGTERM ends a held sync call and exits within 30 s | hold a sync call, send SIGTERM, time the exit |
| a typo in the section of a component stops the start | unknown key under `builder`, expect exit 1 and the key path in the log |
| an unset variable stops the start | `${MISSING}` in the section of a named component, expect exit 1 and the variable name |
| `config defaults` prints every component | run it, expect each section with its defaults |
| `/metrics` shows a meter of a component | record a value, read `/metrics` |
| a renewed certificate reaches new connections | replace the files, open a call, read the peer certificate |
| an IP address in `publicURL` stops the start | set `publicURL: https://10.0.0.1`, expect exit 1 and the key |
| `run core` without the issuer stops before split mode | start `run core` with core and issuer in the registry, expect exit 1 and the name `issuer` |
| a foreign web page cannot act for a logged-in person | POST to the public port with `Sec-Fetch-Site: cross-site`, expect 403 and no change |
| a tool without a browser still calls the API | POST to the public port without `Origin` and `Sec-Fetch-Site`, expect the answer of the handler |
| an installation without certificates never opens its internal port to the network | start with `identity: disabled` and `core.listen.internal.address: ":8445"`, expect exit 1 and the key |
| a web page cannot reach the internal port through DNS rebinding | call with `identity: disabled`, the header `Konfidence-Component: issuer`, and `Host: rebind.example:8445`, expect 403 |
| a browser cannot call the internal port | call with `identity: disabled`, the component header, and `Origin`, expect 403. Repeat with `Sec-Fetch-Site` |
| a name for the internal port stops the start | start with `identity: disabled` and `core.listen.internal.address: "localhost:8445"`, expect exit 1 and the key |
| a component without a certificate reaches the core | call with `identity: disabled` and the header `Konfidence-Component: issuer`, expect that the core sees `issuer` |
| a caller that names no component reaches nothing | call `IssuerService` on the internal port without the header, expect `permission_denied` |
| a slow issuer cannot hold a database transaction of the core open | call the issuer inside `InTx`, expect `failed_precondition` and no request at the issuer |

## 17. The runtime changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a component | yes | Add it to the registry, then add its section and its Helm deployment. |
| Add a key with a default to a configuration struct | yes | Add the field and its default. `config defaults` shows it. |
| Drop a configuration key | no | Ignore it with a warning for one release, then reject it. |
| Change a default port | no | Set the old port in Helm first, then change the default. |
| Rename a component | no | Register both names for one release, then drop the old one. |
| Move a request-path component into the core replicas | no | Deploy it beside the core first, then drop its upstream and its own deployment. |

## 18. Version 0.11.0 does not cover these cases

- Proof of the caller with `identity: disabled`. Any process on the same host can name a component (D-671).
- Network clients of the core, `Dial` over the network, and request-path components outside the core process. They follow with split mode (D-587).

- A time limit for a slow request body. It must not end a stream (D-597).
- The values and templates of the Helm chart. Its own spec decides them.
- Reloading the CA bundle. `certwatcher` reloads only a certificate and its key.
- How the core proves a bridge behind a gateway that ends TLS (Q-342).
- The runtime of `konfidence-bridge` and of the adapters.
- Metric names and traces. The telemetry spec decides them.

## Appendix A. Example: the builder in split mode

The repository has no component code yet. The example shows the intended code, not real code.
The service names come from no proto yet.

```go
// controlplane/builder/builder.go
package builder

type Config struct {
	Concurrency int    `yaml:"concurrency"`
	CacheDir    string `yaml:"cacheDir"`
}

func (c Config) Validate() error {
	if c.Concurrency < 1 {
		return errors.New("concurrency must be at least 1")
	}
	return nil
}

func Component() runtime.Component {
	return runtime.Define("builder", Config{Concurrency: 4, CacheDir: "/var/cache/konfidence"}, New)
}

func New(ctx context.Context, env runtime.Env, cfg Config) (runtime.Service, error) {
	releases := releasev1alpha1connect.NewReleaseServiceClient(env.Core)
	b := build.New(releases, render.New(), pull.New(cfg.CacheDir), env.Logger, env.Meter)
	return jobs.Subscribe(env).
		Queue(catalog.Builds, cfg.Concurrency).
		Handle(catalog.BuildRelease.With(b.BuildRelease)).
		Build()
}
```

```text
$ konfidence run builder --config /etc/konfidence/config.yaml
level=INFO msg="operations port open" address=:9090
level=INFO msg="core client ready" address=core-internal-headless.konfidence.svc:8445 replicas=3 tls=true
level=INFO msg="component started" component=builder
level=INFO msg="process ready" components=builder
```
