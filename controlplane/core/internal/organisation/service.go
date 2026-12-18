// Package organisation implements the capability that creates the
// organisations of an installation and the invites of their first
// administrators. The rules are in SPEC.md.
package organisation

import (
	"context"
	"encoding/base64"
	"errors"
	"fmt"
	"log/slog"
	"net/url"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/timestamppb"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	organisationv1alpha1 "konfidence.cloud/api/konfidence/organisation/v1alpha1"
	"konfidence.cloud/api/konfidence/organisation/v1alpha1/organisationv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

const (
	defaultPageSize = 50
	maxPageSize     = 1000
)

// administratorRole is the value of binding.role that the first invite grants.
const administratorRole = "administrator"

var tokenEnc = base64.RawURLEncoding.Strict()

// Service implements OrganisationService.
type Service struct {
	pool      *db.Pool
	publicURL *url.URL
	log       *slog.Logger
}

var _ organisationv1alpha1connect.OrganisationServiceHandler = (*Service)(nil)

// NewService returns the organisation service. sqlc owns the name New in this package.
func NewService(pool *db.Pool, publicURL *url.URL, log *slog.Logger) *Service {
	return &Service{pool: pool, publicURL: publicURL, log: log}
}

func errNotFound() error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "organisation not found")
}

func errInvalid(message string) error {
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, message)
}

type invite struct {
	email     string
	expiresAt *timestamppb.Timestamp
	expired   bool
}

type administrator struct {
	accountID uuid.UUID
	email     string
}

// toOrganisation lists each active administrator. Without one it lists the
// current invite (spec §6).
func toOrganisation(id uuid.UUID, name, slug string, created *timestamppb.Timestamp, inv *invite, admins []administrator) *organisationv1alpha1.Organisation {
	o := &organisationv1alpha1.Organisation{
		Id:         publicid.Format(publicid.Organisation, id),
		Name:       name,
		Slug:       slug,
		CreateTime: created,
	}
	if len(admins) > 0 {
		for _, a := range admins {
			o.Administrators = append(o.Administrators, &organisationv1alpha1.Administrator{
				Email:     a.email,
				State:     organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_ACTIVE,
				AccountId: publicid.Format(publicid.Account, a.accountID),
			})
		}
		return o
	}
	if inv != nil {
		state := organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_INVITED
		if inv.expired {
			state = organisationv1alpha1.AdministratorState_ADMINISTRATOR_STATE_INVITE_EXPIRED
		}
		o.Administrators = []*organisationv1alpha1.Administrator{{
			Email:            inv.email,
			State:            state,
			InviteExpireTime: inv.expiresAt,
		}}
	}
	return o
}

// inviteLink builds <publicURL>/invite#<token>.
func (s *Service) inviteLink(token account.Token, email string, l account.Link) *organisationv1alpha1.InviteLink {
	u := s.publicURL.JoinPath("invite")
	u.RawQuery = ""
	u.Fragment = string(token)
	return &organisationv1alpha1.InviteLink{Url: u.String(), Email: email, ExpireTime: timestamppb.New(l.ExpiresAt)}
}

// invitesOf returns the live invite of each organisation, by organisation.
func invitesOf(ctx context.Context, r db.Reader, ids []uuid.UUID) (map[uuid.UUID]*invite, error) {
	rows, err := New(r).ListInvites(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("organisation: list invites: %w", err)
	}
	out := make(map[uuid.UUID]*invite, len(rows))
	for _, row := range rows {
		out[row.OrganisationID.UUID] = &invite{
			email:     row.Email.String,
			expiresAt: timestamppb.New(row.ExpiresAt.Time),
			expired:   row.Expired,
		}
	}
	return out, nil
}

// administratorsOf returns the active administrators of each organisation.
func administratorsOf(ctx context.Context, r db.Reader, ids []uuid.UUID) (map[uuid.UUID][]administrator, error) {
	rows, err := New(r).ListActiveAdministrators(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("organisation: list administrators: %w", err)
	}
	out := make(map[uuid.UUID][]administrator, len(rows))
	for _, row := range rows {
		out[row.OrganisationID] = append(out[row.OrganisationID], administrator{accountID: row.AccountID, email: row.Email})
	}
	return out, nil
}

// ListOrganisations pages by ID (public API spec §7).
func (s *Service) ListOrganisations(ctx context.Context, req *organisationv1alpha1.ListOrganisationsRequest) (*organisationv1alpha1.ListOrganisationsResponse, error) {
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

	resp := &organisationv1alpha1.ListOrganisationsResponse{}
	err := s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		q := New(r)
		// One row more than the page tells whether another page follows.
		rows, err := q.ListOrganisations(ctx, ListOrganisationsParams{After: after, N: int32(size + 1)}) //nolint:gosec // size is at most maxPageSize
		if err != nil {
			return fmt.Errorf("organisation: list: %w", err)
		}
		total, err := q.CountOrganisations(ctx)
		if err != nil {
			return fmt.Errorf("organisation: count: %w", err)
		}
		resp.TotalSize = int32(total) //nolint:gosec // an installation holds far fewer than 2^31 organisations
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1].ID
			resp.NextPageToken = tokenEnc.EncodeToString(last[:])
		}
		ids := make([]uuid.UUID, len(rows))
		for i, row := range rows {
			ids[i] = row.ID
		}
		invites, err := invitesOf(ctx, r, ids)
		if err != nil {
			return err
		}
		admins, err := administratorsOf(ctx, r, ids)
		if err != nil {
			return err
		}
		for _, row := range rows {
			resp.Organisations = append(resp.Organisations,
				toOrganisation(row.ID, row.Name, row.Slug, timestamppb.New(row.CreatedAt.Time), invites[row.ID], admins[row.ID]))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// GetOrganisationBySlug answers NOT_FOUND for an unknown slug.
func (s *Service) GetOrganisationBySlug(ctx context.Context, req *organisationv1alpha1.GetOrganisationBySlugRequest) (*organisationv1alpha1.GetOrganisationBySlugResponse, error) {
	var out *organisationv1alpha1.Organisation
	err := s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		row, err := New(r).FindOrganisationBySlug(ctx, req.GetSlug())
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound()
		}
		if err != nil {
			return fmt.Errorf("organisation: find by slug: %w", err)
		}
		invites, err := invitesOf(ctx, r, []uuid.UUID{row.ID})
		if err != nil {
			return err
		}
		admins, err := administratorsOf(ctx, r, []uuid.UUID{row.ID})
		if err != nil {
			return err
		}
		out = toOrganisation(row.ID, row.Name, row.Slug, timestamppb.New(row.CreatedAt.Time), invites[row.ID], admins[row.ID])
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &organisationv1alpha1.GetOrganisationBySlugResponse{Organisation: out}, nil
}

// CreateOrganisation creates the organisation and its invite in one
// transaction (spec §3).
func (s *Service) CreateOrganisation(ctx context.Context, req *organisationv1alpha1.CreateOrganisationRequest) (*organisationv1alpha1.CreateOrganisationResponse, error) {
	if isReserved(req.GetSlug()) {
		return nil, errSlugUnavailable()
	}
	resp := &organisationv1alpha1.CreateOrganisationResponse{}
	var id uuid.UUID
	err := s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		row, err := New(tx).CreateOrganisation(ctx, CreateOrganisationParams{Name: req.GetName(), Slug: req.GetSlug()})
		if isSlugTaken(err) {
			return errSlugUnavailable()
		}
		if err != nil {
			return fmt.Errorf("organisation: create: %w", err)
		}
		token, link, err := account.CreateInvite(ctx, tx, account.Invite{
			OrganisationID: row.ID,
			Email:          req.GetAdministratorEmail(),
			Role:           administratorRole,
		})
		if err != nil {
			return err
		}
		id = row.ID
		created := timestamppb.New(row.CreatedAt.Time)
		resp.Organisation = toOrganisation(row.ID, row.Name, row.Slug, created, &invite{
			email:     req.GetAdministratorEmail(),
			expiresAt: timestamppb.New(link.ExpiresAt),
		}, nil)
		resp.InviteLink = s.inviteLink(token, req.GetAdministratorEmail(), link)
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "organisation created",
		"organisation_id", publicid.Format(publicid.Organisation, id),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return resp, nil
}

// CreateInviteLink locks the organisation, ends the current invite, and
// creates a new one for the same address (D-648, D-659).
func (s *Service) CreateInviteLink(ctx context.Context, req *organisationv1alpha1.CreateInviteLinkRequest) (*organisationv1alpha1.CreateInviteLinkResponse, error) {
	id, err := publicid.Parse(publicid.Organisation, req.GetOrganisationId())
	if err != nil {
		return nil, errInvalid("organisation_id is invalid")
	}
	resp := &organisationv1alpha1.CreateInviteLinkResponse{}
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := Lock(ctx, tx, id); errors.Is(err, ErrNotFound) {
			return errNotFound()
		} else if err != nil {
			return err
		}
		q := New(tx)
		admins, err := q.ListActiveAdministrators(ctx, []uuid.UUID{id})
		if err != nil {
			return fmt.Errorf("organisation: list administrators: %w", err)
		}
		if len(admins) > 0 {
			return apierror.New(connect.CodeFailedPrecondition, organisationv1alpha1.OrganisationErrorReason_ADMINISTRATOR_ACTIVE, "organisation has an active administrator")
		}
		current, err := q.FindCurrentInvite(ctx, uuid.NullUUID{UUID: id, Valid: true})
		if err != nil {
			// Creating an organisation always creates an invite, and
			// nothing ends it before P4, so a miss is a bug.
			return fmt.Errorf("organisation: find current invite: %w", err)
		}
		token, link, err := account.CreateInvite(ctx, tx, account.Invite{
			OrganisationID: id,
			Email:          current.Email.String,
			Role:           administratorRole,
		})
		if err != nil {
			return err
		}
		resp.InviteLink = s.inviteLink(token, current.Email.String, link)
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "invite link created",
		"organisation_id", req.GetOrganisationId(),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return resp, nil
}
