import type { VectorPromotionConfig } from "#lib/konfidence-api/types.ts";
import { toPromotionGroup } from "./promotions.ts";
import type { Promotion, PromotionReference } from "./promotions.ts";

const sameReference = (left: PromotionReference, right: PromotionReference): boolean =>
  left.kind === right.kind && left.landscape === right.landscape && left.name === right.name;

const currentFlowPromotion = (config: VectorPromotionConfig): Promotion | undefined => {
  const promotions = toPromotionGroup(config).promotions.filter(
    (promotion) =>
      sameReference(promotion.source, config.source) &&
      sameReference(promotion.target, config.target),
  );
  // Prefer the newest open promotion. Once none is open, keep the latest result
  // visible and inspectable, including rejections and unknown states.
  return (
    promotions.find(
      (promotion) =>
        (promotion.status === "Waiting" ||
          promotion.status === "Ready" ||
          promotion.status === "InProgress" ||
          promotion.status === "Blocked") &&
        promotion.override?.type !== "Reject",
    ) ?? promotions[0]
  );
};

export { currentFlowPromotion };
