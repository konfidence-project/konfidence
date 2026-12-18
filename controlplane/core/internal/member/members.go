package member

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strconv"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/binding"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/listfilter"
	"konfidence.cloud/controlplane/core/internal/organisation"
	"konfidence.cloud/controlplane/core/internal/project"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

const (
	defaultPageSize = 50
	maxPageSize     = 1000
	// noRole is the value of the filter `role` for a member without an organisation role.
	noRole = "none"
)

var (
	tokenEnc = base64.RawURLEncoding.Strict()

	// memberFields is the filter of ListMembers (member spec §6a).
	memberFields = map[string]listfilter.Ops{"text": listfilter.Contains, "role": listfilter.Equal}
)

func errPageToken() error {
	return errInvalid("page_token", "page token is invalid or belongs to another request")
}

// pageSizeOf applies the rules of public API spec §7.
func pageSizeOf(requested int32) (int, error) {
	if requested < 0 {
		return 0, errInvalid("page_size", "page_size must not be negative")
	}
	if requested == 0 {
		return defaultPageSize, nil
	}
	return min(int(requested), maxPageSize), nil
}

// bindOf hashes everything but the position that shapes a page, so another
// request cannot reuse a token (listfilter spec).
func bindOf(parts ...string) []byte {
	h := sha256.New()
	for _, part := range parts {
		_, _ = fmt.Fprintf(h, "%d:%s", len(part), part) // a hash never fails a write
	}
	return h.Sum(nil)
}

// decodeToken reads a page token and checks that it belongs to the request.
func decodeToken[T any](token string, bind []byte, boundTo func(T) []byte) (T, error) {
	var v T
	raw, err := tokenEnc.DecodeString(token)
	if err != nil || json.Unmarshal(raw, &v) != nil || subtle.ConstantTimeCompare(boundTo(v), bind) != 1 {
		return v, errPageToken()
	}
	return v, nil
}

func encodeToken(v any) (string, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return "", fmt.Errorf("member: encode page token: %w", err)
	}
	return tokenEnc.EncodeToString(raw), nil
}

type memberToken struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
	Bind []byte    `json:"b"`
}

func organisationIDOf(id string) (uuid.UUID, error) {
	org, err := publicid.Parse(publicid.Organisation, id)
	if err != nil {
		return uuid.Nil, errInvalid("organisation_id", "organisation_id is invalid")
	}
	return org, nil
}

func accountIDOf(id string) (uuid.UUID, error) {
	acc, err := publicid.Parse(publicid.Account, id)
	if err != nil {
		return uuid.Nil, errInvalid("account_id", "account_id is invalid")
	}
	return acc, nil
}

func toMember(m account.Member) *memberv1alpha1.Member {
	out := &memberv1alpha1.Member{
		AccountId:        publicid.Format(publicid.Account, m.AccountID),
		Name:             m.Name,
		Email:            m.Email,
		OrganisationRole: access.Role(m.OrganisationRole).Proto(),
		ProjectCount:     int32(m.ProjectCount), //nolint:gosec // a member holds far fewer than 2^31 projects
	}
	if m.LastLoginAt != nil {
		out.LastLoginTime = timestamppb.New(*m.LastLoginAt)
	}
	return out
}

func toBinding(b binding.Binding, name, email string) *accessv1alpha1.Binding {
	out := &accessv1alpha1.Binding{
		Id:             publicid.Format(publicid.Binding, b.ID),
		AccountId:      publicid.Format(publicid.Account, b.AccountID),
		Name:           name,
		Email:          email,
		Role:           b.Role.Proto(),
		OrganisationId: publicid.Format(publicid.Organisation, b.OrganisationID),
		Etag:           strconv.FormatInt(b.Version, 10),
	}
	if b.ProjectID.Valid {
		out.ProjectId = publicid.Format(publicid.Project, b.ProjectID.UUID)
	}
	return out
}

// ListMembers lists the members of the organisation, ordered by name, then by ID.
func (s *Service) ListMembers(ctx context.Context, req *memberv1alpha1.ListMembersRequest) (*memberv1alpha1.ListMembersResponse, error) {
	orgID, err := organisationIDOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	size, err := pageSizeOf(req.GetPageSize())
	if err != nil {
		return nil, err
	}
	f, err := listfilter.Parse(req.GetFilter(), memberFields)
	if err != nil {
		return nil, err
	}
	roles := f.Values("role")
	for _, r := range roles {
		if r != noRole && !slices.Contains(access.Roles(), access.Role(r)) {
			return nil, errInvalid("filter", "role is unknown")
		}
	}
	bind := bindOf(orgID.String(), req.GetFilter())
	var after memberToken
	if tok := req.GetPageToken(); tok != "" {
		if after, err = decodeToken(tok, bind, func(t memberToken) []byte { return t.Bind }); err != nil {
			return nil, err
		}
	}

	resp := &memberv1alpha1.ListMembersResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		members, total, err := account.ListMembers(ctx, r, orgID,
			account.MemberFilter{TextPatterns: f.Patterns("text"), Roles: roles},
			account.MemberCursor{Name: after.Name, ID: after.ID}, size+1)
		if err != nil {
			return err
		}
		resp.TotalSize = int32(total) //nolint:gosec // an organisation holds far fewer than 2^31 members
		if len(members) > size {
			members = members[:size]
			last := members[size-1]
			if resp.NextPageToken, err = encodeToken(memberToken{Name: last.Name, ID: last.AccountID, Bind: bind}); err != nil {
				return err
			}
		}
		for _, m := range members {
			resp.Members = append(resp.Members, toMember(m))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// GetMember returns the member, their bindings in the organisation, and their live sessions.
func (s *Service) GetMember(ctx context.Context, req *memberv1alpha1.GetMemberRequest) (*memberv1alpha1.GetMemberResponse, error) {
	orgID, err := organisationIDOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	accountID, err := accountIDOf(req.GetAccountId())
	if err != nil {
		return nil, err
	}
	resp := &memberv1alpha1.GetMemberResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		m, err := account.FindMembership(ctx, r, accountID, orgID)
		if errors.Is(err, account.ErrMembershipNotFound) {
			return errNotFound()
		}
		if err != nil {
			return err
		}
		bindings, err := binding.ForCaller(ctx, r, accountID, orgID)
		if err != nil {
			return err
		}
		sessions, err := account.ListSessions(ctx, r, accountID)
		if err != nil {
			return err
		}
		memberships, err := account.CountMemberships(ctx, r, accountID)
		if err != nil {
			return err
		}
		resp.Member = toMember(m)
		for _, b := range bindings {
			resp.Bindings = append(resp.Bindings, toBinding(b, m.Name, m.Email))
		}
		for _, se := range sessions {
			ms := &memberv1alpha1.MemberSession{
				UserAgent:      se.UserAgent,
				LoginTime:      timestamppb.New(se.CreatedAt),
				LastActiveTime: timestamppb.New(se.LastActiveAt),
			}
			if se.IPAddress.IsValid() {
				ms.IpAddress = se.IPAddress.String()
			}
			resp.Sessions = append(resp.Sessions, ms)
		}
		resp.Resettable = memberships == 1
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// RemoveMember runs the steps of member spec §6b.
func (s *Service) RemoveMember(ctx context.Context, req *memberv1alpha1.RemoveMemberRequest) (*memberv1alpha1.RemoveMemberResponse, error) {
	orgID, err := organisationIDOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	accountID, err := accountIDOf(req.GetAccountId())
	if err != nil {
		return nil, err
	}
	caller := access.CallerFrom(ctx)
	if accountID == caller.AccountID {
		return nil, errSelf()
	}
	if err := access.RequireSudo(ctx); err != nil {
		return nil, err
	}

	var ended int
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := organisation.Lock(ctx, tx, orgID); errors.Is(err, organisation.ErrNotFound) {
			return errNotFound()
		} else if err != nil {
			return err
		}
		if _, err := account.FindMembership(ctx, tx, accountID, orgID); errors.Is(err, account.ErrMembershipNotFound) {
			return errNotFound()
		} else if err != nil {
			return err
		}
		if err := binding.DeleteForMember(ctx, tx, accountID, orgID); errors.Is(err, binding.ErrLastAdministrator) {
			return errLastAdministrator()
		} else if err != nil {
			return err
		}
		if err := project.ForgetMember(ctx, tx, accountID, orgID); err != nil {
			return err
		}
		remaining, err := account.DeleteMembership(ctx, tx, accountID, orgID)
		if errors.Is(err, account.ErrMembershipNotFound) {
			return errNotFound()
		}
		if err != nil {
			return err
		}
		if remaining == 0 {
			ended, err = account.EndSessions(ctx, tx, accountID)
		}
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "member removed",
		"account_id", publicid.Format(publicid.Account, accountID),
		"organisation_id", publicid.Format(publicid.Organisation, orgID),
		"by_account_id", publicid.Format(publicid.Account, caller.AccountID),
		"sessions_ended", ended)
	return &memberv1alpha1.RemoveMemberResponse{}, nil
}

// EndMemberSessions ends every session of the person, in every organisation (D-440, D-781).
func (s *Service) EndMemberSessions(ctx context.Context, req *memberv1alpha1.EndMemberSessionsRequest) (*memberv1alpha1.EndMemberSessionsResponse, error) {
	orgID, err := organisationIDOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	accountID, err := accountIDOf(req.GetAccountId())
	if err != nil {
		return nil, err
	}
	caller := access.CallerFrom(ctx)
	if accountID == caller.AccountID {
		return nil, errSelf()
	}

	var ended int
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if _, err := account.FindMembership(ctx, tx, accountID, orgID); errors.Is(err, account.ErrMembershipNotFound) {
			return errNotFound()
		} else if err != nil {
			return err
		}
		var err error
		ended, err = account.EndSessions(ctx, tx, accountID)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "member sessions ended",
		"account_id", publicid.Format(publicid.Account, accountID),
		"organisation_id", publicid.Format(publicid.Organisation, orgID),
		"by_account_id", publicid.Format(publicid.Account, caller.AccountID),
		"sessions_ended", ended)
	return &memberv1alpha1.EndMemberSessionsResponse{}, nil
}

// CreateMemberResetLink lets an Administrator reset a member who belongs to no other organisation (D-780).
func (s *Service) CreateMemberResetLink(ctx context.Context, req *memberv1alpha1.CreateMemberResetLinkRequest) (*memberv1alpha1.CreateMemberResetLinkResponse, error) {
	orgID, err := organisationIDOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	accountID, err := accountIDOf(req.GetAccountId())
	if err != nil {
		return nil, err
	}
	if accountID == access.CallerFrom(ctx).AccountID {
		return nil, errSelf()
	}
	if err := access.RequireSudo(ctx); err != nil {
		return nil, err
	}

	resp := &memberv1alpha1.CreateMemberResetLinkResponse{}
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := organisation.Lock(ctx, tx, orgID); errors.Is(err, organisation.ErrNotFound) {
			return errNotFound()
		} else if err != nil {
			return err
		}
		if err := account.LockMember(ctx, tx, accountID); errors.Is(err, account.ErrAccountNotFound) {
			return errNotFound()
		} else if err != nil {
			return err
		}
		m, err := account.FindMembership(ctx, tx, accountID, orgID)
		if errors.Is(err, account.ErrMembershipNotFound) {
			return errNotFound()
		}
		if err != nil {
			return err
		}
		n, err := account.CountMemberships(ctx, tx, accountID)
		if err != nil {
			return err
		}
		if n > 1 {
			return errSeveralOrganisations()
		}
		token, link, err := account.CreateMemberResetLink(ctx, tx, accountID)
		if errors.Is(err, account.ErrAccountNotFound) {
			return errNotFound()
		}
		if err != nil {
			return err
		}
		resp.Link = &memberv1alpha1.ResetLink{
			Url:        s.linkURL("reset", token),
			Email:      m.Email,
			ExpireTime: timestamppb.New(link.ExpiresAt),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.logResetLink(ctx, accountID, orgID)
	return resp, nil
}
