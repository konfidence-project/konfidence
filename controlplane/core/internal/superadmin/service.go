// Package superadmin implements the capability that lets a superadmin invite
// another one and replace a lost passkey. The rules are in SPEC.md.
package superadmin

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	superadminv1alpha1 "konfidence.cloud/api/konfidence/superadmin/v1alpha1"
	"konfidence.cloud/api/konfidence/superadmin/v1alpha1/superadminv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/login"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

const (
	defaultPageSize = 50
	maxPageSize     = 1000
)

var tokenEnc = base64.RawURLEncoding.Strict()

// Service implements SuperadminService.
type Service struct {
	pool      *db.Pool
	passkeys  issuerv1connect.PasskeyServiceClient
	publicURL *url.URL
	sudo      time.Duration
	trusted   []netip.Prefix
	log       *slog.Logger
}

var _ superadminv1alpha1connect.SuperadminServiceHandler = (*Service)(nil)

// New returns the superadmin service.
func New(pool *db.Pool, passkeys issuerv1connect.PasskeyServiceClient, publicURL *url.URL, sudoLength time.Duration, trusted []netip.Prefix, log *slog.Logger) *Service {
	return &Service{pool: pool, passkeys: passkeys, publicURL: publicURL, sudo: sudoLength, trusted: trusted, log: log}
}

func errLinkInvalid() error {
	return apierror.New(connect.CodeFailedPrecondition, superadminv1alpha1.SuperadminErrorReason_SUPERADMIN_LINK_INVALID, "link is invalid or expired")
}

func errPasskeyInvalid() error {
	return apierror.New(connect.CodeFailedPrecondition, superadminv1alpha1.SuperadminErrorReason_SUPERADMIN_PASSKEY_INVALID, "passkey registration failed, register again")
}

func errEmailTaken() error {
	return apierror.New(connect.CodeAlreadyExists, superadminv1alpha1.SuperadminErrorReason_EMAIL_TAKEN, "another superadmin holds this address")
}

func errNotFound() error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "superadmin not found")
}

func errInvalid(message string) error {
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, message)
}

// findLink maps the account error to the reason of superadmin §5.
func findLink(ctx context.Context, r db.Reader, kind account.LinkKind, token string) (account.Link, error) {
	link, err := account.FindLink(ctx, r, kind, account.Token(token))
	if errors.Is(err, account.ErrLinkInvalid) {
		return account.Link{}, errLinkInvalid()
	}
	return link, err
}

// findLiveChallenge finds the challenge of the link. Without one it looks at
// the link again: a link that another call used answers SUPERADMIN_LINK_INVALID,
// and only a live link answers SUPERADMIN_PASSKEY_INVALID (superadmin §5).
func findLiveChallenge(ctx context.Context, r db.Reader, kind account.LinkKind, token string, link account.Link) (account.Challenge, error) {
	c, err := account.FindChallenge(ctx, r, link.ID)
	if errors.Is(err, account.ErrChallengeInvalid) {
		if _, err := findLink(ctx, r, kind, token); err != nil {
			return account.Challenge{}, err
		}
		return account.Challenge{}, errPasskeyInvalid()
	}
	return c, err
}

func toSuperadmin(a account.Account) *superadminv1alpha1.Superadmin {
	return &superadminv1alpha1.Superadmin{
		Id:    publicid.Format(publicid.Account, a.ID),
		Name:  a.Name,
		Email: a.Email,
	}
}

func (s *Service) toLink(page string, token account.Token, l account.Link) *superadminv1alpha1.SuperadminLink {
	return &superadminv1alpha1.SuperadminLink{
		Url:        linkURL(s.publicURL, page, token),
		ExpireTime: timestamppb.New(l.ExpiresAt),
	}
}

// ListSuperadmins pages by ID (public API spec §7).
func (s *Service) ListSuperadmins(ctx context.Context, req *superadminv1alpha1.ListSuperadminsRequest) (*superadminv1alpha1.ListSuperadminsResponse, error) {
	size := int(req.GetPageSize())
	if size == 0 {
		size = defaultPageSize
	}
	size = min(size, maxPageSize)

	var after uuid.UUID
	if tok := req.GetPageToken(); tok != "" {
		raw, err := tokenEnc.DecodeString(tok)
		if err != nil || len(raw) != len(after) {
			return nil, errInvalid("page token is invalid")
		}
		copy(after[:], raw)
	}

	resp := &superadminv1alpha1.ListSuperadminsResponse{}
	err := s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		// One row more than the page tells whether another page follows.
		rows, total, err := account.ListSuperadmins(ctx, r, after, size+1)
		if err != nil {
			return err
		}
		resp.TotalSize = int32(total) //nolint:gosec // an installation holds far fewer than 2^31 superadmins
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1].ID
			resp.NextPageToken = tokenEnc.EncodeToString(last[:])
		}
		for _, row := range rows {
			resp.Superadmins = append(resp.Superadmins, toSuperadmin(row))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// CreateSuperadminLink creates a link that lets one more superadmin join.
func (s *Service) CreateSuperadminLink(ctx context.Context, _ *superadminv1alpha1.CreateSuperadminLinkRequest) (*superadminv1alpha1.CreateSuperadminLinkResponse, error) {
	var resp *superadminv1alpha1.CreateSuperadminLinkResponse
	err := s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		token, l, err := account.CreateLink(ctx, tx, account.LinkSuperadmin)
		if err != nil {
			return err
		}
		resp = &superadminv1alpha1.CreateSuperadminLinkResponse{Link: s.toLink("setup", token, l)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "superadmin link created",
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return resp, nil
}

// CreateResetLink ends the earlier reset links of the account and creates a new one.
func (s *Service) CreateResetLink(ctx context.Context, req *superadminv1alpha1.CreateResetLinkRequest) (*superadminv1alpha1.CreateResetLinkResponse, error) {
	id, err := publicid.Parse(publicid.Account, req.GetSuperadminId())
	if err != nil {
		return nil, errInvalid("superadmin_id is invalid")
	}
	var resp *superadminv1alpha1.CreateResetLinkResponse
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		token, l, err := account.CreateResetLink(ctx, tx, id)
		if errors.Is(err, account.ErrAccountNotFound) {
			return errNotFound()
		}
		if err != nil {
			return err
		}
		resp = &superadminv1alpha1.CreateResetLinkResponse{Link: s.toLink("reset", token, l)}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "reset link created",
		"account_id", req.GetSuperadminId(),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return resp, nil
}

// CheckLink tells the kind of a link. A setup link answers also when used, so
// the UI can say that the installation is set up (D-632).
func (s *Service) CheckLink(ctx context.Context, req *superadminv1alpha1.CheckLinkRequest) (*superadminv1alpha1.CheckLinkResponse, error) {
	token := account.Token(req.GetToken())
	kind, err := account.FindLinkKind(ctx, s.pool, token)
	if errors.Is(err, account.ErrLinkInvalid) {
		return nil, errLinkInvalid()
	}
	if err != nil {
		return nil, err
	}
	switch kind {
	case account.LinkSetup:
		return &superadminv1alpha1.CheckLinkResponse{Kind: superadminv1alpha1.LinkKind_LINK_KIND_SETUP}, nil
	case account.LinkSuperadmin:
		if _, err := findLink(ctx, s.pool, account.LinkSuperadmin, req.GetToken()); err != nil {
			return nil, err
		}
		return &superadminv1alpha1.CheckLinkResponse{Kind: superadminv1alpha1.LinkKind_LINK_KIND_SUPERADMIN}, nil
	case account.LinkReset:
		link, err := findLink(ctx, s.pool, account.LinkReset, req.GetToken())
		if err != nil {
			return nil, err
		}
		acc, err := account.FindSuperadmin(ctx, s.pool, link.AccountID)
		if err != nil {
			return nil, fmt.Errorf("superadmin: find account of reset link: %w", err)
		}
		return &superadminv1alpha1.CheckLinkResponse{Kind: superadminv1alpha1.LinkKind_LINK_KIND_RESET, Email: acc.Email}, nil
	case account.LinkMemberReset:
		// The member service goes on from here, so the answer holds no address.
		if _, err := findLink(ctx, s.pool, account.LinkMemberReset, req.GetToken()); err != nil {
			return nil, err
		}
		return &superadminv1alpha1.CheckLinkResponse{Kind: superadminv1alpha1.LinkKind_LINK_KIND_MEMBER_RESET}, nil
	default:
		// An invite belongs to another service.
		return nil, errLinkInvalid()
	}
}

// storeChallenge replaces the challenge of the link (superadmin §5, step 4).
func (s *Service) storeChallenge(ctx context.Context, c account.Challenge) error {
	return s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		_, err := account.CreateChallenge(ctx, tx, c)
		return err
	})
}

// BeginSuperadmin runs the steps of superadmin §5.
func (s *Service) BeginSuperadmin(ctx context.Context, req *superadminv1alpha1.BeginSuperadminRequest) (*superadminv1alpha1.BeginSuperadminResponse, error) {
	link, err := findLink(ctx, s.pool, account.LinkSuperadmin, req.GetToken())
	if err != nil {
		return nil, err
	}
	taken, err := account.EmailTaken(ctx, s.pool, req.GetEmail())
	if err != nil {
		return nil, err
	}
	if taken {
		return nil, errEmailTaken()
	}
	handle, err := account.NewUserHandle()
	if err != nil {
		return nil, err
	}
	options, ceremony, err := login.BeginRegistration(ctx, s.passkeys, account.KindSuperadmin, handle, req.GetName(), req.GetEmail())
	if err != nil {
		return nil, err
	}
	err = s.storeChallenge(ctx, account.Challenge{
		LinkID:     link.ID,
		UserHandle: handle,
		Ceremony:   ceremony,
		Name:       req.GetName(),
		Email:      req.GetEmail(),
	})
	if err != nil {
		return nil, err
	}
	return &superadminv1alpha1.BeginSuperadminResponse{CreationOptionsJson: options}, nil
}

// BeginReset runs the steps of superadmin §5. It registers the passkey for the
// user handle, the name, and the address of the account.
func (s *Service) BeginReset(ctx context.Context, req *superadminv1alpha1.BeginResetRequest) (*superadminv1alpha1.BeginResetResponse, error) {
	link, err := findLink(ctx, s.pool, account.LinkReset, req.GetToken())
	if err != nil {
		return nil, err
	}
	acc, err := account.FindSuperadmin(ctx, s.pool, link.AccountID)
	if err != nil {
		return nil, fmt.Errorf("superadmin: find account of reset link: %w", err)
	}
	options, ceremony, err := login.BeginRegistration(ctx, s.passkeys, account.KindSuperadmin, acc.UserHandle, acc.Name, acc.Email)
	if err != nil {
		return nil, err
	}
	err = s.storeChallenge(ctx, account.Challenge{
		LinkID:     link.ID,
		UserHandle: acc.UserHandle,
		Ceremony:   ceremony,
		Name:       acc.Name,
		Email:      acc.Email,
	})
	if err != nil {
		return nil, err
	}
	return &superadminv1alpha1.BeginResetResponse{CreationOptionsJson: options}, nil
}

// finish runs the steps of superadmin §5 for both finish calls. add runs in
// the transaction after the link is used and the challenge is gone. It returns
// the account of the new session.
func (s *Service) finish(
	ctx context.Context,
	kind account.LinkKind,
	token, responseJSON string,
	add func(ctx context.Context, tx db.Tx, link account.Link, c account.Challenge, p account.Passkey) (uuid.UUID, error),
) (uuid.UUID, error) {
	client := s.clientOf(ctx)
	link, err := findLink(ctx, s.pool, kind, token)
	if err != nil {
		return uuid.Nil, err
	}
	challenge, err := findLiveChallenge(ctx, s.pool, kind, token, link)
	if err != nil {
		return uuid.Nil, err
	}
	passkey, err := login.FinishRegistration(ctx, s.passkeys, challenge, responseJSON)
	if errors.Is(err, login.ErrRegistrationRefused) {
		return uuid.Nil, errPasskeyInvalid()
	}
	if err != nil {
		return uuid.Nil, err
	}

	var (
		accountID uuid.UUID
		value     account.SessionValue
		session   account.Session
	)
	// The transaction may run again, so every step reads again.
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		// UseLink first: of two finishes at once, exactly one succeeds.
		if err := account.UseLink(ctx, tx, link.ID); errors.Is(err, account.ErrLinkInvalid) {
			return errLinkInvalid()
		} else if err != nil {
			return err
		}
		// This transaction holds the live link, so a missing or another
		// challenge means the person has to register again.
		current, err := account.FindChallenge(ctx, tx, link.ID)
		if errors.Is(err, account.ErrChallengeInvalid) {
			return errPasskeyInvalid()
		}
		if err != nil {
			return err
		}
		if current.ID != challenge.ID {
			return errPasskeyInvalid()
		}
		if err := account.DeleteChallenge(ctx, tx, link.ID); err != nil {
			return err
		}
		accountID, err = add(ctx, tx, link, current, passkey)
		if err != nil {
			return err
		}
		// The session replaces the one of the caller (account spec §8b).
		value, session, err = account.CreateSession(ctx, tx, account.NewSession{
			AccountID:  accountID,
			Replaced:   access.CallerFrom(ctx).SessionID,
			UserAgent:  client.UserAgent,
			IPAddress:  client.Address,
			SudoLength: s.sudo,
		})
		return err
	})
	if err != nil {
		return uuid.Nil, err
	}
	// Only a committed finish sets the cookie, so a loser logs nobody in.
	if server, ok := connect.CallInfoForServerContext(ctx); ok {
		server.ResponseHeader().Add("Set-Cookie", login.SessionCookie(s.publicURL, value, session.ExpiresAt))
	}
	return accountID, nil
}

// FinishSuperadmin creates the superadmin with its passkey and a session.
func (s *Service) FinishSuperadmin(ctx context.Context, req *superadminv1alpha1.FinishSuperadminRequest) (*superadminv1alpha1.FinishSuperadminResponse, error) {
	id, err := s.finish(ctx, account.LinkSuperadmin, req.GetToken(), req.GetResponseJson(),
		func(ctx context.Context, tx db.Tx, _ account.Link, c account.Challenge, p account.Passkey) (uuid.UUID, error) {
			id, err := account.CreateSuperadmin(ctx, tx, account.NewSuperadmin{
				Name:       c.Name,
				Email:      c.Email,
				UserHandle: c.UserHandle,
				Passkey:    p,
			})
			if errors.Is(err, account.ErrEmailTaken) {
				return uuid.Nil, errEmailTaken()
			}
			return id, err
		})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "superadmin created", "account_id", publicid.Format(publicid.Account, id))
	return &superadminv1alpha1.FinishSuperadminResponse{}, nil
}

// FinishReset adds the passkey to the account of the link. It keeps the
// earlier passkeys and sessions (D-646) and the setup closed (D-605).
func (s *Service) FinishReset(ctx context.Context, req *superadminv1alpha1.FinishResetRequest) (*superadminv1alpha1.FinishResetResponse, error) {
	id, err := s.finish(ctx, account.LinkReset, req.GetToken(), req.GetResponseJson(),
		func(ctx context.Context, tx db.Tx, l account.Link, _ account.Challenge, p account.Passkey) (uuid.UUID, error) {
			return l.AccountID, account.AddPasskey(ctx, tx, l.AccountID, p)
		})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "superadmin reset finished", "account_id", publicid.Format(publicid.Account, id))
	return &superadminv1alpha1.FinishResetResponse{}, nil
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
