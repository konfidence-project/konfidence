package jobs

import (
	"context"
	"errors"
	"fmt"
	"reflect"
	"slices"
	"time"

	"google.golang.org/protobuf/proto"

	jobsv1 "konfidence.cloud/api/konfidence/internalapi/jobs/v1"
	"konfidence.cloud/internal/runtime"
)

// Job is one attempt of a job, as a handler sees it.
type Job[T proto.Message] struct {
	ID          string
	Args        T
	Attempt     int // 1 on the first run
	MaxAttempts int
}

// Handler binds a function to one kind. Build it with Kind.With.
type Handler struct {
	kind    string
	queue   Queue
	timeout time.Duration // of the kind, for the deadline message (§7.2)
	run     func(ctx context.Context, lease *jobsv1.Lease) error
}

// With binds fn to the kind. It is a method of Kind because a Go method cannot
// take its own type parameter, so a handler of another argument type does not compile.
func (k Kind[T]) With(fn func(context.Context, Job[T]) error) Handler {
	h := Handler{kind: k.name, queue: k.queue, timeout: k.timeout}
	if fn == nil {
		return h
	}
	h.run = func(ctx context.Context, l *jobsv1.Lease) error {
		args := reflect.New(reflect.TypeFor[T]().Elem()).Interface().(T)
		if err := proto.Unmarshal(l.GetArgs().GetValue(), args); err != nil {
			// The same bytes fail the same way on every attempt.
			return GiveUp(fmt.Errorf("decode the arguments of %s: %w", k.name, err))
		}
		return fn(ctx, Job[T]{
			ID:          l.GetRef().GetJobId(),
			Args:        args,
			Attempt:     int(l.GetAttempt()),
			MaxAttempts: int(l.GetMaxAttempts()),
		})
	}
	return h
}

type subscribedQueue struct {
	queue    Queue
	capacity int
}

// Subscription declares what a component claims and handles. Its builders return copies.
type Subscription struct {
	env      runtime.Env
	queues   []subscribedQueue
	handlers []Handler
}

// Subscribe starts a subscription of the component of env.
func Subscribe(env runtime.Env) Subscription {
	return Subscription{env: env}
}

// Queue claims from q with at most capacity jobs at once.
func (s Subscription) Queue(q Queue, capacity int) Subscription {
	s.queues = append(slices.Clip(s.queues), subscribedQueue{queue: q, capacity: capacity})
	return s
}

// Handle adds the handler of one kind.
func (s Subscription) Handle(h Handler) Subscription {
	s.handlers = append(slices.Clip(s.handlers), h)
	return s
}

// Build checks the subscription and returns the service that runs it.
func (s Subscription) Build() (runtime.Service, error) {
	var errs []error
	if s.env.Core == nil {
		errs = append(errs, errors.New("the environment has no core client"))
	}
	if len(s.queues) == 0 {
		errs = append(errs, errors.New("the subscription names no queue"))
	}
	queues := make(map[string]bool, len(s.queues))
	for _, q := range s.queues {
		switch {
		case q.queue.Owner != s.env.Name:
			errs = append(errs, fmt.Errorf("the queue %s belongs to %s, not to %s", q.queue.Name, q.queue.Owner, s.env.Name))
		case q.capacity < 1:
			errs = append(errs, fmt.Errorf("the queue %s has a capacity of %d, which is below 1", q.queue.Name, q.capacity))
		case queues[q.queue.Name]:
			errs = append(errs, fmt.Errorf("the queue %s is named twice", q.queue.Name))
		}
		queues[q.queue.Name] = true
	}
	kinds := make(map[string]bool, len(s.handlers))
	for _, h := range s.handlers {
		switch {
		case h.run == nil:
			errs = append(errs, fmt.Errorf("the handler of %q has no function", h.kind))
		case !queues[h.queue.Name]:
			errs = append(errs, fmt.Errorf("the kind %s belongs to the queue %s, which the subscription does not claim", h.kind, h.queue.Name))
		case kinds[h.kind]:
			errs = append(errs, fmt.Errorf("the kind %s has two handlers", h.kind))
		}
		kinds[h.kind] = true
	}
	if err := errors.Join(errs...); err != nil {
		return nil, fmt.Errorf("subscribe %s: %w", s.env.Name, err)
	}
	return newService(s), nil
}
