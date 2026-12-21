package access

import (
	"context"
	"fmt"
	"net/http"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
)

// CallerKind says what the authenticate step found.
type CallerKind int

const (
	Anonymous CallerKind = iota
	Superadmin
	Member
)

// Caller is who the authenticate step resolved a request to.
type Caller struct {
	Kind      CallerKind
	AccountID uuid.UUID // zero for Anonymous
	SessionID uuid.UUID // zero for Anonymous
	SudoUntil time.Time // zero without sudo mode
}

// Sessions finds the caller behind the value of a session cookie. A missing,
// unknown, ended, or expired session resolves to Anonymous without an error.
type Sessions interface {
	FindCaller(ctx context.Context, value string) (Caller, error)
}

type callerKey struct{}

// CallerFrom returns the caller that Authenticate stored in ctx. A context
// that never passed Authenticate holds an anonymous caller, so a missing step
// fails closed.
func CallerFrom(ctx context.Context) Caller {
	if c, ok := ctx.Value(callerKey{}).(Caller); ok {
		return c
	}
	return Caller{}
}

// Authenticate looks the session cookie up on every request, so an ended
// session stops at once on every replica. It reads no other credential, and a
// stale cookie never breaks an anonymous method (D-579). A database failure
// answers internal and never resolves to anonymous.
func Authenticate(cookieName string, s Sessions) connect.ServerInterceptor {
	return func(next connect.ServerFunc) connect.ServerFunc {
		return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
			caller := Caller{}
			if value := cookieValue(ctx, cookieName); value != "" {
				found, err := s.FindCaller(ctx, value)
				if err != nil {
					return fmt.Errorf("find session: %w", err)
				}
				caller = found
			}
			// Refusing here keeps an anonymous caller away from the validation
			// step, whose cost grows with the request (D-942). A method
			// without a usable rule falls through to the denial in Check.
			if caller.Kind == Anonymous && !openToAnonymous(spec) {
				if rule := ruleOf(spec); hasUsableRule(rule) {
					return errUnauthenticated()
				}
			}
			return next(context.WithValue(ctx, callerKey{}, caller), spec, stream)
		}
	}
}

func cookieValue(ctx context.Context, name string) string {
	info, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return ""
	}
	req := http.Request{Header: http.Header{"Cookie": info.RequestHeader().Values("Cookie")}}
	c, err := req.Cookie(name)
	if err != nil {
		return ""
	}
	return c.Value
}

func openToAnonymous(spec connect.Spec) bool {
	open, ok := ruleOf(spec).GetRule().(*accessv1alpha1.AccessRule_Open)
	return ok && open.Open == accessv1alpha1.Open_OPEN_ANONYMOUS
}
