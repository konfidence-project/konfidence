// Package jobstest runs the shared rows of jobs spec section 15 against every
// implementation of the job queue: the broker and the fake job queue.
package jobstest

import (
	"time"

	"github.com/onsi/ginkgo/v2"
	"google.golang.org/protobuf/types/known/wrapperspb"

	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/runtime"
)

// Config holds the settings that a driver hands to its implementation.
// Run fills every field before it calls the constructor of a driver.
type Config struct {
	LeaseTime time.Duration                   // 2 s unless a row sets it
	ClaimWait time.Duration                   // 100 ms unless a row sets it
	Backoff   func(attempt int) time.Duration // no delay unless a row sets it
	Sweep     time.Duration                   // 200 ms unless a row sets it
	Queues    []jobs.Queue                    // Queues() of this package
}

// Job is what a row reads of one stored job.
type Job struct {
	State   string   // "available", "leased", "completed", or "dead"
	Attempt int      // attempts started and counted
	Errors  []string // one public message per failed attempt
}

// Driver hides the implementation from the rows (D-865).
// Enqueue, Get, and Retry fail the test on an error.
type Driver interface {
	Enqueue(d jobs.Draft) string // stores one draft and returns the ID of its job
	Get(id string) Job
	Retry(id string) // as RetryJob does for a dead job
	Env(component string) runtime.Env
	Start(svc runtime.Service) (stop func())
}

// The test kinds live here and never in the catalog (D-855). Each uses its own
// well-known wrapper message, because the message names the kind.
var (
	builds = jobs.Queue{Name: "builds", Owner: "builder"}
	scans  = jobs.Queue{Name: "scans", Owner: "scanner"}
	// scanSweeps carries the catalog schedule, which a broker validates against its queues (D-862).
	scanSweeps = jobs.Queue{Name: "scan-sweeps", Owner: "scanner"}

	// buildRelease is the build of a release, as the builder runs it.
	buildRelease = jobs.NewKind[*wrapperspb.StringValue](builds).
			Timeout(time.Minute).
			Attempts(10).
			Priority(jobs.PriorityNormal).
			Right("release.create")

	// packageRelease is a kind that only a newer builder handles.
	packageRelease = jobs.NewKind[*wrapperspb.BytesValue](builds).
			Timeout(time.Minute).
			Attempts(10).
			Priority(jobs.PriorityNormal).
			Right("release.create")

	// hungBuild is a build with a deadline of 1 s, so a row sees it hang quickly.
	hungBuild = jobs.NewKind[*wrapperspb.UInt64Value](builds).
			Timeout(time.Second).
			Attempts(2).
			Priority(jobs.PriorityNormal).
			Right("release.create")

	// scanRepository is a scan, which only the scanner runs.
	scanRepository = jobs.NewKind[*wrapperspb.Int64Value](scans).
			Timeout(time.Minute).
			Attempts(3).
			Priority(jobs.PriorityNormal).
			Right("repository.scan")
)

// Queues returns the queue builds of the builder and scans of the scanner.
func Queues() []jobs.Queue {
	return []jobs.Queue{builds, scans, scanSweeps}
}

func defaultConfig() Config {
	return Config{
		LeaseTime: 2 * time.Second,
		ClaimWait: 100 * time.Millisecond,
		Backoff:   func(int) time.Duration { return 0 },
		Sweep:     200 * time.Millisecond,
		Queues:    Queues(),
	}
}

// Run declares a Ginkgo container with every shared row. Each row creates its
// own driver through newDriver, so no row sees the jobs of another.
func Run(newDriver func(Config) Driver) {
	ginkgo.Describe("The job queue", func() {
		declareRows(func() Driver { return newDriver(defaultConfig()) })
	})
}
