package jobs

import "time"

// minPeriod lets the suite of the broker use short periods (D-839). The catalog enforces a longer floor.
const minPeriod = time.Second

// Schedule is a draft that the core enqueues once per period (D-254).
type Schedule struct {
	period time.Duration
	draft  Draft
}

// Every declares a schedule. It panics on a period below 1 s.
func Every(period time.Duration, d Draft) Schedule {
	if period < minPeriod {
		panic("jobs: the period of a schedule must be at least 1 s")
	}
	return Schedule{period: period, draft: d}
}

// Period returns the period of the schedule.
func (s Schedule) Period() time.Duration { return s.period }

// Draft returns the job that each period enqueues.
func (s Schedule) Draft() Draft { return s.draft }
