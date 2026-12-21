package repository

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"strconv"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	keyringv1 "konfidence.cloud/api/konfidence/internalapi/keyring/v1"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/api/konfidence/repository/v1alpha1/repositoryv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/broker"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/keyring"
	"konfidence.cloud/controlplane/core/internal/project"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/controlplane/core/internal/request"
	"konfidence.cloud/internal/jobs"
)

const (
	defaultPageSize = 50
	maxPageSize     = 1000

	// nameConstraint is the unique key (project_id, name) of repository.credential.
	nameConstraint  = "credential_project_id_name_key"
	uniqueViolation = "23505"
)

var tokenEnc = base64.RawURLEncoding.Strict()

// Service implements RepositoryService.
type Service struct {
	pool    *db.Pool
	keyring *keyring.Client
	broker  *broker.Broker
	log     *slog.Logger
}

var _ repositoryv1alpha1connect.RepositoryServiceHandler = (*Service)(nil)

// NewService returns the repository service. sqlc owns the name New in this package.
func NewService(pool *db.Pool, kr *keyring.Client, jobBroker *broker.Broker, log *slog.Logger) *Service {
	return &Service{pool: pool, keyring: kr, broker: jobBroker, log: log}
}

func errNotFound() error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "not found")
}

// errInvalid names the field and never echoes a value, because a value may be a secret or a URL.
func errInvalid(field, description string) error {
	bad := &errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: field, Description: description}}}
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "request is invalid", bad)
}

func errPermissionDenied() error {
	return apierror.New(connect.CodePermissionDenied, apiv1alpha1.ApiErrorReason_PERMISSION_DENIED, "the lease does not hold a scan of this repository")
}

func errStale() error {
	return apierror.New(connect.CodeAborted, apiv1alpha1.ApiErrorReason_STALE_ETAG, "the repository changed, read it again")
}

func errNameTaken() error {
	return apierror.New(connect.CodeAlreadyExists, repositoryv1alpha1.RepositoryErrorReason_CREDENTIAL_NAME_TAKEN, "the credential name is taken in the project")
}

func errPageToken() error {
	return errInvalid("page_token", "page token is invalid or belongs to another request")
}

func etagOf(version int64) string { return strconv.FormatInt(version, 10) }

func versionOf(field, etag string) (int64, error) {
	v, err := strconv.ParseInt(etag, 10, 64)
	if err != nil || v < 1 {
		return 0, errInvalid(field, "etag is required")
	}
	return v, nil
}

func scopeOf(organisationID, projectID string) (org, prj uuid.UUID, err error) {
	if org, err = publicid.Parse(publicid.Organisation, organisationID); err != nil {
		return uuid.Nil, uuid.Nil, errInvalid("organisation_id", "organisation_id is invalid")
	}
	if prj, err = publicid.Parse(publicid.Project, projectID); err != nil {
		return uuid.Nil, uuid.Nil, errInvalid("project_id", "project_id is invalid")
	}
	return org, prj, nil
}

// requireProject answers not_found for a project outside the organisation of the path (D-639).
func requireProject(ctx context.Context, r db.Reader, org, prj uuid.UUID) error {
	got, err := project.OrganisationOf(ctx, r, prj)
	if errors.Is(err, project.ErrNotFound) || (err == nil && got != org) {
		return errNotFound()
	}
	return err
}

func repositoryToProto(r Repository, state ScanState) *repositoryv1alpha1.Repository {
	out := &repositoryv1alpha1.Repository{
		ScanState: state,
		Id:        publicid.Format(publicid.Repository, r.ID),
		ProjectId: publicid.Format(publicid.Project, r.ProjectID),
		Url:       r.URL,
		Etag:      etagOf(r.Version),
	}
	if r.CredentialID.Valid {
		out.CredentialId = publicid.Format(publicid.Credential, r.CredentialID.UUID)
	}
	return out
}

func credentialToProto(c credential) *repositoryv1alpha1.Credential {
	return &repositoryv1alpha1.Credential{
		Id:                   publicid.Format(publicid.Credential, c.ID),
		ProjectId:            publicid.Format(publicid.Project, c.ProjectID),
		Name:                 c.Name,
		Kind:                 kindToProto(c.Kind),
		GithubAppId:          c.GithubAppID.Int64,
		GithubInstallationId: c.GithubInstallationID.Int64,
		Etag:                 etagOf(c.Version),
	}
}

func kindToProto(k kind) repositoryv1alpha1.CredentialKind {
	switch k {
	case kindGitHubApp:
		return repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_GITHUB_APP
	case kindToken:
		return repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_PERSONAL_ACCESS_TOKEN
	case kindSSH:
		return repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_SSH_KEY
	}
	return repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_UNSPECIFIED
}

// pageToken is the position after the last row of a page. Bind ties it to the project.
type pageToken struct {
	Key  string    `json:"k"`
	ID   uuid.UUID `json:"i"`
	Bind []byte    `json:"b"`
}

func bindOf(collection string, projectID uuid.UUID) []byte {
	sum := sha256.Sum256([]byte(collection + ":" + projectID.String()))
	return sum[:]
}

func pageSizeOf(requested int32) (int, error) {
	if requested < 0 {
		return 0, errInvalid("page_size", "page_size must not be negative")
	}
	if requested == 0 {
		return defaultPageSize, nil
	}
	return min(int(requested), maxPageSize), nil
}

func decodeToken(tok string, bind []byte) (pageToken, error) {
	var after pageToken
	if tok == "" {
		return after, nil
	}
	raw, err := tokenEnc.DecodeString(tok)
	if err != nil || json.Unmarshal(raw, &after) != nil || subtle.ConstantTimeCompare(after.Bind, bind) != 1 {
		return pageToken{}, errPageToken()
	}
	return after, nil
}

func encodeToken(key string, id uuid.UUID, bind []byte) (string, error) {
	raw, err := json.Marshal(pageToken{Key: key, ID: id, Bind: bind})
	if err != nil {
		return "", fmt.Errorf("repository: encode page token: %w", err)
	}
	return tokenEnc.EncodeToString(raw), nil
}

// ListRepositories lists the repositories of a project ordered by URL, then by ID.
func (s *Service) ListRepositories(ctx context.Context, req *repositoryv1alpha1.ListRepositoriesRequest) (*repositoryv1alpha1.ListRepositoriesResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	size, err := pageSizeOf(req.GetPageSize())
	if err != nil {
		return nil, err
	}
	bind := bindOf("repositories", prj)
	after, err := decodeToken(req.GetPageToken(), bind)
	if err != nil {
		return nil, err
	}
	resp := &repositoryv1alpha1.ListRepositoriesResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		if err := requireProject(ctx, r, org, prj); err != nil {
			return err
		}
		q := New(r)
		rows, err := q.ListRepositories(ctx, ListRepositoriesParams{
			ProjectID: prj, AfterUrl: after.Key, AfterID: after.ID,
			N: int32(size + 1), //nolint:gosec // size is at most maxPageSize
		})
		if err != nil {
			return fmt.Errorf("repository: list: %w", err)
		}
		total, err := q.CountRepositories(ctx, prj)
		if err != nil {
			return fmt.Errorf("repository: count: %w", err)
		}
		resp.TotalSize = int32(total) //nolint:gosec // a project holds far fewer than 2^31 repositories
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1]
			if resp.NextPageToken, err = encodeToken(last.Url, last.ID, bind); err != nil {
				return err
			}
		}
		ids := make([]uuid.UUID, len(rows))
		for i, row := range rows {
			ids[i] = row.ID
		}
		states, err := ScanStates(ctx, r, s.broker, ids)
		if err != nil {
			return err
		}
		for _, row := range rows {
			resp.Repositories = append(resp.Repositories, repositoryToProto(repositoryOf(row.ID, row.ProjectID, row.Url, row.CredentialID, row.CreatedAt, row.Version), states[row.ID]))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// CreateRepository stores the canonical URL once per project and returns the first row for a known URL.
func (s *Service) CreateRepository(ctx context.Context, req *repositoryv1alpha1.CreateRepositoryRequest) (*repositoryv1alpha1.CreateRepositoryResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	canonical, ok := canonicalURL(req.GetRepository().GetUrl())
	if !ok {
		return nil, errInvalid("repository.url", "url must name a repository on github.com")
	}
	credentialID := uuid.NullUUID{}
	if raw := req.GetRepository().GetCredentialId(); raw != "" {
		id, err := publicid.Parse(publicid.Credential, raw)
		if err != nil {
			return nil, errInvalid("repository.credential_id", "credential_id is invalid")
		}
		credentialID = uuid.NullUUID{UUID: id, Valid: true}
	}

	var repo Repository
	var state ScanState
	var created bool
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := requireProject(ctx, tx, org, prj); err != nil {
			return err
		}
		if credentialID.Valid {
			if err := requireCredential(ctx, tx, prj, credentialID.UUID); err != nil {
				return err
			}
		}
		q := New(tx)
		row, err := q.CreateRepository(ctx, CreateRepositoryParams{ProjectID: prj, Url: canonical, CredentialID: credentialID})
		switch {
		case err == nil:
			repo = repositoryOf(row.ID, row.ProjectID, row.Url, row.CredentialID, row.CreatedAt, row.Version)
			created = true
			return nil
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("repository: create: %w", err)
		}
		// A known URL changes nothing, not even the credential (repository spec §6).
		known, err := q.FindRepositoryByURL(ctx, FindRepositoryByURLParams{ProjectID: prj, Url: canonical})
		if err != nil {
			return fmt.Errorf("repository: find by url: %w", err)
		}
		repo = repositoryOf(known.ID, known.ProjectID, known.Url, known.CredentialID, known.CreatedAt, known.Version)
		return nil
	})
	if err == nil {
		state, err = s.stateOf(ctx, repo.ID)
	}
	if err := notFoundOf(err); err != nil {
		return nil, err
	}
	if created {
		s.log.InfoContext(ctx, "repository created",
			"project_id", publicid.Format(publicid.Project, prj),
			"repository_id", publicid.Format(publicid.Repository, repo.ID),
			"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	}
	return &repositoryv1alpha1.CreateRepositoryResponse{Repository: repositoryToProto(repo, state)}, nil
}

// notFoundOf maps the not-found errors of this package to the client error, and passes everything else on.
func notFoundOf(err error) error {
	if errors.Is(err, ErrNotFound) {
		return errNotFound()
	}
	return err
}

// UpdateRepository changes the credential of a repository at the version of its etag.
func (s *Service) UpdateRepository(ctx context.Context, req *repositoryv1alpha1.UpdateRepositoryRequest) (*repositoryv1alpha1.UpdateRepositoryResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	in := req.GetRepository()
	id, err := publicid.Parse(publicid.Repository, in.GetId())
	if err != nil {
		return nil, errNotFound()
	}
	version, err := versionOf("repository.etag", in.GetEtag())
	if err != nil {
		return nil, err
	}
	credentialID := uuid.NullUUID{}
	if raw := in.GetCredentialId(); raw != "" {
		cid, err := publicid.Parse(publicid.Credential, raw)
		if err != nil {
			return nil, errInvalid("repository.credential_id", "credential_id is invalid")
		}
		credentialID = uuid.NullUUID{UUID: cid, Valid: true}
	}

	var updated Repository
	var state ScanState
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := requireProject(ctx, tx, org, prj); err != nil {
			return err
		}
		before, err := FindInProject(ctx, tx, prj, id)
		if err != nil {
			return err
		}
		if credentialID.Valid {
			if err := requireCredential(ctx, tx, prj, credentialID.UUID); err != nil {
				return err
			}
		}
		row, err := New(tx).UpdateRepositoryCredential(ctx, UpdateRepositoryCredentialParams{
			CredentialID: credentialID, ProjectID: prj, ID: id, Version: version,
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return db.ErrStale
		}
		if err != nil {
			return fmt.Errorf("repository: update: %w", err)
		}
		updated = repositoryOf(row.ID, row.ProjectID, row.Url, row.CredentialID, row.CreatedAt, row.Version)
		// A new credential may fix a failing scan, so it scans at once (repository spec §6a).
		if before.CredentialID != updated.CredentialID {
			if err := startScanOf(ctx, tx, s.broker, org, prj, id, jobs.PriorityInteractive); err != nil {
				return err
			}
		}
		state, err = scanStateOf(ctx, tx, s.broker, id)
		return err
	})
	if errors.Is(err, db.ErrStale) {
		return nil, errStale()
	}
	if err := notFoundOf(err); err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "repository updated",
		"project_id", publicid.Format(publicid.Project, prj),
		"repository_id", publicid.Format(publicid.Repository, id),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &repositoryv1alpha1.UpdateRepositoryResponse{Repository: repositoryToProto(updated, state)}, nil
}

// ScanRepository starts a scan at the priority Interactive, or raises the scan that waits (repository spec §6a).
func (s *Service) ScanRepository(ctx context.Context, req *repositoryv1alpha1.ScanRepositoryRequest) (*repositoryv1alpha1.ScanRepositoryResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	id, err := publicid.Parse(publicid.Repository, req.GetRepositoryId())
	if err != nil {
		return nil, errNotFound()
	}
	var repo Repository
	var state ScanState
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := requireProject(ctx, tx, org, prj); err != nil {
			return err
		}
		var err error
		if repo, err = FindInProject(ctx, tx, prj, id); err != nil {
			return err
		}
		if err := startScanOf(ctx, tx, s.broker, org, prj, id, jobs.PriorityInteractive); err != nil {
			return err
		}
		state, err = scanStateOf(ctx, tx, s.broker, id)
		return err
	})
	if err := notFoundOf(err); err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "repository scan requested",
		"project_id", publicid.Format(publicid.Project, prj),
		"repository_id", publicid.Format(publicid.Repository, id),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &repositoryv1alpha1.ScanRepositoryResponse{Repository: repositoryToProto(repo, state)}, nil
}

// stateOf reads the scan state of one repository in a read transaction.
func (s *Service) stateOf(ctx context.Context, id uuid.UUID) (ScanState, error) {
	var st ScanState
	err := s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		var err error
		st, err = scanStateOf(ctx, r, s.broker, id)
		return err
	})
	return st, err
}

func scanStateOf(ctx context.Context, r db.Reader, b *broker.Broker, id uuid.UUID) (ScanState, error) {
	states, err := ScanStates(ctx, r, b, []uuid.UUID{id})
	return states[id], err
}

// ListCredentials lists the metadata of the credentials of a project ordered by name, then by ID.
func (s *Service) ListCredentials(ctx context.Context, req *repositoryv1alpha1.ListCredentialsRequest) (*repositoryv1alpha1.ListCredentialsResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	size, err := pageSizeOf(req.GetPageSize())
	if err != nil {
		return nil, err
	}
	bind := bindOf("credentials", prj)
	after, err := decodeToken(req.GetPageToken(), bind)
	if err != nil {
		return nil, err
	}
	resp := &repositoryv1alpha1.ListCredentialsResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		if err := requireProject(ctx, r, org, prj); err != nil {
			return err
		}
		q := New(r)
		rows, err := q.ListCredentials(ctx, ListCredentialsParams{
			ProjectID: prj, AfterName: after.Key, AfterID: after.ID,
			N: int32(size + 1), //nolint:gosec // size is at most maxPageSize
		})
		if err != nil {
			return fmt.Errorf("repository: list credentials: %w", err)
		}
		total, err := q.CountCredentials(ctx, prj)
		if err != nil {
			return fmt.Errorf("repository: count credentials: %w", err)
		}
		resp.TotalSize = int32(total) //nolint:gosec // a project holds far fewer than 2^31 credentials
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1]
			if resp.NextPageToken, err = encodeToken(last.Name, last.ID, bind); err != nil {
				return err
			}
		}
		for _, row := range rows {
			resp.Credentials = append(resp.Credentials, credentialToProto(credential{
				ID: row.ID, ProjectID: row.ProjectID, Name: row.Name, Kind: row.Kind,
				GithubAppID: row.GithubAppID, GithubInstallationID: row.GithubInstallationID, Version: row.Version,
			}))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// CreateCredential encrypts the secret with the keyring, then stores the ciphertext once per request ID.
func (s *Service) CreateCredential(ctx context.Context, req *repositoryv1alpha1.CreateCredentialRequest) (*repositoryv1alpha1.CreateCredentialResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	requestID, err := uuid.Parse(req.GetRequestId())
	if err != nil {
		return nil, errInvalid("request_id", "request_id must be a UUID")
	}
	in := req.GetCredential()
	k, params, err := credentialKind(in)
	if err != nil {
		return nil, err
	}
	if err := checkSecret(k, req.GetSecret()); err != nil {
		return nil, errInvalid("secret", "secret does not fit the kind of the credential, or is longer than 8 KiB")
	}

	caller := access.CallerFrom(ctx)
	key := request.Key{CallerID: caller.AccountID, Method: repositoryv1alpha1connect.RepositoryServiceCreateCredentialProcedure, RequestID: requestID}
	resp := &repositoryv1alpha1.CreateCredentialResponse{}

	// A retry answers from the stored record, so the keyring sees the secret once (D-917).
	var found bool
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		if err := requireProject(ctx, r, org, prj); err != nil {
			return err
		}
		var err error
		found, err = request.Find(ctx, r, key, req, resp)
		return err
	})
	if err != nil {
		return nil, err
	}
	if found {
		return resp, nil
	}

	// The keyring call stays outside every transaction (core rules).
	id, err := uuid.NewV7()
	if err != nil {
		return nil, fmt.Errorf("repository: credential id: %w", err)
	}
	plaintext := []byte(req.GetSecret())
	sealed, err := s.keyring.Encrypt(ctx, &keyringv1.EncryptRequest{
		Purpose:        keyringv1.KeyPurpose_KEY_PURPOSE_GIT_CREDENTIAL,
		Context:        publicid.Format(publicid.Credential, id),
		Plaintext:      plaintext,
		OrganisationId: publicid.Format(publicid.Organisation, org),
	})
	clear(plaintext)
	if err != nil {
		return nil, err
	}

	var created bool
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		return request.Do(ctx, tx, key, req, resp, func() error {
			params.ID, params.ProjectID, params.Name, params.Kind = id, prj, in.GetName(), k
			params.Ciphertext = sealed.GetCiphertext()
			row, err := New(tx).CreateCredential(ctx, params)
			var pgErr *pgconn.PgError
			if errors.As(err, &pgErr) && pgErr.Code == uniqueViolation && pgErr.ConstraintName == nameConstraint {
				return errNameTaken()
			}
			if err != nil {
				return fmt.Errorf("repository: create credential: %w", err)
			}
			resp.Credential = credentialToProto(credential{
				ID: row.ID, ProjectID: row.ProjectID, Name: row.Name, Kind: row.Kind,
				GithubAppID: row.GithubAppID, GithubInstallationID: row.GithubInstallationID, Version: row.Version,
			})
			created = true
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	if created {
		s.log.InfoContext(ctx, "credential created",
			"project_id", publicid.Format(publicid.Project, prj),
			"credential_id", resp.GetCredential().GetId(),
			"by_account_id", publicid.Format(publicid.Account, caller.AccountID))
	}
	return resp, nil
}

// credentialKind maps the kind and the App IDs of the request to the insert parameters.
// Only a GitHub App carries IDs (repository spec §4).
func credentialKind(c *repositoryv1alpha1.Credential) (kind, CreateCredentialParams, error) {
	var p CreateCredentialParams
	switch c.GetKind() {
	case repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_GITHUB_APP:
		p.GithubAppID = pgtype.Int8{Int64: c.GetGithubAppId(), Valid: true}
		p.GithubInstallationID = pgtype.Int8{Int64: c.GetGithubInstallationId(), Valid: true}
		return kindGitHubApp, p, nil
	case repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_PERSONAL_ACCESS_TOKEN, repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_SSH_KEY:
		if c.GetKind() == repositoryv1alpha1.CredentialKind_CREDENTIAL_KIND_SSH_KEY {
			return kindSSH, p, nil
		}
		return kindToken, p, nil
	}
	return "", p, errInvalid("credential.kind", "kind is required")
}
