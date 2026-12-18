package jobs

import (
	"context"
	"errors"
	"log/slog"
	"math/rand/v2"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	jobsv1 "konfidence.cloud/api/konfidence/internalapi/jobs/v1"
	"konfidence.cloud/api/konfidence/internalapi/jobs/v1/jobsv1connect"
	"konfidence.cloud/internal/runtime"
)

const (
	backoffMin = 100 * time.Millisecond
	backoffMax = 10 * time.Second

	// drainMargin is the time before the drain deadline at which the service
	// cancels the handlers that still run (D-262).
	drainMargin = 5 * time.Second

	// shortClaim marks an empty answer that came back without a claim wait.
	// The client cannot see the claim wait of the core, so it treats an answer
	// below this as a refusal and backs off (§7).
	shortClaim = 50 * time.Millisecond
)

// backoff doubles from 100 ms to 10 s, with jitter.
type backoff struct{ cur time.Duration }

func (b *backoff) next() time.Duration {
	switch b.cur {
	case 0:
		b.cur = backoffMin
	default:
		b.cur = min(b.cur*2, backoffMax)
	}
	// Between half and the full step, so replicas of a subscriber spread out.
	return b.cur/2 + rand.N(b.cur/2+1)
}

func (b *backoff) reset() { b.cur = 0 }

// sleep waits d and reports false when ctx ended first.
func sleep(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-ctx.Done():
		return false
	}
}

// queueState holds the free capacity of one subscribed queue.
type queueState struct {
	queue    Queue
	capacity int
	kinds    []string

	mu       sync.Mutex
	inflight int
	wake     chan struct{} // a slot became free
}

func (q *queueState) free() int {
	q.mu.Lock()
	defer q.mu.Unlock()
	return q.capacity - q.inflight
}

func (q *queueState) take() {
	q.mu.Lock()
	q.inflight++
	q.mu.Unlock()
}

func (q *queueState) release() {
	q.mu.Lock()
	q.inflight--
	q.mu.Unlock()
	select {
	case q.wake <- struct{}{}:
	default:
	}
}

type service struct {
	name     string
	log      *slog.Logger
	client   jobsv1connect.JobServiceClient
	queues   []*queueState
	handlers map[string]Handler
	leases   *leases
	running  atomic.Bool
}

func newService(s Subscription) *service {
	svc := &service{
		name:     s.env.Name,
		log:      s.env.Logger,
		client:   jobsv1connect.NewJobServiceClient(s.env.Core),
		handlers: make(map[string]Handler, len(s.handlers)),
		leases:   newLeases(),
	}
	if svc.log == nil {
		svc.log = slog.New(slog.DiscardHandler)
	}
	for _, q := range s.queues {
		qs := &queueState{queue: q.queue, capacity: q.capacity, wake: make(chan struct{}, 1)}
		for _, h := range s.handlers {
			if h.queue.Name == q.queue.Name {
				qs.kinds = append(qs.kinds, h.kind)
			}
		}
		slices.Sort(qs.kinds)
		svc.queues = append(svc.queues, qs)
	}
	for _, h := range s.handlers {
		svc.handlers[h.kind] = h
	}
	return svc
}

// Ready returns nil while the service claims.
func (s *service) Ready() error {
	if !s.running.Load() {
		return errors.New("the job subscriber does not run")
	}
	return nil
}

// Run claims and handles until ctx ends, then drains as §13 states.
func (s *service) Run(ctx context.Context) error {
	// Handlers outlive ctx for the drain, so they run on a context that only
	// the end of Run cancels. It keeps the values of ctx, such as the drain.
	work, stopWork := context.WithCancel(context.WithoutCancel(ctx))
	defer stopWork()

	s.running.Store(true)
	defer s.running.Store(false)

	go s.heartbeat(work)

	var handlers, claims sync.WaitGroup
	for _, q := range s.queues {
		claims.Go(func() { s.claimLoop(ctx, work, q, &handlers) })
	}
	<-ctx.Done()
	s.running.Store(false)
	claims.Wait()

	// Step 2 and 3 of §13: handlers run until 5 s before the drain deadline,
	// then the service cancels the rest and releases them.
	hardStop := time.Now().Add(drainMargin)
	cutoff := time.Now()
	if dl, ok := runtime.DrainDeadline(ctx); ok {
		cutoff, hardStop = dl.Add(-drainMargin), dl
	}
	finished := make(chan struct{})
	go func() { handlers.Wait(); close(finished) }()

	select {
	case <-finished:
		return nil
	case <-time.After(time.Until(cutoff)):
	}
	s.leases.cancelAll(errDrain)
	select {
	case <-finished:
	case <-time.After(time.Until(hardStop)):
		s.log.Warn("handlers still run at the drain deadline")
	}
	return nil
}

// claimLoop claims for one queue, only while it has free capacity.
func (s *service) claimLoop(ctx, work context.Context, q *queueState, handlers *sync.WaitGroup) {
	var b backoff
	for ctx.Err() == nil {
		free := q.free()
		if free < 1 {
			select {
			case <-q.wake:
				continue
			case <-ctx.Done():
				return
			}
		}
		started := time.Now()
		res, err := s.client.Claim(ctx, &jobsv1.ClaimRequest{
			Queue:    q.queue.Name,
			Kinds:    q.kinds,
			Capacity: uint32(free),
		})
		if ctx.Err() != nil {
			return
		}
		if err != nil {
			s.log.Warn("claim failed", "queue", q.queue.Name, "error", err)
			if !sleep(ctx, b.next()) {
				return
			}
			continue
		}
		if len(res.GetLeases()) == 0 {
			if time.Since(started) < shortClaim && !sleep(ctx, b.next()) {
				return
			}
			continue
		}
		b.reset()
		for _, l := range res.GetLeases() {
			q.take()
			handlers.Add(1)
			s.start(work, q, l, func() {
				q.release()
				handlers.Done()
			})
		}
	}
}
