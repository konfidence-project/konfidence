package issuer

import (
	"context"
	"time"

	"konfidence.cloud/internal/runtime"
)

// NewWithClock builds the issuer with a clock the test controls, so a test
// lets a ceremony expire without waiting 5 minutes.
func NewWithClock(ctx context.Context, env runtime.RequestPathEnv, now func() time.Time) (runtime.Service, error) {
	return newService(ctx, env, now)
}
