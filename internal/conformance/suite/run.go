// Package suite owns conformance execution, not CLI parsing or credential loading.
package suite

import (
	"context"
	"fmt"
	"time"

	"github.com/konfidence-project/konfidence/internal/conformance/setup"
	"github.com/onsi/ginkgo/v2/types"
)

// Result summarizes conformance scenario execution and its report artifacts.
type Result struct {
	Executed  int
	Passed    int
	Failed    int
	Skipped   int
	ReportDir string
}

// Options configures a suite invocation. All durations must be positive.
// Use DefaultOptions as a starting point for the standard configuration.
type Options struct {
	ReportDir      string
	Timeout        time.Duration
	CleanupTimeout time.Duration
	LabelFilter    string
}

// Validate checks options before preset discovery or Ginkgo tree construction.
func (options Options) Validate() error {
	if err := options.ValidateTimeouts(); err != nil {
		return err
	}
	if _, err := types.ParseLabelFilter(options.LabelFilter); err != nil {
		return fmt.Errorf("invalid label-filter: %w", err)
	}
	return nil
}

// Run executes scenarios using read-only preset inputs and per-case resource copies.
// Ginkgo executes one suite per process; callers must start a new process for
// another invocation.
func Run(ctx context.Context, inputs *setup.Inputs, options Options) (Result, error) {
	return runFramework(&Environment{Context: ctx, Inputs: inputs}, options, func(environment *Environment) {
		registerLifecycle(environment)
		registerScenarios(environment)
	})
}
