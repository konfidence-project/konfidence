package access

import (
	"slices"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
)

// Role is the name of a built-in role, as the database stores it (access §6).
type Role string

// The five built-in roles, in the order of access §6.
const (
	Administrator  Role = "administrator"
	ProjectOwner   Role = "project_owner"
	ProductManager Role = "product_manager"
	Developer      Role = "developer"
	Viewer         Role = "viewer"
)

// Roles returns the built-in roles in the order of access §6, which is the
// order of every list of roles.
func Roles() []Role {
	return []Role{Administrator, ProjectOwner, ProductManager, Developer, Viewer}
}

// catalogue lists every permission in the order of access §5. Lists of
// permissions follow it, so an answer does not depend on map order.
var catalogue = []string{
	"organisation.read",
	"organisation.edit",
	"webhook.edit",
	"role.edit",
	"role.bind",
	"serviceaccount.edit",
	"project.create",
	"project.read",
	"project.edit",
	"grant.request",
	"application.read",
	"application.edit",
	"rollout.edit",
	"values.edit",
	"release.create",
	"promotion.start",
	"promotion.pause",
	"promotion.cancel",
	"landscape.read",
	"landscapegroup.edit",
	"landscape.manage",
	"key.edit",
	"gate.override",
}

const (
	projectRead = "project.read"
	roleBind    = "role.bind"
)

// rolePermissions is the table of access §6.
var rolePermissions = map[Role]map[string]bool{
	Administrator: set(catalogue...),
	ProjectOwner: set(
		"role.bind", "project.read", "application.read", "landscape.read",
		"project.edit", "grant.request",
		"application.edit", "values.edit", "release.create", "promotion.start", "promotion.pause", "promotion.cancel",
		"rollout.edit",
	),
	ProductManager: set(
		"project.read", "application.read", "landscape.read",
		"application.edit", "values.edit", "release.create", "promotion.start", "promotion.pause", "promotion.cancel",
		"rollout.edit",
	),
	Developer: set(
		"project.read", "application.read", "landscape.read",
		"application.edit", "values.edit", "release.create", "promotion.start", "promotion.pause", "promotion.cancel",
	),
	Viewer: set("project.read", "application.read", "landscape.read"),
}

// Permissions returns the permissions of a built-in role in catalogue order.
// An unknown role holds none.
func Permissions(r Role) []string {
	held := rolePermissions[r]
	var out []string
	for _, p := range catalogue {
		if held[p] {
			out = append(out, p)
		}
	}
	return out
}

// Proto returns the proto enum value of the role.
func (r Role) Proto() accessv1alpha1.Role {
	switch r {
	case Administrator:
		return accessv1alpha1.Role_ROLE_ADMINISTRATOR
	case ProjectOwner:
		return accessv1alpha1.Role_ROLE_PROJECT_OWNER
	case ProductManager:
		return accessv1alpha1.Role_ROLE_PRODUCT_MANAGER
	case Developer:
		return accessv1alpha1.Role_ROLE_DEVELOPER
	case Viewer:
		return accessv1alpha1.Role_ROLE_VIEWER
	}
	return accessv1alpha1.Role_ROLE_UNSPECIFIED
}

// RoleFromProto returns the role of a proto enum value, or "" for
// ROLE_UNSPECIFIED.
func RoleFromProto(r accessv1alpha1.Role) Role {
	for _, role := range Roles() {
		if role.Proto() == r {
			return role
		}
	}
	return ""
}

// rank orders roles as access §6 does. An unknown role sorts last.
func rank(r Role) int {
	if i := slices.Index(Roles(), r); i >= 0 {
		return i
	}
	return len(Roles())
}
