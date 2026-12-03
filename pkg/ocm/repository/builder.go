package repository

import (
	"context"
	"os"
	"strings"

	"github.com/go-logr/logr"
	"ocm.software/open-component-model/bindings/go/credentials"
	httpv1alpha1 "ocm.software/open-component-model/bindings/go/http/spec/config/v1alpha1"
	"ocm.software/open-component-model/bindings/go/oci/repository/provider"
	"ocm.software/open-component-model/bindings/go/oci/repository/resource"
	"ocm.software/open-component-model/bindings/go/transfer"
)

// PlainHTTPHostsEnv names a comma-separated list of registry hosts ("host" or
// "host:port") reached over cleartext HTTP instead of HTTPS. Leave it unset in
// production; it exists for local and test registries. Credentials sent to a
// listed host travel unencrypted.
const PlainHTTPHostsEnv = "KONFIDENCE_OCM_PLAIN_HTTP_HOSTS"

// OciClientBuilder constructs OciClient instances.
// Call NewOciClientBuilder, configure with With* methods, then call Build.
//
// A nil or absent resolver means anonymous access — suitable for public registries.
// Pass the resolver from pkg/ocm/credentials.ResolverFromCredentials for authenticated access.
//
// Example:
//
//	resolver, err := credentials.ResolverFromCredentials(ctx, k8sClient, cr.Namespace, cr.Spec.Credentials)
//	if err != nil {
//	    return fmt.Errorf("building credentials: %w", err)
//	}
//	client, err := NewOciClientBuilder().
//	    WithResolver(resolver).
//	    WithLogger(log).
//	    Build(ctx)
type OciClientBuilder struct {
	resolver credentials.Resolver
	log      logr.Logger
}

// NewOciClientBuilder creates a new OciClientBuilder with default settings.
func NewOciClientBuilder() *OciClientBuilder {
	return &OciClientBuilder{}
}

// WithResolver sets the credentials.Resolver used to authenticate OCI registry requests.
// A nil resolver is valid and produces anonymous access.
func (b *OciClientBuilder) WithResolver(r credentials.Resolver) *OciClientBuilder {
	b.resolver = r
	return b
}

// WithLogger configures structured logging for the OciClient.
func (b *OciClientBuilder) WithLogger(log logr.Logger) *OciClientBuilder {
	b.log = log
	return b
}

// Build constructs an OciClient. A nil resolver falls back to NoopCredentialResolver
// (anonymous access). All other wiring is handled here.
func (b *OciClientBuilder) Build(_ context.Context) (Client, error) {
	resolver := b.resolver
	if resolver == nil {
		resolver = NoopCredentialResolver{}
	}
	repoProvider := provider.NewComponentVersionRepositoryProvider(b.providerOpts()...)
	transferExecutor := NewDefaultTransferExecutor(
		transfer.NewDefaultBuilder(repoProvider, resource.NewResourceRepository(nil), resolver),
	)
	var opts []OciClientOption
	if !b.log.IsZero() {
		opts = append(opts, WithOciClientLogger(b.log))
	}
	return NewOciClient(resolver, repoProvider, transferExecutor, opts...), nil
}

// providerOpts translates the plain-HTTP host env var into OCM provider
// options. The HTTP config is only attached when hosts are listed, so the
// default client keeps OCM's standard HTTPS transport untouched.
func (b *OciClientBuilder) providerOpts() []provider.Option {
	hosts := plainHTTPHostsFromEnv()
	if len(hosts) == 0 {
		return nil
	}
	plain := true
	cfg := make(map[string]*httpv1alpha1.HostConfig, len(hosts))
	for _, h := range hosts {
		cfg[h] = &httpv1alpha1.HostConfig{
			ProtocolConfig: httpv1alpha1.ProtocolConfig{PlainHTTP: &plain},
		}
	}
	return []provider.Option{provider.WithHTTPConfig(&httpv1alpha1.Config{Hosts: cfg})}
}

// plainHTTPHostsFromEnv reads and splits PlainHTTPHostsEnv.
func plainHTTPHostsFromEnv() []string {
	raw := strings.TrimSpace(os.Getenv(PlainHTTPHostsEnv))
	if raw == "" {
		return nil
	}
	var hosts []string
	for _, h := range strings.Split(raw, ",") {
		if h = strings.TrimSpace(h); h != "" {
			hosts = append(hosts, h)
		}
	}
	return hosts
}
