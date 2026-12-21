package scanner

import (
	"context"
	"fmt"

	scannerv1 "konfidence.cloud/api/konfidence/internalapi/scanner/v1"
	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	"konfidence.cloud/internal/jobs"
)

// sweep asks the core to start the due scans. The core selects them and
// enqueues the jobs in one transaction. The jobs library completes the sweep
// job after this handler returns (D-555).
func (h *handlers) sweep(ctx context.Context, job jobs.Job[*jobsv1alpha1.SweepRepositories]) error {
	res, err := h.core.StartDueScans(ctx, &scannerv1.StartDueScansRequest{})
	if err != nil {
		return fmt.Errorf("start the due scans: %w", err)
	}
	h.log.Info("started the due scans", "job", job.ID, "started", res.GetStarted())
	return nil
}
