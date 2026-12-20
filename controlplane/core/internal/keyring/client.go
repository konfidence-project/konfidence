package keyring

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sync/atomic"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"google.golang.org/protobuf/proto"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/internal/runtime"
)

// errRefusedKey ends the transaction of a key that the table refused.
var errRefusedKey = errors.New("keyring: table refused the key")

// Client is the one way for the core to call the keyring. It fills `key` from
// the table, so a caller never passes a wrapped key (keyring spec §7).
type Client struct {
	store   Store
	keyring keyringv1connect.KeyringServiceClient
	log     *slog.Logger
	// started turns true once the start steps passed. Before that, a replica
	// with a wrong KEK would store keys the other replicas cannot use.
	started atomic.Bool
}

// NewClient returns the client for the keyring behind kr.
func NewClient(store Store, kr keyringv1connect.KeyringServiceClient, log *slog.Logger) *Client {
	return &Client{store: store, keyring: kr, log: log}
}

// call runs one call of the keyring with the deadline and no retry. A call
// inside a transaction is a bug (D-300).
func call[Res any](ctx context.Context, fn func(context.Context) (*Res, error)) (*Res, error) {
	if runtime.InTransaction(ctx) {
		return nil, errors.New("keyring: call inside a transaction")
	}
	ctx, cancel := context.WithTimeout(ctx, keyringDeadline)
	defer cancel()
	return fn(ctx)
}

func invalid(msg string) error {
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, msg)
}

func unavailable() error {
	return apierror.New(connect.CodeUnavailable, apiv1alpha1.ApiErrorReason_INTERNAL, "keyring not started")
}

func notFound(msg string) error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, msg)
}

// Sign signs with the key of the purpose and the scope. A scope without a key
// gets one first (keyring spec §7.2).
func (c *Client) Sign(ctx context.Context, req *keyringv1.SignRequest) (*keyringv1.SignResponse, error) {
	if !c.started.Load() {
		return nil, unavailable()
	}
	switch req.GetPurpose() {
	case keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN, keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT:
	default:
		return nil, invalid("purpose not served by Sign")
	}
	org, err := parseOrganisation(req.GetOrganisationId())
	if err != nil {
		return nil, invalid("organisation_id is no public ID")
	}
	text, _ := purposeText(req.GetPurpose())
	row, ok, err := findByScope(ctx, c.store, text, org)
	if err != nil {
		return nil, err
	}
	if !ok {
		if row, err = c.createKey(ctx, req.GetPurpose(), text, org); err != nil {
			return nil, err
		}
	}
	out := proto.Clone(req).(*keyringv1.SignRequest)
	out.Key = wrappedOf(row)
	out.PublicKey = row.PublicKey
	res, err := call(ctx, func(ctx context.Context) (*keyringv1.SignResponse, error) { return c.keyring.Sign(ctx, out) })
	if err != nil {
		return nil, apierror.Forward(err)
	}
	return res, nil
}

// Hmac computes the MAC with the key of key_id, or with the key of the purpose
// when key_id is empty. An unknown key answers not_found before any call.
func (c *Client) Hmac(ctx context.Context, req *keyringv1.HmacRequest) (*keyringv1.HmacResponse, error) {
	if !c.started.Load() {
		return nil, unavailable()
	}
	text, ok := purposeText(req.GetPurpose())
	if !ok {
		return nil, invalid("purpose missing")
	}
	row, err := c.lookup(ctx, text, req.GetKeyId())
	if err != nil {
		return nil, err
	}
	out := proto.Clone(req).(*keyringv1.HmacRequest)
	out.Key = wrappedOf(row)
	res, err := call(ctx, func(ctx context.Context) (*keyringv1.HmacResponse, error) { return c.keyring.Hmac(ctx, out) })
	if err != nil {
		return nil, apierror.Forward(err)
	}
	return res, nil
}

// Encrypt encrypts with the key of the purpose. The scope is the installation,
// or the organisation of the request. An organisation without a GIT_CREDENTIAL
// key gets one first (keyring spec §7.2).
func (c *Client) Encrypt(ctx context.Context, req *keyringv1.EncryptRequest) (*keyringv1.EncryptResponse, error) {
	if !c.started.Load() {
		return nil, unavailable()
	}
	text, ok := purposeText(req.GetPurpose())
	if !ok {
		return nil, invalid("purpose missing")
	}
	org, err := parseOrganisation(req.GetOrganisationId())
	if err != nil {
		return nil, invalid("organisation_id is no public ID")
	}
	row, found, err := findByScope(ctx, c.store, text, org)
	if err != nil {
		return nil, err
	}
	if !found {
		if req.GetPurpose() != keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL {
			return nil, notFound("key not found")
		}
		if !org.Valid {
			return nil, invalid("organisation_id missing")
		}
		if row, err = c.createKey(ctx, req.GetPurpose(), text, org); err != nil {
			return nil, err
		}
	}
	out := proto.Clone(req).(*keyringv1.EncryptRequest)
	out.Key = wrappedOf(row)
	res, err := call(ctx, func(ctx context.Context) (*keyringv1.EncryptResponse, error) { return c.keyring.Encrypt(ctx, out) })
	if err != nil {
		return nil, apierror.Forward(err)
	}
	return res, nil
}

// Decrypt decrypts with the key of key_id, which it requires.
func (c *Client) Decrypt(ctx context.Context, req *keyringv1.DecryptRequest) (*keyringv1.DecryptResponse, error) {
	if !c.started.Load() {
		return nil, unavailable()
	}
	text, ok := purposeText(req.GetPurpose())
	if !ok {
		return nil, invalid("purpose missing")
	}
	if req.GetKeyId() == "" {
		return nil, invalid("key_id missing")
	}
	row, err := c.lookup(ctx, text, req.GetKeyId())
	if err != nil {
		return nil, err
	}
	out := proto.Clone(req).(*keyringv1.DecryptRequest)
	out.Key = wrappedOf(row)
	res, err := call(ctx, func(ctx context.Context) (*keyringv1.DecryptResponse, error) { return c.keyring.Decrypt(ctx, out) })
	if err != nil {
		return nil, apierror.Forward(err)
	}
	return res, nil
}

// lookup finds the key of keyID, or the installation key of the purpose when
// keyID is empty. A key of another purpose counts as unknown.
func (c *Client) lookup(ctx context.Context, purpose, keyID string) (KeyringKey, error) {
	if keyID == "" {
		row, ok, err := findByScope(ctx, c.store, purpose, nullUUID(nil))
		if err != nil {
			return KeyringKey{}, err
		}
		if !ok {
			return KeyringKey{}, notFound("key not found")
		}
		return row, nil
	}
	row, ok, err := findByKeyID(ctx, c.store, keyID)
	if err != nil {
		return KeyringKey{}, err
	}
	if !ok || row.Purpose != purpose {
		return KeyringKey{}, notFound("key not found")
	}
	return row, nil
}

// createKey asks the keyring for a key and inserts it. When another replica
// inserted the scope first, the row of that replica wins and this one logs
// nothing (keyring spec §7.2).
func (c *Client) createKey(ctx context.Context, purpose keyringv1.KeyPurpose, text string, org uuid.NullUUID) (KeyringKey, error) {
	res, err := call(ctx, func(ctx context.Context) (*keyringv1.CreateKeyResponse, error) {
		return c.keyring.CreateKey(ctx, &keyringv1.CreateKeyRequest{Purpose: purpose, OrganisationId: organisationText(org)})
	})
	if err != nil {
		return KeyringKey{}, apierror.Forward(err)
	}
	var inserted bool
	err = c.store.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		var err error
		inserted, err = storeKey(ctx, tx, res.GetKey())
		return err
	})
	if err != nil {
		return KeyringKey{}, err
	}
	if inserted {
		c.log.WarnContext(ctx, "keyring key created", slog.String("purpose", text), slog.String("key_id", res.GetKey().GetKey().GetKeyId()))
	}
	row, ok, err := findByScope(ctx, c.store, text, org)
	if err != nil {
		return KeyringKey{}, err
	}
	if !ok {
		return KeyringKey{}, fmt.Errorf("keyring: key of purpose %s missing after insert", text)
	}
	return row, nil
}
