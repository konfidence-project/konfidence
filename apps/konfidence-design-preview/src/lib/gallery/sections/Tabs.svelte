<script lang="ts">
    import { TabPanel, Tabs, createTabs } from "@konfidence/design-system/components";
    import Sample from "../Sample.svelte";
    import Section from "../Section.svelte";

    let { name = "Tabs" }: { name?: string } = $props();

    type StageTab = "overview" | "vector" | "artifacts";
    const stageTabs: { label: string; value: StageTab }[] = [
        { label: "Overview", value: "overview" },
        { label: "Vector", value: "vector" },
        { label: "Artifacts", value: "artifacts" },
    ];
    const stageDescriptions: Record<StageTab, string> = {
        artifacts: "Artifacts in the selected vector.",
        overview: "Version ID, vector ref, generation and status.",
        vector: "The vector deployment of the selected version.",
    };
    let stageTab = $state<StageTab>("overview");
    const stageDetailsTabs = createTabs(() => ({
        id: "stage-details-tabs",
        onValueChange: (next) => (stageTab = next),
        value: stageTab,
    }));

    const manyTabs = ["Overview", "Vector", "Artifacts", "Toggles", "Promotions", "Tasks", "History"].map((label) => ({ label, value: label.toLowerCase() }));
    let manyTab = $state("overview");
    const overflowTabs = createTabs(() => ({
        id: "overflow-tabs",
        onValueChange: (next) => (manyTab = next),
        value: manyTab,
    }));
</script>

<Section
    id={name}
    title={name}
    subtitle="Controlled tab bar with keyboard navigation. Shared state from createTabs lets TabPanels live in a separate scrolling area."
>
    <div class="stack flex flex-col gap-5">
        <Sample
            title="Tabs — stage details"
            description="Arrow keys, Home and End move between tabs; only the selected panel mounts its content."
        >
            <div class="w-full max-w-[480px] rounded-base border border-outline-subtle bg-surface-card">
                <Tabs tabs={stageDetailsTabs} ariaLabel="Stage details" class="px-3" items={stageTabs} />
                {#each stageTabs as item (item.value)}
                    <TabPanel tabs={stageDetailsTabs} value={item.value} class="p-4 text-compact text-content-secondary">
                        {stageDescriptions[item.value]}
                    </TabPanel>
                {/each}
            </div>
        </Sample>
        <Sample
            title="Tabs — overflow"
            description="The bar never wraps; it scrolls horizontally and keeps the focused tab in view."
        >
            <div class="w-[240px] rounded-base border border-outline-subtle bg-surface-card">
                <Tabs tabs={overflowTabs} ariaLabel="Stage sections" items={manyTabs} />
                {#each manyTabs as item (item.value)}
                    <TabPanel tabs={overflowTabs} value={item.value} class="p-4 text-compact text-content-secondary">Selected: {item.label}</TabPanel>
                {/each}
            </div>
        </Sample>
    </div>
</Section>
