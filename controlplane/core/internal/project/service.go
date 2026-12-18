package project

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
	"strings"
	"unicode/utf8"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/types/known/timestamppb"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	projectv1alpha1 "konfidence.cloud/api/konfidence/project/v1alpha1"
	"konfidence.cloud/api/konfidence/project/v1alpha1/projectv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/listfilter"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/controlplane/core/internal/request"
)

const (
	defaultPageSize = 50
	maxPageSize     = 1000
	maxNameLen      = 100
	maxDescLen      = 500
)

var (
	tokenEnc = base64.RawURLEncoding.Strict()

	// listFields is the filter of ListProjects (project §6).
	listFields = map[string]listfilter.Ops{"text": listfilter.Contains}
)

// Service implements ProjectService.
type Service struct {
	pool *db.Pool
	log  *slog.Logger
}

var _ projectv1alpha1connect.ProjectServiceHandler = (*Service)(nil)

// NewService returns the project service. sqlc owns the name New in this package.
func NewService(pool *db.Pool, log *slog.Logger) *Service {
	return &Service{pool: pool, log: log}
}

func errNotFound() error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "not found")
}

func errInvalid(field, description string) error {
	bad := &errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: field, Description: description}}}
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "request is invalid", bad)
}

func errStale() error {
	return apierror.New(connect.CodeAborted, apiv1alpha1.ApiErrorReason_STALE_ETAG, "the project changed, read it again")
}

func errPageToken() error {
	return errInvalid("page_token", "page token is invalid or belongs to another request")
}

func etagOf(version int64) string { return strconv.FormatInt(version, 10) }

func versionOf(etag string) (int64, error) {
	v, err := strconv.ParseInt(etag, 10, 64)
	if err != nil || v < 1 {
		return 0, errInvalid("project.etag", "etag is required")
	}
	return v, nil
}

func toProto(p Project) *projectv1alpha1.Project {
	return &projectv1alpha1.Project{
		Id:             publicid.Format(publicid.Project, p.ID),
		OrganisationId: publicid.Format(publicid.Organisation, p.OrganisationID),
		Name:           p.Name,
		Description:    p.Description,
		CreateTime:     timestamppb.New(p.CreatedAt),
		Etag:           etagOf(p.Version),
	}
}

func organisationOf(id string) (uuid.UUID, error) {
	org, err := publicid.Parse(publicid.Organisation, id)
	if err != nil {
		return uuid.Nil, errInvalid("organisation_id", "organisation_id is invalid")
	}
	return org, nil
}

func projectIDOf(field, id string) (uuid.UUID, error) {
	p, err := publicid.Parse(publicid.Project, id)
	if err != nil {
		return uuid.Nil, errInvalid(field, "project id is invalid")
	}
	return p, nil
}

func checkName(name string) error {
	if n := utf8.RuneCountInString(name); n < 1 || n > maxNameLen || strings.TrimSpace(name) == "" {
		return errInvalid("project.name", "name must hold 1 to 100 characters, not only spaces")
	}
	return nil
}

func checkDescription(d string) error {
	if utf8.RuneCountInString(d) > maxDescLen {
		return errInvalid("project.description", "description must hold at most 500 characters")
	}
	return nil
}

// pageToken is the position after the last row of a page. Bind ties it to the
// request that made it, so another filter cannot reuse it (listfilter §5).
type pageToken struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
	Bind []byte    `json:"b"`
}

func bindOf(organisationID uuid.UUID, filter string) []byte {
	h := sha256.New()
	for _, part := range []string{organisationID.String(), filter} {
		_, _ = fmt.Fprintf(h, "%d:%s", len(part), part) // a hash never fails a write
	}
	return h.Sum(nil)
}

func fromRow(id, org uuid.UUID, name, desc string, created pgtype.Timestamptz, version int64) Project {
	return Project{ID: id, OrganisationID: org, Name: name, Description: desc, CreatedAt: created.Time, Version: version}
}

// ListProjects lists the projects that the caller reads, ordered by name, then by ID.
func (s *Service) ListProjects(ctx context.Context, req *projectv1alpha1.ListProjectsRequest) (*projectv1alpha1.ListProjectsResponse, error) {
	org, err := organisationOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	size := int(req.GetPageSize())
	if size < 0 {
		return nil, errInvalid("page_size", "page_size must not be negative")
	}
	if size == 0 {
		size = defaultPageSize
	}
	size = min(size, maxPageSize)

	f, err := listfilter.Parse(req.GetFilter(), listFields)
	if err != nil {
		return nil, err
	}
	bind := bindOf(org, req.GetFilter())
	var after pageToken
	if tok := req.GetPageToken(); tok != "" {
		raw, err := tokenEnc.DecodeString(tok)
		if err != nil || json.Unmarshal(raw, &after) != nil || subtle.ConstantTimeCompare(after.Bind, bind) != 1 {
			return nil, errPageToken()
		}
	}
	patterns := f.Patterns("text")
	if patterns == nil {
		patterns = []string{} // an empty array matches every row, a nil one is NULL
	}

	caller := access.CallerFrom(ctx)
	resp := &projectv1alpha1.ListProjectsResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		read, err := readableBy(ctx, r, caller.AccountID, org)
		if err != nil {
			return err
		}
		q := New(r)
		rows, err := q.ListProjects(ctx, ListProjectsParams{
			OrganisationID: org,
			AllProjects:    read.all,
			ProjectIds:     read.ids,
			TextPatterns:   patterns,
			AfterName:      after.Name,
			AfterID:        after.ID,
			N:              int32(size + 1), //nolint:gosec // size is at most maxPageSize
		})
		if err != nil {
			return fmt.Errorf("project: list: %w", err)
		}
		total, err := q.CountProjects(ctx, CountProjectsParams{OrganisationID: org, AllProjects: read.all, ProjectIds: read.ids, TextPatterns: patterns})
		if err != nil {
			return fmt.Errorf("project: count: %w", err)
		}
		resp.TotalSize = int32(total) //nolint:gosec // an organisation holds far fewer than 2^31 projects
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1]
			raw, err := json.Marshal(pageToken{Name: last.Name, ID: last.ID, Bind: bind})
			if err != nil {
				return fmt.Errorf("project: encode page token: %w", err)
			}
			resp.NextPageToken = tokenEnc.EncodeToString(raw)
		}
		for _, row := range rows {
			resp.Projects = append(resp.Projects, toProto(fromRow(row.ID, row.OrganisationID, row.Name, row.Description, row.CreatedAt, row.Version)))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// GetProject returns one readable project.
func (s *Service) GetProject(ctx context.Context, req *projectv1alpha1.GetProjectRequest) (*projectv1alpha1.GetProjectResponse, error) {
	org, err := organisationOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	id, err := projectIDOf("project_id", req.GetProjectId())
	if err != nil {
		return nil, err
	}
	var p Project
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		var err error
		p, err = Find(ctx, r, org, id)
		return err
	})
	if errors.Is(err, ErrNotFound) {
		return nil, errNotFound()
	}
	if err != nil {
		return nil, err
	}
	return &projectv1alpha1.GetProjectResponse{Project: toProto(p)}, nil
}

// CreateProject creates a project once per request ID.
func (s *Service) CreateProject(ctx context.Context, req *projectv1alpha1.CreateProjectRequest) (*projectv1alpha1.CreateProjectResponse, error) {
	org, err := organisationOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	requestID, err := uuid.Parse(req.GetRequestId())
	if err != nil {
		return nil, errInvalid("request_id", "request_id must be a UUID")
	}
	if err := checkName(req.GetProject().GetName()); err != nil {
		return nil, err
	}
	if err := checkDescription(req.GetProject().GetDescription()); err != nil {
		return nil, err
	}

	caller := access.CallerFrom(ctx)
	resp := &projectv1alpha1.CreateProjectResponse{}
	var created bool
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		key := request.Key{CallerID: caller.AccountID, Method: projectv1alpha1connect.ProjectServiceCreateProjectProcedure, RequestID: requestID}
		return request.Do(ctx, tx, key, req, resp, func() error {
			row, err := New(tx).CreateProject(ctx, CreateProjectParams{
				OrganisationID: org,
				Name:           req.GetProject().GetName(),
				Description:    req.GetProject().GetDescription(),
			})
			if err != nil {
				return fmt.Errorf("project: create: %w", err)
			}
			resp.Project = toProto(fromRow(row.ID, row.OrganisationID, row.Name, row.Description, row.CreatedAt, row.Version))
			created = true
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	if created {
		s.log.InfoContext(ctx, "project created",
			"organisation_id", resp.GetProject().GetOrganisationId(),
			"project_id", resp.GetProject().GetId(),
			"by_account_id", publicid.Format(publicid.Account, caller.AccountID))
	}
	return resp, nil
}

// UpdateProject changes the masked fields of the project at the version of its etag.
func (s *Service) UpdateProject(ctx context.Context, req *projectv1alpha1.UpdateProjectRequest) (*projectv1alpha1.UpdateProjectResponse, error) {
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, errInvalid("update_mask", "update_mask must name at least one field")
	}
	for _, p := range paths {
		if p != "name" && p != "description" {
			return nil, errInvalid("update_mask", `update_mask accepts only "name" and "description"`)
		}
	}
	in := req.GetProject()
	org, err := publicid.Parse(publicid.Organisation, in.GetOrganisationId())
	if err != nil {
		return nil, errNotFound()
	}
	id, err := projectIDOf("project.id", in.GetId())
	if err != nil {
		return nil, err
	}
	version, err := versionOf(in.GetEtag())
	if err != nil {
		return nil, err
	}
	args := UpdateProjectParams{OrganisationID: org, ID: id, Version: version}
	if slices.Contains(paths, "name") {
		if err := checkName(in.GetName()); err != nil {
			return nil, err
		}
		args.Name = pgtype.Text{String: in.GetName(), Valid: true}
	}
	if slices.Contains(paths, "description") {
		if err := checkDescription(in.GetDescription()); err != nil {
			return nil, err
		}
		args.Description = pgtype.Text{String: in.GetDescription(), Valid: true}
	}

	var updated Project
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if _, err := Find(ctx, tx, org, id); err != nil {
			return err
		}
		row, err := New(tx).UpdateProject(ctx, args)
		if errors.Is(err, pgx.ErrNoRows) {
			return db.ErrStale
		}
		if err != nil {
			return fmt.Errorf("project: update: %w", err)
		}
		updated = fromRow(row.ID, row.OrganisationID, row.Name, row.Description, row.CreatedAt, row.Version)
		return nil
	})
	switch {
	case errors.Is(err, ErrNotFound):
		return nil, errNotFound()
	case errors.Is(err, db.ErrStale):
		return nil, errStale()
	case err != nil:
		return nil, err
	}
	s.log.InfoContext(ctx, "project updated",
		"organisation_id", in.GetOrganisationId(),
		"project_id", in.GetId(),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &projectv1alpha1.UpdateProjectResponse{Project: toProto(updated)}, nil
}

// GetLandingProject returns the last project while the caller reads it, else
// the first readable one. It writes nothing (project §9).
func (s *Service) GetLandingProject(ctx context.Context, req *projectv1alpha1.GetLandingProjectRequest) (*projectv1alpha1.GetLandingProjectResponse, error) {
	org, err := organisationOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	caller := access.CallerFrom(ctx)
	resp := &projectv1alpha1.GetLandingProjectResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		read, err := readableBy(ctx, r, caller.AccountID, org)
		if err != nil {
			return err
		}
		q := New(r)
		last, err := q.FindLastProject(ctx, FindLastProjectParams{AccountID: caller.AccountID, OrganisationID: org})
		switch {
		case err == nil:
			if read.has(last.ID) {
				resp.Project = toProto(fromRow(last.ID, last.OrganisationID, last.Name, last.Description, last.CreatedAt, last.Version))
				return nil
			}
		case !errors.Is(err, pgx.ErrNoRows):
			return fmt.Errorf("project: find last: %w", err)
		}
		rows, err := q.ListProjects(ctx, ListProjectsParams{
			OrganisationID: org,
			AllProjects:    read.all,
			ProjectIds:     read.ids,
			TextPatterns:   []string{},
			N:              1,
		})
		if err != nil {
			return fmt.Errorf("project: list first: %w", err)
		}
		if len(rows) > 0 {
			row := rows[0]
			resp.Project = toProto(fromRow(row.ID, row.OrganisationID, row.Name, row.Description, row.CreatedAt, row.Version))
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// MarkProjectVisited stores the project as the last project of the caller.
func (s *Service) MarkProjectVisited(ctx context.Context, req *projectv1alpha1.MarkProjectVisitedRequest) (*projectv1alpha1.MarkProjectVisitedResponse, error) {
	org, err := organisationOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	id, err := projectIDOf("project_id", req.GetProjectId())
	if err != nil {
		return nil, err
	}
	caller := access.CallerFrom(ctx)
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		n, err := New(tx).MarkProjectVisited(ctx, MarkProjectVisitedParams{AccountID: caller.AccountID, ProjectID: id, OrganisationID: org})
		if err != nil {
			return fmt.Errorf("project: mark visited: %w", err)
		}
		if n == 0 {
			return ErrNotFound
		}
		return nil
	})
	if errors.Is(err, ErrNotFound) {
		return nil, errNotFound()
	}
	if err != nil {
		return nil, err
	}
	return &projectv1alpha1.MarkProjectVisitedResponse{}, nil
}
