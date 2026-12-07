import { describe, expect, it } from "vitest";
import type { VectorDiff } from "#lib/konfidence-api/types.ts";
import { promotionChanges } from "./changes.ts";

describe("promotionChanges", () => {
  it("uses value popovers only for structures, multiline strings or strings over eighty characters", () => {
    const result = promotionChanges({
      components: [],
      config: {
        features: [
          { changeType: "changed", key: "disabled", leftValue: true, rightValue: false },
          { changeType: "changed", key: "string", leftValue: false, rightValue: "false" },
          { changeType: "added", key: "array", rightValue: [] },
          { changeType: "added", key: "multiline", rightValue: "first\nsecond" },
          { changeType: "added", key: "long", rightValue: "x".repeat(81) },
          { changeType: "added", key: "short", rightValue: "x".repeat(80) },
        ],
      },
      left: "left",
      right: "right",
    });
    expect(result.features.items.find(({ name }) => name === "disabled")).toMatchObject({
      newValue: false,
      oldValue: true,
      state: "changed",
    });
    expect(result.features.items.find(({ name }) => name === "disabled")?.label).toBeUndefined();
    expect(result.features.items.find(({ name }) => name === "string")?.label).toBeUndefined();
    expect(result.features.values.get("feature:string")?.new?.value).toBe("false");
    expect(result.features.values.get("feature:array")?.new?.popover).toBe(true);
    expect(result.features.values.get("feature:multiline")?.new?.popover).toBe(true);
    expect(result.features.values.get("feature:long")?.new?.text).toHaveLength(81);
    expect(result.features.values.get("feature:long")?.new?.popover).toBe(true);
    expect(result.features.values.get("feature:short")?.new?.popover).toBe(false);
  });
  it("maps API changes in old-to-new order, sorts display copies and preserves all JSON values", () => {
    const diff: VectorDiff = {
      components: [
        { changeType: "removed", componentName: "z", leftVersion: "1" },
        { changeType: "unchanged", componentName: "same", leftVersion: "1", rightVersion: "1" },
        { changeType: "changed", componentName: "b", leftVersion: "2", rightVersion: "1" },
        { changeType: "added", componentName: "a", rightVersion: "3" },
      ],
      config: {
        authored: [{ changeType: "added", key: "excluded", rightValue: "hidden" }],
        features: [
          { changeType: "changed", key: "toggle", leftValue: false, rightValue: true },
          { changeType: "added", key: "object", rightValue: { enabled: false } },
          { changeType: "added", key: "nothing", rightValue: null },
          { changeType: "added", key: "zero", rightValue: 0 },
          { changeType: "added", key: "empty", rightValue: "" },
          { changeType: "added", key: "off", rightValue: false },
        ],
      },
      left: "old",
      right: "new",
    };
    const result = promotionChanges(diff);
    expect(result.artifacts.items.map(({ name }) => name)).toEqual(["a", "b", "z"]);
    expect(result.artifacts.items[1]).toMatchObject({
      newValue: "1",
      oldValue: "2",
      state: "changed",
    });
    expect(result.features.items.find(({ name }) => name === "toggle")).toMatchObject({
      newValue: true,
      oldValue: false,
      state: "changed",
    });
    expect(result.features.items.find(({ name }) => name === "off")).toMatchObject({
      newValue: false,
      state: "added",
    });
    expect(result.features.items.find(({ name }) => name === "nothing")?.newValue).toBe("null");
    expect(result.features.items.find(({ name }) => name === "zero")?.newValue).toBe("0");
    expect(result.features.items.find(({ name }) => name === "empty")?.newValue).toBe('""');
    expect(result.features.values.get("feature:object")?.new).toMatchObject({
      popover: true,
      text: '{\n  "enabled": false\n}',
    });
    expect(diff.components[0].componentName).toBe("z");
  });
});
