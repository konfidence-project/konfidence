<script lang="ts">
    import { Button } from "@konfidence/design-system/components";
    import type { Landscape } from "#lib/konfidence-api/types.ts";
    import type { Promotion } from "#lib/promotions/promotions.ts";
    import PromotionDetail from "#lib/promotions/PromotionDetail.svelte";
    import { usePromotionRefresh } from "#lib/promotions/use-promotion-refresh.ts";

    interface Props {
        projectId: string;
        promotion: Promotion;
        landscapes: readonly Landscape[];
        configError?: string;
        onRefreshConfig: () => void;
    }
    let { projectId, promotion, landscapes, configError, onRefreshConfig }: Props = $props();
    usePromotionRefresh(() => onRefreshConfig());
</script>

<div class="flex min-w-0 flex-col gap-4" data-testid="promotion-details">
    {#if configError}
        <p role="status" class="m-0 text-compact text-content-secondary">Promotion history could not be refreshed. Showing the last available promotion.</p>
        <Button onclick={onRefreshConfig}>Retry promotions</Button>
    {/if}
    <PromotionDetail {projectId} {promotion} {landscapes} />
</div>
