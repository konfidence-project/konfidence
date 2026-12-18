// Package catalog declares every queue, kind, and schedule of the installation (jobs spec §5).
package catalog

import (
	"fmt"
	"time"

	"konfidence.cloud/internal/jobs"
)

// minSchedulePeriod is the floor of the catalog. jobs.Every allows shorter periods only so the broker suite stays fast (D-839).
const minSchedulePeriod = time.Minute

// Queues returns every queue of the catalog. Version 0.6.0 declares none (D-830).
func Queues() []jobs.Queue {
	return nil
}

// Schedules returns every schedule of the catalog. Version 0.6.0 declares none (D-830).
// It panics when two schedules share a kind (D-269) and on a period below 1 min (D-839),
// so a bad declaration fails at program start.
func Schedules() []jobs.Schedule {
	var all []jobs.Schedule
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
