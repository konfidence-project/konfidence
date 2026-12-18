// Package credential implements CredentialService (internal API spec §7a.1).
// It keeps no state: the core stores the hash, the secret, and the codes.
package credential

import (
	"context"
	"errors"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/controlplane/issuer/internal/authenticator"
	"konfidence.cloud/controlplane/issuer/internal/password"
)

const errorDomain = "konfidence.cloud"

// Service implements CredentialService.
type Service struct {
	issuerv1connect.UnimplementedCredentialServiceHandler
	hasher *password.Hasher
	auth   *authenticator.Authenticators
}

// New builds the service.
func New(h *password.Hasher, a *authenticator.Authenticators) *Service {
	return &Service{hasher: h, auth: a}
}

// HashPassword hashes a new password.
func (s *Service) HashPassword(ctx context.Context, req *issuerv1.HashPasswordRequest) (*issuerv1.HashPasswordResponse, error) {
	release, err := s.hasher.Turn(ctx)
	if err != nil {
		return nil, turnError(err)
	}
	defer release()
	hash, err := s.hasher.Hash(ctx, req.GetPassword())
	switch {
	case errors.Is(err, password.ErrLength):
		return nil, detailed(connect.CodeInvalidArgument, "the password has the wrong length", apiv1alpha1.ApiErrorReason_INVALID_REQUEST.String())
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "hash password")
	}
	return &issuerv1.HashPasswordResponse{PasswordHash: hash}, nil
}

// CreateAuthenticator draws a secret for a person who has not confirmed it.
func (s *Service) CreateAuthenticator(ctx context.Context, req *issuerv1.CreateAuthenticatorRequest) (*issuerv1.CreateAuthenticatorResponse, error) {
	secret, key, uri, err := s.auth.Create(ctx, req.GetAccountId(), req.GetEmail())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "create authenticator")
	}
	return &issuerv1.CreateAuthenticatorResponse{Secret: secret, Key: key, OtpauthUri: uri}, nil
}

// ConfirmAuthenticator checks the first code and draws the recovery codes.
func (s *Service) ConfirmAuthenticator(ctx context.Context, req *issuerv1.ConfirmAuthenticatorRequest) (*issuerv1.ConfirmAuthenticatorResponse, error) {
	step, ok, err := s.auth.Check(ctx, req.GetAccountId(), req.GetSecret(), req.GetCode())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "check code")
	}
	if !ok {
		return nil, detailed(connect.CodeInvalidArgument, "the code is wrong", apiv1alpha1.ApiErrorReason_INVALID_REQUEST.String())
	}
	codes, hashes, err := s.auth.NewRecoveryCodes(ctx, req.GetAccountId())
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "create recovery codes")
	}
	return &issuerv1.ConfirmAuthenticatorResponse{Step: step, RecoveryCodes: codes, RecoveryCodeHashes: hashes}, nil
}

func turnError(err error) error {
	if errors.Is(err, password.ErrBusy) {
		return detailed(connect.CodeUnavailable, "too many logins at once", authv1alpha1.AuthErrorReason_LOGIN_BUSY.String())
	}
	return connect.NewError(connect.CodeUnavailable, "hashing unavailable")
}

func detailed(code connect.Code, message, reason string) error {
	err := connect.NewError(code, message)
	detail, packErr := connectproto.NewErrorDetail(&errdetails.ErrorInfo{Domain: errorDomain, Reason: reason})
	if packErr != nil {
		return err
	}
	return err.WithDetail(detail)
}
