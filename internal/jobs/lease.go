package jobs

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"runtime/debug"
	"strings"
	"sync"
	"time"

	"connectrpc.com/connect/v2"

	jobsv1 "konfidence.cloud/api/konfidence/internalapi/jobs/v1"
	"konfidence.cloud/internal/runtime"
)

var (
	errLeaseLost = errors.New("the core named the lease as lost")
	errDrain     = errors.New("the drain cancelled the handler")
	errDeadline  = errors.New("the handler ran past its deadline")
)

// panicError carries a recovered panic. Its stack stays in the log (D-838).
type panicError struct {
	value any
	stack []byte
}

func (e panicError) Error() string { return fmt.Sprintf("the handler panicked: %v", e.value) }

// held is a lease whose handler runs.
type held struct {
	ref    *jobsv1.LeaseRef
	cancel context.CancelCauseFunc
}

// leases tracks the leases that the heartbeat extends.
type leases struct {
	mu        sync.Mutex
	held      map[string]held
	leaseTime time.Duration // the newest lease time that the core named
	first     chan struct{} // wakes the heartbeat when the first lease arrives
}

func newLeases() *leases {
	return &leases{held: map[string]held{}, first: make(chan struct{}, 1)}
}

func (l *leases) add(h held, leaseTime time.Duration) {
	l.mu.Lock()
	l.held[h.ref.GetJobId()] = h
	if leaseTime > 0 {
		l.leaseTime = leaseTime
	}
	l.mu.Unlock()
	select {
	case l.first <- struct{}{}:
	default:
	}
}

func (l *leases) remove(id string) {
	l.mu.Lock()
	delete(l.held, id)
	l.mu.Unlock()
}

func (l *leases) snapshot() ([]*jobsv1.LeaseRef, time.Duration) {
	l.mu.Lock()
	defer l.mu.Unlock()
	refs := make([]*jobsv1.LeaseRef, 0, len(l.held))
	for _, h := range l.held {
		refs = append(refs, h.ref)
	}
	return refs, l.leaseTime
}

// markLost cancels the handlers that the core named lost and forgets them.
func (l *leases) markLost(lost []*jobsv1.LeaseRef) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, ref := range lost {
		if h, ok := l.held[ref.GetJobId()]; ok && h.ref.GetToken() == ref.GetToken() {
			h.cancel(errLeaseLost)
			delete(l.held, ref.GetJobId())
		}
	}
}

// heartbeat sends one Heartbeat for all leases each third of the lease time
// until ctx ends. A failed call never cancels a handler: the core fences its
// result (§7.1), and the next beat may succeed.
func (s *service) heartbeat(ctx context.Context) {
	for {
		_, leaseTime := s.leases.snapshot()
		if leaseTime <= 0 {
			select {
			case <-s.leases.first:
				continue
			case <-ctx.Done():
				return
			}
		}
		if !sleep(ctx, leaseTime/3) {
			return
		}
		refs, _ := s.leases.snapshot()
		if len(refs) == 0 {
			continue
		}
		callCtx, cancel := context.WithTimeout(ctx, leaseTime)
		res, err := s.client.Heartbeat(callCtx, &jobsv1.HeartbeatRequest{Leases: refs})
		cancel()
		if err != nil {
			if ctx.Err() == nil {
				s.log.Warn("heartbeat failed", "leases", len(refs), "error", err)
			}
			continue
		}
		s.leases.markLost(res.GetLost())
		if d := res.GetLeaseTime().AsDuration(); d > 0 {
			s.leases.mu.Lock()
			s.leases.leaseTime = d
			s.leases.mu.Unlock()
		}
	}
}

// start runs the handler of one lease. The caller has already taken the slot,
// which stays taken until the handler returns, also after a deadline (D-849).
func (s *service) start(ctx context.Context, q *queueState, l *jobsv1.Lease, release func()) {
	id := l.GetRef().GetJobId()
	typeURL := l.GetArgs().GetTypeUrl()
	h, ok := s.handlers[typeURL[strings.LastIndex(typeURL, "/")+1:]]
	log := s.log.With("queue", q.queue.Name, "job", id, "attempt", l.GetAttempt())
	if !ok {
		// The claim names only handled kinds, so this is a broker fault.
		log.Error("the core leased a kind without a handler", "type", l.GetArgs().GetTypeUrl())
		s.complete(ctx, failRequest(l.GetRef(), s.fixedMessage(id)), log)
		release()
		return
	}

	// time_left counts on the monotonic clock of this process (D-260).
	timeLeft := l.GetTimeLeft().AsDuration()
	deadline := time.Now().Add(timeLeft)

	base, cancelCause := context.WithCancelCause(runtime.WithLease(ctx, id, l.GetRef().GetToken()))
	hctx, cancelDeadline := context.WithDeadlineCause(base, deadline, errDeadline)
	s.leases.add(held{ref: l.GetRef(), cancel: cancelCause}, l.GetLeaseTime().AsDuration())

	done := make(chan error, 1)
	go func() {
		defer func() {
			if r := recover(); r != nil {
				done <- panicError{value: r, stack: debug.Stack()}
			}
		}()
		done <- h.run(hctx, l)
	}()

	go func() {
		defer release()
		defer cancelCause(nil)
		defer cancelDeadline()
		defer s.leases.remove(id)

		timer := time.NewTimer(time.Until(deadline))
		defer timer.Stop()

		select {
		case err := <-done:
			s.report(ctx, l.GetRef(), hctx, err, timeLeft, log)
		case <-timer.C:
			// Report at the deadline even when the handler ignores its context.
			s.leases.remove(id)
			log.Warn("the handler ran past its deadline", "deadline", deadlineText(timeLeft))
			s.complete(ctx, failRequest(l.GetRef(), deadlineMessage(timeLeft)), log)
			cancelCause(errDeadline)
			if err := <-done; err != nil {
				log.Debug("the handler returned after its deadline", "error", err)
			}
		}
	}()
}

// report maps the result of a handler to its outcome (§7.2).
func (s *service) report(ctx context.Context, ref *jobsv1.LeaseRef, hctx context.Context, err error, timeLeft time.Duration, log *slog.Logger) {
	cause := context.Cause(hctx)
	if err != nil {
		var p panicError
		if errors.As(err, &p) {
			log.Error("the handler panicked", "panic", p.value, "stack", string(p.stack))
		} else {
			log.Error("the handler failed", "error", err)
		}
	}
	switch {
	case errors.Is(cause, errLeaseLost):
		// Another subscriber or the sweep holds the job now. Nothing to report.
		log.Warn("the lease is lost, the attempt is dropped")
	case err == nil:
		s.complete(ctx, &jobsv1.CompleteRequest{Lease: ref, Outcome: &jobsv1.CompleteRequest_Ack{Ack: &jobsv1.Ack{}}}, log)
	case errors.Is(cause, errDrain):
		s.complete(ctx, &jobsv1.CompleteRequest{Lease: ref, Outcome: &jobsv1.CompleteRequest_Release{Release: &jobsv1.Release{}}}, log)
	case errors.Is(cause, errDeadline):
		s.complete(ctx, failRequest(ref, deadlineMessage(timeLeft)), log)
	case IsGiveUp(err):
		s.complete(ctx, &jobsv1.CompleteRequest{Lease: ref, Outcome: &jobsv1.CompleteRequest_GiveUp{GiveUp: &jobsv1.GiveUp{Message: s.message(ref.GetJobId(), err)}}}, log)
	default:
		s.complete(ctx, failRequest(ref, s.message(ref.GetJobId(), err)), log)
	}
}

func failRequest(ref *jobsv1.LeaseRef, msg string) *jobsv1.CompleteRequest {
	return &jobsv1.CompleteRequest{Lease: ref, Outcome: &jobsv1.CompleteRequest_Fail{Fail: &jobsv1.Fail{Message: msg}}}
}

// message is the only text that leaves the subscriber (D-267).
func (s *service) message(id string, err error) string {
	if text, ok := PublicText(err); ok {
		return text
	}
	return s.fixedMessage(id)
}

func (s *service) fixedMessage(id string) string {
	return fmt.Sprintf("the handler failed; see the log of %s, job %s", s.name, id)
}

// deadlineMessage writes the timeout of the kind. The lease names the time left,
// which is the timeout minus the time of the claim, so it rounds to the unit
// that a declared timeout uses.
func deadlineMessage(timeLeft time.Duration) string {
	return "the handler ran past its deadline of " + deadlineText(timeLeft)
}

func deadlineText(timeLeft time.Duration) string {
	if timeLeft >= time.Second {
		return timeLeft.Round(time.Second).String()
	}
	return timeLeft.Round(time.Millisecond).String()
}

// complete reports an outcome and retries it on unavailable with the backoff of §7.
// The same outcome is safe to send twice (§8).
func (s *service) complete(ctx context.Context, req *jobsv1.CompleteRequest, log *slog.Logger) {
	var b backoff
	for {
		_, err := s.client.Complete(ctx, req)
		if err == nil {
			return
		}
		switch connect.CodeOf(err) {
		case connect.CodeUnavailable:
			if !sleep(ctx, b.next()) {
				log.Error("giving up on reporting the outcome", "error", err)
				return
			}
		case connect.CodeAborted:
			log.Warn("the lease is lost, the attempt is dropped", "error", err)
			return
		default:
			log.Error("report the outcome", "error", err)
			return
		}
	}
}

// cancelAll cancels every running handler with cause.
func (l *leases) cancelAll(cause error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, h := range l.held {
		h.cancel(cause)
	}
}
