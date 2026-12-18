// Package jobs declares queues, kinds, and drafts, and holds the client library of subscribers.
package jobs

import (
	"reflect"
	"time"

	"google.golang.org/protobuf/proto"
)

// Queue is a named line of jobs. Exactly one component owns it (D-238).
type Queue struct {
	Name  string // lowercase words joined by "-", unique
	Owner string // the component that handles every kind of the queue
}

// Priority orders jobs of one queue. A lower value runs first (D-251).
type Priority int16

const (
	PriorityInteractive Priority = 1 // a person waits for the result
	PriorityRollout     Priority = 2 // a promotion in flight waits for it
	PriorityNormal      Priority = 3 // everything else
	PriorityBackground  Priority = 4 // expiry, sweeps, and cleanup
)

func (p Priority) valid() bool {
	return p >= PriorityInteractive && p <= PriorityBackground
}

// Kind is a type of job. Its builders return copies, so a declared Kind never changes.
type Kind[T proto.Message] struct {
	queue    Queue
	name     string
	timeout  time.Duration
	attempts int
	priority Priority
	right    string
}

// NewKind declares a kind of the queue. The full name of T names the kind.
// It panics when T has no message descriptor, so a bad declaration fails at program start.
func NewKind[T proto.Message](q Queue) Kind[T] {
	t := reflect.TypeFor[T]()
	if t.Kind() != reflect.Pointer {
		panic("jobs: the argument type of a kind must be a pointer to a generated message")
	}
	msg, ok := reflect.New(t.Elem()).Interface().(proto.Message)
	if !ok {
		panic("jobs: the argument type of a kind must be a Protobuf message")
	}
	return Kind[T]{queue: q, name: string(msg.ProtoReflect().Descriptor().FullName())}
}

// Timeout sets the run time of one attempt. It panics on a value of zero or less.
func (k Kind[T]) Timeout(d time.Duration) Kind[T] {
	if d <= 0 {
		panic("jobs: the timeout of a kind must be positive")
	}
	k.timeout = d
	return k
}

// Attempts sets how often a job of the kind runs before it is dead. It panics on a value of zero or less.
func (k Kind[T]) Attempts(n int) Kind[T] {
	if n <= 0 {
		panic("jobs: the attempts of a kind must be positive")
	}
	k.attempts = n
	return k
}

// Priority sets the default priority. It panics outside 1 to 4.
func (k Kind[T]) Priority(p Priority) Kind[T] {
	if !p.valid() {
		panic("jobs: the priority of a kind must be 1 to 4")
	}
	k.priority = p
	return k
}

// Right sets the right that starts the work of the kind. It panics on an empty name.
func (k Kind[T]) Right(name string) Kind[T] {
	if name == "" {
		panic("jobs: the right of a kind must not be empty")
	}
	k.right = name
	return k
}

// Name returns the full name of the argument message, such as "konfidence.jobs.v1alpha1.BuildRelease".
func (k Kind[T]) Name() string { return k.name }

// Queue returns the queue of the kind.
func (k Kind[T]) Queue() Queue { return k.queue }
