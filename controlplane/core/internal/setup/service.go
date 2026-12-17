// Package setup implements the capability that answers whether an
// installation still lacks its first superadmin.
package setup

import (
	"context"

	connect "connectrpc.com/connect/v2"

	setupv1alpha1 "konfidence.cloud/api/konfidence/setup/v1alpha1"
	"konfidence.cloud/api/konfidence/setup/v1alpha1/setupv1alpha1connect"
)

// Service implements SetupService.
type Service struct{}

var _ setupv1alpha1connect.SetupServiceHandler = (*Service)(nil)

// New returns the setup service.
func New() *Service {
	return &Service{}
}

// GetSetupState answers SETUP_PHASE_REQUIRED, because version 0.1.0 has no
// superadmin yet (setup §4).
func (s *Service) GetSetupState(context.Context, *setupv1alpha1.GetSetupStateRequest) (*setupv1alpha1.GetSetupStateResponse, error) {
	return &setupv1alpha1.GetSetupStateResponse{
		SetupState: &setupv1alpha1.SetupState{Phase: setupv1alpha1.SetupPhase_SETUP_PHASE_REQUIRED},
	}, nil
}

// Methods returns the methods of SetupService with their handlers unwrapped,
// so the core wraps them with its own chain.
func (s *Service) Methods() []connect.Method {
	// The generated code only registers on a *connect.Server, so an
	// interceptor captures each handler as Register passes it in, before any
	// chain wraps it. Specs yields the methods in registration order.
	var handlers []connect.ServerFunc
	server := connect.NewServer(func(next connect.ServerFunc) connect.ServerFunc {
		handlers = append(handlers, next)
		return next
	})
	setupv1alpha1connect.RegisterSetupServiceHandler(server, s)

	var methods []connect.Method
	for spec := range server.Specs() {
		methods = append(methods, connect.Method{Spec: spec, Handler: handlers[len(methods)]})
	}
	return methods
}
