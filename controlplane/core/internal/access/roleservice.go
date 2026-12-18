package access

import (
	"context"
	"fmt"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	"konfidence.cloud/api/konfidence/access/v1alpha1/accessv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/publicid"

	"github.com/google/uuid"
)

// RoleService tells a member what they may do (access §9.1). It reads the
// directory that Check puts into the context.
type RoleService struct {
	accessv1alpha1connect.UnimplementedRoleServiceHandler
}

var _ accessv1alpha1connect.RoleServiceHandler = (*RoleService)(nil)

// NewRoleService returns the role service.
func NewRoleService() *RoleService { return &RoleService{} }

// ListRoles returns the five built-in roles in the order of access §6.
func (*RoleService) ListRoles(context.Context, *accessv1alpha1.ListRolesRequest) (*accessv1alpha1.ListRolesResponse, error) {
	res := &accessv1alpha1.ListRolesResponse{}
	for _, r := range Roles() {
		res.Roles = append(res.Roles, &accessv1alpha1.RoleInfo{
			Role:             r.Proto(),
			Permissions:      Permissions(r),
			OrganisationOnly: r == Administrator,
		})
	}
	return res, nil
}

// GetMyAccess returns the roles, the permissions, and can_invite of the caller
// on the organisation, or on the project when the request names one.
func (*RoleService) GetMyAccess(ctx context.Context, req *accessv1alpha1.GetMyAccessRequest) (*accessv1alpha1.GetMyAccessResponse, error) {
	caller, d, err := memberFrom(ctx)
	if err != nil {
		return nil, err
	}
	org, err := publicid.Parse(publicid.Organisation, req.GetOrganisationId())
	if err != nil {
		return nil, errNotFound()
	}
	var project uuid.UUID
	if req.GetProjectId() != "" {
		if project, err = publicid.Parse(publicid.Project, req.GetProjectId()); err != nil {
			return nil, errNotFound()
		}
	}

	orgScope := Scope{OrganisationID: org}
	orgPerms, err := permissionsOn(ctx, d, caller, orgScope)
	if err != nil {
		return nil, err
	}
	grants, err := d.Grants(ctx, caller.AccountID, org)
	if err != nil {
		return nil, fmt.Errorf("read bindings: %w", err)
	}
	res := &accessv1alpha1.GetMyAccessResponse{
		OrganisationRole: strongest(grants, uuid.Nil).Proto(),
	}
	if project == uuid.Nil {
		res.Permissions = ordered(orgPerms)
		res.CanInvite = orgPerms[roleBind]
		return res, nil
	}

	projectScope := Scope{OrganisationID: org, ProjectID: project}
	projectPerms, err := effective(ctx, projectScope)
	if err != nil {
		return nil, err
	}
	res.ProjectRole = strongest(grants, project).Proto()
	res.Permissions = ordered(projectPerms)
	res.CanInvite = orgPerms[roleBind]
	if !res.CanInvite && projectPerms[roleBind] {
		if res.CanInvite, err = d.ProjectOwnersInvite(ctx, org); err != nil {
			return nil, fmt.Errorf("read organisation settings: %w", err)
		}
	}
	return res, nil
}

// strongest returns the first role in the order of access §6 among the
// bindings on one scope, or "" for none.
func strongest(grants []Grant, project uuid.UUID) Role {
	var best Role
	for _, g := range grants {
		if g.ProjectID == project && (best == "" || rank(g.Role) < rank(best)) {
			best = g.Role
		}
	}
	return best
}

// ordered lists the permissions in catalogue order.
func ordered(perms permissionSet) []string {
	var out []string
	for _, p := range catalogue {
		if perms[p] {
			out = append(out, p)
		}
	}
	return out
}
