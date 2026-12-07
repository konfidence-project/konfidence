<script lang="ts">
    import { Popover, Portal } from "@skeletonlabs/skeleton-svelte";
    import { TogglePill } from "@konfidence/design-system/components";
    import type { ValuePresentation } from "./changes.ts";

    let { presentation, name, side }: { presentation: ValuePresentation; name: string; side: "old" | "new" } = $props();
    const label = $derived(`${side === "old" ? "Previous" : "New"} value of ${name}`);
</script>

{#if typeof presentation.value === "boolean"}
    <TogglePill on={presentation.value} />
{:else if presentation.popover}
    <Popover portalled positioning={{ placement: "bottom-end", strategy: "fixed", fitViewport: true, hideWhenDetached: true }}>
        <Popover.Trigger aria-label={`View ${side === "old" ? "previous" : "new"} value of ${name}`} class="max-w-full min-w-0 cursor-pointer truncate rounded-control font-mono underline decoration-dotted underline-offset-2 hover:bg-surface-sunken focus-visible:outline-2 focus-visible:outline-outline-focus">
            {presentation.preview}
        </Popover.Trigger>
        <Portal>
            <Popover.Positioner class="z-[500]!">
                <Popover.Content data-panel-surface="true" class="flex max-h-[min(24rem,calc(100dvh-2rem))] w-[min(24rem,calc(100vw-2rem))] max-w-[var(--available-width)] flex-col gap-3 overflow-auto rounded-container border border-outline-subtle bg-surface-default p-4 text-content-primary shadow-elevation-lg">
                    <div class="flex items-start justify-between gap-3">
                        <Popover.Title class="min-w-0 text-compact font-semibold [overflow-wrap:anywhere]">{label}</Popover.Title>
                        <Popover.CloseTrigger class="shrink-0 cursor-pointer rounded-control px-2 text-compact hover:bg-surface-sunken focus-visible:outline-2 focus-visible:outline-outline-focus" aria-label="Close value">×</Popover.CloseTrigger>
                    </div>
                    <pre class="m-0 min-w-0 whitespace-pre-wrap font-mono text-compact [overflow-wrap:anywhere]">{presentation.text}</pre>
                </Popover.Content>
            </Popover.Positioner>
        </Portal>
    </Popover>
{:else}
    <span class="font-mono">{presentation.text}</span>
{/if}
