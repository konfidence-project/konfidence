<script lang="ts">
    import { Dialog, Portal } from "@skeletonlabs/skeleton-svelte";
    import { Button, Textarea } from "@konfidence/design-system/components";
    import type { PromotionDecision } from "./promotion-actions.svelte.ts";
    import { usePromotionActions } from "./promotion-actions.svelte.ts";
    import { promotionReasonError, referenceLabel } from "./promotions.ts";

    let { decision }: { decision: PromotionDecision } = $props();
    const actions = usePromotionActions();
    const id = $props.id();
    let reason = $state("");
    const error = $derived(promotionReasonError(reason));
    const submitting = $derived(actions.submitting(decision.promotion));
    const bypass = $derived(decision.action === "bypassGates");

    const restoreFocus = () => {
        // oxlint-disable-next-line unicorn/no-null -- Skeleton's MaybeElement uses null.
        if (!actions.active) { return null; }
        const target = [
            decision.trigger,
            document.querySelector<HTMLElement>('[data-testid="side-panel"]:not([hidden]) [data-testid="side-panel-close"]'),
            document.getElementById(`promotion-row-${decision.promotion.id}`),
            decision.groupFocusId ? document.getElementById(decision.groupFocusId) : undefined,
            document.querySelector<HTMLElement>('[data-testid="landscape-flow"]'),
            document.getElementById("promotions-view-title"),
            document.getElementById("landscape-title"),
        ].find((element) => element?.isConnected && element.getClientRects().length && !element.matches(":disabled"));
        if (target && !target.matches("button, a[href], [tabindex]")) { target.tabIndex = -1; }
        // oxlint-disable-next-line unicorn/no-null -- Skeleton's MaybeElement uses null.
        return target ?? null;
    };
</script>

<!-- The page-owned decision outlives its independently controlled detail panel. -->
<Dialog open={decision.open} modal trapFocus preventScroll closeOnInteractOutside={!submitting} closeOnEscape={!submitting}
    initialFocusEl={() => document.getElementById(`${id}-reason`)} finalFocusEl={restoreFocus}
    onRequestDismiss={(event) => { event.preventDefault(); }}
    onOpenChange={(event) => { if (!event.open) { actions.closeDecision(); } }}>
    <Portal>
        <Dialog.Backdrop hidden={!decision.open} class="promotion-decision-backdrop fixed inset-0 bg-[var(--scrim)]" data-panel-surface />
        <Dialog.Positioner hidden={!decision.open} class="promotion-decision-positioner pointer-events-none fixed inset-0 flex items-center justify-center p-4 [&[hidden]]:hidden" data-panel-surface>
            <Dialog.Content class="pointer-events-auto flex max-h-[90dvh] w-full max-w-lg flex-col gap-4 overflow-auto rounded-[var(--card-radius)] border border-outline-subtle bg-surface-default p-5 text-content-primary shadow-elevation-lg outline-none" data-panel-surface>
                <Dialog.Title class="m-0 text-h3 font-semibold">{bypass ? "Bypass promotion gates" : "Reject promotion"}</Dialog.Title>
                <Dialog.Description class="m-0 text-compact text-content-secondary">{bypass
                    ? "This overrides all gates, including explicit approval. The decision cannot be undone. Target and execution checks still apply; this does not confirm deployment success."
                    : "Rejecting this promotion is final. This promotion will not update its target stage."}</Dialog.Description>
                <div class="flex min-w-0 flex-col gap-1 rounded-[var(--radius-sm)] bg-surface-subtle p-3 text-compact [overflow-wrap:anywhere]">
                    <strong>{decision.promotion.id}</strong>
                    <span>{referenceLabel(decision.promotion.source, [])} → {referenceLabel(decision.promotion.target, [])}</span>
                    <span class="font-mono">{decision.promotion.vector}</span>
                </div>
                <form class="flex flex-col gap-3" onsubmit={(event) => { event.preventDefault(); void actions.confirm(reason); }}>
                    <label for={`${id}-reason`} class="text-compact font-semibold">Reason</label>
                    <Textarea id={`${id}-reason`} bind:value={reason} disabled={submitting}
                        aria-describedby={`${id}-hint${reason && error ? ` ${id}-error` : ""}`}
                        aria-invalid={!!reason && !!error} rows={4} />
                    <p id={`${id}-hint`} class="m-0 text-meta text-content-secondary">Required. Maximum 1024 UTF-8 bytes.</p>
                    {#if reason && error}<p id={`${id}-error`} role="alert" class="m-0 text-compact text-status-error-fg">{error}</p>{/if}
                    {#if decision.error}<p role="alert" class="m-0 text-compact text-status-error-fg">{decision.error}</p>{/if}
                    {#if actions.refreshFailed(decision.promotion)}
                        <p role="alert" class="m-0 text-compact text-status-warning-fg">The refresh failed. Refresh promotions before making another decision.</p>
                        <Button variant="secondary" onclick={actions.refresh}>Refresh promotions</Button>
                    {/if}
                    {#if !actions.canConfirm}<p role="status" class="m-0 text-compact text-content-secondary">This action is no longer available for this promotion.</p>{/if}
                    <div class="flex flex-wrap justify-end gap-2">
                        <Button variant="secondary" disabled={submitting} onclick={actions.closeDecision}>Cancel</Button>
                        <Button variant="danger" type="submit" disabled={!!error || !actions.canConfirm || actions.busy(decision.promotion)}>{bypass ? "Bypass gates" : "Reject promotion"}</Button>
                    </div>
                    {#if submitting}<span role="status" class="text-meta text-content-secondary">Submitting decision…</span>{/if}
                </form>
            </Dialog.Content>
        </Dialog.Positioner>
    </Portal>
</Dialog>

<style>
    :global(.promotion-decision-backdrop) { z-index: calc(40 + var(--layer-index, 0) * 2); }
    :global(.promotion-decision-positioner) { z-index: calc(41 + var(--layer-index, 0) * 2); }
</style>
