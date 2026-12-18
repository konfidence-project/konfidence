// Package broker stores jobs and hands them out (jobs spec sections 6 to 11).
// Only this package writes the job table.
package broker

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"math/rand/v2"
	"sync"
	"sync/atomic"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"

	brokerdb "konfidence.cloud/controlplane/core/internal/broker/internal/broker"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/jobs/catalog"
	"konfidence.cloud/internal/runtime"
)

// ErrNotFound is the answer of Get for an unknown job.
var ErrNotFound = errors.New("broker: job not found")

// Job is a stored job without its arguments and its lease token.
type Job struct {
	ID          uuid.UUID
	Queue       string
	Kind        string
	Priority    jobs.Priority
	State       string
	Attempt     int
	MaxAttempts int
	Timeout     time.Duration
	RunAt       time.Time
	// LeaseExpiresAt and Deadline are zero unless the job is leased.
	LeaseExpiresAt time.Time
	Deadline       time.Time
	Errors         []string // the public message of each failed attempt
	Scope          jobs.Scope
	RequiredRight  string
	PeriodStart    time.Time // zero for a job that no schedule made
	CreatedAt      time.Time
	FinishedAt     time.Time // zero until the job is completed or dead
	UpdatedAt      time.Time
	Version        int64
	Failures       []Failure // one entry per failed attempt, oldest first
}

// Failure is one entry of the errors of a job (jobs spec section 9).
type Failure struct {
	Attempt int
	Time    time.Time
	Message string
}

// Option changes how New builds a broker.
type Option func(*options)

type options struct {
	queues       []jobs.Queue
	queuesSet    bool
	schedules    []jobs.Schedule
	schedulesSet bool
	backoff      func(attempt int) time.Duration
}

// WithQueues replaces the queues of the catalog (D-862).
func WithQueues(qs ...jobs.Queue) Option {
	return func(o *options) { o.queues, o.queuesSet = qs, true }
}

// WithSchedules replaces the schedules of the catalog (D-862).
func WithSchedules(ss ...jobs.Schedule) Option {
	return func(o *options) { o.schedules, o.schedulesSet = ss, true }
}

// WithBackoff replaces attempt⁴ seconds, for tests only (D-862).
func WithBackoff(fn func(attempt int) time.Duration) Option {
	return func(o *options) { o.backoff = fn }
}

// Broker is the job table of one core replica.
type Broker struct {
	pool      *db.Pool
	log       *slog.Logger
	cfg       Config
	queues    map[string]jobs.Queue
	states    map[string]*queueState // fixed at New, so reads need no lock
	schedules []schedule
	backoff   func(attempt int) time.Duration

	base    atomic.Pointer[context.Context] // the context of Run, for the drain deadline
	stopped atomic.Bool                     // Run has ended
	bg      sync.WaitGroup                  // rounds that a notification started
}

// New builds a broker. Queues and schedules default to the catalog (D-862).
func New(pool *db.Pool, logger *slog.Logger, cfg Config, opts ...Option) (*Broker, error) {
	if err := cfg.validate(); err != nil {
		return nil, fmt.Errorf("broker: %w", err)
	}
	o := options{backoff: defaultBackoff}
	for _, opt := range opts {
		opt(&o)
	}
	if !o.queuesSet {
		o.queues = catalog.Queues()
	}
	if !o.schedulesSet {
		o.schedules = catalog.Schedules()
	}

	b := &Broker{
		pool:    pool,
		log:     logger,
		cfg:     cfg,
		queues:  make(map[string]jobs.Queue, len(o.queues)),
		states:  make(map[string]*queueState, len(o.queues)),
		backoff: o.backoff,
	}
	for _, q := range o.queues {
		if _, dup := b.queues[q.Name]; dup {
			return nil, fmt.Errorf("broker: queue %q is declared twice", q.Name)
		}
		b.queues[q.Name] = q
		b.states[q.Name] = &queueState{name: q.Name}
	}
	for _, s := range o.schedules {
		rec, err := s.Draft().Record()
		if err != nil {
			return nil, fmt.Errorf("broker: a schedule has an invalid draft: %w", err)
		}
		if _, ok := b.queues[rec.Queue]; !ok {
			return nil, fmt.Errorf("broker: the schedule of %s names the unknown queue %q", rec.Kind, rec.Queue)
		}
		org, proj, app, err := scopeIDs(rec.Scope)
		if err != nil {
			return nil, fmt.Errorf("broker: the schedule of %s: %w", rec.Kind, err)
		}
		b.schedules = append(b.schedules, schedule{rec: rec, period: s.Period(), org: org, proj: proj, app: app})
	}
	return b, nil
}

// defaultBackoff is attempt⁴ seconds with 10 % jitter either way (D-247).
func defaultBackoff(attempt int) time.Duration {
	base := math.Pow(float64(attempt), 4) * float64(time.Second)
	jitter := 1 + (rand.Float64()*2-1)*0.1
	return time.Duration(base * jitter)
}

const retentionInterval = time.Minute

// Run listens, rechecks claims, sweeps, enqueues schedules, and cleans up until
// ctx ends. It reads a drain with runtime.DrainDeadline(ctx).
func (b *Broker) Run(ctx context.Context) error {
	b.base.Store(&ctx)
	b.stopped.Store(false)

	var wg sync.WaitGroup
	for _, loop := range []func(context.Context){b.listen, b.recheck, b.scheduleLoop, b.sweepLoop, b.retentionLoop} {
		wg.Go(func() { loop(ctx) })
	}
	<-ctx.Done()
	wg.Wait()
	b.bg.Wait()

	b.stopped.Store(true)
	for _, qs := range b.states {
		qs.answerEmpty()
	}
	return nil
}

// draining reports whether this replica answers claims empty (D-867).
func (b *Broker) draining() bool {
	if b.stopped.Load() {
		return true
	}
	if p := b.base.Load(); p != nil {
		_, ok := runtime.DrainDeadline(*p)
		return ok
	}
	return false
}

// detached returns a context for work that must not die with one caller. It
// keeps the values of Run, so the drain stays readable.
func (b *Broker) detached() (context.Context, context.CancelFunc) {
	base := context.Background()
	if p := b.base.Load(); p != nil {
		base = context.WithoutCancel(*p)
	}
	return context.WithTimeout(base, 15*time.Second)
}

// listen holds the one LISTEN jobs connection of the replica (D-875). A
// notification starts a round for its queue. After every reconnect it starts a
// round for all queues, because notifications were lost meanwhile.
func (b *Broker) listen(ctx context.Context) {
	for ctx.Err() == nil {
		l, err := b.pool.Listen(ctx, "jobs")
		if err != nil {
			if ctx.Err() == nil {
				b.log.Warn("listen for jobs failed", "error", err)
			}
			sleep(ctx, time.Second)
			continue
		}
		b.nudge("")
		for {
			payload, err := l.Wait(ctx)
			if err != nil {
				if ctx.Err() == nil {
					b.log.Warn("the jobs listener broke", "error", err)
				}
				break
			}
			b.nudge(payload)
		}
		l.Close()
	}
}

// nudge starts a round for one queue, or for every queue when name is empty or unknown.
func (b *Broker) nudge(name string) {
	if qs, ok := b.states[name]; ok {
		b.nudgeQueue(qs)
		return
	}
	for _, qs := range b.states {
		b.nudgeQueue(qs)
	}
}

func (b *Broker) nudgeQueue(qs *queueState) {
	if !qs.hasWaiters() {
		return
	}
	b.bg.Add(1)
	go func() {
		defer b.bg.Done()
		b.runRound(qs)
	}()
}

// recheck finds jobs without a notification, and jobs whose run_at arrived.
// It also ends the waiting claims of a drain (D-867).
func (b *Broker) recheck(ctx context.Context) {
	t := time.NewTicker(b.cfg.ClaimRecheck)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
		for _, qs := range b.states {
			if b.draining() {
				qs.answerEmpty()
				continue
			}
			b.nudgeQueue(qs)
		}
	}
}

func sleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

// Get returns a job without its arguments and its lease token.
func (b *Broker) Get(ctx context.Context, r db.Reader, id uuid.UUID) (Job, error) {
	row, err := queries(r).GetJob(ctx, id)
	if errors.Is(err, pgx.ErrNoRows) {
		return Job{}, ErrNotFound
	}
	if err != nil {
		return Job{}, fmt.Errorf("broker: get job %s: %w", id, err)
	}
	failures, err := failuresOf(row.Errors)
	if err != nil {
		return Job{}, fmt.Errorf("broker: read the errors of job %s: %w", id, err)
	}
	return Job{
		ID:             row.ID,
		Queue:          row.Queue,
		Kind:           row.Kind,
		Priority:       jobs.Priority(row.Priority),
		State:          row.State,
		Attempt:        int(row.Attempt),
		MaxAttempts:    int(row.MaxAttempts),
		Timeout:        intervalDuration(row.Timeout),
		RunAt:          row.RunAt.Time,
		LeaseExpiresAt: row.LeaseExpiresAt.Time,
		Deadline:       row.Deadline.Time,
		Errors:         messagesOf(failures),
		Failures:       failures,
		Scope: jobs.Scope{
			Organisation: nullUUIDString(row.OrganisationID),
			Project:      nullUUIDString(row.ProjectID),
			Application:  nullUUIDString(row.ApplicationID),
		},
		RequiredRight: row.RequiredRight,
		PeriodStart:   row.PeriodStart.Time,
		CreatedAt:     row.CreatedAt.Time,
		FinishedAt:    row.FinishedAt.Time,
		UpdatedAt:     row.UpdatedAt.Time,
		Version:       row.Version,
	}, nil
}

func failuresOf(raw []byte) ([]Failure, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	var entries []struct {
		Attempt int       `json:"attempt"`
		Time    time.Time `json:"time"`
		Message string    `json:"message"`
	}
	if err := json.Unmarshal(raw, &entries); err != nil {
		return nil, err
	}
	var out []Failure
	for _, e := range entries {
		out = append(out, Failure{Attempt: e.Attempt, Time: e.Time, Message: e.Message})
	}
	return out, nil
}

func messagesOf(fs []Failure) []string {
	var msgs []string
	for _, f := range fs {
		msgs = append(msgs, f.Message)
	}
	return msgs
}

func intervalDuration(i pgtype.Interval) time.Duration {
	return time.Duration(i.Microseconds)*time.Microsecond + time.Duration(i.Days)*24*time.Hour
}

func nullUUIDString(u uuid.NullUUID) string {
	if !u.Valid {
		return ""
	}
	return u.UUID.String()
}

// queries returns the generated queries on a pool or a transaction. The
// generated New collides with broker.New, so the struct is built directly.
func queries(r db.Reader) *brokerdb.Queries { return brokerdb.New(r) }

// storeError turns a failed statement into the code that a caller may retry
// (unavailable) or must not (internal).
func storeError(err error) error {
	if err == nil {
		return nil
	}
	var ce *connect.Error
	if errors.As(err, &ce) {
		return err
	}
	var pg *pgconn.PgError
	if errors.As(err, &pg) {
		return connect.NewError(connect.CodeInternal, "the job store failed").WithCause(err)
	}
	return connect.NewError(connect.CodeUnavailable, "the job store is unavailable").WithCause(err)
}
