import { createContext, onDestroy } from "svelte";
import { SvelteMap } from "svelte/reactivity";
import { invalidateQueries } from "svelte-tiny-query";
import { executePromotionAction } from "#lib/konfidence-api/promotion-actions.ts";
import type {
  PromotionActionReference,
  PromotionActionRequest,
} from "#lib/konfidence-api/promotion-actions.ts";
import { promotionConfigsKey, useVectorPromotionConfigs } from "#lib/queries.svelte.ts";
import { HTTP_NOT_FOUND } from "#lib/http-status.ts";

interface Operation {
  reference: PromotionActionReference;
  controller: AbortController;
  phase: "submitting" | "refreshing";
}

const operationKey = (reference: PromotionActionReference): string =>
  JSON.stringify([reference.projectId, reference.vectorPromotionId]);

const createPromotionMutations = () => {
  const operations = new SvelteMap<string, Operation>();
  const projects = new Map<
    string,
    { query: ReturnType<typeof useVectorPromotionConfigs>; cleanup: () => void; enable: () => void }
  >();
  let active = true;

  const release = (key: string, operation: Operation): void => {
    operations.delete(key);
    // Dispose outside the observing effect, unless another operation has claimed
    // the same project in the meantime. Idle projects need no shell query.
    queueMicrotask(() => {
      const { projectId } = operation.reference;
      if ([...operations.values()].some((item) => item.reference.projectId === projectId)) {
        return;
      }
      projects.get(projectId)?.cleanup();
      projects.delete(projectId);
    });
  };

  const observeProject = (projectId: string): void => {
    if (projects.has(projectId)) {
      return;
    }
    // Keep the query alive with the shell, not the originating page. Invalidation
    // starts a new GET synchronously and discards any pre-mutation response.
    const cleanup = $effect.root(() => {
      let enabled = $state(false);
      const query = useVectorPromotionConfigs(() => ({ projectId }), { enabled: () => enabled });
      $effect(() => {
        if (!query.enabled || query.loading || query.error) {
          return;
        }
        for (const [key, operation] of operations) {
          if (operation.reference.projectId === projectId && operation.phase === "refreshing") {
            release(key, operation);
          }
        }
      });
      projects.set(projectId, {
        cleanup: () => undefined,
        enable: () => {
          enabled = true;
        },
        query,
      });
    });
    projects.get(projectId)!.cleanup = cleanup;
  };

  onDestroy(() => {
    active = false;
    for (const operation of operations.values()) {
      operation.controller.abort();
    }
    operations.clear();
    for (const project of projects.values()) {
      project.cleanup();
    }
    projects.clear();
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
      observeProject(reference.projectId);
      const result = await executePromotionAction(reference, request, operation.controller.signal);
      if (!active) {
        return;
      }
      const queryKey = promotionConfigsKey(reference.projectId);
      if (result.success || result.status === undefined || result.status >= HTTP_NOT_FOUND) {
        operations.set(key, { ...operation, phase: "refreshing" });
        projects.get(reference.projectId)!.enable();
        invalidateQueries(queryKey, { exact: true });
      } else {
        release(key, operation);
      }
      return result;
    },
    refreshFailed: (reference: PromotionActionReference): boolean =>
      operations.get(operationKey(reference))?.phase === "refreshing" &&
      !!projects.get(reference.projectId)?.query.error,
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
