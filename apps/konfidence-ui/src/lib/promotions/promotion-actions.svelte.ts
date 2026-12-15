import { createContext, onDestroy } from "svelte";
import type {
  PromotionActionReference,
  PromotionActionRequest,
} from "#lib/konfidence-api/promotion-actions.ts";
import type { useVectorPromotionConfigs } from "#lib/queries.svelte.ts";
import type { Promotion } from "./promotions.ts";
import { canExecutePromotionAction, promotionReasonError } from "./promotions.ts";
import { usePromotionMutations } from "./promotion-mutations.svelte.ts";
import {
  HTTP_BAD_REQUEST,
  HTTP_CONFLICT,
  HTTP_FORBIDDEN,
  HTTP_INTERNAL_SERVER_ERROR,
  HTTP_NOT_FOUND,
  HTTP_UNAUTHORIZED,
  HTTP_UNPROCESSABLE_ENTITY,
} from "#lib/http-status.ts";

const actionErrorMessage = (
  status: number | undefined,
  request: PromotionActionRequest,
): string => {
  if (status === undefined || status >= HTTP_INTERNAL_SERVER_ERROR) {
    return "The outcome is unknown. The decision may have been recorded. Check the refreshed data before choosing whether to try again.";
  }
  switch (status) {
    case HTTP_BAD_REQUEST: {
      return "reason" in request
        ? "The request was not accepted. Check the reason and try again."
        : "The request was not accepted. You can try again.";
    }
    case HTTP_UNAUTHORIZED: {
      return "Your session has expired. Sign in again.";
    }
    case HTTP_FORBIDDEN: {
      return "You do not have access to this project.";
    }
    case HTTP_NOT_FOUND: {
      return "The promotion or project was not found. Check the refreshed data.";
    }
    case HTTP_CONFLICT: {
      return "The promotion changed concurrently. Check the refreshed data and try again.";
    }
    case HTTP_UNPROCESSABLE_ENTITY: {
      return "This action is no longer allowed for the current promotion state. Check the refreshed data.";
    }
    default: {
      return `The request was not accepted (HTTP ${status}). You can try again.`;
    }
  }
};

type PromotionQuery = Pick<
  ReturnType<typeof useVectorPromotionConfigs>,
  "data" | "loading" | "error" | "reload"
>;
type Notice =
  | { message: string; error: true }
  | {
      message: string;
      error: false;
      refreshPending: boolean;
      refreshWarning?: string;
      reference: PromotionActionReference;
    };
interface PromotionDecision {
  action: "reject" | "bypassGates";
  open: boolean;
  promotion: Promotion;
  trigger?: HTMLElement;
  groupFocusId?: string;
  error?: string;
}

// eslint-disable-next-line max-statements -- State and cleanup share the lifetime of this page context.
const createPromotionActions = (projectId: () => string, query: PromotionQuery) => {
  const mutations = usePromotionMutations();
  let notice = $state<Notice>();
  let dialog = $state<PromotionDecision>();
  let revision = 0;
  let active = true;
  const reference = (promotion: Promotion) => ({
    projectId: projectId(),
    vectorPromotionId: promotion.id,
  });

  $effect(() => {
    projectId();
    return () => {
      revision += 1;
      notice = undefined;
      dialog = undefined;
    };
  });
  $effect(() => {
    if (notice && !notice.error) {
      notice.refreshPending = mutations.busy(notice.reference);
      notice.refreshWarning = mutations.refreshFailed(notice.reference)
        ? "The decision was accepted, but its refresh failed. The displayed promotion data may be out of date. Refresh promotions before making another decision."
        : undefined;
    }
  });
  onDestroy(() => {
    active = false;
  });

  const currentPromotion = (id: string): Promotion | undefined =>
    query.data?.flatMap((config) => config.promotions).find((promotion) => promotion.id === id);
  // eslint-disable-next-line max-statements -- Keep the captured intent, await and guarded feedback in one sequence.
  const execute = async (promotion: Promotion, request: PromotionActionRequest): Promise<void> => {
    const current = currentPromotion(promotion.id);
    if (
      !current ||
      !canExecutePromotionAction(current, request.action) ||
      mutations.busy(reference(promotion))
    ) {
      return;
    }
    const target = reference(promotion);
    const run = ++revision;
    const decision = dialog?.open ? dialog : undefined;
    notice = undefined;
    if (decision) {
      decision.error = undefined;
    }
    const result = await mutations.execute(target, request);
    if (!active || run !== revision || target.projectId !== projectId() || !result) {
      return;
    }
    if (result.success) {
      if (dialog) {
        dialog.open = false;
      }
      const messages = {
        approve: `Promotion ${promotion.id} approved.`,
        bypassGates: `Gate bypass recorded for promotion ${promotion.id}.`,
        reject: `Rejection recorded for promotion ${promotion.id}.`,
        "revoke-approval": `Approval revoked for promotion ${promotion.id}.`,
      };
      notice = {
        error: false,
        message: messages[request.action],
        reference: target,
        refreshPending: true,
      };
    } else {
      const message = `Promotion ${promotion.id}: ${actionErrorMessage(result.status, request)}`;
      if (decision && dialog === decision) {
        decision.error = message;
      } else {
        notice = { error: true, message };
      }
    }
  };

  return {
    get active() {
      return active;
    },
    busy: (promotion: Promotion) => mutations.busy(reference(promotion)),
    get canConfirm() {
      const current = dialog && currentPromotion(dialog.promotion.id);
      return !!current && !!dialog?.open && canExecutePromotionAction(current, dialog.action);
    },
    closeDecision() {
      if (dialog && !mutations.submitting(reference(dialog.promotion))) {
        dialog.open = false;
      }
    },
    async confirm(reason: string) {
      if (dialog?.open && !promotionReasonError(reason)) {
        await execute(dialog.promotion, { action: dialog.action, reason: reason.trim() });
      }
    },
    get dialog() {
      return dialog;
    },
    dismissNotice: () => {
      notice = undefined;
    },
    execute,
    get notice() {
      return notice;
    },
    openDecision(promotion: Promotion, action: PromotionDecision["action"], trigger?: HTMLElement) {
      if (!canExecutePromotionAction(promotion, action) || mutations.busy(reference(promotion))) {
        return;
      }
      revision += 1;
      notice = undefined;
      const config = query.data?.find((item) =>
        item.promotions.some(({ id }) => id === promotion.id),
      );
      dialog = {
        action,
        groupFocusId: config ? `promotion-group-${config.id}` : undefined,
        open: true,
        promotion,
        trigger:
          trigger ??
          (document.activeElement instanceof HTMLElement ? document.activeElement : undefined),
      };
    },
    refresh: query.reload,
    refreshFailed: (promotion: Promotion) => mutations.refreshFailed(reference(promotion)),
    submitting: (promotion: Promotion) => mutations.submitting(reference(promotion)),
  };
};

const [usePromotionActions, setPromotionActions] =
  createContext<ReturnType<typeof createPromotionActions>>();
const providePromotionActions = (projectId: () => string, query: PromotionQuery): void => {
  setPromotionActions(createPromotionActions(projectId, query));
};

export { providePromotionActions, usePromotionActions };
export type { PromotionDecision };
