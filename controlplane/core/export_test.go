package core

import (
	"context"
	"io/fs"
	"time"

	"connectrpc.com/connect/v2"

	. "github.com/onsi/ginkgo/v2"

	"konfidence.cloud/controlplane/core/internal/db/dbtest"
	"konfidence.cloud/internal/runtime"
)

// NewTestComponent builds the core with public methods that only tests
// register, such as the chain test service of D-577, and with the UI files a
// test chooses. A nil ui keeps the embedded UI of the binary. Every statement
// the core sends passes the query tracer of db spec §12 (D-312).
func NewTestComponent(publicMethods []connect.Method, ui fs.FS) runtime.Component {
	return newComponent(options{
		publicMethods: publicMethods,
		ui:            ui,
		queryTracer:   dbtest.Tracer(GinkgoTB(), "."),
	})
}

// NewTestComponentWithClock is NewTestComponent with a clock for the login
// attempts. A clock that stands still keeps a wait from running out while a
// test runs.
func NewTestComponentWithClock(publicMethods []connect.Method, ui fs.FS, now func() time.Time) runtime.Component {
	return newComponent(options{
		publicMethods: publicMethods,
		ui:            ui,
		queryTracer:   dbtest.Tracer(GinkgoTB(), "."),
		now:           now,
	})
}

// InviteSuperadminTraced creates a setup link as InviteSuperadmin does, with
// every statement under the query tracer of db spec §12 (D-619).
func InviteSuperadminTraced(ctx context.Context, configPath string) (link string, expiresAt time.Time, err error) {
	return inviteSuperadmin(ctx, configPath, dbtest.Tracer(GinkgoTB(), "."))
}

// ResetSuperadminTraced creates a reset link as ResetSuperadmin does, with
// every statement under the query tracer of db spec §12 (D-619).
func ResetSuperadminTraced(ctx context.Context, configPath, email string) (link string, expiresAt time.Time, err error) {
	return resetSuperadmin(ctx, configPath, email, dbtest.Tracer(GinkgoTB(), "."))
}
