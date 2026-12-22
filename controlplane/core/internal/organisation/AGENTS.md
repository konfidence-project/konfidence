# controlplane/core/internal/organisation

The full rules are in [`SPEC.md`](SPEC.md). These are the short form.

- `organisation` owns the table `organisation.organisation`, `OrganisationService`, and `OrganisationSettingsService`.
- Every method of `OrganisationService` is for superadmins. The settings need `organisation.read` or `organisation.edit`.
- Create the organisation and its invite in one transaction. Write the link only through `account.CreateInvite`.
- `CreateOrganisation` calls `keyset.Begin` in that transaction, so the first keyset job exists with the organisation.
- A slug has 3 to 63 characters and never changes. A taken and a reserved slug both answer `SLUG_UNAVAILABLE`.
- `CreateInviteLink` locks the organisation, ends the earlier invite, and keeps its address. It refuses once an administrator is active.
- `Lock` comes first in every transaction that uses or replaces an invite.
- The switch `project_owners_invite` is off by default. Update it with the etag and that one mask path. Others read it through `FindSettings`.
- Only the two create calls return a link. Never log a name, a slug, an address, or a link.
- Test outcomes through the public API, as section 8 lists.
