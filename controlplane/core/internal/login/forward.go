package login

import (
	"context"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"

	authv1alpha1 "konfidence.cloud/api/konfidence/auth/v1alpha1"
	"konfidence.cloud/api/konfidence/auth/v1alpha1/authv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/apierror"
)

const (
	// issuerDeadline is the limit of every call to the issuer (internal API §8).
	issuerDeadline = 5 * time.Second
	sessionHeader  = "Konfidence-Session-Id"
	setCookieKey   = "Set-Cookie"
)

// Forwarder passes the calls of AuthService on to the issuer (login spec §3).
type Forwarder struct {
	issuer authv1alpha1connect.AuthServiceClient
}

var _ authv1alpha1connect.AuthServiceHandler = (*Forwarder)(nil)

// NewForwarder returns the forwarder to the issuer behind c.
func NewForwarder(c authv1alpha1connect.AuthServiceClient) *Forwarder {
	return &Forwarder{issuer: c}
}

// forward runs call with a deadline of 5 s. It sends the issuer the message and
// the ID of the session of the caller, and brings back Set-Cookie and errors
// with a reason. The client sets no header of the call (internal API §7b).
func forward[Req, Res any](ctx context.Context, call func(context.Context, *Req) (*Res, error), req *Req) (*Res, error) {
	server, hasServer := connect.CallInfoForServerContext(ctx)
	sessionID := access.CallerFrom(ctx).SessionID

	ctx, cancel := context.WithTimeout(ctx, issuerDeadline)
	defer cancel()
	ctx, info := connect.NewClientContext(ctx)
	if sessionID != uuid.Nil {
		info.RequestHeader().Set(sessionHeader, sessionID.String())
	}
	res, err := call(ctx, req)
	if err != nil {
		return nil, apierror.Forward(err)
	}
	if hasServer {
		for _, v := range info.ResponseHeader().Values(setCookieKey) {
			server.ResponseHeader().Add(setCookieKey, v)
		}
	}
	return res, nil
}

// BeginPasskey forwards the call.
func (f *Forwarder) BeginPasskey(ctx context.Context, req *authv1alpha1.BeginPasskeyRequest) (*authv1alpha1.BeginPasskeyResponse, error) {
	return forward(ctx, f.issuer.BeginPasskey, req)
}

// FinishPasskey forwards the call.
func (f *Forwarder) FinishPasskey(ctx context.Context, req *authv1alpha1.FinishPasskeyRequest) (*authv1alpha1.FinishPasskeyResponse, error) {
	return forward(ctx, f.issuer.FinishPasskey, req)
}

// LoginPassword forwards the call.
func (f *Forwarder) LoginPassword(ctx context.Context, req *authv1alpha1.LoginPasswordRequest) (*authv1alpha1.LoginPasswordResponse, error) {
	return forward(ctx, f.issuer.LoginPassword, req)
}

// VerifyCode forwards the call.
func (f *Forwarder) VerifyCode(ctx context.Context, req *authv1alpha1.VerifyCodeRequest) (*authv1alpha1.VerifyCodeResponse, error) {
	return forward(ctx, f.issuer.VerifyCode, req)
}

// UseRecoveryCode forwards the call.
func (f *Forwarder) UseRecoveryCode(ctx context.Context, req *authv1alpha1.UseRecoveryCodeRequest) (*authv1alpha1.UseRecoveryCodeResponse, error) {
	return forward(ctx, f.issuer.UseRecoveryCode, req)
}

// ConfirmAuthenticator forwards the call.
func (f *Forwarder) ConfirmAuthenticator(ctx context.Context, req *authv1alpha1.ConfirmAuthenticatorRequest) (*authv1alpha1.ConfirmAuthenticatorResponse, error) {
	return forward(ctx, f.issuer.ConfirmAuthenticator, req)
}

// GetSession forwards the call.
func (f *Forwarder) GetSession(ctx context.Context, req *authv1alpha1.GetSessionRequest) (*authv1alpha1.GetSessionResponse, error) {
	return forward(ctx, f.issuer.GetSession, req)
}

// Logout forwards the call.
func (f *Forwarder) Logout(ctx context.Context, req *authv1alpha1.LogoutRequest) (*authv1alpha1.LogoutResponse, error) {
	return forward(ctx, f.issuer.Logout, req)
}
