<script lang="ts">
    import { Button, Menu } from "@konfidence/design-system/components";
    import { Portal } from "@skeletonlabs/skeleton-svelte";
    import type { Promotion } from "./promotions.ts";
    import { canExecutePromotionAction } from "./promotions.ts";
    import { usePromotionActions } from "./promotion-actions.svelte.ts";

    let { promotion }: { promotion: Promotion } = $props();
    const actions = usePromotionActions();
    const busy = $derived(actions.busy(promotion));
    const menuTriggerId = $props.id();
</script>

<div class="flex max-w-sm flex-col gap-2" aria-busy={busy}>
    <div class="flex flex-wrap gap-2">
        {#if canExecutePromotionAction(promotion, "approve")}
            <Button variant="primary" disabled={busy} onclick={() => actions.execute(promotion, { action: "approve" })}>Approve</Button>
        {:else if canExecutePromotionAction(promotion, "revoke-approval")}
            <Button variant="secondary" disabled={busy} onclick={() => actions.execute(promotion, { action: "revoke-approval" })}>Revoke approval</Button>
        {/if}
        <Button variant="danger" disabled={busy} onclick={() => actions.openDecision(promotion, "reject")}>Reject</Button>
        <Menu ids={{ trigger: menuTriggerId }} onSelect={() => actions.openDecision(promotion, "bypassGates", document.getElementById(menuTriggerId) ?? undefined)} positioning={{ placement: "bottom-end" }}>
            <Menu.Trigger disabled={busy}>
                {#snippet element(attributes)}
                    <Button {...attributes} href={undefined} class={typeof attributes.class === "string" ? attributes.class : undefined} variant="ghost" aria-label="More promotion actions">More</Button>
                {/snippet}
            </Menu.Trigger>
            <Portal>
                <Menu.Positioner data-panel-surface>
                    <Menu.Content>
                        <Menu.Item value="bypassGates" disabled={busy}>Bypass gates</Menu.Item>
                    </Menu.Content>
                </Menu.Positioner>
            </Portal>
        </Menu>
    </div>
    {#if busy}<span role="status" class="text-meta text-content-secondary">Updating promotion…</span>{/if}
    {#if actions.refreshFailed(promotion)}<Button variant="secondary" onclick={actions.refresh}>Refresh promotions</Button>{/if}
</div>
