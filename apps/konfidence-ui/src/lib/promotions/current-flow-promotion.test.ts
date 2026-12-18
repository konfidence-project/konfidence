import { describe, expect, it } from "vitest";
import type { VectorPromotionConfig } from "#lib/konfidence-api/types.ts";
import { currentFlowPromotion } from "./current-flow-promotion.ts";

describe("currentFlowPromotion", () => {
  it("does not fall back to promotions of a different source or target", () => {
    const source = { kind: "Stage", landscape: "dev", name: "app" } as const;
    const target = { kind: "Stage", landscape: "test", name: "app" } as const;
    expect(
      currentFlowPromotion({
        id: "flow",
        promotions: [
          {
            id: "different-source",
            source: { ...source, landscape: "other" },
            status: "Blocked",
            target,
            vector: "other",
          },
          {
            id: "different-target",
            source,
            status: "Succeeded",
            target: { ...target, landscape: "other" },
            vector: "other",
          },
          {
            id: "different-kind",
            source: { ...source, kind: "VectorTemplate" },
            status: "Succeeded",
            target,
            vector: "other",
          },
        ],
        source,
        target,
      }),
    ).toBeUndefined();
  });
  it.each(["Succeeded", "Rejected", "Superseded", undefined] as const)(
    "falls back to the newest matching promotion with status %s",
    (status) => {
      const source = { kind: "Stage", landscape: "dev", name: "app" } as const;
      const target = { kind: "Stage", landscape: "test", name: "app" } as const;
      expect(
        currentFlowPromotion({
          id: "flow",
          promotions: [
            { id: "old", sequence: 1, source, status: "Succeeded", target, vector: "v1" },
            { id: "latest", sequence: 2, source, status, target, vector: "v2" },
          ],
          source,
          target,
        })?.id,
      ).toBe("latest");
    },
  );
  it("returns undefined when the connection has no promotions", () => {
    expect(
      currentFlowPromotion({
        id: "flow",
        promotions: [],
        source: { kind: "Stage", landscape: "dev", name: "app" },
        target: { kind: "Stage", landscape: "test", name: "app" },
      }),
    ).toBeUndefined();
  });
  it("keeps a rejection override inspectable when no promotion is open", () => {
    const source = { kind: "Stage", landscape: "dev", name: "app" } as const;
    const target = { kind: "Stage", landscape: "test", name: "app" } as const;
    const promotion = {
      id: "rejected",
      override: { reason: "no", setAt: "2026-01-01T00:00:00Z", setBy: "user", type: "Reject" },
      source,
      status: "Waiting",
      target,
      vector: "v1",
    } as const;
    expect(currentFlowPromotion({ id: "flow", promotions: [promotion], source, target })).toBe(
      promotion,
    );
  });
  it("uses a deterministic id tie-break when sequences are absent", () => {
    const source = { kind: "Stage", landscape: "dev", name: "app" } as const;
    const target = { kind: "Stage", landscape: "test", name: "app" } as const;
    expect(
      currentFlowPromotion({
        id: "flow",
        promotions: [
          { id: "b", source, status: "Succeeded", target, vector: "v1" },
          { id: "a", source, status: "Succeeded", target, vector: "v2" },
        ],
        source,
        target,
      })?.id,
    ).toBe("a");
  });
  it("selects the newest open promotion of the current connection, not an old target or rejection", () => {
    const source = { kind: "Stage", landscape: "dev", name: "app" } as const;
    const target = { kind: "Stage", landscape: "test", name: "app" } as const;
    const config: VectorPromotionConfig = {
      id: "flow",
      promotions: [
        { id: "ready", sequence: 1, source, status: "Ready", target, vector: "v1" },
        { id: "waiting", sequence: 2, source, status: "Waiting", target, vector: "v2" },
        {
          id: "old-target",
          sequence: 3,
          source,
          status: "Ready",
          target: { ...target, landscape: "prod" },
          vector: "v3",
        },
        {
          id: "rejected",
          override: { reason: "no", setAt: "2026-01-01T00:00:00Z", setBy: "user", type: "Reject" },
          sequence: 4,
          source,
          status: "Waiting",
          target,
          vector: "v4",
        },
        { id: "done", sequence: 5, source, status: "Succeeded", target, vector: "v5" },
      ],
      source,
      target,
    };
    expect(currentFlowPromotion(config)?.id).toBe("waiting");
    expect(config.promotions.map(({ id }) => id)).toEqual([
      "ready",
      "waiting",
      "old-target",
      "rejected",
      "done",
    ]);
  });
});
