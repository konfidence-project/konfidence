package broker

import (
	"context"
	"errors"
	"slices"
	"strings"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/proto"

	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/jobs/catalog"
	"konfidence.cloud/internal/runtime"
)

// leaseHeader carries `<job ID>:<token>` (D-861). The runtime owns the sender.
const leaseHeader = "Konfidence-Lease"

const jobServicePrefix = "/konfidence.internal.jobs.v1.JobService/"

type scopeKey struct{}

// ScopeFromContext returns the scope of the job whose lease the call carried.
// It reports false for a call without a lease. A call with a lease and an empty
// scope may reach data of the whole installation (jobs spec section 7.1).
func ScopeFromContext(ctx context.Context) (jobs.Scope, bool) {
	s, ok := ctx.Value(scopeKey{}).(jobs.Scope)
	return s, ok
}

type scanRepositoryKey struct{}

// ScanRepositoryFromContext returns the repository that the leased job names,
// and reports false unless the lease holds a ScanRepository job (D-1259).
func ScanRepositoryFromContext(ctx context.Context) (uuid.UUID, bool) {
	id, ok := ctx.Value(scanRepositoryKey{}).(uuid.UUID)
	return id, ok
}

// Lease is the interceptor of the internal port that checks Konfidence-Lease
// before the handler runs (jobs spec section 7.1). A call without the header
// passes unchanged. A token that no longer matches a leased job answers
// aborted. Otherwise the context carries the scope of the job and its lease.
func (b *Broker) Lease(next connect.ServerFunc) connect.ServerFunc {
	return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
		info, ok := connect.CallInfoForServerContext(ctx)
		if !ok {
			return next(ctx, spec, stream)
		}
		header := info.RequestHeader().Get(leaseHeader)
		if header == "" {
			return next(ctx, spec, stream)
		}
		jobID, token, ok := splitLease(header)
		if !ok {
			return connect.NewError(connect.CodeInvalidArgument, "the header "+leaseHeader+" must hold <job ID>:<token>")
		}
		id, tok, err := parseLease(jobID, token)
		if err != nil {
			return err
		}
		job, err := queries(b.pool).GetLeasedJob(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return connect.NewError(connect.CodeAborted, "the lease no longer holds the job")
		}
		if err != nil {
			return storeError(err)
		}
		if err := b.checkOwner(ctx, job.Queue); err != nil {
			return err
		}
		if job.LeaseToken != tok {
			return connect.NewError(connect.CodeAborted, "the lease no longer holds the job")
		}
		// Finish and Complete judge the state, so a retry after a lost answer still succeeds.
		if job.DeadlinePassed && !strings.HasPrefix(spec.Procedure, jobServicePrefix) {
			return connect.NewError(connect.CodeAborted, "the deadline of the job has passed")
		}
		ctx = runtime.WithLease(ctx, jobID, token)
		ctx = context.WithValue(ctx, scopeKey{}, jobs.Scope{
			Organisation: nullUUIDString(job.OrganisationID),
			Project:      nullUUIDString(job.ProjectID),
			Application:  nullUUIDString(job.ApplicationID),
		})
		if job.Kind == catalog.ScanRepository.Name() {
			full, err := queries(b.pool).ReadJob(ctx, id)
			if err != nil {
				return storeError(err)
			}
			args := &jobsv1alpha1.ScanRepository{}
			if proto.Unmarshal(full.Args, args) == nil {
				if repoID, err := uuid.Parse(args.GetRepositoryId()); err == nil {
					ctx = context.WithValue(ctx, scanRepositoryKey{}, repoID)
				}
			}
		}
		return next(ctx, spec, stream)
	}
}

// checkOwner answers permission_denied unless a component of the caller owns the queue.
func (b *Broker) checkOwner(ctx context.Context, queue string) error {
	if q, ok := b.queues[queue]; ok && slices.Contains(runtime.CallerComponents(ctx), q.Owner) {
		return nil
	}
	return connect.NewError(connect.CodePermissionDenied, "the caller does not own the queue "+queue)
}

func splitLease(h string) (jobID, token string, ok bool) {
	for i := range len(h) {
		if h[i] == ':' {
			return h[:i], h[i+1:], i > 0 && i+1 < len(h)
		}
	}
	return "", "", false
}
