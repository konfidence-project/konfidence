import { describe, expect, it } from "vitest";
import { projectPromotionUrl } from "./url.ts";

describe("projectPromotionUrl", () => {
  it("opens the exact promotion in its project's promotions view", () => {
    expect(projectPromotionUrl("payments", "promo-1", false)).toBe(
      "/projects/payments/promotions?promotionId=promo-1",
    );
  });

  it("preserves embedded mode", () => {
    expect(projectPromotionUrl("payments", "promo-1", true)).toBe(
      "/projects/payments/promotions?promotionId=promo-1&embedded=1",
    );
  });

  it("encodes promotion ids containing reserved characters", () => {
    const url = new URL(
      projectPromotionUrl("payments", "promo/one & two", false),
      "http://localhost",
    );
    expect(url.searchParams.get("promotionId")).toBe("promo/one & two");
    expect([...url.searchParams.keys()]).toEqual(["promotionId"]);
  });
});
