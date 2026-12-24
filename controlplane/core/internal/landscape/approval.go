package landscape

import (
	"context"
	"errors"
	"fmt"
	"strings"

	connect "connectrpc.com/connect/v2"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	apiv1 "konfidence.cloud/api/konfidence/api/v1alpha1"
	landscapev1 "konfidence.cloud/api/konfidence/landscape/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/apierror"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

func enrolmentIDs(orgID, landscapeID string) (uuid.UUID, uuid.UUID, error) {
	org, err := publicid.Parse(publicid.Organisation, orgID)
	if err != nil {
		return uuid.Nil, uuid.Nil, errNotFound()
	}
	id, err := publicid.Parse(publicid.Landscape, landscapeID)
	if err != nil {
		return uuid.Nil, uuid.Nil, errNotFound()
	}
	return org, id, nil
}

func (s *Service) GetLandscape(ctx context.Context, req *landscapev1.GetLandscapeRequest) (*landscapev1.GetLandscapeResponse, error) {
	org, id, err := enrolmentIDs(req.GetOrganisationId(), req.GetLandscapeId())
	if err != nil {
		return nil, err
	}
	full, err := access.HoldsOnAnyProject(ctx, "landscape.read", org)
	if err != nil {
		return nil, err
	}
	var result Landscape
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		var readErr error
		result, readErr = find(ctx, r, org, id)
		return readErr
	})
	if errors.Is(err, ErrNotFound) {
		return nil, errNotFound()
	}
	if err != nil {
		return nil, err
	}
	return &landscapev1.GetLandscapeResponse{Landscape: toProto(result, full)}, nil
}

func errNoBridgeKey() error {
	return apierror.New(connect.CodeFailedPrecondition, landscapev1.LandscapeErrorReason_NO_BRIDGE_KEY, "NO_BRIDGE_KEY: no bridge key has arrived")
}

func errFingerprintMismatch() error {
	return apierror.New(connect.CodeFailedPrecondition, landscapev1.LandscapeErrorReason_FINGERPRINT_MISMATCH, "FINGERPRINT_MISMATCH: the fingerprint does not match the bridge key")
}

func errAdministratorRequired() error {
	return apierror.New(connect.CodePermissionDenied, apiv1.ApiErrorReason_PERMISSION_DENIED, "an organisation Administrator must approve")
}

func (s *Service) ConfirmEnrolment(ctx context.Context, req *landscapev1.ConfirmEnrolmentRequest) (*landscapev1.ConfirmEnrolmentResponse, error) {
	org, id, err := enrolmentIDs(req.GetOrganisationId(), req.GetLandscapeId())
	if err != nil {
		return nil, err
	}
	administrator, err := access.IsOrganisationAdministrator(ctx, org)
	if err != nil {
		return nil, err
	}
	full, err := access.HoldsOnAnyProject(ctx, "landscape.read", org)
	if err != nil {
		return nil, err
	}
	var result Landscape
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		q := New(tx)
		row, err := q.LockLandscapeEnrolment(ctx, LockLandscapeEnrolmentParams{OrganisationID: org, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound()
		}
		if err != nil {
			return fmt.Errorf("landscape: lock confirmation: %w", err)
		}
		if row.EnrolmentState != LandscapeEnrolmentStatePENDING {
			return errEnrolmentClosed()
		}
		if !row.KeyFingerprint.Valid {
			return errNoBridgeKey()
		}
		if !strings.EqualFold(row.KeyFingerprint.String, req.GetFingerprint()) {
			return errFingerprintMismatch()
		}
		if _, err := q.ConfirmLandscapeKey(ctx, ConfirmLandscapeKeyParams{
			OrganisationID: org, ID: id, Fingerprint: row.KeyFingerprint, Administrator: administrator,
		}); err != nil {
			return fmt.Errorf("landscape: confirm key: %w", err)
		}
		result, err = find(ctx, tx, org, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "landscape enrolment confirmed",
		"organisation_id", req.GetOrganisationId(), "landscape_id", req.GetLandscapeId(),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &landscapev1.ConfirmEnrolmentResponse{Landscape: toProto(result, full)}, nil
}

func (s *Service) ApproveEnrolment(ctx context.Context, req *landscapev1.ApproveEnrolmentRequest) (*landscapev1.ApproveEnrolmentResponse, error) {
	org, id, err := enrolmentIDs(req.GetOrganisationId(), req.GetLandscapeId())
	if err != nil {
		return nil, err
	}
	administrator, err := access.IsOrganisationAdministrator(ctx, org)
	if err != nil {
		return nil, err
	}
	if !administrator {
		return nil, errAdministratorRequired()
	}
	full, err := access.HoldsOnAnyProject(ctx, "landscape.read", org)
	if err != nil {
		return nil, err
	}
	var result Landscape
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		q := New(tx)
		row, err := q.LockLandscapeEnrolment(ctx, LockLandscapeEnrolmentParams{OrganisationID: org, ID: id})
		if errors.Is(err, pgx.ErrNoRows) {
			return errNotFound()
		}
		if err != nil {
			return fmt.Errorf("landscape: lock approval: %w", err)
		}
		if row.EnrolmentState != LandscapeEnrolmentStatePENDING {
			return errEnrolmentClosed()
		}
		if _, err := q.ApproveLandscape(ctx, ApproveLandscapeParams{OrganisationID: org, ID: id}); err != nil {
			return fmt.Errorf("landscape: approve: %w", err)
		}
		result, err = find(ctx, tx, org, id)
		return err
	})
	if err != nil {
		return nil, err
	}
	s.log.InfoContext(ctx, "landscape enrolment approved",
		"organisation_id", req.GetOrganisationId(), "landscape_id", req.GetLandscapeId(),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &landscapev1.ApproveEnrolmentResponse{Landscape: toProto(result, full)}, nil
}
