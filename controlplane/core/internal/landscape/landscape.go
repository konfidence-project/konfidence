// Package landscape owns the landscapes of an organisation, their landscape
// groups, and the enrolment rule. The rules are in SPEC.md.
package landscape

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

// ErrNotFound reports a landscape or group that does not exist, or one of another organisation.
var ErrNotFound = errors.New("landscape: not found")

// Landscape is one row of landscape.landscape.
type Landscape struct {
	ID             uuid.UUID
	OrganisationID uuid.UUID
	Name           string
	ConnectionMode LandscapeConnectionMode
	DeployMode     LandscapeDeployMode
	Labels         map[string]string
	EnrolmentState LandscapeEnrolmentState
	KeyFingerprint string
	KeyConfirmed   bool
	Approved       bool
	CreatedAt      time.Time
	Version        int64
}

// Members returns the enrolled landscapes whose labels match the selector of the group, at the time of the call.
func Members(ctx context.Context, q db.Reader, groupID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := New(q).ListGroupMembers(ctx, groupID)
	if err != nil {
		return nil, fmt.Errorf("landscape: list members: %w", err)
	}
	return ids, nil
}

// OrganisationOf returns the organisation of the landscape, or ErrNotFound.
func OrganisationOf(ctx context.Context, q db.Reader, landscapeID uuid.UUID) (uuid.UUID, error) {
	org, err := New(q).OrganisationOfLandscape(ctx, landscapeID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("landscape: organisation of: %w", err)
	}
	return org, nil
}

// CheckTargets returns ErrNotFound unless every group and landscape exists in the organisation.
func CheckTargets(ctx context.Context, q db.Reader, organisationID uuid.UUID, groupIDs, landscapeIDs []uuid.UUID) error {
	queries := New(q)
	if ids := unique(groupIDs); len(ids) > 0 {
		n, err := queries.CountGroupsInOrganisation(ctx, CountGroupsInOrganisationParams{OrganisationID: organisationID, Ids: ids})
		if err != nil {
			return fmt.Errorf("landscape: check groups: %w", err)
		}
		if int(n) != len(ids) {
			return ErrNotFound
		}
	}
	if ids := unique(landscapeIDs); len(ids) > 0 {
		n, err := queries.CountLandscapesInOrganisation(ctx, CountLandscapesInOrganisationParams{OrganisationID: organisationID, Ids: ids})
		if err != nil {
			return fmt.Errorf("landscape: check landscapes: %w", err)
		}
		if int(n) != len(ids) {
			return ErrNotFound
		}
	}
	return nil
}

func unique(ids []uuid.UUID) []uuid.UUID {
	seen := make(map[uuid.UUID]bool, len(ids))
	out := make([]uuid.UUID, 0, len(ids))
	for _, id := range ids {
		if !seen[id] {
			seen[id] = true
			out = append(out, id)
		}
	}
	return out
}

// find returns the landscape of the organisation, or ErrNotFound.
func find(ctx context.Context, q db.Reader, organisationID, id uuid.UUID) (Landscape, error) {
	row, err := New(q).FindLandscape(ctx, FindLandscapeParams{OrganisationID: organisationID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Landscape{}, ErrNotFound
	}
	if err != nil {
		return Landscape{}, fmt.Errorf("landscape: find: %w", err)
	}
	return landscapeFrom(row.ID, row.OrganisationID, row.Name, row.ConnectionMode, row.DeployMode, row.Labels,
		row.EnrolmentState, row.KeyFingerprint.String, row.KeyConfirmedAt.Valid, row.ApprovedAt.Valid, row.CreatedAt.Time, row.Version)
}

func landscapeFrom(id, org uuid.UUID, name string, cm LandscapeConnectionMode, dm LandscapeDeployMode, labels []byte,
	state LandscapeEnrolmentState, fingerprint string, confirmed, approved bool, created time.Time, version int64) (Landscape, error) {
	m, err := decodePairs(labels)
	if err != nil {
		return Landscape{}, fmt.Errorf("landscape: decode labels: %w", err)
	}
	return Landscape{ID: id, OrganisationID: org, Name: name, ConnectionMode: cm, DeployMode: dm, Labels: m,
		EnrolmentState: state, KeyFingerprint: fingerprint, KeyConfirmed: confirmed, Approved: approved,
		CreatedAt: created, Version: version}, nil
}

func decodePairs(raw []byte) (map[string]string, error) {
	m := map[string]string{}
	if len(raw) == 0 {
		return m, nil
	}
	if err := json.Unmarshal(raw, &m); err != nil {
		return nil, err
	}
	return m, nil
}

// encodePairs never returns JSON null, because the columns hold objects.
func encodePairs(m map[string]string) ([]byte, error) {
	if m == nil {
		m = map[string]string{}
	}
	return json.Marshal(m)
}
