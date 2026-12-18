package runtime

import (
	"context"

	"connectrpc.com/connect/v2"
)

// leaseHeader carries the lease of a job attempt to the core (§9, D-861).
const leaseHeader = "Konfidence-Lease"

type leaseKey struct{}

type lease struct{ jobID, token string }

// WithLease returns a context that carries the lease of one job attempt (D-861).
func WithLease(ctx context.Context, jobID, token string) context.Context {
	return context.WithValue(ctx, leaseKey{}, lease{jobID, token})
}

// Lease returns the lease that a context carries.
func Lease(ctx context.Context) (jobID, token string, ok bool) {
	l, ok := ctx.Value(leaseKey{}).(lease)
	return l.jobID, l.token, ok
}

// SendLease is the client interceptor that sends the lease of the context in
// Konfidence-Lease as `<job ID>:<token>`. It replaces a header that the caller
// set, and sends none for a context without a lease (§9). runtimetest applies
// the same interceptor, so a test sees what the core sees.
func SendLease(next connect.ClientFunc) connect.ClientFunc {
	return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
		info, ok := connect.CallInfoForClientContext(ctx)
		if !ok {
			ctx, info = connect.NewClientContext(ctx)
		}
		header := info.RequestHeader()
		if id, token, ok := Lease(ctx); ok {
			header.Set(leaseHeader, id+":"+token)
		} else {
			header.Delete(leaseHeader)
		}
		return next(ctx, spec)
	}
}
