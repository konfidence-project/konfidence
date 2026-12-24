package access

import (
	"context"
	"errors"
	"fmt"
	"slices"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/apierror"
)

type permissionSet map[string]bool

func directoryFrom(ctx context.Context) (Directory, error) {
	d, ok := ctx.Value(directoryKey{}).(Directory)
	if !ok {
		return Directory{}, errors.New("access: the context carries no directory, so Check did not run")
	}
	return d, nil
}

// permissionsOn returns the union of the permissions of every binding of the
// caller on the scope chain of s (access §7). It answers not_found for a caller
// without membership, for a project of another organisation, and for a project
// that the caller cannot read (access §8, D-442). The organisation of a project
// scope MUST be set and verified by the caller.
func permissionsOn(ctx context.Context, d Directory, caller Caller, s Scope) (permissionSet, error) {
	member, err := d.IsMember(ctx, caller.AccountID, s.OrganisationID)
	if err != nil {
		return nil, fmt.Errorf("check membership: %w", err)
	}
	if !member {
		return nil, errNotFound()
	}
	grants, err := d.Grants(ctx, caller.AccountID, s.OrganisationID)
	if err != nil {
		return nil, fmt.Errorf("read bindings: %w", err)
	}
	perms := permissionSet{}
	for _, g := range grants {
		if !counts(g, s) {
			continue
		}
		for _, p := range Permissions(g.Role) {
			perms[p] = true
		}
	}
	if s.ProjectID != uuid.Nil && !perms[projectRead] {
		return nil, errNotFound()
	}
	return perms, nil
}

// counts reports whether a binding lies on the scope chain of s. A role on a
// project counts on that project. A role on the organisation counts on every
// project, but on the organisation itself only Administrator counts, because
// only Administrators hold the permissions of the organisation (access §6, §10.1).
func counts(g Grant, s Scope) bool {
	if g.ProjectID == uuid.Nil {
		return s.ProjectID != uuid.Nil || g.Role == Administrator
	}
	return g.ProjectID == s.ProjectID && g.Role != Administrator
}

// memberFrom returns the member behind a request, or the error of access §8 for any
// other caller.
func memberFrom(ctx context.Context) (Caller, Directory, error) {
	d, err := directoryFrom(ctx)
	if err != nil {
		return Caller{}, Directory{}, err
	}
	caller := CallerFrom(ctx)
	switch caller.Kind {
	case Anonymous:
		return Caller{}, Directory{}, errUnauthenticated()
	case Superadmin:
		return Caller{}, Directory{}, errNotFound()
	}
	return caller, d, nil
}

// effective verifies the scope that a handler names, then returns the
// permissions of the caller on it.
func effective(ctx context.Context, s Scope) (permissionSet, error) {
	caller, d, err := memberFrom(ctx)
	if err != nil {
		return nil, err
	}
	if s.ApplicationID != uuid.Nil {
		project, org, err := applicationChain(ctx, d, s.ApplicationID)
		if err != nil {
			return nil, err
		}
		if project != s.ProjectID || org != s.OrganisationID {
			return nil, errNotFound()
		}
	} else if s.ProjectID != uuid.Nil {
		org, err := projectOrganisation(ctx, d, s.ProjectID)
		if err != nil {
			return nil, err
		}
		if org != s.OrganisationID {
			return nil, errNotFound()
		}
	}
	if s.LandscapeID != uuid.Nil {
		org, err := landscapeOrganisation(ctx, d, s.LandscapeID)
		if err != nil {
			return nil, err
		}
		if org != s.OrganisationID {
			return nil, errNotFound()
		}
	}
	return permissionsOn(ctx, d, caller, s)
}

// Allowed fails unless the caller holds the permission on the scope. A handler
// calls it for an RPC with a Member rule whose scope lies in the stored object,
// and for a second object of a request (access §4). It answers not_found or
// permission_denied as access §8 says.
func Allowed(ctx context.Context, permission string, s Scope) error {
	perms, err := effective(ctx, s)
	if err != nil {
		return err
	}
	if !perms[permission] {
		return errDenied("permission missing")
	}
	return nil
}

// Holds fails with ROLE_NOT_GRANTABLE unless the caller holds every permission
// of the role on the scope (access §10, D-441).
func Holds(ctx context.Context, s Scope, r Role) error {
	perms, err := effective(ctx, s)
	if err != nil {
		return err
	}
	held := Permissions(r)
	if len(held) == 0 {
		return notGrantable()
	}
	for _, p := range held {
		if !perms[p] {
			return notGrantable()
		}
	}
	return nil
}

// HoldsOnAnyProject reports whether the caller holds the permission on the
// organisation or on any project of it (access §9, D-919). A caller without a
// membership in the organisation gets not_found.
func HoldsOnAnyProject(ctx context.Context, permission string, organisationID uuid.UUID) (bool, error) {
	caller, d, err := memberFrom(ctx)
	if err != nil {
		return false, err
	}
	member, err := d.IsMember(ctx, caller.AccountID, organisationID)
	if err != nil {
		return false, fmt.Errorf("check membership: %w", err)
	}
	if !member {
		return false, errNotFound()
	}
	grants, err := d.Grants(ctx, caller.AccountID, organisationID)
	if err != nil {
		return false, fmt.Errorf("read bindings: %w", err)
	}
	for _, g := range grants {
		// A project grant never counts for Administrator, as in counts.
		if g.ProjectID != uuid.Nil && g.Role == Administrator {
			continue
		}
		if slices.Contains(Permissions(g.Role), permission) {
			return true, nil
		}
	}
	return false, nil
}

// IsOrganisationAdministrator checks the caller's current organisation binding,
// not the union of permissions of other roles (access §4, D-966).
func IsOrganisationAdministrator(ctx context.Context, organisationID uuid.UUID) (bool, error) {
	caller, d, err := memberFrom(ctx)
	if err != nil {
		return false, err
	}
	member, err := d.IsMember(ctx, caller.AccountID, organisationID)
	if err != nil {
		return false, fmt.Errorf("check membership: %w", err)
	}
	if !member {
		return false, errNotFound()
	}
	grants, err := d.Grants(ctx, caller.AccountID, organisationID)
	if err != nil {
		return false, fmt.Errorf("read bindings: %w", err)
	}
	for _, g := range grants {
		if g.ProjectID == uuid.Nil && g.Role == Administrator {
			return true, nil
		}
	}
	return false, nil
}

func notGrantable() error {
	return apierror.New(connect.CodePermissionDenied, accessv1alpha1.AccessErrorReason_ROLE_NOT_GRANTABLE, "you may not grant a role with more permissions than you hold")
}
