// Package signing holds the handlers of KeyringService and the key purposes
// they serve (keyring spec §4 and §6).
package signing

import (
	"context"
	"crypto/hmac"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"fmt"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/keyring/internal/keyfile"
)

const (
	errorDomain = "konfidence.cloud"

	maxPayload = 64 << 10
	maxHmac    = 1 << 10

	tokenPayloadType     = "application/vnd.konfidence.access-token.v1+protobuf"
	statementPayloadType = "application/vnd.konfidence.statement.v1+protobuf"
)

// signing purposes with the payload type that each accepts.
var signing = map[keyringv1.KeyPurpose]struct{ file, payloadType string }{
	keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN:     {keyfile.PurposeToken, tokenPayloadType},
	keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT: {keyfile.PurposeStatement, statementPayloadType},
}

var macPurposes = map[keyringv1.KeyPurpose]string{
	keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER:        keyfile.PurposePepper,
	keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS: keyfile.PurposeLoginAddress,
	keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE: keyfile.PurposeRecoveryCode,
}

// Service implements KeyringService.
type Service struct {
	file *keyfile.File
}

var _ keyringv1connect.KeyringServiceHandler = (*Service)(nil)

// New serves the keys of file.
func New(file *keyfile.File) *Service { return &Service{file: file} }

// Sign signs the DSSE encoding of the payload with the key of the scope. It
// creates that key at the first call.
func (s *Service) Sign(_ context.Context, req *keyringv1.SignRequest) (*keyringv1.SignResponse, error) {
	p, ok := signing[req.GetPurpose()]
	if !ok || req.GetPayloadType() != p.payloadType ||
		len(req.GetPayload()) < 1 || len(req.GetPayload()) > maxPayload ||
		!validScope(req.GetOrganisationId()) {
		return nil, invalidRequest()
	}
	key, err := s.file.Ensure(p.file, req.GetOrganisationId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "store the key")
	}
	sk, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), key.Secret())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "load the key")
	}
	signature, err := sk.Sign(rand.Reader, pae(req.GetPayloadType(), req.GetPayload()), &mldsa.Options{})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "sign")
	}
	return &keyringv1.SignResponse{Signature: signature, KeyId: key.ID}, nil
}

// pae is the pre-authentication encoding of DSSE.
func pae(payloadType string, payload []byte) []byte {
	return fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(payloadType), payloadType, len(payload), payload)
}

// Hmac applies the key of the purpose to the data.
func (s *Service) Hmac(_ context.Context, req *keyringv1.HmacRequest) (*keyringv1.HmacResponse, error) {
	purpose, ok := macPurposes[req.GetPurpose()]
	if !ok ||
		len(req.GetData()) < 1 || len(req.GetData()) > maxHmac {
		return nil, invalidRequest()
	}
	var (
		key keyfile.Key
	)
	if id := req.GetKeyId(); id == "" {
		key, ok = s.file.Lookup(purpose, "")
	} else {
		key, ok = s.file.ByID(purpose, id)
	}
	if !ok {
		return nil, notFound()
	}
	mac := hmac.New(sha256.New, key.Secret())
	mac.Write(req.GetData())
	return &keyringv1.HmacResponse{Mac: mac.Sum(nil), KeyId: key.ID}, nil
}

// PublicKeys lists the verification keys of a scope. It creates none.
func (s *Service) PublicKeys(_ context.Context, req *keyringv1.PublicKeysRequest) (*keyringv1.PublicKeysResponse, error) {
	p, ok := signing[req.GetPurpose()]
	if !ok || !validScope(req.GetOrganisationId()) {
		return nil, invalidRequest()
	}
	res := &keyringv1.PublicKeysResponse{}
	for _, key := range s.file.Keys(p.file, req.GetOrganisationId()) {
		sk, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), key.Secret())
		if err != nil {
			return nil, connect.NewError(connect.CodeInternal, "load the key")
		}
		res.Keys = append(res.Keys, &keyringv1.PublicKey{
			KeyId:     key.ID,
			Algorithm: key.Algorithm,
			Key:       sk.PublicKey().Bytes(),
		})
	}
	return res, nil
}

func validScope(organisationID string) bool {
	return organisationID == "" || keyfile.ValidOrganisationID(organisationID)
}

// invalidRequest names no field and no value, because a payload can hold a
// secret.
func invalidRequest() error {
	return withReason(connect.NewError(connect.CodeInvalidArgument, "the request breaks a rule of the call"), apiv1alpha1.ApiErrorReason_INVALID_REQUEST)
}

func notFound() error {
	return withReason(connect.NewError(connect.CodeNotFound, "the key does not exist"), apiv1alpha1.ApiErrorReason_NOT_FOUND)
}

func withReason(err *connect.Error, reason apiv1alpha1.ApiErrorReason) error {
	detail, packErr := connectproto.NewErrorDetail(&errdetails.ErrorInfo{Domain: errorDomain, Reason: reason.String()})
	if packErr != nil {
		return err
	}
	return err.WithDetail(detail)
}
