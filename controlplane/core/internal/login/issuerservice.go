package login

import (
	"context"
	"errors"
	"log/slog"
	"net/netip"
	"net/url"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/keyring"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// IssuerService keeps the logins of the issuer (internal API spec §7b). The
// caller registers it behind HideCauses and access.Internal.
type IssuerService struct {
	pool       *db.Pool
	keyring    *keyring.Client
	publicURL  *url.URL
	sudoLength time.Duration
	log        *slog.Logger
	now        func() time.Time // nil in production: the attempt queries use the database clock
}

var _ issuerv1connect.IssuerServiceHandler = (*IssuerService)(nil)

// NewIssuerService returns the service.
func NewIssuerService(pool *db.Pool, keyring *keyring.Client, publicURL *url.URL, sudoLength time.Duration, log *slog.Logger, now func() time.Time) *IssuerService {
	return &IssuerService{pool: pool, keyring: keyring, publicURL: publicURL, sudoLength: sudoLength, log: log, now: now}
}

func errInvalid(message string) error {
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, message)
}

func errNotFound(message string) error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, message)
}

// newSession builds the input of account.CreateSession from the client data
// of a request. An address that does not parse is stored as unknown.
func (s *IssuerService) newSession(accountID, replaced uuid.UUID, c *issuerv1.Client) account.NewSession {
	n := account.NewSession{AccountID: accountID, Replaced: replaced, UserAgent: c.GetUserAgent(), SudoLength: s.sudoLength}
	if addr, err := netip.ParseAddr(c.GetIpAddress()); err == nil {
		n.IPAddress = addr.WithZone("").Unmap()
	}
	return n
}

func errMismatch() error {
	return apierror.New(connect.CodeFailedPrecondition, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "passkey does not belong to the account")
}

// CreateLoginChallenge stores the ceremony of a login.
func (s *IssuerService) CreateLoginChallenge(ctx context.Context, req *issuerv1.CreateLoginChallengeRequest) (*issuerv1.CreateLoginChallengeResponse, error) {
	if len(req.GetCeremony()) == 0 {
		return nil, errInvalid("ceremony is empty")
	}
	var id uuid.UUID
	err := s.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) (err error) {
		id, err = account.CreateLoginChallenge(ctx, tx, req.GetCeremony())
		return err
	})
	if err != nil {
		return nil, err
	}
	return &issuerv1.CreateLoginChallengeResponse{ChallengeId: id.String()}, nil
}

// TakeLoginChallenge returns the ceremony and deletes it.
func (s *IssuerService) TakeLoginChallenge(ctx context.Context, req *issuerv1.TakeLoginChallengeRequest) (*issuerv1.TakeLoginChallengeResponse, error) {
	id, err := uuid.Parse(req.GetChallengeId())
	if err != nil {
		return nil, errNotFound("challenge not found")
	}
	var ceremony []byte
	err = s.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) (err error) {
		ceremony, err = account.TakeLoginChallenge(ctx, tx, id)
		return err
	})
	if errors.Is(err, account.ErrChallengeInvalid) {
		return nil, errNotFound("challenge not found")
	}
	if err != nil {
		return nil, err
	}
	return &issuerv1.TakeLoginChallengeResponse{Ceremony: ceremony}, nil
}

// FindPasskey returns the passkey of a credential ID.
func (s *IssuerService) FindPasskey(ctx context.Context, req *issuerv1.FindPasskeyRequest) (*issuerv1.FindPasskeyResponse, error) {
	passkey, owner, err := account.FindPasskey(ctx, s.pool, req.GetCredentialId())
	if errors.Is(err, account.ErrPasskeyNotFound) {
		return nil, errNotFound("passkey not found")
	}
	if err != nil {
		return nil, err
	}
	return &issuerv1.FindPasskeyResponse{
		AccountId:      publicid.Format(publicid.Account, owner.ID),
		UserHandle:     owner.UserHandle,
		PublicKey:      passkey.PublicKey,
		SignCount:      passkey.SignCount,
		BackupEligible: passkey.BackupEligible,
		BackupState:    passkey.BackupState,
	}, nil
}

// CreateSession updates the passkey, ends the replaced session, and creates a
// session, in one transaction. The cookie leaves only after the commit.
func (s *IssuerService) CreateSession(ctx context.Context, req *issuerv1.CreateSessionRequest) (*issuerv1.CreateSessionResponse, error) {
	accountID, err := publicid.Parse(publicid.Account, req.GetAccountId())
	if err != nil {
		return nil, errInvalid("account_id is invalid")
	}
	replaced := uuid.Nil
	if req.GetReplacedSessionId() != "" {
		if replaced, err = uuid.Parse(req.GetReplacedSessionId()); err != nil {
			return nil, errInvalid("replaced_session_id is invalid")
		}
	}

	var (
		value   account.SessionValue
		session account.Session
	)
	err = s.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		_, owner, err := account.FindPasskey(ctx, tx, req.GetCredentialId())
		if errors.Is(err, account.ErrPasskeyNotFound) || (err == nil && owner.ID != accountID) {
			return errMismatch()
		}
		if err != nil {
			return err
		}
		if err := account.UsePasskey(ctx, tx, req.GetCredentialId(), req.GetSignCount(), req.GetBackupState()); err != nil {
			return err
		}
		value, session, err = account.CreateSession(ctx, tx, s.newSession(accountID, replaced, req.GetClient()))
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "login", "account_id", req.GetAccountId())
	return &issuerv1.CreateSessionResponse{SetCookie: SessionCookie(s.publicURL, value, session.ExpiresAt)}, nil
}

// GetSession returns the account behind a live session.
func (s *IssuerService) GetSession(ctx context.Context, req *issuerv1.GetSessionRequest) (*issuerv1.GetSessionResponse, error) {
	id, err := uuid.Parse(req.GetSessionId())
	if err != nil {
		return nil, errNotFound("session not found")
	}
	session, err := account.FindSessionByID(ctx, s.pool, id)
	if errors.Is(err, account.ErrSessionInvalid) {
		return nil, errNotFound("session not found")
	}
	if err != nil {
		return nil, err
	}
	res := &issuerv1.GetSessionResponse{
		AccountId:   publicid.Format(publicid.Account, session.Account.ID),
		Name:        session.Account.Name,
		Email:       session.Account.Email,
		ExpiresAt:   timestamppb.New(session.ExpiresAt),
		AccountKind: accountKind(session.Account.Kind),
	}
	if session.SudoUntil != nil {
		res.SudoUntil = timestamppb.New(*session.SudoUntil)
	}
	return res, nil
}

// EndSession ends the session. It succeeds for a session that has ended.
func (s *IssuerService) EndSession(ctx context.Context, req *issuerv1.EndSessionRequest) (*issuerv1.EndSessionResponse, error) {
	id, err := uuid.Parse(req.GetSessionId())
	if err != nil {
		return nil, errInvalid("session_id is invalid")
	}
	var ended *account.Session
	err = s.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		found, err := account.FindSessionByID(ctx, tx, id)
		if err == nil {
			ended = &found
		} else if !errors.Is(err, account.ErrSessionInvalid) {
			return err
		}
		return account.EndSession(ctx, tx, id)
	})
	if err != nil {
		return nil, err
	}
	if ended != nil {
		s.log.InfoContext(ctx, "logout", "account_id", publicid.Format(publicid.Account, ended.Account.ID))
	}
	return &issuerv1.EndSessionResponse{SetCookie: EndedCookie(s.publicURL)}, nil
}

func accountKind(k account.Kind) issuerv1.AccountKind {
	switch k {
	case account.KindSuperadmin:
		return issuerv1.AccountKind_ACCOUNT_KIND_SUPERADMIN
	case account.KindMember:
		return issuerv1.AccountKind_ACCOUNT_KIND_MEMBER
	}
	return issuerv1.AccountKind_ACCOUNT_KIND_UNSPECIFIED
}
