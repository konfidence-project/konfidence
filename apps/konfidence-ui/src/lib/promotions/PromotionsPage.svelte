<script lang="ts">
    import { useLandscapes, useVectorPromotionConfigs } from "#lib/queries.svelte.ts";
    import PromotionsView from "./PromotionsView.svelte";
    import { usePromotionRefresh } from "./use-promotion-refresh.ts";
    import type { PromotionUrlFilters } from "./filters.ts";
    import { providePromotionActions } from "./promotion-actions.svelte.ts";

    interface Props { projectId: string; urlFilters: PromotionUrlFilters; }
    let { projectId, urlFilters }: Props = $props();
    const configsQuery = useVectorPromotionConfigs(() => ({ projectId }));
    providePromotionActions(() => projectId, configsQuery);
    const landscapesQuery = useLandscapes(() => ({ projectId }));
    usePromotionRefresh(configsQuery.reload);
</script>

<PromotionsView {projectId} {urlFilters} configs={configsQuery.data ?? []} landscapes={landscapesQuery.data ?? []}
    loading={configsQuery.loading} hasLoaded={configsQuery.data !== undefined}
    error={configsQuery.error?.message} onRetry={configsQuery.reload} />
