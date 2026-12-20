// Package repository owns the Git repositories of a project and the
// credentials that read them. The rules are in SPEC.md.
package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konfidence.cloud/controlplane/core/internal/db"
)

// ErrNotFound reports a repository or credential that does not exist, or one of another project.
var ErrNotFound = errors.New("repository: not found")

type kind = RepositoryCredentialKind

const (
	kindGitHubApp = RepositoryCredentialKindGITHUBAPP
	kindToken     = RepositoryCredentialKindPERSONALACCESSTOKEN
	kindSSH       = RepositoryCredentialKindSSHKEY
)

// Repository is one row of repository.repository.
type Repository struct {
	ID           uuid.UUID
	ProjectID    uuid.UUID
	URL          string
	CredentialID uuid.NullUUID
	CreatedAt    time.Time
	Version      int64
}

// credential is the metadata of one row of repository.credential, never its ciphertext.
type credential struct {
	ID                   uuid.UUID
	ProjectID            uuid.UUID
	Name                 string
	Kind                 kind
	GithubAppID          pgtype.Int8
	GithubInstallationID pgtype.Int8
	Version              int64
}

// FindInProject returns the repository, or ErrNotFound for one of another project (repository spec §6).
func FindInProject(ctx context.Context, q db.Reader, projectID, repositoryID uuid.UUID) (Repository, error) {
	row, err := New(q).FindRepository(ctx, FindRepositoryParams{ProjectID: projectID, ID: repositoryID})
	if errors.Is(err, pgx.ErrNoRows) {
		return Repository{}, ErrNotFound
	}
	if err != nil {
		return Repository{}, fmt.Errorf("repository: find: %w", err)
	}
	return repositoryOf(row.ID, row.ProjectID, row.Url, row.CredentialID, row.CreatedAt, row.Version), nil
}

func repositoryOf(id, projectID uuid.UUID, url string, credentialID uuid.NullUUID, created pgtype.Timestamptz, version int64) Repository {
	return Repository{ID: id, ProjectID: projectID, URL: url, CredentialID: credentialID, CreatedAt: created.Time, Version: version}
}

// requireCredential returns ErrNotFound unless the credential belongs to the project.
func requireCredential(ctx context.Context, q db.Reader, projectID, id uuid.UUID) error {
	_, err := New(q).FindCredential(ctx, FindCredentialParams{ProjectID: projectID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return fmt.Errorf("repository: find credential: %w", err)
	}
	return nil
}
