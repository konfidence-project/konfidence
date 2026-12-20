// Package landscape owns the landscapes of an organisation, their landscape
// groups, and the enrolment rule. The rules are in SPEC.md.
package landscape

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"konfidence.cloud/controlplane/core/internal/db"
)

const (
	maxLabels         = 32
	maxSelectorPairs  = 16
	maxLabelNameLen   = 63
	maxLabelPrefixLen = 253
)

// ErrNotFound reports a landscape or group that does not exist, or one of another organisation.
var ErrNotFound = errors.New("landscape: not found")

var (
	nameRE      = regexp.MustCompile(`^[a-z0-9-]{1,63}$`)
	labelNameRE = regexp.MustCompile(`^([A-Za-z0-9][-A-Za-z0-9_.]*)?[A-Za-z0-9]$`)
	prefixRE    = regexp.MustCompile(`^[a-z0-9]([-a-z0-9]*[a-z0-9])?(\.[a-z0-9]([-a-z0-9]*[a-z0-9])?)*$`)
)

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
		row.EnrolmentState, row.KeyFingerprint.String, row.CreatedAt.Time, row.Version)
}

func landscapeFrom(id, org uuid.UUID, name string, cm LandscapeConnectionMode, dm LandscapeDeployMode, labels []byte,
	state LandscapeEnrolmentState, fingerprint string, created time.Time, version int64) (Landscape, error) {
	m, err := decodePairs(labels)
	if err != nil {
		return Landscape{}, fmt.Errorf("landscape: decode labels: %w", err)
	}
	return Landscape{ID: id, OrganisationID: org, Name: name, ConnectionMode: cm, DeployMode: dm, Labels: m,
		EnrolmentState: state, KeyFingerprint: fingerprint, CreatedAt: created, Version: version}, nil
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

// checkName applies the name rule of landscape §4.
func checkName(name string) bool { return nameRE.MatchString(name) }

// checkPairs applies the Kubernetes label syntax and the count limit. The
// reason names no key or value, because the log and the client must not echo them.
func checkPairs(pairs map[string]string, minPairs, maxPairs int) string {
	if len(pairs) < minPairs || len(pairs) > maxPairs {
		return fmt.Sprintf("must hold %d to %d pairs", minPairs, maxPairs)
	}
	for k, v := range pairs {
		if !validKey(k) {
			return "a key is not a Kubernetes label key"
		}
		if !validValue(v) {
			return "a value is not a Kubernetes label value"
		}
	}
	return ""
}

func validKey(k string) bool {
	prefix, name, hasPrefix := strings.Cut(k, "/")
	if !hasPrefix {
		name = k
	} else if len(prefix) > maxLabelPrefixLen || !prefixRE.MatchString(prefix) {
		return false
	}
	return utf8.RuneCountInString(name) <= maxLabelNameLen && labelNameRE.MatchString(name)
}

func validValue(v string) bool {
	return v == "" || (len(v) <= maxLabelNameLen && labelNameRE.MatchString(v))
}
