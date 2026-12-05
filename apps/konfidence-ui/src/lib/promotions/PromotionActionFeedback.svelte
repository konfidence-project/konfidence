<script lang="ts">
    import { Button } from "@konfidence/design-system/components";
    import { usePromotionActions } from "./promotion-actions.svelte.ts";
    import PromotionDecisionDialog from "./PromotionDecisionDialog.svelte";

    const actions = usePromotionActions();
</script>

{#if actions.notice}
    <div data-promotion-feedback role={actions.notice.error ? "alert" : "status"}
        class="flex items-start justify-between gap-3 rounded-[var(--card-radius)] border border-outline-subtle bg-surface-subtle p-3 text-compact text-content-primary">
        <div class="flex flex-col gap-2">
            <span>{actions.notice.message}</span>
            {#if !actions.notice.error && actions.notice.refreshWarning}
                <p role="alert" class="m-0 text-status-warning-fg">{actions.notice.refreshWarning}</p>
                <Button variant="secondary" onclick={actions.refresh}>Refresh promotions</Button>
            {/if}
        </div>
        <Button variant="ghost" aria-label="Dismiss promotion message" onclick={actions.dismissNotice}>Dismiss</Button>
    </div>
{/if}

{#if actions.dialog}
    <!-- Keep a closed dialog mounted so Skeleton can finish restoring focus. -->
    {#key actions.dialog}
        <PromotionDecisionDialog decision={actions.dialog} />
    {/key}
{/if}
