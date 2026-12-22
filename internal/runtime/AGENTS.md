# internal/runtime

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Each component exports `Component()`, built with `Define`, `DefineRequestPath`, or `DefineCore`, and a typed config with defaults.
- Wire `internal/` packages with plain constructors in `New`. Code below `New` takes interfaces, never the runtime.
- A worker gets `Env`, a request-path component `RequestPathEnv`, the core `CoreEnv`. Only the core can `Dial`.
- Build generated clients on `Env.Core` or on a `Dial` client. Never build a transport.
- Only the core opens the public and bridge ports. A request-path component opens the internal port only without the core beside it.
- The core adds REST, the UI, and other plain HTTP routes on `CoreEnv.Public`. The runtime mounts the public Connect server on it.
- The core section holds `address`, `listen`, and `upstreams.<component>.address`. A request-path section holds `listen`. `identity` names the certificate of the pod.
- The runtime refuses `core.upstreams` and `listen` of a request-path section until split mode exists (section 8.1).
- `identity` names each component of the pod in a URI SAN. The core authorizes internal calls through its compiled access table.
- `CallerComponents` names the caller of an internal service: from the process, or from the URI SAN of the client certificate. No header names a caller.
- Without `identity`, the core opens no internal port, and `core.listen.internal` stops the start (D-805, D-806).
- The public port refuses cross-origin calls that change data, through `http.CrossOriginProtection`.
- A process expands and checks only its own sections. `konfidence config validate` checks all of them.
- The top-level key `publicURL` names the address of the installation. The runtime checks it and hands it to every component. Commands read it with `LoadPublicURL`.
- Until split mode, a request-path component runs only in the process of the core, and `Dial` is in-process.
- Metrics go through the OpenTelemetry meter in the environment, to `/metrics` and to OTLP.
- A client of the core resolves `core.address` to every replica and spreads calls round-robin.
- A client of the core sends the lease of `runtime.WithLease` in the header `Konfidence-Lease`.
- One failed component stops the process. A drain stops every other component first, then the core, within 30 s.
- Test only outcomes someone would notice (TC-39), and test components against `runtimetest`.
- A client from `Dial` refuses a call inside a database transaction of the core (D-300).
