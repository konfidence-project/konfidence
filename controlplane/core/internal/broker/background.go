package broker

import (
	"context"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/reflect/protoreflect"
	"google.golang.org/protobuf/reflect/protoregistry"
	"google.golang.org/protobuf/types/known/durationpb"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	"konfidence.cloud/api/konfidence/jobs/v1alpha1/jobsv1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/apierror"
	brokerdb "konfidence.cloud/controlplane/core/internal/broker/internal/broker"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/listfilter"
	"konfidence.cloud/controlplane/core/internal/organisation"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

const (
	defaultJobPageSize = 50
	maxJobPageSize     = 1000
)

var (
	jobTokenEnc = base64.RawURLEncoding.Strict()

	// jobFilterFields is the filter of ListJobs (jobs spec §12).
	jobFilterFields = map[string]listfilter.Ops{
		"organisation_id": listfilter.Equal,
		"project_id":      listfilter.Equal,
		"application_id":  listfilter.Equal,
		"queue":           listfilter.Equal,
		"kind":            listfilter.Equal,
		"state":           listfilter.Equal,
	}

	jobStates = map[string]jobsv1alpha1.JobState{
		"available": jobsv1alpha1.JobState_JOB_STATE_AVAILABLE,
		"leased":    jobsv1alpha1.JobState_JOB_STATE_LEASED,
		"completed": jobsv1alpha1.JobState_JOB_STATE_COMPLETED,
		"dead":      jobsv1alpha1.JobState_JOB_STATE_DEAD,
	}
)

// BackgroundHandler returns BackgroundJobService of jobs spec section 12. The
// method rules are OPEN_AUTHENTICATED, so each handler checks every job it
// shows (D-856, D-872).
func (b *Broker) BackgroundHandler() jobsv1alpha1connect.BackgroundJobServiceHandler {
	return background{b: b}
}

type background struct{ b *Broker }

func errJobNotFound() error {
	return apierror.New(connect.CodeNotFound, apiv1alpha1.ApiErrorReason_NOT_FOUND, "not found")
}

func errJobInvalid(field, description string) error {
	bad := &errdetails.BadRequest{FieldViolations: []*errdetails.BadRequest_FieldViolation{{Field: field, Description: description}}}
	return apierror.New(connect.CodeInvalidArgument, apiv1alpha1.ApiErrorReason_INVALID_REQUEST, "request is invalid", bad)
}

// jobRow holds the columns that both read queries share.
type jobRow struct {
	ID             uuid.UUID
	Queue          string
	Kind           string
	Priority       int16
	State          string
	Attempt        int32
	MaxAttempts    int32
	Timeout        pgtype.Interval
	RunAt          pgtype.Timestamptz
	LeaseExpiresAt pgtype.Timestamptz
	Deadline       pgtype.Timestamptz
	Errors         []byte
	OrganisationID uuid.NullUUID
	ProjectID      uuid.NullUUID
	ApplicationID  uuid.NullUUID
	RequiredRight  string
	PeriodStart    pgtype.Timestamptz
	CreatedAt      pgtype.Timestamptz
	FinishedAt     pgtype.Timestamptz
	UpdatedAt      pgtype.Timestamptz
	Version        int64
}

func jobRowOfList(r brokerdb.ListVisibleJobsRow) jobRow { return jobRow(r) }

func jobRowOfRead(r brokerdb.ReadJobRow) jobRow {
	return jobRow{
		ID: r.ID, Queue: r.Queue, Kind: r.Kind, Priority: r.Priority, State: r.State, Attempt: r.Attempt,
		MaxAttempts: r.MaxAttempts, Timeout: r.Timeout, RunAt: r.RunAt, LeaseExpiresAt: r.LeaseExpiresAt,
		Deadline: r.Deadline, Errors: r.Errors, OrganisationID: r.OrganisationID, ProjectID: r.ProjectID,
		ApplicationID: r.ApplicationID, RequiredRight: r.RequiredRight, PeriodStart: r.PeriodStart,
		CreatedAt: r.CreatedAt, FinishedAt: r.FinishedAt, UpdatedAt: r.UpdatedAt, Version: r.Version,
	}
}

func optionalTime(t pgtype.Timestamptz) *timestamppb.Timestamp {
	if !t.Valid {
		return nil
	}
	return timestamppb.New(t.Time)
}

func optionalID(k publicid.Kind, id uuid.NullUUID) string {
	if !id.Valid {
		return ""
	}
	return publicid.Format(k, id.UUID)
}

func toJob(r jobRow) (*jobsv1alpha1.Job, error) {
	var entries []struct {
		Attempt int32     `json:"attempt"`
		Time    time.Time `json:"time"`
		Message string    `json:"message"`
	}
	if len(r.Errors) > 0 {
		if err := json.Unmarshal(r.Errors, &entries); err != nil {
			return nil, fmt.Errorf("broker: read the errors of job %s: %w", r.ID, err)
		}
	}
	job := &jobsv1alpha1.Job{
		Id:             publicid.Format(publicid.Job, r.ID),
		Queue:          r.Queue,
		Kind:           r.Kind,
		Priority:       int32(r.Priority),
		State:          jobStates[r.State],
		Attempt:        r.Attempt,
		MaxAttempts:    r.MaxAttempts,
		Timeout:        durationpb.New(intervalDuration(r.Timeout)),
		RunAt:          optionalTime(r.RunAt),
		LeaseExpiresAt: optionalTime(r.LeaseExpiresAt),
		Deadline:       optionalTime(r.Deadline),
		OrganisationId: optionalID(publicid.Organisation, r.OrganisationID),
		ProjectId:      optionalID(publicid.Project, r.ProjectID),
		ApplicationId:  optionalID(publicid.Application, r.ApplicationID),
		RequiredRight:  r.RequiredRight,
		PeriodStart:    optionalTime(r.PeriodStart),
		CreateTime:     optionalTime(r.CreatedAt),
		FinishTime:     optionalTime(r.FinishedAt),
		UpdateTime:     optionalTime(r.UpdatedAt),
		Etag:           strconv.FormatInt(r.Version, 10),
	}
	for _, e := range entries {
		job.Errors = append(job.Errors, &jobsv1alpha1.JobError{Attempt: e.Attempt, Time: timestamppb.New(e.Time), Message: e.Message})
	}
	return job, nil
}

// hiddenByAccess reports whether err means that the caller may not see the scope.
func hiddenByAccess(err error) bool {
	switch connect.CodeOf(err) {
	case connect.CodeNotFound, connect.CodePermissionDenied:
		return true
	}
	return false
}

// seesScope reports whether the caller holds right on the scope of a job
// (D-856). A job with an application counts the chain application, project,
// organisation (D-1010), which access.Allowed walks. A superadmin sees only a job without a scope, and a member never
// sees one.
func seesScope(ctx context.Context, caller access.Caller, org, project, application uuid.NullUUID, right string) (bool, error) {
	switch caller.Kind {
	case access.Superadmin:
		return !org.Valid && !project.Valid, nil
	case access.Member:
		if !org.Valid {
			return false, nil
		}
		err := access.Allowed(ctx, right, access.Scope{OrganisationID: org.UUID, ProjectID: project.UUID, ApplicationID: application.UUID})
		if err == nil {
			return true, nil
		}
		if hiddenByAccess(err) {
			return false, nil
		}
		return false, err
	}
	return false, apierror.New(connect.CodeUnauthenticated, apiv1alpha1.ApiErrorReason_UNAUTHENTICATED, "sign in first")
}

// visibleKey joins the four parts that queries.sql compares. A zero UUID stands for no project or no application.
func visibleKey(org, project, application uuid.UUID, right string) string {
	return org.String() + "|" + project.String() + "|" + application.String() + "|" + right
}

type jobFilter struct {
	queues, kinds, states []string
	orgs, projects        []uuid.UUID
	applications          []uuid.UUID
}

func parseJobFilter(expr string) (jobFilter, error) {
	f, err := listfilter.Parse(expr, jobFilterFields)
	if err != nil {
		return jobFilter{}, err
	}
	out := jobFilter{
		queues: nonNil(f.Values("queue")),
		kinds:  nonNil(f.Values("kind")),
		states: nonNil(f.Values("state")),
	}
	for _, s := range out.states {
		if _, ok := jobStates[s]; !ok {
			return jobFilter{}, errJobInvalid("filter", "state must be available, leased, completed, or dead")
		}
	}
	for _, spec := range []struct {
		field string
		kind  publicid.Kind
		dst   *[]uuid.UUID
	}{
		{"organisation_id", publicid.Organisation, &out.orgs},
		{"project_id", publicid.Project, &out.projects},
		{"application_id", publicid.Application, &out.applications},
	} {
		*spec.dst = []uuid.UUID{} // an empty array matches every row, a nil one is NULL
		for _, v := range f.Values(spec.field) {
			id, err := publicid.Parse(spec.kind, v)
			if err != nil {
				return jobFilter{}, errJobInvalid("filter", spec.field+" is not a valid ID")
			}
			*spec.dst = append(*spec.dst, id)
		}
	}
	return out, nil
}

func nonNil(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}

type jobPageToken struct {
	CreatedAt time.Time `json:"t"`
	ID        uuid.UUID `json:"i"`
	Bind      []byte    `json:"b"`
}

func jobBind(caller access.Caller, filter string) []byte {
	h := sha256.New()
	for _, part := range []string{strconv.Itoa(int(caller.Kind)), caller.AccountID.String(), filter} {
		_, _ = fmt.Fprintf(h, "%d:%s", len(part), part) // a hash never fails a write
	}
	return h.Sum(nil)
}

// ListJobs lists the jobs that the caller sees, newest first.
func (s background) ListJobs(ctx context.Context, req *jobsv1alpha1.ListJobsRequest) (*jobsv1alpha1.ListJobsResponse, error) {
	size := int(req.GetPageSize())
	if size < 0 {
		return nil, errJobInvalid("page_size", "page_size must not be negative")
	}
	if size == 0 {
		size = defaultJobPageSize
	}
	size = min(size, maxJobPageSize)

	filter, err := parseJobFilter(req.GetFilter())
	if err != nil {
		return nil, err
	}
	caller := access.CallerFrom(ctx)
	bind := jobBind(caller, req.GetFilter())
	var after jobPageToken
	if tok := req.GetPageToken(); tok != "" {
		raw, err := jobTokenEnc.DecodeString(tok)
		if err != nil || json.Unmarshal(raw, &after) != nil || subtle.ConstantTimeCompare(after.Bind, bind) != 1 {
			return nil, errJobInvalid("page_token", "page token is invalid or belongs to another request")
		}
	}

	// The checks run outside the transaction, because the directory of access opens its own.
	keys, err := s.visibleKeys(ctx, caller, filter)
	if err != nil {
		return nil, err
	}
	includeUnscoped := caller.Kind == access.Superadmin

	resp := &jobsv1alpha1.ListJobsResponse{}
	err = s.b.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		q := queries(r)
		params := brokerdb.ListVisibleJobsParams{
			Queues: filter.queues, Kinds: filter.kinds, States: filter.states,
			OrganisationIds: filter.orgs, ProjectIds: filter.projects, ApplicationIds: filter.applications,
			IncludeUnscoped: includeUnscoped, VisibleKeys: keys,
			MaxRows: int32(size + 1), //nolint:gosec // size is at most maxJobPageSize
		}
		if req.GetPageToken() != "" {
			params.AfterCreatedAt = pgtype.Timestamptz{Time: after.CreatedAt, Valid: true}
			params.AfterID = uuid.NullUUID{UUID: after.ID, Valid: true}
		}
		rows, err := q.ListVisibleJobs(ctx, params)
		if err != nil {
			return fmt.Errorf("broker: list jobs: %w", err)
		}
		total, err := q.CountVisibleJobs(ctx, brokerdb.CountVisibleJobsParams{
			Queues: filter.queues, Kinds: filter.kinds, States: filter.states,
			OrganisationIds: filter.orgs, ProjectIds: filter.projects, ApplicationIds: filter.applications,
			IncludeUnscoped: includeUnscoped, VisibleKeys: keys,
		})
		if err != nil {
			return fmt.Errorf("broker: count jobs: %w", err)
		}
		resp.TotalSize = int32(total) //nolint:gosec // the retention keeps far fewer than 2^31 jobs
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1]
			raw, err := json.Marshal(jobPageToken{CreatedAt: last.CreatedAt.Time, ID: last.ID, Bind: bind})
			if err != nil {
				return fmt.Errorf("broker: encode page token: %w", err)
			}
			resp.NextPageToken = jobTokenEnc.EncodeToString(raw)
		}
		for _, row := range rows {
			job, err := toJob(jobRowOfList(row))
			if err != nil {
				return err
			}
			resp.Jobs = append(resp.Jobs, job)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// visibleKeys checks the right of each scope in the organisations of a member.
// A superadmin sees only jobs without a scope, so no scope needs a check.
func (s background) visibleKeys(ctx context.Context, caller access.Caller, filter jobFilter) ([]string, error) {
	keys := []string{}
	if caller.Kind != access.Member {
		return keys, nil
	}
	orgs, err := organisation.ListOfMember(ctx, s.b.pool, caller.AccountID)
	if err != nil {
		return nil, storeError(err)
	}
	memberOf := make([]uuid.UUID, len(orgs))
	for i, o := range orgs {
		memberOf[i] = o.ID
	}
	scopes, err := queries(s.b.pool).ListJobScopes(ctx, brokerdb.ListJobScopesParams{
		MemberOrganisationIds: memberOf,
		Queues:                filter.queues, Kinds: filter.kinds, States: filter.states,
		OrganisationIds: filter.orgs, ProjectIds: filter.projects, ApplicationIds: filter.applications,
	})
	if err != nil {
		return nil, storeError(err)
	}
	for _, sc := range scopes {
		ok, err := seesScope(ctx, caller, sc.OrganisationID, sc.ProjectID, sc.ApplicationID, sc.RequiredRight)
		if err != nil {
			return nil, err
		}
		if ok {
			keys = append(keys, visibleKey(sc.OrganisationID.UUID, sc.ProjectID.UUID, sc.ApplicationID.UUID, sc.RequiredRight))
		}
	}
	return keys, nil
}

// visibleJob reads a job and answers not_found for an unknown job and for a job that the caller may not see.
func (s background) visibleJob(ctx context.Context, id string) (uuid.UUID, brokerdb.ReadJobRow, error) {
	jobID, err := publicid.Parse(publicid.Job, id)
	if err != nil {
		return uuid.Nil, brokerdb.ReadJobRow{}, errJobInvalid("job_id", "job_id must be a job ID")
	}
	row, err := queries(s.b.pool).ReadJob(ctx, jobID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, brokerdb.ReadJobRow{}, errJobNotFound()
	}
	if err != nil {
		return uuid.Nil, brokerdb.ReadJobRow{}, storeError(err)
	}
	ok, err := seesScope(ctx, access.CallerFrom(ctx), row.OrganisationID, row.ProjectID, row.ApplicationID, row.RequiredRight)
	if err != nil {
		return uuid.Nil, brokerdb.ReadJobRow{}, err
	}
	if !ok {
		return uuid.Nil, brokerdb.ReadJobRow{}, errJobNotFound()
	}
	return jobID, row, nil
}

// GetJob returns one visible job with its decoded arguments.
func (s background) GetJob(ctx context.Context, req *jobsv1alpha1.GetJobRequest) (*jobsv1alpha1.GetJobResponse, error) {
	_, row, err := s.visibleJob(ctx, req.GetJobId())
	if err != nil {
		return nil, err
	}
	job, err := toJob(jobRowOfRead(row))
	if err != nil {
		return nil, err
	}
	args, err := decodeArgs(row.Kind, row.Args)
	if err != nil {
		return nil, err
	}
	return &jobsv1alpha1.GetJobResponse{Job: job, Args: args}, nil
}

// decodeArgs shows the Protobuf binary of a job as a Struct. The core can decode
// only a kind whose message its binary links in. The arguments of any other kind
// stay unset. A message whose JSON form is no object, such as a string wrapper,
// shows under the key "value".
func decodeArgs(kind string, raw []byte) (*structpb.Struct, error) {
	mt, err := protoregistry.GlobalTypes.FindMessageByName(protoreflect.FullName(kind))
	if err != nil {
		return nil, nil //nolint:nilnil // an unknown kind has no readable arguments
	}
	msg := mt.New().Interface()
	if err := proto.Unmarshal(raw, msg); err != nil {
		return nil, fmt.Errorf("broker: decode the arguments of %s: %w", kind, err)
	}
	js, err := protojson.Marshal(msg)
	if err != nil {
		return nil, fmt.Errorf("broker: show the arguments of %s: %w", kind, err)
	}
	var v any
	if err := json.Unmarshal(js, &v); err != nil {
		return nil, fmt.Errorf("broker: show the arguments of %s: %w", kind, err)
	}
	obj, ok := v.(map[string]any)
	if !ok {
		obj = map[string]any{"value": v}
	}
	st, err := structpb.NewStruct(obj)
	if err != nil {
		return nil, fmt.Errorf("broker: show the arguments of %s: %w", kind, err)
	}
	return st, nil
}

// RetryJob runs a visible dead job again and keeps its errors.
func (s background) RetryJob(ctx context.Context, req *jobsv1alpha1.RetryJobRequest) (*jobsv1alpha1.RetryJobResponse, error) {
	// The check runs before the transaction, because the directory of access opens its own.
	// The scope of a job never changes, so the check holds inside it.
	id, _, err := s.visibleJob(ctx, req.GetJobId())
	if err != nil {
		return nil, err
	}
	var row brokerdb.ReadJobRow
	err = s.b.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		if err := s.b.Retry(ctx, tx, id); err != nil {
			if errors.Is(err, ErrNotFound) {
				return errJobNotFound()
			}
			return err
		}
		var err error
		row, err = queries(tx).ReadJob(ctx, id)
		return err
	})
	if err != nil {
		return nil, storeError(err)
	}
	job, err := toJob(jobRowOfRead(row))
	if err != nil {
		return nil, err
	}
	return &jobsv1alpha1.RetryJobResponse{Job: job}, nil
}
