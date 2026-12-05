import { createContext, onDestroy } from "svelte";
import { SvelteMap } from "svelte/reactivity";
import { invalidateQueries, queryInfos } from "svelte-tiny-query";
import { executePromotionAction } from "#lib/konfidence-api/promotion-actions.ts";
import type {
  PromotionActionReference,
  PromotionActionRequest,
} from "#lib/konfidence-api/promotion-actions.ts";
import { promotionConfigsKey } from "#lib/queries.svelte.ts";

interface Operation {
  reference: PromotionActionReference;
  controller: AbortController;
  phase: "submitting" | "refreshing";
}

const operationKey = (reference: PromotionActionReference): string =>
  JSON.stringify([reference.projectId, reference.vectorPromotionId]);

const createPromotionMutations = () => {
  const operations = new SvelteMap<string, Operation>();
  let active = true;

  const finishRefresh = (projectId: string): void => {
    for (const [key, operation] of operations) {
      if (operation.reference.projectId === projectId && operation.phase === "refreshing") {
        operations.delete(key);
      }
    }
  };

  onDestroy(() => {
    active = false;
    for (const operation of operations.values()) {
      operation.controller.abort();
    }
    operations.clear();
  });

  return {
    busy: (reference: PromotionActionReference): boolean => operations.has(operationKey(reference)),
    // eslint-disable-next-line max-statements -- Reserve, submit and reconcile one operation without splitting its ownership.
    async execute(reference: PromotionActionReference, request: PromotionActionRequest) {
      const key = operationKey(reference);
      if (!active || operations.has(key)) {
        return;
      }
      const operation: Operation = {
        controller: new AbortController(),
        phase: "submitting",
        reference,
      };
      operations.set(key, operation);
      const result = await executePromotionAction(reference, request, operation.controller.signal);
      if (!active) {
        return;
      }
      const queryKey = promotionConfigsKey(reference.projectId);
      if (
        result.success &&
        queryInfos.activeQueries.some(
          (candidate) => JSON.stringify(candidate) === JSON.stringify(queryKey),
        )
      ) {
        operations.set(key, { ...operation, phase: "refreshing" });
      } else {
        operations.delete(key);
      }
      if (result.success || result.status === undefined || result.status >= 404) {
        invalidateQueries(queryKey, { exact: true });
      }
      return result;
    },
    finishRefresh,
    submitting: (reference: PromotionActionReference): boolean =>
      operations.get(operationKey(reference))?.phase === "submitting",
  };
};

const [usePromotionMutations, setPromotionMutations] =
  createContext<ReturnType<typeof createPromotionMutations>>();
const providePromotionMutations = (): void => {
  setPromotionMutations(createPromotionMutations());
};

export { providePromotionMutations, usePromotionMutations };
