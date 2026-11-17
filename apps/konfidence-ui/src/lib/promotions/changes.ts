import type { ChangeListItem, ChangeState } from "@konfidence/design-system/components";
import type { VectorDiff } from "#lib/konfidence-api/types.ts";

const PREVIEW_LENGTH = 80;
const JSON_INDENT = 2;
const STATE_ORDER: Record<ChangeState, number> = { added: 0, changed: 1, removed: 2 };

interface ValuePresentation {
  value: string | boolean;
  text: string;
  preview: string;
  popover: boolean;
}
interface PresentedChange {
  item: ChangeListItem;
  old?: ValuePresentation;
  new?: ValuePresentation;
}

const presentValue = (value: unknown): ValuePresentation | undefined => {
  if (value === undefined) {
    return undefined;
  }
  const structured = value !== null && typeof value === "object";
  const displayValue = value === "" ? '""' : value;
  const text =
    typeof displayValue === "string"
      ? displayValue
      : (JSON.stringify(displayValue, undefined, JSON_INDENT) ?? String(displayValue));
  const compact = structured ? (JSON.stringify(value) ?? text) : text;
  return {
    popover: structured || text.length > PREVIEW_LENGTH || text.includes("\n"),
    preview: compact.length > PREVIEW_LENGTH ? `${compact.slice(0, PREVIEW_LENGTH)}…` : compact,
    text,
    value: typeof value === "boolean" ? value : text,
  };
};

const presentChange = ({
  id,
  name,
  state,
  oldValue,
  newValue,
}: {
  id: string;
  name: string;
  state: ChangeState;
  oldValue?: unknown;
  newValue?: unknown;
}): PresentedChange => {
  const old = state === "added" ? undefined : presentValue(oldValue);
  const next = state === "removed" ? undefined : presentValue(newValue);
  return {
    item: { id, name, newValue: next?.value, oldValue: old?.value, state },
    new: next,
    old,
  };
};

const section = (changes: PresentedChange[]) => {
  const sorted = changes.toSorted(
    (left, right) =>
      STATE_ORDER[left.item.state] - STATE_ORDER[right.item.state] ||
      left.item.name.localeCompare(right.item.name),
  );
  return {
    items: sorted.map(({ item }) => item),
    values: new Map(sorted.map((change) => [change.item.id, { new: change.new, old: change.old }])),
  };
};

const promotionChanges = (diff: Readonly<VectorDiff>) => ({
  artifacts: section(
    diff.components.flatMap((change) =>
      change.changeType === "unchanged"
        ? []
        : [
            presentChange({
              id: `artifact:${change.componentName}`,
              name: change.componentName,
              newValue: change.rightVersion,
              oldValue: change.leftVersion,
              state: change.changeType,
            }),
          ],
    ),
  ),
  features: section(
    (diff.config?.features ?? []).flatMap((change) =>
      change.changeType === "unchanged"
        ? []
        : [
            presentChange({
              id: `feature:${change.key}`,
              name: change.key,
              newValue: change.rightValue,
              oldValue: change.leftValue,
              state: change.changeType,
            }),
          ],
    ),
  ),
});

export { promotionChanges };
export type { ValuePresentation };
