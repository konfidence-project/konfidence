# controlplane/core/internal/setup

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `GetSetupState` is anonymous and answers even with a stale or invalid credential.
- It answers `SETUP_PHASE_REQUIRED` while no superadmin exists.
- Once a superadmin exists, every method answers `not_found` with `SETUP_CLOSED`, checked on each call.
- Test outcomes through the public API, as section 6 lists.
