<script lang="ts">
    import { Button } from "@konfidence/design-system/components";
    import { Portal, Toast, createToaster } from "@skeletonlabs/skeleton-svelte";
    import { usePromotionActions } from "./promotion-actions.svelte.ts";
    import PromotionDecisionDialog from "./PromotionDecisionDialog.svelte";
    import type { Promotion } from "./promotions.ts";

    // A modal panel must also contain the notification in its keyboard focus scope.
    let { portalTarget, fallbackFocus }: { portalTarget?: HTMLElement; fallbackFocus?: (promotion: Promotion) => HTMLElement | undefined } = $props();
    const actions = usePromotionActions();
    const SUCCESS_DURATION_MS = 5000;
    const toaster = createToaster({
        duration: Infinity,
        max: 1,
        // Keep feedback away from the action footer and its More menu.
        offsets: { bottom: "1rem", left: "1rem", right: "1rem", top: "5rem" },
        placement: "top-end",
        removeDelay: 0,
    });

    $effect(() => {
        const { notice } = actions;
        if (!notice || notice.error || notice.refreshPending || notice.refreshWarning) { return; }
        const timer = setTimeout(() => {
            if (actions.notice === notice) { actions.dismissNotice(); }
        }, SUCCESS_DURATION_MS);
        return () => clearTimeout(timer);
    });

    $effect(() => {
        const {notice} = actions;
        if (!notice) { return; }
        const id = toaster.create({
            description: notice.message,
            onStatusChange: ({ status }) => {
                if (status === "dismissing" && actions.notice === notice) { actions.dismissNotice(); }
            },
            title: notice.error ? "Action not confirmed" : "Success",
            type: notice.error ? "error" : "success",
        });
        return () => toaster.remove(id);
    });
</script>

{#if actions.notice}
<Portal target={portalTarget}>
    <Toast.Group {toaster} aria-label="Promotion notifications" class="w-[calc(100vw-2rem)] max-w-sm">
        {#snippet children(toast)}
            <Toast {toast} data-promotion-feedback data-panel-surface role={toast.type === "error" ? "alert" : "status"}
                class={[
                    "flex w-full items-start gap-3 rounded-[var(--card-radius)] border border-l-4 border-outline-subtle bg-surface-default p-4 text-content-primary shadow-elevation-lg focus-visible:outline-2 focus-visible:outline-outline-focus data-[state=closed]:hidden",
                    toast.type === "error" ? "border-l-status-error-fg" : "border-l-status-healthy-fg",
                ]}>
                <span aria-hidden="true" class={[
                    "flex size-7 shrink-0 items-center justify-center rounded-full font-semibold",
                    toast.type === "error" ? "bg-status-error-bg text-status-error-fg" : "bg-status-healthy-bg text-status-healthy-fg",
                ]}>{toast.type === "error" ? "!" : "✓"}</span>
                <div class="flex min-w-0 flex-1 flex-col gap-1">
                    <Toast.Title class="text-compact font-semibold">{toast.title}</Toast.Title>
                    <Toast.Description class="text-compact text-content-secondary [overflow-wrap:anywhere]">{toast.description}</Toast.Description>
                    {#if actions.notice && !actions.notice.error && actions.notice.refreshWarning}
                        <p role="alert" class="m-0 mt-2 text-compact text-status-warning-fg">{actions.notice.refreshWarning}</p>
                        <Button variant="secondary" class="mt-1 self-start" onclick={actions.refresh}>Refresh promotions</Button>
                    {/if}
                </div>
                <Toast.CloseTrigger aria-label="Dismiss promotion message"
                    onclick={() => actions.dismissNotice()}
                    class="flex size-6 shrink-0 cursor-pointer items-center justify-center rounded-[var(--radius-sm)] text-content-tertiary hover:bg-surface-sunken hover:text-content-primary focus-visible:outline-2 focus-visible:outline-outline-focus" />
            </Toast>
        {/snippet}
    </Toast.Group>
</Portal>
{/if}

{#if actions.dialog}
    <!-- Keep a closed dialog mounted so Skeleton can finish restoring focus. -->
    {#key actions.dialog}
        <PromotionDecisionDialog decision={actions.dialog} fallbackFocus={() => actions.dialog ? fallbackFocus?.(actions.dialog.promotion) : undefined} />
    {/key}
{/if}
