import type { Target } from "./graph";

// A landscape counts for a group when its labels carry every pair of the selector (web spec §9l.3).
// A pending enrolment counts too (D-937), so the caller passes every landscape.
export function matches(labels: Record<string, string>, selector: Record<string, string>): boolean {
  return Object.entries(selector).every(
    ([key, value]) => Object.hasOwn(labels, key) && labels[key] === value,
  );
}

type PickableLandscape = { id: string; labels: Record<string, string> };
type PickableGroup = { id: string; selector: Record<string, string> };

// Counts each landscape once, also when two groups or a group and a single landscape share it.
export function countLandscapes(
  targets: Target[],
  groups: PickableGroup[],
  landscapes: PickableLandscape[],
): number {
  const distinct = new Set<string>();
  for (const target of targets) {
    if (target.kind === "landscape") {
      if (landscapes.some(({ id }) => id === target.id)) distinct.add(target.id);
      continue;
    }
    const group = groups.find(({ id }) => id === target.id);
    if (!group) continue;
    for (const landscape of landscapes) {
      if (matches(landscape.labels, group.selector)) distinct.add(landscape.id);
    }
  }
  return distinct.size;
}

// The filter matches the name, and a label as `key=value`, without regard to case.
export function filterTargets(
  text: string,
): (item: {
  name: string;
  labels?: Record<string, string>;
  selector?: Record<string, string>;
}) => boolean {
  const needle = text.trim().toLowerCase();
  return (item) => {
    if (needle === "") return true;
    if (item.name.toLowerCase().includes(needle)) return true;
    const pairs = Object.entries({ ...item.labels, ...item.selector });
    return pairs.some(([key, value]) => `${key}=${value}`.toLowerCase().includes(needle));
  };
}
