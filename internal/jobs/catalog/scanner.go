package catalog

import (
	"time"

	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	"konfidence.cloud/internal/jobs"
)

// ScanSweeps holds the sweeps that look for due repositories. The scanner handles them.
var ScanSweeps = jobs.Queue{Name: "scan-sweeps", Owner: "scanner"}

// Scans holds the scans of single repositories. The scanner handles them.
var Scans = jobs.Queue{Name: "scans", Owner: "scanner"}

// SweepRepositories starts the scans of every due repository. Its jobs carry an empty scope.
var SweepRepositories = jobs.NewKind[*jobsv1alpha1.SweepRepositories](ScanSweeps).
	Timeout(30 * time.Second).
	Attempts(3).
	Priority(jobs.PriorityBackground).
	Right("installation.operate")

// ScanRepository scans one repository for the tips of the refs that its applications name.
var ScanRepository = jobs.NewKind[*jobsv1alpha1.ScanRepository](Scans).
	Timeout(3 * time.Minute).
	Attempts(3).
	Priority(jobs.PriorityNormal).
	Right("application.edit")
