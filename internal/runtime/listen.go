package runtime

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"time"

	"connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connecthttp"
)

// Limits for a client that holds a connection without a call (§7, D-597).
const (
	readHeaderTimeout = 10 * time.Second
	idleTimeout       = 2 * time.Minute
)

type listener struct {
	name string
	srv  *http.Server
}

// openCoreListeners runs step 6 of §13 for the core: public, bridge, internal (§7).
func (p *process) openCoreListeners(core *coreConfig, env CoreEnv) error {
	identity := p.cfg.process.Identity

	publicTLS, err := p.listenerTLS("core.listen.public", core.Listen.Public.TLS)
	if err != nil {
		return err
	}
	bridgeTLS, err := p.listenerTLS("core.listen.bridge", core.Listen.Bridge.TLS)
	if err != nil {
		return err
	}

	var internalTLS *tls.Config
	if identity != nil {
		w, err := p.watchCertificate(identity.Cert, identity.Key)
		if err != nil {
			return fmt.Errorf("identity: %w", err)
		}
		if internalTLS, err = identityTLS(w, identity.CA); err != nil {
			return fmt.Errorf("identity: %w", err)
		}
	}

	bridge := http.NewServeMux()
	connecthttp.Mount(bridge, env.Servers.Bridge)
	internalMux := http.NewServeMux()
	connecthttp.Mount(internalMux, env.Servers.Internal)

	// The origin of publicURL is the only trusted origin (§7, D-645).
	publicCOP := http.NewCrossOriginProtection()
	if env.PublicURL != nil {
		if err := publicCOP.AddTrustedOrigin(env.PublicURL.Scheme + "://" + env.PublicURL.Host); err != nil {
			return fmt.Errorf("publicURL as trusted origin: %w", err)
		}
	}
	public := publicCOP.Handler(env.Public)

	type listenSpec struct {
		name    string
		address string
		handler http.Handler
		tls     *tls.Config
	}
	specs := []listenSpec{
		{"public", core.Listen.Public.Address, public, publicTLS},
		{"bridge", core.Listen.Bridge.Address, bridge, bridgeTLS},
	}
	// Without identity no internal port opens; every internal call stays in the process (§7, D-805).
	if identity != nil {
		specs = append(specs, listenSpec{"internal", core.Listen.Internal.Address, nameNetworkCaller(internalMux), internalTLS})
	}
	for _, l := range specs {
		if err := p.serve(l.name, l.address, l.handler, l.tls); err != nil {
			return err
		}
	}
	return nil
}

// listenerTLS returns nil for "tls: disabled", with a warning (§10, D-280).
func (p *process) listenerTLS(path string, c tlsConfig) (*tls.Config, error) {
	if c.Disabled {
		p.log.Warn("tls is disabled, the port serves plain http", "key", path)
		return nil, nil
	}
	w, err := p.watchCertificate(c.Cert, c.Key)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return serverTLS(w), nil
}

func (p *process) serve(name, address string, handler http.Handler, cfg *tls.Config) error {
	ln, err := net.Listen("tcp", address)
	if err != nil {
		return fmt.Errorf("listen on the %s port: %w", name, err)
	}
	protocols := new(http.Protocols)
	protocols.SetHTTP1(true)
	protocols.SetHTTP2(true)
	// gRPC needs HTTP/2, also on a port without TLS.
	protocols.SetUnencryptedHTTP2(true)
	srv := &http.Server{
		Handler:           handler,
		TLSConfig:         cfg,
		Protocols:         protocols,
		ReadHeaderTimeout: readHeaderTimeout,
		IdleTimeout:       idleTimeout,
	}
	p.listeners = append(p.listeners, &listener{name: name, srv: srv})
	go func() {
		var err error
		if cfg != nil {
			err = srv.ServeTLS(ln, "", "")
		} else {
			err = srv.Serve(ln)
		}
		if err != nil && !errors.Is(err, http.ErrServerClosed) {
			p.report(coreName, fmt.Errorf("%s port: %w", name, err))
		}
	}()
	p.log.Info("listener open", "listener", name, "address", ln.Addr().String(), "tls", cfg != nil)
	return nil
}

// newServers creates the three Connect servers of the core (§13 step 3).
func newServers() *Servers {
	return &Servers{
		Public:   connect.NewServer(),
		Bridge:   connect.NewServer(),
		Internal: connect.NewServer(),
	}
}
