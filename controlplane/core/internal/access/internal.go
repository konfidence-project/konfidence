package access

import (
	"context"
	"fmt"
	"strings"

	connect "connectrpc.com/connect/v2"

	apiv1alpha1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	issuerv1connect "konfidence.cloud/api/konfidence/internalapi/issuer/v1/issuerv1connect"
	jobsv1connect "konfidence.cloud/api/konfidence/internalapi/jobs/v1/jobsv1connect"
	keyringv1connect "konfidence.cloud/api/konfidence/internalapi/keyring/v1/keyringv1connect"
	scannerv1connect "konfidence.cloud/api/konfidence/internalapi/scanner/v1/scannerv1connect"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/internal/runtime"
)

// internalPrefix starts the procedure of every internal service (internal API
// spec §4).
const internalPrefix = "/konfidence.internal."

// table maps each component to the internal procedures it may call. Only code
// review changes it (access §14, D-277).
var table = map[string]map[string]bool{
	"issuer": set(
		issuerv1connect.IssuerServiceCreateLoginChallengeProcedure,
		issuerv1connect.IssuerServiceTakeLoginChallengeProcedure,
		issuerv1connect.IssuerServiceFindPasskeyProcedure,
		issuerv1connect.IssuerServiceCreateSessionProcedure,
		issuerv1connect.IssuerServiceStartPasswordLoginProcedure,
		issuerv1connect.IssuerServiceAcceptPasswordProcedure,
		issuerv1connect.IssuerServiceStartCodeLoginProcedure,
		issuerv1connect.IssuerServiceFinishCodeLoginProcedure,
		issuerv1connect.IssuerServiceUseRecoveryCodeProcedure,
		issuerv1connect.IssuerServiceFindNewAuthenticatorProcedure,
		issuerv1connect.IssuerServiceFinishNewAuthenticatorProcedure,
		issuerv1connect.IssuerServiceGetSessionProcedure,
		issuerv1connect.IssuerServiceEndSessionProcedure,
		issuerv1connect.IssuerServiceBeginSudoProcedure,
		issuerv1connect.IssuerServiceFindSudoAuthenticatorProcedure,
		issuerv1connect.IssuerServiceRenewSudoProcedure,
		issuerv1connect.IssuerServiceEndSudoProcedure,
		keyringv1connect.KeyringServiceSignProcedure,
		keyringv1connect.KeyringServiceHmacProcedure,
		keyringv1connect.KeyringServiceEncryptProcedure,
		keyringv1connect.KeyringServiceDecryptProcedure,
	),
	"builder": jobProcedures(),
	"scanner": jobProcedures(
		scannerv1connect.ScannerServiceStartDueScansProcedure,
		scannerv1connect.ScannerServiceGetScanProcedure,
		scannerv1connect.ScannerServiceRecordScanProcedure,
	),
	"promoter": jobProcedures(),
	"signer":   jobProcedures(),
	"notifier": jobProcedures(),
}

// jobProcedures lists what every worker may call on the core (internal API
// spec §5).
func jobProcedures(own ...string) map[string]bool {
	return set(append([]string{
		jobsv1connect.JobServiceClaimProcedure,
		jobsv1connect.JobServiceHeartbeatProcedure,
		jobsv1connect.JobServiceCompleteProcedure,
	}, own...)...)
}

func set(procedures ...string) map[string]bool {
	m := make(map[string]bool, len(procedures))
	for _, p := range procedures {
		m[p] = true
	}
	return m
}

// Internal answers permission_denied unless one of the components that the
// caller names may call the procedure. A caller that names none never passes.
func Internal(next connect.ServerFunc) connect.ServerFunc {
	return func(ctx context.Context, spec connect.Spec, stream connect.ServerStream) error {
		for _, name := range runtime.CallerComponents(ctx) {
			if table[name][spec.Procedure] {
				return next(ctx, spec, stream)
			}
		}
		return apierror.New(connect.CodePermissionDenied, apiv1alpha1.ApiErrorReason_PERMISSION_DENIED, "component may not call this method")
	}
}

// CheckInternal fails for an internal service of which the table names no
// method, so the core never serves it without a row (access §14).
func CheckInternal(methods []connect.Method) error {
	named := map[string]bool{}
	for _, procedures := range table {
		for p := range procedures {
			named[serviceOf(p)] = true
		}
	}
	for _, m := range methods {
		p := m.Spec.Procedure
		if strings.HasPrefix(p, internalPrefix) && !named[serviceOf(p)] {
			return fmt.Errorf("the access table names no method of the internal service %s", serviceOf(p))
		}
	}
	return nil
}

func serviceOf(procedure string) string {
	if i := strings.LastIndexByte(procedure, '/'); i >= 0 {
		return procedure[:i]
	}
	return procedure
}
