package catalog

import (
	"time"

	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	"konfidence.cloud/internal/jobs"
)

// Builds holds release builds. The builder handles them.
var Builds = jobs.Queue{Name: "builds", Owner: "builder"}

// BuildRelease runs one build, which makes a release from its sources (D-495).
var BuildRelease = jobs.NewKind[*jobsv1alpha1.BuildRelease](Builds).
	Timeout(15 * time.Minute).
	Attempts(10).
	Priority(jobs.PriorityNormal).
	Right("release.create")
