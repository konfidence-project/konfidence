# controlplane/core/internal/member

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `member` owns `MemberService` and no table. It calls the exported functions of `account`, `binding`, `organisation`, and `login`.
- The token is the proof for the anonymous calls. It travels in the body only.
- Call the issuer outside every transaction. Never store or log a plain password.
- A finish call writes everything in one transaction: `organisation.Lock` or the account lock first, then `account.UseLink`.
- Accepting an invite writes the membership and the binding of the invite. An existing binding keeps its role.
- An invite never changes an existing account. The person logs in to it and calls `JoinOrganisation`.
- `CreateInvite` binds an existing member to a project at once, refuses one on the organisation, and else creates a link.
- The answer for an address without a membership is the same with and without an account (D-782).
- The handler checks `role.bind` on the scope of an invite, D-441, and the switch of D-784.
- Removal and reset need sudo mode. "Log out everywhere" does not. Nobody removes themself or the last Administrator.
- Removal deletes the bindings, then the membership, and ends the sessions only at the last membership.
- An Administrator resets only a member without another membership. A superadmin resets any member, in sudo mode.
- A finished reset replaces all login data and ends every session. An unfinished one changes nothing.
- `FinishPassword` returns the recovery codes once.
- Lists parse `filter` through `listfilter`, with the fields of section 6a.
- Log IDs only. These lines are no audit log.
- Test outcomes through the public API, as section 8 lists.
