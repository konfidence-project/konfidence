<script lang="ts" generics="Value extends string">
    import type { Snippet } from "svelte";
    import { TABS_API } from "./tabs.js";
    import type { TabsState } from "./tabs.js";

    interface Props {
        /** The state of the `Tabs` bar this panel belongs to. */
        tabs: TabsState<Value>;
        /** The tab this panel belongs to. */
        value: Value;
        /** Mounted only while the tab is selected. */
        children: Snippet;
        class?: string;
    }

    let { tabs, value, children, class: className }: Props = $props();
    const api = $derived(tabs[TABS_API]());
</script>

<div {...api.getContentProps({ value })}
    class={["focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-outline-focus", className]}>
    {#if tabs.value === value}
        {@render children()}
    {/if}
</div>
