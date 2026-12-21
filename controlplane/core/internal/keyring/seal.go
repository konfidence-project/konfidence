package keyring

import (
	"context"

	"google.golang.org/protobuf/proto"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/core/internal/apierror"
)

// SealForWorker hands a stored secret to one job. It fills `key` with the key
// of the purpose and the organisation, and creates none: a secret that exists
// was encrypted with a key that exists (keyring spec §7). Only the core calls
// it (core spec §9).
func (c *Client) SealForWorker(ctx context.Context, req *keyringv1.SealForWorkerRequest) (*keyringv1.SealForWorkerResponse, error) {
	if !c.started.Load() {
		return nil, unavailable()
	}
	text, ok := purposeText(req.GetPurpose())
	if !ok {
		return nil, invalid("purpose missing")
	}
	row, err := c.organisationKey(ctx, text, req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	out := proto.Clone(req).(*keyringv1.SealForWorkerRequest)
	out.Key = wrappedOf(row)
	return forward(ctx, out, func(ctx context.Context, kr keyringv1connect.KeyringServiceClient, r *keyringv1.SealForWorkerRequest) (*keyringv1.SealForWorkerResponse, error) {
		return kr.SealForWorker(ctx, r)
	}, c.keyring)
}

// SealGitHubAppToken gets an installation token for one job and seals it. It
// fills `key` with the GIT_CREDENTIAL key of the organisation.
func (c *Client) SealGitHubAppToken(ctx context.Context, req *keyringv1.SealGitHubAppTokenRequest) (*keyringv1.SealGitHubAppTokenResponse, error) {
	if !c.started.Load() {
		return nil, unavailable()
	}
	row, err := c.organisationKey(ctx, "git-credential", req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	out := proto.Clone(req).(*keyringv1.SealGitHubAppTokenRequest)
	out.Key = wrappedOf(row)
	return forward(ctx, out, func(ctx context.Context, kr keyringv1connect.KeyringServiceClient, r *keyringv1.SealGitHubAppTokenRequest) (*keyringv1.SealGitHubAppTokenResponse, error) {
		return kr.SealGitHubAppToken(ctx, r)
	}, c.keyring)
}

func forward[Req, Res any](ctx context.Context, req *Req, fn func(context.Context, keyringv1connect.KeyringServiceClient, *Req) (*Res, error), kr keyringv1connect.KeyringServiceClient) (*Res, error) {
	res, err := call(ctx, func(ctx context.Context) (*Res, error) { return fn(ctx, kr, req) })
	if err != nil {
		return nil, apierror.Forward(err)
	}
	return res, nil
}

// organisationKey reads the key of a purpose and an organisation.
func (c *Client) organisationKey(ctx context.Context, purpose, organisationID string) (KeyringKey, error) {
	org, err := parseOrganisation(organisationID)
	if err != nil || !org.Valid {
		return KeyringKey{}, invalid("organisation_id is no public ID")
	}
	row, ok, err := findByScope(ctx, c.store, purpose, org)
	if err != nil {
		return KeyringKey{}, err
	}
	if !ok {
		return KeyringKey{}, notFound("key not found")
	}
	return row, nil
}

// SealForWorker is for the core alone (core spec §9). A component that reaches
// the forwarder gets permission_denied, whatever the access table says.
func (f *Forwarder) SealForWorker(context.Context, *keyringv1.SealForWorkerRequest) (*keyringv1.SealForWorkerResponse, error) {
	return nil, permissionDenied()
}

// SealGitHubAppToken is for the core alone (core spec §9).
func (f *Forwarder) SealGitHubAppToken(context.Context, *keyringv1.SealGitHubAppTokenRequest) (*keyringv1.SealGitHubAppTokenResponse, error) {
	return nil, permissionDenied()
}
