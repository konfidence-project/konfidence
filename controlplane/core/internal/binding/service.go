package binding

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

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/genproto/googleapis/rpc/errdetails"

	accessv1alpha1 "konfidence.cloud/api/konfidence/access/v1alpha1"
	"konfidence.cloud/api/konfidence/access/v1alpha1/accessv1alpha1connect"
	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/account"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/listfilter"
	"konfidence.cloud/controlplane/core/internal/organisation"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/controlplane/core/internal/request"
)

const (
	defaultPageSize = 50
	maxPageSize     = 1000
	roleBind        = "role.bind"
)

var (
	tokenEnc = base64.RawURLEncoding.Strict()

	// listFields are the fields of the filter of ListBindings (binding §6).
	listFields = map[string]listfilter.Ops{"text": listfilter.Contains, "role": listfilter.Equal}
)

// Service implements BindingService.
type Service struct {
	pool *db.Pool
	log  *slog.Logger
}

var _ accessv1alpha1connect.BindingServiceHandler = (*Service)(nil)

// NewService returns the binding service. sqlc owns the name New in this package.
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
	return apierror.New(connect.CodeAborted, apiv1alpha1.ApiErrorReason_STALE_ETAG, "the binding changed, read it again")
}

// reasonOf maps the errors of the write functions to the refusals of binding §6.1.
// Any other error passes on unchanged.
func reasonOf(err error) error {
	switch {
	case errors.Is(err, ErrNotAMember):
		return apierror.New(connect.CodeFailedPrecondition, accessv1alpha1.AccessErrorReason_NOT_A_MEMBER, "the person is no member of the organisation")
	case errors.Is(err, ErrExists):
		return apierror.New(connect.CodeAlreadyExists, accessv1alpha1.AccessErrorReason_BINDING_EXISTS, "the person holds a binding on that scope")
	case errors.Is(err, ErrAdministratorOnProject):
		return errAdministratorOnProject()
	case errors.Is(err, ErrLastAdministrator):
		return apierror.New(connect.CodeFailedPrecondition, accessv1alpha1.AccessErrorReason_LAST_ADMINISTRATOR, "the organisation needs one administrator")
	case errors.Is(err, db.ErrStale):
		return errStale()
	case errors.Is(err, organisation.ErrNotFound):
		return errNotFound()
	}
	return err
}

func errAdministratorOnProject() error {
	return apierror.New(connect.CodeInvalidArgument, accessv1alpha1.AccessErrorReason_ADMINISTRATOR_ON_PROJECT, "administrator exists only on the organisation")
}

func etagOf(version int64) string { return strconv.FormatInt(version, 10) }

// versionOf reads an etag. An empty etag means version 0 only where the caller allows it.
func versionOf(etag string) (int64, error) {
	v, err := strconv.ParseInt(etag, 10, 64)
	if err != nil || v < 1 {
		return 0, errInvalid("etag", "etag is invalid")
	}
	return v, nil
}

// scopeOf reads the organisation and the optional project of a request. An ID
// that cannot name a row answers not_found, like one that names nothing.
func scopeOf(organisationID, projectID string) (access.Scope, error) {
	var s access.Scope
	var err error
	if s.OrganisationID, err = publicid.Parse(publicid.Organisation, organisationID); err != nil {
		return s, errNotFound()
	}
	if projectID != "" {
		if s.ProjectID, err = publicid.Parse(publicid.Project, projectID); err != nil {
			return s, errNotFound()
		}
	}
	return s, nil
}

func nullProject(id uuid.UUID) uuid.NullUUID { return uuid.NullUUID{UUID: id, Valid: id != uuid.Nil} }

// toProto builds the Binding message. Name and email come from the account.
func toProto(b Binding, name, email string, inherited bool) *accessv1alpha1.Binding {
	out := &accessv1alpha1.Binding{
		Id:             publicid.Format(publicid.Binding, b.ID),
		AccountId:      publicid.Format(publicid.Account, b.AccountID),
		Name:           name,
		Email:          email,
		Role:           b.Role.Proto(),
		OrganisationId: publicid.Format(publicid.Organisation, b.OrganisationID),
		Etag:           etagOf(b.Version),
		Inherited:      inherited,
	}
	if b.ProjectID.Valid {
		out.ProjectId = publicid.Format(publicid.Project, b.ProjectID.UUID)
	}
	return out
}

// mayAddOnProject applies the switch of D-784 and D-812. A caller with
// role.bind on the organisation passes. Any other caller needs the switch.
func (s *Service) mayAddOnProject(ctx context.Context, organisationID uuid.UUID) error {
	err := access.Allowed(ctx, roleBind, access.Scope{OrganisationID: organisationID})
	if err == nil {
		return nil
	}
	if connect.CodeOf(err) != connect.CodePermissionDenied {
		return err
	}
	var on bool
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		settings, err := organisation.FindSettings(ctx, r, organisationID)
		on = settings.ProjectOwnersInvite
		return err
	})
	if err != nil {
		return reasonOf(fmt.Errorf("binding: read organisation settings: %w", err))
	}
	if !on {
		return apierror.New(connect.CodePermissionDenied, accessv1alpha1.AccessErrorReason_PROJECT_OWNERS_MAY_NOT_ADD, "project owners may not add people to a project")
	}
	return nil
}

// authorise runs the checks of binding §6 in their order, for a change from
// `from` to `to` on the scope. An empty role stands for none: a grant has no
// old role, a removal no new one. The checks read committed state before the
// transaction of the write starts, so two parallel removals both pass them
// and the lock of the organisation decides.
func (s *Service) authorise(ctx context.Context, scope access.Scope, from, to Role) error {
	if err := access.Allowed(ctx, roleBind, scope); err != nil {
		return err
	}
	if to == access.Administrator && scope.ProjectID != uuid.Nil {
		return errAdministratorOnProject()
	}
	if scope.ProjectID != uuid.Nil {
		if err := s.mayAddOnProject(ctx, scope.OrganisationID); err != nil {
			return err
		}
	}
	for _, r := range []Role{from, to} {
		if r == "" {
			continue
		}
		if err := access.Holds(ctx, scope, r); err != nil {
			return err
		}
	}
	if from == access.Administrator || to == access.Administrator {
		return access.RequireSudo(ctx)
	}
	return nil
}

// stored reads the binding of a change or a removal. The path decides its
// scope: a binding of another organisation, or of another project than the
// path names, is not found. An inherited entry has no project, so it belongs
// to the organisation paths (D-812).
func (s *Service) stored(ctx context.Context, id uuid.UUID, path access.Scope) (Binding, error) {
	var b Binding
	err := s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		row, err := New(r).FindBinding(ctx, id)
		if err != nil {
			return err
		}
		b = toBinding(row.ID, row.AccountID, row.OrganisationID, row.ProjectID, row.Role, row.Version)
		return nil
	})
	if errors.Is(err, pgx.ErrNoRows) {
		return Binding{}, errNotFound()
	}
	if err != nil {
		return Binding{}, fmt.Errorf("binding: find: %w", err)
	}
	if b.OrganisationID != path.OrganisationID || b.ProjectID != nullProject(path.ProjectID) {
		return Binding{}, errNotFound()
	}
	return b, nil
}

func scopeOfBinding(b Binding) access.Scope {
	return access.Scope{OrganisationID: b.OrganisationID, ProjectID: b.ProjectID.UUID}
}

// CreateBinding grants a role on the organisation or on one project.
func (s *Service) CreateBinding(ctx context.Context, req *accessv1alpha1.CreateBindingRequest) (*accessv1alpha1.CreateBindingResponse, error) {
	scope, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	accountID, err := publicid.Parse(publicid.Account, req.GetBinding().GetAccountId())
	if err != nil {
		return nil, errInvalid("binding.account_id", "account_id is invalid")
	}
	role := access.RoleFromProto(req.GetBinding().GetRole())
	if role == "" {
		return nil, errInvalid("binding.role", "role is required")
	}
	requestID, err := uuid.Parse(req.GetRequestId())
	if err != nil {
		return nil, errInvalid("request_id", "request_id must be a UUID")
	}
	if err := s.authorise(ctx, scope, "", role); err != nil {
		return nil, err
	}

	caller := access.CallerFrom(ctx)
	resp := &accessv1alpha1.CreateBindingResponse{}
	var created bool
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := organisation.Lock(ctx, tx, scope.OrganisationID); err != nil {
			return err
		}
		key := request.Key{CallerID: caller.AccountID, Method: accessv1alpha1connect.BindingServiceCreateBindingProcedure, RequestID: requestID}
		return request.Do(ctx, tx, key, req, resp, func() error {
			b, err := Create(ctx, tx, Binding{AccountID: accountID, OrganisationID: scope.OrganisationID, ProjectID: nullProject(scope.ProjectID), Role: role})
			if err != nil {
				return err
			}
			m, err := account.FindMembership(ctx, tx, accountID, scope.OrganisationID)
			if err != nil {
				return fmt.Errorf("binding: find member: %w", err)
			}
			resp.Binding = toProto(b, m.Name, m.Email, false)
			created = true
			return nil
		})
	})
	if err != nil {
		return nil, reasonOf(err)
	}
	if created {
		s.log.InfoContext(ctx, "binding created",
			"binding_id", resp.GetBinding().GetId(),
			"account_id", resp.GetBinding().GetAccountId(),
			"organisation_id", resp.GetBinding().GetOrganisationId(),
			"project_id", resp.GetBinding().GetProjectId(),
			"role", string(role),
			"by_account_id", publicid.Format(publicid.Account, caller.AccountID))
	}
	return resp, nil
}

// UpdateBinding changes the role of one binding.
func (s *Service) UpdateBinding(ctx context.Context, req *accessv1alpha1.UpdateBindingRequest) (*accessv1alpha1.UpdateBindingResponse, error) {
	path, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	if paths := req.GetUpdateMask().GetPaths(); len(paths) != 1 || paths[0] != "role" {
		return nil, errInvalid("update_mask", `update_mask must be exactly ["role"]`)
	}
	id, err := publicid.Parse(publicid.Binding, req.GetBinding().GetId())
	if err != nil {
		return nil, errNotFound()
	}
	role := access.RoleFromProto(req.GetBinding().GetRole())
	if role == "" {
		return nil, errInvalid("binding.role", "role is required")
	}
	version, err := versionOf(req.GetBinding().GetEtag())
	if err != nil {
		return nil, errInvalid("binding.etag", "etag is required")
	}
	old, err := s.stored(ctx, id, path)
	if err != nil {
		return nil, err
	}
	if err := s.authorise(ctx, scopeOfBinding(old), old.Role, role); err != nil {
		return nil, err
	}

	var changed Binding
	var m account.Member
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := organisation.Lock(ctx, tx, old.OrganisationID); err != nil {
			return err
		}
		var err error
		if changed, err = ChangeRole(ctx, tx, id, version, role); err != nil {
			return err
		}
		if m, err = account.FindMembership(ctx, tx, changed.AccountID, changed.OrganisationID); err != nil {
			return fmt.Errorf("binding: find member: %w", err)
		}
		return nil
	})
	if err != nil {
		return nil, reasonOf(err)
	}
	s.log.InfoContext(ctx, "binding changed",
		"binding_id", req.GetBinding().GetId(),
		"organisation_id", req.GetOrganisationId(),
		"project_id", req.GetProjectId(),
		"old_role", string(old.Role),
		"role", string(role),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &accessv1alpha1.UpdateBindingResponse{Binding: toProto(changed, m.Name, m.Email, false)}, nil
}

// DeleteBinding removes one binding. Without an etag it removes the version that its checks read.
func (s *Service) DeleteBinding(ctx context.Context, req *accessv1alpha1.DeleteBindingRequest) (*accessv1alpha1.DeleteBindingResponse, error) {
	path, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	id, err := publicid.Parse(publicid.Binding, req.GetId())
	if err != nil {
		return nil, errNotFound()
	}
	var version int64
	if req.GetEtag() != "" {
		if version, err = versionOf(req.GetEtag()); err != nil {
			return nil, err
		}
	}
	old, err := s.stored(ctx, id, path)
	if err != nil {
		return nil, err
	}
	if err := s.authorise(ctx, scopeOfBinding(old), old.Role, ""); err != nil {
		return nil, err
	}
	// The checks above judged this version. A role that changed since then,
	// such as a new Administrator, would skip sudo mode (binding spec §6).
	if version == 0 {
		version = old.Version
	}

	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := organisation.Lock(ctx, tx, old.OrganisationID); err != nil {
			return err
		}
		return Delete(ctx, tx, id, version)
	})
	if err != nil {
		return nil, reasonOf(err)
	}
	s.log.InfoContext(ctx, "binding deleted",
		"binding_id", req.GetId(),
		"organisation_id", req.GetOrganisationId(),
		"project_id", req.GetProjectId(),
		"role", string(old.Role),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &accessv1alpha1.DeleteBindingResponse{}, nil
}

// pageToken is the position after the last row of a page. Bind ties it to the
// request that made it, so another filter cannot reuse it (listfilter §6).
type pageToken struct {
	Name string    `json:"n"`
	ID   uuid.UUID `json:"i"`
	Bind []byte    `json:"b"`
}

func errPageToken() error {
	return errInvalid("page_token", "page token is invalid or belongs to another request")
}

// bindOf hashes everything but the position that shapes a page.
func bindOf(scope access.Scope, inherited bool, filter string) []byte {
	h := sha256.New()
	for _, part := range []string{scope.OrganisationID.String(), scope.ProjectID.String(), strconv.FormatBool(inherited), filter} {
		_, _ = fmt.Fprintf(h, "%d:%s", len(part), part) // a hash never fails a write
	}
	return h.Sum(nil)
}

// ListBindings lists the people of one project, ordered by name, then by ID.
func (s *Service) ListBindings(ctx context.Context, req *accessv1alpha1.ListBindingsRequest) (*accessv1alpha1.ListBindingsResponse, error) {
	scope, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	if scope.ProjectID == uuid.Nil {
		return nil, errNotFound()
	}
	if req.GetPageSize() < 0 {
		return nil, errInvalid("page_size", "page_size must not be negative")
	}
	size := int(req.GetPageSize())
	if size == 0 {
		size = defaultPageSize
	}
	size = min(size, maxPageSize)

	f, err := listfilter.Parse(req.GetFilter(), listFields)
	if err != nil {
		return nil, err
	}
	roles := f.Values("role")
	for _, r := range roles {
		if !slices.Contains(access.Roles(), Role(r)) {
			return nil, errInvalid("filter", "role names no role")
		}
	}
	bind := bindOf(scope, req.GetIncludeInherited(), req.GetFilter())

	var after pageToken
	if tok := req.GetPageToken(); tok != "" {
		raw, err := tokenEnc.DecodeString(tok)
		if err != nil || json.Unmarshal(raw, &after) != nil || subtle.ConstantTimeCompare(after.Bind, bind) != 1 {
			return nil, errPageToken()
		}
	}

	resp := &accessv1alpha1.ListBindingsResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		q := New(r)
		inProject, err := q.ProjectInOrganisation(ctx, ProjectInOrganisationParams{ProjectID: scope.ProjectID, OrganisationID: scope.OrganisationID})
		if err != nil {
			return fmt.Errorf("binding: find project: %w", err)
		}
		if !inProject {
			return errNotFound()
		}
		// An empty array matches every row. A nil one is NULL, and matches none.
		patterns, roles := f.Patterns("text"), roles
		if patterns == nil {
			patterns = []string{}
		}
		if roles == nil {
			roles = []string{}
		}
		rows, err := q.ListBindings(ctx, ListBindingsParams{
			OrganisationID:   scope.OrganisationID,
			ProjectID:        nullProject(scope.ProjectID),
			IncludeInherited: req.GetIncludeInherited(),
			TextPatterns:     patterns,
			Roles:            roles,
			AfterName:        after.Name,
			AfterID:          after.ID,
			N:                int32(size + 1), //nolint:gosec // size is at most maxPageSize
		})
		if err != nil {
			return fmt.Errorf("binding: list: %w", err)
		}
		total, err := q.CountBindings(ctx, CountBindingsParams{
			OrganisationID:   scope.OrganisationID,
			ProjectID:        nullProject(scope.ProjectID),
			IncludeInherited: req.GetIncludeInherited(),
			TextPatterns:     patterns,
			Roles:            roles,
		})
		if err != nil {
			return fmt.Errorf("binding: count: %w", err)
		}
		resp.TotalSize = int32(total) //nolint:gosec // a project holds far fewer than 2^31 bindings
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1]
			raw, err := json.Marshal(pageToken{Name: last.Name, ID: last.ID, Bind: bind})
			if err != nil {
				return fmt.Errorf("binding: encode page token: %w", err)
			}
			resp.NextPageToken = tokenEnc.EncodeToString(raw)
		}
		for _, row := range rows {
			b := toBinding(row.ID, row.AccountID, row.OrganisationID, row.ProjectID, row.Role, row.Version)
			resp.Bindings = append(resp.Bindings, toProto(b, row.Name, row.Email, row.Inherited))
		}
		return nil
	})
	if err != nil {
		return nil, reasonOf(err)
	}
	return resp, nil
}
