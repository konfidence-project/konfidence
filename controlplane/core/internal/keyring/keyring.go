// Package keyring stores the wrapped keys, unlocks the keyring at the start,
// and passes every call to it with the key of the table (keyring spec §7).
package keyring

import (
	"context"
	"time"

	connect "connectrpc.com/connect/v2"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/organisation"
)

// keyringDeadline is the limit of every call to the keyring. The core never
// retries (D-557).
const keyringDeadline = 5 * time.Second

// Forwarder passes Sign, Hmac, Encrypt, and Decrypt of a component on to the
// keyring. The access table decides who may call each method.
type Forwarder struct {
	store  Store
	client *Client
}

var _ keyringv1connect.KeyringServiceHandler = (*Forwarder)(nil)

// NewForwarder returns the forwarder behind client. It shares the client of
// the core, so both turn available together after the start.
func NewForwarder(store Store, client *Client) *Forwarder {
	return &Forwarder{store: store, client: client}
}

func permissionDenied() error {
	return apierror.New(connect.CodePermissionDenied, apiv1alpha1.ApiErrorReason_PERMISSION_DENIED, "permission denied")
}

// Sign checks the organisation, then signs. An empty organisation_id names the
// installation.
func (f *Forwarder) Sign(ctx context.Context, req *keyringv1.SignRequest) (*keyringv1.SignResponse, error) {
	if req.GetKey() != nil {
		return nil, invalid("key not allowed")
	}
	org, err := parseOrganisation(req.GetOrganisationId())
	if err != nil {
		return nil, invalid("organisation_id is no public ID")
	}
	if org.Valid {
		// A Sign creates the key of a scope, so a wrong ID would fill the table.
		exists, err := organisation.Exists(ctx, f.store, org.UUID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, notFound("organisation not found")
		}
	}
	return f.client.Sign(ctx, req)
}

// Hmac serves PEPPER and RECOVERY_CODE only. The core hashes login addresses
// itself (login spec §4.2).
func (f *Forwarder) Hmac(ctx context.Context, req *keyringv1.HmacRequest) (*keyringv1.HmacResponse, error) {
	if req.GetKey() != nil {
		return nil, invalid("key not allowed")
	}
	switch req.GetPurpose() {
	case keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER, keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE:
	default:
		return nil, invalid("purpose not served by Hmac")
	}
	return f.client.Hmac(ctx, req)
}

// Encrypt serves AUTHENTICATOR for the installation only.
func (f *Forwarder) Encrypt(ctx context.Context, req *keyringv1.EncryptRequest) (*keyringv1.EncryptResponse, error) {
	if req.GetKey() != nil {
		return nil, invalid("key not allowed")
	}
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR || req.GetOrganisationId() != "" {
		return nil, invalid("purpose or organisation_id not served by Encrypt")
	}
	return f.client.Encrypt(ctx, req)
}

// Decrypt serves AUTHENTICATOR for the installation only.
func (f *Forwarder) Decrypt(ctx context.Context, req *keyringv1.DecryptRequest) (*keyringv1.DecryptResponse, error) {
	if req.GetKey() != nil {
		return nil, invalid("key not allowed")
	}
	if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR || req.GetOrganisationId() != "" {
		return nil, invalid("purpose or organisation_id not served by Decrypt")
	}
	return f.client.Decrypt(ctx, req)
}

// Unlock is refused. Only the start of the core unlocks the keyring.
func (f *Forwarder) Unlock(context.Context, *keyringv1.UnlockRequest) (*keyringv1.UnlockResponse, error) {
	return nil, permissionDenied()
}

// CreateKey is refused. The core creates keys itself.
func (f *Forwarder) CreateKey(context.Context, *keyringv1.CreateKeyRequest) (*keyringv1.CreateKeyResponse, error) {
	return nil, permissionDenied()
}

// HmacWithSecret is refused until a caller exists (keyring spec §10).
func (f *Forwarder) HmacWithSecret(context.Context, *keyringv1.HmacWithSecretRequest) (*keyringv1.HmacWithSecretResponse, error) {
	return nil, permissionDenied()
}

// VerifyWithSecret is refused until a caller exists (keyring spec §10).
func (f *Forwarder) VerifyWithSecret(context.Context, *keyringv1.VerifyWithSecretRequest) (*keyringv1.VerifyWithSecretResponse, error) {
	return nil, permissionDenied()
}
