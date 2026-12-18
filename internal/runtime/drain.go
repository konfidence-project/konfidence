package runtime

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"time"
)

// drainWindow is the time from the start of a drain to the hard exit (§15).
const drainWindow = 30 * time.Second

type drainKey struct{}

// drainState carries the hard-exit time of a drain into every service context.
type drainState struct {
	deadline atomic.Pointer[time.Time]
}

func (s *drainState) begin() time.Time {
	t := time.Now().Add(drainWindow)
	s.deadline.Store(&t)
	return t
}

// DrainDeadline returns the time of the hard exit once the drain has started.
func DrainDeadline(ctx context.Context) (time.Time, bool) {
	s, _ := ctx.Value(drainKey{}).(*drainState)
	if s == nil {
		return time.Time{}, false
	}
	t := s.deadline.Load()
	if t == nil {
		return time.Time{}, false
	}
	return *t, true
}

// WithDrain returns a context whose drain starts when start runs (D-876).
// DrainDeadline of that context then returns the deadline.
func WithDrain(parent context.Context) (ctx context.Context, start func(deadline time.Time)) {
	s := &drainState{}
	return context.WithValue(parent, drainKey{}, s), func(deadline time.Time) {
		s.deadline.Store(&deadline)
	}
}

var errDrainOverrun = errors.New("drain did not finish within 30s")

// drain runs steps 1 to 5 of §15, without step 2: P1 has no bridge calls to
// hold and no job claims to answer. reason is why the drain started: nil after
// a signal, the failure otherwise. It also tears down a process that failed
// halfway through its start, so every field it touches may be nil.
func (p *process) drain(reason error) error {
	deadline := p.drainState.begin()
	p.draining.Store(true)
	p.stopPolling()

	ctx, cancel := context.WithDeadline(context.Background(), deadline)
	defer cancel()

	// Step 3: stop accepting, let calls in flight finish.
	var wg sync.WaitGroup
	for _, l := range p.listeners {
		wg.Go(func() {
			if err := l.srv.Shutdown(ctx); err != nil {
				_ = l.srv.Close()
			}
		})
	}
	wg.Wait()

	// Step 4: everything but the core, then the core (4a), so in-process
	// releases of the first group still reach it.
	for _, core := range []bool{false, true} {
		for _, s := range p.services {
			if (s.name == coreName) == core {
				s.cancel()
			}
		}
		for _, s := range p.services {
			if (s.name == coreName) != core {
				continue
			}
			select {
			case <-s.done:
			case <-ctx.Done():
			}
		}
	}

	p.stopCerts()
	if p.ops != nil {
		if err := p.ops.Shutdown(ctx); err != nil {
			_ = p.ops.Close()
		}
	}
	if p.meters != nil {
		_ = p.meters.Shutdown(ctx)
	}

	if ctx.Err() != nil {
		return errors.Join(reason, errDrainOverrun)
	}
	return reason
}
