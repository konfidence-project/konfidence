package member

import (
	"context"
	"errors"
	"strings"

	"github.com/google/uuid"

	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/binding"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/organisation"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

func projectAttr(id uuid.UUID) string {
	if id == uuid.Nil {
		return ""
	}
	return publicid.Format(publicid.Project, id)
}

func (s *Service) logAccepted(ctx context.Context, accountID uuid.UUID, link account.Link) {
	s.log.InfoContext(ctx, "invite accepted",
		"account_id", publicid.Format(publicid.Account, accountID),
		"organisation_id", publicid.Format(publicid.Organisation, link.OrganisationID),
		"invite_id", publicid.Format(publicid.Invite, link.ID),
		"role", link.Role,
		"project_id", projectAttr(link.ProjectID))
}

// bindInvite writes the binding of the invite on its scope. A binding that
// exists already keeps its role (member spec §6).
func bindInvite(ctx context.Context, tx db.Tx, link account.Link, accountID uuid.UUID) error {
	_, err := binding.Create(ctx, tx, binding.Binding{
		AccountID:      accountID,
		OrganisationID: link.OrganisationID,
		ProjectID:      uuid.NullUUID{UUID: link.ProjectID, Valid: link.ProjectID != uuid.Nil},
		Role:           access.Role(link.Role),
	})
	if errors.Is(err, binding.ErrExists) {
		return nil
	}
	return err
}

// createInvitee writes step 6 of member spec §6 for an invite.
func createInvitee(ctx context.Context, tx db.Tx, link account.Link, acc account.Account, data account.LoginData) error {
	if err := account.CreateMember(ctx, tx, acc, data); errors.Is(err, account.ErrEmailTaken) {
		return errAccountExists()
	} else if err != nil {
		return err
	}
	if err := account.CreateMembership(ctx, tx, acc.ID, link.OrganisationID); err != nil {
		return err
	}
	return bindInvite(ctx, tx, link, acc.ID)
}

// JoinOrganisation adds the logged-in member with the invited address to the
// organisation of the invite.
func (s *Service) JoinOrganisation(ctx context.Context, req *memberv1alpha1.JoinOrganisationRequest) (*memberv1alpha1.JoinOrganisationResponse, error) {
	link, err := findInvite(ctx, s.pool, req.GetToken())
	if err != nil {
		return nil, err
	}
	caller := access.CallerFrom(ctx)
	if caller.Kind != access.Member {
		return nil, errAccountMismatch()
	}
	acc, err := account.FindMember(ctx, s.pool, caller.AccountID)
	if errors.Is(err, account.ErrAccountNotFound) {
		return nil, errAccountMismatch()
	}
	if err != nil {
		return nil, err
	}
	if !strings.EqualFold(acc.Email, link.Email) {
		return nil, errAccountMismatch()
	}

	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := organisation.Lock(ctx, tx, link.OrganisationID); errors.Is(err, organisation.ErrNotFound) {
			return errLinkInvalid()
		} else if err != nil {
			return err
		}
		if err := account.UseLink(ctx, tx, link.ID); errors.Is(err, account.ErrLinkInvalid) {
			return errLinkInvalid()
		} else if err != nil {
			return err
		}
		if err := account.CreateMembership(ctx, tx, acc.ID, link.OrganisationID); err != nil {
			return err
		}
		return bindInvite(ctx, tx, link, acc.ID)
	})
	if err != nil {
		return nil, err
	}
	s.logAccepted(ctx, acc.ID, link)

	org, err := organisation.Find(ctx, s.pool, link.OrganisationID)
	if errors.Is(err, organisation.ErrNotFound) {
		return nil, errLinkInvalid()
	}
	if err != nil {
		return nil, err
	}
	return &memberv1alpha1.JoinOrganisationResponse{Organisation: toMyOrganisation(org)}, nil
}
