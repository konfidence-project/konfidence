// Package setup implements the capability that lets the first superadmin
// create an account and a passkey from a setup link. The rules are in SPEC.md.
package setup

import (
	"context"
	"errors"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"

	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	setupv1alpha1 "konfidence.cloud/api/konfidence/setup/v1alpha1"
	"konfidence.cloud/api/konfidence/setup/v1alpha1/setupv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/login"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// Service implements SetupService.
type Service struct {
	pool      *db.Pool
	passkeys  issuerv1connect.PasskeyServiceClient
	publicURL *url.URL
	sudo      time.Duration
	trusted   []netip.Prefix
	log       *slog.Logger
}

var _ setupv1alpha1connect.SetupServiceHandler = (*Service)(nil)

// New returns the setup service.
func New(pool *db.Pool, passkeys issuerv1connect.PasskeyServiceClient, publicURL *url.URL, sudoLength time.Duration, trusted []netip.Prefix, log *slog.Logger) *Service {
	return &Service{pool: pool, passkeys: passkeys, publicURL: publicURL, sudo: sudoLength, trusted: trusted, log: log}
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

	optionsJSON, ceremony, err := login.BeginRegistration(ctx, s.passkeys, account.KindSuperadmin, handle, req.GetName(), req.GetEmail())
	if err != nil {
		return nil, err
	}

	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		_, err := account.CreateChallenge(ctx, tx, account.Challenge{
			LinkID:     link.ID,
			UserHandle: handle,
			Ceremony:   ceremony,
			Name:       req.GetName(),
			Email:      req.GetEmail(),
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &setupv1alpha1.BeginSetupResponse{CreationOptionsJson: optionsJSON}, nil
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

	passkey, err := login.FinishRegistration(ctx, s.passkeys, challenge, req.GetResponseJson())
	if errors.Is(err, login.ErrRegistrationRefused) {
		return nil, errPasskeyInvalid()
	}
	if err != nil {
		return nil, err
	}

	client := s.clientOf(ctx)
	// The transaction may run again after a serialization failure, so it
	// checks everything again (setup §8).
	var (
		id      uuid.UUID
		value   account.SessionValue
		session account.Session
	)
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
		id, err = account.CreateSuperadmin(ctx, tx, account.NewSuperadmin{
			Name:       challenge.Name,
			Email:      challenge.Email,
			UserHandle: challenge.UserHandle,
			Passkey:    passkey,
		})
		if err != nil {
			return err
		}
		if err := account.DeleteChallenges(ctx, tx, account.LinkSetup); err != nil {
			return err
		}
		if err := account.EndLinks(ctx, tx, account.LinkSetup, link.ID); err != nil {
			return err
		}
		// The session replaces the one of the caller (account spec §8b).
		value, session, err = account.CreateSession(ctx, tx, account.NewSession{
			AccountID:  id,
			Replaced:   access.CallerFrom(ctx).SessionID,
			UserAgent:  client.UserAgent,
			IPAddress:  client.Address,
			SudoLength: s.sudo,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "superadmin created", "account_id", publicid.Format(publicid.Account, id))
	// Only a committed setup sets the cookie, so a loser logs nobody in.
	if server, ok := connect.CallInfoForServerContext(ctx); ok {
		server.ResponseHeader().Add("Set-Cookie", login.SessionCookie(s.publicURL, value, session.ExpiresAt))
	}
	return &setupv1alpha1.FinishSetupResponse{}, nil
}

// clientOf reads the client data of the request (login spec §5.2).
func (s *Service) clientOf(ctx context.Context) login.Client {
	server, ok := connect.CallInfoForServerContext(ctx)
	if !ok {
		return login.Client{}
	}
	header := make(http.Header)
	maps.Insert(header, server.RequestHeader().All())
	return login.ClientOf(header, server.PeerAddr, s.trusted)
}
