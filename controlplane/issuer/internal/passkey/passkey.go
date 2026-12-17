// Package passkey creates passkey registrations and verifies their responses
// (issuer spec §5.1). It keeps no state.
package passkey

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
)

const (
	errorDomain = "konfidence.cloud"
	// CeremonyLifetime is how long a registration or a login ceremony lives
	// (issuer spec §5.1, §5.2).
	CeremonyLifetime = 5 * time.Minute
)

// Service implements PasskeyService.
type Service struct {
	issuerv1connect.UnimplementedPasskeyServiceHandler
	webauthn *webauthn.WebAuthn
	now      func() time.Time
}

// New builds the service. The relying party comes only from publicURL.
func New(publicURL *url.URL, now func() time.Time) (*Service, error) {
	w, err := NewWebAuthn(publicURL)
	if err != nil {
		return nil, err
	}
	return &Service{webauthn: w, now: now}, nil
}

// NewWebAuthn builds the relying party of the installation, for registration
// and login alike. It comes only from publicURL (issuer spec §2).
func NewWebAuthn(publicURL *url.URL) (*webauthn.WebAuthn, error) {
	if publicURL == nil {
		return nil, errors.New("passkey: publicURL is empty")
	}
	timeout := webauthn.TimeoutConfig{Enforce: true, Timeout: CeremonyLifetime, TimeoutUVD: CeremonyLifetime}
	w, err := webauthn.New(&webauthn.Config{
		RPID:                  publicURL.Hostname(),
		RPDisplayName:         "Konfidence",
		RPOrigins:             []string{publicURL.Scheme + "://" + publicURL.Host},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: timeout, Registration: timeout},
	})
	if err != nil {
		return nil, fmt.Errorf("passkey: %w", err)
	}
	return w, nil
}

// user is the account the core is about to create, as go-webauthn sees it.
type user struct {
	handle      []byte
	name        string
	displayName string
}

func (u user) WebAuthnID() []byte                         { return u.handle }
func (u user) WebAuthnName() string                       { return u.name }
func (u user) WebAuthnDisplayName() string                { return u.displayName }
func (u user) WebAuthnCredentials() []webauthn.Credential { return nil }

// BeginRegistration answers the options for the browser and the ceremony.
func (s *Service) BeginRegistration(_ context.Context, req *issuerv1.BeginRegistrationRequest) (*issuerv1.BeginRegistrationResponse, error) {
	creation, session, err := s.webauthn.BeginRegistration(user{
		handle:      req.GetUserHandle(),
		name:        req.GetUserName(),
		displayName: req.GetUserDisplayName(),
	})
	if err != nil {
		return nil, refused()
	}
	options, err := json.Marshal(creation.Response)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "encode creation options")
	}
	// The ceremony lives by the clock of the issuer, not the wall clock of
	// go-webauthn, so a test moves it and both agree in production.
	session.Expires = s.now().Add(CeremonyLifetime)
	ceremony, err := json.Marshal(session)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "encode ceremony")
	}
	return &issuerv1.BeginRegistrationResponse{CreationOptionsJson: string(options), Ceremony: ceremony}, nil
}

// FinishRegistration verifies the response against the ceremony.
func (s *Service) FinishRegistration(_ context.Context, req *issuerv1.FinishRegistrationRequest) (*issuerv1.FinishRegistrationResponse, error) {
	var session webauthn.SessionData
	if err := json.Unmarshal(req.GetCeremony(), &session); err != nil {
		return nil, refused()
	}
	// A ceremony without expiry is refused too.
	if !s.now().Before(session.Expires) {
		return nil, refused()
	}
	// The check is done. go-webauthn would compare against the wall clock.
	session.Expires = time.Time{}
	if !bytes.Equal(session.UserID, req.GetUserHandle()) {
		return nil, refused()
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes([]byte(req.GetResponseJson()))
	if err != nil {
		return nil, refused()
	}
	credential, err := s.webauthn.CreateCredential(user{handle: req.GetUserHandle()}, session, parsed)
	if err != nil {
		return nil, refused()
	}
	transports := make([]string, 0, len(credential.Transport))
	for _, t := range credential.Transport {
		transports = append(transports, string(t))
	}
	return &issuerv1.FinishRegistrationResponse{
		CredentialId:   credential.ID,
		PublicKey:      credential.PublicKey,
		SignCount:      credential.Authenticator.SignCount,
		Aaguid:         credential.Authenticator.AAGUID,
		Transports:     transports,
		BackupEligible: credential.Flags.BackupEligible,
		BackupState:    credential.Flags.BackupState,
	}, nil
}

// refused is the one answer to every refused registration. It names no cause,
// because the cause could echo the ceremony or the response.
func refused() error {
	err := connect.NewError(connect.CodeInvalidArgument, "the passkey registration was refused")
	detail, packErr := connectproto.NewErrorDetail(&errdetails.ErrorInfo{
		Domain: errorDomain,
		Reason: apiv1alpha1.ApiErrorReason_INVALID_REQUEST.String(),
	})
	if packErr != nil {
		return err
	}
	return err.WithDetail(detail)
}
