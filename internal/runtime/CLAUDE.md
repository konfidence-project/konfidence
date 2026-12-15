# internal/runtime

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Register a component with a name, its dependencies, and a constructor. `konfidence run` starts only the named ones.
- Only the core opens the public and bridge ports. Every process opens the operations port 9090.
- A component calls the core only through `Env.Core`, and never detects its transport.
- Only a request-path component, such as the issuer, serves the internal port. Only the core may call it, with its client certificate.
- Every hop to the core speaks TLS in production. Reload certificates through `certwatcher`.
- One YAML file configures every process. Each component reads its own section. Unknown keys fail the start.
- One failed component stops the process. A drain ends within 30 s.
- Test the outcomes an operator checks: ports, status codes, exit codes, and logs.
