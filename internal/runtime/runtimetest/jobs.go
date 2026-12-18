package runtimetest

import (
	"context"
	"fmt"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"connectrpc.com/connect/v2"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"

	jobsv1 "konfidence.cloud/api/konfidence/internalapi/jobs/v1"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/runtime"
)

// errorLength is the error length limit of the broker (jobs spec §11).
const errorLength = 2048

// sweepLag is how long the fake lets a deadline pass before it fails the
// attempt itself. The broker sweeps with a lag too, so a subscriber that fails
// its own attempt at the deadline always comes first.
const sweepLag = 500 * time.Millisecond

// pollInterval is how often a waiting claim looks again. The broker waits for a
// notification; the fake has none.
const pollInterval = 5 * time.Millisecond

// State is the state of a job (jobs spec §9).
type State string

const (
	Available State = "available"
	Leased    State = "leased"
	Completed State = "completed"
	Dead      State = "dead"
)

// JobState is what a test reads of one job.
type JobState struct {
	ID      string
	Kind    string
	State   State
	Attempt int
	Errors  []string // one message per failed attempt
}

type outcome string

const (
	outcomeAck     outcome = "ack"
	outcomeFail    outcome = "fail"
	outcomeGiveUp  outcome = "give_up"
	outcomeRelease outcome = "release"
	outcomeExpired outcome = "expired"
)

type job struct {
	seq          int
	id           string
	rec          jobs.Record
	state        State
	attempt      int
	runAt        time.Time
	token        string // of the current or the last lease
	last         outcome
	leaseEnd     time.Time
	deadline     time.Time
	errors       []string
	organisation string
}

type servedKey struct {
	queue    string
	priority int
	org      string
}

// Jobs is the fake job queue. It follows jobs spec §8 and §10 in memory.
type Jobs struct {
	tb        testing.TB
	leaseTime time.Duration
	claimWait time.Duration
	backoff   func(int) time.Duration
	owners    map[string]string // queue name to owner

	mu     sync.Mutex
	seq    int
	tokens int
	jobs   map[string]*job
	served map[servedKey]time.Time // when the fake last leased for an organisation
}

func newJobs(tb testing.TB, o options) *Jobs {
	owners := make(map[string]string, len(o.queues))
	for _, q := range o.queues {
		owners[q.Name] = q.Owner
	}
	return &Jobs{
		tb:        tb,
		leaseTime: o.leaseTime,
		claimWait: o.claimWait,
		backoff:   o.backoff,
		owners:    owners,
		jobs:      make(map[string]*job),
		served:    make(map[servedKey]time.Time),
	}
}

// Enqueue stores the draft and returns the ID of its job. It fails the test on
// an invalid draft and on a queue that the fake does not know.
func (j *Jobs) Enqueue(d jobs.Draft) string {
	j.tb.Helper()
	rec, err := d.Record()
	if err != nil {
		j.tb.Fatalf("runtimetest: invalid draft: %v", err)
	}
	j.mu.Lock()
	defer j.mu.Unlock()
	if _, ok := j.owners[rec.Queue]; !ok {
		j.tb.Fatalf("runtimetest: the fake job queue does not know the queue %q", rec.Queue)
	}
	j.seq++
	runAt := rec.RunAt
	if runAt.IsZero() {
		runAt = time.Now()
	}
	jb := &job{
		seq:          j.seq,
		id:           "job-" + strconv.Itoa(j.seq),
		rec:          rec,
		state:        Available,
		runAt:        runAt,
		organisation: rec.Scope.Organisation,
	}
	j.jobs[jb.id] = jb
	return jb.id
}

// Get returns the state of a job. It fails the test for an unknown ID.
func (j *Jobs) Get(id string) JobState {
	j.tb.Helper()
	j.mu.Lock()
	defer j.mu.Unlock()
	j.expire(time.Now(), true)
	jb, ok := j.jobs[id]
	if !ok {
		j.tb.Fatalf("runtimetest: unknown job %q", id)
	}
	return JobState{
		ID:      jb.id,
		Kind:    jb.rec.Kind,
		State:   jb.state,
		Attempt: jb.attempt,
		Errors:  slices.Clone(jb.errors),
	}
}

// Retry moves a dead job to available, as RetryJob does. It keeps the errors.
func (j *Jobs) Retry(id string) {
	j.tb.Helper()
	j.mu.Lock()
	defer j.mu.Unlock()
	jb, ok := j.jobs[id]
	if !ok {
		j.tb.Fatalf("runtimetest: unknown job %q", id)
	}
	if jb.state != Dead {
		j.tb.Fatalf("runtimetest: cannot retry job %q in state %s, only a dead job", id, jb.state)
	}
	jb.state = Available
	jb.attempt = 0
	jb.runAt = time.Now()
}

// expire fails every leased job whose attempt deadline has passed, and with
// leases set also every job whose lease has passed (jobs spec §10).
// The caller holds the lock.
func (j *Jobs) expire(now time.Time, leases bool) {
	for _, jb := range j.jobs {
		if jb.state != Leased {
			continue
		}
		deadlinePassed := !now.Before(jb.deadline.Add(sweepLag))
		leasePassed := leases && !now.Before(jb.leaseEnd)
		if !deadlinePassed && !leasePassed {
			continue
		}
		j.fail(jb, "the lease expired; see the log of "+j.owners[jb.rec.Queue], outcomeExpired, now)
	}
}

// fail moves a leased job as a failed attempt. The caller holds the lock.
func (j *Jobs) fail(jb *job, msg string, o outcome, now time.Time) {
	jb.errors = append(jb.errors, cut(msg))
	jb.last = o
	if jb.attempt >= jb.rec.MaxAttempts {
		jb.state = Dead
		return
	}
	jb.state = Available
	if j.backoff != nil {
		jb.runAt = now.Add(j.backoff(jb.attempt))
	} else {
		jb.runAt = now
	}
}

func cut(s string) string {
	if len(s) > errorLength {
		return s[:errorLength]
	}
	return s
}

// take hands out up to n jobs in the order of the broker (jobs spec §9, D-877):
// priority, then the turn of the job within its organisation by start time,
// then the organisation served least recently in that queue and priority.
// The caller holds the lock.
func (j *Jobs) take(queue string, kinds []string, n int, now time.Time) []*job {
	var eligible []*job
	for _, jb := range j.jobs {
		if jb.state == Available && jb.rec.Queue == queue && !jb.runAt.After(now) && slices.Contains(kinds, jb.rec.Kind) {
			eligible = append(eligible, jb)
		}
	}
	byStart := func(a, b *job) int {
		if c := a.runAt.Compare(b.runAt); c != 0 {
			return c
		}
		return a.seq - b.seq
	}
	slices.SortFunc(eligible, byStart)
	type group struct {
		priority int
		org      string
	}
	turns := make(map[*job]int, len(eligible))
	count := make(map[group]int)
	for _, jb := range eligible {
		g := group{int(jb.rec.Priority), jb.organisation}
		count[g]++
		turns[jb] = count[g]
	}
	servedAt := func(jb *job) time.Time {
		return j.served[servedKey{queue, int(jb.rec.Priority), jb.organisation}] // zero: never served
	}
	slices.SortFunc(eligible, func(a, b *job) int {
		if c := int(a.rec.Priority) - int(b.rec.Priority); c != 0 {
			return c
		}
		if c := turns[a] - turns[b]; c != 0 {
			return c
		}
		if c := servedAt(a).Compare(servedAt(b)); c != 0 {
			return c
		}
		return byStart(a, b)
	})
	if len(eligible) > n {
		eligible = eligible[:n]
	}
	for _, pick := range eligible {
		j.tokens++
		j.served[servedKey{queue, int(pick.rec.Priority), pick.organisation}] = now
		pick.state = Leased
		pick.attempt++
		pick.token = "token-" + strconv.Itoa(j.tokens)
		pick.last = ""
		pick.deadline = now.Add(pick.rec.Timeout)
		pick.leaseEnd = minTime(now.Add(j.leaseTime), pick.deadline.Add(sweepLag))
	}
	return eligible
}

func minTime(a, b time.Time) time.Time {
	if b.Before(a) {
		return b
	}
	return a
}

// jobService is the JobService of the fake job queue. It checks no scope and no right.
type jobService struct{ j *Jobs }

func (s jobService) Claim(ctx context.Context, req *jobsv1.ClaimRequest) (*jobsv1.ClaimResponse, error) {
	j := s.j
	owner, ok := j.owners[req.GetQueue()]
	if !ok || len(req.GetKinds()) == 0 || req.GetCapacity() == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "the claim names an unknown queue, no kinds, or a capacity of 0")
	}
	if !slices.Contains(runtime.CallerComponents(ctx), owner) {
		return nil, connect.NewError(connect.CodePermissionDenied, "the caller does not own the queue "+req.GetQueue())
	}

	end := time.Now().Add(j.claimWait)
	for {
		if _, draining := runtime.DrainDeadline(ctx); draining {
			return &jobsv1.ClaimResponse{}, nil
		}
		now := time.Now()
		j.mu.Lock()
		j.expire(now, true)
		taken := j.take(req.GetQueue(), req.GetKinds(), int(req.GetCapacity()), now)
		res := &jobsv1.ClaimResponse{}
		for _, jb := range taken {
			res.Leases = append(res.Leases, &jobsv1.Lease{
				Ref:         &jobsv1.LeaseRef{JobId: jb.id, Token: jb.token},
				Args:        &anypb.Any{TypeUrl: "type.googleapis.com/" + jb.rec.Kind, Value: jb.rec.Args},
				Attempt:     uint32(jb.attempt),
				MaxAttempts: uint32(jb.rec.MaxAttempts),
				LeaseTime:   durationpb.New(j.leaseTime),
				TimeLeft:    durationpb.New(jb.deadline.Sub(now)),
			})
		}
		j.mu.Unlock()
		if len(res.Leases) > 0 || !now.Before(end) {
			return res, nil
		}
		select {
		case <-ctx.Done():
			return &jobsv1.ClaimResponse{}, nil
		case <-time.After(min(pollInterval, time.Until(end))):
		}
	}
}

// notOwner refuses a lease of a queue that the caller does not own (D-878).
func (j *Jobs) notOwner(ctx context.Context, jobID string) error {
	jb, ok := j.jobs[jobID]
	if !ok || slices.Contains(runtime.CallerComponents(ctx), j.owners[jb.rec.Queue]) {
		return nil
	}
	return connect.NewError(connect.CodePermissionDenied, "the caller does not own the queue "+jb.rec.Queue)
}

func (s jobService) Heartbeat(ctx context.Context, req *jobsv1.HeartbeatRequest) (*jobsv1.HeartbeatResponse, error) {
	j := s.j
	j.mu.Lock()
	defer j.mu.Unlock()
	for _, ref := range req.GetLeases() {
		if err := j.notOwner(ctx, ref.GetJobId()); err != nil {
			return nil, err
		}
	}
	now := time.Now()
	// A lease past its expiry still extends until a sweep took the job (D-271).
	j.expire(now, false)
	res := &jobsv1.HeartbeatResponse{LeaseTime: durationpb.New(j.leaseTime)}
	for _, ref := range req.GetLeases() {
		jb, ok := j.jobs[ref.GetJobId()]
		if !ok || jb.state != Leased || jb.token != ref.GetToken() || !now.Before(jb.deadline) {
			res.Lost = append(res.Lost, ref)
			continue
		}
		jb.leaseEnd = minTime(now.Add(j.leaseTime), jb.deadline.Add(sweepLag))
	}
	return res, nil
}

func (s jobService) Complete(ctx context.Context, req *jobsv1.CompleteRequest) (*jobsv1.CompleteResponse, error) {
	j := s.j
	j.mu.Lock()
	defer j.mu.Unlock()
	if err := j.notOwner(ctx, req.GetLease().GetJobId()); err != nil {
		return nil, err
	}
	now := time.Now()
	j.expire(now, false)

	jb, ok := j.jobs[req.GetLease().GetJobId()]
	if !ok || jb.token != req.GetLease().GetToken() {
		return nil, connect.NewError(connect.CodeAborted, "the lease no longer holds")
	}
	var (
		got outcome
		msg string
	)
	switch o := req.GetOutcome().(type) {
	case *jobsv1.CompleteRequest_Ack:
		got = outcomeAck
	case *jobsv1.CompleteRequest_Fail:
		got, msg = outcomeFail, o.Fail.GetMessage()
	case *jobsv1.CompleteRequest_GiveUp:
		got, msg = outcomeGiveUp, o.GiveUp.GetMessage()
	case *jobsv1.CompleteRequest_Release:
		got = outcomeRelease
	default:
		return nil, connect.NewError(connect.CodeInvalidArgument, "the request names no outcome")
	}

	if jb.state != Leased {
		switch jb.last {
		case outcomeExpired:
			return nil, connect.NewError(connect.CodeAborted, "the lease expired")
		case got:
			return &jobsv1.CompleteResponse{}, nil
		default:
			return nil, connect.NewError(connect.CodeFailedPrecondition, fmt.Sprintf("the job holds the outcome %s", jb.last))
		}
	}
	switch got {
	case outcomeAck:
		jb.state = Completed
	case outcomeFail:
		j.fail(jb, msg, got, now)
	case outcomeGiveUp:
		jb.errors = append(jb.errors, cut(msg))
		jb.state = Dead
	case outcomeRelease:
		jb.state = Available
		jb.attempt--
	}
	jb.last = got
	return &jobsv1.CompleteResponse{}, nil
}
