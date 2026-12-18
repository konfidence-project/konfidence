package jobs

import (
	"errors"
	"fmt"
	"time"

	"google.golang.org/protobuf/proto"
)

// Draft is a job that the core has not stored yet. Its builders return copies.
type Draft struct {
	queue       string
	kind        string
	args        []byte
	argsErr     error
	priority    Priority
	maxAttempts int
	timeout     time.Duration
	runAt       time.Time
	scope       Scope
	right       string
}

// Scope names the organisation, project, and application of a job. All three empty means the whole installation (D-252).
type Scope struct {
	Organisation string
	Project      string
	Application  string
}

// Record is a draft in the form that the broker stores.
type Record struct {
	Queue       string
	Kind        string
	Args        []byte // Protobuf binary (D-241)
	Priority    Priority
	MaxAttempts int
	Timeout     time.Duration
	RunAt       time.Time // zero means now
	Scope       Scope
	Right       string
}

// Job returns a draft of the kind. A kind that misses a declaration fails at Record.
func (k Kind[T]) Job(args T) Draft {
	d := Draft{
		queue:       k.queue.Name,
		kind:        k.name,
		priority:    k.priority,
		maxAttempts: k.attempts,
		timeout:     k.timeout,
		right:       k.right,
	}
	// A nil message marshals to nothing, which is a valid empty message.
	d.args, d.argsErr = proto.MarshalOptions{Deterministic: true}.Marshal(args)
	return d
}

// Priority overrides the priority of the kind. It panics outside 1 to 4.
func (d Draft) Priority(p Priority) Draft {
	if !p.valid() {
		panic("jobs: the priority of a draft must be 1 to 4")
	}
	d.priority = p
	return d
}

// After delays the start by delay from the time of the enqueue. The broker resolves it with its own clock.
func (d Draft) After(delay time.Duration) Draft {
	d.runAt = time.Now().Add(delay)
	return d
}

// At sets the earliest start.
func (d Draft) At(t time.Time) Draft {
	d.runAt = t
	return d
}

// Scope sets the scope of the job.
func (d Draft) Scope(s Scope) Draft {
	d.scope = s
	return d
}

// Record checks the draft and returns what the broker stores. It is for the broker only.
func (d Draft) Record() (Record, error) {
	switch {
	case d.argsErr != nil:
		return Record{}, fmt.Errorf("encode the arguments of %s: %w", d.kind, d.argsErr)
	case d.queue == "" || d.kind == "":
		return Record{}, errors.New("the draft belongs to no kind")
	case d.timeout <= 0 || d.maxAttempts <= 0 || !d.priority.valid() || d.right == "":
		return Record{}, fmt.Errorf("the kind %s must declare timeout, attempts, priority, and right", d.kind)
	}
	s := d.scope
	if s.Project != "" && s.Organisation == "" {
		return Record{}, errors.New("the scope has a project but no organisation")
	}
	if s.Application != "" && s.Project == "" {
		return Record{}, errors.New("the scope has an application but no project")
	}
	// D-841: the core stores no applications yet.
	if s.Application != "" {
		return Record{}, errors.New("the scope names an application, which the core does not store yet")
	}
	return Record{
		Queue:       d.queue,
		Kind:        d.kind,
		Args:        d.args,
		Priority:    d.priority,
		MaxAttempts: d.maxAttempts,
		Timeout:     d.timeout,
		RunAt:       d.runAt,
		Scope:       s,
		Right:       d.right,
	}, nil
}
