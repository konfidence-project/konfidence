package member

import (
	"context"
	"errors"
	"unicode/utf8"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/binding"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/listfilter"
	"konfidence.cloud/controlplane/core/internal/organisation"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

const (
	minEmailLen = 3
	maxEmailLen = 254
	roleBind    = "role.bind"
)

// inviteFields is the filter of ListInvites (member spec §6a).
var inviteFields = map[string]listfilter.Ops{"text": listfilter.Contains, "project_id": listfilter.Equal}

type inviteToken struct {
	Email string    `json:"e"`
	ID    uuid.UUID `json:"i"`
	Bind  []byte    `json:"b"`
}

func scopeOfInvite(orgID, projectID uuid.UUID) access.Scope {
	return access.Scope{OrganisationID: orgID, ProjectID: projectID}
}

// authoriseInvite runs the checks of member spec §4a in their order: role.bind
// on the scope, the switch of D-784, then D-441. r reads the switch inside the
// lock of the caller.
func authoriseInvite(ctx context.Context, r db.Reader, scope access.Scope, role access.Role) error {
	if err := access.Allowed(ctx, roleBind, scope); err != nil {
		return err
	}
	if scope.ProjectID != uuid.Nil {
		err := access.Allowed(ctx, roleBind, access.Scope{OrganisationID: scope.OrganisationID})
		if connect.CodeOf(err) == connect.CodePermissionDenied {
			settings, err := organisation.FindSettings(ctx, r, scope.OrganisationID)
			if errors.Is(err, organisation.ErrNotFound) {
				return errNotFound()
			}
			if err != nil {
				return err
			}
			if !settings.ProjectOwnersInvite {
				return errInviteNotAllowed()
			}
		} else if err != nil {
			return err
		}
	}
	return access.Holds(ctx, scope, role)
}

func (s *Service) inviteLink(token account.Token, link account.Link, email string) *memberv1alpha1.InviteLink {
	return &memberv1alpha1.InviteLink{
		Url:        s.linkURL("invite", token),
		Email:      email,
		ExpireTime: timestamppb.New(link.ExpiresAt),
	}
}

// CreateInvite runs the steps of member spec §6a.
func (s *Service) CreateInvite(ctx context.Context, req *memberv1alpha1.CreateInviteRequest) (*memberv1alpha1.CreateInviteResponse, error) {
	orgID, err := organisationIDOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	email := req.GetEmail()
	if n := utf8.RuneCountInString(email); n < minEmailLen || n > maxEmailLen {
		return nil, errInvalid("email", "email must have 3 to 254 characters")
	}
	role := access.RoleFromProto(req.GetRole())
	if role == "" {
		return nil, errInvalid("role", "role is required")
	}
	var projectID uuid.UUID
	if req.GetProjectId() != "" {
		if projectID, err = publicid.Parse(publicid.Project, req.GetProjectId()); err != nil {
			return nil, errInvalid("project_id", "project_id is invalid")
		}
	}
	if role == access.Administrator && projectID != uuid.Nil {
		return nil, errAdministratorOnProject()
	}
	scope := scopeOfInvite(orgID, projectID)
	caller := access.CallerFrom(ctx)

	var (
		resp    = &memberv1alpha1.CreateInviteResponse{}
		created *binding.Binding
		linkID  uuid.UUID
	)
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := organisation.Lock(ctx, tx, orgID); errors.Is(err, organisation.ErrNotFound) {
			return errNotFound()
		} else if err != nil {
			return err
		}
		if err := authoriseInvite(ctx, tx, scope, role); err != nil {
			return err
		}
		if role == access.Administrator {
			if err := access.RequireSudo(ctx); err != nil {
				return err
			}
		}

		existing, err := account.FindMemberByEmail(ctx, tx, email)
		isMember := err == nil
		if err != nil && !errors.Is(err, account.ErrAccountNotFound) {
			return err
		}
		if isMember {
			_, err := account.FindMembership(ctx, tx, existing.ID, orgID)
			if errors.Is(err, account.ErrMembershipNotFound) {
				isMember = false
			} else if err != nil {
				return err
			}
		}
		if isMember && projectID == uuid.Nil {
			return errAlreadyMember()
		}
		if isMember {
			b, err := binding.Create(ctx, tx, binding.Binding{
				AccountID:      existing.ID,
				OrganisationID: orgID,
				ProjectID:      uuid.NullUUID{UUID: projectID, Valid: true},
				Role:           role,
			})
			if errors.Is(err, binding.ErrExists) {
				return errBindingExists()
			}
			if err != nil {
				return err
			}
			created = &b
			resp.Result = &memberv1alpha1.CreateInviteResponse_Binding{Binding: toBinding(b, existing.Name, existing.Email)}
			return nil
		}

		token, link, err := account.CreateInvite(ctx, tx, account.Invite{
			OrganisationID: orgID,
			Email:          email,
			Role:           string(role),
			ProjectID:      projectID,
			CreatedBy:      caller.AccountID,
		})
		if err != nil {
			return err
		}
		linkID = link.ID
		resp.Result = &memberv1alpha1.CreateInviteResponse_InviteLink{InviteLink: s.inviteLink(token, link, email)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	by := publicid.Format(publicid.Account, caller.AccountID)
	if created != nil {
		s.log.InfoContext(ctx, "member bound by invite",
			"binding_id", publicid.Format(publicid.Binding, created.ID),
			"account_id", publicid.Format(publicid.Account, created.AccountID),
			"organisation_id", publicid.Format(publicid.Organisation, orgID),
			"project_id", projectAttr(projectID),
			"by_account_id", by)
		return resp, nil
	}
	s.log.InfoContext(ctx, "invite created",
		"invite_id", publicid.Format(publicid.Invite, linkID),
		"organisation_id", publicid.Format(publicid.Organisation, orgID),
		"role", string(role),
		"project_id", projectAttr(projectID),
		"by_account_id", by)
	return resp, nil
}

func toInvite(i account.Invite) *memberv1alpha1.Invite {
	out := &memberv1alpha1.Invite{
		Id:          publicid.Format(publicid.Invite, i.ID),
		Email:       i.Email,
		Role:        access.Role(i.Role).Proto(),
		ProjectName: i.ProjectName,
		InviterName: i.InviterName,
		ExpireTime:  timestamppb.New(i.ExpiresAt),
		Expired:     i.Expired,
	}
	if i.ProjectID != uuid.Nil {
		out.ProjectId = publicid.Format(publicid.Project, i.ProjectID)
	}
	return out
}

// ListInvites lists the invites that nobody used or ended, ordered by address, then by ID.
func (s *Service) ListInvites(ctx context.Context, req *memberv1alpha1.ListInvitesRequest) (*memberv1alpha1.ListInvitesResponse, error) {
	orgID, err := organisationIDOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	size, err := pageSizeOf(req.GetPageSize())
	if err != nil {
		return nil, err
	}
	f, err := listfilter.Parse(req.GetFilter(), inviteFields)
	if err != nil {
		return nil, err
	}
	// The request field and the filter both narrow the list (member spec §6a).
	var projects []uuid.UUID
	for _, v := range f.Values("project_id") {
		id, err := publicid.Parse(publicid.Project, v)
		if err != nil {
			return nil, errInvalid("filter", "project_id is invalid")
		}
		projects = append(projects, id)
	}
	var requested uuid.UUID
	if req.GetProjectId() != "" {
		if requested, err = publicid.Parse(publicid.Project, req.GetProjectId()); err != nil {
			return nil, errInvalid("project_id", "project_id is invalid")
		}
		projects = append(projects, requested)
	}
	bind := bindOf(orgID.String(), req.GetProjectId(), req.GetFilter())
	var after inviteToken
	if tok := req.GetPageToken(); tok != "" {
		if after, err = decodeToken(tok, bind, func(t inviteToken) []byte { return t.Bind }); err != nil {
			return nil, err
		}
	}

	// A Project owner reads the invites of their project, an Administrator all of them.
	if requested != uuid.Nil {
		err = access.Allowed(ctx, roleBind, scopeOfInvite(orgID, requested))
	} else {
		err = access.Allowed(ctx, "organisation.read", scopeOfInvite(orgID, uuid.Nil))
	}
	if err != nil {
		return nil, err
	}

	resp := &memberv1alpha1.ListInvitesResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		invites, total, err := account.ListInvites(ctx, r, orgID,
			account.InviteFilter{EmailPatterns: f.Patterns("text"), ProjectIDs: projects},
			account.InviteCursor{Email: after.Email, ID: after.ID}, size+1)
		if err != nil {
			return err
		}
		resp.TotalSize = int32(total) //nolint:gosec // an organisation holds far fewer than 2^31 invites
		if len(invites) > size {
			invites = invites[:size]
			last := invites[size-1]
			if resp.NextPageToken, err = encodeToken(inviteToken{Email: last.Email, ID: last.ID, Bind: bind}); err != nil {
				return err
			}
		}
		for _, i := range invites {
			resp.Invites = append(resp.Invites, toInvite(i))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// storedInvite finds the invite inside the lock of the organisation. An invite
// of another organisation and an ended one are not found.
func storedInvite(ctx context.Context, tx db.Tx, orgID, id uuid.UUID) (account.Invite, error) {
	if err := organisation.Lock(ctx, tx, orgID); errors.Is(err, organisation.ErrNotFound) {
		return account.Invite{}, errNotFound()
	} else if err != nil {
		return account.Invite{}, err
	}
	inv, err := account.FindInvite(ctx, tx, id)
	if errors.Is(err, account.ErrLinkInvalid) || (err == nil && inv.OrganisationID != orgID) {
		return account.Invite{}, errNotFound()
	}
	return inv, err
}

func inviteIDOf(id string) (uuid.UUID, error) {
	inv, err := publicid.Parse(publicid.Invite, id)
	if err != nil {
		return uuid.Nil, errInvalid("invite_id", "invite_id is invalid")
	}
	return inv, nil
}

// RenewInvite replaces an invite by a new one with the same address, role, and scope.
func (s *Service) RenewInvite(ctx context.Context, req *memberv1alpha1.RenewInviteRequest) (*memberv1alpha1.RenewInviteResponse, error) {
	orgID, err := organisationIDOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	id, err := inviteIDOf(req.GetInviteId())
	if err != nil {
		return nil, err
	}
	caller := access.CallerFrom(ctx)

	var (
		resp  = &memberv1alpha1.RenewInviteResponse{}
		newID uuid.UUID
	)
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		old, err := storedInvite(ctx, tx, orgID, id)
		if err != nil {
			return err
		}
		role := access.Role(old.Role)
		if err := authoriseInvite(ctx, tx, scopeOfInvite(orgID, old.ProjectID), role); err != nil {
			return err
		}
		if role == access.Administrator {
			if err := access.RequireSudo(ctx); err != nil {
				return err
			}
		}
		// CreateInvite ends the old invite in this transaction (D-778).
		token, link, err := account.CreateInvite(ctx, tx, account.Invite{
			OrganisationID: orgID,
			Email:          old.Email,
			Role:           old.Role,
			ProjectID:      old.ProjectID,
			CreatedBy:      caller.AccountID,
		})
		if err != nil {
			return err
		}
		newID = link.ID
		resp.InviteLink = s.inviteLink(token, link, old.Email)
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "invite renewed",
		"invite_id", publicid.Format(publicid.Invite, newID),
		"ended_invite_id", publicid.Format(publicid.Invite, id),
		"organisation_id", publicid.Format(publicid.Organisation, orgID),
		"by_account_id", publicid.Format(publicid.Account, caller.AccountID))
	return resp, nil
}

// EndInvite ends an invite. Its link then opens nothing.
func (s *Service) EndInvite(ctx context.Context, req *memberv1alpha1.EndInviteRequest) (*memberv1alpha1.EndInviteResponse, error) {
	orgID, err := organisationIDOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	id, err := inviteIDOf(req.GetInviteId())
	if err != nil {
		return nil, err
	}
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		inv, err := storedInvite(ctx, tx, orgID, id)
		if err != nil {
			return err
		}
		if err := authoriseInvite(ctx, tx, scopeOfInvite(orgID, inv.ProjectID), access.Role(inv.Role)); err != nil {
			return err
		}
		if err := account.EndInvite(ctx, tx, id); errors.Is(err, account.ErrLinkInvalid) {
			return errNotFound()
		} else if err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "invite ended",
		"invite_id", publicid.Format(publicid.Invite, id),
		"organisation_id", publicid.Format(publicid.Organisation, orgID),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &memberv1alpha1.EndInviteResponse{}, nil
}
