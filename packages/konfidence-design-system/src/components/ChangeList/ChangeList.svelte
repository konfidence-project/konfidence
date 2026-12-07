<script lang="ts">
    import type { Snippet } from "svelte";
    import "@ui5/webcomponents/dist/Icon.js";
    import "@ui5/webcomponents-icons/dist/arrow-right.js";
    import TogglePill from "../TogglePill/TogglePill.svelte";
    import type { ChangeListItem, ChangeState, ChangeValue } from "./types.js";

    interface Props {
        items: readonly ChangeListItem[];
        ariaLabel?: string;
        emptyLabel?: string;
        renderValue?: Snippet<[ChangeValue, ChangeListItem, "old" | "new"]>;
        class?: string;
    }
    let { items, ariaLabel = "Changes", emptyLabel = "No changes.", renderValue, class: className }: Props = $props();
    const LABELS = { added: "Added", changed: "Changed", removed: "Removed" } as const;
    const STATE_CLASSES: Record<ChangeState, { badge: string; row: string }> = {
        added: { badge: "bg-status-healthy-bg text-status-healthy-fg", row: "border-l-status-healthy-solid bg-status-healthy-solid/8" },
        changed: { badge: "bg-status-warning-bg text-status-warning-fg", row: "border-l-status-warning-solid bg-status-warning-solid/8" },
        removed: { badge: "bg-status-error-bg text-status-error-fg", row: "border-l-status-error-solid bg-status-error-solid/7" },
    };
</script>

<div class={["@container min-w-0", className]}>
    {#if items.length === 0}
        <p class="mt-2 mb-0 text-body text-content-tertiary italic">{emptyLabel}</p>
    {:else}
        <ul class="m-0 flex list-none flex-col gap-0.5 p-0" aria-label={ariaLabel}>
            {#each items as item, index (item.id)}
                {@const oldValue = item.state === "added" ? undefined : item.oldValue}
                {@const newValue = item.state === "removed" ? undefined : item.newValue}
                <li>
                    {#if item.group && (index === 0 || items[index - 1].group !== item.group)}
                        <div class="change-group-label px-3 pt-3 pb-1 text-meta font-semibold tracking-[0.06em] text-content-tertiary uppercase">{item.group}</div>
                    {/if}
                    <div class={["change-row grid grid-cols-[auto_minmax(0,1fr)] items-center gap-x-2 gap-y-1 rounded-[var(--radius-sm)] border-l-[3px] px-3 py-2 text-body @[380px]:grid-cols-[auto_minmax(0,1fr)_minmax(0,auto)]", STATE_CLASSES[item.state].row]} data-state={item.state}>
                        <span class={["change-badge shrink-0 whitespace-nowrap rounded-[var(--radius-sm)] px-[5px] py-0.5 text-meta leading-[1.2] font-bold tracking-[0.04em] uppercase", STATE_CLASSES[item.state].badge]}>{item.label ?? LABELS[item.state]}</span>
                        <span class="change-name min-w-0 truncate font-mono" title={item.name}>{item.name}</span>
                        {#if oldValue !== undefined || newValue !== undefined}
                            <div class="change-val col-span-full flex min-w-0 flex-wrap items-center justify-end gap-1 text-meta @[380px]:col-start-3 @[380px]:col-end-auto @[380px]:max-w-[220px]">
                                {#if oldValue !== undefined}
                                    <div class="change-val-old min-w-0 text-content-tertiary [overflow-wrap:anywhere]">
                                        <span class="sr-only">Previous value: </span>
                                        {#if renderValue}{@render renderValue(oldValue, item, "old")}{:else if typeof oldValue === "boolean"}<TogglePill on={oldValue} />{:else}{oldValue}{/if}
                                    </div>
                                {/if}
                                {#if oldValue !== undefined && newValue !== undefined}
                                    <ui5-icon name="arrow-right" class="size-icon-md shrink-0 text-content-tertiary" aria-hidden="true"></ui5-icon>
                                {/if}
                                {#if newValue !== undefined}
                                    <div class="change-val-new min-w-0 font-medium text-content-primary [overflow-wrap:anywhere]">
                                        <span class="sr-only">New value: </span>
                                        {#if renderValue}{@render renderValue(newValue, item, "new")}{:else if typeof newValue === "boolean"}<TogglePill on={newValue} />{:else}{newValue}{/if}
                                    </div>
                                {/if}
                            </div>
                        {/if}
                    </div>
                </li>
            {/each}
        </ul>
    {/if}
</div>
