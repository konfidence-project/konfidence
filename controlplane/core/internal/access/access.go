// Package access decides whether a caller may run an RPC of the core.
package access

import (
	"context"
	"errors"
	"fmt"
	"io"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/types/dynamicpb"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// Scope is the place a permission counts on. ProjectID is zero on the
// organisation. ApplicationID and LandscapeID are zero unless the scope is an
// application (with its ProjectID) or a landscape (D-915).
type Scope struct{ OrganisationID, ProjectID, ApplicationID, LandscapeID uuid.UUID }

// Grant is one binding of a caller: a role on the organisation or on a project.
type Grant struct {
	Role      Role
	ProjectID uuid.UUID // zero on the organisation
}

// Directory reads what the check needs. The core builds it from account,
// binding, project, and organisation, which import this package.
type Directory struct {
	IsMember            func(ctx context.Context, accountID, organisationID uuid.UUID) (bool, error)
	Grants              func(ctx context.Context, accountID, organisationID uuid.UUID) ([]Grant, error)
	ProjectOrganisation func(ctx context.Context, projectID uuid.UUID) (uuid.UUID, error) // ErrScopeNotFound for none
	ProjectOwnersInvite func(ctx context.Context, organisationID uuid.UUID) (bool, error)

	ApplicationProject    func(ctx context.Context, applicationID uuid.UUID) (uuid.UUID, error) // ErrScopeNotFound for none
	LandscapeOrganisation func(ctx context.Context, landscapeID uuid.UUID) (uuid.UUID, error)   // ErrScopeNotFound for none
}

// ErrScopeNotFound is what the lookups of Directory return for a project,
// application, or landscape that does not exist.
var ErrScopeNotFound = errors.New("access: no such scope")

// ruleOf returns the access rule of a method, or nil when it has none.
func ruleOf(spec connect.Spec) *accessv1alpha1.AccessRule {
	desc, ok := spec.Schema.(protoreflect.MethodDescriptor)
	if !ok || desc.Options() == nil {
		return nil
	}
	rule, _ := proto.GetExtension(desc.Options(), accessv1alpha1.E_Access).(*accessv1alpha1.AccessRule)
	return rule
}

// hasUsableRule reports whether a rule is a named permission, a member rule,
// or a specified open kind.
func hasUsableRule(rule *accessv1alpha1.AccessRule) bool {
	switch r := rule.GetRule().(type) {
	case *accessv1alpha1.AccessRule_Permission:
		return r.Permission.GetName() != ""
	case *accessv1alpha1.AccessRule_Member:
		return true
	case *accessv1alpha1.AccessRule_Open:
		return r.Open != accessv1alpha1.Open_OPEN_UNSPECIFIED
	}
	return false
}

// CheckRules fails when a method has no access rule, OPEN_UNSPECIFIED, or a
// permission rule without a name. The core runs it at start, so an unguarded
// RPC never serves (D-580).
func CheckRules(methods []connect.Method) error {
	for _, m := range methods {
		if !hasUsableRule(ruleOf(m.Spec)) {
			return fmt.Errorf("method %s has no access rule, or OPEN_UNSPECIFIED, or a permission without a name", m.Spec.Procedure)
		}
	}
	return nil
}

func errUnauthenticated() error {
	return apierror.New(connect.CodeUnauthenticated, apiv1alpha1.ApiErrorReason_UNAUTHENTICATED, "sign in to call this method")
}

func errDenied(message string) error {
	return apierror.New(connect.CodePermissionDenied, apiv1alpha1.ApiErrorReason_PERMISSION_DENIED, message)
}

func errNotFound() error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "not found")
}

type directoryKey struct{}

// Check checks the access rule of the method before its handler runs. A
// permission or member rule resolves the scope field of the request, then the
// bindings of the caller through the directory, on every request (access §3,
// D-439). The directory also reaches the handler for Allowed and Holds.
func Check(d Directory) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			rule := ruleOf(spec)
			if !hasUsableRule(rule) {
				return errDenied("method has no access rule")
			}
			caller := CallerFrom(ctx)
			ctx = context.WithValue(ctx, directoryKey{}, d)
			switch r := rule.GetRule().(type) {
			case *accessv1alpha1.AccessRule_Open:
				if r.Open != accessv1alpha1.Open_OPEN_ANONYMOUS && caller.Kind == Anonymous {
					return errUnauthenticated()
				}
				if r.Open == accessv1alpha1.Open_OPEN_SUPERADMIN && caller.Kind != Superadmin {
					return errDenied("superadmin only")
				}
				return next(ctx, spec, stream)
			case *accessv1alpha1.AccessRule_Permission:
				return checkScoped(ctx, d, next, spec, stream, r.Permission.GetScopeField(), r.Permission.GetName())
			case *accessv1alpha1.AccessRule_Member:
				return checkScoped(ctx, d, next, spec, stream, r.Member.GetScopeField(), "")
			}
			return errDenied("method has no access rule")
		}
	}
}

// checkScoped runs a permission rule, or a member rule when permission is
// empty. It reads the request first, so the scope field is known, and hands
// the same request on to the handler.
func checkScoped(ctx context.Context, d Directory, next connect.ServerFunc, spec connect.Spec, stream connect.ServerStream, scopeField, permission string) error {
	caller := CallerFrom(ctx)
	if caller.Kind == Anonymous {
		return errUnauthenticated()
	}
	desc, ok := spec.Schema.(protoreflect.MethodDescriptor)
	if !ok || (spec.StreamType != connect.StreamTypeUnary && spec.StreamType != connect.StreamTypeServer) {
		return errDenied("method cannot carry a scoped access rule")
	}
	req := dynamicpb.NewMessage(desc.Input())
	if err := stream.Receive(req); err != nil {
		return err
	}
	// A superadmin reaches only open methods (access §4, §8).
	if caller.Kind == Superadmin {
		return errNotFound()
	}
	scope, err := resolveScope(ctx, d, req, scopeField)
	if err != nil {
		return err
	}
	perms, err := permissionsOn(ctx, d, caller, scope)
	if err != nil {
		return err
	}
	if permission != "" && !perms[permission] {
		return errDenied("permission missing")
	}
	return next(ctx, spec, &replay{ServerStream: stream, msg: req})
}

// resolveScope reads the scope field of the request, follows the chain of an
// application or a landscape up to its organisation, and refuses a project or
// organisation that the request names besides and that does not match.
func resolveScope(ctx context.Context, d Directory, req protoreflect.Message, scopeField string) (Scope, error) {
	value, err := stringField(req, scopeField)
	if err != nil {
		return Scope{}, apierror.New(connect.CodeInternal, apiv1alpha1.ApiErrorReason_INTERNAL, err.Error())
	}
	var scope Scope
	if id, err := publicid.Parse(publicid.Organisation, value); err == nil {
		scope.OrganisationID = id
	} else if id, err := publicid.Parse(publicid.Project, value); err == nil {
		scope.ProjectID = id
		if scope.OrganisationID, err = projectOrganisation(ctx, d, id); err != nil {
			return Scope{}, err
		}
	} else if id, err := publicid.Parse(publicid.Application, value); err == nil {
		scope.ApplicationID = id
		if scope.ProjectID, scope.OrganisationID, err = applicationChain(ctx, d, id); err != nil {
			return Scope{}, err
		}
	} else if id, err := publicid.Parse(publicid.Landscape, value); err == nil {
		scope.LandscapeID = id
		if scope.OrganisationID, err = landscapeOrganisation(ctx, d, id); err != nil {
			return Scope{}, err
		}
	} else {
		return Scope{}, errNotFound()
	}

	// A project or organisation that the request names besides its scope field
	// must belong to the same organisation (access §4).
	if other, ok := optionalID(req, "organisation_id", publicid.Organisation); ok && other != scope.OrganisationID {
		return Scope{}, errNotFound()
	}
	if other, ok := optionalID(req, "project_id", publicid.Project); ok && other != scope.ProjectID {
		// An application belongs to one project, so another project ends in
		// not_found without a lookup (D-639).
		if scope.ApplicationID != uuid.Nil {
			return Scope{}, errNotFound()
		}
		org, err := projectOrganisation(ctx, d, other)
		if err != nil {
			return Scope{}, err
		}
		if org != scope.OrganisationID {
			return Scope{}, errNotFound()
		}
	}
	return scope, nil
}

func projectOrganisation(ctx context.Context, d Directory, project uuid.UUID) (uuid.UUID, error) {
	org, err := d.ProjectOrganisation(ctx, project)
	if errors.Is(err, ErrScopeNotFound) {
		return uuid.Nil, errNotFound()
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find organisation of project: %w", err)
	}
	return org, nil
}

// applicationChain returns the project and the organisation of an application.
func applicationChain(ctx context.Context, d Directory, application uuid.UUID) (project, organisation uuid.UUID, err error) {
	if d.ApplicationProject == nil {
		return uuid.Nil, uuid.Nil, errors.New("access: the directory cannot find the project of an application")
	}
	project, err = d.ApplicationProject(ctx, application)
	if errors.Is(err, ErrScopeNotFound) {
		return uuid.Nil, uuid.Nil, errNotFound()
	}
	if err != nil {
		return uuid.Nil, uuid.Nil, fmt.Errorf("find project of application: %w", err)
	}
	organisation, err = projectOrganisation(ctx, d, project)
	return project, organisation, err
}

func landscapeOrganisation(ctx context.Context, d Directory, landscape uuid.UUID) (uuid.UUID, error) {
	if d.LandscapeOrganisation == nil {
		return uuid.Nil, errors.New("access: the directory cannot find the organisation of a landscape")
	}
	org, err := d.LandscapeOrganisation(ctx, landscape)
	if errors.Is(err, ErrScopeNotFound) {
		return uuid.Nil, errNotFound()
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("find organisation of landscape: %w", err)
	}
	return org, nil
}

// stringField follows a dotted path of field names to a string field.
func stringField(msg protoreflect.Message, path string) (string, error) {
	var field protoreflect.FieldDescriptor
	for i, name := range splitPath(path) {
		if i > 0 {
			if field.Message() == nil || field.IsList() || field.IsMap() {
				return "", fmt.Errorf("scope field %q: %s is no message", path, field.Name())
			}
			msg = msg.Get(field).Message()
		}
		field = msg.Descriptor().Fields().ByName(protoreflect.Name(name))
		if field == nil {
			return "", fmt.Errorf("scope field %q: no field %s", path, name)
		}
	}
	if field == nil || field.Kind() != protoreflect.StringKind || field.IsList() {
		return "", fmt.Errorf("scope field %q is no string", path)
	}
	return msg.Get(field).String(), nil
}

func splitPath(path string) []string {
	var parts []string
	start := 0
	for i := 0; i <= len(path); i++ {
		if i == len(path) || path[i] == '.' {
			parts = append(parts, path[start:i])
			start = i + 1
		}
	}
	return parts
}

// optionalID reads a top-level string field that holds a public ID. It reports
// false for a missing, empty, or malformed field, which validation owns.
func optionalID(req protoreflect.Message, name string, kind publicid.Kind) (uuid.UUID, bool) {
	value, err := stringField(req, name)
	if err != nil || value == "" {
		return uuid.Nil, false
	}
	id, err := publicid.Parse(kind, value)
	return id, err == nil
}

// replay hands the request that Check already read to the handler.
type replay struct {
	connect.ServerStream
	msg  proto.Message
	done bool
}

func (r *replay) Receive(msg any) error {
	if r.done {
		return io.EOF
	}
	r.done = true
	dst, ok := msg.(proto.Message)
	if !ok {
		return connect.NewError(connect.CodeInternal, "request is not a protobuf message")
	}
	raw, err := proto.Marshal(r.msg)
	if err != nil {
		return connect.NewError(connect.CodeInternal, "replay request").WithCause(err)
	}
	if err := proto.Unmarshal(raw, dst); err != nil {
		return connect.NewError(connect.CodeInternal, "replay request").WithCause(err)
	}
	return nil
}
