<script lang="ts">
    import { onDestroy, onMount } from "svelte";
    import { Button, Menu } from "@konfidence/design-system/components";
    import { Portal } from "@skeletonlabs/skeleton-svelte";
    import type { Promotion } from "./promotions.ts";
    import { canExecutePromotionAction } from "./promotions.ts";
    import { usePromotionActions } from "./promotion-actions.svelte.ts";

    let { promotion, fallbackFocus }: { promotion: Promotion; fallbackFocus?: () => HTMLElement | undefined } = $props();
    const actions = usePromotionActions();
    const busy = $derived(actions.busy(promotion));
    const menuTriggerId = $props.id();
    const approvalAction = $derived.by(() => {
        if (canExecutePromotionAction(promotion, "approve")) { return "approve"; }
        if (canExecutePromotionAction(promotion, "revoke-approval")) { return "revoke-approval"; }
        return undefined;
    });
    let container: HTMLDivElement | undefined = undefined;
    let ownedFocus = false;
    const trackFocus = (event: FocusEvent | PointerEvent): void => {
        if (event.target instanceof Node && (event instanceof PointerEvent || event.target !== document.body)) {
            ownedFocus = container?.contains(event.target) ?? false;
        }
    };
    onMount(() => {
        document.addEventListener("focusin", trackFocus);
        document.addEventListener("pointerdown", trackFocus);
        return () => {
            document.removeEventListener("focusin", trackFocus);
            document.removeEventListener("pointerdown", trackFocus);
        };
    });
    onDestroy(() => {
        // Svelte may already have detached the controls before this cleanup.
        if (!ownedFocus) { return; }
        queueMicrotask(() => {
            // Do not steal focus after navigation or another user interaction.
            if (actions.active && document.activeElement === document.body) {
                const target = fallbackFocus?.();
                if (target?.isConnected && target.getClientRects().length) {
                    if (!target.matches("button, a[href], [tabindex]")) { target.tabIndex = -1; }
                    target.focus({ preventScroll: true });
                }
            }
        });
    });
</script>

<div bind:this={container} class="flex max-w-sm flex-col gap-2" aria-busy={busy}>
    <div class="flex flex-wrap gap-2">
        {#if approvalAction}
            <!-- aria-disabled preserves keyboard focus while the mutation reconciles. -->
            <Button variant={approvalAction === "approve" ? "primary" : "secondary"} aria-disabled={busy}
                class={busy ? "pointer-events-none opacity-[var(--disabled-opacity)]" : undefined}
                onclick={() => { if (!busy && approvalAction) { void actions.execute(promotion, { action: approvalAction }); } }}>{approvalAction === "approve" ? "Approve" : "Revoke approval"}</Button>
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
