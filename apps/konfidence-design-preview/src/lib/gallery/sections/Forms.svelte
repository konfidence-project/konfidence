<script lang="ts">
    import { SearchInput, Select, Textarea } from "@konfidence/design-system/components";
    import Sample from "../Sample.svelte";
    import Section from "../Section.svelte";

    let { name = "SearchInput" }: { name?: string } = $props();

    let search = $state("");
    let searchDisabled = $state("");
    let stage = $state("prod");
    let region = $state("");
    let reason = $state("");
    const REGIONS = [
        { id: "eu-de-1", label: "eu-de-1" },
        { id: "eu-nl-1", label: "eu-nl-1" },
        { id: "us-east-1", label: "us-east-1" },
        { id: "ap-tokyo-1", label: "ap-tokyo-1" },
    ] as const;
</script>

<Section
    id={name}
    title={name}
>
    <div class="stack flex flex-col gap-5">
        {#if name === "SearchInput"}
        <Sample title="SearchInput" description="Debounced-ready search field with SAP-Icons `search` glyph and a clear button.">
            <SearchInput bind:value={search} placeholder="Search artifacts…" />
            <span class="log rounded-md bg-surface-subtle px-2 py-[3px] font-mono text-meta text-content-secondary">value = <b>{search || "(empty)"}</b></span>
        </Sample>

        <Sample title="SearchInput (disabled)">
            <SearchInput bind:value={searchDisabled} placeholder="Disabled" disabled />
        </Sample>

        {/if}
        {#if name === "Select"}
        <Sample title="Select" description="Native <select> styled with Konfidence tokens; focus-glow follows the amber rule.">
            <Select bind:value={stage} aria-label="Deployment stage">
                <option value="dev">Development</option>
                <option value="staging">Staging</option>
                <option value="prod">Production</option>
            </Select>

            <Select bind:value={region} aria-label="Region">
                <option value="" disabled>Pick a region…</option>
                {#each REGIONS as region (region.id)}
                    <option value={region.id}>{region.label}</option>
                {/each}
            </Select>

            <span class="log rounded-md bg-surface-subtle px-2 py-[3px] font-mono text-meta text-content-secondary">stage = <b>{stage}</b> · region = <b>{region || "(none)"}</b></span>
        </Sample>

        {/if}
        {#if name === "Textarea"}
        <Sample title="Textarea" description="Native multiline field with shared focus and disabled styles; the caller owns labels and validation.">
            <label class="flex flex-col gap-2 text-compact">
                <span>Reason</span>
                <Textarea bind:value={reason} rows={4} placeholder="Explain the decision…" />
            </label>
            <span class="log rounded-md bg-surface-subtle px-2 py-[3px] font-mono text-meta text-content-secondary">value = <b>{reason || "(empty)"}</b></span>
        </Sample>

        <Sample title="Textarea (disabled)">
            <Textarea aria-label="Disabled reason" value="This decision has already been recorded." rows={3} disabled />
        </Sample>
        {/if}
    </div>
</Section>
