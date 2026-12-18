package member

import (
	"context"
	"errors"

	"google.golang.org/protobuf/types/known/timestamppb"

	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/binding"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/organisation"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

// CreateResetLink creates the member reset link of an administrator of the
// organisation. It ends the earlier one (D-648).
func (s *Service) CreateResetLink(ctx context.Context, req *memberv1alpha1.CreateResetLinkRequest) (*memberv1alpha1.CreateResetLinkResponse, error) {
	orgID, err := publicid.Parse(publicid.Organisation, req.GetOrganisationId())
	if err != nil {
		return nil, errInvalid("organisation_id", "organisation_id is invalid")
	}
	accountID, err := publicid.Parse(publicid.Account, req.GetAccountId())
	if err != nil {
		return nil, errInvalid("account_id", "account_id is invalid")
	}

	resp := &memberv1alpha1.CreateResetLinkResponse{}
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		// The same lock as CreateInviteLink takes (member spec §6).
		if err := organisation.Lock(ctx, tx, orgID); errors.Is(err, organisation.ErrNotFound) {
			return errNotFound()
		} else if err != nil {
			return err
		}
		ok, err := binding.IsAdministrator(ctx, tx, accountID, orgID)
		if err != nil {
			return err
		}
		if !ok {
			return errNotFound()
		}
		acc, err := account.FindMember(ctx, tx, accountID)
		if errors.Is(err, account.ErrAccountNotFound) {
			return errNotFound()
		}
		if err != nil {
			return err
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
			Email:      acc.Email,
			ExpireTime: timestamppb.New(link.ExpiresAt),
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "member reset link created",
		"account_id", req.GetAccountId(),
		"organisation_id", req.GetOrganisationId(),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return resp, nil
}
