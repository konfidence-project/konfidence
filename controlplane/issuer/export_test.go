package issuer

import (
	"context"
	"time"

	"konfidence.cloud/controlplane/issuer/internal/password"
	"konfidence.cloud/internal/runtime"
)

// NewWithClock builds the issuer with a clock the test controls, so a test
// lets a ceremony expire without waiting 5 minutes.
func NewWithClock(ctx context.Context, env runtime.RequestPathEnv, now func() time.Time) (runtime.Service, error) {
	return newService(ctx, env, now)
}

// NewWithHashCounter builds the issuer as NewWithClock does, and calls derived
// after each Argon2id derivation, so a test counts the hashing work.
func NewWithHashCounter(ctx context.Context, env runtime.RequestPathEnv, now func() time.Time, derived func()) (runtime.Service, error) {
	return newService(ctx, env, now, password.WithDerivationHook(derived))
}
