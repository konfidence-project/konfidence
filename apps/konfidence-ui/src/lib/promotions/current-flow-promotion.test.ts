import { describe, expect, it } from "vitest";
import type { VectorPromotionConfig } from "#lib/konfidence-api/types.ts";
import { currentFlowPromotion } from "./current-flow-promotion.ts";

describe("currentFlowPromotion", () => {
  it("does not fall back to finished, rejected, unknown-state or differently scoped source promotions", () => {
    const source = { kind: "Stage", landscape: "dev", name: "app" } as const;
    const target = { kind: "Stage", landscape: "test", name: "app" } as const;
    expect(
      currentFlowPromotion({
        id: "flow",
        promotions: [
          { id: "history", source, status: "Succeeded", target, vector: "history" },
          { id: "rejected", source, status: "Rejected", target, vector: "rejected" },
          { id: "unknown", source, target, vector: "unknown" },
          {
            id: "different-source",
            source: { ...source, landscape: "other" },
            status: "Blocked",
            target,
            vector: "other",
          },
        ],
        source,
        target,
      }),
    ).toBeUndefined();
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
