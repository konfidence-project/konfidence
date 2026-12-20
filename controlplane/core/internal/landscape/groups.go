package landscape

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	landscapev1alpha1 "konfidence.cloud/api/konfidence/landscape/v1alpha1"
	"konfidence.cloud/api/konfidence/landscape/v1alpha1/landscapev1alpha1connect"
	"konfidence.cloud/controlplane/core/internal/access"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/publicid"
	"konfidence.cloud/controlplane/core/internal/request"
)

func groupToProto(id, org uuid.UUID, name string, selector []byte, count int32, version int64) (*landscapev1alpha1.LandscapeGroup, error) {
	pairs, err := decodePairs(selector)
	if err != nil {
		return nil, fmt.Errorf("landscape: decode selector: %w", err)
	}
	return &landscapev1alpha1.LandscapeGroup{
		Id:                  publicid.Format(publicid.LandscapeGroup, id),
		OrganisationId:      publicid.Format(publicid.Organisation, org),
		Name:                name,
		Selector:            pairs,
		EnrolledMemberCount: count,
		Etag:                etagOf(version),
	}, nil
}

// ListLandscapeGroups lists the groups of the organisation with the count of their enrolled members.
func (s *Service) ListLandscapeGroups(ctx context.Context, req *landscapev1alpha1.ListLandscapeGroupsRequest) (*landscapev1alpha1.ListLandscapeGroupsResponse, error) {
	org, err := organisationOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	size, err := pageSizeOf(req.GetPageSize())
	if err != nil {
		return nil, err
	}
	bind := bindOf("groups", org)
	after, err := decodeToken(req.GetPageToken(), bind)
	if err != nil {
		return nil, err
	}

	resp := &landscapev1alpha1.ListLandscapeGroupsResponse{}
	err = s.pool.InReadTx(ctx, func(ctx context.Context, r db.Reader) error {
		q := New(r)
		rows, err := q.ListLandscapeGroups(ctx, ListLandscapeGroupsParams{
			OrganisationID: org,
			AfterName:      after.Name,
			AfterID:        after.ID,
			N:              int32(size + 1), //nolint:gosec // size is at most maxPageSize
		})
		if err != nil {
			return fmt.Errorf("landscape: list groups: %w", err)
		}
		total, err := q.CountLandscapeGroups(ctx, org)
		if err != nil {
			return fmt.Errorf("landscape: count groups: %w", err)
		}
		resp.TotalSize = int32(total) //nolint:gosec // an organisation holds far fewer than 2^31 groups
		if len(rows) > size {
			rows = rows[:size]
			last := rows[size-1]
			if resp.NextPageToken, err = encodeToken(last.Name, last.ID, bind); err != nil {
				return err
			}
		}
		for _, row := range rows {
			g, err := groupToProto(row.ID, row.OrganisationID, row.Name, row.Selector, int32(row.EnrolledMemberCount), row.Version) //nolint:gosec // a count below 2^31
			if err != nil {
				return err
			}
			resp.LandscapeGroups = append(resp.LandscapeGroups, g)
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return resp, nil
}

// CreateLandscapeGroup creates a group once per request ID.
func (s *Service) CreateLandscapeGroup(ctx context.Context, req *landscapev1alpha1.CreateLandscapeGroupRequest) (*landscapev1alpha1.CreateLandscapeGroupResponse, error) {
	org, err := organisationOf(req.GetOrganisationId())
	if err != nil {
		return nil, err
	}
	requestID, err := requestIDOf(req.GetRequestId())
	if err != nil {
		return nil, err
	}
	in := req.GetLandscapeGroup()
	if !checkName(in.GetName()) {
		return nil, errInvalid("landscape_group.name", "name must hold 1 to 63 characters of a-z, 0-9, and -")
	}
	if reason := checkPairs(in.GetSelector(), 1, maxSelectorPairs); reason != "" {
		return nil, errInvalid("landscape_group.selector", "selector "+reason)
	}
	selector, err := encodePairs(in.GetSelector())
	if err != nil {
		return nil, fmt.Errorf("landscape: encode selector: %w", err)
	}

	caller := access.CallerFrom(ctx)
	resp := &landscapev1alpha1.CreateLandscapeGroupResponse{}
	var created bool
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		key := request.Key{CallerID: caller.AccountID, Method: landscapev1alpha1connect.LandscapeServiceCreateLandscapeGroupProcedure, RequestID: requestID}
		return request.Do(ctx, tx, key, req, resp, func() error {
			row, err := New(tx).CreateLandscapeGroup(ctx, CreateLandscapeGroupParams{OrganisationID: org, Name: in.GetName(), Selector: selector})
			if isUniqueViolation(err) {
				return errNameTaken()
			}
			if err != nil {
				return fmt.Errorf("landscape: create group: %w", err)
			}
			// A fresh group counts the enrolled landscapes that already match.
			ids, err := Members(ctx, tx, row.ID)
			if err != nil {
				return err
			}
			resp.LandscapeGroup, err = groupToProto(row.ID, row.OrganisationID, row.Name, row.Selector, int32(len(ids)), row.Version) //nolint:gosec // a count below 2^31
			if err != nil {
				return err
			}
			created = true
			return nil
		})
	})
	if err != nil {
		return nil, err
	}
	if created {
		s.log.InfoContext(ctx, "landscape group created",
			"organisation_id", resp.GetLandscapeGroup().GetOrganisationId(),
			"landscape_group_id", resp.GetLandscapeGroup().GetId(),
			"by_account_id", publicid.Format(publicid.Account, caller.AccountID))
	}
	return resp, nil
}

// UpdateLandscapeGroup changes the masked fields of the group at the version of its etag.
func (s *Service) UpdateLandscapeGroup(ctx context.Context, req *landscapev1alpha1.UpdateLandscapeGroupRequest) (*landscapev1alpha1.UpdateLandscapeGroupResponse, error) {
	paths := req.GetUpdateMask().GetPaths()
	if len(paths) == 0 {
		return nil, errInvalid("update_mask", "update_mask must name at least one field")
	}
	for _, p := range paths {
		if p != "name" && p != "selector" {
			return nil, errInvalid("update_mask", `update_mask accepts only "name" and "selector"`)
		}
	}
	org, err := publicid.Parse(publicid.Organisation, req.GetOrganisationId())
	if err != nil {
		return nil, errNotFound()
	}
	in := req.GetLandscapeGroup()
	id, err := publicid.Parse(publicid.LandscapeGroup, in.GetId())
	if err != nil {
		return nil, errNotFound()
	}
	version, err := versionOf("landscape_group.etag", in.GetEtag())
	if err != nil {
		return nil, err
	}
	args := UpdateLandscapeGroupParams{OrganisationID: org, ID: id, Version: version}
	if slices.Contains(paths, "name") {
		if !checkName(in.GetName()) {
			return nil, errInvalid("landscape_group.name", "name must hold 1 to 63 characters of a-z, 0-9, and -")
		}
		args.Name = pgtype.Text{String: in.GetName(), Valid: true}
	}
	if slices.Contains(paths, "selector") {
		if reason := checkPairs(in.GetSelector(), 1, maxSelectorPairs); reason != "" {
			return nil, errInvalid("landscape_group.selector", "selector "+reason)
		}
		if args.Selector, err = encodePairs(in.GetSelector()); err != nil {
			return nil, fmt.Errorf("landscape: encode selector: %w", err)
		}
	}

	var out *landscapev1alpha1.LandscapeGroup
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		q := New(tx)
		if _, err := q.FindLandscapeGroup(ctx, FindLandscapeGroupParams{OrganisationID: org, ID: id}); errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		} else if err != nil {
			return fmt.Errorf("landscape: find group: %w", err)
		}
		row, err := q.UpdateLandscapeGroup(ctx, args)
		if errors.Is(err, pgx.ErrNoRows) {
			return db.ErrStale
		}
		if isUniqueViolation(err) {
			return errNameTaken()
		}
		if err != nil {
			return fmt.Errorf("landscape: update group: %w", err)
		}
		ids, err := Members(ctx, tx, row.ID)
		if err != nil {
			return err
		}
		out, err = groupToProto(row.ID, row.OrganisationID, row.Name, row.Selector, int32(len(ids)), row.Version) //nolint:gosec // a count below 2^31
		return err
	})
	switch {
	case errors.Is(err, ErrNotFound):
		return nil, errNotFound()
	case errors.Is(err, db.ErrStale):
		return nil, errStale()
	case err != nil:
		return nil, err
	}
	s.log.InfoContext(ctx, "landscape group updated",
		"organisation_id", req.GetOrganisationId(),
		"landscape_group_id", in.GetId(),
		"by_account_id", publicid.Format(publicid.Account, access.CallerFrom(ctx).AccountID))
	return &landscapev1alpha1.UpdateLandscapeGroupResponse{LandscapeGroup: out}, nil
}
