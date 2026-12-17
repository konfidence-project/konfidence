// Package setup implements the capability that lets the first superadmin
// create an account and a passkey from a setup link. The rules are in SPEC.md.
package setup

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"time"

	connect "connectrpc.com/connect/v2"

	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	setupv1alpha1 "konfidence.cloud/api/konfidence/setup/v1alpha1"
	"konfidence.cloud/api/konfidence/setup/v1alpha1/setupv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
)

// issuerDeadline is the limit of every call to the issuer (internal API §8).
const issuerDeadline = 5 * time.Second

// superadminSuffix tells a person the passkeys of two accounts apart (D-607).
const superadminSuffix = " (superadmin)"

// Service implements SetupService.
type Service struct {
	pool      *db.Pool
	passkeys  issuerv1connect.PasskeyServiceClient
	publicURL *url.URL
}

var _ setupv1alpha1connect.SetupServiceHandler = (*Service)(nil)

// New returns the setup service.
func New(pool *db.Pool, passkeys issuerv1connect.PasskeyServiceClient, publicURL *url.URL) *Service {
	return &Service{pool: pool, passkeys: passkeys, publicURL: publicURL}
}

func errClosed() error {
	return apierror.New(connect.CodeNotFound, setupv1alpha1.SetupErrorReason_SETUP_CLOSED, "setup is closed")
}

func errLinkInvalid() error {
	return apierror.New(connect.CodeFailedPrecondition, setupv1alpha1.SetupErrorReason_SETUP_LINK_INVALID, "setup link is invalid or expired")
}

func errPasskeyInvalid() error {
	return apierror.New(connect.CodeFailedPrecondition, setupv1alpha1.SetupErrorReason_SETUP_PASSKEY_INVALID, "passkey registration failed, register again")
}

// errIssuer reports a failed call of the issuer. It formats err instead of
// wrapping it, or the chain would pass the code of the issuer on to the client.
// The chain logs the text and answers internal (public API spec §10).
func errIssuer(call string, err error) error {
	return fmt.Errorf("setup: call %s of the issuer: %s", call, err.Error())
}

// checkOpen answers SETUP_CLOSED while a superadmin exists (setup §7).
func checkOpen(ctx context.Context, r db.Reader) error {
	exists, err := account.SuperadminExists(ctx, r)
	if err != nil {
		return err
	}
	if exists {
		return errClosed()
	}
	return nil
}

// GetSetupState answers SETUP_PHASE_REQUIRED while no superadmin exists.
func (s *Service) GetSetupState(ctx context.Context, _ *setupv1alpha1.GetSetupStateRequest) (*setupv1alpha1.GetSetupStateResponse, error) {
	if err := checkOpen(ctx, s.pool); err != nil {
		return nil, err
	}
	return &setupv1alpha1.GetSetupStateResponse{
		SetupState: &setupv1alpha1.SetupState{Phase: setupv1alpha1.SetupPhase_SETUP_PHASE_REQUIRED},
	}, nil
}

// findLink maps the account error to the reason of setup §6.
func findLink(ctx context.Context, r db.Reader, token string) (account.Link, error) {
	link, err := account.FindLink(ctx, r, account.LinkSetup, account.Token(token))
	if errors.Is(err, account.ErrLinkInvalid) {
		return account.Link{}, errLinkInvalid()
	}
	return link, err
}

func findChallenge(ctx context.Context, r db.Reader, link account.Link) (account.Challenge, error) {
	c, err := account.FindChallenge(ctx, r, link.ID)
	if errors.Is(err, account.ErrChallengeInvalid) {
		return account.Challenge{}, errPasskeyInvalid()
	}
	return c, err
}

// BeginSetup runs the steps of setup §5.
func (s *Service) BeginSetup(ctx context.Context, req *setupv1alpha1.BeginSetupRequest) (*setupv1alpha1.BeginSetupResponse, error) {
	if err := checkOpen(ctx, s.pool); err != nil {
		return nil, err
	}
	link, err := findLink(ctx, s.pool, req.GetToken())
	if err != nil {
		return nil, err
	}
	handle, err := account.NewUserHandle()
	if err != nil {
		return nil, err
	}

	callCtx, cancel := context.WithTimeout(ctx, issuerDeadline)
	defer cancel()
	res, err := s.passkeys.BeginRegistration(callCtx, &issuerv1.BeginRegistrationRequest{
		UserHandle:      handle,
		UserName:        req.GetEmail() + superadminSuffix,
		UserDisplayName: req.GetName() + superadminSuffix,
	})
	if err != nil {
		return nil, errIssuer("BeginRegistration", err)
	}

	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		_, err := account.CreateChallenge(ctx, tx, account.Challenge{
			LinkID:     link.ID,
			UserHandle: handle,
			Ceremony:   res.GetCeremony(),
			Name:       req.GetName(),
			Email:      req.GetEmail(),
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &setupv1alpha1.BeginSetupResponse{CreationOptionsJson: res.GetCreationOptionsJson()}, nil
}

// FinishSetup runs the steps of setup §5.
func (s *Service) FinishSetup(ctx context.Context, req *setupv1alpha1.FinishSetupRequest) (*setupv1alpha1.FinishSetupResponse, error) {
	if err := checkOpen(ctx, s.pool); err != nil {
		return nil, err
	}
	link, err := findLink(ctx, s.pool, req.GetToken())
	if err != nil {
		return nil, err
	}
	challenge, err := findChallenge(ctx, s.pool, link)
	if err != nil {
		return nil, err
	}

	callCtx, cancel := context.WithTimeout(ctx, issuerDeadline)
	defer cancel()
	passkey, err := s.passkeys.FinishRegistration(callCtx, &issuerv1.FinishRegistrationRequest{
		Ceremony:     challenge.Ceremony,
		UserHandle:   challenge.UserHandle,
		ResponseJson: req.GetResponseJson(),
	})
	if err != nil {
		if connect.CodeOf(err) == connect.CodeInvalidArgument {
			return nil, errPasskeyInvalid()
		}
		return nil, errIssuer("FinishRegistration", err)
	}

	// The transaction may run again after a serialization failure, so it
	// checks everything again (setup §8).
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.Serializable}, func(ctx context.Context, tx db.Tx) error {
		if err := account.LockSetup(ctx, tx); err != nil {
			return err
		}
		if err := checkOpen(ctx, tx); err != nil {
			return err
		}
		link, err := findLink(ctx, tx, req.GetToken())
		if err != nil {
			return err
		}
		current, err := findChallenge(ctx, tx, link)
		if err != nil {
			return err
		}
		if current.ID != challenge.ID {
			return errPasskeyInvalid()
		}
		if _, err := account.CreateSuperadmin(ctx, tx, account.NewSuperadmin{
			Name:       challenge.Name,
			Email:      challenge.Email,
			UserHandle: challenge.UserHandle,
			Passkey: account.Passkey{
				CredentialID:   passkey.GetCredentialId(),
				PublicKey:      passkey.GetPublicKey(),
				SignCount:      passkey.GetSignCount(),
				AAGUID:         passkey.GetAaguid(),
				Transports:     passkey.GetTransports(),
				BackupEligible: passkey.GetBackupEligible(),
				BackupState:    passkey.GetBackupState(),
			},
		}); err != nil {
			return err
		}
		if err := account.DeleteChallenges(ctx, tx, account.LinkSetup); err != nil {
			return err
		}
		return account.EndLinks(ctx, tx, account.LinkSetup, link.ID)
	})
	if err != nil {
		return nil, err
	}
	return &setupv1alpha1.FinishSetupResponse{}, nil
}

// Methods returns the methods of SetupService with their handlers unwrapped,
// so the core wraps them with its own chain. The core passes an unimplemented
// handler to check the access rules before it opens the pool (D-580).
func Methods(h setupv1alpha1connect.SetupServiceHandler) []connect.Method {
	// The generated code only registers on a *connect.Server, so an
	// interceptor captures each handler as Register passes it in, before any
	// chain wraps it. Specs yields the methods in registration order.
	var handlers []connect.ServerFunc
	server := connect.NewServer(func(next connect.ServerFunc) connect.ServerFunc {
		handlers = append(handlers, next)
		return next
	})
	setupv1alpha1connect.RegisterSetupServiceHandler(server, h)

	var methods []connect.Method
	for spec := range server.Specs() {
		methods = append(methods, connect.Method{Spec: spec, Handler: handlers[len(methods)]})
	}
	return methods
}
