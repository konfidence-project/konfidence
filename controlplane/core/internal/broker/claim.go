package broker

import (
	"context"
	brokerdb "konfidence.cloud/controlplane/core/internal/broker/internal/broker"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/anypb"
	"google.golang.org/protobuf/types/known/durationpb"

	jobsv1 "konfidence.cloud/api/konfidence/internalapi/jobs/v1"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/internal/runtime"
)

// maxClaimRows bounds one round, because no server-side limit exists yet (jobs spec section 17).
const maxClaimRows = 1000

// waiter is one claim that waits for jobs.
type waiter struct {
	kinds    map[string]struct{}
	capacity int

	mu     sync.Mutex
	done   bool // answered or abandoned
	leases []*jobsv1.Lease
	ready  chan struct{}
}

// deliver answers the claim. It reports false when the claim is gone already.
func (w *waiter) deliver(ls []*jobsv1.Lease) bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	if w.done {
		return false
	}
	w.done, w.leases = true, ls
	close(w.ready)
	return true
}

// finish ends the claim and returns what was delivered until now.
func (w *waiter) finish() []*jobsv1.Lease {
	w.mu.Lock()
	defer w.mu.Unlock()
	w.done = true
	return w.leases
}

func (w *waiter) isDone() bool {
	w.mu.Lock()
	defer w.mu.Unlock()
	return w.done
}

// queueState holds the waiting claims of one queue, in arrival order.
type queueState struct {
	name string

	mu      sync.Mutex
	waiters []*waiter

	roundMu sync.Mutex  // one round per queue at a time (jobs spec section 9)
	again   atomic.Bool // a claim arrived while a round ran
}

func (qs *queueState) add(w *waiter) {
	qs.mu.Lock()
	defer qs.mu.Unlock()
	qs.waiters = append(qs.waiters, w)
}

func (qs *queueState) remove(w *waiter) {
	qs.mu.Lock()
	defer qs.mu.Unlock()
	qs.waiters = slices.DeleteFunc(qs.waiters, func(o *waiter) bool { return o == w })
}

func (qs *queueState) hasWaiters() bool {
	qs.mu.Lock()
	defer qs.mu.Unlock()
	return len(qs.waiters) > 0
}

// snapshot returns the live waiters in arrival order.
func (qs *queueState) snapshot() []*waiter {
	qs.mu.Lock()
	defer qs.mu.Unlock()
	qs.waiters = slices.DeleteFunc(qs.waiters, (*waiter).isDone)
	return slices.Clone(qs.waiters)
}

// answerEmpty ends every waiting claim of the queue with no lease.
func (qs *queueState) answerEmpty() {
	qs.mu.Lock()
	ws := qs.waiters
	qs.waiters = nil
	qs.mu.Unlock()
	for _, w := range ws {
		w.deliver(nil)
	}
}

// claim answers Claim of jobs spec section 8.
func (b *Broker) claim(ctx context.Context, req *jobsv1.ClaimRequest) (*jobsv1.ClaimResponse, error) {
	if len(req.GetKinds()) == 0 || req.GetCapacity() == 0 {
		return nil, connect.NewError(connect.CodeInvalidArgument, "a claim names at least one kind and a capacity of at least 1")
	}
	q, ok := b.queues[req.GetQueue()]
	if !ok {
		return nil, connect.NewError(connect.CodeInvalidArgument, "unknown queue "+req.GetQueue())
	}
	if !slices.Contains(runtime.CallerComponents(ctx), q.Owner) {
		return nil, connect.NewError(connect.CodePermissionDenied, "the caller does not own the queue "+q.Name)
	}
	if b.draining() {
		return &jobsv1.ClaimResponse{}, nil
	}

	w := &waiter{
		kinds:    make(map[string]struct{}, len(req.GetKinds())),
		capacity: int(min(req.GetCapacity(), maxClaimRows)),
		ready:    make(chan struct{}),
	}
	for _, k := range req.GetKinds() {
		w.kinds[k] = struct{}{}
	}
	qs := b.states[q.Name]
	qs.add(w)
	defer qs.remove(w)
	b.runRound(qs)

	timer := time.NewTimer(b.cfg.ClaimWait)
	defer timer.Stop()
	select {
	case <-w.ready:
	case <-timer.C:
	case <-ctx.Done():
	}
	return &jobsv1.ClaimResponse{Leases: w.finish()}, nil
}

// runRound runs one claim round of a queue, or asks the running round to run
// again when it started before this claim arrived.
func (b *Broker) runRound(qs *queueState) {
	if !qs.roundMu.TryLock() {
		qs.again.Store(true)
		return
	}
	for {
		qs.again.Store(false)
		b.round(qs)
		qs.roundMu.Unlock()
		if !qs.again.Load() || !qs.roundMu.TryLock() {
			return
		}
	}
}

// round hands rows to the waiting claims in arrival order and leases only the
// rows it handed out (jobs spec section 9).
func (b *Broker) round(qs *queueState) {
	ws := qs.snapshot()
	if len(ws) == 0 {
		return
	}
	if b.draining() {
		qs.answerEmpty()
		return
	}

	var kinds []string
	total := 0
	for _, w := range ws {
		for k := range w.kinds {
			if !slices.Contains(kinds, k) {
				kinds = append(kinds, k)
			}
		}
		total += w.capacity
	}
	total = min(total, maxClaimRows)

	ctx, cancel := b.detached()
	defer cancel()

	var delivered map[*waiter][]*jobsv1.Lease
	err := b.pool.InTx(ctx, db.TxOptions{}, func(ctx context.Context, tx db.Tx) error {
		delivered = nil
		q := queries(tx)
		rows, err := q.ClaimCandidates(ctx, brokerdb.ClaimCandidatesParams{MaxRows: int32(total), Queue: qs.name, Kinds: kinds})
		if err != nil {
			return err
		}
		remaining := make(map[*waiter]int, len(ws))
		for _, w := range ws {
			remaining[w] = w.capacity
		}
		owner := map[uuid.UUID]*waiter{}
		var ids, tokens []uuid.UUID
		for _, row := range rows {
			for _, w := range ws {
				if _, ok := w.kinds[row.Kind]; ok && remaining[w] > 0 {
					remaining[w]--
					owner[row.ID] = w
					ids = append(ids, row.ID)
					tokens = append(tokens, uuid.New())
					break
				}
			}
		}
		if len(ids) == 0 {
			return nil
		}
		leased, err := q.LeaseJobs(ctx, brokerdb.LeaseJobsParams{LeaseSeconds: b.cfg.LeaseTime.Seconds(), Ids: ids, Tokens: tokens})
		if err != nil {
			return err
		}
		// Fairness of D-852: the turn of an organisation moves in the transaction of its lease.
		if err := q.RecordTurns(ctx, ids); err != nil {
			return err
		}
		delivered = make(map[*waiter][]*jobsv1.Lease)
		for _, row := range leased {
			info, err := q.GetLeasedJob(ctx, row.ID)
			if err != nil {
				return err
			}
			// The database clock set both times, so their difference is the time left.
			start := row.LeaseExpiresAt.Time.Add(-b.cfg.LeaseTime)
			w := owner[row.ID]
			delivered[w] = append(delivered[w], &jobsv1.Lease{
				Ref:         &jobsv1.LeaseRef{JobId: row.ID.String(), Token: row.LeaseToken.UUID.String()},
				Args:        &anypb.Any{TypeUrl: "type.googleapis.com/" + row.Kind, Value: row.Args},
				Attempt:     uint32(row.Attempt),
				MaxAttempts: uint32(info.MaxAttempts),
				LeaseTime:   durationpb.New(b.cfg.LeaseTime),
				TimeLeft:    durationpb.New(row.Deadline.Time.Sub(start)),
			})
		}
		return nil
	})
	if err != nil {
		b.log.Warn("claim round failed", "queue", qs.name, "error", err)
		return
	}
	for w, ls := range delivered {
		if !w.deliver(ls) {
			// The claim left before its answer arrived. Releasing keeps the attempt.
			b.release(ctx, ls)
		}
		qs.remove(w)
	}
}

// release hands leases back that no claim received.
func (b *Broker) release(ctx context.Context, ls []*jobsv1.Lease) {
	q := queries(b.pool)
	for _, l := range ls {
		id, token, err := parseRef(l.GetRef())
		if err != nil {
			continue
		}
		if _, err := q.ReleaseJob(ctx, brokerdb.ReleaseJobParams{ID: id, LeaseToken: token}); err != nil {
			b.log.Warn("release of an unclaimed lease failed", "job", id, "error", err)
		}
	}
}
