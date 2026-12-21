# Organisation specification

**Version:** 0.4.0 · **Status:** draft · **Decisions:** D-302, D-306, D-393, D-402, D-477, D-538, D-568, D-637. Also D-641, D-643, D-648, D-652, D-656, D-657, D-659, D-677, D-678, D-679. Also D-687, D-784, D-799, D-903, D-1207
**Implementation plan:** `docs/plans/06-projects-and-roles.md`

The capability `organisation` owns the organisations of an installation.
A superadmin creates an organisation and gets the invite link for its first administrator.
An Administrator reads and changes the settings of the organisation.
Engineers and AI agents read this spec before they change an organisation or refer to one.
The package `konfidence.cloud/controlplane/core/internal/organisation` implements it.

## 1. Key words follow RFC 2119

Key words in capitals follow RFC 2119 and RFC 8174. They are MUST, MUST NOT, SHOULD, SHOULD NOT, and MAY.

"The implementation" means `konfidence.cloud/controlplane/core/internal/organisation`.
"A client" means the UI or any other caller of the public port.

## 2. Each term has one meaning

| Term | Meaning |
| --- | --- |
| Organisation | The tenant that holds projects, landscapes, and people. |
| Slug | The short name that starts every path of the organisation (D-402). The UI calls it "Address". |
| Reserved slug | A slug that the UI or the API needs as a path (D-637). |
| First administrator | The person whom the first invite names. |
| Active administrator | A member with an Administrator binding on the organisation (binding spec §2). |
| Invite link | The URL `<publicURL>/invite#<token>`, backed by a link row of `account` with the kind `invite`. |
| Organisation settings | The values of one organisation that an Administrator changes. The name and the slug are not settings. |
| Invite switch | The setting "Project owners may add people to their projects" (D-784). |

## 3. One call creates the organisation and its invite

```text
superadmin ── CreateOrganisation(name, slug, e-mail) ──► organisation
                                                           │ InTx
                                                           ├─► organisation.organisation   INSERT
                                                           ├─► account.CreateInvite        link row, token
                                                           └─► keyset.Begin                rotation row, job RotateKeyset
superadmin ◄── organisation, link (shown once) ────────────┘
```

- The organisation and its invite MUST commit in one transaction. Neither exists without the other.
- The same transaction MUST call `Begin` of `keyset`, which enqueues the first `RotateKeyset` (keyset spec §7, D-903).
- `organisation` MUST own the schema `organisation` with the table `organisation`, and no other table.
- `organisation` MUST write links only through `account.CreateInvite`.
- `organisation` MUST read links, addresses, and bindings only through the columns that `account/exports.sql` and `binding/exports.sql` grant.
- `exports.sql` MUST grant the columns `id`, `name`, and `slug` of `organisation.organisation`.

```go
// Exists reports whether the organisation exists. The forwarder of the keyring asks it (keyring spec §7).
func Exists(ctx context.Context, q db.Reader, id uuid.UUID) (bool, error)

type Organisation struct {
	ID   uuid.UUID
	Name string
	Slug string
}

// Find returns the organisation, or ErrNotFound.
func Find(ctx context.Context, q db.Reader, id uuid.UUID) (Organisation, error)

// ListOfMember returns the organisations of one account, ordered by name.
func ListOfMember(ctx context.Context, q db.Reader, accountID uuid.UUID) ([]Organisation, error)

// Lock locks the row until the transaction ends. Each call that uses or replaces an invite takes it first.
func Lock(ctx context.Context, tx db.Tx, id uuid.UUID) error

type Settings struct {
	OrganisationID      uuid.UUID
	ProjectOwnersInvite bool
	Version             int64
}

// FindSettings returns the settings, or ErrNotFound. member and access read the invite switch through it.
func FindSettings(ctx context.Context, q db.Reader, id uuid.UUID) (Settings, error)
```

## 4. One table holds the organisations

`organisation.organisation`, with the common columns of db spec §7 and `version`:

| Column | Type | Constraint |
| --- | --- | --- |
| `name` | `text` | `NOT NULL`, 1 to 100 characters |
| `slug` | `text` | `NOT NULL`, `UNIQUE`, 3 to 63 characters, the pattern of section 5 |
| `project_owners_invite` | `boolean` | `NOT NULL DEFAULT false`, the invite switch (D-784) |

- Two organisations MAY share a name (D-643).
- The slug MUST NOT change (D-637). No function of the implementation updates it.
- An update of a setting MUST set `version = version + 1` and filter on the version of the etag (db spec §7).
- `project_owners_invite` MUST NOT be exported. Other packages read it through `FindSettings`.

## 5. A slug is short, lowercase, and free

```abnf
slug  = part *( "-" part )     ; 3 to 63 characters
part  = 1*( %x61-7A / DIGIT )  ; a-z and 0-9
```

- The core MUST refuse the reserved slugs of D-637 and `new` (D-643):
  `account`, `admin`, `api`, `assets`, `auth`, `invite`, `licenses`, `login`, `mcp`, `new`, `reset`, and `setup`.
- `account` joins the list in 0.3.0, because the account settings live at `/account` (D-749, D-800).
  No organisation can hold it before the first release (D-773).
- A reserved and a taken slug MUST answer the same code, reason, and message.
- The list of reserved slugs MUST live in one place of the implementation.

## 6. OrganisationService serves superadmins

```proto
package konfidence.organisation.v1alpha1;

// proto/konfidence/organisation/v1alpha1/organisation_service.proto
// Every method carries OPEN_SUPERADMIN.
service OrganisationService {
  rpc ListOrganisations(ListOrganisationsRequest) returns (ListOrganisationsResponse);                   // GET  /api/v1alpha1/organisations
  rpc GetOrganisationBySlug(GetOrganisationBySlugRequest) returns (GetOrganisationBySlugResponse);       // GET  /api/v1alpha1/organisations:bySlug
  rpc CreateOrganisation(CreateOrganisationRequest) returns (CreateOrganisationResponse);                // POST /api/v1alpha1/organisations
  rpc CreateInviteLink(CreateInviteLinkRequest) returns (CreateInviteLinkResponse);                      // POST /api/v1alpha1/organisations/{organisation_id}:createInviteLink
}

message Organisation {
  string id = 1;                                // org_…
  string name = 2;
  string slug = 3;
  google.protobuf.Timestamp create_time = 4;
  repeated Administrator administrators = 5;
}
message Administrator {
  string email = 1;
  AdministratorState state = 2;
  google.protobuf.Timestamp invite_expire_time = 3;   // only for an invite
  string account_id = 4;                              // acc_…, only for an active administrator
}
enum AdministratorState {
  ADMINISTRATOR_STATE_UNSPECIFIED = 0;
  ADMINISTRATOR_STATE_INVITED = 1;
  ADMINISTRATOR_STATE_INVITE_EXPIRED = 2;
  ADMINISTRATOR_STATE_ACTIVE = 3;
}
message InviteLink {
  string url = 1;                               // holds the token
  string email = 2;
  google.protobuf.Timestamp expire_time = 3;
}

message ListOrganisationsRequest { int32 page_size = 1; string page_token = 2; }
message ListOrganisationsResponse { repeated Organisation organisations = 1; string next_page_token = 2; int32 total_size = 3; }
message GetOrganisationBySlugRequest { string slug = 1; }
message GetOrganisationBySlugResponse { Organisation organisation = 1; }
message CreateOrganisationRequest {
  string name = 1;                              // 1 to 100 characters, not only spaces
  string slug = 2;                              // section 5
  string administrator_email = 3;               // an address of up to 254 characters
}
message CreateOrganisationResponse { Organisation organisation = 1; InviteLink invite_link = 2; }
message CreateInviteLinkRequest { string organisation_id = 1; }
message CreateInviteLinkResponse { InviteLink invite_link = 1; }

enum OrganisationErrorReason { ORGANISATION_ERROR_REASON_UNSPECIFIED = 0; SLUG_UNAVAILABLE = 1; ADMINISTRATOR_ACTIVE = 2; }
```

- `ListOrganisations` MUST page by ID, as public API spec §7 states. IDs grow with time, so the oldest organisation comes first.
- `administrators` MUST hold each active administrator. Without one, it MUST hold the current invite.
- `CreateInviteLink` MUST take the lock on the row of the organisation first.
- `CreateInviteLink` MUST answer `ADMINISTRATOR_ACTIVE` once the organisation has an active administrator (D-687).
- `CreateInviteLink` MUST create the link for the address that the current invite names, and end that invite (D-648).
- A superadmin MUST NOT be able to change that address (D-659).
- An invite MUST count as expired from its `expires_at` on, by the clock of the database.
- Only `CreateOrganisation` and `CreateInviteLink` MUST return the URL of a link. No read returns it.
- Neither call MUST take a `request_id` (D-656).
- The core MUST NOT log a name, a slug, an address, or a link. It logs IDs only (D-652):

| Line at INFO | Attributes |
| --- | --- |
| `organisation created` | `organisation_id`, `by_account_id` |
| `invite link created` | `organisation_id`, `by_account_id` |

| Failure | Code | Reason |
| --- | --- | --- |
| a field breaks its rule | `invalid_argument` | `INVALID_REQUEST` |
| the slug is taken or reserved | `already_exists` | `SLUG_UNAVAILABLE` |
| the organisation has an active administrator | `failed_precondition` | `ADMINISTRATOR_ACTIVE` |
| no organisation has this slug or ID | `not_found` | `NOT_FOUND` |

## 7. OrganisationSettingsService serves Administrators

```proto
package konfidence.organisation.v1alpha1;

// proto/konfidence/organisation/v1alpha1/organisation_settings_service.proto
service OrganisationSettingsService {
  rpc GetOrganisationSettings(GetOrganisationSettingsRequest) returns (GetOrganisationSettingsResponse);          // GET   /api/v1alpha1/organisations/{organisation_id}/settings
  rpc UpdateOrganisationSettings(UpdateOrganisationSettingsRequest) returns (UpdateOrganisationSettingsResponse);  // PATCH /api/v1alpha1/organisations/{settings.organisation_id}/settings
}

message OrganisationSettings {
  string organisation_id = 1;                   // org_…
  bool project_owners_invite = 2;               // D-784, false by default
  string etag = 3;                              // from version
}

message GetOrganisationSettingsRequest { string organisation_id = 1; }
message GetOrganisationSettingsResponse { OrganisationSettings settings = 1; }
message UpdateOrganisationSettingsRequest { OrganisationSettings settings = 1; google.protobuf.FieldMask update_mask = 2; }
message UpdateOrganisationSettingsResponse { OrganisationSettings settings = 1; }
```

| Method | Access rule | Extra rule |
| --- | --- | --- |
| `GetOrganisationSettings` | `Permission{organisation.read, organisation_id}` | |
| `UpdateOrganisationSettings` | `Permission{organisation.edit, settings.organisation_id}` | etag and mask (D-538) |

- `update_mask` MUST name only `project_owners_invite`. Another path or an empty mask answers `INVALID_REQUEST`.
- A stale etag MUST answer `aborted` with `STALE_ETAG` (public API §8).
- The update MUST take effect for the next invite. An invite sent before stays valid.
- The Terraform provider sets the switch, and the UI shows it on the Invites tab (D-784).
- The switch MUST NOT become a configuration key. It belongs to one organisation, not to the installation.
- A superadmin MUST reach neither method, because both carry a permission (access spec §8).
- The core MUST log `organisation settings updated` at INFO with `organisation_id` and `by_account_id`.

| Failure | Code | Reason |
| --- | --- | --- |
| the mask names another field, or is empty | `invalid_argument` | `INVALID_REQUEST` |
| the caller is no member of the organisation | `not_found` | `NOT_FOUND` |
| the caller is a member without the permission | `permission_denied` | `PERMISSION_DENIED` |
| the etag is stale | `aborted` | `STALE_ETAG` |

## 8. Conformance is tested through the public API

| Outcome | Test |
| --- | --- |
| a superadmin creates an organisation | create it, expect it in the list with its administrator as invited, and a link under `/invite#` |
| an address that is taken is refused | create two organisations with one slug, expect `SLUG_UNAVAILABLE` and one organisation |
| an address that the UI needs is refused | create one with the slug `login`, expect `SLUG_UNAVAILABLE` |
| an unusable address is refused | create one with the slug `-acme`, expect `INVALID_REQUEST` that names the field |
| a new link ends the earlier one | create a new link, expect only the new token to be live in the database, with 7 days |
| an invite that ran out shows as expired | move the expiry into the past, expect `INVITE_EXPIRED`, then a new link shows `INVITED` |
| an administrator who accepted shows as active | accept the invite, expect `ACTIVE` with the account ID, and `ADMINISTRATOR_ACTIVE` from `CreateInviteLink` |
| nobody but a superadmin reads the organisations | list them without a session and as a member, expect `unauthenticated` and `permission_denied` |
| a superadmin pages through many organisations | list 3 organisations with a page size of 2, expect 2 pages without a repeat and a total of 3 |
| the log names no person | create an organisation, expect no address, name, slug, or token in the log |
| a new organisation keeps project owners from inviting | read the settings of a new organisation, expect the switch off |
| an Administrator lets project owners invite | turn the switch on, read it back, expect it on |
| a Project owner cannot change the switch | update as a Project owner, expect `permission_denied` and the switch unchanged |
| two Administrators change the switch from one etag | update twice from the same etag, expect `STALE_ETAG` for the second |
| a superadmin cannot change the switch | update as a superadmin, expect `not_found` (access spec §4) |

## 9. An organisation changes safely in these steps

| Change | Safe in one deploy | How |
| --- | --- | --- |
| Add a state of an administrator | yes | An old UI shows an unknown state without a text. |
| Reserve another slug | no | Check first that no organisation holds it. |
| Change a slug rule | no | Loosen it at any time. Never tighten it, because slugs stay forever. |
| Add a setting | yes | Add the column with a default, the field, and the mask path in one change. |

## 10. Version 0.4.0 does not cover these cases

- Accepting an invite, invites from an Administrator, members, and resets. The [member spec](../member/SPEC.md) fixes them.
- Projects and the last project of a person. The [project spec](../project/SPEC.md) fixes them (D-799).
- Changing the name of an organisation, and deleting an organisation.
- Correcting a wrong address of the first administrator (D-659).
- The usage of an organisation (D-641).
