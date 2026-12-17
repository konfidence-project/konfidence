# controlplane/core/internal/member

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `member` owns `MemberService` and no table. It calls the exported functions of `account`, `binding`, `organisation`, and `login`.
- The token is the proof for the anonymous calls. It travels in the body only.
- Call the issuer outside every transaction. Never store or log a plain password.
- A finish call writes everything in one transaction: lock the organisation or the account first, then call `account.UseLink`.
- An invite never changes an existing account. The person logs in to it and calls `JoinOrganisation`.
- A finished reset replaces all login data and ends every session. An unfinished one changes nothing.
- `FinishPassword` returns the recovery codes once.
- Log IDs only.
- Test outcomes through the public API, as section 8 lists.
