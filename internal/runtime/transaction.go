package runtime

import "context"

type transactionKey struct{}

// MarkTransaction returns a context that tells every client from CoreEnv.Dial
// that the caller holds a database transaction of the core (D-300).
func MarkTransaction(ctx context.Context) context.Context {
	return context.WithValue(ctx, transactionKey{}, true)
}

// InTransaction reports whether ctx descends from MarkTransaction.
func InTransaction(ctx context.Context) bool {
	marked, _ := ctx.Value(transactionKey{}).(bool)
	return marked
}
