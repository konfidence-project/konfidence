package auth

import (
	"bytes"
	"context"
	"encoding/json"
	"slices"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/go-webauthn/webauthn/protocol"
	"github.com/go-webauthn/webauthn/webauthn"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/controlplane/issuer/internal/passkey"
)

// BeginSudo answers the passkeys of the account and whether a code works
// (issuer spec §7.1).
func (s *Service) BeginSudo(ctx context.Context, _ *authv1alpha1.BeginSudoRequest) (*authv1alpha1.BeginSudoResponse, error) {
	id, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	begun, err := s.core.BeginSudo(ctx, &issuerv1.BeginSudoRequest{SessionId: id})
	if err != nil {
		return nil, sessionFailure(err, "begin sudo")
	}
	res := &authv1alpha1.BeginSudoResponse{CodeAllowed: begun.GetHasAuthenticator()}
	if len(begun.GetCredentialIds()) == 0 {
		return res, nil
	}
	creds := make([]webauthn.Credential, 0, len(begun.GetCredentialIds()))
	for _, cid := range begun.GetCredentialIds() {
		creds = append(creds, webauthn.Credential{ID: cid})
	}
	// The session ID is the user ID of the ceremony, so another session cannot
	// finish it.
	assertion, ceremony, err := s.webauthn.BeginLogin(holder{handle: []byte(id), credentials: creds}, webauthn.WithUserVerification(protocol.VerificationRequired))
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "create sudo options")
	}
	options, err := json.Marshal(assertion.Response)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "encode sudo options")
	}
	ceremony.Expires = s.now().Add(passkey.CeremonyLifetime)
	raw, err := json.Marshal(ceremony)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "encode ceremony")
	}
	created, err := s.core.CreateLoginChallenge(ctx, &issuerv1.CreateLoginChallengeRequest{Ceremony: raw})
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "store sudo challenge")
	}
	res.RequestOptionsJson = string(options)
	res.ChallengeId = created.GetChallengeId()
	return res, nil
}

// FinishSudo checks a passkey or a code and renews sudo mode.
func (s *Service) FinishSudo(ctx context.Context, req *authv1alpha1.FinishSudoRequest) (*authv1alpha1.FinishSudoResponse, error) {
	id, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	var renew *issuerv1.RenewSudoRequest
	switch proof := req.GetProof().(type) {
	case *authv1alpha1.FinishSudoRequest_ResponseJson:
		passkeyProof, err := s.checkPasskey(ctx, id, req.GetChallengeId(), proof.ResponseJson)
		if err != nil {
			return nil, err
		}
		renew = &issuerv1.RenewSudoRequest{SessionId: id, Proof: &issuerv1.RenewSudoRequest_Passkey{Passkey: passkeyProof}}
	case *authv1alpha1.FinishSudoRequest_Code:
		codeProof, err := s.checkCode(ctx, id, proof.Code)
		if err != nil {
			return nil, err
		}
		renew = &issuerv1.RenewSudoRequest{SessionId: id, Proof: &issuerv1.RenewSudoRequest_Code{Code: codeProof}}
	default:
		return nil, invalidRequest("a proof is required")
	}
	renewed, err := s.core.RenewSudo(ctx, renew)
	if err != nil {
		switch connect.CodeOf(err) {
		case connect.CodeFailedPrecondition, connect.CodeNotFound:
			return nil, s.sudoFailed("proof")
		}
		return nil, connect.NewError(connect.CodeInternal, "renew sudo")
	}
	setCookie(ctx, renewed.GetSetCookie())
	session, err := s.sessionOf(ctx, id)
	if err != nil {
		return nil, err
	}
	return &authv1alpha1.FinishSudoResponse{Session: session}, nil
}

// EndSudo ends sudo mode and keeps the session.
func (s *Service) EndSudo(ctx context.Context, _ *authv1alpha1.EndSudoRequest) (*authv1alpha1.EndSudoResponse, error) {
	id, err := requireSession(ctx)
	if err != nil {
		return nil, err
	}
	if _, err := s.core.EndSudo(ctx, &issuerv1.EndSudoRequest{SessionId: id}); err != nil {
		return nil, sessionFailure(err, "end sudo")
	}
	session, err := s.sessionOf(ctx, id)
	if err != nil {
		return nil, err
	}
	return &authv1alpha1.EndSudoResponse{Session: session}, nil
}

// checkPasskey verifies the response against the ceremony of this session.
func (s *Service) checkPasskey(ctx context.Context, sessionID, challengeID, responseJSON string) (*issuerv1.PasskeyProof, error) {
	// The challenge goes first, so each response gets one attempt.
	taken, err := s.core.TakeLoginChallenge(ctx, &issuerv1.TakeLoginChallengeRequest{ChallengeId: challengeID})
	if err != nil {
		return nil, s.sudoCoreFailure(err, "challenge")
	}
	var ceremony webauthn.SessionData
	if err := json.Unmarshal(taken.GetCeremony(), &ceremony); err != nil {
		return nil, s.sudoFailed("challenge")
	}
	if !s.now().Before(ceremony.Expires) || !bytes.Equal(ceremony.UserID, []byte(sessionID)) {
		return nil, s.sudoFailed("challenge")
	}
	// The check is done. go-webauthn would compare against the wall clock.
	ceremony.Expires = time.Time{}

	parsed, err := protocol.ParseCredentialRequestResponseBytes([]byte(responseJSON))
	if err != nil {
		return nil, s.sudoFailed("verification")
	}
	// The allowed list holds the passkeys of the account only.
	if !slices.ContainsFunc(ceremony.AllowedCredentialIDs, func(c []byte) bool { return bytes.Equal(c, parsed.RawID) }) {
		return nil, s.sudoFailed("passkey")
	}
	found, err := s.core.FindPasskey(ctx, &issuerv1.FindPasskeyRequest{CredentialId: parsed.RawID})
	if err != nil {
		return nil, s.sudoCoreFailure(err, "passkey")
	}
	// The ceremony holds the allowed list, which go-webauthn would compare with
	// the passkeys of the user. This check is done above.
	ceremony.AllowedCredentialIDs = nil
	ceremony.UserID = found.GetUserHandle()
	owner := holder{handle: found.GetUserHandle(), credentials: []webauthn.Credential{{
		ID:        parsed.RawID,
		PublicKey: found.GetPublicKey(),
		Flags: webauthn.CredentialFlags{
			UserPresent:    true,
			UserVerified:   true,
			BackupEligible: found.GetBackupEligible(),
			BackupState:    found.GetBackupState(),
		},
		Authenticator: webauthn.Authenticator{SignCount: found.GetSignCount()},
	}}}
	credential, err := s.webauthn.ValidateLogin(owner, ceremony, parsed)
	if err != nil {
		return nil, s.sudoFailed("verification")
	}
	if credential.Authenticator.CloneWarning {
		s.log.WarnContext(ctx, "passkey sign count did not grow", "account_id", found.GetAccountId())
	}
	return &issuerv1.PasskeyProof{
		CredentialId: parsed.RawID,
		SignCount:    credential.Authenticator.SignCount,
		BackupState:  credential.Flags.BackupState,
	}, nil
}

// checkCode checks the code against the authenticator of the account.
func (s *Service) checkCode(ctx context.Context, sessionID, code string) (*issuerv1.CodeProof, error) {
	found, err := s.core.FindSudoAuthenticator(ctx, &issuerv1.FindSudoAuthenticatorRequest{SessionId: sessionID})
	if err != nil {
		return nil, s.sudoCoreFailure(err, "code")
	}
	step, ok, err := s.auths.Check(ctx, found.GetAccountId(), found.GetSecret(), code)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "check code")
	}
	if !ok {
		return nil, s.sudoFailed("code")
	}
	return &issuerv1.CodeProof{Step: step, Authenticator: found.GetAuthenticator()}, nil
}

// sessionOf answers the session behind id after sudo mode changed.
func (s *Service) sessionOf(ctx context.Context, id string) (*authv1alpha1.Session, error) {
	res, err := s.core.GetSession(ctx, &issuerv1.GetSessionRequest{SessionId: id})
	if err != nil {
		return nil, sessionFailure(err, "read session")
	}
	return sessionOf(res), nil
}

// sudoFailed logs the cause and returns the one refusal of every wrong proof
// (issuer spec §7.1). The line holds no account and nothing of the request.
func (s *Service) sudoFailed(cause string) error {
	s.log.Info("sudo failed", "cause", cause)
	return detailed(connect.CodeInvalidArgument, "the confirmation failed", authv1alpha1.AuthErrorReason_SUDO_FAILED.String())
}

// sudoCoreFailure maps an answer of the core: a missing row is a wrong proof,
// a wait goes on with its RetryInfo, and anything else is an outage.
func (s *Service) sudoCoreFailure(err error, cause string) error {
	switch connect.CodeOf(err) {
	case connect.CodeNotFound:
		return s.sudoFailed(cause)
	case connect.CodeResourceExhausted:
		return s.coreFailure(err)
	}
	return connect.NewError(connect.CodeInternal, "sudo unavailable")
}

func requireSession(ctx context.Context) (string, error) {
	id := callerSession(ctx)
	if id == "" {
		return "", unauthenticated(apiv1alpha1.ApiErrorReason_UNAUTHENTICATED.String(), "no session")
	}
	return id, nil
}

func sessionFailure(err error, what string) error {
	if connect.CodeOf(err) == connect.CodeNotFound {
		return unauthenticated(apiv1alpha1.ApiErrorReason_UNAUTHENTICATED.String(), "no session")
	}
	return connect.NewError(connect.CodeInternal, what)
}
