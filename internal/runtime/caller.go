package runtime

import (
	"context"
	"net"
	"net/http"
	"strings"

	"connectrpc.com/connect/v2"
)

// componentHeader names the caller of an internal call while identities are
// off (§10).
const componentHeader = "Konfidence-Component"

// componentURIPrefix starts the URI SAN that names a component (§10).
const componentURIPrefix = "spiffe://konfidence/component/"

type callerKey struct{}

// CallerComponents returns the components that the caller of an internal
// service of the core names. It returns none for a caller that names no
// component (§5).
func CallerComponents(ctx context.Context) []string {
	names, _ := ctx.Value(callerKey{}).([]string)
	return append([]string(nil), names...)
}

// CallAs returns the interceptor that names the caller on an in-process client.
// connectinprocess hands the context of the call to the server, so no header
// can change what the server sees (§5, D-653).
func CallAs(name string) connect.ClientInterceptor {
	return func(next connect.ClientFunc) connect.ClientFunc {
		return func(ctx context.Context, spec connect.Spec) (connect.ClientStream, error) {
			return next(context.WithValue(ctx, callerKey{}, []string{name}), spec)
		}
	}
}

// sameHostRequest reports whether a request to the internal port can come from
// a process on this host. Without client certificates, the Host header and the
// browser headers are the only evidence against a web page that rebinds its
// DNS name to a loopback address (§10, D-742). A name never counts, because
// the page controls its resolution.
func sameHostRequest(r *http.Request) bool {
	if r.Header.Get("Origin") != "" || r.Header.Get("Sec-Fetch-Site") != "" {
		return false
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	} else {
		host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}

// nameNetworkCaller wraps the handler of the internal port. It always replaces
// the caller of the context, so a value set before the handler never counts.
// The header counts only with identity: disabled (§10, D-664).
func nameNetworkCaller(identityDisabled bool, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if identityDisabled && !sameHostRequest(r) {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		var names []string
		switch {
		case !identityDisabled:
			if r.TLS != nil && len(r.TLS.PeerCertificates) > 0 {
				for _, u := range r.TLS.PeerCertificates[0].URIs {
					if name, ok := strings.CutPrefix(u.String(), componentURIPrefix); ok && name != "" {
						names = append(names, name)
					}
				}
			}
		default:
			if name := r.Header.Get(componentHeader); name != "" {
				names = []string{name}
			}
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), callerKey{}, names)))
	})
}
