package access

import (
	"context"

	connect "connectrpc.com/connect/v2"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/apierror"
)

// RequireSudo fails with SUDO_REQUIRED unless the caller is in sudo mode. A
// handler calls it after the access check and before any write, so a refusal
// changes nothing (access §4.2, D-757). FindCaller already zeroed SudoUntil
// for a span that ended, using the clock of the database.
func RequireSudo(ctx context.Context) error {
	if CallerFrom(ctx).SudoUntil.IsZero() {
		return apierror.New(connect.CodeFailedPrecondition, apiv1alpha1.ApiErrorReason_SUDO_REQUIRED, "confirm it's you to run this action")
	}
	return nil
}
