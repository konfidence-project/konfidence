package broker

import (
	"context"
	"errors"
	brokerdb "konfidence.cloud/controlplane/core/internal/broker/internal/broker"
	"strings"
	"unicode/utf8"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/types/known/durationpb"

	jobsv1 "konfidence.cloud/api/konfidence/internalapi/jobs/v1"
	"konfidence.cloud/api/konfidence/internalapi/jobs/v1/jobsv1connect"
)

// Handler returns JobService of jobs spec section 8. The core serves it on the
// internal port only.
func (b *Broker) Handler() jobsv1connect.JobServiceHandler { return service{b: b} }

type service struct{ b *Broker }

func (s service) Claim(ctx context.Context, req *jobsv1.ClaimRequest) (*jobsv1.ClaimResponse, error) {
	return s.b.claim(ctx, req)
}

func (s service) Heartbeat(ctx context.Context, req *jobsv1.HeartbeatRequest) (*jobsv1.HeartbeatResponse, error) {
	return s.b.heartbeat(ctx, req)
}

func (s service) Complete(ctx context.Context, req *jobsv1.CompleteRequest) (*jobsv1.CompleteResponse, error) {
	return s.b.complete(ctx, req)
}

func parseRef(ref *jobsv1.LeaseRef) (uuid.UUID, uuid.NullUUID, error) {
	id, token, err := parseLease(ref.GetJobId(), ref.GetToken())
	return id, token, err
}

func parseLease(jobID, token string) (uuid.UUID, uuid.NullUUID, error) {
	id, err := uuid.Parse(jobID)
	if err != nil {
		return uuid.Nil, uuid.NullUUID{}, connect.NewError(connect.CodeInvalidArgument, "the lease names no valid job ID")
	}
	t, err := uuid.Parse(token)
	if err != nil {
		return uuid.Nil, uuid.NullUUID{}, connect.NewError(connect.CodeInvalidArgument, "the lease holds no valid token")
	}
	return id, uuid.NullUUID{UUID: t, Valid: true}, nil
}

// heartbeat extends every lease whose token matches and whose job is leased,
// also after its expiry that no sweep has acted on (D-271). It never extends a
// lease past its deadline.
func (b *Broker) heartbeat(ctx context.Context, req *jobsv1.HeartbeatRequest) (*jobsv1.HeartbeatResponse, error) {
	q := queries(b.pool)
	resp := &jobsv1.HeartbeatResponse{LeaseTime: durationpb.New(b.cfg.LeaseTime)}
	for _, ref := range req.GetLeases() {
		id, token, err := parseRef(ref)
		if err != nil {
			return nil, err
		}
		row, err := q.HeartbeatJob(ctx, brokerdb.HeartbeatJobParams{LeaseSeconds: b.cfg.LeaseTime.Seconds(), ID: id, LeaseToken: token})
		if errors.Is(err, pgx.ErrNoRows) {
			resp.Lost = append(resp.Lost, ref)
			continue
		}
		if err != nil {
			return nil, storeError(err)
		}
		// The new expiry minus the lease time is now() of the database.
		now := row.LeaseExpiresAt.Time.Add(-b.cfg.LeaseTime)
		if row.Deadline.Valid && !row.Deadline.Time.After(now) {
			resp.Lost = append(resp.Lost, ref)
		}
	}
	return resp, nil
}

// complete reports an outcome without a result (jobs spec sections 8 and 14, D-835).
func (b *Broker) complete(ctx context.Context, req *jobsv1.CompleteRequest) (*jobsv1.CompleteResponse, error) {
	id, token, err := parseRef(req.GetLease())
	if err != nil {
		return nil, err
	}
	var outcome string
	var message string
	switch o := req.GetOutcome().(type) {
	case *jobsv1.CompleteRequest_Ack:
		outcome = "ack"
	case *jobsv1.CompleteRequest_Fail:
		outcome, message = "fail", o.Fail.GetMessage()
	case *jobsv1.CompleteRequest_GiveUp:
		outcome, message = "giveup", o.GiveUp.GetMessage()
	case *jobsv1.CompleteRequest_Release:
		outcome = "release"
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, "the request names no outcome")
	}
	message = truncate(message, b.cfg.ErrorLength)

	q := queries(b.pool)
	// A second pass covers the sweep or another replica that moved the job
	// between the read and the update.
	for range 2 {
		job, err := q.GetLeasedJob(ctx, id)
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, connect.NewError(connect.CodeAborted, "the lease no longer holds the job")
		}
		if err != nil {
			return nil, storeError(err)
		}
		if job.LeaseToken != token {
			return nil, connect.NewError(connect.CodeAborted, "the lease no longer holds the job")
		}
		if job.State != "leased" {
			// The same outcome again succeeds, so a subscriber may retry.
			if outcomeHolds(outcome, job.State) {
				return &jobsv1.CompleteResponse{}, nil
			}
			return nil, connect.NewError(connect.CodeFailedPrecondition, "the job holds another outcome under this lease")
		}

		var n int64
		switch outcome {
		case "ack":
			n, err = q.AckJob(ctx, brokerdb.AckJobParams{ID: id, LeaseToken: token})
		case "fail":
			_, err = q.FailJob(ctx, brokerdb.FailJobParams{
				BackoffSeconds: b.backoff(int(job.Attempt)).Seconds(),
				Message:        message,
				ID:             id,
				LeaseToken:     token,
			})
			switch {
			case err == nil:
				n = 1
			case errors.Is(err, pgx.ErrNoRows):
				err = nil
			}
		case "giveup":
			n, err = q.GiveUpJob(ctx, brokerdb.GiveUpJobParams{Message: message, ID: id, LeaseToken: token})
		case "release":
			n, err = q.ReleaseJob(ctx, brokerdb.ReleaseJobParams{ID: id, LeaseToken: token})
		}
		if err != nil {
			return nil, storeError(err)
		}
		if n == 1 {
			return &jobsv1.CompleteResponse{}, nil
		}
	}
	return nil, connect.NewError(connect.CodeAborted, "the lease no longer holds the job")
}

// outcomeHolds reports whether a job in state already holds the outcome.
func outcomeHolds(outcome, state string) bool {
	switch outcome {
	case "ack":
		return state == "completed"
	case "fail":
		return state == "available" || state == "dead"
	case "giveup":
		return state == "dead"
	case "release":
		return state == "available"
	}
	return false
}

// truncate cuts s at limit bytes without splitting a character.
func truncate(s string, limit int) string {
	s = strings.ToValidUTF8(s, "\uFFFD")
	if len(s) <= limit {
		return s
	}
	s = s[:limit]
	for !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}
