import type { Landscape, VectorPromotionConfig } from "#lib/konfidence-api/types.ts";
import { EXPLICIT_APPROVAL_GATE } from "./gates.ts";
import type { PromotionAction } from "#lib/konfidence-api/promotion-actions.ts";

type Promotion = VectorPromotionConfig["promotions"][number];
type PromotionReference = Promotion["source"] | Promotion["target"];

const approvalGate = (promotion: Promotion) =>
  promotion.gates?.find((gate) => gate.type === EXPLICIT_APPROVAL_GATE);

const canChangePromotion = (promotion: Promotion): boolean =>
  promotion.status === "Waiting" && !promotion.override;

const isApprovalPending = (promotion: Promotion): boolean =>
  canChangePromotion(promotion) && approvalGate(promotion)?.state === "Pending";

const canExecutePromotionAction = (promotion: Promotion, action: PromotionAction): boolean => {
  if (!canChangePromotion(promotion)) {
    return false;
  }
  if (action === "reject" || action === "bypassGates") {
    return true;
  }
  const state = approvalGate(promotion)?.state;
  return action === "approve" ? state === "Pending" || state === "Error" : state === "Satisfied";
};

const promotionReasonError = (value: string): string | undefined => {
  const reason = value.trim();
  if (!reason) {
    return "Enter a reason.";
  }
  // The Go API additionally enforces a UTF-8 byte limit, unlike OpenAPI maxLength.
  const maxReasonBytes = 1024;
  if (new TextEncoder().encode(reason).length > maxReasonBytes) {
    return "The reason must not exceed 1024 UTF-8 bytes.";
  }
  return undefined;
};

const displayStatus = (promotion: Promotion): Promotion["status"] =>
  promotion.override?.type === "Reject" ? "Rejected" : promotion.status;

const statusLabel = (promotion: Promotion): string => {
  const status = displayStatus(promotion);
  return status === "InProgress" ? "In progress" : (status ?? "Unknown");
};

const STATUS_ICONS: Record<NonNullable<Promotion["status"]>, string> = {
  Blocked: "media-pause",
  InProgress: "synchronize",
  Ready: "arrow-right",
  Rejected: "decline",
  Succeeded: "accept",
  Superseded: "redo",
  Waiting: "history",
};

const statusIcon = (promotion: Promotion): string => {
  const status = displayStatus(promotion);
  return status ? STATUS_ICONS[status] : "question-mark";
};

const statusTone = (promotion: Promotion): string => {
  switch (displayStatus(promotion)) {
    case "Waiting": {
      return "queued";
    }
    case "Ready": {
      return "queued";
    }
    case "InProgress": {
      return "promoting";
    }
    case "Blocked":
    case "Rejected": {
      return "error";
    }
    case "Superseded": {
      return "neutral";
    }
    case "Succeeded": {
      return "healthy";
    }
    default: {
      return "unknown";
    }
  }
};

const landscapeLabel = (
  id: Landscape["id"] | undefined,
  landscapes: readonly Landscape[],
): string => {
  const landscape = landscapes.find((item) => item.id === id);
  if (!landscape) {
    return id ?? "Unresolved landscape";
  }
  const nameIsShared = landscapes.some(
    (item) => item.id !== landscape.id && item.name === landscape.name,
  );
  return nameIsShared ? `${landscape.name} (${landscape.id})` : landscape.name;
};

const referenceLabel = (
  reference: PromotionReference,
  landscapes: readonly Landscape[],
): string => {
  if (reference.kind === "VectorTemplate") {
    return `VectorTemplate: ${reference.name}`;
  }
  return `${landscapeLabel(reference.landscape, landscapes)}/${reference.name}`;
};

interface PromotionGroup {
  config: VectorPromotionConfig;
  promotions: readonly Promotion[];
  latestWaiting: Promotion | undefined;
  waiting: number;
}

const toPromotionGroup = (
  config: VectorPromotionConfig,
  promotions: readonly Promotion[] = config.promotions,
): PromotionGroup => {
  const ordered = promotions.toSorted(
    (left, right) =>
      (right.sequence ?? -Infinity) - (left.sequence ?? -Infinity) ||
      left.id.localeCompare(right.id),
  );
  const waiting = ordered.filter(
    (promotion) => promotion.status === "Waiting" && promotion.override?.type !== "Reject",
  );
  return {
    config,
    latestWaiting: waiting[0],
    promotions: ordered,
    waiting: waiting.length,
  };
};

export {
  approvalGate,
  canChangePromotion,
  canExecutePromotionAction,
  isApprovalPending,
  promotionReasonError,
  landscapeLabel,
  referenceLabel,
  statusIcon,
  statusLabel,
  statusTone,
  toPromotionGroup,
};
export type { Promotion, PromotionGroup, PromotionReference };
