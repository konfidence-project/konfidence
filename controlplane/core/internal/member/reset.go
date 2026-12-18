package member

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/organisation"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// CreateResetLink creates the member reset link of any member of the
// organisation for a superadmin in sudo mode. It ends the earlier one (D-648).
func (s *Service) CreateResetLink(ctx context.Context, req *memberv1alpha1.CreateResetLinkRequest) (*memberv1alpha1.CreateResetLinkResponse, error) {
	orgID, err := publicid.Parse(publicid.Organisation, req.GetOrganisationId())
	if err != nil {
		return nil, errInvalid("organisation_id", "organisation_id is invalid")
	}
	var (
		accountID uuid.UUID
		email     string
	)
	switch {
	case req.GetAccountId() != "":
		if accountID, err = publicid.Parse(publicid.Account, req.GetAccountId()); err != nil {
			return nil, errInvalid("account_id", "account_id is invalid")
		}
	case strings.TrimSpace(req.GetEmail()) != "":
		email = req.GetEmail()
	default:
		return nil, errInvalid("account_id", "account_id or email is required")
	}
	// Before any lookup, so a refusal reveals no member and changes nothing (D-757).
	if err := access.RequireSudo(ctx); err != nil {
		return nil, err
	}

	resp := &memberv1alpha1.CreateResetLinkResponse{}
	var resetID uuid.UUID
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		// The same lock as CreateInvite takes (member spec §6).
		if err := organisation.Lock(ctx, tx, orgID); errors.Is(err, organisation.ErrNotFound) {
			return errNotFound()
		} else if err != nil {
			return err
		}
		var acc account.Account
		var err error
		if email != "" {
			acc, err = account.FindMemberByEmail(ctx, tx, email) // lower(email), D-811
		} else {
			acc, err = account.FindMember(ctx, tx, accountID)
		}
		if errors.Is(err, account.ErrAccountNotFound) {
			return errNotFound()
		}
		if err != nil {
			return err
		}
		if _, err := account.FindMembership(ctx, tx, acc.ID, orgID); errors.Is(err, account.ErrMembershipNotFound) {
			return errNotFound()
		} else if err != nil {
			return err
		}
		token, link, err := account.CreateMemberResetLink(ctx, tx, acc.ID)
		if errors.Is(err, account.ErrAccountNotFound) {
			return errNotFound()
		}
		if err != nil {
			return err
		}
		resetID = acc.ID
		resp.Link = &memberv1alpha1.ResetLink{
			Url:        s.linkURL("reset", token),
			Email:      acc.Email,
			ExpireTime: timestamppb.New(link.ExpiresAt),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.logResetLink(ctx, resetID, orgID)
	return resp, nil
}

func (s *Service) logResetLink(ctx context.Context, accountID, organisationID uuid.UUID) {
	s.log.InfoContext(ctx, "member reset link created",
		"account_id", publicid.Format(publicid.Account, accountID),
		"organisation_id", publicid.Format(publicid.Organisation, organisationID),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
}
