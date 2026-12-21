package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"google.golang.org/protobuf/types/known/timestamppb"

	jobsv1alpha1 "konfidence.cloud/api/konfidence/jobs/v1alpha1"
	repositoryv1alpha1 "konfidence.cloud/api/konfidence/repository/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/broker"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/internal/jobs"
	"konfidence.cloud/internal/jobs/catalog"
)

// ScanState is the scan state of one repository as the public API shows it (repository spec §6a).
type ScanState = *repositoryv1alpha1.ScanState

// slowedAfter is the count of failures in a row from which a repository is SLOWED (D-521).
const slowedAfter = 3

// Job states of the broker that mean a scan is not over.
const (
	jobAvailable = "available"
	jobLeased    = "leased"
)

// scanTarget is what startScan needs to know of a repository.
type scanTarget struct {
	ID             uuid.UUID
	ProjectID      uuid.UUID
	OrganisationID uuid.UUID
	ScanJobID      uuid.NullUUID
}

// startScan enqueues a ScanRepository job in the transaction of the caller and stores its ID in scan_job_id.
// A scan that waits is raised to p and no second one is enqueued (D-1028). A scan that runs
// does not count as waiting, because it may have read the repository before the change that asks for this scan.
func startScan(ctx context.Context, tx db.Tx, b *broker.Broker, t scanTarget, p jobs.Priority) error {
	if t.ScanJobID.Valid {
		job, err := b.Get(ctx, tx, t.ScanJobID.UUID)
		switch {
		case err == nil && job.State == jobAvailable:
			if _, err := b.Raise(ctx, tx, job.ID, p); err != nil {
				return fmt.Errorf("repository: raise scan: %w", err)
			}
			return nil
		case err != nil && !errors.Is(err, broker.ErrNotFound):
			return fmt.Errorf("repository: read scan job: %w", err)
		}
	}
	ids, err := b.Enqueue(ctx, tx, catalog.ScanRepository.
		Job(&jobsv1alpha1.ScanRepository{RepositoryId: t.ID.String()}).
		Priority(p).
		Scope(jobs.Scope{Organisation: t.OrganisationID.String(), Project: t.ProjectID.String()}))
	if err != nil {
		return fmt.Errorf("repository: enqueue scan: %w", err)
	}
	if err := New(tx).SetScanJob(ctx, SetScanJobParams{ScanJobID: uuid.NullUUID{UUID: ids[0], Valid: true}, ID: t.ID}); err != nil {
		return fmt.Errorf("repository: store scan job: %w", err)
	}
	return nil
}

// startScanOf reads scan_job_id of the repository and starts its scan.
func startScanOf(ctx context.Context, tx db.Tx, b *broker.Broker, org, prj, id uuid.UUID, p jobs.Priority) error {
	rows, err := New(tx).ListScanStates(ctx, []uuid.UUID{id})
	if err != nil {
		return fmt.Errorf("repository: read scan job: %w", err)
	}
	if len(rows) == 0 {
		return ErrNotFound
	}
	return startScan(ctx, tx, b, scanTarget{ID: id, ProjectID: prj, OrganisationID: org, ScanJobID: rows[0].ScanJobID}, p)
}

// ScanStates returns the scan state of each repository, for the sources of GetApplication.
// The broker reads the job of scan_job_id, for SCANNING.
func ScanStates(ctx context.Context, q db.Reader, b *broker.Broker, repositoryIDs []uuid.UUID) (map[uuid.UUID]ScanState, error) {
	out := make(map[uuid.UUID]ScanState, len(repositoryIDs))
	if len(repositoryIDs) == 0 {
		return out, nil
	}
	rows, err := New(q).ListScanStates(ctx, repositoryIDs)
	if err != nil {
		return nil, fmt.Errorf("repository: scan states: %w", err)
	}
	for _, row := range rows {
		st := &repositoryv1alpha1.ScanState{
			NextScanAt: timestamppb.New(row.NextScanAt.Time),
			Failures:   row.Failures,
		}
		if row.ScannedAt.Valid {
			st.ScannedAt = timestamppb.New(row.ScannedAt.Time)
		}
		if row.LastError.Valid {
			st.Error = scanErrorToProto(row.LastError.RepositoryScanError)
			st.ErrorParam = row.LastErrorParam.String
		}
		running, err := scanRuns(ctx, q, b, row.ScanJobID)
		if err != nil {
			return nil, err
		}
		switch {
		case running:
			st.Status = repositoryv1alpha1.ScanStatus_SCAN_STATUS_SCANNING
		case !row.ScanStartedAt.Valid:
			st.Status = repositoryv1alpha1.ScanStatus_SCAN_STATUS_NEVER_SCANNED
		case !row.LastError.Valid:
			st.Status = repositoryv1alpha1.ScanStatus_SCAN_STATUS_SCANNED
		case row.Failures < slowedAfter:
			st.Status = repositoryv1alpha1.ScanStatus_SCAN_STATUS_FAILING
		default:
			st.Status = repositoryv1alpha1.ScanStatus_SCAN_STATUS_SLOWED
		}
		out[row.ID] = st
	}
	return out, nil
}

// scanRuns reports whether the job waits or runs. The broker deletes old jobs, so an unknown job is over.
func scanRuns(ctx context.Context, q db.Reader, b *broker.Broker, id uuid.NullUUID) (bool, error) {
	if !id.Valid {
		return false, nil
	}
	job, err := b.Get(ctx, q, id.UUID)
	if errors.Is(err, broker.ErrNotFound) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("repository: read scan job: %w", err)
	}
	return job.State == jobAvailable || job.State == jobLeased, nil
}

func scanErrorToProto(e RepositoryScanError) repositoryv1alpha1.ScanError {
	switch e {
	case RepositoryScanErrorCREDENTIALREFUSED:
		return repositoryv1alpha1.ScanError_SCAN_ERROR_CREDENTIAL_REFUSED
	case RepositoryScanErrorREPOSITORYNOTFOUND:
		return repositoryv1alpha1.ScanError_SCAN_ERROR_REPOSITORY_NOT_FOUND
	case RepositoryScanErrorNOMATCHINGREF:
		return repositoryv1alpha1.ScanError_SCAN_ERROR_NO_MATCHING_REF
	case RepositoryScanErrorLIMITEXCEEDED:
		return repositoryv1alpha1.ScanError_SCAN_ERROR_LIMIT_EXCEEDED
	case RepositoryScanErrorUNSUPPORTEDPATH:
		return repositoryv1alpha1.ScanError_SCAN_ERROR_UNSUPPORTED_PATH
	case RepositoryScanErrorINTERNAL:
		return repositoryv1alpha1.ScanError_SCAN_ERROR_INTERNAL
	}
	return repositoryv1alpha1.ScanError_SCAN_ERROR_UNSPECIFIED
}
