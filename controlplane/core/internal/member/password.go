package member

import (
	"context"
	"errors"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"

	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	memberv1alpha1 "konfidence.cloud/api/konfidence/member/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

func newAccountID() (uuid.UUID, error) { return uuid.NewV7() }

// BeginPassword runs the steps of member spec §5.
func (s *Service) BeginPassword(ctx context.Context, req *memberv1alpha1.BeginPasswordRequest) (*memberv1alpha1.BeginPasswordResponse, error) {
	sub, err := s.subjectOf(ctx, req.GetToken(), req.GetName())
	if err != nil {
		return nil, err
	}

	hash, err := s.hashPassword(ctx, req.GetPassword())
	if err != nil {
		return nil, err
	}
	created, err := s.createAuthenticator(ctx, sub)
	if err != nil {
		return nil, err
	}

	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		return account.CreatePasswordSetup(ctx, tx, account.PasswordSetup{
			LinkID:       sub.link.ID,
			AccountID:    sub.accountID,
			Name:         sub.name,
			PasswordHash: hash,
			Secret:       account.Secret{Ciphertext: created.GetSecret().GetCiphertext(), KeyID: created.GetSecret().GetKeyId()},
		})
	})
	if err != nil {
		return nil, err
	}
	return &memberv1alpha1.BeginPasswordResponse{Key: created.GetKey(), OtpauthUri: created.GetOtpauthUri()}, nil
}

func (s *Service) hashPassword(ctx context.Context, password string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, issuerDeadline)
	defer cancel()
	res, err := s.credentials.HashPassword(ctx, &issuerv1.HashPasswordRequest{Password: password})
	switch {
	case err == nil:
		return res.GetPasswordHash(), nil
	case reasonOf(err) == "LOGIN_BUSY":
		return "", apierror.Forward(err)
	case connect.CodeOf(err) == connect.CodeInvalidArgument:
		return "", errInvalid("password", "password is refused")
	}
	return "", errIssuer("HashPassword", err)
}

func (s *Service) createAuthenticator(ctx context.Context, sub subject) (*issuerv1.CreateAuthenticatorResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, issuerDeadline)
	defer cancel()
	res, err := s.credentials.CreateAuthenticator(ctx, &issuerv1.CreateAuthenticatorRequest{
		AccountId: publicid.Format(publicid.Account, sub.accountID),
		Email:     sub.email,
	})
	if err != nil {
		return nil, errIssuer("CreateAuthenticator", err)
	}
	return res, nil
}

func (s *Service) confirmAuthenticator(ctx context.Context, setup account.PasswordSetup, code string) (*issuerv1.ConfirmAuthenticatorResponse, error) {
	ctx, cancel := context.WithTimeout(ctx, issuerDeadline)
	defer cancel()
	res, err := s.credentials.ConfirmAuthenticator(ctx, &issuerv1.ConfirmAuthenticatorRequest{
		AccountId: publicid.Format(publicid.Account, setup.AccountID),
		Secret:    &issuerv1.EncryptedSecret{Ciphertext: setup.Secret.Ciphertext, KeyId: setup.Secret.KeyID},
		Code:      code,
	})
	if connect.CodeOf(err) == connect.CodeInvalidArgument {
		return nil, errCodeInvalid()
	}
	if err != nil {
		return nil, errIssuer("ConfirmAuthenticator", err)
	}
	return res, nil
}

// FinishPassword runs the steps of member spec §6 and returns the recovery codes once.
func (s *Service) FinishPassword(ctx context.Context, req *memberv1alpha1.FinishPasswordRequest) (*memberv1alpha1.FinishPasswordResponse, error) {
	link, err := findLink(ctx, s.pool, req.GetToken())
	if err != nil {
		return nil, err
	}
	setup, err := account.FindPasswordSetup(ctx, s.pool, link.ID)
	if errors.Is(err, account.ErrSetupInvalid) {
		return nil, afterMiss(ctx, s.pool, req.GetToken(), errSetupExpired())
	}
	if err != nil {
		return nil, err
	}
	confirmed, err := s.confirmAuthenticator(ctx, setup, req.GetCode())
	if err != nil {
		return nil, err
	}

	hashes := make([]account.RecoveryCodeHash, len(confirmed.GetRecoveryCodeHashes()))
	for i, h := range confirmed.GetRecoveryCodeHashes() {
		hashes[i] = account.RecoveryCodeHash{Hash: h.GetHash(), KeyID: h.GetKeyId()}
	}

	// The account of an invite does not exist yet. Its ID and name come from the setup.
	var handle []byte
	if isInvite(link) {
		if handle, err = account.NewUserHandle(); err != nil {
			return nil, err
		}
	}
	err = s.complete(ctx, link, setup.AccountID, setup.Name, handle, func(ctx context.Context, tx db.Tx) (account.LoginData, error) {
		current, err := account.FindPasswordSetup(ctx, tx, link.ID)
		if errors.Is(err, account.ErrSetupInvalid) || (err == nil && current.ID != setup.ID) {
			return account.LoginData{}, errSetupExpired()
		}
		if err != nil {
			return account.LoginData{}, err
		}
		return account.LoginData{Password: &account.PasswordData{
			PasswordHash:  setup.PasswordHash,
			Secret:        setup.Secret,
			LastStep:      confirmed.GetStep(),
			RecoveryCodes: hashes,
		}}, nil
	})
	if err != nil {
		return nil, err
	}
	return &memberv1alpha1.FinishPasswordResponse{RecoveryCodes: confirmed.GetRecoveryCodes()}, nil
}
