package login

import (
	"context"
	"net/http"
	"net/netip"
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
	agentHeader    = "Konfidence-Client-Agent"
	addressHeader  = "Konfidence-Client-Address"
	setCookieKey   = "Set-Cookie"
)

// Forwarder passes the calls of AuthService on to the issuer (login spec §3).
type Forwarder struct {
	issuer  authv1alpha1connect.AuthServiceClient
	trusted []netip.Prefix
}

var _ authv1alpha1connect.AuthServiceHandler = (*Forwarder)(nil)

// NewForwarder returns the forwarder to the issuer behind c. trusted are the
// proxies whose X-Forwarded-For the core believes (login spec §5.2).
func NewForwarder(c authv1alpha1connect.AuthServiceClient, trusted []netip.Prefix) *Forwarder {
	return &Forwarder{issuer: c, trusted: trusted}
}

// forward runs call with a deadline of 5 s. It sends the issuer the message and
// the ID of the session of the caller and the client data, and brings back
// Set-Cookie and errors with a reason. The core builds all three headers
// itself, so no header of the client reaches the issuer (internal API §7b).
func forward[Req, Res any](ctx context.Context, trusted []netip.Prefix, call func(context.Context, *Req) (*Res, error), req *Req) (*Res, error) {
	server, hasServer := connect.CallInfoForServerContext(ctx)
	sessionID := access.CallerFrom(ctx).SessionID
	var client Client
	if hasServer {
		header := make(http.Header)
		for k, v := range server.RequestHeader().All() {
			header[k] = v
		}
		client = ClientOf(header, server.PeerAddr, trusted)
	}

	ctx, cancel := context.WithTimeout(ctx, issuerDeadline)
	defer cancel()
	ctx, info := connect.NewClientContext(ctx)
	if sessionID != uuid.Nil {
		info.RequestHeader().Set(sessionHeader, sessionID.String())
	}
	info.RequestHeader().Set(agentHeader, client.UserAgent)
	if client.Address.IsValid() {
		info.RequestHeader().Set(addressHeader, client.Address.String())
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
	return forward(ctx, f.trusted, f.issuer.BeginPasskey, req)
}

// FinishPasskey forwards the call.
func (f *Forwarder) FinishPasskey(ctx context.Context, req *authv1alpha1.FinishPasskeyRequest) (*authv1alpha1.FinishPasskeyResponse, error) {
	return forward(ctx, f.trusted, f.issuer.FinishPasskey, req)
}

// LoginPassword forwards the call.
func (f *Forwarder) LoginPassword(ctx context.Context, req *authv1alpha1.LoginPasswordRequest) (*authv1alpha1.LoginPasswordResponse, error) {
	return forward(ctx, f.trusted, f.issuer.LoginPassword, req)
}

// VerifyCode forwards the call.
func (f *Forwarder) VerifyCode(ctx context.Context, req *authv1alpha1.VerifyCodeRequest) (*authv1alpha1.VerifyCodeResponse, error) {
	return forward(ctx, f.trusted, f.issuer.VerifyCode, req)
}

// UseRecoveryCode forwards the call.
func (f *Forwarder) UseRecoveryCode(ctx context.Context, req *authv1alpha1.UseRecoveryCodeRequest) (*authv1alpha1.UseRecoveryCodeResponse, error) {
	return forward(ctx, f.trusted, f.issuer.UseRecoveryCode, req)
}

// ConfirmAuthenticator forwards the call.
func (f *Forwarder) ConfirmAuthenticator(ctx context.Context, req *authv1alpha1.ConfirmAuthenticatorRequest) (*authv1alpha1.ConfirmAuthenticatorResponse, error) {
	return forward(ctx, f.trusted, f.issuer.ConfirmAuthenticator, req)
}

// GetSession forwards the call.
func (f *Forwarder) GetSession(ctx context.Context, req *authv1alpha1.GetSessionRequest) (*authv1alpha1.GetSessionResponse, error) {
	return forward(ctx, f.trusted, f.issuer.GetSession, req)
}

// Logout forwards the call.
func (f *Forwarder) Logout(ctx context.Context, req *authv1alpha1.LogoutRequest) (*authv1alpha1.LogoutResponse, error) {
	return forward(ctx, f.trusted, f.issuer.Logout, req)
}

// BeginSudo forwards the call.
func (f *Forwarder) BeginSudo(ctx context.Context, req *authv1alpha1.BeginSudoRequest) (*authv1alpha1.BeginSudoResponse, error) {
	return forward(ctx, f.trusted, f.issuer.BeginSudo, req)
}

// FinishSudo forwards the call.
func (f *Forwarder) FinishSudo(ctx context.Context, req *authv1alpha1.FinishSudoRequest) (*authv1alpha1.FinishSudoResponse, error) {
	return forward(ctx, f.trusted, f.issuer.FinishSudo, req)
}

// EndSudo forwards the call.
func (f *Forwarder) EndSudo(ctx context.Context, req *authv1alpha1.EndSudoRequest) (*authv1alpha1.EndSudoResponse, error) {
	return forward(ctx, f.trusted, f.issuer.EndSudo, req)
}
