package broker

import (
	"errors"
	"fmt"
	"time"
)

// Config holds the settings of jobs spec section 11. Every key of the core
// section `jobs` is optional and falls back to DefaultConfig (D-868).
type Config struct {
	LeaseTime    time.Duration `yaml:"leaseTime"`
	ClaimWait    time.Duration `yaml:"claimWait"`
	ClaimRecheck time.Duration `yaml:"claimRecheck"`
	Sweep        time.Duration `yaml:"sweep"`
	Retention    Retention     `yaml:"retention"`
	ErrorLength  int           `yaml:"errorLength"`
}

// Retention is how long finished jobs stay.
type Retention struct {
	Completed time.Duration `yaml:"completed"`
	Dead      time.Duration `yaml:"dead"`
}

// DefaultConfig returns the defaults of D-253.
func DefaultConfig() Config {
	return Config{
		LeaseTime:    30 * time.Second,
		ClaimWait:    20 * time.Second,
		ClaimRecheck: time.Second,
		Sweep:        5 * time.Second,
		Retention: Retention{
			Completed: 24 * time.Hour,
			Dead:      14 * 24 * time.Hour,
		},
		ErrorLength: 2 * 1024,
	}
}

// validate rejects a value of zero or less, so a typo in the file stops the
// core at start (jobs spec section 11).
func (c Config) validate() error {
	var errs []error
	for name, d := range map[string]time.Duration{
		"leaseTime":           c.LeaseTime,
		"claimWait":           c.ClaimWait,
		"claimRecheck":        c.ClaimRecheck,
		"sweep":               c.Sweep,
		"retention.completed": c.Retention.Completed,
		"retention.dead":      c.Retention.Dead,
	} {
		if d <= 0 {
			errs = append(errs, fmt.Errorf("jobs.%s must be greater than zero, got %s", name, d))
		}
	}
	if c.ErrorLength <= 0 {
		errs = append(errs, fmt.Errorf("jobs.errorLength must be greater than zero, got %d", c.ErrorLength))
	}
	return errors.Join(errs...)
}
