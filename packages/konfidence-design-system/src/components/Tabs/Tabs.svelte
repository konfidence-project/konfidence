<script lang="ts" generics="Value extends string">
    import { TABS_API } from "./tabs.js";
    import type { TabsState } from "./tabs.js";
    import type { TabItem } from "./types.js";

    interface Props {
        /** From `createTabs`; shared with the `TabPanel`s of this bar. */
        tabs: TabsState<Value>;
        ariaLabel: string;
        items: readonly TabItem<Value>[];
        class?: string;
    }

    let { tabs, ariaLabel, items, class: className }: Props = $props();
    const api = $derived(tabs[TABS_API]());
</script>

<div {...api.getListProps()} aria-label={ariaLabel}
    class={["tabs flex min-w-0 overflow-x-auto shadow-[inset_0_-1px_0_var(--border-subtle)]", className]}>
    {#each items as item (item.value)}
        <button
            {...api.getTriggerProps({ value: item.value })}
            class={[
                "tab shrink-0 cursor-pointer whitespace-nowrap border-0 border-b-2 bg-transparent px-2.5 py-2 text-meta transition-colors duration-[var(--motion-fast)] motion-reduce:transition-none focus-visible:outline-2 focus-visible:-outline-offset-2 focus-visible:outline-outline-focus",
                item.value === tabs.value ? "border-[color:var(--amber-500)] font-semibold text-content-primary" : "border-transparent font-medium text-content-secondary hover:text-content-primary",
            ]}
        >{item.label}</button>
    {/each}
</div>

<style>
    /* Skeleton's base styles target the tabs anatomy attributes that Zag adds. */
    .tabs {
        gap: 0;
        margin: 0;
        padding: 0;
        border: 0;
        scrollbar-width: none;
    }

    .tab {
        gap: 0;
        border-radius: 0;
        line-height: inherit;
    }
</style>
