package member

import (
	"context"
	"errors"

	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/login"
)

// BeginPasskey runs the steps of member spec §5.
func (s *Service) BeginPasskey(ctx context.Context, req *memberv1alpha1.BeginPasskeyRequest) (*memberv1alpha1.BeginPasskeyResponse, error) {
	sub, err := s.subjectOf(ctx, req.GetToken(), req.GetName())
	if err != nil {
		return nil, err
	}
	optionsJSON, ceremony, err := login.BeginRegistration(ctx, s.passkeys, account.KindMember, sub.handle, sub.name, sub.email)
	if err != nil {
		return nil, err
	}
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		_, err := account.CreateChallenge(ctx, tx, account.Challenge{
			LinkID:     sub.link.ID,
			UserHandle: sub.handle,
			Ceremony:   ceremony,
			Name:       sub.name,
			Email:      sub.email,
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	return &memberv1alpha1.BeginPasskeyResponse{CreationOptionsJson: optionsJSON}, nil
}

// FinishPasskey runs the steps of member spec §6.
func (s *Service) FinishPasskey(ctx context.Context, req *memberv1alpha1.FinishPasskeyRequest) (*memberv1alpha1.FinishPasskeyResponse, error) {
	link, err := findLink(ctx, s.pool, req.GetToken())
	if err != nil {
		return nil, err
	}
	challenge, err := account.FindChallenge(ctx, s.pool, link.ID)
	if errors.Is(err, account.ErrChallengeInvalid) {
		return nil, afterMiss(ctx, s.pool, req.GetToken(), errPasskeyInvalid())
	}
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

	// A reset keeps its account. An invite creates one under a new ID.
	accountID := link.AccountID
	if isInvite(link) {
		id, err := newAccountID()
		if err != nil {
			return nil, err
		}
		accountID = id
	}
	err = s.complete(ctx, link, accountID, challenge.Name, challenge.UserHandle, func(ctx context.Context, tx db.Tx) (account.LoginData, error) {
		current, err := account.FindChallenge(ctx, tx, link.ID)
		if errors.Is(err, account.ErrChallengeInvalid) || (err == nil && current.ID != challenge.ID) {
			return account.LoginData{}, errPasskeyInvalid()
		}
		if err != nil {
			return account.LoginData{}, err
		}
		return account.LoginData{Passkey: &passkey}, nil
	})
	if err != nil {
		return nil, err
	}
	return &memberv1alpha1.FinishPasskeyResponse{}, nil
}
