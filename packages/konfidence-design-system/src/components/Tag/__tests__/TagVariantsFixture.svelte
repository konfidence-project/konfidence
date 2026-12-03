<script lang="ts">
    import Tag from "../Tag.svelte";
    import type { TagColor } from "../types.js";

    const colors: readonly TagColor[] = ["neutral", "red", "orange", "amber", "lime", "green", "teal", "cyan", "blue", "indigo", "violet", "pink", "slate"];
</script>

<div role="group" aria-label="Tag variants" class="grid w-[640px] gap-3 bg-surface-card p-4">
    {#each colors as color (color)}
        <div class="flex items-center gap-3">
            <span class="w-16 text-meta text-content-secondary capitalize">{color}</span>
            <Tag {color} size="xs">Metadata</Tag>
            <Tag {color} icon="accept">Metadata</Tag>
            <Tag {color} mono>US-30</Tag>
        </div>
    {/each}
    <div class="flex items-center gap-3">
        <Tag color="teal" interactive>Action</Tag>
        <Tag color="blue" href="#details">Link</Tag>
        <Tag color="teal" interactive disabled>Disabled action</Tag>
        <Tag color="blue" href="#details" disabled>Disabled link</Tag>
    </div>
    <Tag color="teal" icon="accept" class="max-w-48" wrap>Latest waiting promotion: a-very-long-unbroken-component-version</Tag>
</div>
