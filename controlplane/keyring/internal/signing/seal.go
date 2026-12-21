package signing

import (
	"context"
	"crypto/hpke"
	"errors"
	"strings"
	"time"

	connect "connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/timestamppb"

	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	"konfidence.cloud/controlplane/keyring/internal/github"
)

// reasonGitHubRefused is spelled out because no proto enum holds it yet.
const reasonGitHubRefused = "GITHUB_REFUSED"

const (
	maxInfo         = 256
	maxRepositories = 500
	// maxSealedCiphertext is the largest Encrypt result of a Git or registry
	// secret: 8 KiB, the nonce, and the tag.
	maxSealedCiphertext = maxGitSecret + nonceSize + tagSize
)

// SealForWorker decrypts a stored secret and seals it to the key of one job
// (keyring spec §6.5).
func (s *Service) SealForWorker(_ context.Context, req *keyringv1.SealForWorkerRequest) (*keyringv1.SealForWorkerResponse, error) {
	purpose := req.GetPurpose()
	if !sealablePurpose(purpose) ||
		req.GetOrganisationId() == "" || !validScope(req.GetOrganisationId()) ||
		checkSealed(req.GetContext(), req.GetCiphertext(), maxSealedCiphertext) != nil ||
		len(req.GetInfo()) < 1 || len(req.GetInfo()) > maxInfo {
		return nil, invalidRequest()
	}
	pk, err := hpke.MLKEM768X25519().NewPublicKey(req.GetRecipientKey())
	if err != nil {
		return nil, invalidRequest()
	}
	key, err := s.unwrap(purpose, req.GetOrganisationId(), req.GetKey())
	if err != nil {
		return nil, err
	}
	secret, err := open(key, req.GetContext(), req.GetCiphertext())
	if err != nil {
		return nil, err
	}
	sealed, err := sealTo(pk, req.GetInfo(), secret)
	if err != nil {
		return nil, err
	}
	return &keyringv1.SealForWorkerResponse{Sealed: sealed}, nil
}

// SealGitHubAppToken trades the App key for an installation token and seals
// the token to the key of one job (keyring spec §6.6).
func (s *Service) SealGitHubAppToken(ctx context.Context, req *keyringv1.SealGitHubAppTokenRequest) (*keyringv1.SealGitHubAppTokenResponse, error) {
	permission, ok := gitHubPermissionOf[req.GetPermission()]
	if !ok ||
		req.GetOrganisationId() == "" || !validScope(req.GetOrganisationId()) ||
		checkSealed(req.GetContext(), req.GetCiphertext(), maxSealedCiphertext) != nil ||
		req.GetAppId() < 1 || req.GetInstallationId() < 1 ||
		!validRepositories(req.GetRepositories()) ||
		len(req.GetInfo()) < 1 || len(req.GetInfo()) > maxInfo {
		return nil, invalidRequest()
	}
	pk, err := hpke.MLKEM768X25519().NewPublicKey(req.GetRecipientKey())
	if err != nil {
		return nil, invalidRequest()
	}
	key, err := s.unwrap(keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL, req.GetOrganisationId(), req.GetKey())
	if err != nil {
		return nil, err
	}
	appKey, err := open(key, req.GetContext(), req.GetCiphertext())
	if err != nil {
		return nil, err
	}
	token, err := s.github.InstallationToken(ctx, appKey, req.GetAppId(), req.GetInstallationId(), req.GetRepositories(), permission, time.Now())
	switch {
	case errors.Is(err, github.ErrRefused):
		return nil, withReasonText(connect.NewError(connect.CodeFailedPrecondition, "github refused the App, the installation, or a repository"), reasonGitHubRefused)
	case errors.Is(err, github.ErrUnavailable):
		return nil, connect.NewError(connect.CodeUnavailable, "github does not answer")
	case errors.Is(err, github.ErrBadKey):
		return nil, invalidRequest()
	case err != nil:
		return nil, connect.NewError(connect.CodeInternal, "get the installation token")
	}
	sealed, err := sealTo(pk, req.GetInfo(), []byte(token.Value))
	if err != nil {
		return nil, err
	}
	return &keyringv1.SealGitHubAppTokenResponse{Sealed: sealed, ExpiresAt: timestamppb.New(token.ExpiresAt)}, nil
}

var gitHubPermissionOf = map[keyringv1.GitHubPermission]github.Permission{
	keyringv1.GitHubPermission_GIT_HUB_PERMISSION_CONTENTS_READ: github.ContentsRead,
	keyringv1.GitHubPermission_GIT_HUB_PERMISSION_PACKAGES_READ: github.PackagesRead,
}

func sealablePurpose(p keyringv1.KeyPurpose) bool {
	return p == keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL || p == keyringv1.KeyPurpose_KEY_PURPOSE_REGISTRY_CREDENTIAL
}

func validRepositories(names []string) bool {
	if len(names) < 1 || len(names) > maxRepositories {
		return false
	}
	for _, n := range names {
		if n == "" || strings.Contains(n, "/") {
			return false
		}
	}
	return true
}

// sealTo is the base mode of HPKE with the suite of keyring spec §6.5. The
// result is the encapsulated key, then the ciphertext.
func sealTo(pk hpke.PublicKey, info, secret []byte) ([]byte, error) {
	sealed, err := hpke.Seal(pk, hpke.HKDFSHA256(), hpke.AES256GCM(), info, secret)
	if err != nil {
		return nil, connect.NewError(connect.CodeInternal, "seal")
	}
	return sealed, nil
}
