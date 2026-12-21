import type { DraftBody, DraftEdge, DraftRing } from "./draftBody";

// The pure edits of the rings (web spec §9l.3, §9l.4, D-939). Each returns a new draft.

export type Target = { kind: "group" | "landscape"; id: string };

// The schema allows 50 rings at most (public API spec §8).
export const maxRings = 50;
const maxNameLength = 63;

function sameTarget(a: Target, b: Target): boolean {
  return a.kind === b.kind && a.id === b.id;
}

function holds(ring: DraftRing, target: Target): boolean {
  return (target.kind === "group" ? ring.groupIds : ring.landscapeIds).includes(target.id);
}

function without(ring: DraftRing, target: Target): DraftRing {
  return target.kind === "group"
    ? { ...ring, groupIds: ring.groupIds.filter((id) => id !== target.id) }
    : { ...ring, landscapeIds: ring.landscapeIds.filter((id) => id !== target.id) };
}

function withTarget(ring: DraftRing, target: Target): DraftRing {
  if (holds(ring, target)) return ring;
  return target.kind === "group"
    ? { ...ring, groupIds: [...ring.groupIds, target.id] }
    : { ...ring, landscapeIds: [...ring.landscapeIds, target.id] };
}

function isEmpty(ring: DraftRing): boolean {
  return ring.groupIds.length === 0 && ring.landscapeIds.length === 0;
}

function targetsOf(ring: DraftRing): Target[] {
  return [
    ...ring.groupIds.map((id): Target => ({ kind: "group", id })),
    ...ring.landscapeIds.map((id): Target => ({ kind: "landscape", id })),
  ];
}

// Keeps only the edges between rings that exist.
function pruneEdges(rings: DraftRing[], edges: DraftEdge[]): DraftEdge[] {
  const names = new Set(rings.map((ring) => ring.name));
  return edges.filter((edge) => names.has(edge.from) && names.has(edge.to));
}

function leaveRing(draft: DraftBody, rings: DraftRing[]): DraftBody {
  return {
    ...draft,
    graph: { rings, edges: pruneEdges(rings, draft.graph.edges) },
  };
}

// The ring names allow a-z, 0-9, and "-". A taken name gets `-2`, `-3`, and so on, within 63 characters.
function uniqueName(wanted: string, taken: string[]): string {
  const base =
    wanted
      .toLowerCase()
      .replace(/[^a-z0-9-]+/g, "-")
      .slice(0, maxNameLength) || "ring";
  if (!taken.includes(base)) return base;
  for (let n = 2; ; n++) {
    const suffix = `-${n}`;
    const candidate = `${base.slice(0, maxNameLength - suffix.length)}${suffix}`;
    if (!taken.includes(candidate)) return candidate;
  }
}

export function leftOver(draft: DraftBody): Target[] {
  return [
    ...draft.landscapes.groupIds.map((id): Target => ({ kind: "group", id })),
    ...draft.landscapes.landscapeIds.map((id): Target => ({ kind: "landscape", id })),
  ];
}

// Every target that a ring holds or that is left over.
export function pickedTargets(draft: DraftBody): Target[] {
  return [...draft.graph.rings.flatMap(targetsOf), ...leftOver(draft)];
}

function leftOverWith(draft: DraftBody, target: Target): DraftBody["landscapes"] {
  return target.kind === "group"
    ? { ...draft.landscapes, groupIds: [...draft.landscapes.groupIds, target.id] }
    : { ...draft.landscapes, landscapeIds: [...draft.landscapes.landscapeIds, target.id] };
}

function leftOverWithout(draft: DraftBody, target: Target): DraftBody["landscapes"] {
  return {
    groupIds: draft.landscapes.groupIds.filter((id) => target.kind !== "group" || id !== target.id),
    landscapeIds: draft.landscapes.landscapeIds.filter(
      (id) => target.kind !== "landscape" || id !== target.id,
    ),
  };
}

// Picking creates a ring with the name of the target and without an edge. With 50 rings it stays left over.
export function pickTarget(draft: DraftBody, target: Target, name: string): DraftBody {
  if (pickedTargets(draft).some((picked) => sameTarget(picked, target))) return draft;
  if (draft.graph.rings.length >= maxRings) {
    return { ...draft, landscapes: leftOverWith(draft, target) };
  }
  const ring: DraftRing = withTarget(
    {
      name: uniqueName(
        name,
        draft.graph.rings.map((r) => r.name),
      ),
      groupIds: [],
      landscapeIds: [],
    },
    target,
  );
  return { ...draft, graph: { ...draft.graph, rings: [...draft.graph.rings, ring] } };
}

// Removes the target from its ring and from the left over. A ring that turns empty goes away with its edges.
export function dropTarget(draft: DraftBody, target: Target): DraftBody {
  const rings = draft.graph.rings
    .map((ring) => ({ ring, held: holds(ring, target) }))
    .map(({ ring, held }) => ({ ring: held ? without(ring, target) : ring, vanishes: held }))
    .filter(({ ring, vanishes }) => !(vanishes && isEmpty(ring)))
    .map(({ ring }) => ring);
  return { ...leaveRing(draft, rings), landscapes: leftOverWithout(draft, target) };
}

// The ring holds exactly these targets. A target that another ring holds moves, and a ring that
// loses its last target goes away with its edges (web spec §9l.4).
export function holdTargets(draft: DraftBody, ringName: string, targets: Target[]): DraftBody {
  const rings: DraftRing[] = [];
  for (const ring of draft.graph.rings) {
    if (ring.name === ringName) {
      rings.push({
        ...ring,
        groupIds: targets.filter((t) => t.kind === "group").map((t) => t.id),
        landscapeIds: targets.filter((t) => t.kind === "landscape").map((t) => t.id),
      });
      continue;
    }
    const kept = targets.reduce((current, target) => without(current, target), ring);
    const lostSome = targetsOf(kept).length < targetsOf(ring).length;
    if (lostSome && isEmpty(kept)) continue;
    rings.push(kept);
  }
  const landscapes = targets.reduce(
    (current, target) => leftOverWithout({ ...draft, landscapes: current }, target),
    draft.landscapes,
  );
  // A target that the ring let go of is left over, so no pick is lost silently.
  const held = draft.graph.rings.find((ring) => ring.name === ringName);
  let result: DraftBody = { ...leaveRing(draft, rings), landscapes };
  for (const target of held ? targetsOf(held) : []) {
    if (!targets.some((t) => sameTarget(t, target))) {
      result = { ...result, landscapes: leftOverWith(result, target) };
    }
  }
  return result;
}

// Whether the edge `from` -> `to` closes a cycle: `to` already leads to `from`, or both are one ring.
export function closesCycle(graph: DraftBody["graph"], from: string, to: string): boolean {
  if (from === to) return true;
  const next = new Map<string, string[]>();
  for (const edge of graph.edges) next.set(edge.from, [...(next.get(edge.from) ?? []), edge.to]);
  const seen = new Set<string>();
  const stack = [to];
  while (stack.length > 0) {
    const ring = stack.pop() as string;
    if (ring === from) return true;
    if (seen.has(ring)) continue;
    seen.add(ring);
    stack.push(...(next.get(ring) ?? []));
  }
  return false;
}

// The rings that `ring` deploys after, in the order of the rings.
export function predecessors(graph: DraftBody["graph"], ring: string): string[] {
  const names = new Set(graph.edges.filter((edge) => edge.to === ring).map((edge) => edge.from));
  return graph.rings.map((r) => r.name).filter((name) => names.has(name));
}

// "Deploys after": replaces the edges that lead into `ring`. An edge that would close a cycle is skipped.
export function setPredecessors(draft: DraftBody, ring: string, after: string[]): DraftBody {
  let edges = draft.graph.edges.filter((edge) => edge.to !== ring);
  for (const from of after) {
    if (from === ring || !draft.graph.rings.some((r) => r.name === from)) continue;
    if (closesCycle({ rings: draft.graph.rings, edges }, from, ring)) continue;
    edges = [...edges, { from, to: ring }];
  }
  return { ...draft, graph: { ...draft.graph, edges } };
}

// An edge between two rings by their positions. Names can repeat while a person types, so an edge
// by name can no longer say which ring it joins.
export type IndexEdge = { from: number; to: number };

// Valid only while the ring names are unique.
export function edgesByIndex(graph: DraftBody["graph"]): IndexEdge[] {
  const at = (name: string) => graph.rings.findIndex((ring) => ring.name === name);
  return graph.edges
    .map((edge) => ({ from: at(edge.from), to: at(edge.to) }))
    .filter((edge) => edge.from >= 0 && edge.to >= 0);
}

export function hasUniqueNames(rings: DraftRing[]): boolean {
  return new Set(rings.map((ring) => ring.name)).size === rings.length;
}

// A new name keeps the edges and the targets of the ring at `index`. It does not check the name;
// the rules do, so two rings may share a name for a moment. `edges` says which rings the edges join
// when the names are no longer unique.
export function renameRing(
  draft: DraftBody,
  index: number,
  to: string,
  edges: IndexEdge[] = edgesByIndex(draft.graph),
): DraftBody {
  const rings = draft.graph.rings.map((ring, i) => (i === index ? { ...ring, name: to } : ring));
  return {
    ...draft,
    graph: {
      rings,
      edges: edges.map((edge) => ({ from: rings[edge.from].name, to: rings[edge.to].name })),
    },
  };
}

// Adds an empty ring. Returns the draft unchanged at 50 rings.
export function addRing(draft: DraftBody): { draft: DraftBody; name: string } {
  if (draft.graph.rings.length >= maxRings) return { draft, name: "" };
  const name = uniqueName(
    "ring",
    draft.graph.rings.map((r) => r.name),
  );
  const ring: DraftRing = { name, groupIds: [], landscapeIds: [] };
  return {
    draft: { ...draft, graph: { ...draft.graph, rings: [...draft.graph.rings, ring] } },
    name,
  };
}

// The targets of the ring stay left over, and its edges go.
export function removeRing(draft: DraftBody, name: string): DraftBody {
  const ring = draft.graph.rings.find((r) => r.name === name);
  if (!ring) return draft;
  const rings = draft.graph.rings.filter((r) => r.name !== name);
  let result = leaveRing(draft, rings);
  for (const target of targetsOf(ring)) {
    result = { ...result, landscapes: leftOverWith(result, target) };
  }
  return result;
}

// The rings that deploy after no other ring.
export function startRings(graph: DraftBody["graph"]): string[] {
  const later = new Set(graph.edges.map((edge) => edge.to));
  return graph.rings.map((ring) => ring.name).filter((name) => !later.has(name));
}
