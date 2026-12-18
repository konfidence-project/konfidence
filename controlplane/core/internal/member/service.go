// Package member implements the capability that lets a person accept the
// invite of an organisation and replace a lost login. The rules are in
// SPEC.md.
package member

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"net/http"
	"net/netip"
	"net/url"
	"strings"
	"time"

	connect "connectrpc.com/connect/v2"
	"connectrpc.com/connect/v2/connectproto"
	"github.com/google/uuid"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/api/konfidence/member/v1alpha1/memberv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/login"
	"konfidence.cloud/controlplane/core/internal/organisation"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// issuerDeadline is the limit of every call to the issuer (member spec §6).
const issuerDeadline = 5 * time.Second

// Service implements MemberService.
type Service struct {
	pool        *db.Pool
	passkeys    issuerv1connect.PasskeyServiceClient
	credentials issuerv1connect.CredentialServiceClient
	publicURL   *url.URL
	sudoLength  time.Duration
	trusted     []netip.Prefix
	log         *slog.Logger
}

var _ memberv1alpha1connect.MemberServiceHandler = (*Service)(nil)

// New returns the member service. sudoLength is core.sudo.length, and trusted
// are the proxies whose X-Forwarded-For the core believes (login spec §5.2).
func New(pool *db.Pool, passkeys issuerv1connect.PasskeyServiceClient, credentials issuerv1connect.CredentialServiceClient, publicURL *url.URL, sudoLength time.Duration, trusted []netip.Prefix, log *slog.Logger) *Service {
	return &Service{pool: pool, passkeys: passkeys, credentials: credentials, publicURL: publicURL, sudoLength: sudoLength, trusted: trusted, log: log}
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

func errLinkInvalid() error {
	return apierror.New(connect.CodeFailedPrecondition, memberv1alpha1.MemberErrorReason_MEMBER_LINK_INVALID, "link is invalid or expired")
}

func errPasskeyInvalid() error {
	return apierror.New(connect.CodeFailedPrecondition, memberv1alpha1.MemberErrorReason_MEMBER_PASSKEY_INVALID, "passkey registration failed, register again")
}

func errSetupExpired() error {
	return apierror.New(connect.CodeFailedPrecondition, memberv1alpha1.MemberErrorReason_MEMBER_SETUP_EXPIRED, "password setup expired, begin again")
}

func errCodeInvalid() error {
	return apierror.New(connect.CodeFailedPrecondition, memberv1alpha1.MemberErrorReason_AUTHENTICATOR_CODE_INVALID, "the code is wrong")
}

func errAccountExists() error {
	return apierror.New(connect.CodeFailedPrecondition, memberv1alpha1.MemberErrorReason_MEMBER_ACCOUNT_EXISTS, "an account holds this address")
}

func errAccountMismatch() error {
	return apierror.New(connect.CodeFailedPrecondition, memberv1alpha1.MemberErrorReason_MEMBER_ACCOUNT_MISMATCH, "the invite names another account")
}

func errSelf() error {
	return apierror.New(connect.CodeFailedPrecondition, memberv1alpha1.MemberErrorReason_MEMBER_SELF, "you cannot do this to your own account")
}

func errSeveralOrganisations() error {
	return apierror.New(connect.CodeFailedPrecondition, memberv1alpha1.MemberErrorReason_MEMBER_SEVERAL_ORGANISATIONS, "the member belongs to several organisations")
}

func errAlreadyMember() error {
	return apierror.New(connect.CodeAlreadyExists, memberv1alpha1.MemberErrorReason_MEMBER_ALREADY_MEMBER, "the address belongs to a member of the organisation")
}

func errInviteNotAllowed() error {
	return apierror.New(connect.CodePermissionDenied, memberv1alpha1.MemberErrorReason_INVITE_NOT_ALLOWED, "project owners may not invite people to this organisation")
}

func errAdministratorOnProject() error {
	return apierror.New(connect.CodeInvalidArgument, accessv1alpha1.AccessErrorReason_ADMINISTRATOR_ON_PROJECT, "administrator exists only on the organisation")
}

func errBindingExists() error {
	return apierror.New(connect.CodeAlreadyExists, accessv1alpha1.AccessErrorReason_BINDING_EXISTS, "the person holds a binding on that scope")
}

func errLastAdministrator() error {
	return apierror.New(connect.CodeFailedPrecondition, accessv1alpha1.AccessErrorReason_LAST_ADMINISTRATOR, "the organisation needs one administrator")
}

func errNotFound() error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "organisation or account not found")
}

// errInvalid names the field that breaks its rule, as the validation of the chain does.
func errInvalid(field, message string) error {
	bad := &errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: field, Description: message}}}
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "request is invalid", bad)
}

// errIssuer formats err instead of wrapping it, or the chain would pass the
// code of the issuer on to the client. The chain answers internal.
func errIssuer(call string, err error) error {
	return fmt.Errorf("member: call %s of the issuer: %s", call, err.Error())
}

// reasonOf returns the reason of the ErrorInfo of err, or an empty string.
func reasonOf(err error) string {
	var remote *connect.Error
	if !errors.As(err, &remote) {
		return ""
	}
	for _, d := range remote.Details() {
		msg, unmarshalErr := connectproto.UnmarshalErrorDetail(d)
		if unmarshalErr != nil {
			continue
		}
		if info, ok := msg.(*errdetails.ErrorInfo); ok && info.GetReason() != "" {
			return info.GetReason()
		}
	}
	return ""
}

// linkURL builds <publicURL>/<page>#<token>.
func (s *Service) linkURL(page string, token account.Token) string {
	u := s.publicURL.JoinPath(page)
	u.RawQuery = ""
	u.Fragment = string(token)
	return u.String()
}

// findLink accepts a live link of the kind invite or member_reset only.
func findLink(ctx context.Context, r db.Reader, token string) (account.Link, error) {
	for _, kind := range []account.LinkKind{account.LinkInvite, account.LinkMemberReset} {
		link, err := account.FindLink(ctx, r, kind, account.Token(token))
		if errors.Is(err, account.ErrLinkInvalid) {
			continue
		}
		return link, err
	}
	return account.Link{}, errLinkInvalid()
}

// findInvite accepts a live invite only.
func findInvite(ctx context.Context, r db.Reader, token string) (account.Link, error) {
	link, err := account.FindLink(ctx, r, account.LinkInvite, account.Token(token))
	if errors.Is(err, account.ErrLinkInvalid) {
		return account.Link{}, errLinkInvalid()
	}
	return link, err
}

// afterMiss answers for a missing challenge or setup. A link that another
// call has used answers MEMBER_LINK_INVALID (member spec §6).
func afterMiss(ctx context.Context, r db.Reader, token string, miss error) error {
	if _, err := findLink(ctx, r, token); err != nil {
		return err
	}
	return miss
}

func isInvite(link account.Link) bool { return link.Kind == account.LinkInvite }

// CheckLink answers what the page of a link shows.
func (s *Service) CheckLink(ctx context.Context, req *memberv1alpha1.CheckLinkRequest) (*memberv1alpha1.CheckLinkResponse, error) {
	link, err := findLink(ctx, s.pool, req.GetToken())
	if err != nil {
		return nil, err
	}
	if !isInvite(link) {
		acc, err := account.FindMember(ctx, s.pool, link.AccountID)
		if errors.Is(err, account.ErrAccountNotFound) {
			return nil, errLinkInvalid()
		}
		if err != nil {
			return nil, err
		}
		return &memberv1alpha1.CheckLinkResponse{Kind: memberv1alpha1.LinkKind_LINK_KIND_RESET, Email: acc.Email}, nil
	}
	org, err := organisation.Find(ctx, s.pool, link.OrganisationID)
	if errors.Is(err, organisation.ErrNotFound) {
		return nil, errLinkInvalid()
	}
	if err != nil {
		return nil, err
	}
	_, err = account.FindMemberByEmail(ctx, s.pool, link.Email)
	if err != nil && !errors.Is(err, account.ErrAccountNotFound) {
		return nil, err
	}
	return &memberv1alpha1.CheckLinkResponse{
		Kind:             memberv1alpha1.LinkKind_LINK_KIND_INVITE,
		Email:            link.Email,
		OrganisationName: org.Name,
		AccountExists:    err == nil,
	}, nil
}

// ListMyOrganisations returns every organisation of the caller, ordered by name.
// A superadmin holds no membership and gets an empty list.
func (s *Service) ListMyOrganisations(ctx context.Context, _ *memberv1alpha1.ListMyOrganisationsRequest) (*memberv1alpha1.ListMyOrganisationsResponse, error) {
	resp := &memberv1alpha1.ListMyOrganisationsResponse{}
	caller := access.CallerFrom(ctx)
	if caller.Kind != access.Member {
		return resp, nil
	}
	orgs, err := organisation.ListOfMember(ctx, s.pool, caller.AccountID)
	if err != nil {
		return nil, err
	}
	for _, o := range orgs {
		resp.Organisations = append(resp.Organisations, toMyOrganisation(o))
	}
	return resp, nil
}

func toMyOrganisation(o organisation.Organisation) *memberv1alpha1.MyOrganisation {
	return &memberv1alpha1.MyOrganisation{
		Id:   publicid.Format(publicid.Organisation, o.ID),
		Name: o.Name,
		Slug: o.Slug,
	}
}

// setSessionCookie sets the cookie of a committed session.
func (s *Service) setSessionCookie(ctx context.Context, value account.SessionValue, session account.Session) {
	if server, ok := connect.CallInfoForServerContext(ctx); ok {
		server.ResponseHeader().Add("Set-Cookie", login.SessionCookie(s.publicURL, value, session.ExpiresAt))
	}
}

// subject is the person that a begin call prepares a login for.
type subject struct {
	link      account.Link
	accountID uuid.UUID
	name      string
	email     string
	handle    []byte
}

// subjectOf runs steps 1 and 2 of member spec §5. An invite names a new
// account, a reset the existing one.
func (s *Service) subjectOf(ctx context.Context, token, name string) (subject, error) {
	link, err := findLink(ctx, s.pool, token)
	if err != nil {
		return subject{}, err
	}
	if !isInvite(link) {
		acc, err := account.FindMember(ctx, s.pool, link.AccountID)
		if errors.Is(err, account.ErrAccountNotFound) {
			return subject{}, errLinkInvalid()
		}
		if err != nil {
			return subject{}, err
		}
		return subject{link: link, accountID: acc.ID, name: acc.Name, email: acc.Email, handle: acc.UserHandle}, nil
	}
	if _, err := account.FindMemberByEmail(ctx, s.pool, link.Email); err == nil {
		return subject{}, errAccountExists()
	} else if !errors.Is(err, account.ErrAccountNotFound) {
		return subject{}, err
	}
	if strings.TrimSpace(name) == "" {
		return subject{}, errInvalid("name", "name must not be empty")
	}
	handle, err := account.NewUserHandle()
	if err != nil {
		return subject{}, err
	}
	id, err := uuid.NewV7()
	if err != nil {
		return subject{}, err
	}
	return subject{link: link, accountID: id, name: name, email: link.Email, handle: handle}, nil
}

// complete runs steps 3 to 7 of member spec §6 in one transaction. check runs
// after the link is used. It compares the challenge or the setup with the one
// of step 1 and returns the login data. It returns the cookie for the caller
// to set after the commit.
func (s *Service) complete(ctx context.Context, link account.Link, accountID uuid.UUID, name string, handle []byte, check func(ctx context.Context, tx db.Tx) (account.LoginData, error)) error {
	var (
		value   account.SessionValue
		session account.Session
	)
	err := s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if isInvite(link) {
			if err := organisation.Lock(ctx, tx, link.OrganisationID); errors.Is(err, organisation.ErrNotFound) {
				return errLinkInvalid()
			} else if err != nil {
				return err
			}
		} else if err := account.LockMember(ctx, tx, link.AccountID); errors.Is(err, account.ErrAccountNotFound) {
			return errLinkInvalid()
		} else if err != nil {
			return err
		}
		if err := account.UseLink(ctx, tx, link.ID); errors.Is(err, account.ErrLinkInvalid) {
			return errLinkInvalid()
		} else if err != nil {
			return err
		}
		data, err := check(ctx, tx)
		if err != nil {
			return err
		}
		if err := account.DeleteChallenge(ctx, tx, link.ID); err != nil {
			return err
		}
		if err := account.DeletePasswordSetup(ctx, tx, link.ID); err != nil {
			return err
		}
		if isInvite(link) {
			err = createInvitee(ctx, tx, link, account.Account{ID: accountID, Name: name, Email: link.Email, UserHandle: handle}, data)
		} else {
			err = account.ReplaceLoginData(ctx, tx, link.AccountID, data)
		}
		if err != nil {
			return err
		}
		// The session replaces the one of the caller and starts in sudo mode (account spec §8b).
		client := s.clientOf(ctx)
		value, session, err = account.CreateSession(ctx, tx, account.NewSession{
			AccountID:  accountID,
			Replaced:   access.CallerFrom(ctx).SessionID,
			UserAgent:  client.UserAgent,
			IPAddress:  client.Address,
			SudoLength: s.sudoLength,
		})
		return err
	})
	if err != nil {
		return err
	}
	if isInvite(link) {
		s.logAccepted(ctx, accountID, link)
	} else {
		s.log.InfoContext(ctx, "member reset finished", "account_id", publicid.Format(publicid.Account, accountID))
	}
	// Only a committed flow sets the cookie, so a loser logs nobody in.
	s.setSessionCookie(ctx, value, session)
	return nil
}
