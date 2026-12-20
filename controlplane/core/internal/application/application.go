// Package application owns the applications of a project with their sources
// and their rollout graph, the values of every level, and the drafts of the
// wizard. The rules are in SPEC.md.
package application

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"

	"konfidence.cloud/controlplane/core/internal/db"
)

// ErrNotFound reports an application that does not exist, or one of another project (D-639).
var ErrNotFound = errors.New("application: not found")

// Application is one row of application.application.
type Application struct {
	ID          uuid.UUID
	ProjectID   uuid.UUID
	Name        string
	Description string
	CreatedAt   time.Time
	Version     int64
}

// Source is one row of application.source. The chart source has the rank 0.
type Source struct {
	Role         ApplicationSourceRole
	Rank         int32
	Kind         ApplicationSourceKind
	RepositoryID uuid.NullUUID
	RefKind      ApplicationRefKind
	Ref          string
	Paths        []string
}

// Ring is a vertex of the rollout graph. ID is zero for a ring that no row holds yet.
type Ring struct {
	ID           uuid.UUID
	Name         string
	GroupIDs     []uuid.UUID
	LandscapeIDs []uuid.UUID
}

// Edge is "deploy after": the ring To starts once the ring From completed. Both name rings.
type Edge struct {
	From string
	To   string
}

// RolloutGraph holds the rings of an application and the edges between them.
// The spec names it Graph, which the function Graph already takes in Go.
type RolloutGraph struct {
	Rings []Ring
	Edges []Edge
}

func applicationOf(id, projectID uuid.UUID, name, description string, created pgtype.Timestamptz, version int64) Application {
	return Application{ID: id, ProjectID: projectID, Name: name, Description: description, CreatedAt: created.Time, Version: version}
}

// Find returns the application, or ErrNotFound. An application of another project is ErrNotFound (D-639).
func Find(ctx context.Context, q db.Reader, projectID, id uuid.UUID) (Application, error) {
	row, err := New(q).FindApplication(ctx, FindApplicationParams{ProjectID: projectID, ID: id})
	if errors.Is(err, pgx.ErrNoRows) {
		return Application{}, ErrNotFound
	}
	if err != nil {
		return Application{}, fmt.Errorf("application: find: %w", err)
	}
	return applicationOf(row.ID, row.ProjectID, row.Name, row.Description, row.CreatedAt, row.Version), nil
}

// Sources returns the sources of an application, ordered by rank. The scan handler calls it.
func Sources(ctx context.Context, q db.Reader, applicationID uuid.UUID) ([]Source, error) {
	rows, err := New(q).ListSources(ctx, applicationID)
	if err != nil {
		return nil, fmt.Errorf("application: list sources: %w", err)
	}
	out := make([]Source, 0, len(rows))
	for _, r := range rows {
		out = append(out, Source{Role: r.Role, Rank: r.Rank, Kind: r.Kind, RepositoryID: r.RepositoryID, RefKind: r.RefKind, Ref: r.Ref, Paths: r.Paths})
	}
	return out, nil
}

// Graph returns the rings, their members, and the edges. The promoter calls it and writes nothing.
func Graph(ctx context.Context, q db.Reader, applicationID uuid.UUID) (RolloutGraph, error) {
	return readGraph(ctx, q, applicationID)
}

// ProjectOf returns the project of the application, or ErrNotFound.
func ProjectOf(ctx context.Context, q db.Reader, applicationID uuid.UUID) (uuid.UUID, error) {
	id, err := New(q).ProjectOfApplication(ctx, applicationID)
	if errors.Is(err, pgx.ErrNoRows) {
		return uuid.Nil, ErrNotFound
	}
	if err != nil {
		return uuid.Nil, fmt.Errorf("application: project of: %w", err)
	}
	return id, nil
}

func readGraph(ctx context.Context, r db.Reader, applicationID uuid.UUID) (RolloutGraph, error) {
	q := New(r)
	rings, err := q.ListRings(ctx, applicationID)
	if err != nil {
		return RolloutGraph{}, fmt.Errorf("application: list rings: %w", err)
	}
	members, err := q.ListRingMembers(ctx, applicationID)
	if err != nil {
		return RolloutGraph{}, fmt.Errorf("application: list ring members: %w", err)
	}
	edges, err := q.ListEdges(ctx, applicationID)
	if err != nil {
		return RolloutGraph{}, fmt.Errorf("application: list edges: %w", err)
	}
	out := RolloutGraph{Rings: make([]Ring, 0, len(rings)), Edges: make([]Edge, 0, len(edges))}
	index := make(map[uuid.UUID]int, len(rings))
	for _, ring := range rings {
		index[ring.ID] = len(out.Rings)
		out.Rings = append(out.Rings, Ring{ID: ring.ID, Name: ring.Name})
	}
	for _, m := range members {
		i, ok := index[m.RingID]
		if !ok {
			continue
		}
		if m.LandscapeGroupID.Valid {
			out.Rings[i].GroupIDs = append(out.Rings[i].GroupIDs, m.LandscapeGroupID.UUID)
		}
		if m.LandscapeID.Valid {
			out.Rings[i].LandscapeIDs = append(out.Rings[i].LandscapeIDs, m.LandscapeID.UUID)
		}
	}
	for _, e := range edges {
		out.Edges = append(out.Edges, Edge{From: e.FromRing, To: e.ToRing})
	}
	return out, nil
}
