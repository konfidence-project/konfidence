<script lang="ts">
    import { Button, OrbitLoader } from "@konfidence/design-system/components";
    import { useStage } from "#lib/queries.svelte.ts";
    import type { Promotion } from "./promotions.ts";
    import { usePromotionRefresh } from "./use-promotion-refresh.ts";
    import VectorChanges from "./VectorChanges.svelte";

    let { projectId, promotion }: { projectId: string; promotion: Promotion } = $props();
    const target = $derived(promotion.target);
    const landscapeId = $derived(target.landscape ?? "");
    const stageId = $derived(target.name);
    const targetRecorded = $derived(target.kind === "Stage" && !!target.landscape && !!target.name);
    const stageQuery = useStage(() => ({ landscapeId, projectId, stageId }), { enabled: () => targetRecorded });
    const left = $derived(stageQuery.data?.targetStageVersion?.vector);
    usePromotionRefresh(stageQuery.reload);
</script>

<section aria-label="Promotion changes" class="flex min-w-0 flex-col gap-3">
    <p class="m-0 text-compact text-content-secondary">Current comparison: desired target vector → this promotion’s pinned vector. This is not a historical record of applied changes.</p>
    {#if !targetRecorded || !promotion.vector}
        <p class="m-0 text-compact text-content-secondary">Comparison unavailable: the promotion’s target or vector is not recorded.</p>
    {:else if stageQuery.loading && !stageQuery.data}
        <OrbitLoader label="Loading comparison target" />
    {:else if stageQuery.error}
        <p role="alert" class="m-0 text-compact text-content-secondary">{stageQuery.error.status === 403 ? "You do not have access to the target stage." : stageQuery.error.status === 404 ? "The target stage was not found." : "The comparison target could not be loaded."}</p>
        <Button onclick={stageQuery.reload}>Retry comparison</Button>
    {:else}
        {#if left}
            {#key JSON.stringify([projectId, left, promotion.vector])}
                <VectorChanges reference={{ projectId, left, right: promotion.vector }} />
            {/key}
        {:else}
            <p class="m-0 text-compact text-content-secondary">Comparison currently unavailable: the target stage has no resolved target version.</p>
            <Button onclick={stageQuery.reload}>Retry comparison</Button>
        {/if}
    {/if}
</section>
