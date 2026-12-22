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
// Timeout must also exceed the fixed observation window, regardless of labels.
// Use DefaultOptions as a starting point for the standard configuration.
type Options struct {
	ReportDir      string
	Timeout        time.Duration
	CleanupTimeout time.Duration
	LabelFilter    string
}

// Validate checks options before preset discovery or Ginkgo tree construction.
func (options Options) Validate() error {
	if err := options.validateFrameworkOptions(); err != nil {
		return err
	}
	if options.Timeout <= foreignTargetObservation {
		return fmt.Errorf(
			"timeout %s must exceed the fixed %s observation window; allow additional time for setup and reconciliation",
			options.Timeout, foreignTargetObservation)
	}
	return nil
}

// validateFrameworkOptions checks settings shared by arbitrary Ginkgo trees.
// The internal implementation fixtures register their own specs and observation
// durations, so the production minimum timeout does not apply to them.
func (options Options) validateFrameworkOptions() error {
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
	if err := ctx.Err(); err != nil {
		return Result{}, err
	}
	if err := options.Validate(); err != nil {
		return Result{}, err
	}
	return runFramework(&Environment{Context: ctx, Inputs: inputs}, options, func(environment *Environment) {
		registerLifecycle(environment)
		registerScenarios(environment)
	})
}
