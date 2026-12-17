package core_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"sync/atomic"
	"time"

	"connectrpc.com/connect/v2"
	"github.com/descope/virtualwebauthn"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	. "github.com/onsi/gomega"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/internal/runtime"
)

// The layout spec forbids a test of the core to import the issuer, so the
// suite runs its own issuer under the same name (setup spec §10). It follows
// the rules of a registration in issuer spec §5.1 and keeps no state.
//
// It differs on purpose from controlplane/issuer/internal/passkey in one way:
// it lets go-webauthn judge the expiry of a ceremony by the wall clock, where
// the real issuer judges it by a clock of its own. The core tests move the
// expiry of a challenge in the database instead, so they need no clock.

type testIssuerConfig struct{}

// issuerOutage is the cause of a failure of the test issuer. A client of the
// core must never see it (public API spec §10).
const issuerOutage = "the passkey store of the issuer is unreachable"

// issuerSwitch lets a test break the issuer of a running process.
type issuerSwitch struct {
	broken atomic.Bool
}

// fail makes every later call of the issuer fail with issuerOutage.
func (s *issuerSwitch) fail() { s.broken.Store(true) }

func testIssuer(sw *issuerSwitch) runtime.Component {
	return runtime.DefineRequestPath("issuer", testIssuerConfig{},
		func(ctx context.Context, env runtime.RequestPathEnv, cfg testIssuerConfig) (runtime.Service, error) {
			return newTestIssuer(ctx, env, cfg, sw)
		})
}

func newTestIssuer(_ context.Context, env runtime.RequestPathEnv, _ testIssuerConfig, sw *issuerSwitch) (runtime.Service, error) {
	if env.PublicURL == nil {
		return nil, errors.New("test issuer: publicURL is empty")
	}
	registration := webauthn.TimeoutConfig{Enforce: true, Timeout: 5 * time.Minute, TimeoutUVD: 5 * time.Minute}
	w, err := webauthn.New(&webauthn.Config{
		RPID:                  env.PublicURL.Hostname(),
		RPDisplayName:         "Konfidence",
		RPOrigins:             []string{env.PublicURL.Scheme + "://" + env.PublicURL.Host},
		AttestationPreference: protocol.PreferNoAttestation,
		AuthenticatorSelection: protocol.AuthenticatorSelection{
			ResidentKey:      protocol.ResidentKeyRequirementRequired,
			UserVerification: protocol.VerificationRequired,
		},
		Timeouts: webauthn.TimeoutsConfig{Login: registration, Registration: registration},
	})
	if err != nil {
		return nil, err
	}
	issuerv1connect.RegisterPasskeyServiceHandler(env.Internal, &testPasskeys{webauthn: w, sw: sw})
	return runtime.HandlersOnly(), nil
}

type testPasskeys struct {
	issuerv1connect.UnimplementedPasskeyServiceHandler
	webauthn *webauthn.WebAuthn
	sw       *issuerSwitch
}

func (s *testPasskeys) outage() error {
	if s.sw.broken.Load() {
		return connect.NewError(connect.CodeUnavailable, issuerOutage)
	}
	return nil
}

// passkeyUser is the account the core is about to create, as go-webauthn
// sees it.
type passkeyUser struct {
	handle      []byte
	name        string
	displayName string
}

func (u passkeyUser) WebAuthnID() []byte                         { return u.handle }
func (u passkeyUser) WebAuthnName() string                       { return u.name }
func (u passkeyUser) WebAuthnDisplayName() string                { return u.displayName }
func (u passkeyUser) WebAuthnCredentials() []webauthn.Credential { return nil }

func (s *testPasskeys) BeginRegistration(_ context.Context, req *issuerv1.BeginRegistrationRequest) (*issuerv1.BeginRegistrationResponse, error) {
	if err := s.outage(); err != nil {
		return nil, err
	}
	user := passkeyUser{handle: req.GetUserHandle(), name: req.GetUserName(), displayName: req.GetUserDisplayName()}
	creation, session, err := s.webauthn.BeginRegistration(user)
	if err != nil {
		return nil, refused()
	}
	options, err := json.Marshal(creation.Response)
	if err != nil {
		return nil, err
	}
	ceremony, err := json.Marshal(session)
	if err != nil {
		return nil, err
	}
	return &issuerv1.BeginRegistrationResponse{CreationOptionsJson: string(options), Ceremony: ceremony}, nil
}

func (s *testPasskeys) FinishRegistration(_ context.Context, req *issuerv1.FinishRegistrationRequest) (*issuerv1.FinishRegistrationResponse, error) {
	if err := s.outage(); err != nil {
		return nil, err
	}
	var session webauthn.SessionData
	if err := json.Unmarshal(req.GetCeremony(), &session); err != nil {
		return nil, refused()
	}
	if !bytes.Equal(session.UserID, req.GetUserHandle()) {
		return nil, refused()
	}
	parsed, err := protocol.ParseCredentialCreationResponseBytes([]byte(req.GetResponseJson()))
	if err != nil {
		return nil, refused()
	}
	// go-webauthn refuses an expired ceremony here by the wall clock. The real
	// issuer checks the expiry first by its own clock (see the top of the file).
	credential, err := s.webauthn.CreateCredential(passkeyUser{handle: req.GetUserHandle()}, session, parsed)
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

// refused is the answer of issuer spec §5.1 to every refused registration.
func refused() error {
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "the passkey registration was refused")
}

// browserCreatesPasskey answers the creation options of BeginSetup as a
// browser on origin does with a passkey of a verified user.
func browserCreatesPasskey(creationOptionsJSON, origin string) string {
	options, err := virtualwebauthn.ParseAttestationOptions(creationOptionsJSON)
	Expect(err).NotTo(HaveOccurred())
	rp := virtualwebauthn.RelyingParty{ID: options.RelyingPartyID, Name: options.RelyingPartyName, Origin: origin}
	return virtualwebauthn.CreateAttestationResponse(rp, virtualwebauthn.NewAuthenticator(),
		virtualwebauthn.NewCredential(virtualwebauthn.KeyTypeEC2), *options)
}
