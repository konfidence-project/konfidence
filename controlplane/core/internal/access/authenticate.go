package access

import (
	"context"

	connect "connectrpc.com/connect/v2"
)

// Caller is who the authenticate step resolved a request to. Only anonymous
// exists until the identity capability lands.
type Caller struct {
	Anonymous bool
}

type callerKey struct{}

// CallerFrom returns the caller that Authenticate stored in ctx. A context
// that never passed Authenticate holds an anonymous caller, so a missing step
// fails closed.
func CallerFrom(ctx context.Context) Caller {
	if c, ok := ctx.Value(callerKey{}).(Caller); ok {
		return c
	}
	return Caller{Anonymous: true}
}

// Authenticate resolves every caller to anonymous. It never reads a cookie or
// an Authorization header, so a stale or forged credential cannot break an
// anonymous method (D-579). The identity capability replaces it.
func Authenticate(next connect.ServerFunc) connect.ServerFunc {
	return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
		return next(context.WithValue(ctx, callerKey{}, Caller{Anonymous: true}), spec, stream)
	}
}
