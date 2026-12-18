# controlplane/core/internal/request

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `request` owns `request.request` and exports nothing. Only `Do` reads and writes it.
- Call `Do` inside the transaction of the handler, after the access check. Put every write of the change into `run`.
- `Do` locks the key (caller, method, request ID) with an advisory lock first. A parallel retry waits.
- The hash covers the deterministic protobuf encoding without `request_id`. Another hash answers `REQUEST_ID_REUSED`.
- A record lives 24 hours. `Do` deletes up to 100 expired records and skips locked ones.
- Never call `Do` for a method whose response holds a token, a password, or a link (D-656).
- Test outcomes through `CreateProject`, as section 8 lists.
