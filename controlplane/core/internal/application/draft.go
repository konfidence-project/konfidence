package application

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"google.golang.org/protobuf/encoding/protojson"
	"google.golang.org/protobuf/types/known/structpb"
	"google.golang.org/protobuf/types/known/timestamppb"

	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/db"
)

const (
	maxDraftBody = 256 << 10
	minStep      = 1
	maxStep      = 5
)

func draftToProto(step int32, body []byte, updated *timestamppb.Timestamp) (*applicationv1alpha1.Draft, error) {
	s := &structpb.Struct{}
	if err := protojson.Unmarshal(body, s); err != nil {
		return nil, fmt.Errorf("application: decode draft body: %w", err)
	}
	return &applicationv1alpha1.Draft{Step: step, Body: s, UpdateTime: updated}, nil
}

// readDraft returns the draft of the account in the project, or nil without one (D-829).
func readDraft(ctx context.Context, r db.Reader, projectID, accountID uuid.UUID) (*applicationv1alpha1.Draft, error) {
	row, err := New(r).FindDraft(ctx, FindDraftParams{ProjectID: projectID, AccountID: accountID})
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, nil //nolint:nilnil // no draft is an answer, not a failure
	}
	if err != nil {
		return nil, fmt.Errorf("application: find draft: %w", err)
	}
	return draftToProto(row.Step, row.Body, timestamppb.New(row.UpdatedAt.Time))
}

// GetDraft returns the draft of the caller in the project, unset without one.
func (s *Service) GetDraft(ctx context.Context, req *applicationv1alpha1.GetDraftRequest) (*applicationv1alpha1.GetDraftResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	accountID := access.CallerFrom(ctx).AccountID
	resp := &applicationv1alpha1.GetDraftResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		if err := requireProject(ctx, r, org, prj); err != nil {
			return err
		}
		resp.Draft, err = readDraft(ctx, r, prj, accountID)
		return err
	})
	if err := clientError(err); err != nil {
		return nil, err
	}
	return resp, nil
}

// SaveDraft replaces the draft of the caller in the project. It checks the
// step and the size of the body and nothing else: a draft may hold input that a create refuses (§9).
func (s *Service) SaveDraft(ctx context.Context, req *applicationv1alpha1.SaveDraftRequest) (*applicationv1alpha1.SaveDraftResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	in := req.GetDraft()
	if in.GetStep() < minStep || in.GetStep() > maxStep {
		return nil, errInvalid("draft.step", "step must be 1 to 5")
	}
	if in.GetBody() == nil {
		return nil, errInvalid("draft.body", "body is required")
	}
	body, err := protojson.Marshal(in.GetBody())
	if err != nil {
		return nil, errInvalid("draft.body", "body is not a JSON object")
	}
	if len(body) > maxDraftBody {
		return nil, errInvalid("draft.body", "body must not exceed 256 KiB")
	}

	accountID := access.CallerFrom(ctx).AccountID
	resp := &applicationv1alpha1.SaveDraftResponse{}
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := requireProject(ctx, tx, org, prj); err != nil {
			return err
		}
		row, err := New(tx).UpsertDraft(ctx, UpsertDraftParams{ProjectID: prj, AccountID: accountID, Step: in.GetStep(), Body: body})
		// The column limit counts the text form of jsonb, which is a little longer than the compact form.
		if isPgError(err, checkViolation) {
			return errInvalid("draft.body", "body must not exceed 256 KiB")
		}
		if err != nil {
			return fmt.Errorf("application: save draft: %w", err)
		}
		resp.Draft, err = draftToProto(row.Step, row.Body, timestamppb.New(row.UpdatedAt.Time))
		return err
	})
	if err := clientError(err); err != nil {
		return nil, err
	}
	s.logChange(ctx, "application draft saved", prj, uuid.Nil)
	return resp, nil
}

// DiscardDraft deletes the draft of the caller. A missing draft is a success.
func (s *Service) DiscardDraft(ctx context.Context, req *applicationv1alpha1.DiscardDraftRequest) (*applicationv1alpha1.DiscardDraftResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	accountID := access.CallerFrom(ctx).AccountID
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := requireProject(ctx, tx, org, prj); err != nil {
			return err
		}
		if err := New(tx).DeleteDraft(ctx, DeleteDraftParams{ProjectID: prj, AccountID: accountID}); err != nil {
			return fmt.Errorf("application: delete draft: %w", err)
		}
		return nil
	})
	if err := clientError(err); err != nil {
		return nil, err
	}
	s.logChange(ctx, "application draft discarded", prj, uuid.Nil)
	return &applicationv1alpha1.DiscardDraftResponse{}, nil
}
