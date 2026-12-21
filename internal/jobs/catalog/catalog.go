// Package catalog declares every queue, kind, and schedule of the installation (jobs spec §5).
package catalog

import (
	"fmt"
	"time"

	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	"konfidence.cloud/internal/jobs"
)

// minSchedulePeriod is the floor of the catalog. jobs.Every allows shorter periods only so the broker suite stays fast (D-864).
const minSchedulePeriod = time.Minute

// Queues returns every queue of the catalog.
func Queues() []jobs.Queue {
	return []jobs.Queue{ScanSweeps, Scans, Builds}
}

// Schedules returns every schedule of the catalog: the sweep of due repositories (scanner spec §4).
// It panics when two schedules share a kind (D-269) and on a period below 1 min (D-864),
// so a bad declaration fails at program start.
func Schedules() []jobs.Schedule {
	all := []jobs.Schedule{
		jobs.Every(time.Minute, SweepRepositories.Job(&jobsv1alpha1.SweepRepositories{})),
	}
	return checkSchedules(all)
}

func checkSchedules(all []jobs.Schedule) []jobs.Schedule {
	seen := make(map[string]struct{}, len(all))
	for _, s := range all {
		if s.Period() < minSchedulePeriod {
			panic(fmt.Sprintf("catalog: the period of a schedule must be at least %s, got %s", minSchedulePeriod, s.Period()))
		}
		rec, err := s.Draft().Record()
		if err != nil {
			panic(fmt.Sprintf("catalog: a schedule has an invalid draft: %v", err))
		}
		if _, dup := seen[rec.Kind]; dup {
			panic(fmt.Sprintf("catalog: two schedules share the kind %s", rec.Kind))
		}
		seen[rec.Kind] = struct{}{}
	}
	return all
}
