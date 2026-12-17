package access

import (
	connect "connectrpc.com/connect/v2"
)

// Methods returns the methods that register adds to a server, with their
// handlers unwrapped, so the core wraps them with its own chain. The core
// passes unimplemented handlers to check access rules before it opens the
// pool (D-580).
func Methods(register func(*connect.Server)) []connect.Method {
	// The generated code only registers on a *connect.Server, so an
	// interceptor captures each handler as register passes it in, before any
	// chain wraps it. Specs yields the methods in registration order.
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
