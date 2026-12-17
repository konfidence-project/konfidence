// Package access decides whether a caller may run an RPC of the core.
package access

import (
	"context"
	"fmt"

	connect "connectrpc.com/connect/v2"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/apierror"
)

// ruleOf returns the access rule of a method, or nil when it has none.
func ruleOf(spec connect.Spec) *accessv1alpha1.AccessRule {
	desc, ok := spec.Schema.(protoreflect.MethodDescriptor)
	if !ok || desc.Options() == nil {
		return nil
	}
	rule, _ := proto.GetExtension(desc.Options(), accessv1alpha1.E_Access).(*accessv1alpha1.AccessRule)
	return rule
}

// hasUsableRule reports whether a rule is a named permission or a specified
// open kind.
func hasUsableRule(rule *accessv1alpha1.AccessRule) bool {
	switch r := rule.GetRule().(type) {
	case *accessv1alpha1.AccessRule_Permission:
		return r.Permission.GetName() != ""
	case *accessv1alpha1.AccessRule_Open:
		return r.Open != accessv1alpha1.Open_OPEN_UNSPECIFIED
	}
	return false
}

// CheckRules fails when a method has no access rule or OPEN_UNSPECIFIED. The
// core runs it at start, so an unguarded RPC never serves (D-580).
func CheckRules(methods []connect.Method) error {
	for _, m := range methods {
		if !hasUsableRule(ruleOf(m.Spec)) {
			return fmt.Errorf("method %s has no access rule, or OPEN_UNSPECIFIED", m.Spec.Procedure)
		}
	}
	return nil
}

// Interceptor checks the access rule of the method before its handler runs.
// The permission check needs the binding tables, which do not exist yet, so a
// permission rule fails closed.
func Interceptor(next connect.ServerFunc) connect.ServerFunc {
	return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
		rule := ruleOf(spec)
		if !hasUsableRule(rule) {
			return apierror.New(connect.CodePermissionDenied, apiv1alpha1.ApiErrorReason_PERMISSION_DENIED, "method has no access rule")
		}
		caller := CallerFrom(ctx)
		anonymous := caller.Kind == Anonymous
		switch r := rule.GetRule().(type) {
		case *accessv1alpha1.AccessRule_Open:
			if r.Open != accessv1alpha1.Open_OPEN_ANONYMOUS && anonymous {
				return apierror.New(connect.CodeUnauthenticated, apiv1alpha1.ApiErrorReason_UNAUTHENTICATED, "sign in to call this method")
			}
			if r.Open == accessv1alpha1.Open_OPEN_SUPERADMIN && caller.Kind != Superadmin {
				return apierror.New(connect.CodePermissionDenied, apiv1alpha1.ApiErrorReason_PERMISSION_DENIED, "superadmin only")
			}
		case *accessv1alpha1.AccessRule_Permission:
			if anonymous {
				return apierror.New(connect.CodeUnauthenticated, apiv1alpha1.ApiErrorReason_UNAUTHENTICATED, "sign in to call this method")
			}
			// A superadmin reaches only open methods (access §8).
			return apierror.New(connect.CodePermissionDenied, apiv1alpha1.ApiErrorReason_PERMISSION_DENIED, "permission missing")
		}
		return next(ctx, spec, stream)
	}
}
