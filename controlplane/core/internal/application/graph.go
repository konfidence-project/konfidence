package application

import (
	"context"
	"errors"
	"fmt"
	"regexp"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	applicationv1alpha1 "konfidence.cloud/api/konfidence/application/v1alpha1"
	"konfidence.cloud/controlplane/core/internal/db"
	"konfidence.cloud/controlplane/core/internal/landscape"
	"konfidence.cloud/controlplane/core/internal/publicid"
)

const maxRings = 50

var ringNameRE = regexp.MustCompile(`^[a-z0-9-]{1,63}$`)

// graphFromProto checks the rules of application §7 that need no database. A
// detail names the broken rule and no ring name or ID.
func graphFromProto(field string, in *applicationv1alpha1.Graph) (RolloutGraph, error) {
	rings := in.GetRings()
	if len(rings) == 0 || len(rings) > maxRings {
		return RolloutGraph{}, errInvalid(field+".rings", "a graph holds 1 to 50 rings")
	}
	var out RolloutGraph
	names := make(map[string]bool, len(rings))
	members := map[uuid.UUID]bool{}
	for _, r := range rings {
		if !ringNameRE.MatchString(r.GetName()) {
			return RolloutGraph{}, errInvalid(field+".rings", "a ring name holds 1 to 63 characters of a-z, 0-9, and -")
		}
		if names[r.GetName()] {
			return RolloutGraph{}, errInvalid(field+".rings", "a ring name appears once in a graph")
		}
		names[r.GetName()] = true
		if len(r.GetLandscapeGroupIds())+len(r.GetLandscapeIds()) == 0 {
			return RolloutGraph{}, errInvalid(field+".rings", "a ring holds one or more landscape groups or landscapes")
		}
		ring := Ring{Name: r.GetName()}
		for _, raw := range r.GetLandscapeGroupIds() {
			id, err := publicid.Parse(publicid.LandscapeGroup, raw)
			if err != nil {
				return RolloutGraph{}, errInvalid(field+".rings", "a landscape group ID is invalid")
			}
			if members[id] {
				return RolloutGraph{}, errInvalid(field+".rings", "a landscape group or landscape sits in one ring only")
			}
			members[id] = true
			ring.GroupIDs = append(ring.GroupIDs, id)
		}
		for _, raw := range r.GetLandscapeIds() {
			id, err := publicid.Parse(publicid.Landscape, raw)
			if err != nil {
				return RolloutGraph{}, errInvalid(field+".rings", "a landscape ID is invalid")
			}
			if members[id] {
				return RolloutGraph{}, errInvalid(field+".rings", "a landscape group or landscape sits in one ring only")
			}
			members[id] = true
			ring.LandscapeIDs = append(ring.LandscapeIDs, id)
		}
		out.Rings = append(out.Rings, ring)
	}

	type pair struct{ from, to string }
	seen := map[pair]bool{}
	next := map[string][]string{}
	indegree := make(map[string]int, len(names))
	for _, e := range in.GetEdges() {
		if !names[e.GetFromRing()] || !names[e.GetToRing()] {
			return RolloutGraph{}, errInvalid(field+".edges", "an edge connects two rings of the graph")
		}
		if e.GetFromRing() == e.GetToRing() {
			return RolloutGraph{}, errInvalid(field+".edges", "the edges must not form a cycle")
		}
		p := pair{e.GetFromRing(), e.GetToRing()}
		if seen[p] {
			return RolloutGraph{}, errInvalid(field+".edges", "an edge appears once in a graph")
		}
		seen[p] = true
		next[p.from] = append(next[p.from], p.to)
		indegree[p.to]++
		out.Edges = append(out.Edges, Edge{From: p.from, To: p.to})
	}
	if hasCycle(names, next, indegree) {
		return RolloutGraph{}, errInvalid(field+".edges", "the edges must not form a cycle")
	}
	return out, nil
}

// hasCycle runs Kahn's algorithm: a cycle leaves rings that never reach an in-degree of zero.
func hasCycle(names map[string]bool, next map[string][]string, indegree map[string]int) bool {
	var ready []string
	for name := range names {
		if indegree[name] == 0 {
			ready = append(ready, name)
		}
	}
	done := 0
	for len(ready) > 0 {
		n := ready[len(ready)-1]
		ready = ready[:len(ready)-1]
		done++
		for _, to := range next[n] {
			if indegree[to]--; indegree[to] == 0 {
				ready = append(ready, to)
			}
		}
	}
	return done != len(names)
}

// checkTargets returns landscape.ErrNotFound unless every group and landscape is in the organisation.
func checkTargets(ctx context.Context, r db.Reader, organisationID uuid.UUID, g RolloutGraph) error {
	var groups, landscapes []uuid.UUID
	for _, ring := range g.Rings {
		groups = append(groups, ring.GroupIDs...)
		landscapes = append(landscapes, ring.LandscapeIDs...)
	}
	return landscape.CheckTargets(ctx, r, organisationID, groups, landscapes)
}

// clearGraph deletes every edge and member, and the rings whose name is not in
// the new graph. The other rings keep their ID and their values (D-923).
func clearGraph(ctx context.Context, q *Queries, applicationID uuid.UUID, next RolloutGraph) error {
	names := make([]string, 0, len(next.Rings))
	for _, ring := range next.Rings {
		names = append(names, ring.Name)
	}
	if err := q.DeleteEdges(ctx, applicationID); err != nil {
		return fmt.Errorf("application: delete edges: %w", err)
	}
	if err := q.DeleteRingMembers(ctx, applicationID); err != nil {
		return fmt.Errorf("application: delete ring members: %w", err)
	}
	if err := q.DeleteOtherRings(ctx, DeleteOtherRingsParams{ApplicationID: applicationID, Names: names}); err != nil {
		return fmt.Errorf("application: delete rings: %w", err)
	}
	return nil
}

func writeGraph(ctx context.Context, q *Queries, applicationID uuid.UUID, g RolloutGraph) error {
	for _, ring := range g.Rings {
		ringID, err := q.UpsertRing(ctx, UpsertRingParams{ApplicationID: applicationID, Name: ring.Name})
		if err != nil {
			return fmt.Errorf("application: upsert ring: %w", err)
		}
		for _, id := range ring.GroupIDs {
			if err := q.InsertRingMember(ctx, InsertRingMemberParams{RingID: ringID, LandscapeGroupID: uuid.NullUUID{UUID: id, Valid: true}}); err != nil {
				return fmt.Errorf("application: insert ring member: %w", err)
			}
		}
		for _, id := range ring.LandscapeIDs {
			if err := q.InsertRingMember(ctx, InsertRingMemberParams{RingID: ringID, LandscapeID: uuid.NullUUID{UUID: id, Valid: true}}); err != nil {
				return fmt.Errorf("application: insert ring member: %w", err)
			}
		}
	}
	for _, e := range g.Edges {
		n, err := q.InsertEdge(ctx, InsertEdgeParams{ApplicationID: applicationID, FromRing: e.From, ToRing: e.To})
		if err != nil {
			return fmt.Errorf("application: insert edge: %w", err)
		}
		if n != 1 {
			return errors.New("application: insert edge: a validated edge names no ring")
		}
	}
	return nil
}

func graphToProto(g RolloutGraph) *applicationv1alpha1.Graph {
	out := &applicationv1alpha1.Graph{}
	for _, ring := range g.Rings {
		r := &applicationv1alpha1.Ring{Name: ring.Name}
		for _, id := range ring.GroupIDs {
			r.LandscapeGroupIds = append(r.LandscapeGroupIds, publicid.Format(publicid.LandscapeGroup, id))
		}
		for _, id := range ring.LandscapeIDs {
			r.LandscapeIds = append(r.LandscapeIds, publicid.Format(publicid.Landscape, id))
		}
		out.Rings = append(out.Rings, r)
	}
	for _, e := range g.Edges {
		out.Edges = append(out.Edges, &applicationv1alpha1.Edge{FromRing: e.From, ToRing: e.To})
	}
	return out
}

// ReplaceGraph replaces the rollout graph of the application at the version of the etag (D-921).
// It matches rings by name (D-923).
func (s *Service) ReplaceGraph(ctx context.Context, req *applicationv1alpha1.ReplaceGraphRequest) (*applicationv1alpha1.ReplaceGraphResponse, error) {
	org, prj, err := scopeOf(req.GetOrganisationId(), req.GetProjectId())
	if err != nil {
		return nil, err
	}
	id, err := publicid.Parse(publicid.Application, req.GetApplicationId())
	if err != nil {
		return nil, errNotFound()
	}
	version, err := versionOf("etag", req.GetEtag())
	if err != nil {
		return nil, err
	}
	graph, err := graphFromProto("graph", req.GetGraph())
	if err != nil {
		return nil, err
	}

	resp := &applicationv1alpha1.ReplaceGraphResponse{}
	err = s.pool.InTx(ctx, db.TxOptions{Isolation: db.ReadCommitted}, func(ctx context.Context, tx db.Tx) error {
		if err := requireProject(ctx, tx, org, prj); err != nil {
			return err
		}
		if _, err := Find(ctx, tx, prj, id); err != nil {
			return err
		}
		q := New(tx)
		row, err := q.BumpApplication(ctx, BumpApplicationParams{ProjectID: prj, ID: id, Version: version})
		if errors.Is(err, pgx.ErrNoRows) {
			return db.ErrStale
		}
		if err != nil {
			return fmt.Errorf("application: bump: %w", err)
		}
		if err := checkTargets(ctx, tx, org, graph); err != nil {
			return err
		}
		if err := clearGraph(ctx, q, id, graph); err != nil {
			return err
		}
		if err := writeGraph(ctx, q, id, graph); err != nil {
			return err
		}
		resp.Application, err = load(ctx, tx, applicationOf(row.ID, row.ProjectID, row.Name, row.Description, row.CreatedAt, row.Version))
		return err
	})
	if err := clientError(err); err != nil {
		return nil, err
	}
	s.logChange(ctx, "application graph replaced", prj, id)
	return resp, nil
}
