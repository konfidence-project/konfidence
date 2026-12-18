<script lang="ts">
    import TabPanel from "../TabPanel.svelte";
    import Tabs from "../Tabs.svelte";
    import { createTabs } from "../tabs.js";
    import type { TabItem } from "../types.js";

    interface Props {
        items?: readonly TabItem[];
        initialValue?: string;
        onValueChange?: (value: string) => void;
        width?: string;
    }
    let {
        items = [
            { label: "Overview", value: "overview" },
            { label: "Vector", value: "vector" },
            { label: "Artifacts", value: "artifacts" },
        ],
        initialValue = "overview",
        onValueChange,
        width,
    }: Props = $props();

    // svelte-ignore state_referenced_locally
    let value = $state(initialValue);
    const tabs = createTabs(() => ({
        id: "stage-tabs",
        onValueChange: (next) => {
            value = next;
            onValueChange?.(next);
        },
        value,
    }));
</script>

<!-- The bar and the panels sit in separate subtrees, as in a SidePanel toolbar and body. -->
<div data-testid="fixture-root" class="bg-surface-card" style:width>
    <div><Tabs {tabs} ariaLabel="Stage details" {items} /></div>
    <div class="p-4">
        {#each items as item (item.value)}
            <TabPanel {tabs} value={item.value}>
                <p data-testid="panel-content">Content for {item.value}</p>
            </TabPanel>
        {/each}
    </div>
</div>
