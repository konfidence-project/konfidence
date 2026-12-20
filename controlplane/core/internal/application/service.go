package application

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"regexp"
	"slices"
	"strconv"
	"unicode/utf8"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/timestamppb"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	"konfidence.cloud/api/konfidence/application/v1alpha1/applicationv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/landscape"
	"konfidence.cloud/controlplane/core/internal/project"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/controlplane/core/internal/repository"
	"konfidence.cloud/controlplane/core/internal/request"
)

const (
	defaultPageSize = 50
	maxPageSize     = 1000
	maxDescLen      = 500

	uniqueViolation = "23505"
	checkViolation  = "23514"
)

var (
	tokenEnc = base64.RawURLEncoding.Strict()
	nameRE   = regexp.MustCompile(`^[a-z][a-z0-9-]{0,62}$`)
)

// Service implements ApplicationService.
type Service struct {
	pool *db.Pool
	log  *slog.Logger
}

var _ applicationv1alpha1connect.ApplicationServiceHandler = (*Service)(nil)

// NewService returns the application service. sqlc owns the name New in this package.
func NewService(pool *db.Pool, log *slog.Logger) *Service {
	return &Service{pool: pool, log: log}
}

func errNotFound() error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "not found")
}

// errInvalid names the field and the rule, and never echoes a value, because a
// value may be a name, a path, or a ref that the log and the client must not repeat.
func errInvalid(field, description string) error {
	bad := &errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: field, Description: description}}}
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "request is invalid", bad)
}

func errStale() error {
	return apierror.New(connect.CodeAborted, apiv1alpha1.ApiErrorReason_STALE_ETAG, "the application changed, read it again")
}

func errNameTaken() error {
	return apierror.New(connect.CodeAlreadyExists, applicationv1alpha1.ApplicationErrorReason_APPLICATION_NAME_TAKEN, "the name is taken in the project")
}

// clientError maps the not-found and stale errors of this package and of the
// capabilities it reads to the client errors, and passes everything else on.
func clientError(err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, ErrNotFound), errors.Is(err, repository.ErrNotFound), errors.Is(err, landscape.ErrNotFound), errors.Is(err, project.ErrNotFound):
		return errNotFound()
	case errors.Is(err, db.ErrStale):
		return errStale()
	}
	return err
}

func isPgError(err error, code string) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == code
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

func requestIDOf(id string) (uuid.UUID, error) {
	r, err := uuid.Parse(id)
	if err != nil {
		return uuid.Nil, errInvalid("request_id", "request_id must be a UUID")
	}
	return r, nil
}

// requireProject answers not_found for a project outside the organisation of the path (D-639).
func requireProject(ctx context.Context, r db.Reader, org, prj uuid.UUID) error {
	got, err := project.OrganisationOf(ctx, r, prj)
	if errors.Is(err, project.ErrNotFound) || (err == nil && got != org) {
		return ErrNotFound
	}
	return err
}

// pageToken is the position after the last row of a page. Bind ties it to its
// list, so another list cannot reuse it.
type pageToken struct {
	Key  string    `json:"k"`
	ID   uuid.UUID `json:"i"`
	Bind []byte    `json:"b"`
}

func bindOf(parts ...string) []byte {
	h := sha256.New()
	for _, part := range parts {
		_, _ = fmt.Fprintf(h, "%d:%s", len(part), part) // a hash never fails a write
	}
	return h.Sum(nil)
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
		return pageToken{}, errInvalid("page_token", "page token is invalid or belongs to another request")
	}
	return after, nil
}

func encodeToken(key string, id uuid.UUID, bind []byte) (string, error) {
	raw, err := json.Marshal(pageToken{Key: key, ID: id, Bind: bind})
	if err != nil {
		return "", fmt.Errorf("application: encode page token: %w", err)
	}
	return tokenEnc.EncodeToString(raw), nil
}

func checkName(name string) error {
	if !nameRE.MatchString(name) {
		return errInvalid("application.name", "name must hold 1 to 63 characters of a-z, 0-9, and -, and start with a letter")
	}
	return nil
}

func checkDescription(description string) error {
	if utf8.RuneCountInString(description) > maxDescLen {
		return errInvalid("application.description", "description must hold at most 500 characters")
	}
	return nil
}

// load returns the application with its sources and graph.
func load(ctx context.Context, r db.Reader, app Application) (*applicationv1alpha1.Application, error) {
	sources, err := Sources(ctx, r, app.ID)
	if err != nil {
		return nil, err
	}
	graph, err := readGraph(ctx, r, app.ID)
	if err != nil {
		return nil, err
	}
	out := &applicationv1alpha1.Application{
		Id:          publicid.Format(publicid.Application, app.ID),
		ProjectId:   publicid.Format(publicid.Project, app.ProjectID),
		Name:        app.Name,
		Description: app.Description,
		Graph:       graphToProto(graph),
		CreateTime:  timestamppb.New(app.CreatedAt),
		Etag:        etagOf(app.Version),
	}
	for _, s := range sources {
		out.Sources = append(out.Sources, sourceToProto(s))
	}
	return out, nil
}

func (s *Service) logChange(ctx context.Context, message string, prj, app uuid.UUID) {
	attrs := []any{"project_id", publicid.Format(publicid.Project, prj)}
	if app != uuid.Nil {
		attrs = append(attrs, "application_id", publicid.Format(publicid.Application, app))
	}
	attrs = append(attrs, "by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	s.log.InfoContext(ctx, message, attrs...)
}

// ListApplications lists the applications of a project ordered by name, and returns the draft of the caller.
func (s *Service) ListApplications(ctx context.Context, req *applicationv1alpha1.ListApplicationsRequest) (*applicationv1alpha1.ListApplicationsResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	size, err := pageSizeOf(req.GetPageSize())
	if err != nil {
		return nil, err
	}
	bind := bindOf("applications", prj.String())
	after, err := decodeToken(req.GetPageToken(), bind)
	if err != nil {
		return nil, err
	}
	accountID := access.CallerFrom(ctx).AccountID

	resp := &applicationv1alpha1.ListApplicationsResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		if err := requireProject(ctx, r, org, prj); err != nil {
			return err
		}
		q := New(r)
		rows, err := q.ListApplications(ctx, ListApplicationsParams{
			ProjectID: prj, AfterName: after.Key, AfterID: after.ID,
			N: int32(size + 1), //nolint:gosec // size is at most maxPageSize
		})
		if err != nil {
			return fmt.Errorf("application: list: %w", err)
		}
		total, err := q.CountApplications(ctx, prj)
		if err != nil {
			return fmt.Errorf("application: count: %w", err)
		}
		resp.TotalSize = int32(total) //nolint:gosec // a project holds far fewer than 2^31 applications
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1]
			if resp.NextPageToken, err = encodeToken(last.Name, last.ID, bind); err != nil {
				return err
			}
		}
		for _, row := range rows {
			item, err := load(ctx, r, applicationOf(row.ID, row.ProjectID, row.Name, row.Description, row.CreatedAt, row.Version))
			if err != nil {
				return err
			}
			resp.Applications = append(resp.Applications, item)
		}
		resp.Draft, err = readDraft(ctx, r, prj, accountID)
		return err
	})
	if err := clientError(err); err != nil {
		return nil, err
	}
	return resp, nil
}

// GetApplication returns one application of the project with its sources and graph.
func (s *Service) GetApplication(ctx context.Context, req *applicationv1alpha1.GetApplicationRequest) (*applicationv1alpha1.GetApplicationResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	id, err := publicid.Parse(publicid.Application, req.GetApplicationId())
	if err != nil {
		return nil, errNotFound()
	}
	resp := &applicationv1alpha1.GetApplicationResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		if err := requireProject(ctx, r, org, prj); err != nil {
			return err
		}
		app, err := Find(ctx, r, prj, id)
		if err != nil {
			return err
		}
		resp.Application, err = load(ctx, r, app)
		return err
	})
	if err := clientError(err); err != nil {
		return nil, err
	}
	return resp, nil
}

// CreateApplication validates the whole request first. Then, in one
// transaction and once per request ID, it writes the application, its sources,
// its rings, and its edges, and deletes the draft of the caller (D-836).
func (s *Service) CreateApplication(ctx context.Context, req *applicationv1alpha1.CreateApplicationRequest) (*applicationv1alpha1.CreateApplicationResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	requestID, err := requestIDOf(req.GetRequestId())
	if err != nil {
		return nil, err
	}
	in := req.GetApplication()
	if err := checkName(in.GetName()); err != nil {
		return nil, err
	}
	if err := checkDescription(in.GetDescription()); err != nil {
		return nil, err
	}
	sources, err := sourcesFromProto("application.sources", in.GetSources())
	if err != nil {
		return nil, err
	}
	graph, err := graphFromProto("application.graph", in.GetGraph())
	if err != nil {
		return nil, err
	}

	caller := access.CallerFrom(ctx)
	resp := &applicationv1alpha1.CreateApplicationResponse{}
	var created uuid.UUID
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		key := request.Key{CallerID: caller.AccountID, Method: applicationv1alpha1connect.ApplicationServiceCreateApplicationProcedure, RequestID: requestID}
		return request.Do(ctx, tx, key, req, resp, func() error {
			if err := requireProject(ctx, tx, org, prj); err != nil {
				return err
			}
			if err := checkRepositories(ctx, tx, prj, sources); err != nil {
				return err
			}
			if err := checkTargets(ctx, tx, org, graph); err != nil {
				return err
			}
			q := New(tx)
			row, err := q.CreateApplication(ctx, CreateApplicationParams{ProjectID: prj, Name: in.GetName(), Description: in.GetDescription()})
			if isPgError(err, uniqueViolation) {
				return errNameTaken()
			}
			if err != nil {
				return fmt.Errorf("application: create: %w", err)
			}
			if err := writeSources(ctx, q, row.ID, sources); err != nil {
				return err
			}
			if err := writeGraph(ctx, q, row.ID, graph); err != nil {
				return err
			}
			if err := q.DeleteDraft(ctx, DeleteDraftParams{ProjectID: prj, AccountID: caller.AccountID}); err != nil {
				return fmt.Errorf("application: delete draft: %w", err)
			}
			resp.Application, err = load(ctx, tx, applicationOf(row.ID, row.ProjectID, row.Name, row.Description, row.CreatedAt, row.Version))
			created = row.ID
			return err
		})
	})
	if err := clientError(err); err != nil {
		return nil, err
	}
	if created != uuid.Nil {
		s.logChange(ctx, "application created", prj, created)
	}
	return resp, nil
}

// UpdateApplication changes the name or the description at the version of the etag.
func (s *Service) UpdateApplication(ctx context.Context, req *applicationv1alpha1.UpdateApplicationRequest) (*applicationv1alpha1.UpdateApplicationResponse, error) {
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, errInvalid("update_mask", "update_mask must name name or description")
	}
	for _, p := range paths {
		if p != "name" && p != "description" {
			return nil, errInvalid("update_mask", `update_mask accepts only "name" and "description"`)
		}
	}
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	in := req.GetApplication()
	id, err := publicid.Parse(publicid.Application, in.GetId())
	if err != nil {
		return nil, errNotFound()
	}
	version, err := versionOf("application.etag", in.GetEtag())
	if err != nil {
		return nil, err
	}
	params := UpdateApplicationParams{ProjectID: prj, ID: id, Version: version}
	if slices.Contains(paths, "name") {
		if err := checkName(in.GetName()); err != nil {
			return nil, err
		}
		params.Name = pgtype.Text{String: in.GetName(), Valid: true}
	}
	if slices.Contains(paths, "description") {
		if err := checkDescription(in.GetDescription()); err != nil {
			return nil, err
		}
		params.Description = pgtype.Text{String: in.GetDescription(), Valid: true}
	}

	resp := &applicationv1alpha1.UpdateApplicationResponse{}
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := requireProject(ctx, tx, org, prj); err != nil {
			return err
		}
		if _, err := Find(ctx, tx, prj, id); err != nil {
			return err
		}
		row, err := New(tx).UpdateApplication(ctx, params)
		if errors.Is(err, pgx.ErrNoRows) {
			return db.ErrStale
		}
		if isPgError(err, uniqueViolation) {
			return errNameTaken()
		}
		if err != nil {
			return fmt.Errorf("application: update: %w", err)
		}
		resp.Application, err = load(ctx, tx, applicationOf(row.ID, row.ProjectID, row.Name, row.Description, row.CreatedAt, row.Version))
		return err
	})
	if err := clientError(err); err != nil {
		return nil, err
	}
	s.logChange(ctx, "application updated", prj, id)
	return resp, nil
}
