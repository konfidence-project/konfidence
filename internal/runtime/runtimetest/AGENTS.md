# internal/runtime/runtimetest

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- Create the fake core with `runtimetest.NewCore(GinkgoTB())`. It cleans up after the spec.
- Register fake services of the core on `core.Server()` with the generated `Register<Service>Handler`.
- Call the `New` of the component with `core.Env(name)` or `core.RequestPathEnv(name)`, then `core.Start(svc)`.
- Enqueue jobs with `core.Jobs().Enqueue(draft)`, and read their state with `Eventually`.
- Reach a request-path component through `core.Dial(name)`, as the core would.
- Assert outcomes: job states and stored results. Never count calls.
