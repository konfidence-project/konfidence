// Package signing holds the handlers of KeyringService and the key purposes
// they serve (keyring spec §4 and §6).
package signing

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	"konfidence.cloud/controlplane/keyring/internal/github"
	"konfidence.cloud/controlplane/keyring/internal/kek"
	"konfidence.cloud/controlplane/keyring/internal/keyfile"
)

const (
	errorDomain = "konfidence.cloud"

	maxPayload = 64 << 10
	maxHmac    = 1 << 10

	tokenPayloadType     = "application/vnd.konfidence.access-token.v1+protobuf"
	statementPayloadType = "application/vnd.konfidence.statement.v1+protobuf"
)

// purposeOf maps a purpose of the API to the text of keyring spec §5.4, which
// is also line 2 of the additional data of a wrapping.
var purposeOf = map[keyringv1.KeyPurpose]string{
	keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN:          keyfile.PurposeToken,
	keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT:      keyfile.PurposeStatement,
	keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER:         keyfile.PurposePepper,
	keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS:  keyfile.PurposeLoginAddress,
	keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE:  keyfile.PurposeRecoveryCode,
	keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR:  keyfile.PurposeAuthenticator,
	keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET: purposeWebhookSecret,
	keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL: purposeGitCredential,

	keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL: purposeRegistryCredential,
}

const (
	purposeWebhookSecret = "webhook-secret"
	purposeGitCredential = "git-credential"

	purposeRegistryCredential = "registry-credential"
)

// algorithmOf is the algorithm of each purpose (keyring spec §4).
var algorithmOf = map[keyringv1.KeyPurpose]string{
	keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN:          keyfile.AlgorithmMLDSA65,
	keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT:      keyfile.AlgorithmMLDSA65,
	keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER:         keyfile.AlgorithmHMAC,
	keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS:  keyfile.AlgorithmHMAC,
	keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE:  keyfile.AlgorithmHMAC,
	keyringv1.KeyPurpose_KEY_PURPOSE_AUTHENTICATOR:  keyfile.AlgorithmAESGCM,
	keyringv1.KeyPurpose_KEY_PURPOSE_WEBHOOK_SECRET: keyfile.AlgorithmAESGCM,
	keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL: keyfile.AlgorithmAESGCM,

	keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL: keyfile.AlgorithmAESGCM,
}

// payloadTypeOf is the payload type that each signing purpose accepts.
var payloadTypeOf = map[keyringv1.KeyPurpose]string{
	keyringv1.KeyPurpose_KEY_PURPOSE_TOKEN:     tokenPayloadType,
	keyringv1.KeyPurpose_KEY_PURPOSE_STATEMENT: statementPayloadType,
}

var macPurposes = map[keyringv1.KeyPurpose]bool{
	keyringv1.KeyPurpose_KEY_PURPOSE_PEPPER:        true,
	keyringv1.KeyPurpose_KEY_PURPOSE_LOGIN_ADDRESS: true,
	keyringv1.KeyPurpose_KEY_PURPOSE_RECOVERY_CODE: true,
}

// Service implements KeyringService.
type Service struct {
	kekPath     string
	keyFilePath string
	log         *slog.Logger
	github      *github.Client

	// loadMu serialises the look for the KEK file. kek is set once, and never
	// replaced.
	loadMu sync.Mutex
	kek    atomic.Pointer[kek.KEK]
}

var _ keyringv1connect.KeyringServiceHandler = (*Service)(nil)

// New reads the KEK file at kekPath when it exists. A missing file leaves the
// service without a KEK. A file that breaks keyring spec §5.2 is an error.
func New(kekPath, keyFilePath string, log *slog.Logger, gh *github.Client) (*Service, error) {
	s := &Service{kekPath: kekPath, keyFilePath: keyFilePath, log: log, github: gh}
	if err := kek.RemoveLeftovers(kekPath); err != nil {
		return nil, err
	}
	k, err := kek.Load(kekPath)
	switch {
	case err == nil:
		s.kek.Store(k)
		log.Info("keyring kek opened", "path", kekPath, "kek_id", k.ID())
	case !isNotExist(err):
		return nil, err
	}
	return s, nil
}

// Sign signs the DSSE encoding of the payload with the key of the request.
func (s *Service) Sign(_ context.Context, req *keyringv1.SignRequest) (*keyringv1.SignResponse, error) {
	payloadType, ok := payloadTypeOf[req.GetPurpose()]
	if !ok || req.GetPayloadType() != payloadType ||
		len(req.GetPayload()) < 1 || len(req.GetPayload()) > maxPayload ||
		!validScope(req.GetOrganisationId()) {
		return nil, invalidRequest()
	}
	seed, err := s.unwrap(req.GetPurpose(), req.GetOrganisationId(), req.GetKey())
	if err != nil {
		return nil, err
	}
	sk, err := mldsa.NewPrivateKey(mldsa.MLDSA65(), seed)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "load the key")
	}
	if !bytes.Equal(sk.PublicKey().Bytes(), req.GetPublicKey()) {
		return nil, failedPrecondition("the public key of the request is not the public key of the key")
	}
	signature, err := sk.Sign(rand.Reader, pae(req.GetPayloadType(), req.GetPayload()), &mldsa.Options{})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "sign")
	}
	return &keyringv1.SignResponse{Signature: signature, KeyId: req.GetKey().GetKeyId()}, nil
}

// pae is the pre-authentication encoding of DSSE.
func pae(payloadType string, payload []byte) []byte {
	return fmt.Appendf(nil, "DSSEv1 %d %s %d %s", len(payloadType), payloadType, len(payload), payload)
}

// Hmac applies the key of the request to the data.
func (s *Service) Hmac(_ context.Context, req *keyringv1.HmacRequest) (*keyringv1.HmacResponse, error) {
	if !macPurposes[req.GetPurpose()] ||
		len(req.GetData()) < 1 || len(req.GetData()) > maxHmac ||
		(req.GetKeyId() != "" && req.GetKeyId() != req.GetKey().GetKeyId()) {
		return nil, invalidRequest()
	}
	secret, err := s.unwrap(req.GetPurpose(), "", req.GetKey())
	if err != nil {
		return nil, err
	}
	return &keyringv1.HmacResponse{Mac: mac(secret, req.GetData()), KeyId: req.GetKey().GetKeyId()}, nil
}

func mac(secret, data []byte) []byte {
	m := hmac.New(sha256.New, secret)
	m.Write(data)
	return m.Sum(nil)
}

func validScope(organisationID string) bool {
	return organisationID == "" || keyfile.ValidOrganisationID(organisationID)
}

// unwrap checks the key of a request, and opens it for the purpose, the scope,
// and the key ID of the request.
func (s *Service) unwrap(purpose keyringv1.KeyPurpose, organisationID string, key *keyringv1.WrappedKey) ([]byte, error) {
	if key.GetKeyId() == "" {
		return nil, invalidRequest()
	}
	k := s.kek.Load()
	if k == nil {
		return nil, failedPrecondition("the keyring holds no KEK")
	}
	secret, err := k.Unwrap(purposeOf[purpose], organisationID, key.GetKeyId(), key.GetWrapped())
	if err != nil {
		return nil, failedPrecondition("the wrapped key does not open for this KEK, purpose, scope, and key ID")
	}
	return secret, nil
}

// invalidRequest names no field and no value, because a payload can hold a
// secret.
func invalidRequest() error {
	return withReason(connect.NewError(connect.CodeInvalidArgument, "the request breaks a rule of the call"), apiv1alpha1.ApiErrorReason_INVALID_REQUEST)
}

// failedPrecondition carries no reason (keyring spec §6.4).
func failedPrecondition(msg string) error {
	return connect.NewError(connect.CodeFailedPrecondition, msg)
}

func withReason(err *connect.Error, reason apiv1alpha1.ApiErrorReason) error {
	return withReasonText(err, reason.String())
}

func withReasonText(err *connect.Error, reason string) error {
	detail, packErr := connectproto.NewErrorDetail(&errdetails.ErrorInfo{Domain: errorDomain, Reason: reason})
	if packErr != nil {
		return err
	}
	return err.WithDetail(detail)
}
