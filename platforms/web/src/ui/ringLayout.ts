export type RingNode = { name: string; after: string[] };

export type Placed = { name: string; column: number; x: number; y: number };

export type RingLayout = {
  rings: Placed[];
  edges: { from: string; to: string }[];
  width: number;
  height: number;
};

export const ringWidth = 184;
export const ringHeight = 90;
const columnGap = 32;
const rowGap = 40;
const pitch = ringHeight + rowGap;
const padding = 16;

// The layout is a pure function of the rings, so the same graph always gets the same drawing
// (web spec §9m). A ring stands one column to the right of its furthest predecessor.
export function layoutRings(rings: RingNode[]): RingLayout {
  const known = new Set(rings.map((r) => r.name));
  const edges = rings.flatMap((r) =>
    r.after.filter((a) => known.has(a) && a !== r.name).map((a) => ({ from: a, to: r.name })),
  );
  const preds = new Map(
    rings.map((r) => [r.name, edges.filter((e) => e.to === r.name).map((e) => e.from)]),
  );

  // The longest path from a root. The visiting set breaks a cycle that a draft may hold
  // for a moment, so the drawing never hangs.
  const column = new Map<string, number>();
  const visiting = new Set<string>();
  const columnOf = (name: string): number => {
    const cached = column.get(name);
    if (cached !== undefined) return cached;
    if (visiting.has(name)) return 0;
    visiting.add(name);
    const c = Math.max(-1, ...(preds.get(name) ?? []).map(columnOf)) + 1;
    visiting.delete(name);
    column.set(name, c);
    return c;
  };
  rings.forEach((r) => columnOf(r.name));

  const order = new Map(rings.map((r, i) => [r.name, i]));
  const columns = Math.max(0, ...[...column.values()].map((c) => c + 1));
  const y = new Map<string, number>();
  for (let c = 0; c < columns; c++) {
    const members = rings.filter((r) => column.get(r.name) === c).map((r) => r.name);
    const desired = new Map(
      members.map((name) => {
        const above = (preds.get(name) ?? []).filter((p) => y.has(p));
        const mean = above.length
          ? above.reduce((sum, p) => sum + (y.get(p) ?? 0), 0) / above.length
          : (order.get(name) ?? 0) * pitch;
        return [name, mean];
      }),
    );
    members.sort(
      (a, b) =>
        (desired.get(a) ?? 0) - (desired.get(b) ?? 0) || (order.get(a) ?? 0) - (order.get(b) ?? 0),
    );
    let floor = -Infinity;
    for (const name of members) {
      const at = Math.max(desired.get(name) ?? 0, floor);
      y.set(name, at);
      floor = at + pitch;
    }
  }

  const top = Math.min(0, ...y.values());
  const placed = rings
    .map((r) => {
      const c = column.get(r.name) ?? 0;
      return {
        name: r.name,
        column: c,
        x: padding + c * (ringWidth + columnGap),
        y: padding + (y.get(r.name) ?? 0) - top,
      };
    })
    .sort(
      (a, b) =>
        a.column - b.column || a.y - b.y || (order.get(a.name) ?? 0) - (order.get(b.name) ?? 0),
    );

  return {
    rings: placed,
    edges,
    width: columns ? padding * 2 + columns * ringWidth + (columns - 1) * columnGap : 0,
    height: placed.length
      ? padding * 2 + Math.max(...placed.map((p) => p.y - padding)) + ringHeight
      : 0,
  };
}
