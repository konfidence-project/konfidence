package login

import (
	"context"
	"errors"
	"fmt"

	connect "connectrpc.com/connect/v2"

	issuerv1 "konfidence.cloud/api/konfidence/internalapi/issuer/v1"
	"konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	"konfidence.cloud/controlplane/core/internal/account"
)

// superadminSuffix tells a person the passkeys of two accounts apart (issuer spec §5.1).
const superadminSuffix = " (superadmin)"

// ErrRegistrationRefused reports that the issuer refused the response of the browser.
var ErrRegistrationRefused = errors.New("login: passkey registration refused")

// errIssuer formats err instead of wrapping it, or the chain would pass the
// code of the issuer on to the client. The chain answers internal.
func errIssuer(call string, err error) error {
	return fmt.Errorf("login: call %s of the issuer: %s", call, err.Error())
}

// BeginRegistration returns the creation options for the browser and the ceremony to store.
func BeginRegistration(ctx context.Context, c issuerv1connect.PasskeyServiceClient, kind account.Kind, userHandle []byte, name, email string) (optionsJSON string, ceremony []byte, err error) {
	ctx, cancel := context.WithTimeout(ctx, issuerDeadline)
	defer cancel()
	// A member has the plain label, a superadmin the suffix (issuer spec §5.1).
	suffix := ""
	if kind == account.KindSuperadmin {
		suffix = superadminSuffix
	}
	res, err := c.BeginRegistration(ctx, &issuerv1.BeginRegistrationRequest{
		UserHandle:      userHandle,
		UserName:        email + suffix,
		UserDisplayName: name + suffix,
	})
	if err != nil {
		return "", nil, errIssuer("BeginRegistration", err)
	}
	return res.GetCreationOptionsJson(), res.GetCeremony(), nil
}

// FinishRegistration returns the verified passkey.
func FinishRegistration(ctx context.Context, c issuerv1connect.PasskeyServiceClient, ch account.Challenge, responseJSON string) (account.Passkey, error) {
	ctx, cancel := context.WithTimeout(ctx, issuerDeadline)
	defer cancel()
	res, err := c.FinishRegistration(ctx, &issuerv1.FinishRegistrationRequest{
		Ceremony:     ch.Ceremony,
		UserHandle:   ch.UserHandle,
		ResponseJson: responseJSON,
	})
	if connect.CodeOf(err) == connect.CodeInvalidArgument {
		return account.Passkey{}, ErrRegistrationRefused
	}
	if err != nil {
		return account.Passkey{}, errIssuer("FinishRegistration", err)
	}
	return account.Passkey{
		CredentialID:   res.GetCredentialId(),
		PublicKey:      res.GetPublicKey(),
		SignCount:      res.GetSignCount(),
		AAGUID:         res.GetAaguid(),
		Transports:     res.GetTransports(),
		BackupEligible: res.GetBackupEligible(),
		BackupState:    res.GetBackupState(),
	}, nil
}
