// Package chaintest holds the services that prove the request chain of the
// core: one method per open kind, plus a service whose method has no access
// rule (D-577). Tests register them as public methods; the core never does.
package chaintest

import (
	"context"
	"errors"
	"slices"
	"sync"

	connect "connectrpc.com/connect/v2"

	chaintestv1alpha1 "konfidence.cloud/controlplane/core/internal/chaintest/gen/konfidence/chaintest/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/chaintest/gen/konfidence/chaintest/v1alpha1/chaintestv1alpha1connect"
)

// Service implements ChainTestService and remembers which handlers ran.
type Service struct {
	mu      sync.Mutex
	handled []string
}

var _ chaintestv1alpha1connect.ChainTestServiceHandler = (*Service)(nil)

// New returns a service whose handlers answer with an empty response.
func New() *Service {
	return &Service{}
}

// Methods returns the methods of ChainTestService with their handlers
// unwrapped, so the caller wraps them with its own chain.
func (s *Service) Methods() []connect.Method {
	return collect(func(server *connect.Server) {
		chaintestv1alpha1connect.RegisterChainTestServiceHandler(server, s)
	})
}

// Handled returns the procedures whose handler ran, in call order.
func (s *Service) Handled() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.handled)
}

func (s *Service) record(procedure string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.handled = append(s.handled, procedure)
}

func (s *Service) Anonymous(context.Context, *chaintestv1alpha1.AnonymousRequest) (*chaintestv1alpha1.AnonymousResponse, error) {
	s.record(chaintestv1alpha1connect.ChainTestServiceAnonymousProcedure)
	return &chaintestv1alpha1.AnonymousResponse{}, nil
}

func (s *Service) Authenticated(context.Context, *chaintestv1alpha1.AuthenticatedRequest) (*chaintestv1alpha1.AuthenticatedResponse, error) {
	s.record(chaintestv1alpha1connect.ChainTestServiceAuthenticatedProcedure)
	return &chaintestv1alpha1.AuthenticatedResponse{}, nil
}

func (s *Service) Superadmin(context.Context, *chaintestv1alpha1.SuperadminRequest) (*chaintestv1alpha1.SuperadminResponse, error) {
	s.record(chaintestv1alpha1connect.ChainTestServiceSuperadminProcedure)
	return &chaintestv1alpha1.SuperadminResponse{}, nil
}

// FailureText is the error text of Failing. No client may ever see it.
const FailureText = "connect to postgres as konfidence_owner: password rejected"

func (s *Service) Failing(context.Context, *chaintestv1alpha1.FailingRequest) (*chaintestv1alpha1.FailingResponse, error) {
	return nil, errors.New(FailureText)
}

type noRuleService struct{}

func (noRuleService) Unguarded(context.Context, *chaintestv1alpha1.UnguardedRequest) (*chaintestv1alpha1.UnguardedResponse, error) {
	return &chaintestv1alpha1.UnguardedResponse{}, nil
}

func (noRuleService) Nameless(context.Context, *chaintestv1alpha1.NamelessRequest) (*chaintestv1alpha1.NamelessResponse, error) {
	return &chaintestv1alpha1.NamelessResponse{}, nil
}

// NoRuleMethods returns the methods of NoRuleService. None has a usable access
// rule, so a test proves that the core refuses to start with each (D-580).
func NoRuleMethods() []connect.Method {
	return collect(func(server *connect.Server) {
		chaintestv1alpha1connect.RegisterNoRuleServiceHandler(server, noRuleService{})
	})
}

// collect returns the methods that register adds to a server. The generated
// code only registers on a *connect.Server, so an interceptor captures each
// handler as Register passes it in, before any chain wraps it. Register calls
// the interceptor once per method in the order in which Specs yields them.
func collect(register func(*connect.Server)) []connect.Method {
	var handlers []connect.ServerFunc
	server := connect.NewServer(func(next connect.ServerFunc) connect.ServerFunc {
		handlers = append(handlers, next)
		return next
	})
	register(server)

	var methods []connect.Method
	for spec := range server.Specs() {
		methods = append(methods, connect.Method{Spec: spec, Handler: handlers[len(methods)]})
	}
	return methods
}
