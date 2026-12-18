// Package keyring forwards Sign, Hmac, Encrypt, and Decrypt from the issuer to the keyring
// (keyring spec §7).
package keyring

import (
	"context"
	"time"

	connect "connectrpc.com/connect/v2"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/organisation"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// keyringDeadline is the limit of every forwarded call. The core never retries
// (D-557).
const keyringDeadline = 5 * time.Second

// Forwarder passes Sign, Hmac, Encrypt, and Decrypt on to the keyring.
type Forwarder struct {
	reader  db.Reader
	keyring keyringv1connect.KeyringServiceClient
}

var _ keyringv1connect.KeyringServiceHandler = (*Forwarder)(nil)

// NewForwarder returns the forwarder to the keyring behind c. r answers whether
// an organisation exists.
func NewForwarder(r db.Reader, c keyringv1connect.KeyringServiceClient) *Forwarder {
	return &Forwarder{reader: r, keyring: c}
}

// Sign checks the organisation, then forwards the call. An empty
// organisation_id names the installation.
func (f *Forwarder) Sign(ctx context.Context, req *keyringv1.SignRequest) (*keyringv1.SignResponse, error) {
	if id := req.GetOrganisationId(); id != "" {
		orgID, err := publicid.Parse(publicid.Organisation, id)
		if err != nil {
			return nil, apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "organisation_id is no public ID")
		}
		// The keyring creates a key at the first Sign, so a wrong ID would fill
		// the key file.
		exists, err := organisation.Exists(ctx, f.reader, orgID)
		if err != nil {
			return nil, err
		}
		if !exists {
			return nil, apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "organisation not found")
		}
	}
	ctx, cancel := context.WithTimeout(ctx, keyringDeadline)
	defer cancel()
	res, err := f.keyring.Sign(ctx, req)
	if err != nil {
		return nil, apierror.Forward(err)
	}
	return res, nil
}

// Hmac forwards the call for PEPPER and RECOVERY_CODE only. The core hashes
// login addresses itself (login spec §4.2).
func (f *Forwarder) Hmac(ctx context.Context, req *keyringv1.HmacRequest) (*keyringv1.HmacResponse, error) {
	switch req.GetPurpose() {
	case keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER, keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE:
	default:
		return nil, apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "purpose not served by Hmac")
	}
	ctx, cancel := context.WithTimeout(ctx, keyringDeadline)
	defer cancel()
	res, err := f.keyring.Hmac(ctx, req)
	if err != nil {
		return nil, apierror.Forward(err)
	}
	return res, nil
}

// Encrypt forwards the call.
func (f *Forwarder) Encrypt(ctx context.Context, req *keyringv1.EncryptRequest) (*keyringv1.EncryptResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, keyringDeadline)
	defer cancel()
	res, err := f.keyring.Encrypt(ctx, req)
	if err != nil {
		return nil, apierror.Forward(err)
	}
	return res, nil
}

// Decrypt forwards the call.
func (f *Forwarder) Decrypt(ctx context.Context, req *keyringv1.DecryptRequest) (*keyringv1.DecryptResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, keyringDeadline)
	defer cancel()
	res, err := f.keyring.Decrypt(ctx, req)
	if err != nil {
		return nil, apierror.Forward(err)
	}
	return res, nil
}

// PublicKeys is refused. The core reads public keys itself, and the access
// table allows the method to nobody.
func (f *Forwarder) PublicKeys(context.Context, *keyringv1.PublicKeysRequest) (*keyringv1.PublicKeysResponse, error) {
	return nil, apierror.New(connect.CodePermissionDenied, apiv1alpha1.ApiErrorReason_PERMISSION_DENIED, "permission denied")
}
